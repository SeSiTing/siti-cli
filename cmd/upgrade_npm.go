package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"regexp"
	"slices"

	"github.com/spf13/cobra"
)

var npmName = regexp.MustCompile(`^(@[A-Za-z0-9_~.-]+/)?[A-Za-z0-9_~][A-Za-z0-9_~.-]*$`)

func scanNpm(c *cobra.Command) ([]upgradeItem, error) {
	data, err := exec.CommandContext(c.Context(), "npm", "outdated", "-g", "--json").Output()
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return nil, err
	}
	var byName map[string]struct{ Current, Wanted, Latest string }
	if json.Unmarshal(data, &byName) != nil || byName == nil || len(byName) == 0 && err != nil {
		return nil, fmt.Errorf("npm outdated 未返回有效包信息")
	}
	var items []upgradeItem
	for _, name := range slices.Sorted(maps.Keys(byName)) {
		p := byName[name]
		if !npmName.MatchString(name) || p.Wanted == "" || p.Current == "" || p.Latest == "" {
			return nil, fmt.Errorf("无法识别 npm 包信息")
		}
		if p.Current != p.Wanted {
			items = append(items, upgradeItem{Name: name, Current: p.Current, Latest: p.Wanted, Kind: "npm"})
		}
	}
	return items, nil
}
