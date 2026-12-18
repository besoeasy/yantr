package agent

import (
	"encoding/json"
	"time"
	"unicode/utf8"

	"github.com/besoeasy/yantr/core/rabta"
)

const logsTruncatedPrefix = "[earlier output omitted to fit relay limit]\n"

// fitLogsResultEvent ensures an encrypted container.logs result fits within
// Rabta's 100,000-byte event envelope cap by trimming the oldest output only
// when the compressed, encrypted envelope would otherwise be rejected.
func (a *Agent) fitLogsResultEvent(labels []string, ttl time.Duration, result CommandResult, ev rabta.Event) (rabta.Event, error) {
	if encodedLen(ev) <= rabta.MaxEventBytes {
		return ev, nil
	}
	payload, ok := result.Result.(map[string]any)
	if !ok {
		return ev, nil
	}
	logs, ok := payload["logs"].(string)
	if !ok || logs == "" {
		return ev, nil
	}

	build := func(keepBytes int) (rabta.Event, int, error) {
		trimmed := logs
		if keepBytes < len(logs) {
			start := len(logs) - keepBytes
			for start < len(logs) && !utf8.RuneStart(logs[start]) {
				start++
			}
			trimmed = logsTruncatedPrefix + logs[start:]
		}
		nextPayload := map[string]any{}
		for k, v := range payload {
			nextPayload[k] = v
		}
		nextPayload["logs"] = trimmed
		nextResult := result
		nextResult.Result = nextPayload
		nextEv, err := a.buildEncryptedEvent(a.ID.PrivateKey, ResultCollection, labels, ttl, nextResult)
		if err != nil {
			return rabta.Event{}, 0, err
		}
		return nextEv, encodedLen(nextEv), nil
	}

	lo, hi := 0, len(logs)
	best := ev
	bestSet := false
	for lo <= hi {
		mid := (lo + hi) / 2
		cand, size, err := build(mid)
		if err != nil {
			return rabta.Event{}, err
		}
		if size <= rabta.MaxEventBytes {
			best = cand
			bestSet = true
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	if bestSet {
		return best, nil
	}
	return ev, nil
}

func encodedLen(ev rabta.Event) int {
	b, err := json.Marshal(ev)
	if err != nil {
		return 0
	}
	return len(b)
}
