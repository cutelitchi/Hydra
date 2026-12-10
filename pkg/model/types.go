package model

import "time"

// MetricSample represents a single Prometheus-compatible time-series sample.
type MetricSample struct {
	Name      string
	Labels    map[string]string
	Value     float64
	Timestamp int64 // Unix milliseconds
}

// ProbeTarget defines a lightweight HTTP or TCP business probe.
type ProbeTarget struct {
	Name    string `json:"name"`
	Type    string `json:"type"` // "http" | "tcp"
	Target  string `json:"target"`
	Timeout int    `json:"timeout_sec"`
}

// CollectConfig is the hot-reloadable configuration pushed from Manager to Agent.
type CollectConfig struct {
	Version         int           `json:"version"`
	IntervalSec     int           `json:"interval_sec"`      // enforced >= 15s
	PluginTimeout   int           `json:"plugin_timeout_sec"` // default 3s
	EnableHost      bool          `json:"enable_host"`
	EnableDocker    bool          `json:"enable_docker"`
	EnableProbe     bool          `json:"enable_probe"`
	MaxContainers   int           `json:"max_containers"`
	MaxSamplesBatch int           `json:"max_samples_batch"`
	Probes          []ProbeTarget `json:"probes"`
}

// DefaultCollectConfig returns a safe baseline collection config.
func DefaultCollectConfig() CollectConfig {
	return CollectConfig{
		Version:         1,
		IntervalSec:     15,
		PluginTimeout:   3,
		EnableHost:      true,
		EnableDocker:    true,
		EnableProbe:     true,
		MaxContainers:   200,
		MaxSamplesBatch: 5000,
		Probes: []ProbeTarget{
			{
				Name:    "victoriametrics-health",
				Type:    "http",
				Target:  "http://127.0.0.1:8428/health",
				Timeout: 3,
			},
		},
	}
}

// RegisterRequest is sent by Agent on startup.
type RegisterRequest struct {
	AgentID  string            `json:"agent_id"`
	Hostname string            `json:"hostname"`
	IP       string            `json:"ip"`
	OS       string            `json:"os"`
	Arch     string            `json:"arch"`
	Version  string            `json:"version"`
	Group    string            `json:"group"`
	Tags     map[string]string `json:"tags"`
	Token    string            `json:"token"`
}

type RegisterResponse struct {
	OK      bool          `json:"ok"`
	AgentID string        `json:"agent_id"`
	Config  CollectConfig `json:"config"`
}

// HeartbeatRequest is sent periodically by Agent to Manager.
type HeartbeatRequest struct {
	AgentID        string  `json:"agent_id"`
	Hostname       string  `json:"hostname"`
	IP             string  `json:"ip"`
	Version        string  `json:"version"`
	ConfigVersion  int     `json:"config_version"`
	Paused         bool    `json:"paused"`
	DegradedLevel  int     `json:"degraded_level"` // 0=normal, 1=degraded, 2=minimal
	SelfCPUPercent float64 `json:"self_cpu_percent"`
	SelfMemMB      float64 `json:"self_mem_mb"`
	DroppedSamples int64   `json:"dropped_samples"`
	LocalDisabled  bool    `json:"local_disabled"`
}

// HeartbeatResponse carries control commands from Manager back to Agent.
type HeartbeatResponse struct {
	OK            bool   `json:"ok"`
	DesiredState  string `json:"desired_state"`  // "running" | "paused"
	ConfigVersion int    `json:"config_version"` // triggers hot-reload if changed
}

// AgentRecord is persisted by Manager for UI display and status tracking.
type AgentRecord struct {
	AgentID        string            `json:"agent_id"`
	Hostname       string            `json:"hostname"`
	IP             string            `json:"ip"`
	OS             string            `json:"os"`
	Arch           string            `json:"arch"`
	Version        string            `json:"version"`
	Group          string            `json:"group"`
	Tags           map[string]string `json:"tags"`
	DesiredState   string            `json:"desired_state"` // "running" | "paused"
	Status         string            `json:"status"`        // computed: online / offline / paused / degraded / disabled
	ConfigVersion  int               `json:"config_version"`
	DegradedLevel  int               `json:"degraded_level"`
	SelfCPUPercent float64           `json:"self_cpu_percent"`
	SelfMemMB      float64           `json:"self_mem_mb"`
	DroppedSamples int64             `json:"dropped_samples"`
	LocalDisabled  bool              `json:"local_disabled"`
	RegisteredAt   time.Time         `json:"registered_at"`
	LastHeartbeat  time.Time         `json:"last_heartbeat"`
}

// AuditEntry tracks operator actions for accountability.
type AuditEntry struct {
	ID        int64     `json:"id"`
	Timestamp time.Time `json:"timestamp"`
	Operator  string    `json:"operator"`
	Action    string    `json:"action"`
	Target    string    `json:"target"`
	Detail    string    `json:"detail"`
}
