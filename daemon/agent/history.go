package agent

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// historyWindow is the durable retention for UI charts and cached ranges.
	historyWindow = 7 * 24 * time.Hour
	// historyRawWindow keeps fine-grained 5s readings in memory for live drill-in.
	historyRawWindow = 6 * time.Hour
	// historyRollupStep is the durable one-minute resolution persisted to disk.
	historyRollupStep   = time.Minute
	historyChunkDefault = 300
	historyChunkLimit   = 400
	historyDefaultStep  = 60
	historyDirName      = "history"
)

func historyMaxPoints() int {
	return int(historyWindow/historyRollupStep) + 1
}

func (a *Agent) historyDir() string {
	if a.DataDir == "" {
		return ""
	}
	return filepath.Join(a.DataDir, historyDirName)
}

func historyDayName(tsMs int64) string {
	return time.UnixMilli(tsMs).UTC().Format("2006-01-02") + ".jsonl"
}

func (a *Agent) initHistory(now time.Time) {
	dir := a.historyDir()
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		a.logf("yantr: history dir: %v", err)
		return
	}
	a.loadHistory(now)
}

// loadHistory restores the persisted one-minute rollups for the last 7 days.
func (a *Agent) loadHistory(now time.Time) {
	dir := a.historyDir()
	if dir == "" {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := now.Add(-historyWindow).UnixMilli()
	cutoffDay := time.UnixMilli(cutoff).UTC().Format("2006-01-02")
	stepMs := historyRollupStep.Milliseconds()
	byBucket := map[int64]HistorySample{}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".jsonl" {
			continue
		}
		day := strings.TrimSuffix(entry.Name(), ".jsonl")
		if day < cutoffDay {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
			continue
		}
		f, err := os.Open(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			var sample HistorySample
			if err := json.Unmarshal([]byte(line), &sample); err != nil {
				continue
			}
			if sample.T < cutoff {
				continue
			}
			bucket := sample.T / stepMs
			if prev, ok := byBucket[bucket]; !ok || sample.T >= prev.T {
				byBucket[bucket] = sample
			}
		}
		_ = f.Close()
	}
	if len(byBucket) == 0 {
		return
	}
	samples := make([]HistorySample, 0, len(byBucket))
	for _, sample := range byBucket {
		samples = append(samples, sample)
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i].T < samples[j].T })
	if len(samples) > historyMaxPoints() {
		samples = samples[len(samples)-historyMaxPoints():]
	}
	a.histMu.Lock()
	a.histRollup = samples
	a.histMu.Unlock()
}

func (a *Agent) appendHistoryRollup(sample HistorySample) {
	dir := a.historyDir()
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		a.logf("yantr: history dir: %v", err)
		return
	}
	line, err := json.Marshal(sample)
	if err != nil {
		return
	}
	path := filepath.Join(dir, historyDayName(sample.T))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		a.logf("yantr: history append: %v", err)
		return
	}
	_, writeErr := f.Write(append(line, '\n'))
	_ = f.Close()
	if writeErr != nil {
		a.logf("yantr: history append: %v", writeErr)
		return
	}
	a.pruneHistoryFiles(sample.T)
}

