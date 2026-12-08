package architecture_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Keep production dependencies pointing towards the domain and ports.
func TestDependencyBoundaries(t *testing.T) {
	allowed := map[string][]string{
		"domain": {}, "ports": {"domain"}, "assets": {}, "state": {"domain"},
		"transport": {"domain"}, "platform/windows": {"domain"},
		"platform/webview": {"assets", "domain", "platform/windows"},
		"platform/browser": {"domain", "platform/windows"},
		"platform/desktop": {"assets", "domain", "ports", "platform/windows", "platform/webview"},
		"diagnostics":      {"platform/windows"},
	}
	err := filepath.WalkDir("internal", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		pkg := strings.TrimPrefix(filepath.ToSlash(filepath.Dir(path)), "internal/")
		permitted, restricted := allowed[pkg]
		if !restricted {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if !strings.HasPrefix(p, "telegrammost/internal/") {
				continue
			}
			dep := strings.TrimPrefix(p, "telegrammost/internal/")
			ok := false
			for _, a := range permitted {
				if a == dep {
					ok = true
				}
			}
			if !ok {
				t.Errorf("%s: dependency on %s violates architecture", path, dep)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
