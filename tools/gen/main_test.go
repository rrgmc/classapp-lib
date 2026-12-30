package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

const root = "../.."

func load(t *testing.T) []operation {
	t.Helper()
	ops, err := loadOperations(filepath.Join(root, operationsDir))
	assert.NilError(t, err)
	return ops
}

func TestGeneratedFilesAreCurrent(t *testing.T) {
	ops := load(t)
	for _, target := range targets {
		t.Run(target.path, func(t *testing.T) {
			want, err := target.render(ops)
			assert.NilError(t, err)
			got, err := os.ReadFile(filepath.Join(root, target.path))
			assert.NilError(t, err)
			assert.Check(t, string(got) == string(want), "outdated: run `go run ./tools/gen`")
		})
	}
}

// The two message lists must differ only in the undocumented fields, or the
// fallback would change more than it should.
func TestRichMessagesOnlyAddFields(t *testing.T) {
	documents := map[string]string{}
	for _, op := range load(t) {
		documents[op.file] = op.document
	}
	extras := []string{"unread", "surveysCount", "chargesCount", "reportsCount", "formsCount", "commitmentsCount"}
	var kept []string
	for _, line := range strings.Split(documents["entity-messages-rich"], "\n") {
		if !slices.Contains(extras, strings.TrimSpace(line)) {
			kept = append(kept, line)
		}
	}
	assert.Check(t, cmp.Equal(strings.Join(kept, "\n"), documents["entity-messages"]))
}

func TestParseOperation(t *testing.T) {
	op, err := parseOperation("# First line.\n# docs/API.md §1.\nquery Some($id: ID!) {\n  node(id: $id) { id }\n}\n")
	assert.NilError(t, err)
	assert.Check(t, cmp.Equal(op.name, "Some"))
	assert.Check(t, cmp.DeepEqual(op.comment, []string{"First line.", "docs/API.md §1."}))
	assert.Check(t, cmp.Equal(op.document, "query Some($id: ID!) {\n  node(id: $id) { id }\n}"))

	_, err = parseOperation("{ viewer { id } }")
	assert.ErrorContains(t, err, "no named query or mutation")
}
