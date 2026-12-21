package cmd

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/SeSiTing/siti-cli/internal/tools"
)

func displayPath(path string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "/" && (path == home || strings.HasPrefix(path, home+"/")) {
		path = "~" + strings.TrimPrefix(path, home)
	}
	return strconv.Quote(path)
}

func (r *report) pathChecks(summary, details bool) bool {
	counts := map[string]int{}
	warnings := 0
	for _, issue := range tools.InspectPath(os.Getenv("PATH")) {
		status, value, hint := "warning", displayPath(issue.Path), ""
		switch issue.Kind {
		case "empty", "relative":
			hint = "移除空项或改用绝对路径，避免从当前目录查找命令"
		case "unavailable":
			hint = "检查目录访问权限或软链接循环"
		case "world_writable", "system_restricted":
			mode := issue.Mode.Perm()
			if issue.Mode&os.ModeSetuid != 0 {
				mode |= 04000
			}
			if issue.Mode&os.ModeSetgid != 0 {
				mode |= 02000
			}
			if issue.Mode&os.ModeSticky != 0 {
				mode |= 01000
			}
			value = fmt.Sprintf("%04o %s", mode, value)
			if issue.Kind == "system_restricted" {
				status, hint = "skipped", "系统拒绝当前用户写入，请保留系统权限"
			} else {
				hint = "其他用户有写权限，核对目录用途和所有者后移除不必要的写权限"
			}
		case "missing", "not_directory":
			status = "skipped"
		}
		if status == "warning" {
			warnings++
		} else if !details {
			continue
		}
		counts[issue.Kind]++
		r.add(fmt.Sprintf("path.%s.%d", issue.Kind, counts[issue.Kind]), status, value, hint)
	}
	if warnings != 0 {
		r.add("path.permissions", "warning", fmt.Sprintf("%d 项风险", warnings), "暂不运行依赖 PATH 的外部检查")
	} else if summary {
		r.add("path.permissions", "ok", "未发现对所有用户开放写入的命令目录", "")
	}
	return warnings == 0
}
