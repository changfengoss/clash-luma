package engine

import (
	"strconv"
	"strings"
)

type usage struct {
	Upload   *uint64 `json:"upload,omitempty"`
	Download *uint64 `json:"download,omitempty"`
	Total    *uint64 `json:"total,omitempty"`
	Expire   *uint64 `json:"expire,omitempty"`
}
type subscription struct {
	YAML       string `json:"yaml"`
	Usage      *usage `json:"usage,omitempty"`
	NodeSource string `json:"nodeSource,omitempty"`
}

func parseUsage(header string) *usage {
	var u usage
	for _, part := range strings.FieldsFunc(header, func(r rune) bool { return r == ';' || r == ',' }) {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSpace(value), 10, 53)
		if err != nil {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "upload":
			u.Upload = &n
		case "download":
			u.Download = &n
		case "total":
			u.Total = &n
		case "expire":
			if n <= 253402300799 {
				u.Expire = &n
			}
		}
	}
	if u == (usage{}) {
		return nil
	}
	return &u
}
