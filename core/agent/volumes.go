package agent

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const defaultBrowserImage = "docker.io/sigoden/dufs:latest"

var (
	invalidContainerChars = regexp.MustCompile(`[^a-zA-Z0-9_.-]`)
	validVolumeNameRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,254}$`)
	validBrowserUserRe    = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
)

// BrowseSpec describes the browser container to start for one volume.
// Username/Password are empty for open access.
type BrowseSpec struct {
	Volume        string
	Image         string
	Username      string
	Password      string
	ContainerID   string
	ContainerName string
}

func browserContainerName(volumeName string) string {
	clean := invalidContainerChars.ReplaceAllString(volumeName, "-")
	return fmt.Sprintf("yantr-browse-%s", clean)
}

func isBrowserContainer(names []string, labels map[string]string) bool {
	if labels != nil && labels["yantr.system"] == "browser" {
		return true
	}
	for _, n := range names {
		if strings.HasPrefix(strings.TrimPrefix(n, "/"), "yantr-browse-") {
			return true
		}
	}
	return false
}

type browserSession struct {
	ID            string
	Port          int
	Auth          bool
	Username      string
	PassHash      string
	ContainerID   string
	ContainerName string
}

func (s *browserSession) info(volume string) BrowserInfo {
	return BrowserInfo{
		Volume:        volume,
		Port:          s.Port,
		Auth:          s.Auth,
		Username:      s.Username,
		ContainerID:   s.ContainerID,
		ContainerName: s.ContainerName,
	}
}

func credentialHash(username, password string) string {
	sum := sha256.Sum256([]byte(username + "\x00" + password))
	return hex.EncodeToString(sum[:])
}

func (s *browserSession) matches(username, passwordHash string) bool {
	if s.Auth != (username != "") || s.Username != username {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(s.PassHash), []byte(passwordHash)) == 1
}

type browserRegistry struct {
	mu       sync.Mutex
	sessions map[string]*browserSession
}

func newBrowserRegistry() *browserRegistry {
	return &browserRegistry{sessions: map[string]*browserSession{}}
}

func (r *browserRegistry) Get(volume string) (*browserSession, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.sessions[volume]
	return s, ok
}

func (r *browserRegistry) Set(volume string, s *browserSession) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessions[volume] = s
}

func (r *browserRegistry) Delete(volume string) (*browserSession, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.sessions[volume]
	if ok {
		delete(r.sessions, volume)
	}
	return s, ok
}

func (r *browserRegistry) IsBrowsing(volume string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.sessions[volume]
	return ok
}

func (r *browserRegistry) List() []BrowserInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]BrowserInfo, 0, len(r.sessions))
	for volume, s := range r.sessions {
		out = append(out, s.info(volume))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Volume < out[j].Volume })
	return out
}

func (r *browserRegistry) snapshot() map[string]*browserSession {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]*browserSession, len(r.sessions))
	for volume, s := range r.sessions {
		out[volume] = s
	}
	return out
}

// DeleteIfSame removes volume's session only if it still points to s, so a
// reconcile pass cannot drop a session that was restarted concurrently.
func (r *browserRegistry) DeleteIfSame(volume string, s *browserSession) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sessions[volume] != s {
		return false
	}
	delete(r.sessions, volume)
	return true
}

func (r *browserRegistry) Drain() map[string]*browserSession {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.sessions
	r.sessions = map[string]*browserSession{}
	return out
}

func validateBrowserCredentials(username, password string) error {
	if (username == "") != (password == "") {
		return errors.New("provide both username and password, or neither")
	}
	if username == "" {
		return nil
	}
	if !validBrowserUserRe.MatchString(username) {
		return errors.New("username may only contain letters, digits, '_', '.', '-' (max 64)")
	}
	if len(password) > 128 {
		return errors.New("password is too long (max 128)")
	}
	for _, r := range password {
		if r <= 0x20 || r == 0x7f || r == ':' || r == '@' || r == ',' || r == '|' {
			return errors.New("password may not contain spaces or any of : @ , |")
		}
	}
	return nil
}

type volumeBrowseArgs struct {
	Volume        string `json:"volume"`
	Username      string `json:"username"`
	Password      string `json:"password"`
	ContainerID   string `json:"container_id"`
	ContainerName string `json:"container_name"`
}

type volumeStopArgs struct {
	Volume string `json:"volume"`
}

func (a *Agent) listVolumes(ctx context.Context) ([]VolumeInfo, error) {
	vols, err := a.Podman.Volumes(ctx)
	if err != nil {
		return nil, err
	}
	if vols == nil {
		vols = []VolumeInfo{}
	}
	for i := range vols {
		vols[i].IsBrowsing = a.browsers.IsBrowsing(vols[i].Name)
	}
	return vols, nil
}

func (a *Agent) startBrowser(ctx context.Context, args volumeBrowseArgs) (BrowserInfo, error) {
	volume := strings.TrimSpace(args.Volume)
	if !validVolumeNameRe.MatchString(volume) {
		return BrowserInfo{}, errors.New("invalid volume name")
	}
	username := strings.TrimSpace(args.Username)
	password := args.Password
	if err := validateBrowserCredentials(username, password); err != nil {
		return BrowserInfo{}, err
	}

	passwordHash := credentialHash(username, password)
	if existing, ok := a.browsers.Get(volume); ok {
		running, err := a.Podman.ContainerRunning(ctx, existing.ID)
		if err == nil && running && existing.matches(username, passwordHash) {
			return existing.info(volume), nil
		}
		a.browsers.Delete(volume)
		_ = a.Podman.Stop(ctx, existing.ID)
		_ = a.Podman.Remove(ctx, existing.ID)
	}

	exists, err := a.Podman.VolumeExists(ctx, volume)
	if err != nil {
		return BrowserInfo{}, err
	}
	if !exists {
		return BrowserInfo{}, fmt.Errorf("volume %q not found", volume)
	}

	containerID := strings.TrimSpace(args.ContainerID)
	containerName := strings.TrimSpace(args.ContainerName)
	spec := BrowseSpec{
		Volume:        volume,
		Image:         defaultBrowserImage,
		Username:      username,
		Password:      password,
		ContainerID:   containerID,
		ContainerName: containerName,
	}
	id, port, err := a.Podman.StartBrowse(ctx, spec)
	if err != nil {
		return BrowserInfo{}, err
	}
	session := &browserSession{
		ID:            id,
		Port:          port,
		Auth:          username != "",
		Username:      username,
		PassHash:      passwordHash,
		ContainerID:   containerID,
		ContainerName: containerName,
	}
	a.browsers.Set(volume, session)
	return session.info(volume), nil
}

func (a *Agent) stopBrowser(ctx context.Context, volume string) error {
	volume = strings.TrimSpace(volume)
	if !validVolumeNameRe.MatchString(volume) {
		return errors.New("invalid volume name")
	}
	session, ok := a.browsers.Delete(volume)
	if !ok {
		return fmt.Errorf("no active browser for volume %q", volume)
	}
	_ = a.Podman.Stop(ctx, session.ID)
	_ = a.Podman.Remove(ctx, session.ID)
	return nil
}

// reconcileBrowsers drops sessions whose container is no longer running and
// removes the exited container, so state never advertises a dead port. A
// transient Podman error keeps the session; only a confirmed stopped/missing
// container prunes it.
func (a *Agent) reconcileBrowsers(ctx context.Context) []BrowserInfo {
	for volume, session := range a.browsers.snapshot() {
		running, err := a.Podman.ContainerRunning(ctx, session.ID)
		if err != nil || running {
			continue
		}
		if a.browsers.DeleteIfSame(volume, session) {
			_ = a.Podman.Remove(ctx, session.ID)
		}
	}
	return a.browsers.List()
}

func (a *Agent) sweepBrowsers() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := a.Podman.SweepBrowsers(ctx); err != nil {
		a.logf("yantr: sweep browser containers: %v", err)
	}
}

func (a *Agent) stopAllBrowsers() {
	sessions := a.browsers.Drain()
	if len(sessions) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, session := range sessions {
		_ = a.Podman.Stop(ctx, session.ID)
		_ = a.Podman.Remove(ctx, session.ID)
	}
}
