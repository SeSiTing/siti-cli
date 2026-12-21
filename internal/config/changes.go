package config

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

type fileState struct {
	data   []byte
	exists bool
}

func readFileState(path string) (fileState, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return fileState{}, nil
	}
	if err != nil {
		return fileState{}, err
	}
	if !info.Mode().IsRegular() {
		return fileState{}, fmt.Errorf("只支持普通文件，请检查 %s", path)
	}
	data, err := os.ReadFile(path)
	return fileState{data, true}, err
}

func (s fileState) matches(path string) bool {
	other, err := readFileState(path)
	return err == nil && other.exists == s.exists && bytes.Equal(other.data, s.data)
}

// ClientChange prepares an edit before any client files are touched.
type ClientChange struct {
	Path          string
	before, after fileState
	codex         bool
}

func PrepareGrok(p Provider) (ClientChange, error) {
	if !p.SupportsGrok() {
		return ClientChange{}, fmt.Errorf("服务商 %s 未配置 Grok", p.DisplayName())
	}
	dir, err := grokConfigDir()
	if err != nil {
		return ClientChange{}, err
	}
	change := ClientChange{Path: filepath.Join(dir, "config.toml")}
	change.before, err = readFileState(change.Path)
	if err != nil {
		return ClientChange{}, err
	}
	value, _, err := mergeGrokProvider(string(change.before.data), p)
	change.after = fileState{[]byte(value), true}
	return change, err
}

// PrepareCodex clears managed blocks if cfg is nil.
func PrepareCodex(cfg *CodexProviderConfig) (ClientChange, error) {
	dir, err := codexConfigDir()
	if err != nil {
		return ClientChange{}, err
	}
	change := ClientChange{Path: filepath.Join(dir, "config.toml"), codex: true}
	change.before, err = readFileState(change.Path)
	if err != nil {
		return ClientChange{}, err
	}
	var value string
	if cfg == nil {
		value, err = clearCodexConfig(string(change.before.data))
	} else {
		if cfg.ProviderName == "" || cfg.DisplayName == "" || cfg.BaseURL == "" || cfg.Model == "" || cfg.AuthCommand == "" {
			return ClientChange{}, fmt.Errorf("Codex provider 配置不完整")
		}
		value, err = mergeCodexConfig(string(change.before.data), *cfg)
	}
	change.after = fileState{[]byte(value), change.before.exists || cfg != nil}
	return change, err
}

func (c ClientChange) Changed() bool {
	return c.before.exists != c.after.exists || !bytes.Equal(c.before.data, c.after.data)
}

func (c ClientChange) Apply() (string, error) {
	if !c.Changed() {
		return "", nil
	}
	if !c.before.matches(c.Path) {
		return "", fmt.Errorf("准备后配置有变动，已中止，请重试")
	}
	var backup string
	var err error
	if c.codex {
		backup, err = c.backup()
		if err != nil {
			return "", err
		}
	}
	if err = c.replace(c.before, c.after); err != nil {
		if backup != "" && c.before.matches(c.Path) {
			_ = os.Remove(backup)
		}
		return backup, err
	}
	return backup, nil
}

// Undo only restores the exact bytes written by this operation.
func (c ClientChange) Undo() error {
	if !c.Changed() {
		return nil
	}
	return c.replace(c.after, c.before)
}

func (c ClientChange) replace(expected, newState fileState) error {
	if !expected.matches(c.Path) {
		return fmt.Errorf("检测到并发修改，已保留 %s", c.Path)
	}
	var err error
	if newState.exists {
		err = writeClientConfig(c.Path, newState.data)
	} else {
		err = os.Remove(c.Path)
	}
	if err != nil {
		return err
	}
	if !newState.matches(c.Path) {
		return fmt.Errorf("写入后验证失败，请检查 %s", c.Path)
	}
	return nil
}

func codexBackupDir(path string) (string, error) {
	full, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		state = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(state, "siti", "backups", "codex", fmt.Sprintf("%x", sha256.Sum256([]byte(full)))), nil
}

func (s fileState) fingerprint() string {
	if !s.exists {
		return "missing"
	}
	return fmt.Sprintf("%x", sha256.Sum256(s.data))
}

const backupTime = "20060102T150405.000000000Z"

func (c ClientChange) backup() (string, error) {
	dir, err := codexBackupDir(c.Path)
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	name := "config-" + time.Now().UTC().Format(backupTime) + "-" + c.before.fingerprint() + "-" + c.after.fingerprint() + ".bak"
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	_, err = f.Write(c.before.data)
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

type CodexEntry struct {
	Time                    time.Time `json:"time"`
	Provider                string    `json:"previous"`
	path, original, updated string
}

var backupPattern = regexp.MustCompile(`^config-([0-9]{8}T[0-9]{6}\.[0-9]{9}Z)-(missing|[a-f0-9]{64})-(missing|[a-f0-9]{64})\.bak$`)

func (b CodexEntry) load() (fileState, error) {
	s, err := readFileState(b.path)
	if err != nil || !s.exists {
		return fileState{}, fmt.Errorf("备份不可用")
	}
	s.exists = b.original != "missing"
	if s.fingerprint() != b.original || !s.exists && len(s.data) != 0 {
		return fileState{}, fmt.Errorf("备份已修改，拒绝回退")
	}
	return s, nil
}

func CodexHistory(limit int) ([]CodexEntry, error) {
	dir, err := codexConfigDir()
	if err != nil {
		return nil, err
	}
	state, err := codexBackupDir(filepath.Join(dir, "config.toml"))
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(state)
	if os.IsNotExist(err) {
		return []CodexEntry{}, nil
	}
	if err != nil {
		return nil, err
	}
	result := []CodexEntry{}
	for i := len(entries) - 1; i >= 0 && len(result) < limit; i-- {
		name := entries[i].Name()
		parts := backupPattern.FindStringSubmatch(name)
		if parts == nil {
			continue
		}
		at, err := time.Parse(backupTime, parts[1])
		if err != nil {
			continue
		}
		b := CodexEntry{at, "unmanaged", filepath.Join(state, name), parts[2], parts[3]}
		s, err := b.load()
		if err != nil {
			return nil, err
		}
		status, err := codexStatus("", s.data)
		if err != nil {
			return nil, err
		}
		if status.Managed {
			b.Provider = status.ProviderName
		}
		result = append(result, b)
	}
	return result, nil
}

func PrepareCodexRollback() (ClientChange, error) {
	history, err := CodexHistory(1)
	if err != nil {
		return ClientChange{}, err
	}
	if len(history) == 0 {
		return ClientChange{}, fmt.Errorf("当前 CODEX_HOME 没有可验证的回退记录")
	}
	dir, err := codexConfigDir()
	if err != nil {
		return ClientChange{}, err
	}
	change := ClientChange{Path: filepath.Join(dir, "config.toml"), codex: true}
	change.before, err = readFileState(change.Path)
	if err != nil {
		return ClientChange{}, err
	}
	if change.before.fingerprint() != history[0].updated {
		return ClientChange{}, fmt.Errorf("Codex 配置已由其他操作更改，请手动检查，未回退")
	}
	change.after, err = history[0].load()
	return change, err
}
