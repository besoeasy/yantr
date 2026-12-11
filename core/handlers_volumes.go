package main

import (
	"bufio"
	"compress/gzip"
	"core/podman"
	"core/shared"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	dockertypes "github.com/docker/docker/api/types"
	dockerctr "github.com/docker/docker/api/types/container"
	dockervol "github.com/docker/docker/api/types/volume"
	"github.com/go-chi/chi/v5"
)

func handleVolumes(w http.ResponseWriter, r *http.Request) {
	vols, err := podman.VolumeList(podman.WithCtx(r.Context()), dockervol.ListOptions{})
	if err != nil {
		jsonErr(w, 500, "VOLUMES_FETCH_FAILED", err.Error())
		return
	}

	// Fetch real volume sizes via DiskUsage (VolumeList doesn't return sizes).
	// Sizes are cosmetic (they don't affect the used/unused partition), so a
	// DiskUsage failure degrades the response instead of failing it — but it
	// is flagged, not silently presented as "every volume is 0 bytes".
	var degraded []string
	volSizes := map[string]int64{}
	du, duErr := podman.DiskUsage(podman.WithCtx(r.Context()), dockertypes.DiskUsageOptions{})
	if duErr != nil {
		shared.Log("warn", "[volumes] DiskUsage failed, sizes unavailable: "+duErr.Error())
		degraded = append(degraded, "volumeSizes")
	} else {
		for _, v := range du.Volumes {
			if v != nil && v.UsageData != nil && v.UsageData.Size >= 0 {
				volSizes[v.Name] = v.UsageData.Size
			}
		}
	}

	// The used/unused partition below is safety-critical (it drives the
	// "delete unused volumes" actions), so a failed container list must fail
	// the request rather than brand every volume unused.
	ctrs, err := podman.ContainerList(podman.WithCtx(r.Context()), dockerctr.ListOptions{All: true})
	if err != nil {
		jsonErr(w, 500, "CONTAINERS_FETCH_FAILED", err.Error())
		return
	}
	usedVols := usedVolumeNames(ctrs)

	type volItem struct {
		Name       string            `json:"name"`
		Driver     string            `json:"driver"`
		Mountpoint string            `json:"mountpoint"`
		CreatedAt  string            `json:"createdAt"`
		Labels     map[string]string `json:"labels"`
		IsBrowsing bool              `json:"isBrowsing"`
		IsUsed     bool              `json:"isUsed"`
		Size       string            `json:"size"`
		SizeBytes  int64             `json:"sizeBytes"`
	}

	var enriched []volItem
	for _, v := range vols.Volumes {
		if v.Labels == nil {
			v.Labels = map[string]string{}
		}
		sz := volSizes[v.Name]
		enriched = append(enriched, volItem{
			Name: v.Name, Driver: v.Driver, Mountpoint: v.Mountpoint, CreatedAt: v.CreatedAt,
			Labels: v.Labels, IsBrowsing: browserRegistry.IsBrowsing(v.Name), IsUsed: usedVols[v.Name],
			SizeBytes: sz, Size: fmt.Sprintf("%.2f", float64(sz)/(1024*1024)),
		})
	}
	if enriched == nil {
		enriched = []volItem{}
	}

	used := []volItem{}
	unused := []volItem{}
	var totalBytes, unusedBytes int64
	for _, v := range enriched {
		totalBytes += v.SizeBytes
		if v.IsUsed {
			used = append(used, v)
		} else {
			unused = append(unused, v)
			unusedBytes += v.SizeBytes
		}
	}
	resp := map[string]interface{}{
		"success": true, "total": len(enriched), "used": len(used), "unused": len(unused),
		"totalSize":  fmt.Sprintf("%.2f", float64(totalBytes)/(1024*1024)),
		"unusedSize": fmt.Sprintf("%.2f", float64(unusedBytes)/(1024*1024)),
		"volumes":    enriched, "usedVolumes": used, "unusedVolumes": unused,
	}
	if len(degraded) > 0 {
		resp["degraded"] = degraded
	}
	jsonResp(w, 200, resp)
}

// usedVolumeNames returns the set of volume names mounted by any container
// (running or stopped). Only called with a successfully listed container
// set — callers must propagate a list error instead of passing nil here.
func usedVolumeNames(ctrs []dockertypes.Container) map[string]bool {
	used := map[string]bool{}
	for _, c := range ctrs {
		for _, m := range c.Mounts {
			if m.Type == "volume" {
				used[m.Name] = true
			}
		}
	}
	return used
}

func handleVolumeCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name       string            `json:"name"`
		Driver     string            `json:"driver"`
		DriverOpts map[string]string `json:"driverOpts"`
		Labels     map[string]string `json:"labels"`
	}
	if !parseJSON(w, r, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if !isValidVolumeName(name) {
		jsonErr(w, 400, "INVALID_VOLUME_NAME", "Invalid volume name")
		return
	}
	driver := strings.TrimSpace(body.Driver)
	if driver == "" {
		driver = "local"
	}
	vol, err := podman.VolumeCreate(podman.WithCtx(r.Context()), dockervol.CreateOptions{
		Name:       name,
		Driver:     driver,
		DriverOpts: body.DriverOpts,
		Labels:     body.Labels,
	})
	if err != nil {
		if strings.Contains(err.Error(), "already exists") || strings.Contains(err.Error(), "name is already in use") {
			jsonErr(w, 409, "VOLUME_EXISTS", fmt.Sprintf("Volume '%s' already exists", name))
			return
		}
		jsonErr(w, 500, "VOLUME_CREATE_FAILED", err.Error())
		return
	}
	jsonResp(w, 201, map[string]interface{}{"success": true, "message": fmt.Sprintf("Volume '%s' created", vol.Name), "volume": vol})
}

