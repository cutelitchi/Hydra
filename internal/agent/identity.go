package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/google/uuid"
)

type HostIdentity struct {
	AgentID  string
	Hostname string
	IP       string
	OS       string
	Arch     string
}

// LoadOrCreateIdentity produces a stable agent_id resistant to VM hostname cloning or IP drift.
func LoadOrCreateIdentity(idFile string) HostIdentity {
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "unknown-host"
	}

	agentID := readTrimmed(idFile)
	if agentID == "" {
		if mid := readTrimmed("/etc/machine-id"); mid != "" {
			sum := sha256.Sum256([]byte("hydra:" + mid))
			agentID = "hydra-" + hex.EncodeToString(sum[:8])
		} else {
			agentID = "hydra-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
		}
		if idFile != "" {
			_ = os.MkdirAll(filepath.Dir(idFile), 0o755)
			_ = os.WriteFile(idFile, []byte(agentID+"\n"), 0o644)
		}
	}

	return HostIdentity{
		AgentID:  agentID,
		Hostname: hostname,
		IP:       detectPrimaryIP(),
		OS:       runtime.GOOS,
		Arch:     runtime.GOARCH,
	}
}

func readTrimmed(path string) string {
	if path == "" {
		return ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func detectPrimaryIP() string {
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err == nil {
		defer conn.Close()
		if addr, ok := conn.LocalAddr().(*net.UDPAddr); ok {
			return addr.IP.String()
		}
	}
	ifaces, err := net.Interfaces()
	if err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, _ := iface.Addrs()
			for _, a := range addrs {
				if ipNet, ok := a.(*net.IPNet); ok && ipNet.IP.To4() != nil {
					return ipNet.IP.String()
				}
			}
		}
	}
	return "127.0.0.1"
}
