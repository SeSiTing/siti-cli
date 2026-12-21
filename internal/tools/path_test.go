package tools

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestInspectPath(t *testing.T) {
	root := t.TempDir()
	mkdir := func(rel string, mode os.FileMode) string {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(p, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	link := func(rel, target string) string {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.Symlink(target, p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	ok := mkdir("team", 0775)
	shared := mkdir("shared", 0777)
	bin := mkdir("shared/bin", 0755)
	alias := link("alias", "shared/bin")
	nested := link("nested", alias)
	outside := link("shared/elsewhere", ok)
	safeLink := link("safe", mkdir("team/subdir", 0755))
	mkdir("team/shared", 0755)
	sticky := mkdir("temp", 0777|os.ModeSticky)
	private := mkdir("temp/user/bin", 0700)
	missing := filepath.Join(ok, "missing")
	loop := link("loop", "loop")
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path, kind, target string
	}{
		{"group is not world", ok, "", ""},
		{"entry", shared, "world_writable", shared},
		{"parent", bin, "world_writable", shared},
		{"relative link", alias, "world_writable", shared},
		{"nested link", nested, "world_writable", shared},
		{"replaceable link", outside, "world_writable", shared},
		{"link then dotdot", alias + "/..", "world_writable", shared},
		{"lookup cleans dotdot before link", safeLink + "/../shared", "world_writable", shared},
		{"deduplicate aliases", bin + ":" + bin + ":" + alias, "world_writable", shared},
		{"sticky parent", private, "", ""},
		{"sticky entry", sticky + "/./", "world_writable", sticky},
		{"missing", missing, "missing", missing},
		{"regular file", file, "not_directory", file},
		{"link cycle", loop, "unavailable", loop},
		{"empty PATH", "", "empty", ""},
		{"empty component", ok + "::" + ok + ":", "empty", ""},
		{"relative", "local/bin", "relative", "local/bin"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := InspectPath(tc.path)
			if tc.kind == "" && len(got) == 0 {
				return
			}
			want := tc.target
			if tc.kind == "world_writable" {
				want, _ = filepath.EvalSymlinks(want)
			}
			if len(got) != 1 || got[0].Kind != tc.kind || got[0].Path != want {
				t.Fatalf("%q: got %+v, want %s %q", tc.path, got, tc.kind, want)
			}
			if tc.kind == "world_writable" && got[0].Mode.Perm() != 0777 {
				t.Fatalf("missing original permissions: %+v", got)
			}
		})
	}
	got := InspectPath(filepath.Join(sticky, "does-not-exist", "bin"))
	if !slices.ContainsFunc(got, func(i PathIssue) bool { return i.Kind == "world_writable" }) {
		t.Fatalf("sticky directory allows creating missing PATH component: %+v", got)
	}
	if err := os.Chmod(shared, 0755); err != nil {
		t.Fatal(err)
	}
	if got := InspectPath(nested); len(got) != 0 {
		t.Fatalf("permission change not detected: %+v", got)
	}
}
