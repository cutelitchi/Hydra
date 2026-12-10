package manager

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/cutelitchi/Hydra/pkg/model"
)

type persistedState struct {
	Agents  map[string]*model.AgentRecord `json:"agents"`
	Configs map[string]model.CollectConfig `json:"configs"`
	Audits  []model.AuditEntry             `json:"audits"`
	NextID  int64                          `json:"next_id"`
}

// Store provides thread-safe persistent storage for MVP (JSON file-backed,
// designed behind clean methods so MySQL/PostgreSQL can drop in later).
type Store struct {
	mu       sync.RWMutex
	filePath string
	state    persistedState
}

func NewStore(filePath string) *Store {
	s := &Store{
		filePath: filePath,
		state: persistedState{
			Agents:  make(map[string]*model.AgentRecord),
			Configs: map[string]model.CollectConfig{"default": model.DefaultCollectConfig()},
			Audits:  make([]model.AuditEntry, 0),
			NextID:  1,
		},
	}
	s.load()
	return s
}

func (s *Store) load() {
	if s.filePath == "" {
		return
	}
	b, err := os.ReadFile(s.filePath)
	if err != nil {
		return
	}
	var st persistedState
	if err := json.Unmarshal(b, &st); err == nil {
		if st.Agents == nil {
			st.Agents = make(map[string]*model.AgentRecord)
		}
		if st.Configs == nil {
			st.Configs = map[string]model.CollectConfig{"default": model.DefaultCollectConfig()}
		}
		if st.NextID <= 0 {
			st.NextID = int64(len(st.Audits) + 1)
		}
		s.state = st
	}
}

func (s *Store) saveLocked() {
	if s.filePath == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(s.filePath), 0o755)
	if b, err := json.MarshalIndent(s.state, "", "  "); err == nil {
		_ = os.WriteFile(s.filePath, b, 0o644)
	}
}

func (s *Store) RegisterAgent(req model.RegisterRequest) model.CollectConfig {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	group := req.Group
	if group == "" {
		group = "default"
	}
	rec, exists := s.state.Agents[req.AgentID]
	if !exists {
		rec = &model.AgentRecord{
			AgentID:      req.AgentID,
			DesiredState: "running",
			RegisteredAt: now,
		}
		s.state.Agents[req.AgentID] = rec
	}
	rec.Hostname = req.Hostname
	rec.IP = req.IP
	rec.OS = req.OS
	rec.Arch = req.Arch
	rec.Version = req.Version
	rec.Group = group
	rec.Tags = req.Tags
	rec.LastHeartbeat = now

	cfg, ok := s.state.Configs[group]
	if !ok {
		cfg = s.state.Configs["default"]
	}
	s.appendAuditLocked("agent", "register", req.AgentID, req.Hostname+" ("+req.IP+")")
	s.saveLocked()
	return cfg
}

func (s *Store) RecordHeartbeat(req model.HeartbeatRequest) model.HeartbeatResponse {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	rec, exists := s.state.Agents[req.AgentID]
	if !exists {
		rec = &model.AgentRecord{
			AgentID:      req.AgentID,
			Group:        "default",
			DesiredState: "running",
			RegisteredAt: now,
		}
		s.state.Agents[req.AgentID] = rec
	}
	if req.Hostname != "" {
		rec.Hostname = req.Hostname
	}
	if req.IP != "" {
		rec.IP = req.IP
	}
	if req.Version != "" {
		rec.Version = req.Version
	}
	rec.ConfigVersion = req.ConfigVersion
	rec.DegradedLevel = req.DegradedLevel
	rec.SelfCPUPercent = req.SelfCPUPercent
	rec.SelfMemMB = req.SelfMemMB
	rec.DroppedSamples = req.DroppedSamples
	rec.LocalDisabled = req.LocalDisabled
	rec.LastHeartbeat = now

	cfg, ok := s.state.Configs[rec.Group]
	if !ok {
		cfg = s.state.Configs["default"]
	}
	s.saveLocked()

	return model.HeartbeatResponse{
		OK:            true,
		DesiredState:  rec.DesiredState,
		ConfigVersion: cfg.Version,
	}
}

func (s *Store) GetConfigForAgent(agentID string) model.CollectConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	group := "default"
	if rec, ok := s.state.Agents[agentID]; ok && rec.Group != "" {
		group = rec.Group
	}
	if cfg, ok := s.state.Configs[group]; ok {
		return cfg
	}
	return s.state.Configs["default"]
}

func (s *Store) GetGroupConfig(group string) model.CollectConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if cfg, ok := s.state.Configs[group]; ok {
		return cfg
	}
	return s.state.Configs["default"]
}

func (s *Store) UpdateGroupConfig(group string, cfg model.CollectConfig, operator string) model.CollectConfig {
	s.mu.Lock()
	defer s.mu.Unlock()

	if group == "" {
		group = "default"
	}
	if cfg.IntervalSec < 15 {
		cfg.IntervalSec = 15
	}
	if cfg.PluginTimeout <= 0 || cfg.PluginTimeout > 10 {
		cfg.PluginTimeout = 3
	}
	prev := s.state.Configs[group]
	cfg.Version = prev.Version + 1
	s.state.Configs[group] = cfg
	s.appendAuditLocked(operator, "update_config", group, "配置热更新至 v"+itoa(cfg.Version))
	s.saveLocked()
	return cfg
}

func (s *Store) SetDesiredState(agentID, state, operator string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.state.Agents[agentID]
	if !ok {
		return false
	}
	rec.DesiredState = state
	s.appendAuditLocked(operator, "set_state_"+state, agentID, rec.Hostname+" -> "+state)
	s.saveLocked()
	return true
}

func (s *Store) ListAgents() []model.AgentRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()

	now := time.Now()
	list := make([]model.AgentRecord, 0, len(s.state.Agents))
	for _, rec := range s.state.Agents {
		cp := *rec
		switch {
		case now.Sub(cp.LastHeartbeat) > 60*time.Second:
			cp.Status = "offline"
		case cp.LocalDisabled:
			cp.Status = "disabled"
		case cp.DesiredState == "paused":
			cp.Status = "paused"
		case cp.DegradedLevel > 0:
			cp.Status = "degraded"
		default:
			cp.Status = "online"
		}
		list = append(list, cp)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].LastHeartbeat.After(list[j].LastHeartbeat)
	})
	return list
}

func (s *Store) ListAudits(limit int) []model.AuditEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 {
		limit = 50
	}
	n := len(s.state.Audits)
	out := make([]model.AuditEntry, 0, min(n, limit))
	for i := n - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, s.state.Audits[i])
	}
	return out
}

func (s *Store) appendAuditLocked(operator, action, target, detail string) {
	if operator == "" {
		operator = "admin"
	}
	s.state.Audits = append(s.state.Audits, model.AuditEntry{
		ID:        s.state.NextID,
		Timestamp: time.Now(),
		Operator:  operator,
		Action:    action,
		Target:    target,
		Detail:    detail,
	})
	s.state.NextID++
	if len(s.state.Audits) > 500 {
		s.state.Audits = s.state.Audits[len(s.state.Audits)-500:]
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
