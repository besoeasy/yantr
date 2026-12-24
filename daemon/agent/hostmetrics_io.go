package agent

import (
	"bufio"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// ---------------------------------------------------------------- diskstats

// Whole physical block devices only for the aggregate counters. Partitions are
// already included in their parent device counters, and stacked devices (dm-,
// md) would double count.
var diskIODeviceRe = regexp.MustCompile(`^(nvme[0-9]+n[0-9]+|sd[a-z]+|vd[a-z]+|hd[a-z]+|xvd[a-z]+|mmcblk[0-9]+)$`)

// Per-device display keeps stacked filesystem targets because that is what
// iostat reports, and what actually holds the filesystem the operator cares
// about.
var diskIOReportRe = regexp.MustCompile(`^(nvme[0-9]+n[0-9]+|sd[a-z]+|vd[a-z]+|hd[a-z]+|xvd[a-z]+|mmcblk[0-9]+|md[0-9]+|dm-[0-9]+)$`)

type diskIOCounters struct {
	reads, writes           uint64
	readSectors, writeSects uint64
	ioTicks, inFlight       uint64
}

func summarizeDiskstats(raw string) (readBytes, writeBytes uint64) {
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 10 || !diskIODeviceRe.MatchString(fields[2]) {
			continue
		}
		rs, err1 := strconv.ParseUint(fields[5], 10, 64)
		ws, err2 := strconv.ParseUint(fields[9], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		readBytes += rs * 512
		writeBytes += ws * 512
	}
	return readBytes, writeBytes
}

func readDiskIOStats(raw []byte) (map[string]diskIOCounters, bool) {
	out := map[string]diskIOCounters{}
	sc := bufio.NewScanner(strings.NewReader(string(raw)))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 13 || !diskIOReportRe.MatchString(fields[2]) {
			continue
		}
		reads, err1 := strconv.ParseUint(fields[3], 10, 64)
		readSectors, err2 := strconv.ParseUint(fields[5], 10, 64)
		writes, err3 := strconv.ParseUint(fields[7], 10, 64)
		writeSectors, err4 := strconv.ParseUint(fields[9], 10, 64)
		inFlight, err5 := strconv.ParseUint(fields[11], 10, 64)
		ioTicks, err6 := strconv.ParseUint(fields[12], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil || err6 != nil {
			continue
		}
		out[fields[2]] = diskIOCounters{
			reads:       reads,
			writes:      writes,
			readSectors: readSectors,
			writeSects:  writeSectors,
			ioTicks:     ioTicks,
			inFlight:    inFlight,
		}
	}
	if err := sc.Err(); err != nil || len(out) == 0 {
		return nil, false
	}
	return out, true
}

func diskIORates(prev, cur map[string]diskIOCounters, elapsed float64) []DiskIOInfo {
	if len(prev) == 0 || elapsed <= 0 {
		return nil
	}
	out := make([]DiskIOInfo, 0, len(cur))
	for name, c := range cur {
		p, seen := prev[name]
		if !seen {
			continue
		}
		dRead := int64(c.readSectors) - int64(p.readSectors)
		dWrite := int64(c.writeSects) - int64(p.writeSects)
		dReads := int64(c.reads) - int64(p.reads)
		dWrites := int64(c.writes) - int64(p.writes)
		dTicks := int64(c.ioTicks) - int64(p.ioTicks)
		if dRead < 0 || dWrite < 0 || dReads < 0 || dWrites < 0 || dTicks < 0 {
			continue
		}
		util := 0.0
		if elapsedMs := elapsed * 1000; elapsedMs > 0 && dTicks > 0 {
			util = math.Min(float64(dTicks)/elapsedMs*100, 100)
		}
		out = append(out, DiskIOInfo{
			Device:       name,
			ReadBps:      roundTo(float64(dRead)*512/elapsed, 0),
			WriteBps:     roundTo(float64(dWrite)*512/elapsed, 0),
			ReadsPerSec:  roundTo(float64(dReads)/elapsed, 1),
			WritesPerSec: roundTo(float64(dWrites)/elapsed, 1),
			UtilPct:      roundPct(util),
			InFlight:     c.inFlight,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		ti := out[i].ReadBps + out[i].WriteBps
		tj := out[j].ReadBps + out[j].WriteBps
		if ti != tj {
			return ti > tj
		}
		return out[i].Device < out[j].Device
	})
	if len(out) > 8 {
		out = out[:8]
	}
	return out
}

func (c *hostMetricsCollector) collectDiskIO(out *hostSample, now time.Time) {
	raw, _, err := c.readFileFirst(c.hostPath("/proc/diskstats"), "/proc/diskstats")
	if err != nil {
		return
	}
	out.DiskReadBytes, out.DiskWriteBytes = summarizeDiskstats(string(raw))
	counters, ok := readDiskIOStats(raw)
	if !ok {
		return
	}
	c.mu.Lock()
	prev, prevAt := c.prevDiskIO, c.prevDiskIOAt
	c.prevDiskIO, c.prevDiskIOAt = counters, now
	c.mu.Unlock()
	if prev != nil {
		elapsed := now.Sub(prevAt).Seconds()
		if elapsed > 0 {
			out.DiskIODevices = diskIORates(prev, counters, elapsed)
		}
	}
}

// ---------------------------------------------------------------- filesystems

var skipFSTypes = map[string]bool{
	"tmpfs": true, "devtmpfs": true, "devfs": true, "proc": true, "sysfs": true,
	"cgroup": true, "cgroup2": true, "overlay": true, "squashfs": true,
	"securityfs": true, "pstore": true, "debugfs": true, "tracefs": true,
	"configfs": true, "fusectl": true, "mqueue": true, "hugetlbfs": true,
	"bpf": true, "autofs": true, "binfmt_misc": true, "nsfs": true,
	"vfat": true, "msdos": true, "devpts": true, "efivarfs": true,
	"ramfs": true, "rpc_pipefs": true, "selinuxfs": true, "swap": true,
	"9p": true, "udf": true, "iso9660": true, "binder": true,
}

func isSkipFSType(fsType string) bool {
	return skipFSTypes[fsType] || strings.HasPrefix(fsType, "fuse.")
}

type mountEntry struct {
	device string
	target string
	fsType string
}

func reportableMount(e mountEntry) bool {
	if isSkipFSType(e.fsType) {
		return false
	}
	dev := e.device
	return strings.HasPrefix(dev, "/dev/") || strings.Contains(dev, "/") || e.fsType == "zfs"
}

func parseMounts(raw string) []mountEntry {
	out := make([]mountEntry, 0, 8)
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		out = append(out, mountEntry{device: fields[0], target: fields[1], fsType: fields[2]})
	}
	return out
}

func mountLabel(target, hostRoot string) string {
	if hostRoot == "" {
		return target
	}
	if rel := strings.TrimPrefix(target, hostRoot); rel != target && (rel == "" || strings.HasPrefix(rel, "/")) {
		if rel == "" {
			return "/"
		}
		return rel
	}
	return target
}

func (c *hostMetricsCollector) collectDisks(out *hostSample) {
	if c.hostRoot == "" && runningInContainer() {
		return
	}
	raw, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return
	}
	mounts := parseMounts(string(raw))
	seen := map[uint64]bool{}
	disks := make([]DiskUsageInfo, 0, 4)
	for _, m := range mounts {
		if !reportableMount(m) {
			continue
		}
		var st syscall.Statfs_t
		if err := syscall.Statfs(m.target, &st); err != nil || st.Blocks == 0 {
			continue
		}
		fi, err := os.Stat(m.target)
		if err != nil {
			continue
		}
		if sys, ok := fi.Sys().(*syscall.Stat_t); ok {
			if seen[sys.Dev] {
				continue
			}
			seen[sys.Dev] = true
		}
		bsize := uint64(st.Bsize)
		if int64(st.Bsize) <= 0 {
			continue
		}
		total := st.Blocks * bsize
		free := st.Bavail * bsize
		if total < free {
			free = total
		}
		used := total - free
		usedPct := 0.0
		if total > 0 {
			usedPct = float64(used) / float64(total) * 100
		}
		disks = append(disks, DiskUsageInfo{
			Mount:      mountLabel(m.target, c.hostRoot),
			FSType:     m.fsType,
			UsedPct:    roundPct(usedPct),
			TotalBytes: total,
			UsedBytes:  used,
			FreeBytes:  free,
		})
	}
	sort.SliceStable(disks, func(i, j int) bool {
		if (disks[i].Mount == "/" || disks[j].Mount == "/") && disks[i].Mount != disks[j].Mount {
			return disks[i].Mount == "/"
		}
		return disks[i].TotalBytes > disks[j].TotalBytes
	})
	if len(disks) > 6 {
		disks = disks[:6]
	}
	if len(disks) > 0 {
		out.Disks = disks
	}
}

