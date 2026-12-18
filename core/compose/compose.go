// Package compose reads Podman/Docker compose files and the x-yantr metadata
// block that tells yantr how to present and deploy an app.
package compose

import (
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

var envNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var envCharsets = map[string]bool{
	"alnum":         true,
	"hex":           true,
	"numeric":       true,
	"alpha":         true,
	"base64url":     true,
	"alnum_symbols": true,
}

// EnvGenerator describes how the panel invents a value for an environment
// variable that must not be blank, such as an admin password.
type EnvGenerator struct {
	Length  int    `yaml:"length" json:"length"`
	Charset string `yaml:"charset" json:"charset"`
}

// Metadata is the x-yantr extension block in a compose file.
type Metadata struct {
	Name          string                  `yaml:"name" json:"name"`
	Description   string                  `yaml:"description" json:"description,omitempty"`
	Website       string                  `yaml:"website" json:"website,omitempty"`
	Notes         []string                `yaml:"notes" json:"notes,omitempty"`
	EnvGenerators map[string]EnvGenerator `yaml:"env_generators" json:"env_generators,omitempty"`
	Ports         []Port                  `yaml:"ports" json:"ports,omitempty"`
}

// Port describes a port an app exposes. show defaults to false: a port must be
// explicitly marked show: true before yantr turns it into a link.
type Port struct {
	Port     int    `yaml:"port" json:"port"`
	Protocol string `yaml:"protocol" json:"protocol"`
	Show     bool   `yaml:"show" json:"show"`
	Label    string `yaml:"label" json:"label,omitempty"`
	Service  string `yaml:"service" json:"service"`
}

// File is a parsed compose document.
type File struct {
	Metadata Metadata
	Services map[string]Service
}

// Service is the small part of a service definition yantr needs to deploy it.
type Service struct {
	Image string `yaml:"image"`
}

// document mirrors the top-level compose keys we care about.
type document struct {
	XYantr Metadata           `yaml:"x-yantr"`
	Services map[string]Service `yaml:"services"`
}

// Parse validates the compose file and extracts x-yantr metadata.
func Parse(data []byte) (*File, error) {
	var doc document
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse compose: %w", err)
	}
	if len(doc.Services) == 0 {
		return nil, fmt.Errorf("compose file has no services")
	}
	if err := normalize(&doc.XYantr, doc.Services); err != nil {
		return nil, err
	}
	return &File{Metadata: doc.XYantr, Services: doc.Services}, nil
}

func normalize(meta *Metadata, services map[string]Service) error {
	meta.Name = strings.TrimSpace(meta.Name)
	meta.Description = strings.TrimSpace(meta.Description)
	meta.Website = strings.TrimSpace(meta.Website)

	if meta.Name == "" {
		return fmt.Errorf("x-yantr.name is required")
	}

	for i, note := range meta.Notes {
		meta.Notes[i] = strings.TrimSpace(note)
	}

	for name, gen := range meta.EnvGenerators {
		if !envNameRe.MatchString(name) {
			return fmt.Errorf("x-yantr.env_generators: %q is not an environment variable name", name)
		}
		if gen.Length < 1 {
			return fmt.Errorf("x-yantr.env_generators.%s.length must be a positive integer", name)
		}
		if !envCharsets[gen.Charset] {
			return fmt.Errorf("x-yantr.env_generators.%s.charset: unsupported charset %q", name, gen.Charset)
		}
	}

	seen := make(map[string]bool, len(meta.Ports))
	for i := range meta.Ports {
		p := &meta.Ports[i]
		p.Protocol = strings.ToUpper(strings.TrimSpace(p.Protocol))
		if p.Protocol == "" {
			p.Protocol = "HTTP"
		}
		switch p.Protocol {
		case "HTTP", "HTTPS", "TCP", "UDP":
		default:
			return fmt.Errorf("x-yantr.ports[%d]: unsupported protocol %q", i, p.Protocol)
		}
		if p.Port < 1 || p.Port > 65535 {
			return fmt.Errorf("x-yantr.ports[%d]: port %d out of range", i, p.Port)
		}
		p.Label = strings.TrimSpace(p.Label)
		p.Service = strings.TrimSpace(p.Service)
		if p.Service == "" {
			return fmt.Errorf("x-yantr.ports[%d]: service is required", i)
		}
		if _, ok := services[p.Service]; !ok {
			return fmt.Errorf("x-yantr.ports[%d]: unknown service %q", i, p.Service)
		}
		key := fmt.Sprintf("%s/%d", p.Protocol, p.Port)
		if seen[key] {
			return fmt.Errorf("x-yantr.ports[%d]: duplicate port %s", i, key)
		}
		seen[key] = true
	}
	return nil
}
