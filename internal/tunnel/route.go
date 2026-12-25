package tunnel

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	Feilian   = "mac-studio"
	Tailscale = "mac-studio-ts"
)

func StudioTarget(via string) (string, error) {
	switch via {
	case "auto":
		return "", nil
	case "feilian":
		return Feilian, nil
	case "tailscale":
		return Tailscale, nil
	default:
		return "", fmt.Errorf("--via 仅支持 auto、feilian 或 tailscale")
	}
}

type Route struct {
	Target  string           `json:"target"`
	Latency map[string]int64 `json:"latency_ms,omitempty"`
}

// Let OpenSSH expand Include, Match, HostName and Port without opening a session.
func endpoint(ctx context.Context, alias string) (string, string, error) {
	out, err := exec.CommandContext(ctx, "ssh", "-G", alias).Output()
	if err != nil {
		return "", "", err
	}
	var host, port string
	for line := range strings.Lines(string(out)) {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case "hostname":
			host = f[1]
		case "port":
			port = f[1]
		case "proxyjump", "proxycommand":
			if f[1] != "none" {
				return "", "", fmt.Errorf("%s 使用代理，请手动指定路线", alias)
			}
		}
	}
	n, err := strconv.Atoi(port)
	if host == "" || host == alias || err != nil || n < 1 || n > 65535 {
		return "", "", fmt.Errorf("请配置 SSH 别名 %s", alias)
	}
	return host, port, nil
}

func probe(ctx context.Context, alias string) time.Duration {
	host, port, err := endpoint(ctx, alias)
	if err != nil {
		return -1
	}
	if alias == Tailscale {
		warm, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
		_ = exec.CommandContext(warm, "tailscale", "ping", "--c=2", "--timeout=1s", "--", host).Run()
		cancel()
	}
	return banner(ctx, net.JoinHostPort(host, port))
}

func banner(ctx context.Context, addr string) time.Duration {
	start := time.Now()
	deadline := start.Add(2 * time.Second)
	conn, err := (&net.Dialer{Deadline: deadline}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return -1
	}
	defer conn.Close()
	if err = conn.SetDeadline(deadline); err != nil {
		return -1
	}
	line, err := bufio.NewReader(conn).ReadSlice('\n')
	if err != nil || !bytes.HasPrefix(line, []byte("SSH-")) {
		return -1
	}
	return time.Since(start)
}

func Select(ctx context.Context, via string, check bool) (Route, error) {
	return selectWith(ctx, via, check, probe)
}

func selectWith(ctx context.Context, via string, check bool, measure func(context.Context, string) time.Duration) (Route, error) {
	target, err := StudioTarget(via)
	if err != nil || target != "" && !check {
		return Route{Target: target}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	aliases := []string{Feilian, Tailscale}
	if target != "" {
		aliases = []string{target}
	}
	type sample struct {
		host    string
		elapsed time.Duration
	}
	results := make(chan sample, len(aliases))
	for _, alias := range aliases {
		go func() { results <- sample{alias, measure(ctx, alias)} }()
	}
	r := Route{Latency: map[string]int64{}}
	best := time.Duration(0)
	for range aliases {
		s := <-results
		if s.elapsed < 0 {
			r.Latency[s.host] = -1
			continue
		}
		r.Latency[s.host] = s.elapsed.Milliseconds()
		cost := s.elapsed
		if s.host == Tailscale {
			cost += 10 * time.Millisecond
		}
		if r.Target == "" || cost < best || cost == best && s.host == Feilian {
			best = cost
			r.Target = s.host
		}
	}
	if r.Target == "" {
		return r, fmt.Errorf("Studio 未返回 SSH 标识，请检查网络和 SSH 别名，或用 --via 指定路线")
	}
	return r, nil
}
