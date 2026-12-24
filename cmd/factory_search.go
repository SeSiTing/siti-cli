package cmd

import (
	"errors"
	"fmt"
	"github.com/spf13/cobra"
	"os"
	"strings"
)

type factoryHit struct {
	authScope
	Factory string `json:"factory"`
	Review  bool   `json:"reviewRequired"`
}

func searchFactories(rows []authCandidate, query, env string) []factoryHit {
	q := strings.ToLower(strings.TrimSpace(query))
	hits := []factoryHit{}
	if q == "" {
		return hits
	}
	for _, r := range rows {
		if r.Status != "candidate" || (env != "" && env != r.Env) {
			continue
		}
		if strings.HasPrefix(r.Tenant, q) || strings.Contains(strings.ToLower(r.factory), q) {
			hits = append(hits, factoryHit{r.authScope, r.factory, r.Review})
		}
	}
	return hits
}

func factorySearchCommand() *cobra.Command {
	var product, env string
	c := &cobra.Command{Use: "search <工厂号前缀或名称>", Short: "按工厂号前缀或名称查找已核验登录候选", Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, args []string) error {
		if strings.TrimSpace(args[0]) == "" {
			return errors.New("请输入工厂号前缀或名称")
		}
		switch env {
		case "", "feat", "test", "pre", "ali", "hw":
		default:
			return errors.New("环境需为 feat、test、pre、ali 或 hw")
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		rows, err := authIndex(home, product)
		if err != nil {
			return err
		}
		hits := searchFactories(rows, args[0], env)
		if wantsJSON(c) {
			return writeJSON(c, hits)
		}
		if len(hits) == 0 {
			fmt.Fprintln(c.OutOrStdout(), "没有匹配的已核验工厂")
		}
		for _, h := range hits {
			note := ""
			if h.Review {
				note = " [生产需审批]"
			}
			fmt.Fprintf(c.OutOrStdout(), "%s  %s  %q  %s%s\n", h.Env, h.Tenant, h.Factory, h.Role, note)
		}
		return nil
	}}
	c.Flags().StringVar(&product, "product", "v3", "v3、code、agent 或 usage")
	c.Flags().StringVar(&env, "env", "", "筛选登录环境")
	addJSON(c)
	return c
}
