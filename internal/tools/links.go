package tools

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

type LinkIssue struct {
	Path      string `json:"path"`
	Target    string `json:"target,omitempty"`
	Broken    bool   `json:"broken"`
	Status    string `json:"status"`
	Reason    string `json:"reason,omitempty"`
	Backup    string `json:"backup,omitempty"`
	dir, link os.FileInfo
}

func owned(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Uid == uint32(os.Geteuid())
}

func safeLinkDir(dir string, info os.FileInfo) bool {
	mode := info.Mode().Perm()
	return info.IsDir() && owned(info) && mode&0300 == 0300 && mode&0022 == 0 &&
		unix.Access(dir, unix.W_OK|unix.X_OK) == nil && len(InspectPath(dir)) == 0
}

// InspectLinks checks immediate command entries only. Permission errors and loops never prove absence.
func InspectLinks(value string) []LinkIssue {
	issues := []LinkIssue{}
	seen := map[string]bool{}
	for _, entry := range filepath.SplitList(value) {
		if !filepath.IsAbs(entry) {
			continue
		}
		dir, err := filepath.EvalSymlinks(entry)
		if err != nil || seen[dir] {
			continue
		}
		seen[dir] = true
		parent, err := os.Stat(dir)
		if err != nil || !parent.IsDir() {
			continue
		}
		children, err := os.ReadDir(dir)
		if err != nil {
			issues = append(issues, LinkIssue{Path: dir, Status: "skipped", Reason: "unreadable_dir"})
			continue
		}
		for _, child := range children {
			if child.Type()&os.ModeSymlink == 0 || strings.HasPrefix(child.Name(), ".") {
				continue
			}
			path := filepath.Join(dir, child.Name())
			_, statErr := os.Stat(path)
			if statErr == nil {
				continue
			}
			issue := LinkIssue{Path: path, Status: "skipped", Reason: "unverified", dir: parent}
			info, err := child.Info()
			target, readErr := os.Readlink(path)
			if err != nil || info.Mode()&os.ModeSymlink == 0 || readErr != nil || !errors.Is(statErr, syscall.ENOENT) {
				issues = append(issues, issue)
				continue
			}
			issue.Target, issue.link, issue.Broken = target, info, true
			switch {
			case !utf8.ValidString(path) || !utf8.ValidString(target):
				issue.Reason = "invalid_encoding"
			case !owned(info) || !safeLinkDir(dir, parent) || entry != dir && len(InspectPath(entry)) != 0:
				issue.Reason = "protected"
			default:
				issue.Status, issue.Reason = "planned", ""
			}
			issues = append(issues, issue)
		}
	}
	return issues
}

func (i LinkIssue) recheck() error {
	dir, err := os.Lstat(filepath.Dir(i.Path))
	if err != nil || !os.SameFile(dir, i.dir) || !safeLinkDir(filepath.Dir(i.Path), dir) {
		return errors.New("目录已变化")
	}
	info, err := os.Lstat(i.Path)
	if err != nil || info.Mode()&os.ModeSymlink == 0 || !owned(info) || !os.SameFile(info, i.link) {
		return errors.New("链接已变化")
	}
	if target, err := os.Readlink(i.Path); err != nil || target != i.Target {
		return errors.New("链接目标已变化")
	}
	if _, err = os.Stat(i.Path); !errors.Is(err, syscall.ENOENT) {
		return errors.New("无法确认目标缺失")
	}
	return nil
}

func (i *LinkIssue) move(backup *os.File, dest string) error {
	dir, err := os.Open(filepath.Dir(i.Path))
	if err != nil {
		return err
	}
	defer dir.Close()
	if info, err := dir.Stat(); err != nil || !os.SameFile(info, i.dir) {
		return errors.New("目录已变化")
	}
	if err := i.recheck(); err != nil {
		return err
	}
	// Pin both directories. A failed rename must never fall back to copy-and-delete.
	if err := unix.Renameat(int(dir.Fd()), filepath.Base(i.Path), int(backup.Fd()), filepath.Base(dest)); err != nil {
		return err
	}
	i.Backup = dest
	return i.verifyMove(dir, backup)
}

func (i LinkIssue) verifyMove(dir, backup *os.File) error {
	src, dst := int(dir.Fd()), int(backup.Fd())
	name := filepath.Base(i.Backup)
	before := i.link.Sys().(*syscall.Stat_t)
	var after, target unix.Stat_t
	if unix.Fstatat(dst, name, &after, unix.AT_SYMLINK_NOFOLLOW) == nil &&
		after.Dev == before.Dev && after.Ino == before.Ino && after.Mode&unix.S_IFMT == unix.S_IFLNK &&
		errors.Is(unix.Fstatat(src, i.Target, &target, 0), unix.ENOENT) {
		return nil
	}
	// A concurrent replacement must not be lost or overwrite a newly occupied path.
	if err := unix.Linkat(dst, name, src, filepath.Base(i.Path), 0); err != nil {
		return fmt.Errorf("移动时路径发生变化，请核对备份 %q: %w", i.Backup, err)
	}
	return fmt.Errorf("移动时路径发生变化，原位置已恢复，备份保留在 %q", i.Backup)
}

// MoveLinks records original paths before moving anything. Only use the plan returned by InspectLinks.
func MoveLinks(issues []LinkIssue) error {
	type record struct {
		Path   string `json:"path"`
		Target string `json:"target"`
		Backup string `json:"backup"`
	}
	var plan []record
	for _, i := range issues {
		if i.Status != "planned" {
			continue
		}
		if !i.Broken || i.link == nil || i.dir == nil {
			return errors.New("无效的软链接计划")
		}
		if err := i.recheck(); err != nil {
			return fmt.Errorf("%q: %w", i.Path, err)
		}
		plan = append(plan, record{Path: i.Path, Target: i.Target})
	}
	if len(plan) == 0 {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return errors.New("找不到用户目录")
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return err
	}
	defer root.Close()
	const base = ".siti/link-backups"
	if err := root.MkdirAll(base, 0700); err != nil {
		return err
	}
	folder := filepath.Join(base, time.Now().Format("20060102-150405")+"-"+rand.Text()[:10])
	if err := root.Mkdir(folder, 0700); err != nil {
		return err
	}
	backup, err := root.Open(folder)
	if err != nil {
		return err
	}
	defer backup.Close()
	for n := range plan {
		plan[n].Backup = filepath.Join(home, folder, fmt.Sprintf("%04d", n+1))
	}
	data, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return err
	}
	if err := root.WriteFile(filepath.Join(folder, "manifest.json"), append(data, '\n'), 0600); err != nil {
		return err
	}
	var errs []error
	n := 0
	for j := range issues {
		i := &issues[j]
		if i.Status != "planned" {
			continue
		}
		dest := plan[n].Backup
		n++
		if err := i.move(backup, dest); err != nil {
			i.Status, i.Reason = "failed", "move_failed"
			errs = append(errs, fmt.Errorf("%q: %w", i.Path, err))
			continue
		}
		i.Status = "moved"
	}
	return errors.Join(errs...)
}
