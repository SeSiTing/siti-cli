package tools

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

type PathIssue struct {
	Kind string
	Path string
	Mode os.FileMode
}

// InspectPath only reads directory metadata. Never run a program from the PATH under inspection.
func InspectPath(value string) []PathIssue {
	var issues []PathIssue
	seen := make(map[string]bool)
	reported := make(map[PathIssue]bool)
	add := func(kind, path string, mode os.FileMode) {
		item := PathIssue{kind, path, mode}
		if !reported[item] {
			reported[item] = true
			issues = append(issues, item)
		}
	}
	for _, entry := range strings.Split(value, string(os.PathListSeparator)) {
		if seen[entry] {
			continue
		}
		seen[entry] = true
		switch {
		case entry == "":
			add("empty", "", 0)
		case !filepath.IsAbs(entry):
			add("relative", entry, 0)
		default:
			inspectDir(entry, add)
			// exec.LookPath joins the command with filepath.Join, which resolves
			// ".." before following links. A shell may follow the links first.
			if strings.Contains(entry+"/", "/../") {
				inspectDir(filepath.Clean(entry), add)
			}
		}
	}
	return issues
}

// Walk the actual lookup chain. Cleaning ".." before following a link can hide a writable parent.
func inspectDir(entry string, add func(string, string, os.FileMode)) {
	dir, rest := "/", entry
	links := 0
	for {
		info, err := os.Lstat(dir)
		if err != nil {
			if os.IsNotExist(err) {
				add("missing", entry, 0)
			} else {
				add("unavailable", entry, 0)
			}
			return
		}
		if info.Mode()&os.ModeSymlink != 0 {
			links++
			if links > 40 {
				add("unavailable", entry, 0)
				return
			}
			target, err := os.Readlink(dir)
			if err != nil {
				add("unavailable", entry, 0)
				return
			}
			dir = filepath.Dir(dir)
			if filepath.IsAbs(target) {
				dir = "/"
			}
			rest = target + "/" + rest
			continue
		}
		if !info.IsDir() {
			add("not_directory", entry, 0)
			return
		}
		rest = strings.TrimLeft(rest, "/")
		for strings.HasPrefix(rest, "./") {
			rest = strings.TrimLeft(rest[2:], "/")
		}
		part, next, _ := strings.Cut(rest, "/")
		last := rest == "" || rest == "."
		if info.Mode().Perm()&0002 != 0 {
			// A sticky parent protects existing entries, but not a missing child or PATH=/tmp.
			protected := false
			if !last && info.Mode()&os.ModeSticky != 0 {
				_, err := os.Lstat(filepath.Join(dir, part))
				protected = err == nil
			}
			if !protected {
				kind := "world_writable"
				if systemWriteDenied(dir, info) {
					kind = "system_restricted"
				}
				add(kind, dir, info.Mode())
			}
		}
		if last {
			return
		}
		dir, rest = filepath.Join(dir, part), next
	}
}

func systemWriteDenied(dir string, info os.FileInfo) bool {
	// macOS can report 0777 on a protected system volume and deny writes with EPERM.
	st, ok := info.Sys().(*syscall.Stat_t)
	const writeOK = 2
	return runtime.GOOS == "darwin" && ok && st.Uid == 0 && strings.HasPrefix(dir, "/System/") &&
		syscall.Access(dir, writeOK) == syscall.EPERM
}
