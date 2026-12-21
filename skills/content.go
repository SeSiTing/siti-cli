// Package skills distributes the CLI's version-matched instructions.
package skills

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

//go:embed */SKILL.md */references/*.md
var content embed.FS

func List() []string {
	paths, _ := fs.Glob(content, "*/SKILL.md")
	for i, p := range paths {
		paths[i] = strings.TrimSuffix(p, "/SKILL.md")
	}
	return paths
}

func Read(name, ref string) ([]byte, error) {
	if ref == "" {
		ref = "SKILL.md"
	}
	if !fs.ValidPath(name) || strings.Contains(name, "/") || !fs.ValidPath(ref) || ref != "SKILL.md" && (!strings.HasPrefix(ref, "references/") || !strings.HasSuffix(ref, ".md")) {
		return nil, fmt.Errorf("无效的 Skill 路径")
	}
	if name == "siti" && strings.HasPrefix(ref, "references/") {
		name = "siti-shared"
	}
	return content.ReadFile(name + "/" + ref)
}

func Install(dir string, preview bool) (string, error) {
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("--dir 需要指定 Agent 的 Skill 根目录绝对路径")
	}
	path := filepath.Join(dir, "siti", "SKILL.md")
	data, err := Read("siti", "")
	if err != nil {
		return "", err
	}
	if info, err := os.Lstat(filepath.Dir(path)); err == nil && !info.IsDir() {
		return "", fmt.Errorf("目标不是普通目录")
	}
	if info, err := os.Lstat(path); err == nil {
		if info.Mode().IsRegular() {
			if b, e := os.ReadFile(path); e == nil && bytes.Equal(b, data) {
				return path, nil
			}
		}
		return "", fmt.Errorf("已存在不同的入口，未覆盖 %s", path)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if preview {
		return path, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}
