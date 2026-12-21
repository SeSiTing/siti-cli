package cmd

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/SeSiTing/siti-cli/internal/network"
	"github.com/SeSiTing/siti-cli/internal/profile"
	"github.com/SeSiTing/siti-cli/internal/tunnel"
)

func profileGitState() (string, error) {
	entries, err := globalGitProxies()
	if err != nil {
		return "", err
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if !isManagedGitProxyKey(e.key) {
			continue
		}
		key := strings.ToLower(e.key)
		if e.value != "http://"+proxyHost+":"+proxyPort || seen[key] {
			return "", fmt.Errorf("Git 全局代理含自定义或重复值，场景不会覆盖，请先用 siti proxy status 检查")
		}
		seen[key] = true
	}
	if len(seen) == 1 {
		return "", fmt.Errorf("Git 全局代理设置不完整，请先用 siti proxy status 检查")
	}
	return onOff(len(seen) > 0), nil
}

func changeGit(before, after string) error {
	actual, err := profileGitState()
	if err != nil {
		return err
	}
	if actual != before {
		return fmt.Errorf("Git 代理已改变，保留当前值")
	}
	if before == after {
		return nil
	}
	if after == "on" {
		err = enableGlobalGitProxy()
	} else {
		_, err = disableGlobalGitProxy()
	}
	if err != nil {
		return fmt.Errorf("写入 Git 失败，请用 siti proxy status 核对两项配置: %w", err)
	}
	actual, err = profileGitState()
	if err != nil {
		return err
	}
	if actual != after {
		return fmt.Errorf("Git 代理写入后校验失败")
	}
	return nil
}

func (plan *profilePlan) addGit(after string) error {
	before, err := profileGitState()
	if err != nil {
		return err
	}
	plan.Steps = append(plan.Steps, profileStep{"proxy.git", before, after, func() (undoStep, error) {
		if err := changeGit(before, after); err != nil {
			return nil, err
		}
		return func() error { return changeGit(after, before) }, nil
	}})
	return nil
}

func (plan *profilePlan) addTunnels(p profile.Profile) error {
	if len(p.Tunnels) == 0 {
		return nil
	}
	m, err := tunnel.NewManager()
	if err != nil {
		return err
	}
	for _, name := range p.Tunnels {
		running, err := m.MasterRunning(name)
		if err != nil {
			return err
		}
		expected, err := tunnel.ReadProfile(m.ConfigDir, name)
		if err != nil {
			return err
		}
		plan.Steps = append(plan.Steps, profileStep{"tunnel." + name, onOff(running), "on", func() (undoStep, error) {
			actual, err := tunnel.ReadProfile(m.ConfigDir, name)
			if err != nil || !reflect.DeepEqual(actual, expected) {
				return nil, fmt.Errorf("隧道配置已改变，请重新预览")
			}
			result, err := m.Up(name)
			if err != nil {
				return nil, err
			}
			var undo undoStep
			if !result.AlreadyRunning {
				undo = func() error { _, err := m.Down(name); return err }
			}
			for _, f := range result.Status.Forwards {
				if !f.Reachable {
					return undo, fmt.Errorf("本地端口 %d 未监听", f.LocalPort)
				}
			}
			return undo, nil
		}})
	}
	return nil
}

func (plan *profilePlan) addNetwork(p profile.Profile) error {
	target := p.Network.Profile
	if target == "" && !p.Network.Reset {
		return nil
	}
	m, err := network.NewManager()
	if err != nil {
		return err
	}
	status, err := m.Status()
	if err != nil {
		return err
	}
	before := "dhcp"
	if status.Active {
		before = status.State.Profile
		if !status.InSync() {
			return fmt.Errorf("网络与托管记录不一致，请先用 siti net status 检查")
		}
	}
	if p.Network.Reset {
		target = "dhcp"
		preview, err := m.PlanReset()
		if err != nil {
			return err
		}
		if !status.Active && !automatic(preview.Before) {
			return fmt.Errorf("场景不会覆盖非托管的手动网络，请先核对 siti net reset --dry-run")
		}
		plan.Steps = append(plan.Steps, profileStep{"network", before, target, func() (undoStep, error) {
			if !status.Active {
				return nil, nil
			}
			live, err := m.Status()
			if err != nil || !reflect.DeepEqual(status, live) {
				return nil, fmt.Errorf("网络已改变，请重新预览")
			}
			if _, err = m.Reset(); err != nil {
				return nil, err
			}
			return func() error {
				current, err := m.PlanReset()
				if err != nil || !automatic(current.Before) || current.Device != preview.Device {
					return fmt.Errorf("网络已改变，保留当前值")
				}
				_, err = m.Apply(before)
				return err
			}, nil
		}})
		return nil
	}
	preview, err := m.Plan(target)
	if err != nil {
		return err
	}
	if !status.Active && !automatic(preview.Before) {
		return fmt.Errorf("场景不会覆盖非托管的手动网络，请先核对 siti net diff %s", target)
	}
	if status.Active && !preview.AlreadyApplied {
		return fmt.Errorf("切换不同的手动网络前请先运行 siti net reset，避免丢失原配置")
	}
	plan.Steps = append(plan.Steps, profileStep{"network", before, target, func() (undoStep, error) {
		if preview.AlreadyApplied {
			return nil, nil
		}
		current, err := m.Plan(target)
		if err != nil || !reflect.DeepEqual(current, preview) {
			return nil, fmt.Errorf("网络已改变，请重新预览")
		}
		applied, err := m.Apply(target)
		if err != nil || applied.AlreadyApplied {
			return nil, err
		}
		return func() error {
			s, err := m.Status()
			if err != nil || !s.InSync() || s.State.Profile != target || s.State.Device != applied.State.Device || !reflect.DeepEqual(s.Live, applied.Live) {
				return fmt.Errorf("网络已改变，保留当前设置")
			}
			_, err = m.Reset()
			return err
		}, nil
	}})
	return nil
}

func automatic(live network.LiveStatus) bool {
	return live.Mode == "DHCP Configuration" && len(live.DNS) == 0
}
