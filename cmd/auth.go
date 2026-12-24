package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

var safeAlias = regexp.MustCompile("^[A-Z0-9_]+$")
var authCmd = &cobra.Command{Use: "auth", Short: "登录目标与浏览器计划"}

type authScope struct {
	Env    string `json:"env"`
	Tenant string `json:"tenant"`
	Role   string `json:"role"`
}
type authBinding struct {
	authScope
	Source string `json:"source"`
}
type authCandidate struct {
	factory string
	authBinding
	Product  string `json:"product"`
	Fallback string `json:"fallback,omitempty"`
	Review   bool   `json:"reviewRequired"`
	Status   string `json:"status"`
}
type authLedger struct {
	CheckedAt string
	Profiles  []struct {
		authScope
		Factory, Identity, Hold string
		License, Result         map[string]string
	}
}

var authEnvs = map[string]string{"FEATURE": "feat", "TEST": "test", "PRE": "pre", "PROD_ALI": "ali", "PROD_HW": "hw", "VIETNAM_TEST": "vn-test"}
var invalidIndex = errors.New("登录索引格式异常、重复或绑定失效，请核对 Skill 核验表和 profiles.json")

func authIndex(home, product string) ([]authCandidate, error) {
	key := product
	switch product {
	case "usage":
		key = "v3"
	case "v3", "code", "agent":
	default:
		return nil, errors.New("产品需为 v3、code、agent 或 usage")
	}
	data, err := os.ReadFile(filepath.Join(home, ".codex", "skills", "blacklake-login", "references", "account-status.json"))
	if err != nil {
		return nil, errors.New("无法读取 blacklake-login 核验表")
	}
	var ledger authLedger
	if json.Unmarshal(data, &ledger) != nil || ledger.CheckedAt == "" || len(ledger.Profiles) == 0 {
		return nil, invalidIndex
	}
	overrides := map[authScope]string{}
	b, err := os.ReadFile(filepath.Join(home, ".siti", "auth", "profiles.json"))
	if err == nil {
		var entries []authBinding
		if json.Unmarshal(b, &entries) != nil || len(entries) == 0 {
			return nil, invalidIndex
		}
		for _, v := range entries {
			if overrides[v.authScope] != "" || (v.Source != "apple" && v.Source != "accounts" && v.Source != "disabled") {
				return nil, invalidIndex
			}
			overrides[v.authScope] = v.Source
		}
	} else if !os.IsNotExist(err) {
		return nil, invalidIndex
	}
	digits := regexp.MustCompile("^[0-9]+$")
	alias := safeAlias
	tag := regexp.MustCompile("^[0-9a-f]{24}$")
	// Apple targets describe routing only. Only the independent Skill ledger can grant eligibility.
	type appleTarget struct {
		authScope
		Identity string
	}
	var targets []appleTarget
	apple := map[authScope]string{}
	raw, readErr := os.ReadFile(filepath.Join(home, ".siti", "auth", "apple-targets.json"))
	if readErr == nil {
		if json.Unmarshal(raw, &targets) != nil || len(targets) == 0 {
			return nil, invalidIndex
		}
		for _, v := range targets {
			if (v.Env != "feat" && v.Env != "test") || !digits.MatchString(v.Tenant) || !alias.MatchString(v.Role) || !tag.MatchString(v.Identity) || apple[v.authScope] != "" {
				return nil, invalidIndex
			}
			apple[v.authScope] = v.Identity
		}
	} else if !os.IsNotExist(readErr) {
		return nil, invalidIndex
	}
	seen := map[authScope]bool{}
	out := []authCandidate{}
	for _, p := range ledger.Profiles {
		s := p.authScope
		s.Env = authEnvs[s.Env]
		if s.Env == "" || !digits.MatchString(s.Tenant) || !alias.MatchString(s.Role) || !tag.MatchString(p.Identity) || p.License == nil || p.Result == nil || seen[s] {
			return nil, invalidIndex
		}
		seen[s] = true
		src := "accounts"
		if id, exists := apple[s]; exists {
			if id != p.Identity {
				return nil, invalidIndex
			}
			// Identity match authorizes fallback only, never overrides accounts.
		}
		if len(overrides) > 0 {
			src = overrides[s]
			if src == "" {
				src = "disabled"
			}
		}
		prod := s.Env == "ali" || s.Env == "hw"
		status := "candidate"
		switch {
		case s.Env == "vn-test" || prod && product == "usage":
			status = "unsupported"
		case src == "disabled" || p.Hold != "":
			status = "blocked"
		case key != "v3" && p.License[key] != "已开通":
			status = "not-enabled"
		case p.Result[key] != "通过":
			status = "unverified"
		}
		fallback := ""
		if _, mapped := apple[s]; mapped && len(overrides) == 0 && status == "candidate" && !prod {
			fallback = "apple"
		}
		out = append(out, authCandidate{p.Factory, authBinding{s, src}, product, fallback, prod, status})
	}
	for _, v := range targets {
		s := v.authScope
		if seen[s] {
			continue
		}
		seen[s] = true
		src, status := "apple", "unverified"
		if len(overrides) > 0 && overrides[s] != "apple" {
			src, status = "disabled", "blocked"
		}
		out = append(out, authCandidate{"", authBinding{s, src}, product, "", false, status})
	}
	for s := range overrides {
		if !seen[s] {
			return nil, invalidIndex
		}
	}
	return out, nil
}

