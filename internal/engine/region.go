package engine

import (
	"regexp"
	"sort"
	"strings"

	"golang.org/x/text/unicode/norm"
)

//go:generate python3 ../../scripts/region-table.py

var regionFlag = regexp.MustCompile("[🇦-🇿]{2}")
var regionAliases = map[string]string{}
var regionWord = func() *regexp.Regexp {
	var choices []string
	for _, row := range regionRows {
		for _, key := range append(strings.Split(row[2], "|"), strings.ToLower(row[0]), row[1]) {
			regionAliases[key] = row[0]
			choices = append(choices, regexp.QuoteMeta(key))
		}
	}
	sort.SliceStable(choices, func(i, j int) bool { return len(choices[i]) > len(choices[j]) })
	return regexp.MustCompile(strings.Join(choices, "|"))
}()

// Match the same display hints as the region filter. They are not geolocation.
func nodeRegion(name string) string {
	name = strings.ToLower(norm.NFKC.String(name))
	if flag := regionFlag.FindString(name); flag != "" {
		r := []rune(flag)
		return string([]rune{r[0] - 0x1f1e6 + 'A', r[1] - 0x1f1e6 + 'A'})
	}
	latin := func(c byte) bool { return c >= 'a' && c <= 'z' }
	for _, pos := range regionWord.FindAllStringIndex(name, -1) {
		i, j := pos[0], pos[1]
		if latin(name[i]) && (i > 0 && latin(name[i-1]) || j < len(name) && latin(name[j])) {
			continue
		}
		return regionAliases[name[i:j]]
	}
	return "?"
}
func validRegion(code string) bool {
	return code == "" || len(code) == 2 && code[0] >= 'A' && code[0] <= 'Z' && code[1] >= 'A' && code[1] <= 'Z'
}
