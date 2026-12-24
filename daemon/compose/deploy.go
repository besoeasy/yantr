package compose

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// PortOverride remaps one container port to a chosen host port. Service
// narrows the rewrite to one compose service so two services exposing the
// same container port do not clobber each other.
type PortOverride struct {
	Service       string `json:"service,omitempty"`
	ContainerPort int    `json:"container_port"`
	Protocol      string `json:"protocol"`
	HostPort      int    `json:"host_port"`
}

// NormalizePortOverrides drops invalid entries and collapses duplicates by
// service + container port + protocol, keeping the last value.
func NormalizePortOverrides(in []PortOverride) []PortOverride {
	seen := map[string]int{}
	out := make([]PortOverride, 0, len(in))
	for _, o := range in {
		if o.ContainerPort < 1 || o.ContainerPort > 65535 || o.HostPort < 1 || o.HostPort > 65535 {
			continue
		}
		proto := strings.ToLower(strings.TrimSpace(o.Protocol))
		if proto == "" {
			proto = "tcp"
		}
		if proto != "tcp" && proto != "udp" {
			continue
		}
		o.Protocol = proto
		o.Service = strings.TrimSpace(o.Service)
		key := fmt.Sprintf("%s|%d/%s", o.Service, o.ContainerPort, proto)
		if idx, ok := seen[key]; ok {
			out[idx] = o
			continue
		}
		seen[key] = len(out)
		out = append(out, o)
	}
	return out
}

func loadDoc(content []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return nil, fmt.Errorf("parse compose: %w", err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil, fmt.Errorf("parse compose: empty document")
	}
	if doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("parse compose: document root must be a mapping")
	}
	return &doc, nil
}

func encodeDoc(doc *yaml.Node) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func mapLookup(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func mapSet(m *yaml.Node, key, value string, style yaml.Style) bool {
	if m == nil || m.Kind != yaml.MappingNode {
		return false
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			v := m.Content[i+1]
			if v.Kind == yaml.ScalarNode && v.Value == value && style == 0 {
				return false
			}
			if v.Kind != yaml.ScalarNode {
				*v = yaml.Node{}
			}
			v.Kind = yaml.ScalarNode
			v.Tag = "!!str"
			v.Value = value
			if style != 0 {
				v.Style = style
			} else {
				v.Style = 0
			}
			return true
		}
	}
	m.Content = append(m.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value, Style: style},
	)
	return true
}

func scalarNode(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
}

type scalarPort struct {
	hostIP        string
	hostPort      int
	containerPort int
	protocol      string
	hadProtocol   bool
	hostRange     bool
}

func parseScalarPort(raw string) (scalarPort, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return scalarPort{}, false
	}
	p := scalarPort{protocol: "tcp"}
	if idx := strings.LastIndexByte(s, '/'); idx >= 0 {
		proto := strings.ToLower(strings.TrimSpace(s[idx+1:]))
		if proto != "tcp" && proto != "udp" {
			return scalarPort{}, false
		}
		p.protocol = proto
		p.hadProtocol = true
		s = s[:idx]
	}

	// Split host IP from the port pair. Bracketed IPv6 addresses keep their
	// colons inside the brackets.
	var hostIP string
	if strings.HasPrefix(s, "[") {
		end := strings.IndexByte(s, ']')
		if end < 0 {
			return scalarPort{}, false
		}
		hostIP = s[:end+1]
		rest := s[end+1:]
		if !strings.HasPrefix(rest, ":") {
			return scalarPort{}, false
		}
		s = rest[1:]
	}

	parts := strings.Split(s, ":")
	switch len(parts) {
	case 1:
		// container port only, ephemeral host port
		target, err := strconv.Atoi(parts[0])
		if err != nil || target < 1 || target > 65535 {
			return scalarPort{}, false
		}
		p.containerPort = target
		return p, true
	case 2:
		if hostIP == "" {
			hostIP = ""
		}
		hostRaw, targetRaw := parts[0], parts[1]
		target, err := strconv.Atoi(targetRaw)
		if err != nil || target < 1 || target > 65535 {
			return scalarPort{}, false
		}
		p.containerPort = target
		if strings.Contains(hostRaw, "-") {
			p.hostRange = true
			p.hostPort = 0
		} else if hostRaw != "" {
			host, err := strconv.Atoi(hostRaw)
			if err != nil || host < 1 || host > 65535 {
				return scalarPort{}, false
			}
			p.hostPort = host
		}
		p.hostIP = hostIP
		return p, true
	case 3:
		if hostIP != "" {
			return scalarPort{}, false
		}
		hostRaw, targetRaw := parts[1], parts[2]
		p.hostIP = parts[0]
		target, err := strconv.Atoi(targetRaw)
		if err != nil || target < 1 || target > 65535 {
			return scalarPort{}, false
		}
		p.containerPort = target
		if strings.Contains(hostRaw, "-") {
			p.hostRange = true
		} else if hostRaw != "" {
			host, err := strconv.Atoi(hostRaw)
			if err != nil || host < 1 || host > 65535 {
				return scalarPort{}, false
			}
			p.hostPort = host
		}
		return p, true
	default:
		return scalarPort{}, false
	}
}

