// Package triage separates important ClassApp messages from routine ones
// (daily routine reports, cafeteria menus, ...) using simple, configurable
// rules.
//
// Classification is deliberately conservative: a message is Routine only when
// it matches a routine rule and no important rule. Anything the rules don't
// recognize is treated as Important, so nothing new is ever hidden by default.
//
// The rules and their JSON format are specified in docs/TRIAGE.md.
package triage

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/rrgmc/classapp-lib/go/classapp"
)

// Category is the result of classifying a message.
type Category string

const (
	Important Category = "important"
	Routine   Category = "routine"
)

// Rule matches messages by label, sender and summary text. Every non-empty
// field must match (AND); within a field any value may match (OR). A rule with
// no fields set never matches.
//
// Text comparisons are case- and accent-insensitive, so "alimentacao" matches
// the label "Alimentação".
type Rule struct {
	// Name identifies the rule in reports.
	Name string `json:"name"`
	// Labels matches the message label title exactly.
	Labels []string `json:"labels,omitempty"`
	// LabelIDs matches the message label ID.
	LabelIDs []int64 `json:"labelIds,omitempty"`
	// Senders matches if the sender (entity) name contains any value.
	Senders []string `json:"senders,omitempty"`
	// SenderIDs matches the sender entity ID.
	SenderIDs []int64 `json:"senderIds,omitempty"`
	// SummaryPrefixes matches if the summary starts with any value.
	SummaryPrefixes []string `json:"summaryPrefixes,omitempty"`
	// SummaryContains matches if the summary contains any value.
	SummaryContains []string `json:"summaryContains,omitempty"`
}

func (r Rule) empty() bool {
	return len(r.Labels) == 0 && len(r.LabelIDs) == 0 &&
		len(r.Senders) == 0 && len(r.SenderIDs) == 0 &&
		len(r.SummaryPrefixes) == 0 && len(r.SummaryContains) == 0
}

// Match reports whether the rule matches msg.
func (r Rule) Match(msg classapp.Message) bool {
	if r.empty() {
		return false
	}
	summary := normalize(msg.Summary)
	if len(r.Labels) > 0 && !anyOf(r.Labels, func(v string) bool { return normalize(msg.Label.Title) == v }) {
		return false
	}
	if len(r.LabelIDs) > 0 && !slices.Contains(r.LabelIDs, msg.Label.ID) {
		return false
	}
	if len(r.Senders) > 0 && !anyOf(r.Senders, func(v string) bool { return strings.Contains(normalize(msg.Entity.Fullname), v) }) {
		return false
	}
	if len(r.SenderIDs) > 0 && !slices.Contains(r.SenderIDs, msg.Entity.ID) {
		return false
	}
	if len(r.SummaryPrefixes) > 0 && !anyOf(r.SummaryPrefixes, func(v string) bool { return strings.HasPrefix(summary, v) }) {
		return false
	}
	if len(r.SummaryContains) > 0 && !anyOf(r.SummaryContains, func(v string) bool { return strings.Contains(summary, v) }) {
		return false
	}
	return true
}

// anyOf reports whether match holds for any normalized value.
func anyOf(values []string, match func(string) bool) bool {
	for _, v := range values {
		if match(normalize(v)) {
			return true
		}
	}
	return false
}

// Config holds the triage rules.
type Config struct {
	// Important rules win over Routine rules: a message matching one is always
	// Important, even if a routine rule also matches.
	Important []Rule `json:"important"`
	// Routine rules mark a message as Routine.
	Routine []Rule `json:"routine"`
}

// MarshalJSON writes both lists even when they are empty, as docs/TRIAGE.md
// requires: other implementations don't accept null in place of a list.
func (cfg Config) MarshalJSON() ([]byte, error) {
	type plain Config // without this method
	if cfg.Important == nil {
		cfg.Important = []Rule{}
	}
	if cfg.Routine == nil {
		cfg.Routine = []Rule{}
	}
	return json.Marshal(plain(cfg))
}

// DefaultConfig returns rules that match the common routine traffic of a
// ClassApp school inbox: the "Alimentação" label (menus), menu
// announcements, and daily routine reports ("Rotina ...", "Relatório ...")
// under any label.
func DefaultConfig() Config {
	return Config{
		Important: []Rule{
			{Name: "marked urgent", SummaryContains: []string{"urgente", "importante", "atenção"}},
		},
		Routine: []Rule{
			{Name: "meals", Labels: []string{"Alimentação"}},
			{Name: "menu", SummaryContains: []string{"cardápio"}},
			{Name: "daily routine", SummaryPrefixes: []string{"Rotina", "Relatório"}},
		},
	}
}

// LoadConfig reads a JSON Config from r.
func LoadConfig(r io.Reader) (Config, error) {
	var cfg Config
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("triage: decode config: %w", err)
	}
	return cfg, nil
}

// LoadConfigFile reads a JSON Config from the named file.
func LoadConfigFile(name string) (Config, error) {
	f, err := os.Open(name)
	if err != nil {
		return Config{}, fmt.Errorf("triage: %w", err)
	}
	defer f.Close()
	return LoadConfig(f)
}

// Result is the classification of a single message.
type Result struct {
	Category Category
	// Rule is the name of the rule that decided the category, or empty when
	// no rule matched (the message defaulted to Important).
	Rule string
}

// Classify categorizes msg according to cfg.
func (cfg Config) Classify(msg classapp.Message) Result {
	for _, r := range cfg.Important {
		if r.Match(msg) {
			return Result{Category: Important, Rule: r.Name}
		}
	}
	for _, r := range cfg.Routine {
		if r.Match(msg) {
			return Result{Category: Routine, Rule: r.Name}
		}
	}
	return Result{Category: Important}
}

var accentReplacer = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n",
)

// normalize lowercases s, strips Portuguese accents and trims spaces.
func normalize(s string) string {
	return accentReplacer.Replace(strings.ToLower(strings.TrimSpace(s)))
}
