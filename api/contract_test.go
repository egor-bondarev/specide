package api_test

import (
	"bufio"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/stretchr/testify/require"

	"github.com/egor-bondarev/specide/api"
)

func TestOpenAPISpecIsValid(t *testing.T) {
	doc := loadSpec(t)
	require.NoError(t, doc.Validate(context.Background()))
}

// TestBrunoCoversEveryOperation keeps the Bruno collection in step with the
// contract: every operation in openapi.yaml needs at least one request in
// api/bruno, and every request must call an operation that exists.
func TestBrunoCoversEveryOperation(t *testing.T) {
	var specOps []string
	for path, item := range loadSpec(t).Paths.Map() {
		for method := range item.Operations() {
			specOps = append(specOps, strings.ToUpper(method)+" "+path)
		}
	}
	slices.Sort(specOps)

	brunoOps := brunoRequests(t, "bruno")

	for _, op := range specOps {
		require.Contains(t, brunoOps, op, "operation %s has no request in api/bruno", op)
	}
	for op, file := range brunoOps {
		require.Contains(t, specOps, op, "%s calls %s, which is not in openapi.yaml", file, op)
	}
}

func loadSpec(t *testing.T) *openapi3.T {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromData(api.Spec)
	require.NoError(t, err)
	return doc
}

var (
	methodLine = regexp.MustCompile(`^(get|post|put|patch|delete|head|options) \{$`)
	urlLine    = regexp.MustCompile(`^\s+url:\s*(\S+)`)
	brunoParam = regexp.MustCompile(`/:([A-Za-z0-9_]+)`)
)

// brunoRequests returns "METHOD /path" for every request file in dir, mapped
// to the file name. Query strings and the {{baseUrl}} prefix are dropped,
// Bruno path parameters (:id) are written in OpenAPI form ({id}).
func brunoRequests(t *testing.T, dir string) map[string]string {
	t.Helper()
	ops := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(path) != ".bru" || strings.Contains(path, "environments") {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()

		method := ""
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := sc.Text()
			if m := methodLine.FindStringSubmatch(line); m != nil {
				method = strings.ToUpper(m[1])
				continue
			}
			if m := urlLine.FindStringSubmatch(line); m != nil && method != "" {
				url := strings.TrimPrefix(m[1], "{{baseUrl}}")
				url, _, _ = strings.Cut(url, "?")
				url = brunoParam.ReplaceAllString(url, "/{$1}")
				ops[method+" "+url] = path
				return nil
			}
		}
		if err := sc.Err(); err != nil {
			return err
		}
		t.Errorf("%s: no request method and url found", path)
		return nil
	})
	require.NoError(t, err)
	return ops
}
