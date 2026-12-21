package ai

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

type UsageOptions struct {
	Client, Group, Since, Until string
	Top                         int
}

type UsageRow struct {
	Name   string  `json:"name"`
	Tokens int64   `json:"tokens"`
	USD    float64 `json:"estimated_usd"`
}

type Usage struct {
	Source string     `json:"source"`
	Client string     `json:"client"`
	Group  string     `json:"group"`
	Rows   []UsageRow `json:"rows"`
}

type period struct {
	Date, Period, Provider string
	TotalTokens            int64
	TotalCost              *float64
	CostUSD                float64
}

func (opts UsageOptions) Read(ctx context.Context) (Usage, error) {
	args := []string{}
	switch opts.Client {
	case "all":
	case "claude", "codex", "grok":
		args = append(args, opts.Client)
	default:
		return Usage{}, fmt.Errorf("支持 all、claude、codex、grok")
	}
	args = append(args, "daily", "--offline", "--json")
	if opts.Group == "project" {
		if opts.Client != "claude" {
			return Usage{}, fmt.Errorf("--project 需要 --client claude")
		}
		args = append(args, "--instances")
	}
	if opts.Since != "" {
		args = append(args, "--since", opts.Since, "--until", opts.Until)
	}
	if opts.Top < 0 {
		return Usage{}, fmt.Errorf("--top 必须为非负数")
	}
	path, err := exec.LookPath("ccusage")
	if err != nil {
		return Usage{}, fmt.Errorf("未找到 ccusage，请先安装支持子命令的 ccusage 20+")
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, path, args...)
	child.Env = append(os.Environ(), "SITI_EVAL_FILE=", "DO_NOT_TRACK=1", "CCUSAGE_TELEMETRY_DISABLED=1")
	child.WaitDelay = time.Second
	b, err := child.Output()
	if err != nil {
		return Usage{}, fmt.Errorf("ccusage 执行失败，请检查版本和本地数据: %w", err)
	}
	return opts.parse(b)
}

func (opts UsageOptions) parse(b []byte) (Usage, error) {
	var data struct {
		Daily    []period
		Projects map[string][]period
	}
	if json.Unmarshal(b, &data) != nil || opts.Group == "project" && data.Projects == nil || opts.Group != "project" && data.Daily == nil {
		return Usage{}, fmt.Errorf("ccusage 输出格式不匹配")
	}
	result := Usage{"ccusage", opts.Client, opts.Group, []UsageRow{}}
	totals := map[string]UsageRow{}
	add := func(key string, p period) {
		key = strings.TrimSpace(key)
		if key == "" {
			key = "unknown"
		}
		row := totals[key]
		row.Name = key
		row.Tokens += p.TotalTokens
		if p.TotalCost != nil {
			row.USD += *p.TotalCost
		} else {
			row.USD += p.CostUSD
		}
		totals[key] = row
	}
	if opts.Group == "project" {
		for project, values := range data.Projects {
			for _, p := range values {
				add(project, p)
			}
		}
	} else {
		for _, p := range data.Daily {
			name := cmp.Or(p.Date, p.Period)
			if opts.Group == "provider" {
				name = p.Provider
			}
			add(name, p)
		}
	}
	for _, r := range totals {
		result.Rows = append(result.Rows, r)
	}
	slices.SortFunc(result.Rows, func(a, b UsageRow) int {
		if opts.Top > 0 || opts.Group != "day" {
			if n := cmp.Compare(b.USD, a.USD); n != 0 {
				return n
			}
			if n := cmp.Compare(b.Tokens, a.Tokens); n != 0 {
				return n
			}
		}
		return cmp.Compare(a.Name, b.Name)
	})
	if opts.Top > 0 && len(result.Rows) > opts.Top {
		result.Rows = result.Rows[:opts.Top]
	}
	return result, nil
}
