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
	Notes  string `json:"notes,omitempty"`
	URL    string `json:"url"`
	Source string `json:"source"`
}

const (
	releasePath     = "repos/SeSiTing/siti-cli/releases/latest"
	maxReleaseBytes = 2 << 20
)

func LatestRelease(ctx context.Context, current string) (Release, error) {
	return latest(ctx, "https://api.github.com/"+releasePath, current)
}

func latest(ctx context.Context, endpoint, current string) (Release, error) {
	current = strings.TrimPrefix(current, "v")
	if !semver.MatchString(current) {
		return Release{}, fmt.Errorf("当前为开发版本，无法比较")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	source := "gh"
	resp, err := ghRelease(ctx)
	if err != nil {
		return Release{}, err
	}
	if resp == nil {
		source = "anonymous"
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return Release{}, err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return Release{}, ctx.Err()
			}
			return Release{}, fmt.Errorf("连接 GitHub 失败，请检查网络")
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, releaseError(resp, source)
	}
	var data struct {
		Tag               string `json:"tag_name"`
		Body              string `json:"body"`
		Draft, Prerelease bool
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReleaseBytes+1))
	if err != nil || len(body) > maxReleaseBytes || json.Unmarshal(body, &data) != nil || !strings.HasPrefix(data.Tag, "v") || !semver.MatchString(data.Tag[1:]) || data.Draft || data.Prerelease {
		return Release{}, fmt.Errorf("无法识别 GitHub 正式版本")
	}
	u := Update{current, data.Tag[1:], newer(data.Tag[1:], current)}
	notes := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, data.Body)
	return Release{Update: u, Notes: notes, URL: "https://github.com/SeSiTing/siti-cli/releases/tag/" + data.Tag, Source: source}, nil
}
