package triage

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"

	"github.com/rrgmc/classapp-lib/go/classapp"
)

// specDir holds the shared rules and cases described in spec/README.md.
const specDir = "../../spec/triage"

func readSpec(t *testing.T, name string, out any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(specDir, name))
	assert.NilError(t, err)
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	assert.NilError(t, dec.Decode(out))
}

func TestSpecCases(t *testing.T) {
	var cases []struct {
		Name     string           `json:"name"`
		Rules    json.RawMessage  `json:"rules"`
		Message  classapp.Message `json:"message"`
		Category Category         `json:"category"`
		Rule     string           `json:"rule"`
	}
	readSpec(t, "cases.json", &cases)
	assert.Assert(t, len(cases) > 0)
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			cfg := DefaultConfig()
			if tc.Rules != nil {
				var err error
				cfg, err = LoadConfig(bytes.NewReader(tc.Rules))
				assert.NilError(t, err)
			}
			assert.Check(t, cmp.Equal(cfg.Classify(tc.Message), Result{Category: tc.Category, Rule: tc.Rule}))
		})
	}
}

func TestSpecInvalidRules(t *testing.T) {
	var cases []struct {
		Name  string          `json:"name"`
		Rules json.RawMessage `json:"rules"`
	}
	readSpec(t, "invalid-rules.json", &cases)
	assert.Assert(t, len(cases) > 0)
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			_, err := LoadConfig(bytes.NewReader(tc.Rules))
			assert.ErrorContains(t, err, "triage: decode config")
		})
	}
}

// The default rules must load from, and be written as, the shared file.
func TestDefaultConfigMatchesSpec(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(specDir, "default-rules.json"))
	assert.NilError(t, err)
	cfg, err := LoadConfig(bytes.NewReader(data))
	assert.NilError(t, err)
	assert.Check(t, cmp.DeepEqual(cfg, DefaultConfig()))

	written, err := json.MarshalIndent(DefaultConfig(), "", "  ")
	assert.NilError(t, err)
	assert.Check(t, cmp.Equal(string(written), strings.TrimSpace(string(data))))
}

func TestConfigWritesEmptyLists(t *testing.T) {
	data, err := json.Marshal(Config{Routine: []Rule{{}}})
	assert.NilError(t, err)
	assert.Check(t, cmp.Equal(string(data), `{"important":[],"routine":[{"name":""}]}`))
}
