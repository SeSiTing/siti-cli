package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
)

type Release struct {
	Update
	Notes string `json:"notes,omitempty"`
	URL   string `json:"url"`
}

func LatestRelease(ctx context.Context, current string) (Release, error) {
	return latest(ctx, "https://api.github.com/repos/SeSiTing/siti-cli/releases/latest", current)
}

func latest(ctx context.Context, endpoint, current string) (Release, error) {
	current = strings.TrimPrefix(current, "v")
	if !semver.MatchString(current) {
		return Release{}, fmt.Errorf("当前为开发版本，无法比较")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Release{}, fmt.Errorf("连接 GitHub 失败，请检查网络")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Release{}, fmt.Errorf("GitHub 返回 HTTP %d", resp.StatusCode)
	}
	var data struct {
		Tag               string `json:"tag_name"`
		Body              string `json:"body"`
		Draft, Prerelease bool
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil || json.Unmarshal(body, &data) != nil || !strings.HasPrefix(data.Tag, "v") || !semver.MatchString(data.Tag[1:]) || data.Draft || data.Prerelease {
		return Release{}, fmt.Errorf("无法识别 GitHub 正式版本")
	}
	u := Update{current, data.Tag[1:], newer(data.Tag[1:], current)}
	notes := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, data.Body)
	return Release{u, notes, "https://github.com/SeSiTing/siti-cli/releases/tag/" + data.Tag}, nil
}
