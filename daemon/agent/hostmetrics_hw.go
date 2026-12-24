package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	maxPlausibleFanRPM = 12000
	maxSensorReadings  = 8
	maxReportedGpus    = 2
)

// ---------------------------------------------------------------- sensors

func readCelsius(path string) (*float64, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	milli, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
	if err != nil {
		return nil, false
	}
	c := milli / 1000
	if c <= 0 || c >= 120 {
		return nil, false
	}
	return &c, true
}

// readThresholdC parses a board-shipped threshold (tempN_crit/tempN_max or a
// thermal trip point). Thresholds may legitimately sit above 100°C, so they
// get a wider plausible band than live readings.
func readThresholdC(path string) (*float64, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	milli, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
	if err != nil {
		return nil, false
	}
	c := milli / 1000
	if c <= 0 || c > 250 {
		return nil, false
	}
	return &c, true
}

func readLabel(path string) (string, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	label := strings.TrimSpace(string(raw))
	if label == "" {
		return "", false
	}
	return label, true
}

func globSlots(dir, pattern string) []string {
	paths, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil {
		return nil
	}
	return paths
}

func slotIndex(path string) int {
	base := strings.TrimSuffix(filepath.Base(path), "_input")
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, base)
	n, _ := strconv.Atoi(digits)
	return n
}

func (c *hostMetricsCollector) collectSensors(out *hostSample) {
	all := []SensorInfo{}

	chips, _ := filepath.Glob(c.sysPath("/class/hwmon/hwmon*"))
	for _, chipDir := range chips {
		chip := filepath.Base(chipDir)
		if raw, err := os.ReadFile(filepath.Join(chipDir, "name")); err == nil && strings.TrimSpace(string(raw)) != "" {
			chip = strings.TrimSpace(string(raw))
		}
		temps := map[int]*float64{}
		labels := map[int]string{}
		fans := map[int]*float64{}
		trips := map[int]*float64{}
		for _, path := range globSlots(chipDir, "temp*_input") {
			n := slotIndex(path)
			if c, ok := readCelsius(path); ok {
				temps[n] = c
			}
			if label, ok := readLabel(strings.TrimSuffix(path, "_input") + "_label"); ok {
				labels[n] = label
			}
			if trip, ok := readThresholdC(filepath.Join(chipDir, fmt.Sprintf("temp%d_crit", n))); ok {
				trips[n] = trip
			} else if trip, ok := readThresholdC(filepath.Join(chipDir, fmt.Sprintf("temp%d_max", n))); ok {
				trips[n] = trip
			}
		}
		for _, path := range globSlots(chipDir, "fan*_input") {
			n := slotIndex(path)
			raw, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			rpm, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
			if err != nil || rpm < 0 || rpm > maxPlausibleFanRPM {
				continue
			}
			val := rpm
			fans[n] = &val
		}
		for n, rpm := range fans {
			entry := SensorInfo{Chip: chip, FanRPM: rpm, TripC: trips[n]}
			if temp, ok := temps[n]; ok {
				entry.TempC = temp
				entry.Label = labels[n]
			}
			all = append(all, entry)
		}
		for n, temp := range temps {
			if _, paired := fans[n]; paired {
				continue
			}
			all = append(all, SensorInfo{Chip: chip, Label: labels[n], TempC: temp, TripC: trips[n]})
		}
	}

	zones, _ := filepath.Glob(c.sysPath("/class/thermal/thermal_zone*"))
	for _, zoneDir := range zones {
		temp, ok := readCelsius(filepath.Join(zoneDir, "temp"))
		if !ok {
			continue
		}
		name := filepath.Base(zoneDir)
		if raw, err := os.ReadFile(filepath.Join(zoneDir, "type")); err == nil && strings.TrimSpace(string(raw)) != "" {
			name = strings.TrimSpace(string(raw))
		}
		entry := SensorInfo{Chip: name, TempC: temp}
		for _, tripPath := range globSlots(zoneDir, "trip_point_*_temp") {
			if trip, ok := readThresholdC(tripPath); ok && (entry.TripC == nil || *trip > *entry.TripC) {
				entry.TripC = trip
			}
		}
		all = append(all, entry)
	}

	if len(all) == 0 {
		return
	}
	var hottest *float64
	var fastest *float64
	for _, s := range all {
		if s.TempC != nil && (hottest == nil || *s.TempC > *hottest) {
			hottest = s.TempC
		}
		if s.FanRPM != nil && (fastest == nil || *s.FanRPM > *fastest) {
			fastest = s.FanRPM
		}
	}
	out.TempC = hottest
	out.FanRPM = fastest

	sort.SliceStable(all, func(i, j int) bool {
		pi := all[i].TempC != nil && all[i].FanRPM != nil
		pj := all[j].TempC != nil && all[j].FanRPM != nil
		if pi != pj {
			return pi
		}
		ti, tj := sensorTemp(all[i]), sensorTemp(all[j])
		if ti != tj {
			return ti > tj
		}
		fi, fj := sensorFan(all[i]), sensorFan(all[j])
		if fi != fj {
			return fi > fj
		}
		return all[i].Chip < all[j].Chip
	})
	if len(all) > maxSensorReadings {
		all = all[:maxSensorReadings]
	}
	out.Sensors = all
}

