package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCodexRollbackAndIsolation(t *testing.T) {
	home := withFakeHome(t)
	t.Setenv("CODEX_HOME", "")
	dir := filepath.Join(home, ".codex")
	path := filepath.Join(dir, "config.toml")
	cfg := CodexProviderConfig{ProviderName: "test", DisplayName: "test", Model: "a", AuthCommand: "siti", BaseURL: "https://example.com/v1"}
	_, backup, changed, err := ApplyCodexConfig(cfg)
	if err != nil || !changed {
		t.Fatal(err)
	}
	if info, err := os.Stat(backup); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
	t.Setenv("CODEX_HOME", home)
	if _, err := PrepareCodexRollback(); err == nil {
		t.Fatal("cross-home rollback")
	}
	t.Setenv("CODEX_HOME", dir)
	change, err := PrepareCodexRollback()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := change.Apply(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	redo, err := PrepareCodexRollback()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := redo.Apply(); err != nil {
		t.Fatal(err)
	}
	status, err := ReadCodexStatus()
	if err != nil || status.ProviderName != "test" {
		t.Fatal(status, err)
	}
	cfg.Model = "b"
	_, backup, _, err = ApplyCodexConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, backup, "manual edit")
	if _, err := PrepareCodexRollback(); err == nil {
		t.Fatal("tampered backup accepted")
	}
}

func TestConfigConcurrentEdit(t *testing.T) {
	home := withFakeHome(t)
	t.Setenv("CODEX_HOME", home)
	path := filepath.Join(home, "config.toml")
	writeFile(t, path, "other = true\n")
	change, err := PrepareCodex(&CodexProviderConfig{ProviderName: "test", DisplayName: "test", Model: "a", AuthCommand: "siti", BaseURL: "https://example.com/v1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = change.Apply(); err != nil {
		t.Fatal(err)
	}
	undo, err := PrepareCodexRollback()
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, "manual edit")
	if _, err := undo.Apply(); err == nil {
		t.Fatal("concurrent edit lost")
	}
	if _, err := PrepareCodexRollback(); err == nil {
		t.Fatal("manual edit lost")
	}
	if err := change.Undo(); err == nil {
		t.Fatal("undo lost edit")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "manual edit" {
		t.Fatal(err)
	}
}

func TestGrokUndo(t *testing.T) {
	home := withFakeHome(t)
	t.Setenv("GROK_HOME", home)
	path := filepath.Join(home, "config.toml")
	writeFile(t, path, "keep = true\n")
	p, _ := builtInProviders.Find("ali")
	change, err := PrepareGrok(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = change.Apply(); err != nil {
		t.Fatal(err)
	}
	if !GrokProviderReady(p) {
		t.Fatal("missing entry")
	}
	if err = change.Undo(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "keep = true\n" {
		t.Fatal(string(b), err)
	}
}

func TestUnmanagedCodexClearPreservesBytes(t *testing.T) {
	original := "\n# custom\nmodel = \"local\"\n\n"
	if got, err := clearCodexConfig(original); err != nil || got != original {
		t.Fatal(got, err)
	}
	for _, bad := range []string{codexActiveStart, codexActiveStart + "\n" + codexActiveEnd, codexProviderStart + codexProviderEnd, codexActiveEnd + codexActiveStart + codexProviderStart + codexProviderEnd} {
		if _, err := clearCodexConfig(bad); err == nil {
			t.Fatal("accepted partial block")
		}
	}
}

func TestGrokMultipleProvidersNoReorder(t *testing.T) {
	t.Setenv("GROK_HOME", t.TempDir())
	p := Provider{Name: "ALI", GrokBaseURLDefault: "https://coding.example/v1", GrokAuthTokenVar: "ALI_API_KEY", GrokModelVar: "ALI_MODEL", ModelDefault: "test"}
	q := p
	q.Name = "ALI2"
	for _, entry := range []Provider{p, q} {
		if _, changed, err := EnsureGrokProvider(entry); err != nil || !changed {
			t.Fatal(changed, err)
		}
	}
	if _, changed, err := EnsureGrokProvider(p); err != nil || changed || !GrokProviderReady(p) {
		t.Fatal(changed, err)
	}
}
