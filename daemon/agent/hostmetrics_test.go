package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestParseProcStat(t *testing.T) {
	raw := []byte("cpu  100 20 30 400 50 6 7 8 0 0\ncpu0 50 10 15 200 25 3 4 4 0 0\ncpu1 50 10 15 200 25 3 3 4 0 0\nintr 12345\n")
	cur, cores, ok := parseProcStat(raw)
	if !ok {
		t.Fatal("expected cpu line to parse")
	}
	if cores != 2 {
		t.Fatalf("cores = %d, want 2", cores)
	}
	// user+nice+system+idle+iowait+irq+softirq+steal = 621, idle+iowait = 450
	if cur.total != 621 || cur.idle != 450 {
		t.Fatalf("counters = %+v, want total=621 idle=450", cur)
	}
}

func TestParseProcStatRejectsGarbage(t *testing.T) {
	if _, _, ok := parseProcStat([]byte("cpu not numbers\n")); ok {
		t.Fatal("expected parse failure")
	}
}

func TestCPUModelAndOSName(t *testing.T) {
	cpuinfo := "processor\t: 0\nmodel name\t: AMD Ryzen 9 7900X 12-Core Processor\n"
	if got := parseCPUModel(cpuinfo); got != "AMD Ryzen 9 7900X 12-Core Processor" {
		t.Fatalf("cpu model = %q", got)
	}
	arm := "processor\t: 0\nHardware\t: BCM2711\n"
	if got := parseCPUModel(arm); got != "BCM2711" {
		t.Fatalf("arm cpu model = %q", got)
	}
	osRelease := "NAME=\"Debian GNU/Linux\"\nPRETTY_NAME=\"Debian GNU/Linux 12 (bookworm)\"\n"
	if got := parseOSReleaseName(osRelease); got != "Debian GNU/Linux 12 (bookworm)" {
		t.Fatalf("os name = %q", got)
	}
}

func TestSummarizeDiskstatsSkipsPartitionsAndStackedDevices(t *testing.T) {
	raw := `   8       0 sda 100 0 200 0 50 0 300 0 0 0 0 0 0 0 0
   8       1 sda1 90 0 180 0 40 0 250 0 0 0 0 0 0 0 0
 259       0 nvme0n1 20 0 40 0 10 0 50 0 0 0 0 0 0 0 0
 253       0 dm-0 1000 0 4000 0 1000 0 5000 0 0 0 0 0 0 0
   9       0 md0 10 0 20 0 10 0 20 0 0 0 0 0 0 0 0
`
	read, write := summarizeDiskstats(raw)
	// sda 200 sectors read/300 written + nvme0n1 40/50, times 512 bytes.
	if read != (240*512) || write != (350*512) {
		t.Fatalf("read=%d write=%d, want %d/%d", read, write, 240*512, 350*512)
	}
}

func TestSkipNetInterface(t *testing.T) {
	skip := []string{"lo", "veth1234", "podman0", "br-abc", "docker0", "cni0", "tun0", "wg0"}
	for _, name := range skip {
		if !skipNetInterface(name) {
			t.Errorf("expected %q to be skipped", name)
		}
	}
	for _, name := range []string{"eth0", "enp4s0", "wlan0", "wlp2s0"} {
		if skipNetInterface(name) {
			t.Errorf("expected %q to be kept", name)
		}
	}
}

func TestDetectRootFSReadsHostMounts(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "proc"), 0o755); err != nil {
		t.Fatal(err)
	}
	mounts := "sysfs /sys sysfs rw 0 0\n/dev/nvme0n1p2 / ext4 rw,relatime 0 0\n"
	if err := os.WriteFile(filepath.Join(root, "proc", "mounts"), []byte(mounts), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := detectRootFS(root); got != "ext4" {
		t.Fatalf("root fs = %q, want ext4", got)
	}
}

