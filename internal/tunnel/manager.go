package tunnel

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type commandRunner interface {
	Run(name string, args ...string) error
	Output(name string, args ...string) (string, error)
}

type execCommandRunner struct{}

func (execCommandRunner) Run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func (execCommandRunner) Output(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(out))
		if message != "" {
			return "", fmt.Errorf("%s: %w", message, err)
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

type Manager struct {
	ConfigDir  string
	RuntimeDir string
	ssh        string
	runner     commandRunner
	available  func(int) error
	reachable  func(int) bool
}

type ForwardStatus struct {
	Forward
	Reachable bool
}

type StatusResult struct {
	Profile  Profile
	Running  bool
	Detail   string `json:"-"`
	Forwards []ForwardStatus
}

type UpResult struct {
	Status         StatusResult
	AlreadyRunning bool
}

type DownResult struct {
	Stopped bool
}

func NewManager() (*Manager, error) {
	configDir, err := DefaultConfigDir()
	if err != nil {
		return nil, err
	}
	runtimeDir, err := DefaultRuntimeDir()
	if err != nil {
		return nil, err
	}
	ssh, err := exec.LookPath("ssh")
	if err != nil {
		return nil, fmt.Errorf("未找到 ssh: %w", err)
	}
	return &Manager{
		ConfigDir:  configDir,
		RuntimeDir: runtimeDir,
		ssh:        ssh,
		runner:     execCommandRunner{},
		available:  localPortAvailable,
		reachable:  localPortReachable,
	}, nil
}

func (m *Manager) Up(name string) (UpResult, error) {
	return m.UpVia(context.Background(), name, "")
}

func (m *Manager) CurrentProfile(name string) (Profile, error) {
	p, err := ReadProfile(m.ConfigDir, name)
	if err == nil {
		_, p.Target = m.activeSocket(name, p.Target)
	}
	return p, err
}

func (m *Manager) baseSocket(name string) string {
	return filepath.Join(m.RuntimeDir, "tunnel-"+name+".sock")
}

func (m *Manager) PlanRoute(name, via, current string, running bool) (string, error) {
	if name != "studio" {
		if via != "" {
			return "", fmt.Errorf("--via 仅支持 studio")
		}
		return "", nil
	}
	if via == "" {
		if _, err := os.Stat(filepath.Join(m.ConfigDir, "studio.yaml")); err == nil {
			return "", nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		via = "auto"
	}
	target, err := StudioTarget(via)
	if err != nil {
		return "", err
	}
	if running && target != "" && target != current {
		return "", fmt.Errorf("已通过 %s 运行，请先执行 siti tunnel down studio 再切换", current)
	}
	return via, nil
}

func (m *Manager) UpVia(ctx context.Context, name, via string) (UpResult, error) {
	profile, err := ReadProfile(m.ConfigDir, name)
	if err != nil {
		return UpResult{}, err
	}
	current := m.status(name, profile)
	via, err = m.PlanRoute(name, via, current.Profile.Target, current.Running)
	if err != nil {
		return UpResult{}, err
	}
	if current.Running {
		return UpResult{Status: current, AlreadyRunning: true}, nil
	}

	for _, forward := range profile.Forwards {
		if err := m.available(forward.LocalPort); err != nil {
			return UpResult{}, fmt.Errorf("本地端口 %d 不可用: %w", forward.LocalPort, err)
		}
	}
	if err := os.MkdirAll(m.RuntimeDir, 0o700); err != nil {
		return UpResult{}, fmt.Errorf("创建 tunnel runtime 目录: %w", err)
	}
	if err := os.Chmod(m.RuntimeDir, 0o700); err != nil {
		return UpResult{}, fmt.Errorf("保护 tunnel runtime 目录: %w", err)
	}
	socket := m.socketPath(name)
	if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return UpResult{}, fmt.Errorf("清理旧 tunnel socket: %w", err)
	}

	socket = m.baseSocket(name)
	if via != "" {
		route, err := Select(ctx, via, false)
		if err != nil {
			return UpResult{}, err
		}
		profile.Target = route.Target
		socket = m.baseSocket(name + "." + route.Target)
	}
	args := []string{
		"-M", "-N", "-f", "-T",
		"-S", socket,
		"-o", "ControlMaster=yes",
		"-o", "ControlPersist=no",
		"-o", "ServerAliveInterval=30",
		"-o", "ServerAliveCountMax=3",
		"-o", "ExitOnForwardFailure=yes",
	}
	if via != "" {
		args = append(args, "-o", "StrictHostKeyChecking=yes")
	}
	for _, forward := range profile.Forwards {
		args = append(args, "-L", forwardSpec(forward))
	}
	args = append(args, profile.Target)
	if err := m.runner.Run(m.ssh, args...); err != nil {
		_ = os.Remove(socket)
		return UpResult{}, fmt.Errorf("启动 SSH tunnel: %w", err)
	}

	result := m.status(name, profile)
	if !result.Running {
		_, _ = m.runner.Output(m.ssh, "-S", socket, "-O", "exit", profile.Target)
		_ = os.Remove(socket)
		return UpResult{}, fmt.Errorf("SSH tunnel 启动后未进入运行状态: %s", result.Detail)
	}
	return UpResult{Status: result}, nil
}

func (m *Manager) Down(name string) (DownResult, error) {
	profile, err := m.CurrentProfile(name)
	if err != nil {
		return DownResult{}, err
	}
	current := m.status(name, profile)
	if !current.Running {
		_ = os.Remove(m.socketPath(name))
		return DownResult{}, nil
	}
	socket := m.socketPath(name)
	if _, err := m.runner.Output(m.ssh, "-S", socket, "-O", "exit", profile.Target); err != nil {
		return DownResult{}, fmt.Errorf("关闭 SSH tunnel: %w", err)
	}
	_ = os.Remove(socket)
	return DownResult{Stopped: true}, nil
}

func (m *Manager) Status(name string) (StatusResult, error) {
	profile, err := ReadProfile(m.ConfigDir, name)
	if err != nil {
		return StatusResult{}, err
	}
	return m.status(name, profile), nil
}

func (m *Manager) List() ([]string, error) {
	return ListProfiles(m.ConfigDir)
}

func (m *Manager) status(name string, profile Profile) StatusResult {
	socket, target := m.activeSocket(name, profile.Target)
	profile.Target = target
	detail, err := m.runner.Output(m.ssh, "-S", socket, "-O", "check", profile.Target)
	result := StatusResult{
		Profile:  profile,
		Running:  err == nil,
		Detail:   detail,
		Forwards: make([]ForwardStatus, 0, len(profile.Forwards)),
	}
	if err != nil {
		result.Detail = "SSH master 未运行"
	}
	for _, forward := range profile.Forwards {
		result.Forwards = append(result.Forwards, ForwardStatus{
			Forward:   forward,
			Reachable: err == nil && m.reachable(forward.LocalPort),
		})
	}
	return result
}

func (m *Manager) socketPath(name string) string {
	path, _ := m.activeSocket(name, "")
	return path
}

// Routed sockets use a dot, which is forbidden in profile names. Preserve the legacy path for fixed targets.
func (m *Manager) activeSocket(name, fallback string) (string, string) {
	if name == "studio" {
		for _, alias := range []string{Tailscale, Feilian} {
			path := m.baseSocket(name + "." + alias)
			if _, err := os.Stat(path); err == nil {
				return path, alias
			}
		}
	}
	return m.baseSocket(name), fallback
}

func forwardSpec(forward Forward) string {
	host := forward.RemoteHost
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return "127.0.0.1:" + strconv.Itoa(forward.LocalPort) + ":" + host + ":" + strconv.Itoa(forward.RemotePort)
}

func localPortAvailable(port int) error {
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return err
	}
	return listener.Close()
}

func localPortReachable(port int) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 300*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// MasterRunning avoids opening a forwarded connection during local diagnostics.
func (m *Manager) MasterRunning(name string) (bool, error) {
	profile, err := m.CurrentProfile(name)
	if err != nil {
		return false, err
	}
	if _, err := os.Stat(m.socketPath(name)); os.IsNotExist(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	_, err = m.runner.Output(m.ssh, "-S", m.socketPath(name), "-O", "check", profile.Target)
	return err == nil, nil
}
