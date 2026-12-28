package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

func (a *Agent) handleCommand(ctx context.Context, cmd Command) (any, error) {
	if res, ok, err := a.handleBasicCommand(ctx, cmd); ok {
		return res, err
	}
	switch cmd.Cmd {
	case "containers.list":
		list, err := a.Podman.Containers(ctx)
		if err != nil {
			return nil, err
		}
		if list == nil {
			list = []ContainerInfo{}
		}
		return list, nil

	case "container.start":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id, err := requireID(args.ID)
		if err != nil {
			return nil, err
		}
		runErr := a.Podman.Start(ctx, id)
		if runErr == nil {
			if stackID, service := a.stackServiceForContainer(ctx, id); stackID != "" {
				a.Stacks.MarkServiceStarted(stackID, service)
			}
		}
		return map[string]any{"id": id, "status": "started"}, runErr

	case "container.stop":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id, err := requireID(args.ID)
		if err != nil {
			return nil, err
		}
		runErr := a.Podman.Stop(ctx, id)
		if runErr == nil {
			if stackID, service := a.stackServiceForContainer(ctx, id); stackID != "" {
				a.Stacks.MarkServiceStopped(stackID, service)
			}
		}
		return map[string]any{"id": id, "status": "stopped"}, runErr

	case "container.restart":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id, err := requireID(args.ID)
		if err != nil {
			return nil, err
		}
		runErr := a.Podman.Restart(ctx, id)
		if runErr == nil {
			if stackID, service := a.stackServiceForContainer(ctx, id); stackID != "" {
				a.Stacks.MarkServiceStarted(stackID, service)
			}
		}
		return map[string]any{"id": id, "status": "restarted"}, runErr

	case "container.remove":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id, err := requireID(args.ID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": id, "status": "removed"}, a.Podman.Remove(ctx, id)

	case "container.logs":
		var args logsArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id, err := requireID(args.ID)
		if err != nil {
			return nil, err
		}
		logs, err := a.Podman.Logs(ctx, id, args.Tail, args.Timestamps)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": id, "logs": logs}, nil

	case "container.exec":
		var args execArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id, err := requireID(args.ID)
		if err != nil {
			return nil, err
		}
		command := strings.TrimSpace(args.Command)
		if command == "" {
			return nil, errors.New("missing command")
		}
		timeout := time.Duration(args.TimeoutSec) * time.Second
		return a.Podman.Exec(ctx, id, command, timeout)

	case "container.inspect":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id, err := requireID(args.ID)
		if err != nil {
			return nil, err
		}
		detail, err := a.Podman.Inspect(ctx, id)
		if err != nil {
			return nil, err
		}
		if detail.ID == "" {
			detail.ID = id
		}
		return detail, nil

	case "container.stats":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id, err := requireID(args.ID)
		if err != nil {
			return nil, err
		}
		stats, err := a.Podman.Stats(ctx, id)
		if err != nil {
			return nil, err
		}
		stats.ID = id
		return stats, nil

	case "stack.list":
		stacks, err := a.Stacks.List()
		if err != nil {
			return nil, err
		}
		if containers, err := a.Podman.Containers(ctx); err == nil {
			annotateStacks(stacks, containers)
		}
		return stacks, nil

	case "stack.validate":
		var args deployArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		if strings.TrimSpace(args.Compose) == "" {
			return nil, errors.New("compose content is required")
		}
		return a.Stacks.Validate(args.Compose)

	case "stack.get":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(args.ID)
		if id == "" {
			return nil, errors.New("stack id is required")
		}
		return a.Stacks.Files(id)

	case "stack.update":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(args.ID)
		if id == "" {
			return nil, errors.New("stack id is required")
		}
		a.beginOp(id, "update")
		info, err := a.Stacks.Update(ctx, id, a.appendOpLine)
		a.finishOp(info.ID, err)
		if err != nil {
			return nil, err
		}
		if containers, listErr := a.Podman.Containers(ctx); listErr == nil {
			one := []StackInfo{info}
			annotateStacks(one, containers)
			info = one[0]
		}
		return info, nil

	case "stack.deploy":
		var args deployArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		if strings.TrimSpace(args.Compose) == "" {
			return nil, errors.New("compose content is required")
		}
		a.beginOp(strings.TrimSpace(args.ID), "deploy")
		progress := a.appendOpLine
		deployOpts := DeployOptions{
			ExpiresIn:     args.ExpiresIn,
			PortOverrides: args.PortOverrides,
		}
		info, err := a.Stacks.Deploy(ctx, args.ID, args.Compose, args.Env, deployOpts, progress)
		a.finishOp(info.ID, err)
		if err != nil {
			return nil, err
		}
		if containers, listErr := a.Podman.Containers(ctx); listErr == nil {
			one := []StackInfo{info}
			annotateStacks(one, containers)
			info = one[0]
		}
		return info, nil

	case "stack.duplicate":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(args.ID)
		if id == "" {
			return nil, errors.New("stack id is required")
		}
		a.beginOp(id, "duplicate")
		info, err := a.Stacks.Duplicate(ctx, id, a.appendOpLine)
		a.finishOp(info.ID, err)
		if err != nil {
			return nil, err
		}
		if containers, listErr := a.Podman.Containers(ctx); listErr == nil {
			one := []StackInfo{info}
			annotateStacks(one, containers)
			info = one[0]
		}
		return info, nil

	case "stack.rename":
		var args renameStackArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		info, err := a.Stacks.Rename(args.ID, args.Name)
		if err != nil {
			return nil, err
		}
		if containers, listErr := a.Podman.Containers(ctx); listErr == nil {
			one := []StackInfo{info}
			annotateStacks(one, containers)
			info = one[0]
		}
		return info, nil

	case "stack.down":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		a.beginOp(strings.TrimSpace(args.ID), "down")
		out, err := a.Stacks.Down(ctx, strings.TrimSpace(args.ID), a.appendOpLine)
		a.finishOp(strings.TrimSpace(args.ID), err)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": args.ID, "output": out}, nil

	case "stack.up":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		a.beginOp(strings.TrimSpace(args.ID), "up")
		out, err := a.Stacks.Up(ctx, strings.TrimSpace(args.ID), a.appendOpLine)
		a.finishOp(strings.TrimSpace(args.ID), err)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": args.ID, "output": out}, nil

	case "stack.pull":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(args.ID)
		if id == "" {
			return nil, errors.New("stack id is required")
		}
		a.beginOp(id, "pull")
		out, err := a.Stacks.Pull(ctx, id, a.appendOpLine)
		a.finishOp(id, err)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": args.ID, "output": out}, nil

	case "stack.redeploy":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(args.ID)
		if id == "" {
			return nil, errors.New("stack id is required")
		}
		a.beginOp(id, "redeploy")
		if _, pullErr := a.Stacks.Pull(ctx, id, a.appendOpLine); pullErr != nil {
			a.finishOp(id, pullErr)
			return nil, pullErr
		}
		info, err := a.Stacks.Update(ctx, id, a.appendOpLine)
		a.finishOp(info.ID, err)
		if err != nil {
			return nil, err
		}
		if containers, listErr := a.Podman.Containers(ctx); listErr == nil {
			one := []StackInfo{info}
			annotateStacks(one, containers)
			info = one[0]
		}
		return info, nil

	case "stack.restart":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		a.beginOp(strings.TrimSpace(args.ID), "restart")
		out, err := a.Stacks.Restart(ctx, strings.TrimSpace(args.ID), a.appendOpLine)
		a.finishOp(strings.TrimSpace(args.ID), err)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": args.ID, "output": out}, nil

	case "stack.delete":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(args.ID)
		a.stopTunnelProc(id)
		a.dropTunnelToken(id)
		a.beginOp(id, "delete")
		out, err := a.Stacks.Delete(ctx, id, a.appendOpLine)
		a.finishOp(id, err)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": args.ID, "output": out}, nil

	case "proxy.set":
		var args proxySetArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		info, err := a.setProxy(ctx, args)
		if err != nil {
			return nil, err
		}
		return info, nil

	case "proxy.remove":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		if err := a.removeProxy(ctx, strings.TrimSpace(args.ID)); err != nil {
			return nil, err
		}
		return map[string]any{"id": args.ID, "status": "removed"}, nil

	case "volumes.list":
		return a.listVolumes(ctx)

	case "volumes.purge":
		protected := map[string]bool{}
		for volume := range a.browsers.snapshot() {
			protected[volume] = true
		}
		var args volumePurgeArgs
		if hasOptionalArgs(cmd.Args) {
			if err := decodeArgs(cmd.Args, &args); err != nil {
				return nil, err
			}
		}
		if len(args.Names) > 0 {
			return a.purgeSelectedVolumes(ctx, args.Names, protected), nil
		}
		return a.Podman.PurgeVolumes(ctx, protected)

	case "images.list":
		images, err := a.Podman.Images(ctx)
		if err != nil {
			return nil, err
		}
		if images == nil {
			images = []ImageInfo{}
		}
		return images, nil

	case "images.purge":
		var args imagePurgeArgs
		if hasOptionalArgs(cmd.Args) {
			if err := decodeArgs(cmd.Args, &args); err != nil {
				return nil, err
			}
		}
		if len(args.IDs) > 0 {
			return a.purgeSelectedImages(ctx, args.IDs), nil
		}
		return a.Podman.PurgeImages(ctx)

	case "images.remove":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(args.ID)
		if id == "" {
			return nil, errors.New("image id is required")
		}
		return a.Podman.RemoveImage(ctx, id)

	case "volumes.remove":
		var args struct {
			Name string `json:"name"`
		}
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		name := strings.TrimSpace(args.Name)
		if name == "" {
			return nil, errors.New("volume name is required")
		}
		protected := map[string]bool{}
		for volume := range a.browsers.snapshot() {
			protected[volume] = true
		}
		return a.Podman.RemoveVolume(ctx, name, protected)

	case "volume.browse":
		var args volumeBrowseArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		return a.startBrowser(ctx, args)

	case "volume.browse.stop":
		var args volumeStopArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		volume := strings.TrimSpace(args.Volume)
		if err := a.stopBrowser(ctx, volume); err != nil {
			return nil, err
		}
		return map[string]any{"volume": volume, "status": "stopped"}, nil

	case "ports.suggest":
		var args PortSuggestArgs
		if hasOptionalArgs(cmd.Args) {
			if err := decodeArgs(cmd.Args, &args); err != nil {
				return nil, err
			}
		}
		return a.suggestHostPorts(ctx, args)

	case "ports.used":
		return a.listUsedHostPorts(ctx)

	case "system.info":
		return a.hostInfo(ctx), nil

	case "relay.set":
		var args relaySetArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		return a.handleRelaySet(args)

	case "network.set":
		var args NetworkSettings
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		return a.handleNetworkSet(args)

	default:
		return nil, fmt.Errorf("unknown command %q", cmd.Cmd)
	}
}
