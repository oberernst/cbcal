package fetch

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// robots is what a site's robots.txt asks of this program.
type robots struct {
	rules []rule
	delay time.Duration
}

type rule struct {
	allow   bool
	length  int
	pattern *regexp.Regexp
}

// longest is the most a site can hold a run up between two requests.
const longest = 30 * time.Second

// parseRobots reads the groups naming the program, or those for everyone where
// none does, as RFC 9309 has it.
func parseRobots(text, name string) robots {
	groups := map[string]*robots{}
	var current []string
	naming := false
	for line := range strings.Lines(text) {
		line, _, _ = strings.Cut(line, "#")
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
		if key == "user-agent" {
			if !naming {
				current = nil
			}
			naming = true
			agent := strings.ToLower(value)
			current = append(current, agent)
			if groups[agent] == nil {
				groups[agent] = &robots{}
			}
			continue
		}
		naming = false
		for _, agent := range current {
			g := groups[agent]
			switch key {
			case "allow", "disallow":
				if value != "" {
					g.rules = append(g.rules, rule{key == "allow", len(value), glob(value)})
				}
			case "crawl-delay":
				if s, err := strconv.ParseFloat(value, 64); err == nil && s > 0 {
					g.delay = min(time.Duration(s*float64(time.Second)), longest)
				}
			}
		}
	}
	for _, agent := range []string{name, "*"} {
		if g := groups[agent]; g != nil {
			return *g
		}
	}
	return robots{}
}

// glob is a path in robots.txt, where * is anything and a last $ the end.
func glob(path string) *regexp.Regexp {
	path, whole := strings.CutSuffix(path, "$")
	pattern := "^" + strings.ReplaceAll(regexp.QuoteMeta(path), `\*`, ".*")
	if whole {
		pattern += "$"
	}
	return regexp.MustCompile(pattern)
}

// allows follows the longest rule that fits, and of two as long the kinder.
func (r robots) allows(path string) bool {
	allow, length := true, -1
	for _, x := range r.rules {
		if (x.length > length || x.length == length && x.allow) && x.pattern.MatchString(path) {
			allow, length = x.allow, x.length
		}
	}
	return allow
}