func TestCollectStaticUsesHostOSReleaseOnly(t *testing.T) {
	t.Setenv("container", "podman")
	root := t.TempDir()
	c := &hostMetricsCollector{hostRoot: root}
	var out hostSample
	c.collectStatic(&out)
	if out.OSName != "" {
		t.Fatalf("missing host os-release leaked container OS %q", out.OSName)
	}
	if err := os.MkdirAll(filepath.Join(root, "etc"), 0o755); err != nil {
		t.Fatal(err)
	}
	release := "PRETTY_NAME=\"Host Linux 1\"\n"
	if err := os.WriteFile(filepath.Join(root, "etc", "os-release"), []byte(release), 0o644); err != nil {
		t.Fatal(err)
	}
	c.collectStatic(&out)
	if out.OSName != "Host Linux 1" {
		t.Fatalf("host OS name = %q, want Host Linux 1", out.OSName)
	}
}

func TestHostMetricsCollect(t *testing.T) {
	c := newHostMetricsCollector()
	sample := c.collect()
	if sample.CPUs <= 0 {
		t.Fatalf("CPUs = %d, want > 0", sample.CPUs)
	}
	if sample.MemTotalKB <= 0 {
		t.Fatalf("MemTotalKB = %d, want > 0", sample.MemTotalKB)
	}
}

func TestFSNameAndHostOnlyRootFS(t *testing.T) {
	if got := fsTypeName(0x794c7630); got != "overlay" {
		t.Fatalf("overlay magic = %q", got)
	}
	if got := fsTypeName(0xEF53); got != "ext4" {
		t.Fatalf("ext4 magic = %q", got)
	}
	if got := detectRootFS(t.TempDir()); got != "" {
		t.Fatalf("missing host mounts should not fall back to container mounts, got %q", got)
	}
}

func TestDiskIODeviceRatesAndUtilization(t *testing.T) {
	prevRaw := `   8       0 sda 100 0 200 0 50 0 300 0 10 100 0 0 0 0
   8       1 sda1 90 0 180 0 40 0 250 0 0 0 0 0 0 0
 259       0 nvme0n1 20 0 40 0 10 0 50 0 0 0 0 0 0 0
 253       0 dm-0 1000 0 4000 0 1000 0 5000 0 0 0 0 0 0 0
   9       0 md0 10 0 20 0 10 0 20 0 0 0 0 0 0 0
`
	curRaw := `   8       0 sda 110 0 300 0 60 0 400 0 20 600 3 0 0 0
 259       0 nvme0n1 24 0 60 0 12 0 70 0 5 300 1 0 0 0
 253       0 dm-0 1010 0 4100 0 1010 0 5100 0 20 800 2 0 0 0
   9       0 md0 12 0 30 0 12 0 30 0 4 200 1 0 0 0
`
	prev, ok := readDiskIOStats([]byte(prevRaw))
	if !ok {
		t.Fatal("previous diskstats did not parse")
	}
	if _, hasPartition := prev["sda1"]; hasPartition {
		t.Fatal("partition sda1 should be skipped")
	}
	cur, ok := readDiskIOStats([]byte(curRaw))
	if !ok {
		t.Fatal("current diskstats did not parse")
	}
	rates := diskIORates(prev, cur, 2)
	if len(rates) != 4 {
		t.Fatalf("rates = %#v, want sda, nvme0n1, dm-0 and md0", rates)
	}
	byDev := map[string]DiskIOInfo{}
	for _, r := range rates {
		byDev[r.Device] = r
	}
	sda := byDev["sda"]
	if sda.ReadBps != (100*512)/2 || sda.WriteBps != (100*512)/2 {
		t.Fatalf("sda rates = %+v", sda)
	}
	if sda.ReadsPerSec != 5 || sda.WritesPerSec != 5 {
		t.Fatalf("sda iops = %+v", sda)
	}
	if sda.UtilPct != 25 || sda.InFlight != 20 {
		t.Fatalf("sda util/inflight = %+v", sda)
	}
	if rates[0].Device != "dm-0" {
		t.Fatalf("busiest device = %s, want dm-0", rates[0].Device)
	}
}

func TestVMStatRatesAndDirtyPages(t *testing.T) {
	raw := []byte("pswpin 10\npswpout 20\nnr_dirty 5\nnr_writeback 2\n")
	cur, ok := readVMStat(raw)
	if !ok {
		t.Fatal("vmstat did not parse")
	}
	if cur.dirty != 5*pageSize || cur.writeback != 2*pageSize {
		t.Fatalf("vmstat dirty/writeback = %+v", cur)
	}
	prev := cur
	cur.pswpin += 4
	cur.pswpout += 2
	in, out := vmRates(prev, cur, 2)
	if in != 2*pageSize || out != 1*pageSize {
		t.Fatalf("vm rates in=%v out=%v", in, out)
	}
	if _, ok := readVMStat([]byte("nr_dirty 1\n")); ok {
		t.Fatal("vmstat without swap counters should be rejected")
	}
}

