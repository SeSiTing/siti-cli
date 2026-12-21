package profile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadProfile(t *testing.T) {
	d := t.TempDir()
	t.Setenv("HOME", d)
	t.Setenv("SITI_AI_SKIP", "")
	for _, tc := range []struct {
		data  string
		valid bool
	}{
		{"name: office\nnetwork: {profile: blacklake-proxy}\nproxy: {terminal: off, git: off}\nai: {claude: bailian}\ntunnels: [studio]", true},
		{"name: office\nproxy: {terminal: on}", true},
		{"name: office\nai: {claude: ali}\n---\nproxy: {git: off}", false},
		{"proxy: {terminal: true}", false},
		{"proxy: {terminal: on, token: forbidden}", false},
		{"tunnels: [studio, studio]", false},
		{"tunnels: [../other]", false},
		{"name: home\nproxy: {terminal: on}", false},
		{"network: {profile: blacklake-proxy, reset: true}", false},
		{"ai: {codex: unconfigured}", false},
		{"name: office", false},
	} {
		if err := os.WriteFile(filepath.Join(d, "office.yaml"), []byte(tc.data), 0600); err != nil {
			t.Fatal(err)
		}
		p, err := ReadProfile(d, "office")
		if err == nil {
			err = p.ValidateReferences()
		}
		if (err == nil) != tc.valid {
			t.Fatal(tc, err)
		}
	}
	if _, err := ReadProfile(d, "../office"); err == nil {
		t.Fatal("invalid name accepted")
	}
}
