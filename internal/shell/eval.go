// Package shell builds statements for the wrapper's private evaluation file.
package shell

import (
	"fmt"
	"os"
	"strings"
)

func fish() bool { return os.Getenv("SITI_SHELL") == "fish" }

func literal(v string) string {
	v = strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "$", "\\$").Replace(v)
	if !fish() {
		v = strings.ReplaceAll(v, "`", "\\`")
	}
	return v
}

func Export(key, value string) string {
	if fish() {
		return fmt.Sprintf(`set -gx %s "%s";`, key, literal(value))
	}
	return fmt.Sprintf(`export %s="%s";`, key, literal(value))
}

func ExportRef(key, refVar string) string {
	if fish() {
		return fmt.Sprintf(`set -gx %s "$%s";`, key, refVar)
	}
	return fmt.Sprintf(`export %s="$%s";`, key, refVar)
}

func Unset(keys ...string) string {
	if len(keys) == 0 {
		return ""
	}
	if fish() {
		var s strings.Builder
		for _, k := range keys {
			fmt.Fprintf(&s, "set -eg %s; ", k)
		}
		return s.String() + "true;"
	}
	return "unset " + strings.Join(keys, " ") + ";"
}

func SourceIf(file string) string {
	return fmt.Sprintf(`if [ -f "%s" ]; then source "%s"; fi`, literal(file), literal(file))
}