func (a *Agent) pruneHistoryFiles(nowMs int64) {
	dir := a.historyDir()
	if dir == "" {
		return
	}
	cutoffDay := time.UnixMilli(nowMs - historyWindow.Milliseconds()).UTC().Format("2006-01-02")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".jsonl" {
			continue
		}
		day := strings.TrimSuffix(entry.Name(), ".jsonl")
		if day < cutoffDay {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}

func historySampleFrom(m hostSample, t int64) HistorySample {
	sample := HistorySample{
		T:          t,
		CPU:        m.CPUPercent,
		Load1:      m.Load1,
		MemTotalKb: m.MemTotalKB,
		MemAvailKb: m.MemAvailableKB,
		DiskTotal:  m.DiskTotalBytes,
		DiskUsed:   m.DiskUsedBytes,
		NetRx:      m.NetRxBytes,
		NetTx:      m.NetTxBytes,
		DiskRead:   m.DiskReadBytes,
		DiskWrite:  m.DiskWriteBytes,
		TempC:      m.TempC,
		FanRPM:     m.FanRPM,
	}
	if m.Pressure != nil && m.Pressure.Ready {
		if m.Pressure.CPU.Ready {
			cpu := m.Pressure.CPU.SomeAvg10
			sample.PsiCpu = &cpu
		}
		if m.Pressure.Mem.Ready {
			mem := m.Pressure.Mem.SomeAvg10
			sample.PsiMem = &mem
		}
		if m.Pressure.IO.Ready {
			io := m.Pressure.IO.SomeAvg10
			sample.PsiIo = &io
		}
	}
	if m.VM != nil && m.VM.Ready {
		in := m.VM.SwapInBps
		out := m.VM.SwapOutBps
		sample.SwapInBps = &in
		sample.SwapOutBps = &out
	}
	return sample
}

// recordHistory appends one reading to the in-memory raw ring and updates the
// one-minute rollup. The previous minute is appended to today's JSONL file when
// a new minute begins, so a crash loses at most the in-progress minute.
func (a *Agent) recordHistory(m hostSample) {
	sample := historySampleFrom(m, time.Now().UnixMilli())
	rawLimit := int(historyRawWindow / metricsSampleInterval)
	minuteMs := historyRollupStep.Milliseconds()
	bucket := sample.T / minuteMs
	var finalized *HistorySample
	a.histMu.Lock()
	a.hist = append(a.hist, sample)
	if len(a.hist) > rawLimit {
		a.hist = a.hist[len(a.hist)-rawLimit:]
	}
	if len(a.histRollup) == 0 {
		a.histRollup = append(a.histRollup, sample)
	} else {
		lastIdx := len(a.histRollup) - 1
		lastBucket := a.histRollup[lastIdx].T / minuteMs
		switch {
		case bucket == lastBucket:
			a.histRollup[lastIdx] = sample
		case bucket > lastBucket:
			prev := a.histRollup[lastIdx]
			finalized = &prev
			a.histRollup = append(a.histRollup, sample)
		default:
			a.insertRollupLocked(sample, minuteMs)
		}
	}
	a.pruneHistoryLocked(sample.T)
	a.histMu.Unlock()
	if finalized != nil {
		a.appendHistoryRollup(*finalized)
	}
}

func (a *Agent) insertRollupLocked(sample HistorySample, minuteMs int64) {
	bucket := sample.T / minuteMs
	for i := 0; i < len(a.histRollup); i++ {
		b := a.histRollup[i].T / minuteMs
		if b == bucket {
			if sample.T >= a.histRollup[i].T {
				a.histRollup[i] = sample
			}
			return
		}
		if b > bucket {
			a.histRollup = append(a.histRollup, HistorySample{})
			copy(a.histRollup[i+1:], a.histRollup[i:])
			a.histRollup[i] = sample
			return
		}
	}
	a.histRollup = append(a.histRollup, sample)
}

func (a *Agent) pruneHistoryLocked(nowMs int64) {
	rollupCutoff := nowMs - historyWindow.Milliseconds()
	idx := 0
	for idx < len(a.histRollup) && a.histRollup[idx].T < rollupCutoff {
		idx++
	}
	if idx > 0 {
		a.histRollup = append(a.histRollup[:0], a.histRollup[idx:]...)
	}
	if max := historyMaxPoints(); len(a.histRollup) > max {
		a.histRollup = a.histRollup[len(a.histRollup)-max:]
	}
	rawCutoff := nowMs - historyRawWindow.Milliseconds()
	ridx := 0
	for ridx < len(a.hist) && a.hist[ridx].T < rawCutoff {
		ridx++
	}
	if ridx > 0 {
		a.hist = append(a.hist[:0], a.hist[ridx:]...)
	}
}

// historySnapshot returns a chunk of downsampled samples for [from, to].
func (a *Agent) historySnapshot(q HistoryQuery) HistoryChunk {
	nowMs := time.Now().UnixMilli()
	to := q.To
	if to <= 0 || to > nowMs {
		to = nowMs
	}
	earliest := nowMs - historyWindow.Milliseconds()
	from := q.From
	if from <= 0 || from < earliest {
		from = earliest
	}
	if from > to {
		from = to
	}
	step := q.Step
	if step <= 0 {
		step = historyDefaultStep
	}
	limit := q.Limit
	if limit <= 0 {
		limit = historyChunkDefault
	}
	if limit > historyChunkLimit {
		limit = historyChunkLimit
	}
	cursor := q.Cursor
	if cursor < 0 {
		cursor = 0
	}

	a.histMu.Lock()
	var source []HistorySample
	rollupStepSec := int(historyRollupStep / time.Second)
	if step < int64(rollupStepSec) && len(a.hist) > 0 {
		rawStart := a.hist[0].T
		for _, s := range a.hist {
			if s.T >= from && s.T <= to {
				source = append(source, s)
			}
		}
		if from < rawStart {
			rollupTo := rawStart - 1
			if rollupTo > to {
				rollupTo = to
			}
			if from <= rollupTo {
				for _, s := range a.histRollup {
					if s.T >= from && s.T <= rollupTo {
						source = append(source, s)
					}
				}
			}
		}
	} else {
		for _, s := range a.histRollup {
			if s.T >= from && s.T <= to {
				source = append(source, s)
			}
		}
	}
	a.histMu.Unlock()

	sort.SliceStable(source, func(i, j int) bool { return source[i].T < source[j].T })
	down := downsampleHistory(source, time.Duration(step)*time.Second)
	start := 0
	if cursor > 0 {
		for start < len(down) && down[start].T <= cursor {
			start++
		}
	}
	chunk := HistoryChunk{
		Samples: []HistorySample{},
		From:    from,
		To:      to,
		Step:    step,
	}
	if start >= len(down) {
		chunk.Complete = true
		return chunk
	}
	end := start + limit
	if end >= len(down) {
		end = len(down)
		chunk.Complete = true
	} else {
		chunk.Next = down[end-1].T
	}
	chunk.Samples = append(chunk.Samples, down[start:end]...)
	return chunk
}

// downsampleHistory keeps the newest sample of each bucket so a query returns
// one point per requested step instead of every raw reading.
func downsampleHistory(samples []HistorySample, step time.Duration) []HistorySample {
	stepMs := step.Milliseconds()
	if stepMs <= 0 {
		return samples
	}
	out := make([]HistorySample, 0, len(samples))
	bucket := int64(-1)
	for _, sample := range samples {
		b := sample.T / stepMs
		if b == bucket && len(out) > 0 {
			out[len(out)-1] = sample
			continue
		}
		bucket = b
		out = append(out, sample)
	}
	return out
}
