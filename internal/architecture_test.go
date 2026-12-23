package internal_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestDependencyDirection checks production imports without depending on directory depth.
func TestDependencyDirection(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		layer, _, _ := strings.Cut(filepath.ToSlash(path), "/")
		adapter := layer == "handler" || strings.HasSuffix(layer, "grpc")
		if layer != "domain" && layer != "usecase" && !adapter {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			dep, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if forbidden(layer, dep) {
				t.Errorf("%s imports %s", path, dep)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func forbidden(layer, dep string) bool {
	for _, prefix := range []string{"kvmm/internal/repository", "github.com/jackc/", "github.com/elastic/", "github.com/redis/", "database/sql"} {
		if strings.HasPrefix(dep, prefix) {
			return true
		}
	}
	if layer != "domain" && layer != "usecase" {
		return false
	}
	if strings.HasPrefix(dep, "kvmm/") {
		return layer == "domain" || (dep != "kvmm/internal/domain" && !strings.HasPrefix(dep, "kvmm/internal/usecase/"))
	}
	return dep == "os" || dep == "net/http" || strings.HasPrefix(dep, "google.golang.org/grpc") || strings.HasPrefix(dep, "go.uber.org/zap")
}
