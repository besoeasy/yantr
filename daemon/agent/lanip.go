package agent

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// lanRoute is one entry from /proc/net/route. Addresses and masks are stored
// in the host byte order used by the kernel (little-endian on supported Linux
// targets).
type lanRoute struct {
	iface       string
	destination uint32
	gateway     uint32
	mask        uint32
	flags       uint32
}

// detectLANIP discovers the host's LAN address. The agent normally runs in a
// container with the host root at /host, so the container's own interfaces
// describe the Podman network rather than the machine. Reading the host proc
// tree through PID 1's network namespace gives the real host routes/addresses.
func detectLANIP() string {
	if root := detectHostRoot(); root != "" {
		return detectLANIPFromProcNet(filepath.Join(root, "proc", "1", "net"))
	}
	if ip := detectLANIPFromProcNet("/proc/1/net"); ip != "" {
		return ip
	}
	return detectLANIPFromProcNet("/proc/net")
}

// detectLANIPFromProcNet reads route/fib_trie/if_inet6 from a proc net
// directory. Tests point it at fixture files.
func detectLANIPFromProcNet(netDir string) string {
	if ip := detectLANIPv4FromProcNet(netDir); ip != "" {
		return ip
	}
	return detectLANIPv6FromProcNet(netDir)
}

func detectLANIPv4FromProcNet(netDir string) string {
	routeData, err := os.ReadFile(filepath.Join(netDir, "route"))
	if err != nil {
		return ""
	}
	fibData, err := os.ReadFile(filepath.Join(netDir, "fib_trie"))
	if err != nil {
		return ""
	}
	return chooseLANIPv4(parseProcNetRoute(routeData), parseFibTrieLocalIPv4(fibData))
}

func detectLANIPv6FromProcNet(netDir string) string {
	data, err := os.ReadFile(filepath.Join(netDir, "if_inet6"))
	if err != nil {
		return ""
	}
	var defaultIface string
	if routeData, err := os.ReadFile(filepath.Join(netDir, "route")); err == nil {
		defaultIface = defaultRouteIface(parseProcNetRoute(routeData))
	}
	return chooseLANIPv6(parseIfInet6(data), defaultIface)
}

func decodeProcNetIPv4(raw string) (uint32, bool) {
	if len(raw) != 8 {
		return 0, false
	}
	b, err := hex.DecodeString(raw)
	if err != nil || len(b) != 4 {
		return 0, false
	}
	// /proc/net/route prints the host-order integer as hex. On little-endian
	// Linux the byte sequence is reversed relative to network order.
	return binary.LittleEndian.Uint32(b), true
}

func parseProcNetRoute(raw []byte) []lanRoute {
	var routes []lanRoute
	sc := bufio.NewScanner(strings.NewReader(string(raw)))
	first := true
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if first {
			first = false
			if len(fields) > 0 && strings.EqualFold(fields[0], "Iface") {
				continue
			}
		}
		if len(fields) < 8 {
			continue
		}
		dest, ok1 := decodeProcNetIPv4(fields[1])
		gw, ok2 := decodeProcNetIPv4(fields[2])
		mask, ok3 := decodeProcNetIPv4(fields[7])
		if !ok1 || !ok2 || !ok3 {
			continue
		}
		flags, _ := hex.DecodeString(fields[3])
		var flagBits uint32
		for _, b := range flags {
			flagBits = flagBits<<8 | uint32(b)
		}
		routes = append(routes, lanRoute{
			iface:       fields[0],
			destination: dest,
			gateway:     gw,
			mask:        mask,
			flags:       flagBits,
		})
	}
	return routes
}

func defaultRouteIface(routes []lanRoute) string {
	for _, r := range routes {
		if r.destination == 0 && r.mask == 0 && r.flags&1 != 0 && r.iface != "" && !skipLANInterface(r.iface) {
			return r.iface
		}
	}
	return ""
}

