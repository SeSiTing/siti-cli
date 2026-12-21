package ports

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type Listener struct {
	Port      int    `json:"port"`
	PID       int    `json:"pid"`
	Name      string `json:"process"`
	Directory string `json:"directory,omitempty"`
	Worktree  string `json:"worktree,omitempty"`
	Branch    string `json:"branch,omitempty"`
	start     string
}

func Parse(args []string) ([]int, error) {
	seen := map[int]bool{}
	var result []int
	for _, arg := range args {
		for _, item := range strings.Split(arg, ",") {
			a, b, span := strings.Cut(strings.TrimSpace(item), "-")
			if !span {
				b = a
			}
			lo, e1 := strconv.Atoi(a)
			hi, e2 := strconv.Atoi(b)
			if e1 != nil || e2 != nil || lo < 1 || lo > hi || hi > 65535 {
				return nil, fmt.Errorf("无效的 TCP 端口或范围 %q（1-65535）", item)
			}
			for p := lo; p <= hi; p++ {
				if !seen[p] {
					result = append(result, p)
					seen[p] = true
				}
			}
		}
	}
	return result, nil
}

func parseListeners(data []byte, ports []int) ([]Listener, error) {
	selected := map[int]bool{}
	for _, p := range ports {
		selected[p] = true
	}
	result := []Listener{}
	var pid int
	var name string
	seen := map[[2]int]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" {
			continue
		}
		switch line[0] {
		case 'p':
			pid, _ = strconv.Atoi(line[1:])
			name = ""
		case 'c':
			name = line[1:]
		case 'n':
			i := strings.LastIndexByte(line, ':')
			port, err := strconv.Atoi(line[i+1:])
			if i < 1 || err != nil || pid < 1 || name == "" || port < 1 || port > 65535 {
				return nil, fmt.Errorf("无法解析 lsof 监听记录")
			}
			key := [2]int{port, pid}
			if seen[key] || len(selected) > 0 && !selected[port] {
				continue
			}
			result = append(result, Listener{Port: port, PID: pid, Name: name})
			seen[key] = true
		}
	}
	slices.SortFunc(result, func(a, b Listener) int {
		if a.Port == b.Port {
			return a.PID - b.PID
		}
		return a.Port - b.Port
	})
	return result, nil
}

func List(ctx context.Context, ports []int, details bool) ([]Listener, error) {
	out, err := exec.CommandContext(ctx, "lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-Fpcn").Output()
	if err != nil {
		var e *exec.ExitError
		if errors.As(err, &e) && e.ExitCode() == 1 && len(out) == 0 && len(e.Stderr) == 0 {
			return []Listener{}, nil
		}
		return nil, fmt.Errorf("lsof: %w", err)
	}
	items, err := parseListeners(out, ports)
	if err != nil || !details {
		return items, err
	}
	for i := range items {
		l := &items[i]
		l.start = started(ctx, l.PID)
		pid := strconv.Itoa(l.PID)
		b, err := exec.CommandContext(ctx, "lsof", "-a", "-p", pid, "-d", "cwd", "-Fn").Output()
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "n/") {
				l.Directory = line[1:]
				break
			}
		}
		if l.Directory != "" {
			g := exec.CommandContext(ctx, "git", "-C", l.Directory, "rev-parse", "--show-toplevel", "--abbrev-ref", "HEAD")
			g.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_OPTIONAL_LOCKS=0"}
			if data, e := g.Output(); e == nil {
				if lines := strings.Split(strings.TrimSpace(string(data)), "\n"); len(lines) == 2 && filepath.IsAbs(lines[0]) {
					l.Worktree, l.Branch = lines[0], lines[1]
				}
			}
		}
	}
	return items, nil
}

func started(ctx context.Context, pid int) string {
	b, err := exec.CommandContext(ctx, "ps", "-p", strconv.Itoa(pid), "-o", "lstart=").Output()
	if err != nil {
		return ""
	}
	return string(bytes.TrimSpace(b))
}

func (l Listener) signal(ctx context.Context, sig syscall.Signal) error {
	if l.PID <= 1 || l.PID == os.Getpid() || l.PID == os.Getppid() || l.start == "" {
		return fmt.Errorf("无法安全确认目标 PID %d", l.PID)
	}
	owners, err := List(ctx, []int{l.Port}, false)
	if err != nil {
		return err
	}
	for _, now := range owners {
		if now.PID == l.PID && now.Name == l.Name && started(ctx, l.PID) == l.start {
			return syscall.Kill(l.PID, sig)
		}
	}
	return fmt.Errorf("端口 %d 的监听进程已变化，跳过 PID %d", l.Port, l.PID)
}

func (l Listener) Stop(ctx context.Context, force bool) error {
	if err := l.signal(ctx, syscall.SIGTERM); err != nil {
		return err
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(120 * time.Millisecond):
		}
		items, err := List(ctx, []int{l.Port}, false)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(items, func(n Listener) bool { return n.PID == l.PID }) {
			return nil
		}
		if time.Now().After(deadline) {
			if !force {
				return fmt.Errorf("PID %d 仍在监听端口 %d", l.PID, l.Port)
			}
			if err := l.signal(ctx, syscall.SIGKILL); err != nil {
				return err
			}
			deadline = time.Now().Add(time.Second)
			force = false
		}
	}
}
