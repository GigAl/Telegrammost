package updates

import (
	"fmt"
	"regexp"
	"strings"
)

var versionPattern = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)

type version struct {
	core []string
	pre  []string
}

func parseVersion(s string) (version, error) {
	m := versionPattern.FindStringSubmatch(s)
	if m == nil {
		return version{}, fmt.Errorf("invalid version %q", s)
	}
	v := version{core: m[1:4]}
	if m[4] != "" {
		v.pre = strings.Split(m[4], ".")
		for _, part := range v.pre {
			if numeric(part) && len(part) > 1 && part[0] == '0' {
				return version{}, fmt.Errorf("invalid prerelease version %q", s)
			}
		}
	}
	return v, nil
}

func numeric(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return r < '0' || r > '9' }) == -1
}

// Numeric identifiers are compared without converting to a bounded integer.
func compareNumber(a, b string) int {
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return strings.Compare(a, b)
}

func compare(a, b version) int {
	for i := range a.core {
		if n := compareNumber(a.core[i], b.core[i]); n != 0 {
			return n
		}
	}
	if len(a.pre) == 0 && len(b.pre) > 0 {
		return 1
	}
	if len(b.pre) == 0 && len(a.pre) > 0 {
		return -1
	}
	for i := 0; i < len(a.pre) && i < len(b.pre); i++ {
		x, y := a.pre[i], b.pre[i]
		n := strings.Compare(x, y)
		switch {
		case numeric(x) && numeric(y):
			n = compareNumber(x, y)
		case numeric(x) && !numeric(y):
			n = -1
		case !numeric(x) && numeric(y):
			n = 1
		}
		if n != 0 {
			return n
		}
	}
	return compareNumber(fmt.Sprint(len(a.pre)), fmt.Sprint(len(b.pre)))
}