func sensorTemp(s SensorInfo) float64 {
	if s.TempC == nil {
		return -1
	}
	return *s.TempC
}

func sensorFan(s SensorInfo) float64 {
	if s.FanRPM == nil {
		return -1
	}
	return *s.FanRPM
}

// ---------------------------------------------------------------- pressure

func (c *hostMetricsCollector) collectPressure(out *hostSample) {
	p := &PressureInfo{}
	targets := []struct {
		path string
		dst  *PressureEntry
	}{
		{"/proc/pressure/cpu", &p.CPU},
		{"/proc/pressure/memory", &p.Mem},
		{"/proc/pressure/io", &p.IO},
	}
	parsed := 0
	for _, t := range targets {
		raw, _, err := c.readFileFirst(c.hostPath(t.path), t.path)
		if err != nil {
			continue
		}
		entry, ok := parsePressure(raw)
		if !ok {
			continue
		}
		*t.dst = entry
		parsed++
	}
	if parsed == 0 {
		return
	}
	p.Ready = true
	out.Pressure = p
}

func readPressureFile(path string) (PressureEntry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return PressureEntry{}, err
	}
	entry, ok := parsePressure(raw)
	if !ok {
		return PressureEntry{}, os.ErrNotExist
	}
	return entry, nil
}

func parsePressure(raw []byte) (PressureEntry, bool) {
	e := PressureEntry{Ready: true}
	found := false
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		kind := fields[0]
		avg10, avg60, avg300, total, ok := parsePressureFields(fields[1:])
		if !ok {
			continue
		}
		switch kind {
		case "some":
			e.SomeAvg10, e.SomeAvg60, e.SomeAvg300, e.SomeTotal = avg10, avg60, avg300, total
			found = true
		case "full":
			e.FullAvg10, e.FullAvg60, e.FullAvg300, e.FullTotal = avg10, avg60, avg300, total
			found = true
		}
	}
	if !found {
		return PressureEntry{}, false
	}
	return e, true
}

func parsePressureFields(fields []string) (a10, a60, a300 float64, total uint64, ok bool) {
	okCount := 0
	for _, f := range fields {
		kv := strings.SplitN(f, "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "avg10":
			if v, err := strconv.ParseFloat(kv[1], 64); err == nil {
				a10 = v
				okCount++
			}
		case "avg60":
			if v, err := strconv.ParseFloat(kv[1], 64); err == nil {
				a60 = v
				okCount++
			}
		case "avg300":
			if v, err := strconv.ParseFloat(kv[1], 64); err == nil {
				a300 = v
				okCount++
			}
		case "total":
			if v, err := strconv.ParseUint(kv[1], 10, 64); err == nil {
				total = v
				okCount++
			}
		}
	}
	return a10, a60, a300, total, okCount >= 4
}

