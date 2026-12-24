package agent

import (
	"context"
	"fmt"
	"sort"

	"github.com/besoeasy/yantr/daemon/compose"
)

const suggestedPortStart = 5255

// PortSuggestionRequest asks for a free host port for one named compose port.
type PortSuggestionRequest struct {
	IsNamed bool `json:"is_named"`
}

// PortSuggestArgs is the args payload of ports.suggest and POST
// /api/ports/suggest.
type PortSuggestArgs struct {
	Ports []PortSuggestionRequest `json:"ports"`
}

// PortSuggestion is one suggested host port. Anonymous/ephemeral ports keep
// IsOriginal=true and are left for compose to assign.
type PortSuggestion struct {
	IsNamed       bool `json:"is_named"`
	SuggestedPort int  `json:"suggested_port,omitempty"`
	IsOriginal    bool `json:"is_original"`
}

// PortSuggestResult carries the suggestions plus the set of host ports that
// were already bound when the request ran.
type PortSuggestResult struct {
	Suggestions []PortSuggestion `json:"suggestions"`
	UsedPorts   []int            `json:"used_ports"`
}

// PortsUsedResult is the response of ports.used and GET /api/ports/used.
type PortsUsedResult struct {
	Count int   `json:"count"`
	Ports []int `json:"ports"`
}

func usedHostPortSet(containers []ContainerInfo) map[int]bool {
	used := map[int]bool{}
	for _, c := range containers {
		for _, pm := range c.Ports {
			if pm.HostPort > 0 {
				used[int(pm.HostPort)] = true
			}
		}
	}
	return used
}

func sortedPorts(used map[int]bool) []int {
	ports := make([]int, 0, len(used))
	for p := range used {
		ports = append(ports, p)
	}
	sort.Ints(ports)
	return ports
}

// SuggestPorts walks requests in order, handing out sequential free host
// ports starting at suggestedPortStart (5255) for named ports. Anonymous
// ports are returned untouched.
func SuggestPorts(used map[int]bool, requests []PortSuggestionRequest) []PortSuggestion {
	if used == nil {
		used = map[int]bool{}
	}
	out := make([]PortSuggestion, 0, len(requests))
	cur := suggestedPortStart
	for _, req := range requests {
		if !req.IsNamed {
			out = append(out, PortSuggestion{IsNamed: false, IsOriginal: true})
			continue
		}
		for cur <= 65535 && used[cur] {
			cur++
		}
		if cur > 65535 {
			out = append(out, PortSuggestion{IsNamed: true, SuggestedPort: 0, IsOriginal: false})
			continue
		}
		out = append(out, PortSuggestion{IsNamed: true, SuggestedPort: cur, IsOriginal: false})
		used[cur] = true
		cur++
	}
	return out
}

// validatePortOverrides rejects two overrides in one deploy that would bind
// the same host port and protocol. Overrides carry no host IP, so compose
// would try to publish both on every interface and fail during `up`.
func validatePortOverrides(overrides []compose.PortOverride) error {
	seen := map[string]compose.PortOverride{}
	for _, o := range overrides {
		key := fmt.Sprintf("%d/%s", o.HostPort, o.Protocol)
		if prev, ok := seen[key]; ok {
			return fmt.Errorf("host port %d/%s is assigned to both %s:%d and %s:%d",
				o.HostPort, o.Protocol, prev.Service, prev.ContainerPort, o.Service, o.ContainerPort)
		}
		seen[key] = o
	}
	return nil
}

func (a *Agent) usedHostPorts(ctx context.Context) (map[int]bool, error) {
	containers, err := a.Podman.Containers(ctx)
	if err != nil {
		return nil, err
	}
	return usedHostPortSet(containers), nil
}

func (a *Agent) suggestHostPorts(ctx context.Context, args PortSuggestArgs) (PortSuggestResult, error) {
	used, err := a.usedHostPorts(ctx)
	if err != nil {
		return PortSuggestResult{}, err
	}
	usedCopy := map[int]bool{}
	for p, ok := range used {
		usedCopy[p] = ok
	}
	return PortSuggestResult{
		Suggestions: SuggestPorts(usedCopy, args.Ports),
		UsedPorts:   sortedPorts(used),
	}, nil
}

func (a *Agent) listUsedHostPorts(ctx context.Context) (PortsUsedResult, error) {
	used, err := a.usedHostPorts(ctx)
	if err != nil {
		return PortsUsedResult{}, err
	}
	ports := sortedPorts(used)
	return PortsUsedResult{Count: len(ports), Ports: ports}, nil
}