func TestPressureParsingAndCollect(t *testing.T) {
	raw := "some avg10=1.50 avg60=0.75 avg300=0.25 total=12345\nfull avg10=0.10 avg60=0.05 avg300=0.01 total=678\n"
	entry, err := readPressureFile(writeTempFile(t, raw))
	if err != nil {
		t.Fatal(err)
	}
	if entry.SomeAvg10 != 1.5 || entry.SomeAvg60 != 0.75 || entry.SomeAvg300 != 0.25 || entry.SomeTotal != 12345 {
		t.Fatalf("some = %+v", entry)
	}
	if entry.FullAvg10 != 0.1 || entry.FullTotal != 678 {
		t.Fatalf("full = %+v", entry)
	}

	root := t.TempDir()
	writeTempFileAt(t, filepath.Join(root, "proc", "pressure", "cpu"), raw)
	writeTempFileAt(t, filepath.Join(root, "proc", "pressure", "memory"), raw)
	// Keep the test isolated from the host's /proc/pressure/io fallback.
	writeTempFileAt(t, filepath.Join(root, "proc", "pressure", "io"), "")
	c := &hostMetricsCollector{hostRoot: root}
	var out hostSample
	c.collectPressure(&out)
	if out.Pressure == nil || !out.Pressure.Ready {
		t.Fatal("expected pressure to be collected")
	}
	if out.Pressure.CPU.SomeAvg10 != 1.5 || out.Pressure.IO.Ready || out.Pressure.IO.SomeAvg10 != 0 {
		t.Fatalf("pressure = %+v", out.Pressure)
	}
}

func TestCollectSensorsPairsSlotsAndFindsExtremes(t *testing.T) {
	root := t.TempDir()
	chip := filepath.Join(root, "class", "hwmon", "hwmon0")
	writeTempFileAt(t, filepath.Join(chip, "name"), "nct6775\n")
	writeTempFileAt(t, filepath.Join(chip, "temp1_input"), "45000\n")
	writeTempFileAt(t, filepath.Join(chip, "temp1_label"), "Package id 0\n")
	writeTempFileAt(t, filepath.Join(chip, "temp1_crit"), "100000\n")
	writeTempFileAt(t, filepath.Join(chip, "fan1_input"), "1200\n")
	writeTempFileAt(t, filepath.Join(chip, "temp2_input"), "38000\n")
	writeTempFileAt(t, filepath.Join(chip, "fan2_input"), "900\n")
	zone := filepath.Join(root, "class", "thermal", "thermal_zone0")
	writeTempFileAt(t, filepath.Join(zone, "temp"), "47000\n")
	writeTempFileAt(t, filepath.Join(zone, "type"), "acpitz\n")
	writeTempFileAt(t, filepath.Join(zone, "trip_point_0_temp"), "90000\n")

	c := &hostMetricsCollector{sysRoot: root}
	var out hostSample
	c.collectSensors(&out)
	if out.TempC == nil || *out.TempC != 47 {
		t.Fatalf("hottest temp = %v, want 47", out.TempC)
	}
	if out.FanRPM == nil || *out.FanRPM != 1200 {
		t.Fatalf("fastest fan = %v, want 1200", out.FanRPM)
	}
	if len(out.Sensors) != 3 {
		t.Fatalf("sensors = %#v", out.Sensors)
	}
	paired := out.Sensors[0]
	if paired.Chip != "nct6775" || paired.Label != "Package id 0" || paired.TempC == nil || *paired.TempC != 45 ||
		paired.FanRPM == nil || *paired.FanRPM != 1200 || paired.TripC == nil || *paired.TripC != 100 {
		t.Fatalf("paired sensor = %+v", paired)
	}
	zoneSensor := out.Sensors[2]
	if zoneSensor.Chip != "acpitz" || zoneSensor.TripC == nil || *zoneSensor.TripC != 90 {
		t.Fatalf("thermal zone sensor = %+v", zoneSensor)
	}
}

