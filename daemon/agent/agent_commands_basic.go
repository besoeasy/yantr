package agent

import "context"

func (a *Agent) handleBasicCommand(ctx context.Context, cmd Command) (any, bool, error) {
	switch cmd.Cmd {
	case "ping":
		return map[string]any{"pong": true, "node": a.ID.PubHex, "time": nowUnix()}, true, nil

	case "state.get":
		return a.Snapshot(ctx), true, nil

	case "history.get":
		var args HistoryQuery
		if hasOptionalArgs(cmd.Args) {
			if err := decodeArgs(cmd.Args, &args); err != nil {
				return nil, true, err
			}
		}
		return a.historySnapshot(args), true, nil

	default:
		return nil, false, nil
	}
}
