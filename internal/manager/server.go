package manager

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/cutelitchi/Hydra/internal/manager/web"
	"github.com/cutelitchi/Hydra/pkg/model"
	"github.com/cutelitchi/Hydra/pkg/version"
)

type ServerOptions struct {
	ListenAddr string
	Token      string
	GrafanaURL string
	StoreFile  string
}

type Server struct {
	opts  ServerOptions
	store *Store
	mux   *http.ServeMux
}

func NewServer(opts ServerOptions) *Server {
	if opts.GrafanaURL == "" {
		opts.GrafanaURL = "http://127.0.0.1:3001"
	}
	s := &Server{
		opts:  opts,
		store: NewStore(opts.StoreFile),
		mux:   http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) registerRoutes() {
	// Embedded Management Web UI
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(web.IndexHTML)
	})

	// Agent control-plane APIs
	s.mux.HandleFunc("/api/agent/register", s.handleRegister)
	s.mux.HandleFunc("/api/agent/heartbeat", s.handleHeartbeat)
	s.mux.HandleFunc("/api/agent/config", s.handleAgentConfig)

	// Management UI APIs
	s.mux.HandleFunc("/api/meta", s.handleMeta)
	s.mux.HandleFunc("/api/agents", s.handleListAgents)
	s.mux.HandleFunc("/api/agents/", s.handleAgentAction)
	s.mux.HandleFunc("/api/configs/", s.handleGroupConfig)
	s.mux.HandleFunc("/api/audit", s.handleAudit)
	s.mux.HandleFunc("/api/changelog", s.handleChangelog)

	// Prometheus http_sd compatibility endpoint (Pull mode)
	s.mux.HandleFunc("/api/sd/targets", s.handlePrometheusSD)
}

func (s *Server) checkAgentToken(r *http.Request, bodyToken string) bool {
	if s.opts.Token == "" {
		return true
	}
	if r.Header.Get("X-Hydra-Token") == s.opts.Token {
		return true
	}
	return bodyToken == s.opts.Token
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	var req model.RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !s.checkAgentToken(r, req.Token) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid token"})
		return
	}
	if req.AgentID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "agent_id required"})
		return
	}
	cfg := s.store.RegisterAgent(req)
	writeJSON(w, http.StatusOK, model.RegisterResponse{
		OK:      true,
		AgentID: req.AgentID,
		Config:  cfg,
	})
}

func (s *Server) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	var req model.HeartbeatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !s.checkAgentToken(r, "") {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid token"})
		return
	}
	resp := s.store.RecordHeartbeat(req)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAgentConfig(w http.ResponseWriter, r *http.Request) {
	agentID := r.URL.Query().Get("agent_id")
	cfg := s.store.GetConfigForAgent(agentID)
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleMeta(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"name":        "Hydra",
		"version":     version.Version,
		"grafana_url": s.opts.GrafanaURL,
		"token_hint":  s.opts.Token,
	})
}

func (s *Server) handleListAgents(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"agents": s.store.ListAgents(),
	})
}

func (s *Server) handleAgentAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	// /api/agents/{id}/pause or /api/agents/{id}/resume
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/agents/")
	parts := strings.Split(trimmed, "/")
	if len(parts) != 2 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid path"})
		return
	}
	agentID, action := parts[0], parts[1]
	var desired string
	switch action {
	case "pause":
		desired = "paused"
	case "resume":
		desired = "running"
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported action"})
		return
	}
	if !s.store.SetDesiredState(agentID, desired, "web-admin") {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "agent not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "agent_id": agentID, "desired_state": desired})
}

func (s *Server) handleGroupConfig(w http.ResponseWriter, r *http.Request) {
	group := strings.TrimPrefix(r.URL.Path, "/api/configs/")
	if group == "" {
		group = "default"
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.store.GetGroupConfig(group))
	case http.MethodPut, http.MethodPost:
		var cfg model.CollectConfig
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		updated := s.store.UpdateGroupConfig(group, cfg, "web-admin")
		writeJSON(w, http.StatusOK, updated)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "GET or PUT required"})
	}
}

func (s *Server) handleAudit(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"audits": s.store.ListAudits(100),
	})
}

func (s *Server) handleChangelog(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"current_version": version.Version,
		"releases":        version.Changelog,
	})
}

func (s *Server) handlePrometheusSD(w http.ResponseWriter, _ *http.Request) {
	agents := s.store.ListAgents()
	type sdGroup struct {
		Targets []string          `json:"targets"`
		Labels  map[string]string `json:"labels"`
	}
	out := make([]sdGroup, 0, len(agents))
	for _, a := range agents {
		if a.Status == "offline" {
			continue
		}
		lbl := map[string]string{
			"agent_id": a.AgentID,
			"host":     a.Hostname,
			"group":    a.Group,
		}
		for k, v := range a.Tags {
			lbl[k] = v
		}
		out = append(out, sdGroup{
			Targets: []string{a.IP + ":9100"},
			Labels:  lbl,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
