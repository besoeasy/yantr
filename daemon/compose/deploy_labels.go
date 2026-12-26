package compose

import (
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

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