// ---------------------------------------------------------------- GPUs

func readUintFile(path string) (uint64, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	v, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func readBusyPct(path string) *float64 {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
	if err != nil || v < 0 || v > 100 {
		return nil
	}
	return &v
}

func (c *hostMetricsCollector) readGpuTemp(devDir, driver string) (*float64, *float64) {
	temps, _ := filepath.Glob(filepath.Join(devDir, "hwmon", "hwmon*", "temp1_input"))
	if len(temps) == 0 && driver != "" {
		for _, chipDir := range globSlots(c.sysPath("/class/hwmon"), "hwmon*") {
			if raw, err := os.ReadFile(filepath.Join(chipDir, "name")); err == nil &&
				strings.TrimSpace(string(raw)) == driver {
				temps, _ = filepath.Glob(filepath.Join(chipDir, "temp1_input"))
				break
			}
		}
	}
	if len(temps) == 0 {
		return nil, nil
	}
	dir := filepath.Dir(temps[0])
	temp, _ := readCelsius(temps[0])
	var trip *float64
	if t, ok := readThresholdC(filepath.Join(dir, "temp1_crit")); ok {
		trip = t
	} else if t, ok := readThresholdC(filepath.Join(dir, "temp1_max")); ok {
		trip = t
	}
	return temp, trip
}

func readGpuPower(devDir string) *float64 {
	for _, name := range []string{"power1_average", "power1_input"} {
		v, ok := readUintFile(filepath.Join(devDir, name))
		if !ok {
			continue
		}
		watts := float64(v) / 1e6
		if watts < 0 || watts > 2000 {
			return nil
		}
		return &watts
	}
	return nil
}

func (c *hostMetricsCollector) collectGPUs(out *hostSample) {
	cards, _ := filepath.Glob(c.sysPath("/class/drm/card[0-9]*"))
	sort.Strings(cards)
	gpus := []GPUInfo{}
	for _, cardDir := range cards {
		if !isCardName(filepath.Base(cardDir)) {
			continue
		}
		devDir := filepath.Join(cardDir, "device")
		driver := ""
		if raw, err := os.ReadFile(filepath.Join(devDir, "uevent")); err == nil {
			for _, line := range strings.Split(string(raw), "\n") {
				if !strings.HasPrefix(line, "DRIVER=") {
					continue
				}
				if v := strings.TrimSpace(line[len("DRIVER="):]); v != "" && v != "unknown" {
					driver = v
				}
			}
		}
		busy := readBusyPct(filepath.Join(devDir, "gpu_busy_percent"))
		vramUsed, _ := readUintFile(filepath.Join(devDir, "mem_info_vram_used"))
		vramTotal, _ := readUintFile(filepath.Join(devDir, "mem_info_vram_total"))
		powerW := readGpuPower(devDir)
		if busy == nil && vramUsed == 0 && vramTotal == 0 && driver == "" && powerW == nil {
			continue
		}
		tempC, tripC := c.readGpuTemp(devDir, driver)
		gpus = append(gpus, GPUInfo{
			Card:           filepath.Base(cardDir),
			Driver:         driver,
			BusyPct:        busy,
			VramUsedBytes:  vramUsed,
			VramTotalBytes: vramTotal,
			PowerW:         powerW,
			TempC:          tempC,
			TripC:          tripC,
		})
		if len(gpus) == maxReportedGpus {
			break
		}
	}
	if len(gpus) > 0 {
		out.GPUs = gpus
	}
}

func isCardName(name string) bool {
	if !strings.HasPrefix(name, "card") {
		return false
	}
	digits := strings.TrimPrefix(name, "card")
	if digits == "" {
		return false
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
