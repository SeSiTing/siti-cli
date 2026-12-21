package cmd

import (
	"os"
	"testing"
	"time"
)

func TestLogPlan(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, path := range []string{"old.log", "recent.log", "tiny.log", "notes.txt"} {
		if err := root.WriteFile(path, []byte(path), 0600); err != nil {
			t.Fatal(err)
		}
		if path != "recent.log" {
			old := time.Now().Add(-72 * time.Hour)
			if err := root.Chtimes(path, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := root.Symlink("old.log", "link.log"); err != nil {
		t.Fatal(err)
	}
	files, err := logPlan(root, 24*time.Hour, 0)
	if err != nil || len(files) != 2 {
		t.Fatalf("plan: %+v %v", files, err)
	}
	files, err = logPlan(root, 24*time.Hour, 8)
	if err != nil || len(files) != 1 || files[0].Path != "tiny.log" {
		t.Fatal(files, err)
	}
	if err := root.WriteFile("tiny.log", []byte("new content"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := removeLog(root, files[0]); err == nil {
		t.Fatal("removed changed file")
	}
}
