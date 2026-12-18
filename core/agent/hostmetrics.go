package agent

import (
	"bufio"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// hostMetricsCollector reads /proc, /sys and (when the container binds it)
// /host to build a compact host summary for the panel. Everything degrades
// gracefully: a missing file simply leaves that section absent or at its zero
// value rather than failing the snapshot.
type hostMetricsCollector struct {
	mu       sync.Mutex
	hasCPU   bool
	prevCPU  cpuCounters
	hostRoot string
	sysRoot  string

	// Two-sample rate baselines for the I/O and VM collectors.
	prevDiskIO   map[string]diskIOCounters
	prevDiskIOAt time.Time
	prevNet      map[string]netCounters
	prevNetAt    time.Time
	prevVM       vmCounters
	prevVMAt     time.Time
}

type cpuCounters struct {
	total uint64
	idle  uint64
}

func newHostMetricsCollector() *hostMetricsCollector {
	hostRoot := detectHostRoot()
	c := &hostMetricsCollector{
		hostRoot: hostRoot,
		sysRoot:  detectSysRoot(hostRoot),
	}
	// Seed the counters once so the first snapshot already has readings.
	var seed hostSample
	c.collectCPU(&seed)
	c.seedIOBaselines(time.Now())
	return c
}

func detectHostRoot() string {
	for _, root := range []string{"/host"} {
		if fi, err := os.Stat(filepath.Join(root, "proc")); err == nil && fi.IsDir() {
			return root
		}
		if fi, err := os.Stat(filepath.Join(root, "etc")); err == nil && fi.IsDir() {
			return root
		}
	}
	return ""
}

func detectSysRoot(hostRoot string) string {
	candidates := make([]string, 0, 2)
	if hostRoot != "" {
		candidates = append(candidates, filepath.Join(hostRoot, "sys"))
	}
	candidates = append(candidates, "/sys")
	for _, root := range candidates {
		if fi, err := os.Stat(filepath.Join(root, "class")); err == nil && fi.IsDir() {
			return root
		}
	}
	return ""
}

func isDir(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

func runningInContainer() bool {
	if os.Getenv("container") != "" {
		return true
	}
	for _, p := range []string{"/run/.containerenv", "/.dockerenv"} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

func (c *hostMetricsCollector) hostPath(p string) string {
	if c.hostRoot != "" {
		return filepath.Join(c.hostRoot, p)
	}
	return p
}

func (c *hostMetricsCollector) sysPath(p string) string {
	if c.sysRoot != "" {
		return filepath.Join(c.sysRoot, p)
	}
	return p
}

func (c *hostMetricsCollector) readFileFirst(paths ...string) ([]byte, string, error) {
	var lastErr error
	for _, p := range paths {
		if p == "" {
			continue
		}
		data, err := os.ReadFile(p)
		if err == nil {
			return data, p, nil
		}
		lastErr = err
	}
	return nil, "", lastErr
}

type hostSample struct {
	CPUs           int
	CPUModel       string
	Kernel         string
	OSName         string
	CPUPercent     float64
	Load1          float64
	Load5          float64
	Load15         float64
	UptimeSec      int64
	MemTotalKB     int64
	MemAvailableKB int64
	SwapTotalKB    int64
	SwapUsedKB     int64
	CachedKB       int64
	DiskMount      string
	DiskFS         string
	DiskTotalBytes uint64
	DiskUsedBytes  uint64
	DiskFreeBytes  uint64
	DiskReadBytes  uint64
	DiskWriteBytes uint64
	NetRxBytes     uint64
	NetTxBytes     uint64
	NetInterfaces  []NetInterface
	Disks          []DiskUsageInfo
	DiskIODevices  []DiskIOInfo
	TempC          *float64
	FanRPM         *float64
	Sensors        []SensorInfo
	Pressure       *PressureInfo
	GPUs           []GPUInfo
	VM             *VMInfo
	Board          *BoardInfo
}

func (c *hostMetricsCollector) collect() hostSample {
	now := time.Now()
	var out hostSample
	c.collectCPU(&out)
	c.collectMemory(&out)
	c.collectUptime(&out)
	c.collectStatic(&out)
	c.collectDisk(&out)
	c.collectDisks(&out)
	c.collectDiskIO(&out, now)
	c.collectNetwork(&out, now)
	c.collectVM(&out, now)
	c.collectSensors(&out)
	c.collectPressure(&out)
	c.collectGPUs(&out)
	out.Board = c.readBoard()
	return out
}

func (c *hostMetricsCollector) collectCPU(out *hostSample) {
	if raw, _, err := c.readFileFirst(c.hostPath("/proc/stat"), "/proc/stat"); err == nil {
		cur, cores, ok := parseProcStat(raw)
		if ok {
			if cores > 0 {
				out.CPUs = cores
			}
			c.mu.Lock()
			if c.hasCPU && cur.total > c.prevCPU.total {
				dt := cur.total - c.prevCPU.total
				var di uint64
				if cur.idle >= c.prevCPU.idle {
					di = cur.idle - c.prevCPU.idle
				}
				if di <= dt {
					out.CPUPercent = roundPct(float64(dt-di) / float64(dt) * 100)
				}
			}
			c.prevCPU = cur
			c.hasCPU = true
			c.mu.Unlock()
		}
	}
	if raw, _, err := c.readFileFirst(c.hostPath("/proc/loadavg"), "/proc/loadavg"); err == nil {
		fields := strings.Fields(string(raw))
		if len(fields) >= 3 {
			out.Load1, _ = strconv.ParseFloat(fields[0], 64)
			out.Load5, _ = strconv.ParseFloat(fields[1], 64)
			out.Load15, _ = strconv.ParseFloat(fields[2], 64)
			out.Load1 = roundTo(out.Load1, 2)
			out.Load5 = roundTo(out.Load5, 2)
			out.Load15 = roundTo(out.Load15, 2)
		}
	}
}

func parseProcStat(raw []byte) (cpuCounters, int, bool) {
	sc := bufio.NewScanner(strings.NewReader(string(raw)))
	var agg cpuCounters
	cores := 0
	found := false
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 4 || !strings.HasPrefix(fields[0], "cpu") {
			continue
		}
		if fields[0] != "cpu" {
			cores++
			continue
		}
		if parseCPUFields(fields[1:], &agg) {
			found = true
		}
	}
	return agg, cores, found
}

func parseCPUFields(fields []string, out *cpuCounters) bool {
	if len(fields) < 4 {
		return false
	}
	vals := make([]uint64, 0, 8)
	for i := 0; i < len(fields) && i < 8; i++ {
		v, err := strconv.ParseUint(fields[i], 10, 64)
		if err != nil {
			return false
		}
		vals = append(vals, v)
	}
	if len(vals) < 4 {
		return false
	}
	var total uint64
	for _, v := range vals {
		total += v
	}
	idle := vals[3]
	if len(vals) > 4 {
		idle += vals[4]
	}
	out.total = total
	out.idle = idle
	return true
}

func (c *hostMetricsCollector) collectMemory(out *hostSample) {
	raw, _, err := c.readFileFirst(c.hostPath("/proc/meminfo"), "/proc/meminfo")
	if err != nil {
		return
	}
	vals := map[string]int64{}
	for _, line := range strings.Split(string(raw), "\n") {
		colon := strings.Index(line, ":")
		if colon < 0 {
			continue
		}
		key := strings.TrimSpace(line[:colon])
		fields := strings.Fields(line[colon+1:])
		if len(fields) == 0 {
			continue
		}
		v, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil {
			continue
		}
		vals[key] = v
	}
	total := vals["MemTotal"]
	if total <= 0 {
		return
	}
	avail, ok := vals["MemAvailable"]
	if !ok {
		avail = vals["MemFree"] + vals["Buffers"] + vals["Cached"]
	}
	if avail < 0 {
		avail = 0
	}
	if avail > total {
		avail = total
	}
	out.MemTotalKB = total
	out.MemAvailableKB = avail
	out.CachedKB = vals["Cached"]
	if swapTotal := vals["SwapTotal"]; swapTotal > 0 {
		out.SwapTotalKB = swapTotal
		swapFree := vals["SwapFree"]
		if swapFree < swapTotal {
			out.SwapUsedKB = swapTotal - swapFree
		}
	}
}

func (c *hostMetricsCollector) collectUptime(out *hostSample) {
	raw, _, err := c.readFileFirst(c.hostPath("/proc/uptime"), "/proc/uptime")
	if err != nil {
		return
	}
	fields := strings.Fields(string(raw))
	if len(fields) > 0 {
		if f, err := strconv.ParseFloat(fields[0], 64); err == nil && f >= 0 {
			out.UptimeSec = int64(f)
		}
	}
}

func (c *hostMetricsCollector) collectStatic(out *hostSample) {
	if raw, _, err := c.readFileFirst(c.hostPath("/proc/cpuinfo"), "/proc/cpuinfo"); err == nil {
		out.CPUModel = parseCPUModel(string(raw))
	}
	if raw, _, err := c.readFileFirst(c.hostPath("/proc/sys/kernel/osrelease"), "/proc/sys/kernel/osrelease"); err == nil {
		out.Kernel = strings.TrimSpace(string(raw))
	}
	var osPaths []string
	if c.hostRoot != "" {
		osPaths = append(osPaths, filepath.Join(c.hostRoot, "etc/os-release"))
	}
	if !runningInContainer() {
		osPaths = append(osPaths, "/etc/os-release")
	}
	if raw, _, err := c.readFileFirst(osPaths...); err == nil {
		out.OSName = parseOSReleaseName(string(raw))
	}
}

func parseCPUModel(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		colon := strings.Index(line, ":")
		if colon < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:colon]))
		if key == "model name" || key == "hardware" || key == "processor" {
			v := strings.TrimSpace(line[colon+1:])
			if v == "" {
				continue
			}
			// ARM boards report "processor : 0" before Hardware; ignore bare numbers.
			if key == "processor" {
				if _, err := strconv.Atoi(v); err == nil {
					continue
				}
			}
			return v
		}
	}
	return ""
}

