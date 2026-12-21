package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/SeSiTing/siti-cli/internal/ports"
	"github.com/spf13/cobra"
)

var presets = map[string]string{
	"dev":  "3000,5173,8080,8000,4200,4000,3001,5000,9000",
	"db":   "3306,5432,27017,6379,5984,9200,9042,7000",
	"web":  "80,443,8000,8080,8888,9000,3000",
	"java": "8080-8090",
}

const defaultPorts = "2024-2030,8000-8010,8080-8090,9000-9010"

func portSelection(c *cobra.Command, args []string) ([]int, error) {
	for _, name := range []string{"dev", "db", "web", "java", "all"} {
		if flagOn(c, name) {
			if len(args) > 0 {
				return nil, fmt.Errorf("不能同时指定端口和 --%s", name)
			}
			if name == "all" {
				return nil, nil
			}
			return ports.Parse([]string{presets[name]})
		}
	}
	if len(args) == 0 && c.Name() == "kill" {
		args = []string{defaultPorts}
	}
	return ports.Parse(args)
}

func printListeners(c *cobra.Command, items []ports.Listener) {
	if len(items) == 0 {
		fmt.Fprintln(c.OutOrStdout(), "✓ 未发现可见的 TCP 监听进程")
		return
	}
	for _, l := range items {
		fmt.Fprintf(c.OutOrStdout(), "%5d  PID %-7d  %-16s  %s %s\n", l.Port, l.PID, l.Name, firstNonEmpty(l.Worktree, l.Directory), l.Branch)
	}
}

func showPorts(c *cobra.Command, args []string) error {
	selection, err := portSelection(c, args)
	if err != nil {
		return err
	}
	count := 1
	if c.Name() == "watch" {
		count, _ = c.Flags().GetInt("count")
		if count < 0 {
			return fmt.Errorf("--count 应为非负整数")
		}
	}
	for i := 1; ; i++ {
		items, err := ports.List(c.Context(), selection, true)
		if err != nil {
			return err
		}
		if wantsJSON(c) {
			if err := writeJSON(c, items); err != nil {
				return err
			}
		} else {
			printListeners(c, items)
		}
		if count == i {
			return nil
		}
		select {
		case <-c.Context().Done():
			return c.Context().Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func portAvailability(c *cobra.Command, args []string) error {
	start, err := strconv.Atoi(args[0])
	if err != nil || start < 1 || start > 65535 {
		return fmt.Errorf("无效的端口 %q", args[0])
	}
	for p := start; p <= 65535; p++ {
		ln, err := net.Listen("tcp", ":"+strconv.Itoa(p))
		if err == nil {
			ln.Close()
		} else if c.Name() == "next" {
			continue
		}
		if wantsJSON(c) {
			if e := writeJSON(c, map[string]any{"port": p, "available": err == nil}); e != nil {
				return e
			}
		} else if err == nil {
			fmt.Fprintln(c.OutOrStdout(), p)
		}
		if err != nil {
			return fmt.Errorf("无法绑定端口 %d: %w", p, err)
		}
		return nil
	}
	return fmt.Errorf("未找到可用端口")
}

func stopPorts(c *cobra.Command, args []string) error {
	selection, err := portSelection(c, args)
	if err != nil {
		return err
	}
	preview := flagOn(c, "check") || flagOn(c, "dry-run")
	yes, all := flagOn(c, "yes"), flagOn(c, "all")
	if !preview && yes && len(args) == 0 && !all && !flagOn(c, "dev") && !flagOn(c, "db") && !flagOn(c, "web") && !flagOn(c, "java") {
		return fmt.Errorf("--yes 需要明确指定端口或端口组")
	}
	if !preview && ((wantsJSON(c) && !yes) || (all && yes)) {
		return fmt.Errorf("--json 执行需 --yes，--all 须逐个确认")
	}
	items, err := ports.List(c.Context(), selection, true)
	if err != nil {
		return err
	}
	if !wantsJSON(c) {
		printListeners(c, items)
	}
	if preview || len(items) == 0 {
		if wantsJSON(c) {
			return writeJSON(c, items)
		}
		return nil
	}
	reader := bufio.NewReader(c.InOrStdin())
	if !yes && !all && !confirm(c, reader, "终止以上监听进程？") {
		return fmt.Errorf("已取消")
	}
	var errs []error
	var targets []int
	attempted := map[int]bool{}
	for _, l := range items {
		if !attempted[l.PID] {
			if all && !confirm(c, reader, fmt.Sprintf("终止 %s PID %d（端口 %d）？", l.Name, l.PID, l.Port)) {
				continue
			}
			attempted[l.PID] = true
			if err := l.Stop(c.Context(), flagOn(c, "force")); err != nil {
				errs = append(errs, err)
			}
		}
		if !slices.Contains(targets, l.Port) {
			targets = append(targets, l.Port)
		}
	}
	if len(targets) == 0 {
		return fmt.Errorf("未选择进程")
	}
	remaining, err := ports.List(c.Context(), targets, false)
	if err != nil {
		errs = append(errs, err)
	} else if len(remaining) > 0 {
		errs = append(errs, fmt.Errorf("仍有 %d 个监听项", len(remaining)))
	}
	if wantsJSON(c) {
		errs = append(errs, writeJSON(c, map[string]any{"attempted": len(attempted), "remaining": remaining, "ok": len(errs) == 0}))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	if !wantsJSON(c) {
		fmt.Fprintf(c.OutOrStdout(), "✓ 已释放 %d 个端口\n", len(targets))
	}
	return nil
}

func init() {
	parent := &cobra.Command{Use: "port", Short: "管理本机 TCP 监听端口"}
	list := &cobra.Command{Use: "list [ports...]", Short: "列出 TCP 监听进程和 Git 工作树", RunE: showPorts}
	who := &cobra.Command{Use: "who <port>", Short: "查询端口持有者", Args: cobra.ExactArgs(1), RunE: showPorts}
	watch := &cobra.Command{Use: "watch <port>", Short: "每两秒查看监听状态（JSON 按行输出）", Args: cobra.ExactArgs(1), RunE: showPorts}
	watch.Flags().Int("count", 0, "采样次数，0 为持续采样")
	kill := &cobra.Command{Use: "kill [ports...]", Short: "先 TERM 并验证释放，支持 3000,8080 或 8000-8010", RunE: stopPorts}
	for _, c := range []*cobra.Command{kill, list} {
		for k, v := range presets {
			c.Flags().Bool(k, false, "端口组 "+strings.ReplaceAll(v, ",", ", "))
		}
		c.Flags().Bool("all", false, "全部监听进程，终止时逐个确认")
		c.MarkFlagsMutuallyExclusive("all", "dev", "db", "web", "java")
	}
	kill.Flags().Bool("check", false, "仅预览")
	kill.Flags().BoolP("dry-run", "n", false, "仅预览")
	kill.Flags().Bool("yes", false, "确认终止选定的进程")
	kill.Flags().Bool("force", false, "TERM 超时后核对进程并发送 KILL")
	free := &cobra.Command{Use: "free <port>", Short: "检查端口是否可绑定", Args: cobra.ExactArgs(1), RunE: portAvailability}
	next := &cobra.Command{Use: "next <port>", Short: "查找起始端口或之后的可用端口", Args: cobra.ExactArgs(1), RunE: portAvailability}
	parent.AddCommand(list, who, watch, kill, free, next)
	addJSON(list, who, watch, kill, free, next)
	rootCmd.AddCommand(parent)
}
