package release

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
)

const GitHub = "https://api.github.com/repos/changfengoss/clash-luma/releases"
const downloadBase = "https://github.com/changfengoss/clash-luma/releases/download/"

// GitHub's /latest alias excludes prereleases and may move between requests.
// Select the newest eligible tag, never accepting download URLs from the index.
// The tag is only a hint. The signed manifest must independently agree with it.
func (s *service) githubFeed() (*url.URL, string, error) {
	endpoint, _ := url.Parse(GitHub + "?per_page=100")
	var index strings.Builder
	if err := s.fetch(endpoint, &index, 6<<20); err != nil {
		return nil, "", err
	}
	var rows []struct {
		Tag        string `json:"tag_name"`
		Draft      bool
		Prerelease bool
		Assets     []struct{ Name, State string }
	}
	if json.Unmarshal([]byte(index.String()), &rows) != nil || rows == nil {
		return nil, "", invalid
	}
	current, err := version(Version)
	if err != nil {
		return nil, "", err
	}
	var best releaseVersion
	var found string
	for _, row := range rows {
		v, ok := strings.CutPrefix(row.Tag, "v")
		n, err := version(v)
		if row.Draft || !ok || err != nil || row.Prerelease != (n[3] != 2) || current[3] == 2 && row.Prerelease || found != "" && !n.newer(best) {
			continue
		}
		for _, a := range row.Assets {
			if a.Name == "latest.json" && a.State == "uploaded" {
				best, found = n, v
				break
			}
		}
	}
	if found == "" {
		return nil, "", errors.New("GitHub 暂无带签名清单的可用版本")
	}
	u, err := url.Parse(downloadBase + "v" + found + "/latest.json")
	return u, found, err
}
