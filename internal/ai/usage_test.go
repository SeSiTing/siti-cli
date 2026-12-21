package ai

import "testing"

func TestUsage(t *testing.T) {
	data := []byte(`{"daily":[{"period":"d1","totalTokens":7,"costUSD":1},{"date":"d2","provider":"p","totalCost":2,"totalTokens":4}]}`)
	d, err := (UsageOptions{Group: "day", Top: 1}).parse(data)
	if err != nil || len(d.Rows) != 1 || d.Rows[0].Name != "d2" {
		t.Fatal(d, err)
	}
	d, err = (UsageOptions{Group: "provider"}).parse(data)
	if err != nil || len(d.Rows) != 2 || d.Rows[1].Name != "unknown" || d.Rows[1].USD != 1 {
		t.Fatal(d, err)
	}
	d, err = (UsageOptions{Group: "project"}).parse([]byte(`{"projects":{"a":[{"totalTokens":7},{"totalTokens":5}]}}`))
	if err != nil || len(d.Rows) != 1 || d.Rows[0].Tokens != 12 {
		t.Fatal(d, err)
	}
	if _, err := (UsageOptions{}).parse([]byte("{}")); err == nil {
		t.Fatal("invalid report")
	}
}
