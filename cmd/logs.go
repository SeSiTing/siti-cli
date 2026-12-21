package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type logFile struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
	info  fs.FileInfo
}

func logFilters(c *cobra.Command) (time.Duration, int64, error) {
	age, _ := c.Flags().GetString("older-than")
	min, _ := c.Flags().GetString("min-size")
	if day, ok := strings.CutSuffix(age, "d"); ok {
		n, err := strconv.Atoi(day)
		if err != nil || n < 0 || n > 106751 {
			return 0, 0, fmt.Errorf("无效的天数 %q", age)
		}
		age = strconv.Itoa(n*24) + "h"
	}
	d, err := time.ParseDuration(age)
	if err != nil || d < 0 {
		return 0, 0, fmt.Errorf("无效的时间 %q", age)
	}
	n := strings.TrimSuffix(strings.ToUpper(min), "B")
	var mul int64 = 1
	for i, unit := range []string{"K", "M", "G", "T"} {
		if strings.HasSuffix(n, unit) {
			mul = 1 << (10 * (i + 1))
			n = strings.TrimSuffix(n, unit)
			break
		}
	}
	size, err := strconv.ParseInt(n, 10, 64)
	if err != nil || size < 0 || size > (1<<63-1)/mul {
		return 0, 0, fmt.Errorf("无效的文件大小 %q", min)
	}
	return d, size * mul, nil
}

func logPlan(root *os.Root, age time.Duration, min int64) ([]logFile, error) {
	cutoff := time.Now().Add(-age)
	files := []logFile{}
	err := fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && entry.Name() == ".git" {
			return fs.SkipDir
		}
		if entry.IsDir() || entry.Type()&fs.ModeSymlink != 0 || filepath.Ext(path) != ".log" {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() && info.Size() >= min && (age == 0 || info.ModTime().Before(cutoff)) {
			files = append(files, logFile{path, info.Size(), info})
		}
		return nil
	})
	return files, err
}

func removeLog(root *os.Root, f logFile) error {
	now, err := root.Lstat(f.Path)
	if err != nil {
		return err
	}
	if !now.Mode().IsRegular() || !os.SameFile(now, f.info) || now.Size() != f.Bytes || !now.ModTime().Equal(f.info.ModTime()) {
		return fmt.Errorf("文件已变化，跳过 %q", f.Path)
	}
	return root.Remove(f.Path)
}

func cleanLogs(c *cobra.Command, _ []string) error {
	age, min, err := logFilters(c)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(".")
	if err != nil {
		return err
	}
	defer root.Close()
	files, err := logPlan(root, age, min)
	if err != nil {
		return fmt.Errorf("扫描失败，未删除文件: %w", err)
	}
	preview := flagOn(c, "dry-run")
	var total int64
	for _, f := range files {
		total += f.Bytes
		if !wantsJSON(c) {
			fmt.Fprintf(c.OutOrStdout(), "  %q  %d B\n", f.Path, f.Bytes)
		}
	}
	if !wantsJSON(c) {
		fmt.Fprintf(c.OutOrStdout(), "共 %d 个日志文件，%d B\n", len(files), total)
	}
	deleted := 0
	var errs []error
	if len(files) > 0 && !preview {
		if !flagOn(c, "yes") {
			if wantsJSON(c) {
				return fmt.Errorf("删除需指定 --yes，预览请用 --dry-run")
			}
			if !confirm(c, bufio.NewReader(c.InOrStdin()), "删除上述文件？") {
				return fmt.Errorf("已取消")
			}
		}
		for _, f := range files {
			if err := removeLog(root, f); err != nil {
				errs = append(errs, err)
			} else {
				deleted++
			}
		}
	}
	if wantsJSON(c) {
		errs = append(errs, writeJSON(c, map[string]any{"files": files, "bytes": total, "deleted": deleted, "failed": len(errs), "dry_run": preview}))
	} else if !preview {
		fmt.Fprintf(c.OutOrStdout(), "已删除 %d 个日志文件\n", deleted)
	}
	return errors.Join(errs...)
}

func init() {
	logs := &cobra.Command{Use: "logs", Short: "日志管理"}
	clean := &cobra.Command{Use: "clean", Short: "递归预览并确认清理当前目录中的 *.log 文件", Args: cobra.NoArgs, RunE: cleanLogs}
	clean.Flags().BoolP("dry-run", "n", false, "仅列出计划")
	clean.Flags().Bool("yes", false, "确认删除")
	clean.Flags().String("older-than", "0", "仅清理超过指定时间的文件，如 7d、24h")
	clean.Flags().String("min-size", "0", "最小大小，如 100M、1G")
	addJSON(clean)
	logs.AddCommand(clean)
	rootCmd.AddCommand(logs)
}
