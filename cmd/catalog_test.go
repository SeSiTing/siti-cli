package cmd

import (
	"slices"
	"testing"
)

func TestCatalog(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range commandCatalog() {
		if d.Schema != "1" || len(d.Effects) == 0 || slices.Contains(d.Effects, "unknown") || seen[d.Name] {
			t.Fatal(d)
		}
		seen[d.Name] = true
		if (d.Name == "version" || d.Name == "doctor") && (d.Interactive || d.RequiresAuth || !slices.Contains(d.Effects, "network_read") || !slices.Contains(d.Effects, "local_probe")) {
			t.Fatal(d)
		}
		if d.Name == "doctor" && !slices.Contains(d.Flags, "github") {
			t.Fatal(d)
		}
		if d.Name == "port kill" && (!slices.Contains(d.Effects, "destructive") || !d.DryRun) {
			t.Fatal(d)
		}
		if d.Name == "tools clean-links" && (!slices.Contains(d.Effects, "destructive") || !d.DryRun || !d.RequiresApply || d.Interactive) {
			t.Fatal(d)
		}
	}
	if seen["ai credential-helper"] || !seen["port kill"] || !seen["ai switch"] || !seen["tools clean-links"] {
		t.Fatal(seen)
	}
}