// ---------------------------------------------------------------- network

type netCounters struct {
	rx, tx uint64
}

func skipNetInterface(name string) bool {
	if name == "" || name == "lo" {
		return true
	}
	for _, prefix := range []string{"veth", "podman", "br-", "virbr", "docker", "cni", "flannel", "tun", "tap", "vxlan", "wg"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func readNetDev(raw string) (map[string]netCounters, bool) {
	out := map[string]netCounters{}
	for _, line := range strings.Split(raw, "\n") {
		colon := strings.Index(line, ":")
		if colon < 0 {
			continue
		}
		name := strings.TrimSpace(line[:colon])
		if name == "" || strings.ContainsAny(name, " \t") {
			continue
		}
		cols := strings.Fields(line[colon+1:])
		if len(cols) < 9 {
			continue
		}
		rx, err1 := strconv.ParseUint(cols[0], 10, 64)
		tx, err2 := strconv.ParseUint(cols[8], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		out[name] = netCounters{rx: rx, tx: tx}
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

func (c *hostMetricsCollector) readNetLink(iface string) (speedMbps int, duplex, operState string) {
	if raw, err := os.ReadFile(c.sysPath("/class/net/" + iface + "/speed")); err == nil {
		if v, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && v > 0 {
			speedMbps = v
		}
	}
	if raw, err := os.ReadFile(c.sysPath("/class/net/" + iface + "/duplex")); err == nil {
		duplex = strings.TrimSpace(string(raw))
	}
	if raw, err := os.ReadFile(c.sysPath("/class/net/" + iface + "/operstate")); err == nil {
		operState = strings.TrimSpace(string(raw))
	}
	return speedMbps, duplex, operState
}

func (c *hostMetricsCollector) collectNetwork(out *hostSample, now time.Time) {
	raw, _, err := c.readFileFirst(c.hostPath("/proc/net/dev"), "/proc/net/dev")
	if err != nil {
		return
	}
	counters, ok := readNetDev(string(raw))
	if !ok {
		return
	}
	c.mu.Lock()
	prev, prevAt := c.prevNet, c.prevNetAt
	c.prevNet, c.prevNetAt = counters, now
	c.mu.Unlock()
	elapsed := 0.0
	if prev != nil && !prevAt.IsZero() {
		elapsed = now.Sub(prevAt).Seconds()
	}
	names := make([]string, 0, len(counters))
	for name := range counters {
		if skipNetInterface(name) {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	var rxTotal, txTotal uint64
	ifaces := make([]NetInterface, 0, len(names))
	for _, name := range names {
		cur := counters[name]
		rxTotal += cur.rx
		txTotal += cur.tx
		iface := NetInterface{Name: name, RxBytes: cur.rx, TxBytes: cur.tx}
		if p, seen := prev[name]; seen && elapsed > 0 {
			if cur.rx >= p.rx {
				iface.RxBps = roundTo(float64(cur.rx-p.rx)/elapsed, 0)
			}
			if cur.tx >= p.tx {
				iface.TxBps = roundTo(float64(cur.tx-p.tx)/elapsed, 0)
			}
		}
		iface.SpeedMbps, iface.Duplex, iface.OperState = c.readNetLink(name)
		ifaces = append(ifaces, iface)
	}
	if len(ifaces) > 8 {
		ifaces = ifaces[:8]
	}
	out.NetRxBytes = rxTotal
	out.NetTxBytes = txTotal
	out.NetInterfaces = ifaces
}

// ---------------------------------------------------------------- VM activity

const pageSize = 4096

type vmCounters struct {
	pswpin, pswpout  uint64
	dirty, writeback uint64
}

func readVMStat(raw []byte) (vmCounters, bool) {
	var out vmCounters
	fields := map[string]uint64{}
	for _, line := range strings.Split(string(raw), "\n") {
		parts := strings.Fields(line)
		if len(parts) != 2 {
			continue
		}
		if v, err := strconv.ParseUint(parts[1], 10, 64); err == nil {
			fields[parts[0]] = v
		}
	}
	pin, ok := fields["pswpin"]
	if !ok {
		return out, false
	}
	pout, ok := fields["pswpout"]
	if !ok {
		return out, false
	}
	out = vmCounters{
		pswpin:    pin,
		pswpout:   pout,
		dirty:     fields["nr_dirty"] * pageSize,
		writeback: fields["nr_writeback"] * pageSize,
	}
	return out, true
}

func vmRates(prev, cur vmCounters, elapsed float64) (inBps, outBps float64) {
	if elapsed <= 0 {
		return 0, 0
	}
	dIn := int64(cur.pswpin) - int64(prev.pswpin)
	dOut := int64(cur.pswpout) - int64(prev.pswpout)
	if dIn < 0 || dOut < 0 {
		return 0, 0
	}
	return float64(dIn) * pageSize / elapsed, float64(dOut) * pageSize / elapsed
}

func (c *hostMetricsCollector) collectVM(out *hostSample, now time.Time) {
	raw, _, err := c.readFileFirst(c.hostPath("/proc/vmstat"), "/proc/vmstat")
	if err != nil {
		return
	}
	cur, ok := readVMStat(raw)
	if !ok {
		return
	}
	c.mu.Lock()
	prev, prevAt := c.prevVM, c.prevVMAt
	hasPrev := !prevAt.IsZero()
	c.prevVM, c.prevVMAt = cur, now
	c.mu.Unlock()
	vm := &VMInfo{DirtyBytes: cur.dirty, WritebackBytes: cur.writeback}
	if hasPrev {
		if elapsed := now.Sub(prevAt).Seconds(); elapsed > 0 {
			in, outRate := vmRates(prev, cur, elapsed)
			vm.Ready = true
			vm.SwapInBps = roundTo(in, 0)
			vm.SwapOutBps = roundTo(outRate, 0)
		}
	}
	out.VM = vm
}

// seedIOBaselines warms the first reading so a brand new agent reports rates
// on its first published state instead of waiting a full sample interval.
func (c *hostMetricsCollector) seedIOBaselines(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if raw, _, err := c.readFileFirst(c.hostPath("/proc/diskstats"), "/proc/diskstats"); err == nil {
		if counters, ok := readDiskIOStats(raw); ok {
			c.prevDiskIO, c.prevDiskIOAt = counters, now
		}
	}
	if raw, _, err := c.readFileFirst(c.hostPath("/proc/net/dev"), "/proc/net/dev"); err == nil {
		if counters, ok := readNetDev(string(raw)); ok {
			c.prevNet, c.prevNetAt = counters, now
		}
	}
	if raw, _, err := c.readFileFirst(c.hostPath("/proc/vmstat"), "/proc/vmstat"); err == nil {
		if counters, ok := readVMStat(raw); ok {
			c.prevVM, c.prevVMAt = counters, now
		}
	}
}
