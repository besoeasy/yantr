package main

import (
	"testing"

	dockertypes "github.com/docker/docker/api/types"
	dockerctr "github.com/docker/docker/api/types/container"
)

func TestIsValidVolumeName(t *testing.T) {
	valid := []string{"data", "my-volume", "My_Vol.1", "a"}
	for _, name := range valid {
		if !isValidVolumeName(name) {
			t.Errorf("isValidVolumeName(%q) = false, want true", name)
		}
	}
	invalid := []string{"", "has space", "slash/name", "question?", "emoji💥", string(make([]byte, 300))}
	for _, name := range invalid {
		if isValidVolumeName(name) {
			t.Errorf("isValidVolumeName(%q) = true, want false", name)
		}
	}
}

func TestUsedVolumeNames(t *testing.T) {
	ctrs := []dockertypes.Container{
		{Mounts: []dockerctr.MountPoint{
			{Type: "volume", Name: "data"},
			{Type: "bind", Name: "/host/path"},
			{Type: "volume", Name: "shared"},
		}},
		{Mounts: []dockerctr.MountPoint{
			{Type: "volume", Name: "shared"}, // also mounted by another container
			{Type: "image", Name: "img"},
		}},
		{},
	}

	used := usedVolumeNames(ctrs)
	for _, name := range []string{"data", "shared"} {
		if !used[name] {
			t.Errorf("usedVolumeNames missing %q (got %v)", name, used)
		}
	}
	for _, name := range []string{"/host/path", "img", "missing"} {
		if used[name] {
			t.Errorf("usedVolumeNames includes non-volume %q (got %v)", name, used)
		}
	}
	if got := usedVolumeNames(nil); len(got) != 0 {
		t.Errorf("usedVolumeNames(nil) = %v, want empty", got)
	}
}