func (p scalarPort) String(hostPort int) string {
	host := strconv.Itoa(hostPort)
	target := strconv.Itoa(p.containerPort)
	var out string
	if p.hostIP != "" {
		out = p.hostIP + ":" + host + ":" + target
	} else {
		out = host + ":" + target
	}
	if p.protocol != "tcp" || p.hadProtocol {
		out += "/" + p.protocol
	}
	return out
}

// ApplyPortOverrides rewrites service port host bindings in a compose file to
// the requested host ports. Entries whose container port and protocol do not
// match an override stay untouched. Comments and ordering are preserved via
// yaml.Node editing.
func ApplyPortOverrides(content []byte, overrides []PortOverride) ([]byte, error) {
	normalized := NormalizePortOverrides(overrides)
	if len(normalized) == 0 {
		return content, nil
	}
	byService := make(map[string]map[string]int, len(normalized))
	anyService := map[string]int{}
	for _, o := range normalized {
		portKey := fmt.Sprintf("%d/%s", o.ContainerPort, o.Protocol)
		anyService[portKey] = o.HostPort
		if o.Service != "" {
			if byService[o.Service] == nil {
				byService[o.Service] = map[string]int{}
			}
			byService[o.Service][portKey] = o.HostPort
		}
	}
	hostPortFor := func(service, portKey string) (int, bool) {
		if svc, ok := byService[service]; ok {
			if hp, ok := svc[portKey]; ok {
				return hp, true
			}
			// An override for another service must not leak into this one
			// when the request named services explicitly.
			return 0, false
		}
		hp, ok := anyService[portKey]
		return hp, ok
	}
	doc, err := loadDoc(content)
	if err != nil {
		return nil, err
	}
	services := mapLookup(doc.Content[0], "services")
	if services == nil || services.Kind != yaml.MappingNode {
		return content, nil
	}
	changed := false
	for i := 0; i+1 < len(services.Content); i += 2 {
		serviceName := services.Content[i].Value
		svc := services.Content[i+1]
		if svc.Kind != yaml.MappingNode {
			continue
		}
		ports := mapLookup(svc, "ports")
		if ports == nil || ports.Kind != yaml.SequenceNode {
			continue
		}
		for _, entry := range ports.Content {
			switch entry.Kind {
			case yaml.ScalarNode:
				p, ok := parseScalarPort(entry.Value)
				if !ok || p.hostRange {
					continue
				}
				hostPort, ok := hostPortFor(serviceName, fmt.Sprintf("%d/%s", p.containerPort, p.protocol))
				if !ok {
					continue
				}
				next := p.String(hostPort)
				if next == entry.Value {
					continue
				}
				entry.Value = next
				entry.Tag = "!!str"
				if entry.Style == 0 && (strings.ContainsRune(next, ':') || strings.ContainsRune(next, '/')) {
					entry.Style = yaml.DoubleQuotedStyle
				}
				changed = true
			case yaml.MappingNode:
				targetNode := mapLookup(entry, "target")
				if targetNode == nil || targetNode.Kind != yaml.ScalarNode {
					continue
				}
				target, err := strconv.Atoi(strings.TrimSpace(targetNode.Value))
				if err != nil || target < 1 || target > 65535 {
					continue
				}
				proto := "tcp"
				if protoNode := mapLookup(entry, "protocol"); protoNode != nil && strings.TrimSpace(protoNode.Value) != "" {
					proto = strings.ToLower(strings.TrimSpace(protoNode.Value))
				}
				hostPort, ok := hostPortFor(serviceName, fmt.Sprintf("%d/%s", target, proto))
				if !ok {
					continue
				}
				value := strconv.Itoa(hostPort)
				if published := mapLookup(entry, "published"); published != nil {
					if published.Value == value {
						continue
					}
					published.Value = value
					published.Tag = "!!int"
					published.Kind = yaml.ScalarNode
					published.Style = 0
					changed = true
					continue
				}
				entry.Content = append(entry.Content,
					scalarNode("published"),
					&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: value},
				)
				changed = true
			}
		}
	}
	if !changed {
		return content, nil
	}
	return encodeDoc(doc)
}

func ensureLabelsMap(svc *yaml.Node) *yaml.Node {
	labels := mapLookup(svc, "labels")
	if labels == nil {
		labels = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		svc.Content = append(svc.Content, scalarNode("labels"), labels)
		return labels
	}
	if labels.Kind != yaml.MappingNode {
		*labels = yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	}
	return labels
}

const (
	ExpireAtLabel  = "yantr.expireAt"
	TemporaryLabel = "yantr.temporary"

	// Runtime identity labels. These are injected by the node into the
	// runtime compose file; app recipes never author them.
	StackManagedLabel = "yantr.managed"
	StackIDLabel      = "yantr.stack.id"
	StackServiceLabel = "yantr.service"
	StackSchemaLabel  = "yantr.schema"
	StackRecordLabel  = "yantr.stack.record"
)

