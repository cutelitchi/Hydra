package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/cutelitchi/Hydra/pkg/model"
)

type ManagerClient struct {
	baseURL string
	token   string
	client  *http.Client
}

func NewManagerClient(baseURL, token string) *ManagerClient {
	return &ManagerClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		client:  &http.Client{Timeout: 5 * time.Second},
	}
}

func (c *ManagerClient) Register(ctx context.Context, req model.RegisterRequest) (*model.RegisterResponse, error) {
	if c.baseURL == "" {
		return nil, nil
	}
	req.Token = c.token
	var resp model.RegisterResponse
	if err := c.doJSON(ctx, http.MethodPost, "/api/agent/register", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *ManagerClient) Heartbeat(ctx context.Context, req model.HeartbeatRequest) (*model.HeartbeatResponse, error) {
	if c.baseURL == "" {
		return nil, nil
	}
	var resp model.HeartbeatResponse
	if err := c.doJSON(ctx, http.MethodPost, "/api/agent/heartbeat", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *ManagerClient) FetchConfig(ctx context.Context, agentID string) (*model.CollectConfig, error) {
	if c.baseURL == "" {
		return nil, nil
	}
	var cfg model.CollectConfig
	if err := c.doJSON(ctx, http.MethodGet, "/api/agent/config?agent_id="+agentID, nil, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *ManagerClient) doJSON(ctx context.Context, method, path string, body any, out any) error {
	var r bytes.Reader
	var req *http.Request
	var err error
	if body != nil {
		b, mErr := json.Marshal(body)
		if mErr != nil {
			return mErr
		}
		r = *bytes.NewReader(b)
		req, err = http.NewRequestWithContext(ctx, method, c.baseURL+path, &r)
	} else {
		req, err = http.NewRequestWithContext(ctx, method, c.baseURL+path, nil)
	}
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("X-Hydra-Token", c.token)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("manager %s %s returned HTTP %d", method, path, resp.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}
