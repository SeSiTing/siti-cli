package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	legacyGrokManagedStart = "# siti-cli: grok model begin"
	legacyGrokManagedEnd   = "# siti-cli: grok model end"
)

// GrokModelID returns the stable model picker ID for a provider.
func GrokModelID(p Provider) string {
	name := strings.ReplaceAll(p.DisplayName(), "_", "-")
	return "siti-" + name
}

// EnsureGrokProvider installs or refreshes a provider-specific, secret-free model entry.
func EnsureGrokProvider(p Provider) (string, bool, error) {
	change, err := PrepareGrok(p)
	if err != nil {
		return "", false, err
	}
	_, err = change.Apply()
	return change.Path, err == nil && change.Changed(), err
}

// GrokConfigReady reports whether at least one siti provider entry is installed.
func GrokConfigReady() bool {
	dir, err := grokConfigDir()
	if err != nil {
		return false
	}
	data, err := os.ReadFile(filepath.Join(dir, "config.toml"))
	if err != nil {
		return false
	}
	return strings.Contains(string(data), "# siti-cli: grok model siti-")
}

func mergeGrokProvider(content string, p Provider) (string, bool, error) {
	original := content
	content, legacy, err := removeGrokBlock(content, legacyGrokManagedStart, legacyGrokManagedEnd)
	if err != nil {
		return "", false, err
	}
	id := GrokModelID(p)
	start := "# siti-cli: grok model " + id + " begin"
	end := "# siti-cli: grok model " + id + " end"
	content, _, err = removeGrokBlock(content, start, end)
	if err != nil {
		return "", false, err
	}
	reModel := regexp.MustCompile(`(?m)^\s*\[model\.(?:"` + regexp.QuoteMeta(id) + `"|` + regexp.QuoteMeta(id) + `)\]\s*$`)
	if reModel.MatchString(content) {
		return "", false, fmt.Errorf("Grok 配置已存在 model.%s，请先重命名或删除", id)
	}

	block := strings.Join([]string{
		start,
		"[model." + strconv.Quote(id) + "]",
		"model = " + strconv.Quote(p.GrokModel()),
		"base_url = " + strconv.Quote(p.GrokBaseURL()),
		"name = " + strconv.Quote(p.DisplayName()+" via siti-cli"),
		"env_key = " + strconv.Quote(p.GrokAuthTokenVar),
		`api_backend = "chat_completions"`,
		end,
	}, "\n")
	if !legacy && strings.Contains(original, block) {
		return original, false, nil
	}
	trimmed := strings.Trim(content, "\n")
	updated := block + "\n"
	if trimmed != "" {
		updated = trimmed + "\n\n" + block + "\n"
	}
	return updated, updated != original, nil
}

func removeGrokBlock(content, startMarker, endMarker string) (string, bool, error) {
	start := strings.Index(content, startMarker)
	end := strings.Index(content, endMarker)
	if strings.Count(content, startMarker) > 1 || strings.Count(content, endMarker) > 1 || (start >= 0) != (end >= 0) || (start >= 0 && end < start) {
		return "", false, fmt.Errorf("Grok 配置中的 siti 管理区块不完整，请手动检查")
	}
	if start < 0 {
		return content, false, nil
	}
	end += len(endMarker)
	return content[:start] + content[end:], true, nil
}

func grokConfigDir() (string, error) {
	if dir := os.Getenv("GROK_HOME"); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".grok"), nil
}

// GrokProviderReady verifies the exact managed entry without touching the file.
func GrokProviderReady(p Provider) bool {
	dir, err := grokConfigDir()
	if err != nil || !p.SupportsGrok() {
		return false
	}
	b, err := os.ReadFile(filepath.Join(dir, "config.toml"))
	if err != nil {
		return false
	}
	_, changed, err := mergeGrokProvider(string(b), p)
	return err == nil && !changed
}