// setLabel writes a key/value label whether the compose file spells labels as
// a mapping or as a list of KEY=VALUE strings, reporting whether it changed.
func setLabel(svc *yaml.Node, key, value string) bool {
	labels := mapLookup(svc, "labels")
	if labels == nil {
		m := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		svc.Content = append(svc.Content, scalarNode("labels"), m)
		mapSet(m, key, value, 0)
		return true
	}
	switch labels.Kind {
	case yaml.MappingNode:
		return mapSet(labels, key, value, 0)
	case yaml.SequenceNode:
		for _, item := range labels.Content {
			if item.Kind != yaml.ScalarNode {
				continue
			}
			rawKey := item.Value
			if idx := strings.IndexByte(rawKey, '='); idx >= 0 {
				rawKey = rawKey[:idx]
			}
			if rawKey == key {
				next := key + "=" + value
				if item.Value == next {
					return false
				}
				item.Value = next
				return true
			}
		}
		labels.Content = append(labels.Content, scalarNode(key+"="+value))
		return true
	}
	// Scalar labels (rare): replace with a mapping holding the requested key.
	m := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	mapSet(m, key, value, 0)
	*labels = *m
	return true
}

// ApplyExpirationLabels stamps every service with yantr.expireAt and
// yantr.temporary labels so a temporary install stays identifiable from the
// containers themselves, not only from the stack metadata.
func ApplyExpirationLabels(content []byte, expireAt int64) ([]byte, error) {
	if expireAt <= 0 {
		return content, nil
	}
	doc, err := loadDoc(content)
	if err != nil {
		return nil, err
	}
	services := mapLookup(doc.Content[0], "services")
	if services == nil || services.Kind != yaml.MappingNode {
		return content, nil
	}
	expireStr := strconv.FormatInt(expireAt, 10)
	changed := false
	for i := 0; i+1 < len(services.Content); i += 2 {
		svc := services.Content[i+1]
		if svc.Kind != yaml.MappingNode {
			continue
		}
		if setLabel(svc, ExpireAtLabel, expireStr) {
			changed = true
		}
		if setLabel(svc, TemporaryLabel, "true") {
			changed = true
		}
	}
	if !changed {
		return content, nil
	}
	return encodeDoc(doc)
}

func removeMapKey(m *yaml.Node, key string) bool {
	if m == nil || m.Kind != yaml.MappingNode {
		return false
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content = append(m.Content[:i], m.Content[i+2:]...)
			return true
		}
	}
	return false
}

// ApplyStackLabels stamps every service with the common runtime labels plus
// its compose service name. The common map typically carries managed=true,
// stack id, schema and the encoded stack record. Existing user labels are
// preserved. Output is deterministic so rewriting a runtime compose file does
// not churn unrelated labels.
func ApplyStackLabels(content []byte, common map[string]string) ([]byte, error) {
	doc, err := loadDoc(content)
	if err != nil {
		return nil, err
	}
	services := mapLookup(doc.Content[0], "services")
	if services == nil || services.Kind != yaml.MappingNode {
		return content, nil
	}
	keys := make([]string, 0, len(common))
	for key := range common {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	changed := false
	for i := 0; i+1 < len(services.Content); i += 2 {
		serviceName := services.Content[i].Value
		svc := services.Content[i+1]
		if svc.Kind != yaml.MappingNode {
			continue
		}
		for _, key := range keys {
			if setLabel(svc, key, common[key]) {
				changed = true
			}
		}
		if setLabel(svc, StackServiceLabel, serviceName) {
			changed = true
		}
	}
	if !changed {
		return content, nil
	}
	return encodeDoc(doc)
}

// ClearExpirationLabels strips the temporary-install labels, used when a stack
// is duplicated into a fresh permanent copy.
func ClearExpirationLabels(content []byte) ([]byte, error) {
	doc, err := loadDoc(content)
	if err != nil {
		return nil, err
	}
	services := mapLookup(doc.Content[0], "services")
	if services == nil || services.Kind != yaml.MappingNode {
		return content, nil
	}
	changed := false
	for i := 0; i+1 < len(services.Content); i += 2 {
		svc := services.Content[i+1]
		if svc.Kind != yaml.MappingNode {
			continue
		}
		labels := mapLookup(svc, "labels")
		if labels == nil {
			continue
		}
		switch labels.Kind {
		case yaml.MappingNode:
			if removeMapKey(labels, ExpireAtLabel) {
				changed = true
			}
			if removeMapKey(labels, TemporaryLabel) {
				changed = true
			}
			if len(labels.Content) == 0 {
				removeMapKey(svc, "labels")
			}
		case yaml.SequenceNode:
			kept := labels.Content[:0]
			for _, item := range labels.Content {
				if item.Kind == yaml.ScalarNode {
					key := item.Value
					if idx := strings.IndexByte(key, '='); idx >= 0 {
						key = key[:idx]
					}
					if key == ExpireAtLabel || key == TemporaryLabel {
						changed = true
						continue
					}
				}
				kept = append(kept, item)
			}
			labels.Content = kept
			if len(labels.Content) == 0 {
				removeMapKey(svc, "labels")
			}
		}
	}
	if !changed {
		return content, nil
	}
	return encodeDoc(doc)
}
