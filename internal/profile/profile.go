package profile

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/SeSiTing/siti-cli/internal/config"
	"github.com/SeSiTing/siti-cli/internal/network"
	"github.com/SeSiTing/siti-cli/internal/tunnel"
	"gopkg.in/yaml.v3"
)

type Profile struct {
	Version int    `yaml:"version"`
	Name    string `yaml:"name"`
	Network struct {
		Profile string `yaml:"profile"`
		Reset   bool   `yaml:"reset"`
	} `yaml:"network"`
	Proxy struct {
		Terminal string `yaml:"terminal"`
		Git      string `yaml:"git"`
	} `yaml:"proxy"`
	AI struct {
		Claude string `yaml:"claude"`
		Grok   string `yaml:"grok"`
		Codex  string `yaml:"codex"`
	} `yaml:"ai"`
	Tunnels []string `yaml:"tunnels"`
}

var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

func ValidName(s string) bool { return namePattern.MatchString(s) }

func DefaultConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".siti", "profiles"), nil
}

func ListProfiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	names := []string{}
	for _, entry := range entries {
		name, ok := strings.CutSuffix(entry.Name(), ".yaml")
		if ok && !entry.IsDir() && ValidName(name) {
			names = append(names, name)
		}
	}
	return names, nil
}

func ReadProfile(dir, name string) (Profile, error) {
	var p Profile
	if !ValidName(name) {
		return p, fmt.Errorf("无效的场景名称")
	}
	b, err := os.ReadFile(filepath.Join(dir, name+".yaml"))
	if err != nil {
		return p, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	p.Name = name
	p.Version = 1
	if err := dec.Decode(&p); err != nil {
		return Profile{}, fmt.Errorf("场景 %q 格式错误，请检查字段与缩进", name)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return Profile{}, fmt.Errorf("场景只允许一个 YAML 文档")
	}
	if p.Version != 1 || p.Name != name {
		return Profile{}, fmt.Errorf("version 应为 1，name 应与文件名一致")
	}
	if p.Network.Profile != "" && (p.Network.Reset || !ValidName(p.Network.Profile)) {
		return Profile{}, fmt.Errorf("请仅指定一个有效的 network.profile 或 network.reset")
	}
	for _, v := range []string{p.Proxy.Terminal, p.Proxy.Git} {
		if v != "" && v != "on" && v != "off" {
			return Profile{}, fmt.Errorf("代理仅支持 on 或 off")
		}
	}
	for _, v := range []string{p.AI.Claude, p.AI.Codex, p.AI.Grok} {
		if v != "" && !ValidName(v) {
			return Profile{}, fmt.Errorf("无效的服务商名称")
		}
	}
	seen := map[string]bool{}
	for _, t := range p.Tunnels {
		if !ValidName(t) || seen[t] {
			return Profile{}, fmt.Errorf("隧道名称无效或重复")
		}
		seen[t] = true
	}
	if !p.Persistent() && p.Proxy.Terminal == "" && p.AI.Claude == "" && p.AI.Grok == "" && p.AI.Codex == "" {
		return Profile{}, fmt.Errorf("场景没有任何设置")
	}
	return p, nil
}

func (p Profile) Persistent() bool {
	return p.Network.Reset || p.Network.Profile != "" || p.Proxy.Git != "" || len(p.Tunnels) > 0
}

// ValidateReferences is offline, including when validating another machine's files.
func (p Profile) ValidateReferences() error {
	if p.Network.Profile != "" {
		dir, err := network.DefaultConfigDir()
		if err != nil {
			return err
		}
		if _, err = network.ReadProfile(dir, p.Network.Profile); err != nil {
			return err
		}
	}
	ports := map[int]string{}
	dir, err := tunnel.DefaultConfigDir()
	if err != nil {
		return err
	}
	for _, name := range p.Tunnels {
		t, err := tunnel.ReadProfile(dir, name)
		if err != nil {
			return err
		}
		for _, f := range t.Forwards {
			if existing, ok := ports[f.LocalPort]; ok {
				return fmt.Errorf("隧道 %s 与 %s 的端口 %d 冲突", existing, name, f.LocalPort)
			}
			ports[f.LocalPort] = name
		}
	}
	pp, err := config.ReadProviders()
	if err != nil {
		return err
	}
	for _, name := range []string{p.AI.Claude, p.AI.Grok, p.AI.Codex} {
		if name == "" {
			continue
		}
		selected, ok := pp.Find(name)
		if !ok || selected.IsSkipped(config.ReadSkipList()) {
			return fmt.Errorf("服务商 %s 不存在或已跳过", name)
		}
		if name == p.AI.Grok && !selected.SupportsGrok() || name == p.AI.Codex && !selected.SupportsCodex() {
			return fmt.Errorf("服务商 %s 不支持指定客户端", name)
		}
	}
	return nil
}
