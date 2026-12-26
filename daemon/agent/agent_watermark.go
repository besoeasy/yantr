package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type persistedState struct {
	Seq     int64    `json:"seq"`
	SeenIDs []string `json:"seen_ids,omitempty"`
}

// New loads or creates the node identity and prepares the agent.
func (a *Agent) statePath() string {
	return filepath.Join(a.DataDir, "agent-state.json")
}

func (a *Agent) loadWatermark() {
	data, err := os.ReadFile(a.statePath())
	if err != nil {
		return
	}
	var ps persistedState
	if err := json.Unmarshal(data, &ps); err != nil {
		return
	}
	a.seq = ps.Seq
	for _, id := range ps.SeenIDs {
		if id != "" && !a.seen[id] {
			a.seen[id] = true
			a.seenOrder = append(a.seenOrder, id)
		}
	}
}

func (a *Agent) markProcessed(cmd Command) {
	a.mu.Lock()
	if cmd.Seq > a.seq {
		a.seq = cmd.Seq
	}
	if cmd.ID != "" && !a.seen[cmd.ID] {
		a.seen[cmd.ID] = true
		a.seenOrder = append(a.seenOrder, cmd.ID)
		if len(a.seenOrder) > maxSeenIDs {
			drop := a.seenOrder[0]
			a.seenOrder = a.seenOrder[1:]
			delete(a.seen, drop)
		}
	}
	ps := persistedState{
		Seq:     a.seq,
		SeenIDs: append([]string(nil), a.seenOrder...),
	}
	a.mu.Unlock()
	if err := writeJSONAtomic(a.statePath(), ps); err != nil {
		a.logf("yantr: could not persist command watermark: %v", err)
	}
}
