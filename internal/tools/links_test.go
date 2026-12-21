package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func linkFixture(t *testing.T) (string, string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "bin")
	if err = os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return home, dir
}

func createLink(t *testing.T, dir, name, target string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestInspectLinks(t *testing.T) {
	home, dir := linkFixture(t)
	alias := createLink(t, home, "alias", "bin")
	nested := filepath.Join(dir, "nested")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plain"), []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	createLink(t, dir, "live", "plain")
	createLink(t, dir, "directory", "nested")
	createLink(t, nested, "not-recursive", "gone")
	createLink(t, dir, ".hidden", "gone")
	createLink(t, dir, "missing", "../target")
	createLink(t, dir, "absolute", filepath.Join(home, "gone"))
	createLink(t, dir, "loop", "loop")
	createLink(t, dir, "not-dir", "plain/child")
	path := ":relative:" + alias + ":" + dir + ":" + dir
	got := InspectLinks(path)
	want := map[string]string{"missing": "planned", "absolute": "planned", "loop": "skipped", "not-dir": "skipped"}
	if len(got) != len(want) {
		t.Fatal(got)
	}
	for _, i := range got {
		if filepath.Dir(i.Path) != dir || want[filepath.Base(i.Path)] != i.Status || i.Broken != (i.Status == "planned") {
			t.Fatal(i)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".siti")); !os.IsNotExist(err) {
		t.Fatal("scan created backup")
	}
}

func TestMoveLinks(t *testing.T) {
	home, dir := linkFixture(t)
	other := filepath.Join(home, "more")
	if err := os.Mkdir(other, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(home, "absent")
	createLink(t, dir, "same", "../absent")
	createLink(t, other, "same", target)
	loop := createLink(t, dir, "loop", "loop")
	got := InspectLinks(dir + ":" + other)
	if len(got) != 3 {
		t.Fatal(got)
	}
	if err := MoveLinks(got); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.Readlink(loop); err != nil || raw != "loop" {
		t.Fatal("loop changed")
	}
	var manifest string
	for _, i := range got {
		if !i.Broken {
			continue
		}
		if i.Status != "moved" || i.Backup == "" {
			t.Fatal(i)
		}
		if _, err := os.Lstat(i.Path); !os.IsNotExist(err) {
			t.Fatal("original still present")
		}
		if raw, err := os.Readlink(i.Backup); err != nil || raw != i.Target {
			t.Fatal("backup differs", i)
		}
		if info, err := os.Stat(filepath.Dir(i.Backup)); err != nil || info.Mode().Perm() != 0700 {
			t.Fatal("backup directory permissions")
		}
		manifest = filepath.Join(filepath.Dir(i.Backup), "manifest.json")
	}
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var plan []LinkIssue
	if json.Unmarshal(data, &plan) != nil || len(plan) != 2 {
		t.Fatal(string(data))
	}
	if info, err := os.Stat(manifest); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("manifest permissions")
	}
	next := InspectLinks(dir + ":" + other)
	if len(next) != 1 || next[0].Path != loop || MoveLinks(next) != nil {
		t.Fatal(next)
	}
	sets, err := os.ReadDir(filepath.Join(home, ".siti/link-backups"))
	if err != nil || len(sets) != 1 {
		t.Fatal("unexpected backup on no-op", err)
	}
	for _, i := range plan {
		if err := os.Rename(i.Backup, i.Path); err != nil {
			t.Fatal(err)
		}
		if raw, err := os.Readlink(i.Path); err != nil || raw != i.Target {
			t.Fatal("restore failed")
		}
	}
}

func TestLinkPlanChanges(t *testing.T) {
	for _, name := range []string{"regular file", "new link", "target revived", "directory replaced", "mode changed", "backup blocked", "backup escapes home"} {
		t.Run(name, func(t *testing.T) {
			home, dir := linkFixture(t)
			first := createLink(t, dir, "a", "missing")
			second := createLink(t, dir, "b", "absent")
			issues := InspectLinks(dir)
			if len(issues) != 2 || issues[1].Status != "planned" {
				t.Fatal(issues)
			}
			var err error
			switch name {
			case "regular file", "new link":
				if err = os.Remove(second); err != nil {
					t.Fatal(err)
				}
				if name == "regular file" {
					err = os.WriteFile(second, []byte("keep"), 0600)
				} else {
					err = os.Symlink("another", second)
				}
			case "target revived":
				err = os.WriteFile(filepath.Join(dir, "absent"), []byte("valid"), 0600)
			case "directory replaced":
				old := filepath.Join(home, "old")
				if err = os.Rename(dir, old); err != nil {
					t.Fatal(err)
				}
				if err = os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
				createLink(t, dir, "a", "missing")
				createLink(t, dir, "b", "absent")
			case "mode changed":
				err = os.Chmod(dir, 0777)
			case "backup blocked":
				err = os.WriteFile(filepath.Join(home, ".siti"), nil, 0600)
			case "backup escapes home":
				err = os.Symlink(t.TempDir(), filepath.Join(home, ".siti"))
			}
			if err != nil {
				t.Fatal(err)
			}
			if MoveLinks(issues) == nil {
				t.Fatal("unsafe plan applied")
			}
			if _, err = os.Readlink(first); err != nil {
				t.Fatal("partial change on failed preflight", err)
			}
			if _, err = os.Lstat(second); err != nil {
				t.Fatal("changed entry removed", err)
			}
		})
	}
}

func TestLinkChangedDuringMove(t *testing.T) {
	for _, change := range []string{"target restored", "entry replaced", "original occupied"} {
		t.Run(change, func(t *testing.T) {
			home, dir := linkFixture(t)
			p := createLink(t, dir, "cmd", "gone")
			plan := InspectLinks(dir)
			if len(plan) != 1 || plan[0].Status != "planned" {
				t.Fatal(plan)
			}
			item := plan[0]
			item.Backup = filepath.Join(home, "saved")
			src, err := os.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer src.Close()
			dst, err := os.Open(home)
			if err != nil {
				t.Fatal(err)
			}
			defer dst.Close()
			write := func(p, s string) {
				t.Helper()
				if err := os.WriteFile(p, []byte(s), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if change == "entry replaced" {
				if err := os.Remove(p); err != nil {
					t.Fatal(err)
				}
				write(p, "replacement")
			}
			if err := os.Rename(p, item.Backup); err != nil {
				t.Fatal(err)
			}
			if change != "entry replaced" {
				write(filepath.Join(dir, "gone"), "restored")
			}
			if change == "original occupied" {
				write(p, "occupied")
			}
			if err := item.verifyMove(src, dst); err == nil {
				t.Fatal("race went unnoticed")
			}
			want := map[string]string{"target restored": "restored", "entry replaced": "replacement", "original occupied": "occupied"}
			if data, err := os.ReadFile(p); err != nil || string(data) != want[change] {
				t.Fatalf("original path: %q %v", data, err)
			}
			if _, err := os.Lstat(item.Backup); err != nil {
				t.Fatal("missing backup", err)
			}
		})
	}
}

func TestProtectedLinkDirs(t *testing.T) {
	for _, mode := range []os.FileMode{0777, 0775, 0555} {
		t.Run(mode.String(), func(t *testing.T) {
			home, dir := linkFixture(t)
			p := createLink(t, dir, "old", "absent")
			if err := os.Chmod(dir, mode); err != nil {
				t.Fatal(err)
			}
			defer os.Chmod(dir, 0700)
			rows := InspectLinks(dir)
			if len(rows) != 1 || !rows[0].Broken || rows[0].Reason != "protected" || rows[0].Status != "skipped" {
				t.Fatal(rows)
			}
			if err := MoveLinks(rows); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Readlink(p); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(home, ".siti")); !os.IsNotExist(err) {
				t.Fatal("unnecessary backup")
			}
		})
	}
}
