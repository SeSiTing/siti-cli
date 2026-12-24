package cmd

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestSessionRequest(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "iab"}, {[]string{"--profile", "666"}, "666"}, {[]string{"--browser", "chrome"}, "999"},
		{[]string{"--profile", "9909"}, "9909"}, {[]string{"--browser", "iab", "--profile", "999"}, ""},
		{[]string{"--profile", "invalid"}, ""},
	} {
		c := sessionCmd("status")
		var buf bytes.Buffer
		c.SetOut(&buf)
		c.SetErr(&buf)
		c.SetArgs(append(tc.args, "--json"))
		err := c.Execute()
		if tc.want == "" {
			if err == nil {
				t.Fatal(tc.args)
			}
			continue
		}
		var r browserRequest
		if err != nil || json.Unmarshal(buf.Bytes(), &r) != nil || r.Target != tc.want || r.Action != "status" || r.Plan != nil {
			t.Fatal(tc.args, err)
		}
	}
}