func parseOSReleaseName(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		if !strings.HasPrefix(line, "PRETTY_NAME=") {
			continue
		}
		v := strings.TrimSpace(strings.TrimPrefix(line, "PRETTY_NAME="))
		return strings.Trim(v, `"'`)
	}
	return ""
}

func (c *hostMetricsCollector) collectDisk(out *hostSample) {
	var path string
	switch {
	case c.hostRoot != "":
		path = c.hostRoot
	case runningInContainer():
		return // no host filesystem bound; don't report the container overlay
	default:
		path = "/"
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil || st.Blocks == 0 {
		return
	}
	bsize := uint64(st.Bsize)
	if int64(st.Bsize) <= 0 {
		return
	}
	total := st.Blocks * bsize
	free := st.Bavail * bsize
	if total < free {
		free = total
	}
	out.DiskMount = "/"
	out.DiskTotalBytes = total
	out.DiskFreeBytes = free
	out.DiskUsedBytes = total - free
	// statfs asks the mounted filesystem directly, so it stays accurate even
	// when the host /proc tree is not visible at /host/proc.
	out.DiskFS = fsTypeName(uint64(st.Type))
	if out.DiskFS == "" {
		out.DiskFS = detectRootFS(c.hostRoot)
	}
}

// Linux filesystem magic numbers from statfs(2).
func fsTypeName(magic uint64) string {
	switch magic {
	case 0xEF53:
		return "ext4"
	case 0x58465342:
		return "xfs"
	case 0x9123683E:
		return "btrfs"
	case 0x794C7630:
		return "overlay"
	case 0x01021994:
		return "tmpfs"
	case 0xF2F52010:
		return "f2fs"
	case 0x2FC12FC1:
		return "zfs"
	case 0x65735546:
		return "fuseblk"
	case 0x6969:
		return "nfs"
	case 0x4D44:
		return "vfat"
	case 0x5346544E:
		return "ntfs"
	default:
		return ""
	}
}

func detectRootFS(hostRoot string) string {
	path := "/proc/mounts"
	if hostRoot != "" {
		// Only trust the host's own mounts; the agent container's /proc/mounts
		// describes its overlay root, not the host filesystem.
		path = filepath.Join(hostRoot, "proc", "mounts")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 && fields[1] == "/" {
			return fields[2]
		}
	}
	return ""
}

func (c *hostMetricsCollector) readBoard() *BoardInfo {
	read := func(name string) string {
		path := c.sysPath("/class/dmi/id/" + name)
		raw, err := os.ReadFile(path)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(raw))
	}
	b := &BoardInfo{
		Vendor:  read("sys_vendor"),
		Board:   read("board_name"),
		Product: read("product_name"),
	}
	biosVendor := read("bios_vendor")
	biosVersion := read("bios_version")
	b.BIOS = strings.TrimSpace(strings.Join([]string{biosVendor, biosVersion}, " "))
	if b.Vendor == "" && b.Board == "" && b.Product == "" && b.BIOS == "" {
		return nil
	}
	return b
}

func roundTo(v float64, places int) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	p := math.Pow10(places)
	return math.Round(v*p) / p
}

func roundPct(v float64) float64 {
	if v < 0 {
		v = 0
	}
	if v > 100 {
		v = 100
	}
	return roundTo(v, 2)
}
