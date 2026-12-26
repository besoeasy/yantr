package agent

import (
	"os"
	"path/filepath"
	"sync"
	"time"
)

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
