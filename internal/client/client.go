package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Config struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

func ConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "moosiq", "config.json"), nil
}

func LoadConfig() (Config, error) {
	var cfg Config
	p, err := ConfigPath()
	if err == nil {
		if raw, err := os.ReadFile(p); err == nil {
			_ = json.Unmarshal(raw, &cfg)
		}
	}
	if v := strings.TrimSpace(os.Getenv("MOOSIQ_URL")); v != "" {
		cfg.URL = v
	}
	if v := strings.TrimSpace(os.Getenv("MOOSIQ_TOKEN")); v != "" {
		cfg.Token = v
	}
	cfg.URL = strings.TrimRight(cfg.URL, "/")
	if cfg.URL == "" {
		cfg.URL = "https://moosiq.hamzaalsarakbi.com"
	}
	return cfg, nil
}

func SaveConfig(cfg Config) error {
	p, err := ConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, append(raw, '\n'), 0o600)
}

type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

func New(baseURL, token string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Token:   token,
		HTTP:    &http.Client{Timeout: 45 * time.Second},
	}
}

func (c *Client) do(method, path string, body []byte) ([]byte, int, error) {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, c.BaseURL+path, r)
	if err != nil {
		return nil, 0, err
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode >= 400 {
		var apiErr struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		if json.Unmarshal(out, &apiErr) == nil && apiErr.Message != "" {
			return out, resp.StatusCode, fmt.Errorf("%s (%d): %s", apiErr.Error, resp.StatusCode, apiErr.Message)
		}
		return out, resp.StatusCode, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(out)))
	}
	return out, resp.StatusCode, nil
}

func (c *Client) StartLogin(device string) (code, poll, verifyURL string, err error) {
	raw, _ := json.Marshal(map[string]string{"device": device})
	out, _, err := c.do(http.MethodPost, "/api/cli/start", raw)
	if err != nil {
		return "", "", "", err
	}
	var res struct {
		Code      string `json:"code"`
		Poll      string `json:"poll"`
		VerifyURL string `json:"verify_url"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return "", "", "", err
	}
	return res.Code, res.Poll, res.VerifyURL, nil
}

func (c *Client) PollLogin(poll string) (status, token string, err error) {
	raw, _ := json.Marshal(map[string]string{"poll": poll})
	out, _, err := c.do(http.MethodPost, "/api/cli/poll", raw)
	if err != nil {
		return "", "", err
	}
	var res struct {
		Status string `json:"status"`
		Token  string `json:"token"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return "", "", err
	}
	return res.Status, res.Token, nil
}

func (c *Client) ListSongs(scope string) ([]byte, error) {
	if scope == "" {
		scope = "mine"
	}
	out, _, err := c.do(http.MethodGet, "/api/songs?scope="+url.QueryEscape(scope), nil)
	return out, err
}

func (c *Client) GetSong(slug string) ([]byte, error) {
	out, _, err := c.do(http.MethodGet, "/api/songs/"+url.PathEscape(slug), nil)
	return out, err
}

func (c *Client) UploadSong(songJSON []byte, overwrite bool) ([]byte, error) {
	q := ""
	if overwrite {
		q = "?overwrite=true"
	}
	out, _, err := c.do(http.MethodPost, "/api/songs"+q, songJSON)
	return out, err
}

func (c *Client) ShareSong(slug string, users []string) error {
	raw, _ := json.Marshal(map[string]any{"users": users})
	_, _, err := c.do(http.MethodPut, "/api/songs/"+url.PathEscape(slug)+"/sharing", raw)
	return err
}

func (c *Client) DeleteSong(slug string) error {
	_, _, err := c.do(http.MethodDelete, "/api/songs/"+url.PathEscape(slug), nil)
	return err
}