func selectAuth(rows []authCandidate, env, tenant, role string) (authCandidate, error) {
	var match authCandidate
	for _, v := range rows {
		if v.Status != "candidate" || v.Env != env || v.Tenant != tenant || role != "" && v.Role != strings.ToUpper(role) {
			continue
		}
		if match.Status != "" {
			return authCandidate{}, errors.New("存在多个候选，请指定 --role")
		}
		match = v
	}
	if match.Status == "" {
		return match, errors.New("没有符合条件的候选，请核对产品、环境、工厂和角色")
	}
	return match, nil
}

func runAuth(c *cobra.Command, args []string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	product := "v3"
	if len(args) > 0 {
		product = args[0]
	}
	rows, err := authIndex(home, product)
	if err != nil {
		return err
	}
	if c.Name() == "doctor" {
		counts := map[string]int{"total": len(rows)}
		for _, v := range rows {
			counts[v.Status]++
		}
		if wantsJSON(c) {
			return writeJSON(c, counts)
		}
		fmt.Fprintf(c.OutOrStdout(), "%s 共 %d 项，候选 %d 项，仅检查元数据\n", product, len(rows), counts["candidate"])
		return nil
	}
	if c.Name() == "resolve" {
		role, _ := c.Flags().GetString("role")
		v, err := selectAuth(rows, args[1], args[2], role)
		if err != nil {
			return err
		}
		if wantsJSON(c) {
			return writeJSON(c, v)
		}
		rows = []authCandidate{v}
	} else if wantsJSON(c) {
		return writeJSON(c, rows)
	}
	for _, v := range rows {
		fmt.Fprintf(c.OutOrStdout(), "%s %s %s %s %s %s review=%t\n", product, v.Env, v.Tenant, v.Role, v.Source, v.Status, v.Review)
	}
	return nil
}

func init() {
	a := authCmd
	a.AddCommand(factorySearchCommand())
	list := &cobra.Command{Use: "list [product]", Short: "列出登录目标及候选状态", Args: cobra.MaximumNArgs(1), RunE: runAuth}
	doctor := &cobra.Command{Use: "doctor [product]", Short: "检查登录索引并汇总候选状态", Args: cobra.MaximumNArgs(1), RunE: runAuth}
	resolve := &cobra.Command{Use: "resolve <product> <env> <tenant>", Short: "匹配唯一登录候选，不读取凭据", Args: cobra.ExactArgs(3), RunE: runAuth}
	resolve.Flags().String("role", "", "角色别名")
	addJSON(list, doctor, resolve)
	a.AddCommand(list, doctor, resolve)
	rootCmd.AddCommand(a)
}
