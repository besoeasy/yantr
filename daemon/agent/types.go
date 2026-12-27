package agent

import (
	"encoding/json"
	"time"

	"github.com/besoeasy/yantr/daemon/compose"
	"github.com/besoeasy/yantr/daemon/rabta"
)

// Protocol collection names and label helpers.
const (
	StateTipCollection   = "yantr/state-tip"
	StateDataCollection  = "yantr/state-data"
	CmdCollection        = "yantr/cmd"
	ResultTipCollection  = "yantr/result-tip"
	ResultDataCollection = "yantr/result-data"
	ConfigCollection     = "yantr/config"
	protocolVersion      = "v2"
)

// Command is the plaintext sent by the panel inside an encrypted cmd event.
type Command struct {
	Seq  int64           `json:"seq"`
	ID   string          `json:"id"`
	Cmd  string          `json:"cmd"`
	Args json.RawMessage `json:"args,omitempty"`
	Ts   int64           `json:"ts,omitempty"`

	// SessionSID remembers which secure session decrypted this command so the
	// result goes back on the same session even if a newer handshake becomes
	// active while a long operation runs.
	SessionSID string `json:"-"`
}

// CommandResult is the plaintext sent back inside an encrypted result event.
type CommandResult struct {
	ID     string `json:"id"`
	OK     bool   `json:"ok"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

type HostInfo struct {
	Hostname         string          `json:"hostname"`
	DetectedHostname string          `json:"detected_hostname,omitempty"`
	HostnameOverride string          `json:"hostname_override,omitempty"`
	LANIP            string          `json:"lan_ip,omitempty"`
	LANIPOverride    string          `json:"lan_ip_override,omitempty"`
	DetectedLANIP    string          `json:"detected_lan_ip,omitempty"`
	InternetIP       string          `json:"internet_ip,omitempty"`
	OS               string          `json:"os"`
	OSName           string          `json:"os_name,omitempty"`
	Arch             string          `json:"arch"`
	Kernel           string          `json:"kernel,omitempty"`
	CPUs             int             `json:"cpus"`
	CPUModel         string          `json:"cpu_model,omitempty"`
	CPUPercent       float64         `json:"cpu_percent"`
	Load1            float64         `json:"load1"`
	Load5            float64         `json:"load5"`
	Load15           float64         `json:"load15"`
	UptimeSec        int64           `json:"uptime_sec"`
	MemTotalKB       int64           `json:"mem_total_kb"`
	MemAvailableKB   int64           `json:"mem_available_kb"`
	SwapTotalKB      int64           `json:"swap_total_kb,omitempty"`
	SwapUsedKB       int64           `json:"swap_used_kb,omitempty"`
	CachedKB         int64           `json:"cached_kb,omitempty"`
	DiskMount        string          `json:"disk_mount,omitempty"`
	DiskFS           string          `json:"disk_fs,omitempty"`
	DiskTotalBytes   uint64          `json:"disk_total_bytes,omitempty"`
	DiskUsedBytes    uint64          `json:"disk_used_bytes,omitempty"`
	DiskFreeBytes    uint64          `json:"disk_free_bytes,omitempty"`
	DiskReadBytes    uint64          `json:"disk_read_bytes,omitempty"`
	DiskWriteBytes   uint64          `json:"disk_write_bytes,omitempty"`
	NetRxBytes       uint64          `json:"net_rx_bytes,omitempty"`
	NetTxBytes       uint64          `json:"net_tx_bytes,omitempty"`
	NetInterfaces    []NetInterface  `json:"net_interfaces,omitempty"`
	Disks            []DiskUsageInfo `json:"disks,omitempty"`
	DiskIODevices    []DiskIOInfo    `json:"disk_io_devices,omitempty"`
	TempC            *float64        `json:"temp_c,omitempty"`
	FanRPM           *float64        `json:"fan_rpm,omitempty"`
	Sensors          []SensorInfo    `json:"sensors,omitempty"`
	Pressure         *PressureInfo   `json:"pressure,omitempty"`
	GPUs             []GPUInfo       `json:"gpus,omitempty"`
	VM               *VMInfo         `json:"vm,omitempty"`
	Board            *BoardInfo      `json:"board,omitempty"`
	PodmanOK         bool            `json:"podman_ok"`
	HostPodmanSocket string          `json:"host_podman_socket,omitempty"`
	AutoUpdate       string          `json:"auto_update,omitempty"`
	PodmanVersion    string          `json:"podman_version,omitempty"`
	PodmanError      string          `json:"podman_error,omitempty"`
	PodmanInfo       *PodmanInfo     `json:"podman_info,omitempty"`
}

type NetInterface struct {
	Name      string  `json:"name"`
	RxBytes   uint64  `json:"rx_bytes"`
	TxBytes   uint64  `json:"tx_bytes"`
	RxBps     float64 `json:"rx_bps,omitempty"`
	TxBps     float64 `json:"tx_bps,omitempty"`
	SpeedMbps int     `json:"speed_mbps,omitempty"`
	Duplex    string  `json:"duplex,omitempty"`
	OperState string  `json:"oper_state,omitempty"`
}

// SensorInfo is one slot on one hwmon chip (or an ACPI thermal zone).
// Missing halves are null so "no fan" never reads as a stopped fan.
type SensorInfo struct {
	Chip   string   `json:"chip"`
	Label  string   `json:"label,omitempty"`
	TempC  *float64 `json:"temp_c"`
	FanRPM *float64 `json:"fan_rpm"`
	TripC  *float64 `json:"trip_c,omitempty"`
}

// PressureEntry is one row of /proc/pressure/*: some/full averages and totals.
type PressureEntry struct {
	Ready      bool    `json:"ready"`
	SomeAvg10  float64 `json:"some_avg10"`
	SomeAvg60  float64 `json:"some_avg60"`
	SomeAvg300 float64 `json:"some_avg300"`
	SomeTotal  uint64  `json:"some_total"`
	FullAvg10  float64 `json:"full_avg10"`
	FullAvg60  float64 `json:"full_avg60"`
	FullAvg300 float64 `json:"full_avg300"`
	FullTotal  uint64  `json:"full_total"`
}

type PressureInfo struct {
	Ready bool          `json:"ready"`
	CPU   PressureEntry `json:"cpu"`
	Mem   PressureEntry `json:"mem"`
	IO    PressureEntry `json:"io"`
}

type GPUInfo struct {
	Card           string   `json:"card"`
	Driver         string   `json:"driver,omitempty"`
	BusyPct        *float64 `json:"busy_pct"`
	VramUsedBytes  uint64   `json:"vram_used_bytes"`
	VramTotalBytes uint64   `json:"vram_total_bytes"`
	PowerW         *float64 `json:"power_w,omitempty"`
	TempC          *float64 `json:"temp_c"`
	TripC          *float64 `json:"trip_c,omitempty"`
}

type DiskUsageInfo struct {
	Mount      string  `json:"mount"`
	FSType     string  `json:"fs_type"`
	UsedPct    float64 `json:"used_pct"`
	TotalBytes uint64  `json:"total_bytes"`
	UsedBytes  uint64  `json:"used_bytes"`
	FreeBytes  uint64  `json:"free_bytes"`
}

type DiskIOInfo struct {
	Device       string  `json:"device"`
	ReadBps      float64 `json:"read_bps"`
	WriteBps     float64 `json:"write_bps"`
	ReadsPerSec  float64 `json:"reads_per_sec"`
	WritesPerSec float64 `json:"writes_per_sec"`
	UtilPct      float64 `json:"util_pct"`
	InFlight     uint64  `json:"in_flight,omitempty"`
}

type VMInfo struct {
	Ready          bool    `json:"ready"`
	SwapInBps      float64 `json:"swap_in_bps"`
	SwapOutBps     float64 `json:"swap_out_bps"`
	DirtyBytes     uint64  `json:"dirty_bytes"`
	WritebackBytes uint64  `json:"writeback_bytes"`
}

type BoardInfo struct {
	Vendor  string `json:"vendor,omitempty"`
	Board   string `json:"board,omitempty"`
	Product string `json:"product,omitempty"`
	BIOS    string `json:"bios,omitempty"`
}

type PodmanInfo struct {
	Version         string   `json:"version,omitempty"`
	APIVersion      string   `json:"api_version,omitempty"`
	Driver          string   `json:"driver,omitempty"`
	RootDir         string   `json:"root_dir,omitempty"`
	RunRoot         string   `json:"run_root,omitempty"`
	SocketPath      string   `json:"socket_path,omitempty"`
	Rootless        bool     `json:"rootless"`
	CgroupManager   string   `json:"cgroup_manager,omitempty"`
	CgroupVersion   string   `json:"cgroup_version,omitempty"`
	EventLogger     string   `json:"event_logger,omitempty"`
	DatabaseBackend string   `json:"database_backend,omitempty"`
	NetworkBackend  string   `json:"network_backend,omitempty"`
	SecurityOptions []string `json:"security_options,omitempty"`
	SelinuxEnabled  bool     `json:"selinux_enabled"`
	ApparmorEnabled bool     `json:"apparmor_enabled"`
	SeccompEnabled  bool     `json:"seccomp_enabled"`
	Containers      int      `json:"containers"`
	Images          int      `json:"images"`
}

type PortMapping struct {
	HostIP        string `json:"host_ip,omitempty"`
	ContainerPort uint16 `json:"container_port"`
	HostPort      uint16 `json:"host_port"`
	Protocol      string `json:"protocol,omitempty"`
}

type ContainerInfo struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Image   string            `json:"image"`
	ImageID string            `json:"image_id,omitempty"`
	State   string            `json:"state"`
	Status  string            `json:"status"`
	Created int64             `json:"created"`
	Ports   []PortMapping     `json:"ports"`
	Stack   string            `json:"stack,omitempty"`
	Service string            `json:"service,omitempty"`
	Labels  map[string]string `json:"-"`
	Stats   *ContainerStats   `json:"stats,omitempty"`
}

type ContainerMount struct {
	Type        string `json:"type"`
	Name        string `json:"name,omitempty"`
	Source      string `json:"source,omitempty"`
	Destination string `json:"destination"`
	ReadOnly    bool   `json:"read_only,omitempty"`
}

// ContainerDetail is the panel-facing subset of `podman inspect` for one
// container: health/process metadata, env, mounts and port bindings.
type ContainerDetail struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Image        string            `json:"image"`
	State        string            `json:"state"`
	Health       string            `json:"health,omitempty"`
	Created      string            `json:"created,omitempty"`
	StartedAt    string            `json:"started_at,omitempty"`
	FinishedAt   string            `json:"finished_at,omitempty"`
	RestartCount int               `json:"restart_count"`
	Pid          int               `json:"pid,omitempty"`
	ExitCode     int               `json:"exit_code,omitempty"`
	Entrypoint   []string          `json:"entrypoint,omitempty"`
	Command      []string          `json:"command,omitempty"`
	Env          []string          `json:"env,omitempty"`
	Mounts       []ContainerMount  `json:"mounts,omitempty"`
	Ports        []PortMapping     `json:"ports,omitempty"`
	NetworkMode  string            `json:"network_mode,omitempty"`
	IPAddress    string            `json:"ip_address,omitempty"`
	Stack        string            `json:"stack,omitempty"`
	Service      string            `json:"service,omitempty"`
	Labels       map[string]string `json:"-"`
}

type ContainerStats struct {
	ID            string  `json:"id"`
	CPUPerc       float64 `json:"cpu_percent"`
	MemUsageBytes uint64  `json:"mem_usage_bytes"`
	MemLimitBytes uint64  `json:"mem_limit_bytes"`
	MemPerc       float64 `json:"mem_percent"`
	PIDs          uint64  `json:"pids"`
	NetRxBytes    uint64  `json:"net_rx_bytes"`
	NetTxBytes    uint64  `json:"net_tx_bytes"`
}

// ExecResult is the result of a one-shot command run inside a container.
type ExecResult struct {
	ID         string `json:"id"`
	Command    string `json:"command"`
	Output     string `json:"output"`
	ExitCode   int    `json:"exit_code"`
	Truncated  bool   `json:"truncated,omitempty"`
	TimedOut   bool   `json:"timed_out,omitempty"`
	DurationMs int64  `json:"duration_ms"`
}

// TunnelInfo is the panel-facing view of a stack's internet sharing binding.
// The visitor email PIN is deliberately not included: the panel owns it.
type TunnelInfo struct {
	StackID       string `json:"stack_id"`
	Service       string `json:"service"`
	ContainerPort int    `json:"container_port"`
	UpstreamPort  int    `json:"upstream_port"`
	// Mode is "quick" or "named"; Hostname is the fixed public address of a
	// named tunnel (the token itself never leaves the node).
	Mode      string `json:"mode,omitempty"`
	Hostname  string `json:"hostname,omitempty"`
	PublicURL string `json:"public_url,omitempty"`
	Status    string `json:"status"` // starting | active | expired | error
	Error     string `json:"error,omitempty"`
	// Lines are the last cloudflared output lines, so the panel can show what
	// the tunnel process is doing (or why it stopped) without a log fetch.
	Lines     []string `json:"lines,omitempty"`
	Attempts  int      `json:"attempts,omitempty"`
	RetryAt   int64    `json:"retry_at,omitempty"`
	EnabledAt int64    `json:"enabled_at"`
	ExpiresAt int64    `json:"expires_at"`
}

// VolumeInfo is a named Podman volume on a node, with optional size and
// in-use metadata. SizeKnown is false when DiskUsage was unavailable.
type VolumeInfo struct {
	Name       string   `json:"name"`
	Driver     string   `json:"driver"`
	SizeBytes  int64    `json:"size_bytes"`
	SizeKnown  bool     `json:"size_known"`
	CreatedAt  string   `json:"created_at,omitempty"`
	InUse      bool     `json:"in_use"`
	UsedBy     []string `json:"used_by,omitempty"`
	IsBrowsing bool     `json:"is_browsing"`
}

// ImageInfo is a local Podman image with its tags and use metadata. InUse is
// true when any container (running or stopped) references the image.
type ImageInfo struct {
	ID        string   `json:"id"`
	ShortID   string   `json:"short_id"`
	Tags      []string `json:"tags"`
	Dangling  bool     `json:"dangling"`
	SizeBytes int64    `json:"size_bytes"`
	Created   int64    `json:"created"`
	InUse     bool     `json:"in_use"`
	UsedBy    []string `json:"used_by,omitempty"`
}

// PurgeFailure reports an image or volume that could not be removed.
type PurgeFailure struct {
	Name  string `json:"name"`
	Error string `json:"error"`
}

// PurgeResult is the outcome of a purge command. Only unused resources are
// ever considered; failures are collected so one stubborn item does not hide
// the rest of the result.
type PurgeResult struct {
	Removed    []string       `json:"removed"`
	Count      int            `json:"count"`
	FreedBytes int64          `json:"freed_bytes,omitempty"`
	Errors     []PurgeFailure `json:"errors,omitempty"`
}

// BrowserInfo is the panel-facing view of an active volume browser container.
// Credentials are never included; only whether auth is enabled and the username.
type BrowserInfo struct {
	Volume        string `json:"volume"`
	Port          int    `json:"port"`
	Auth          bool   `json:"auth"`
	Username      string `json:"username,omitempty"`
	ContainerID   string `json:"container_id,omitempty"`
	ContainerName string `json:"container_name,omitempty"`
}

type StackInfo struct {
	ID             string           `json:"id"`
	Metadata       compose.Metadata `json:"metadata"`
	Status         string           `json:"status"`
	Containers     int              `json:"containers"`
	Running        int              `json:"running"`
	CreatedAt      int64            `json:"created_at"`
	UpdatedAt      int64            `json:"updated_at"`
	ExpiresAt      int64            `json:"expires_at,omitempty"`
	Proxy          *TunnelInfo      `json:"proxy,omitempty"`
	ComposePath    string           `json:"-"`
	RunComposePath string           `json:"-"`
	Dir            string           `json:"-"`
	ProjectName    string           `json:"-"`
	Raw            json.RawMessage  `json:"-"`
}

// StackValidation is the result of parsing and validating a compose file
// without deploying it.
type StackValidation struct {
	Valid    bool   `json:"valid"`
	Name     string `json:"name"`
	Services int    `json:"services"`
}

// StackDetail is the stored compose file and environment for one stack, used
// by the panel's environment editor and in-place redeploy flow.
type StackDetail struct {
	ID      string            `json:"id"`
	Compose string            `json:"compose"`
	Env     map[string]string `json:"env,omitempty"`
}

// StackOp reports a compose action running on the node (deploy, up, down,
// restart, delete) so the panel can show its output while it works.
type StackOp struct {
	StackID   string   `json:"stack_id"`
	Action    string   `json:"action"`
	Step      string   `json:"step"`
	Lines     []string `json:"lines"`
	StartedAt int64    `json:"started_at"`
	UpdatedAt int64    `json:"updated_at"`
	Done      bool     `json:"done"`
	Failed    bool     `json:"failed"`
}

// HistorySample is one compact vitals reading from the node's in-memory ring.
// Field names match the panel's compact history samples so they merge into the
// chart directly.
type HistorySample struct {
	T          int64    `json:"t"`
	CPU        float64  `json:"cpu"`
	Load1      float64  `json:"load1"`
	MemTotalKb int64    `json:"memTotalKb"`
	MemAvailKb int64    `json:"memAvailKb"`
	DiskTotal  uint64   `json:"diskTotal"`
	DiskUsed   uint64   `json:"diskUsed"`
	NetRx      uint64   `json:"netRx"`
	NetTx      uint64   `json:"netTx"`
	DiskRead   uint64   `json:"diskRead"`
	DiskWrite  uint64   `json:"diskWrite"`
	TempC      *float64 `json:"tempC,omitempty"`
	FanRPM     *float64 `json:"fanRpm,omitempty"`
	PsiCpu     *float64 `json:"psiCpu,omitempty"`
	PsiMem     *float64 `json:"psiMem,omitempty"`
	PsiIo      *float64 `json:"psiIo,omitempty"`
	SwapInBps  *float64 `json:"swapInBps,omitempty"`
	SwapOutBps *float64 `json:"swapOutBps,omitempty"`
}

// HistoryQuery asks for a time range, downsampled to step seconds. Cursor is
// the timestamp of the last sample from the previous chunk (0 for the first).
type HistoryQuery struct {
	From   int64 `json:"from,omitempty"`
	To     int64 `json:"to,omitempty"`
	Step   int64 `json:"step,omitempty"`
	Cursor int64 `json:"cursor,omitempty"`
	Limit  int   `json:"limit,omitempty"`
}

// HistoryChunk keeps each command result comfortably below the relay event
// size limit; callers page with Next until Complete is true.
type HistoryChunk struct {
	Samples  []HistorySample `json:"samples"`
	Next     int64           `json:"next,omitempty"`
	Complete bool            `json:"complete"`
	From     int64           `json:"from"`
	To       int64           `json:"to"`
	Step     int64           `json:"step"`
}

type State struct {
	RelayRev      int64                   `json:"relay_rev"`
	Relays        []string                `json:"relays"`
	ActiveRelay   string                  `json:"active_relay"`
	RelayHealth   []rabta.RelayHealthInfo `json:"relay_health,omitempty"`
	NodeID        string                  `json:"node_id"`
	NodeName      string                  `json:"node_name"`
	Fingerprint   string                  `json:"fingerprint"`
	Version       string                  `json:"version"`
	BuildTime     int64                   `json:"build_time,omitempty"`
	UpdatedAt     int64                   `json:"updated_at"`
	Host          HostInfo                `json:"host"`
	Containers    []ContainerInfo         `json:"containers"`
	Stacks        []StackInfo             `json:"stacks"`
	Browsers      []BrowserInfo           `json:"browsers,omitempty"`
	Tunnels       []TunnelInfo            `json:"tunnels,omitempty"`
	CloudflaredOK bool                    `json:"cloudflared_ok"`
	Op            *StackOp                `json:"op,omitempty"`
}

func nowUnix() int64 { return time.Now().Unix() }
