// SPDX-License-Identifier: Apache-2.0
// Copyright The KubeShrink Authors.

package explain

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// designRuleRow matches a row of the rules table: | layer | `rule-id` | ...
var designRuleRow = regexp.MustCompile("^\\| *([a-z]+) *\\| *`([a-z0-9-]+)` *\\|")

// TestDesignListsEveryRule keeps the rules table in docs/DESIGN.md and Catalog
// in step: every rule is in both, once, under the same layer.
func TestDesignListsEveryRule(t *testing.T) {
	documented := designRules(t)
	inCatalog := map[string]bool{}
	for _, r := range Catalog {
		if inCatalog[r.ID] {
			t.Errorf("rule %q is in Catalog twice", r.ID)
		}
		inCatalog[r.ID] = true
		layer, ok := documented[r.ID]
		if !ok {
			t.Errorf("rule %q is in Catalog but not in the rules table in docs/DESIGN.md", r.ID)
			continue
		}
		if layer != string(r.Layer) {
			t.Errorf("rule %q has layer %q in docs/DESIGN.md, want %q as in Catalog", r.ID, layer, r.Layer)
		}
	}
	for id := range documented {
		if !inCatalog[id] {
			t.Errorf("rule %q is in the rules table in docs/DESIGN.md but not in Catalog", id)
		}
	}
}

// designRules reads the rules table in docs/DESIGN.md and returns the layer of
// each rule ID in it. The table is the first one after the heading of the
// rules section.
func designRules(t *testing.T) map[string]string {
	t.Helper()
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "DESIGN.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(doc), "The rules, in plain language\n")
	if !ok {
		t.Fatal(`docs/DESIGN.md has no section "The rules, in plain language"`)
	}
	rules := map[string]string{}
	inTable := false
	for _, line := range strings.Split(section, "\n") {
		if !strings.HasPrefix(line, "|") {
			if inTable {
				break
			}
			continue
		}
		if !inTable {
			inTable = true
			continue // the header row
		}
		if strings.HasPrefix(line, "|---") {
			continue
		}
		m := designRuleRow.FindStringSubmatch(line)
		if m == nil {
			t.Errorf("row of the rules table in docs/DESIGN.md without a layer and a rule ID: %s", line)
			continue
		}
		if _, twice := rules[m[2]]; twice {
			t.Errorf("rule %q is in the rules table in docs/DESIGN.md twice", m[2])
		}
		rules[m[2]] = m[1]
	}
	if len(rules) == 0 {
		t.Fatal("no rules found in the rules table in docs/DESIGN.md")
	}
	return rules
}
