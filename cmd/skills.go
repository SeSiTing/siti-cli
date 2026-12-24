package cmd

import (
	"fmt"

	"github.com/SeSiTing/siti-cli/skills"
	"github.com/spf13/cobra"
)

func init() {
	parent := &cobra.Command{Use: "skills", Short: "读取随版本发布的 Agent 操作说明"}
	list := &cobra.Command{Use: "list", Short: "列出内嵌 Skill", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error { return writeJSON(c, skills.List()) }}
	read := &cobra.Command{Use: "read <name> [references/file.md]", Short: "读取内嵌操作规范", Args: cobra.RangeArgs(1, 2), RunE: func(c *cobra.Command, args []string) error {
		ref := ""
		if len(args) == 2 {
			ref = args[1]
		}
		data, err := skills.Read(args[0], ref)
		if err != nil {
			return err
		}
		_, err = c.OutOrStdout().Write(data)
		return err
	}}
	install := &cobra.Command{Use: "install --dir <directory>", Short: "向指定目录安装轻量入口，保留自定义文件", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		dir, _ := c.Flags().GetString("dir")
		name, _ := c.Flags().GetString("name")
		path, err := skills.InstallNamed(dir, name, flagOn(c, "dry-run"))
		if err != nil {
			return err
		}
		fmt.Fprintln(c.OutOrStdout(), path)
		return nil
	}}
	install.Flags().String("name", "siti", "siti 或 siti-login")
	install.Flags().String("dir", "", "Agent 的 Skill 根目录绝对路径")
	_ = install.MarkFlagRequired("dir")
	install.Flags().BoolP("dry-run", "n", false, "只预览入口路径")
	parent.AddCommand(list, read, install)
	rootCmd.AddCommand(parent)
}
