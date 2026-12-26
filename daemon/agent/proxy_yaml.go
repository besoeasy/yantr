package agent

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type portRewrite struct {
	Changed           bool
	AlreadyLoopback   bool
	Original          string
	OriginalPublished string
	OriginalHostIP    string
	LongSyntax        bool
}

func mappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

func setMappingValue(mapping *yaml.Node, key, value string) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content[i+1].Value = value
			mapping.Content[i+1].Tag = "!!str"
			return
		}
	}
	mapping.Content = append(mapping.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value},
	)
}

func deleteMappingValue(mapping *yaml.Node, key string) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content = append(mapping.Content[:i], mapping.Content[i+2:]...)
			return
		}
	}
}

func servicePortsNode(doc *yaml.Node, service string) (*yaml.Node, error) {
	services := mappingValue(doc, "services")
	if services == nil {
		return nil, fmt.Errorf("compose file has no services")
	}
	svc := mappingValue(services, service)
	if svc == nil {
		return nil, fmt.Errorf("service %q not found in compose", service)
	}
	ports := mappingValue(svc, "ports")
	if ports == nil || ports.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("service %q publishes no ports in compose", service)
	}
	return ports, nil
}

func parseShortPort(s string) (parts []string, protoSuffix, containerPart string) {
	base := s
	if idx := strings.LastIndex(s, "/"); idx > 0 {
		suffix := s[idx+1:]
		switch strings.ToLower(suffix) {
		case "tcp", "udp", "sctp":
			base = s[:idx]
			protoSuffix = s[idx:]
		}
	}
	parts = strings.Split(base, ":")
	containerPart = parts[len(parts)-1]
	return parts, protoSuffix, containerPart
}

func encodeYAMLDoc(doc *yaml.Node) ([]byte, error) {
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

// rewriteLoopbackPort rebinds one service port to 127.0.0.1:<upstream> so only
// the tunnel (and local processes) can reach it. It is idempotent.
func rewriteLoopbackPort(data []byte, service string, containerPort, upstream int) ([]byte, portRewrite, error) {
	var rw portRewrite
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, rw, fmt.Errorf("parse compose: %w", err)
	}
	root := doc.Content[0]
	ports, err := servicePortsNode(root, service)
	if err != nil {
		return nil, rw, err
	}
	want := strconv.Itoa(containerPort)
	for _, entry := range ports.Content {
		switch entry.Kind {
		case yaml.ScalarNode:
			parts, protoSuffix, containerPart := parseShortPort(entry.Value)
			if containerPart != want {
				continue
			}
			if len(parts) == 3 && parts[0] == "127.0.0.1" && parts[1] == strconv.Itoa(upstream) {
				rw.AlreadyLoopback = true
				return data, rw, nil
			}
			rw.Original = entry.Value
			rw.Changed = true
			entry.Value = fmt.Sprintf("127.0.0.1:%d:%d%s", upstream, containerPort, protoSuffix)
			entry.Tag = "!!str"
			out, err := encodeYAMLDoc(&doc)
			return out, rw, err
		case yaml.MappingNode:
			target := mappingValue(entry, "target")
			if target == nil || target.Value != want {
				continue
			}
			published := mappingValue(entry, "published")
			hostIP := mappingValue(entry, "host_ip")
			pubVal, ipVal := "", ""
			if published != nil {
				pubVal = published.Value
			}
			if hostIP != nil {
				ipVal = hostIP.Value
			}
			if pubVal == strconv.Itoa(upstream) && ipVal == "127.0.0.1" {
				rw.AlreadyLoopback = true
				return data, rw, nil
			}
			rw.LongSyntax = true
			rw.OriginalPublished = pubVal
			rw.OriginalHostIP = ipVal
			rw.Changed = true
			setMappingValue(entry, "published", strconv.Itoa(upstream))
			setMappingValue(entry, "host_ip", "127.0.0.1")
			out, err := encodeYAMLDoc(&doc)
			return out, rw, err
		}
	}
	return nil, rw, fmt.Errorf("service %q does not publish container port %d in compose", service, containerPort)
}

// restoreLoopbackPort puts the original publish back. Lenient: if the entry
// is already restored, changed is false.
func restoreLoopbackPort(data []byte, service string, containerPort, upstream int, b *ProxyBinding) ([]byte, bool, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, false, fmt.Errorf("parse compose: %w", err)
	}
	root := doc.Content[0]
	ports, err := servicePortsNode(root, service)
	if err != nil {
		return nil, false, err
	}
	want := strconv.Itoa(containerPort)
	for _, entry := range ports.Content {
		if entry.Kind == yaml.ScalarNode {
			parts, _, containerPart := parseShortPort(entry.Value)
			if containerPart != want {
				continue
			}
			isLoopback := len(parts) == 3 && parts[0] == "127.0.0.1" && parts[1] == strconv.Itoa(upstream)
			if !isLoopback || b.OriginalPort == "" {
				return data, false, nil
			}
			if entry.Value == b.OriginalPort {
				return data, false, nil
			}
			entry.Value = b.OriginalPort
			entry.Tag = "!!str"
			out, err := encodeYAMLDoc(&doc)
			return out, true, err
		}
		if entry.Kind == yaml.MappingNode {
			target := mappingValue(entry, "target")
			if target == nil || target.Value != want {
				continue
			}
			published := mappingValue(entry, "published")
			hostIP := mappingValue(entry, "host_ip")
			pubVal, ipVal := "", ""
			if published != nil {
				pubVal = published.Value
			}
			if hostIP != nil {
				ipVal = hostIP.Value
			}
			if pubVal == b.OriginalPublished && ipVal == b.OriginalHostIP {
				return data, false, nil
			}
			if b.OriginalPublished == "" {
				deleteMappingValue(entry, "published")
			} else {
				setMappingValue(entry, "published", b.OriginalPublished)
			}
			if b.OriginalHostIP == "" {
				deleteMappingValue(entry, "host_ip")
			} else {
				setMappingValue(entry, "host_ip", b.OriginalHostIP)
			}
			out, err := encodeYAMLDoc(&doc)
			return out, true, err
		}
	}
	return data, false, nil
}
