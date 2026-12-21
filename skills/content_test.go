package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstructions(t *testing.T) {
	for _, name := range List() {
		if _, e := Read(name, ""); e != nil {
			t.Fatal(e)
		}
	}
	if _, err := Read("siti", "../siti-shared/SKILL.md"); err == nil {
		t.Fatal("parent traversal")
	}
	for _, s := range []string{"ai", "network", "tools", "commands", "proxy", "tunnel", "profile", "troubleshooting"} {
		if data, err := Read("siti", "references/"+s+".md"); err != nil || len(data) == 0 {
			t.Fatal(s, err)
		}
	}
	dir := filepath.Join(t.TempDir(), "target")
	path, err := Install(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("preview wrote files")
	}
	for range 2 {
		if _, err := Install(dir, false); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, []byte("local"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(dir, false); err == nil {
		t.Fatal("overwrote local entry")
	}
}
