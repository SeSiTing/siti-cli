package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Result struct {
	Provider string `json:"provider"`
	Client   string `json:"client"`
	Level    string `json:"level"`
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
	HTTP     int    `json:"http,omitempty"`
	Latency  int64  `json:"duration_ms,omitempty"`
}

func Endpoint(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || u.ForceQuery {
		return nil, fmt.Errorf("无效的服务地址，不能包含凭证、片段或查询参数")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())) {
		return nil, fmt.Errorf("远程 API 需使用 HTTPS")
	}
	return u, nil
}

func validInference(client string, body []byte) bool {
	type block struct {
		Text string
		Type string
	}
	var response struct {
		Content []block
		Choices []struct{ Message struct{ Content string } }
		Output  []struct {
			Type    string
			Content []block
		}
		Error  any
		Status string
	}
	if json.Unmarshal(body, &response) != nil || response.Error != nil || response.Status != "" && response.Status != "completed" {
		return false
	}
	hasText := func(parts []block, kind string) bool {
		for _, p := range parts {
			if (p.Type == kind || p.Type == "") && strings.TrimSpace(p.Text) != "" {
				return true
			}
		}
		return false
	}
	switch client {
	case "claude":
		return hasText(response.Content, "text")
	case "codex":
		for _, m := range response.Output {
			if m.Type == "message" && hasText(m.Content, "output_text") {
				return true
			}
		}
	case "grok":
		for _, m := range response.Choices {
			if strings.TrimSpace(m.Message.Content) != "" {
				return true
			}
		}
	}
	return false
}

func Probe(ctx context.Context, provider, client, level, raw, model, token string) Result {
	r := Result{Provider: provider, Client: client, Level: level, Status: "failed"}
	if raw == "" {
		r.Reason = "unsupported"
		return r
	}
	u, err := Endpoint(raw)
	if err != nil {
		r.Reason = "invalid_endpoint"
		return r
	}
	if level != "network" && token == "" {
		r.Reason = "missing_credential"
		return r
	}
	if level != "network" && strings.TrimSpace(model) == "" {
		r.Reason = "missing_model"
		return r
	}
	if level == "local" {
		r.Status = "ok"
		return r
	}
	method := http.MethodHead
	var body io.Reader
	if level == "live" {
		method = http.MethodPost
		payload := map[string]any{"model": model, "messages": []map[string]string{{"role": "user", "content": "Reply OK"}}, "max_tokens": 8}
		switch client {
		case "claude":
			if !strings.HasSuffix(strings.TrimSuffix(u.Path, "/"), "/v1") {
				u = u.JoinPath("v1")
			}
			u = u.JoinPath("messages")
		case "grok":
			u = u.JoinPath("chat/completions")
		case "codex":
			u = u.JoinPath("responses")
			payload = map[string]any{"model": model, "input": "Reply OK", "max_output_tokens": 32, "store": false}
		default:
			r.Reason = "unsupported"
			return r
		}
		data, _ := json.Marshal(payload)
		body = bytes.NewReader(data)
	} else if level != "network" {
		r.Reason = "invalid_level"
		return r
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		r.Reason = "invalid_endpoint"
		return r
	}
	if level == "live" {
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		if client == "claude" {
			req.Header.Set("anthropic-version", "2023-06-01")
		}
	}
	h := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	start := time.Now()
	resp, err := h.Do(req)
	r.Latency = time.Since(start).Milliseconds()
	if err != nil {
		r.Reason = "connection_failed"
		return r
	}
	defer resp.Body.Close()
	r.HTTP = resp.StatusCode
	if r.HTTP < 200 || r.HTTP >= 300 {
		r.Reason = "http_error"
		switch r.HTTP {
		case 401, 403:
			r.Reason = "access_denied"
		case 404, 405:
			r.Reason = "path_or_method"
		case 429:
			r.Reason = "rate_limited"
		}
		return r
	}
	if level == "live" {
		const limit = 1 << 20
		data, e := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if e != nil || len(data) > limit || !validInference(client, data) {
			r.Reason = "invalid_response"
			return r
		}
	}
	r.Status = "ok"
	return r
}