func handleVolumeDelete(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	if err := podman.VolumeRemove(podman.WithCtx(r.Context()), name, false); err != nil {
		if strings.Contains(err.Error(), "in use") {
			jsonErr(w, 409, "VOLUME_IN_USE", fmt.Sprintf("Volume '%s' is currently in use", name))
			return
		}
		jsonErr(w, 500, "VOLUME_REMOVE_FAILED", err.Error())
		return
	}
	jsonResp(w, 200, map[string]interface{}{"success": true, "message": fmt.Sprintf("Volume '%s' removed", name), "volume": name})
}

func isValidVolumeName(name string) bool {
	if len(name) == 0 || len(name) > 255 {
		return false
	}
	for _, r := range name {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.') {
			return false
		}
	}
	return true
}

func handleVolumeExport(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	if !isValidVolumeName(name) {
		jsonErr(w, 400, "INVALID_VOLUME_NAME", "Invalid volume name")
		return
	}

	shared.Log("info", fmt.Sprintf("[volume-export] starting backup export for volume '%s'", name))

	resp, err := podman.LibpodDo(r.Context(), http.MethodGet, "/libpod/volumes/"+name+"/export", nil)
	if err != nil {
		var le *podman.LibpodResponseError
		if errors.As(err, &le) && le.StatusCode == http.StatusNotFound {
			jsonErr(w, 404, "VOLUME_NOT_FOUND", "Volume not found")
			return
		}
		jsonErr(w, 500, "VOLUME_EXPORT_FAILED", err.Error())
		return
	}
	defer resp.Body.Close()

	timestamp := time.Now().Format("20060102-150405")
	filename := fmt.Sprintf("%s-backup-%s.tar.gz", name, timestamp)

	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.WriteHeader(http.StatusOK)

	gz := gzip.NewWriter(w)
	_, copyErr := io.Copy(gz, resp.Body)
	closeErr := gz.Close()
	if copyErr != nil || closeErr != nil {
		if r.Context().Err() != nil {
			shared.Log("info", fmt.Sprintf("[volume-export] download cancelled by client for volume '%s'", name))
			return
		}
		shared.Log("error", fmt.Sprintf("[volume-export] failed to export volume '%s': copy=%v close=%v", name, copyErr, closeErr))
		return
	}

	shared.Log("info", fmt.Sprintf("[volume-export] successfully completed backup for volume '%s'", name))
}

func handleVolumeImport(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	if !isValidVolumeName(name) {
		jsonErr(w, 400, "INVALID_VOLUME_NAME", "Invalid volume name")
		return
	}

	// Accept either a multipart file upload ("file") or a raw request body.
	var src io.Reader = r.Body
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			jsonErr(w, 400, "INVALID_UPLOAD", err.Error())
			return
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			jsonErr(w, 400, "INVALID_UPLOAD", "multipart upload must include a 'file' field")
			return
		}
		defer f.Close()
		src = f
	}

	// Support gzip-compressed tar uploads; libpod import expects an uncompressed tar.
	br := bufio.NewReader(src)
	magic, err := br.Peek(2)
	if err != nil && err != io.EOF {
		jsonErr(w, 400, "INVALID_UPLOAD", err.Error())
		return
	}
	var tarReader io.Reader = br
	if len(magic) == 2 && magic[0] == 0x1f && magic[1] == 0x8b {
		gz, err := gzip.NewReader(br)
		if err != nil {
			jsonErr(w, 400, "INVALID_UPLOAD", "invalid gzip payload")
			return
		}
		defer gz.Close()
		tarReader = gz
	}

	shared.Log("info", fmt.Sprintf("[volume-import] importing volume '%s'", name))
	resp, err := podman.LibpodDo(r.Context(), http.MethodPost, "/libpod/volumes/"+name+"/import", tarReader)
	if err != nil {
		var le *podman.LibpodResponseError
		if errors.As(err, &le) && le.StatusCode == http.StatusNotFound {
			jsonErr(w, 404, "VOLUME_NOT_FOUND", "Volume not found")
			return
		}
		jsonErr(w, 500, "VOLUME_IMPORT_FAILED", err.Error())
		return
	}
	resp.Body.Close()

	shared.Log("info", fmt.Sprintf("[volume-import] completed import for volume '%s'", name))
	jsonResp(w, 200, map[string]interface{}{"success": true, "message": fmt.Sprintf("Volume '%s' restored", name), "volume": name})
}

func handleVolumeBrowserList(w http.ResponseWriter, r *http.Request) {
	jsonResp(w, 200, browserRegistry.List())
}

func handleVolumeBrowseStart(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	var body struct {
		ExpiryMinutes int `json:"expiryMinutes"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body) // optional

	vols, err := podman.VolumeList(podman.WithCtx(r.Context()), dockervol.ListOptions{})
	if err != nil {
		jsonErr(w, 500, "VOLUMES_FETCH_FAILED", err.Error())
		return
	}
	found := false
	for _, v := range vols.Volumes {
		if v.Name == name {
			found = true
			break
		}
	}
	if !found {
		jsonErr(w, 404, "VOLUME_NOT_FOUND", "Volume not found")
		return
	}
	p, err := browserRegistry.Start(name, body.ExpiryMinutes)
	if err != nil {
		jsonErr(w, 500, "VOLUME_BROWSER_START_FAILED", err.Error())
		return
	}
	jsonResp(w, 200, map[string]interface{}{"success": true, "port": p, "message": "Volume browser started"})
}

func handleVolumeBrowseStop(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	if !browserRegistry.Stop(name) {
		jsonErr(w, 404, "VOLUME_BROWSER_NOT_FOUND", "No active browser for this volume")
		return
	}
	jsonResp(w, 200, map[string]interface{}{"success": true, "message": "Volume browser stopped"})
}