func parseFibTrieLocalIPv4(raw []byte) []net.IP {
	var out []net.IP
	pending := ""
	sc := bufio.NewScanner(strings.NewReader(string(raw)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "|-- ") || strings.HasPrefix(line, "+-- ") {
			fields := strings.Fields(line)
			candidate := fields[len(fields)-1]
			if ip := net.ParseIP(candidate); ip != nil && ip.To4() != nil {
				pending = candidate
			}
			continue
		}
		if pending == "" || !strings.HasSuffix(line, "/32 host LOCAL") {
			continue
		}
		if ip := net.ParseIP(pending).To4(); ip != nil {
			out = append(out, ip)
		}
		pending = ""
	}
	return out
}

func chooseLANIPv4(routes []lanRoute, locals []net.IP) string {
	if len(locals) == 0 {
		return ""
	}
	usable := make([]net.IP, 0, len(locals))
	for _, ip := range locals {
		if !ip.IsLoopback() && !ip.IsUnspecified() {
			usable = append(usable, ip)
		}
	}
	if len(usable) == 0 {
		return ""
	}

	pickForRoute := func(r lanRoute) string {
		if r.mask == 0 || skipLANInterface(r.iface) || r.flags&1 == 0 {
			return ""
		}
		candidates := make([]net.IP, 0, len(usable))
		for _, ip := range usable {
			if inIPv4Subnet(ip, r.destination, r.mask) {
				candidates = append(candidates, ip)
			}
		}
		if len(candidates) == 0 {
			return ""
		}
		return preferPrivateIPv4(candidates).String()
	}

	if iface := defaultRouteIface(routes); iface != "" {
		for _, r := range routes {
			if r.iface != iface {
				continue
			}
			if ip := pickForRoute(r); ip != "" {
				return ip
			}
		}
	}
	for _, r := range routes {
		if ip := pickForRoute(r); ip != "" {
			return ip
		}
	}
	return preferPrivateIPv4(usable).String()
}

func inIPv4Subnet(ip net.IP, network, mask uint32) bool {
	addr := binary.BigEndian.Uint32(ip.To4())
	return addr&mask == network&mask
}

func preferPrivateIPv4(ips []net.IP) net.IP {
	for _, ip := range ips {
		if isPrivateIPv4(ip) {
			return ip
		}
	}
	return ips[0]
}

func isPrivateIPv4(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return false
	}
	a, b := int(v4[0]), int(v4[1])
	return a == 10 ||
		(a == 172 && b >= 16 && b <= 31) ||
		(a == 192 && b == 168) ||
		(a == 100 && b >= 64 && b <= 127)
}

type inet6Entry struct {
	ip    net.IP
	iface string
}

func parseIfInet6(raw []byte) []inet6Entry {
	var out []inet6Entry
	sc := bufio.NewScanner(strings.NewReader(string(raw)))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 6 {
			continue
		}
		rawIP, err := hex.DecodeString(fields[0])
		if err != nil || len(rawIP) != 16 {
			continue
		}
		out = append(out, inet6Entry{ip: net.IP(rawIP), iface: fields[5]})
	}
	return out
}

func chooseLANIPv6(entries []inet6Entry, defaultIface string) string {
	// Prefer ULA on the default interface, then global, then any ULA. Skip
	// loopback and link-local; those are not usable across the LAN.
	best := ""
	bestRank := 99
	for _, e := range entries {
		if e.ip.IsLoopback() || e.ip.IsLinkLocalUnicast() || skipLANInterface(e.iface) {
			continue
		}
		rank := 10
		if e.ip[0]&0xfe == 0xfc {
			rank = 1
		}
		if e.iface == defaultIface && defaultIface != "" {
			rank--
		}
		if rank < bestRank {
			bestRank = rank
			best = e.ip.String()
		}
	}
	return best
}

func skipLANInterface(name string) bool {
	if skipNetInterface(name) {
		return true
	}
	for _, prefix := range []string{"lxc", "incus", "tailscale", "zt", "dummy"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}
