package tools

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNative(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+":"+dir)
	t.Setenv("TRACE", filepath.Join(dir, "calls"))
	for _, name := range Native {
		script := "#!/bin/sh\n" + `echo "$@" >> "$TRACE"
case "$*" in
 "update --check") echo "$CHECK";;
 update) exit 0;;
 version) echo "$VERSION";;
 *) exit 1;;
esac`
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		i := Detect(name)
		if i.Channel != "native" || len(i.Shadowed) > 0 {
			t.Fatal(i)
		}
		for _, bad := range []string{"{}", `{"current":"0.1.2","latest":"0.1.3"}`, `{"current":"0.1.2","latest":"0.1.3","update_available":false}`} {
			t.Setenv("CHECK", bad)
			if i.Check(t.Context()) == nil {
				t.Fatal(bad)
			}
		}
		t.Setenv("CHECK", `{"current":"0.1.9","latest":"0.1.10","update_available":true}`)
		if err := i.Check(t.Context()); err != nil {
			t.Fatal(err)
		}
		t.Setenv("VERSION", "0.1.9")
		if err := i.Upgrade(t.Context(), io.Discard); err == nil {
			t.Fatal("no post-check")
		}
		t.Setenv("VERSION", name+" 0.1.10")
		if err := i.Upgrade(t.Context(), io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(os.Getenv("TRACE"))
	if strings.Contains(string(b), "uv") {
		t.Fatal("legacy upgrader")
	}
}