func TestCollectGPUsReadsAmdgpuSysfs(t *testing.T) {
	root := t.TempDir()
	dev := filepath.Join(root, "class", "drm", "card0", "device")
	writeTempFileAt(t, filepath.Join(dev, "uevent"), "DRIVER=amdgpu\n")
	writeTempFileAt(t, filepath.Join(dev, "gpu_busy_percent"), "37\n")
	writeTempFileAt(t, filepath.Join(dev, "mem_info_vram_used"), "1024\n")
	writeTempFileAt(t, filepath.Join(dev, "mem_info_vram_total"), "4096\n")
	writeTempFileAt(t, filepath.Join(dev, "power1_average"), "25000000\n")
	writeTempFileAt(t, filepath.Join(dev, "hwmon", "hwmon0", "temp1_input"), "61000\n")
	writeTempFileAt(t, filepath.Join(dev, "hwmon", "hwmon0", "temp1_crit"), "100000\n")

	c := &hostMetricsCollector{sysRoot: root}
	var out hostSample
	c.collectGPUs(&out)
	if len(out.GPUs) != 1 {
		t.Fatalf("gpus = %#v", out.GPUs)
	}
	g := out.GPUs[0]
	if g.Card != "card0" || g.Driver != "amdgpu" || g.BusyPct == nil || *g.BusyPct != 37 {
		t.Fatalf("gpu identity/busy = %+v", g)
	}
	if g.VramUsedBytes != 1024 || g.VramTotalBytes != 4096 {
		t.Fatalf("gpu vram = %+v", g)
	}
	if g.PowerW == nil || *g.PowerW != 25 {
		t.Fatalf("gpu power = %+v", g.PowerW)
	}
	if g.TempC == nil || *g.TempC != 61 || g.TripC == nil || *g.TripC != 100 {
		t.Fatalf("gpu temp = %+v", g)
	}
}

func TestMountsAndNetHelpers(t *testing.T) {
	entries := parseMounts("sysfs /sys sysfs rw 0 0\n/dev/sda2 /host/data ext4 rw 0 0\nserver:/export /host/nfs nfs rw 0 0\n")
	if len(entries) != 3 {
		t.Fatalf("mounts = %+v", entries)
	}
	if reportableMount(entries[0]) {
		t.Fatal("sysfs should be skipped")
	}
	if !reportableMount(entries[1]) || !reportableMount(entries[2]) {
		t.Fatal("block and network mounts should be reported")
	}
	if got := mountLabel("/host/data", "/host"); got != "/data" {
		t.Fatalf("mount label = %q", got)
	}
	if got := mountLabel("/host", "/host"); got != "/" {
		t.Fatalf("root mount label = %q", got)
	}
	counters, ok := readNetDev("Inter-| Receive\n eth0: 100 1 2 3 4 5 6 7 200 8 9 0 0 0 0 0\nlo: 1 0 0 0 0 0 0 0 1 0 0 0 0 0 0 0\n")
	if !ok || counters["eth0"].rx != 100 || counters["eth0"].tx != 200 {
		t.Fatalf("net dev = %+v ok=%v", counters, ok)
	}
	if !skipNetInterface("lo") || skipNetInterface("eth0") {
		t.Fatal("skipNetInterface rules changed")
	}
}

func writeTempFile(t *testing.T, content string) string {
	t.Helper()
	return writeTempFileAt(t, filepath.Join(t.TempDir(), "file"), content)
}

func writeTempFileAt(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestHostInfoUsesConfiguredNodeName(t *testing.T) {
	a := &Agent{
		Name:    "node.example.com",
		metrics: newHostMetricsCollector(),
		Podman:  &fakePodman{},
	}
	if got := a.hostInfo(context.Background()).Hostname; got != "node.example.com" {
		t.Fatalf("hostInfo hostname = %q, want configured node name", got)
	}
}

func TestHostInfoReportsAutoUpdateMode(t *testing.T) {
	t.Setenv("AUTO_UPDATE", "registry")
	a := &Agent{
		Name:    "node.example.com",
		metrics: newHostMetricsCollector(),
		Podman:  &fakePodman{},
	}
	if got := a.hostInfo(context.Background()).AutoUpdate; got != "registry" {
		t.Fatalf("hostInfo auto-update = %q, want registry", got)
	}
}
