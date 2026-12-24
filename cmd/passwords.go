package cmd

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

//go:embed assets/audit.swift
var auditScript string

type auditRow struct {
	Index                  int
	Title, Warning, Advice string
	DuplicateOf            string
}

func auditRows(data []byte) ([]auditRow, error) {
	var raw [][]string
	bad := errors.New("无法核实扫描结果")
	if json.Unmarshal(data, &raw) != nil || len(raw) == 0 {
		return nil, bad
	}
	var out []auditRow
	for i, x := range raw {
		if len(x) != 4 || x[0] != fmt.Sprint(i+1) {
			return nil, bad
		}
		r := auditRow{i + 1, x[1], x[2], "保留", ""}
		switch {
		case strings.Contains(r.Warning, "泄露"):
			r.Advice = "优先换密"
		case strings.Contains(r.Warning, "复用") || strings.Contains(r.Warning, "弱密码"):
			r.Advice = "复核换密"
		case strings.Contains(r.Warning, "核实"):
			r.Advice = "待核实"
		}
		if x[3] != "0" && x[3] != x[0] {
			r.DuplicateOf = x[3]
		}
		if r.Title == "已隐藏" {
			r.Title = "标题待核"
		}
		out = append(out, r)
	}
	return out, nil
}

var auditHTML = template.Must(template.New("audit").Parse(`<!doctype html><meta charset=utf-8><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'"><title>密码检查</title><style>body{font:16px system-ui;color:#143742;margin:4%}input,td,th{padding:12px}table{border-collapse:collapse;width:100%;text-align:left}td{border-bottom:1px solid #ddd}th{background:#eef6f7}</style><h1>密码检查 · {{len .}} 条</h1><p>仅当前列表。重复候选按网站字段和用户名判断，未比较密码。编号只在本次有效。</p><input placeholder="搜索标题、泄露、复用、换密或重复" oninput="for(const row of document.querySelectorAll('tbody tr'))row.hidden=!row.textContent.toLowerCase().includes(this.value.toLowerCase())"><table><thead><tr><th>编号<th>标题<th>提示<th>建议<th>重复候选</thead><tbody>{{range .}}<tr><td>{{.Index}}<td>{{.Title}}<td>{{.Warning}}<td>{{.Advice}}<td>{{if .DuplicateOf}}重复待核 #{{.DuplicateOf}}{{end}}</tr>{{end}}</tbody></table>`))

func saveAudit(path string, rows []auditRow) error {
	var b bytes.Buffer
	if err := auditHTML.Execute(&b, rows); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(b.Bytes())
	return errors.Join(err, f.Close())
}
func passwordsAudit(c *cobra.Command, _ []string) error {
	if runtime.GOOS != "darwin" {
		return errors.New("扫描需要 macOS 密码 App")
	}
	ctx, cancel := context.WithTimeout(c.Context(), 15*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/swift", "-")
	cmd.Stdin = strings.NewReader(auditScript)
	cmd.Env = []string{"HOME=" + os.Getenv("HOME"), "PATH=/usr/bin:/bin"}
	data, err := cmd.Output()
	if err != nil {
		return errors.New("扫描未完成，请检查 Swift、辅助功能权限，并解锁密码 App，选全部、清空搜索、退出编辑")
	}
	rows, err := auditRows(data)
	if err != nil {
		return err
	}
	path, _ := c.Flags().GetString("html")
	if path != "" {
		if err = saveAudit(path, rows); err != nil {
			return err
		}
	}
	if wantsJSON(c) {
		return writeJSON(c, rows)
	}
	fmt.Fprintf(c.OutOrStdout(), "扫描 %d 条，未修改凭据\n", len(rows))
	for _, r := range rows {
		if r.Advice != "保留" || r.DuplicateOf != "" {
			fmt.Fprintln(c.OutOrStdout(), r.Index, r.Title, r.Warning, r.Advice, r.DuplicateOf)
		}
	}
	return nil
}

func init() {
	p := &cobra.Command{Use: "passwords", Short: "本机密码库检查"}
	a := &cobra.Command{Use: "audit", Short: "扫描当前 Apple 密码列表并生成脱敏报告", Args: cobra.NoArgs, RunE: passwordsAudit}
	a.Flags().String("html", "", "新建离线报告，不覆盖已有文件")
	addJSON(a)
	title := &cobra.Command{Use: "title <service> <alias>", Short: "预览搜索标题，不写入密码库", Args: cobra.ExactArgs(2), RunE: func(c *cobra.Command, args []string) error {
		region, _ := c.Flags().GetString("region")
		v, e := titlePreview(args[0], args[1], region)
		if e != nil {
			return e
		}
		fmt.Fprintln(c.OutOrStdout(), v)
		return nil
	}}
	title.Flags().String("region", "", "已确认地区，如美区")
	p.AddCommand(a, title)
	rootCmd.AddCommand(p)
}

// Use a short public alias, never derive the title from a raw username.
func titlePreview(service, alias, region string) (string, error) {
	bad := errors.New("仅支持 apple、google、alimail 和 2–4 位数字或大写字母短别名")
	if len(alias) < 2 || len(alias) > 4 || !safeAlias.MatchString(alias) || strings.Contains(alias, "_") {
		return "", bad
	}
	name := map[string]string{"apple": "Apple", "google": "Google", "alimail": "阿里邮箱"}[service]
	if name == "" {
		return "", bad
	}
	if region != "" {
		switch region {
		case "美区", "国区", "港区", "日区", "台区":
			name += " " + region
		default:
			return "", bad
		}
	}
	return name + " " + alias, nil
}
