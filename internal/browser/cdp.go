package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"time"
)

// CDPClient is a minimal Chrome DevTools HTTP client against a managed browser
// debug endpoint (e.g. http://127.0.0.1:9222).
type CDPClient struct {
	BaseURL string
	HTTP    *http.Client
}

func NewCDP(baseURL string) *CDPClient {
	if baseURL == "" {
		baseURL = "http://127.0.0.1:9222"
	}
	return &CDPClient{BaseURL: baseURL, HTTP: &http.Client{Timeout: 8 * time.Second}}
}

type Target struct {
	ID                   string `json:"id"`
	Type                 string `json:"type"`
	Title                string `json:"title"`
	URL                  string `json:"url"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

func (c *CDPClient) ListTargets(ctx context.Context) ([]Target, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/json/list", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("cdp list http %d: %s", resp.StatusCode, string(b))
	}
	var out []Target
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *CDPClient) NewTab(ctx context.Context, url string) (Target, error) {
	endpoint := c.BaseURL + "/json/new?" + url
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, endpoint, nil)
	if err != nil {
		return Target{}, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		// some chrome builds only accept GET
		req, _ = http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		resp, err = c.HTTP.Do(req)
		if err != nil {
			return Target{}, err
		}
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out Target
	if err := json.Unmarshal(b, &out); err != nil {
		return Target{}, fmt.Errorf("cdp new tab: %w (%s)", err, string(b))
	}
	return out, nil
}

func (c *CDPClient) CloseTab(ctx context.Context, id string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/json/close/"+id, nil)
	if err != nil {
		return err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("cdp close http %d: %s", resp.StatusCode, string(b))
	}
	return nil
}

func (c *CDPClient) Version(ctx context.Context) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/json/version", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	out := map[string]any{}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// OpenManagedDebug starts a managed browser with remote debugging enabled.
func OpenManagedDebug(url, downloads string, port int) error {
	browserPath := DetectBrowser()
	if browserPath == "" {
		return fmt.Errorf("no Chrome/Edge installation detected")
	}
	if port <= 0 {
		port = 9222
	}
	profile, err := EnsureProfile()
	if err != nil {
		return err
	}
	args := []string{
		"--user-data-dir=" + profile,
		fmt.Sprintf("--remote-debugging-port=%d", port),
		"--no-first-run",
		"--no-default-browser-check",
	}
	if downloads != "" {
		args = append(args, "--download-default-directory="+downloads)
	}
	if url != "" {
		args = append(args, url)
	}
	cmd := exec.Command(browserPath, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	return cmd.Start()
}
