package clireport

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// SARIFSchema and SARIFVersion are what a SARIF 2.1.0 log declares.
const (
	SARIFSchema  = "https://json.schemastore.org/sarif-2.1.0.json"
	SARIFVersion = "2.1.0"
	// FingerprintKey names the partial fingerprint each result carries, so GitHub code scanning tracks a finding across runs even in files it cannot read as text.
	FingerprintKey = "kilnFinding/v1"
	// SrcRoot is the uriBaseId relative artifact URIs resolve against, the checkout's root in GitHub code scanning.
	SrcRoot = "%SRCROOT%"
)

// The SARIF log holds what GitHub code scanning requires (https://docs.github.com/en/code-security/code-scanning/integrating-with-code-scanning/sarif-support-for-code-scanning): the tool's name and rules, each with an id, short and full descriptions and help, and results with a rule id, a message, a location with a URI and a start line, and a partial fingerprint.

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool              sarifTool       `json:"tool"`
	AutomationDetails sarifAutomation `json:"automationDetails"`
	ColumnKind        string          `json:"columnKind"`
	Results           []sarifResult   `json:"results"`
}

type sarifAutomation struct {
	ID string `json:"id"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string      `json:"name"`
	InformationURI string      `json:"informationUri"`
	Rules          []sarifRule `json:"rules"`
}

type sarifRule struct {
	ID                   string         `json:"id"`
	Name                 string         `json:"name"`
	ShortDescription     sarifText      `json:"shortDescription"`
	FullDescription      sarifText      `json:"fullDescription"`
	Help                 sarifText      `json:"help"`
	HelpURI              string         `json:"helpUri,omitempty"`
	DefaultConfiguration sarifConfig    `json:"defaultConfiguration"`
	Properties           sarifRuleProps `json:"properties"`
}

type sarifRuleProps struct {
	Tags []string `json:"tags"`
}

type sarifConfig struct {
	Level string `json:"level"`
}

type sarifText struct {
	Text string `json:"text"`
}

type sarifResult struct {
	RuleID              string            `json:"ruleId"`
	RuleIndex           int               `json:"ruleIndex"`
	Level               string            `json:"level"`
	Message             sarifText         `json:"message"`
	Locations           []sarifLocation   `json:"locations"`
	PartialFingerprints map[string]string `json:"partialFingerprints"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysical  `json:"physicalLocation"`
	LogicalLocations []sarifLogical `json:"logicalLocations,omitempty"`
}

type sarifPhysical struct {
	ArtifactLocation sarifArtifact `json:"artifactLocation"`
	Region           sarifRegion   `json:"region"`
}

type sarifArtifact struct {
	URI       string `json:"uri"`
	URIBaseID string `json:"uriBaseId,omitempty"`
}

type sarifRegion struct {
	StartLine   int    `json:"startLine"`
	StartColumn int    `json:"startColumn,omitempty"`
	ByteOffset  *int64 `json:"byteOffset,omitempty"`
}

type sarifLogical struct {
	Name               string `json:"name,omitempty"`
	FullyQualifiedName string `json:"fullyQualifiedName,omitempty"`
	Kind               string `json:"kind,omitempty"`
}

// level is a severity as a SARIF result level.
func level(sev string) string {
	switch sev {
	case diag.Error:
		return "error"
	case diag.Warning:
		return "warning"
	}
	return "note"
}

func writeSARIF(w io.Writer, run *Run, workDir string) error {
	p := prepare(run, workDir)

	// rules in id order, each at the most severe level it was found at, tagged kiln and its categories
	var ids []string
	worst := map[string]string{}
	cats := map[string][]string{}
	for _, f := range p.findings {
		prev, ok := worst[f.Rule]
		if !ok {
			ids = append(ids, f.Rule)
		}
		if !ok || severityRank(f.Severity) < severityRank(prev) {
			worst[f.Rule] = f.Severity
		}
		if f.Category != "" && !slices.Contains(cats[f.Rule], f.Category) {
			cats[f.Rule] = append(cats[f.Rule], f.Category)
		}
	}
	slices.Sort(ids)
	index := map[string]int{}
	rules := make([]sarifRule, 0, len(ids))
	for i, id := range ids {
		index[id] = i
		d := p.describe(id)
		if d.Short == "" {
			d.Short = Humanize(id)
		}
		if d.Full == "" {
			d.Full = d.Short + "."
		}
		help := d.Full
		if d.HelpURI != "" {
			help += " See " + d.HelpURI
		}
		tags := append([]string{"kiln"}, cats[id]...)
		slices.Sort(tags[1:])
		rules = append(rules, sarifRule{
			ID:                   id,
			Name:                 pascal(id),
			ShortDescription:     sarifText{Text: d.Short},
			FullDescription:      sarifText{Text: d.Full},
			Help:                 sarifText{Text: help},
			HelpURI:              d.HelpURI,
			DefaultConfiguration: sarifConfig{Level: level(worst[id])},
			Properties:           sarifRuleProps{Tags: tags},
		})
	}

	results := make([]sarifResult, 0, len(p.findings))
	occurrences := map[string]int{}
	for _, f := range p.findings {
		uri, rel := URI(f.File, workDir)
		art := sarifArtifact{URI: uri}
		if rel {
			art.URIBaseID = SrcRoot
		}
		// GitHub code scanning needs a start line; a finding without one, such as in a binary .glb, is placed on the file's first line
		region := sarifRegion{StartLine: max(f.Line, 1), ByteOffset: f.Offset}
		if f.Line > 0 {
			region.StartColumn = f.Column
		}
		loc := sarifLocation{PhysicalLocation: sarifPhysical{ArtifactLocation: art, Region: region}}
		for _, l := range f.Logical {
			loc.LogicalLocations = append(loc.LogicalLocations, sarifLogical(l))
		}
		key := fingerprintKey(f, uri)
		occurrences[key]++
		sum := sha256.Sum256([]byte(key + "\x00" + strconv.Itoa(occurrences[key])))
		results = append(results, sarifResult{
			RuleID:              f.Rule,
			RuleIndex:           index[f.Rule],
			Level:               level(f.Severity),
			Message:             sarifText{Text: f.Message},
			Locations:           []sarifLocation{loc},
			PartialFingerprints: map[string]string{FingerprintKey: hex.EncodeToString(sum[:16])},
		})
	}

	doc := sarifLog{Schema: SARIFSchema, Version: SARIFVersion, Runs: []sarifRun{{
		Tool:              sarifTool{Driver: sarifDriver{Name: "kiln", InformationURI: "https://nsgo.dev/kiln/", Rules: rules}},
		AutomationDetails: sarifAutomation{ID: "kiln/" + run.Command + "/"},
		ColumnKind:        "unicodeCodePoints",
		Results:           results,
	}}}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(doc)
}

// fingerprintKey is what identifies a finding across runs: its rule, file, line and what it is about, but not its message, whose numbers change as an asset is edited.
func fingerprintKey(f Finding, uri string) string {
	parts := []string{f.Rule, uri, strconv.Itoa(f.Line)}
	for _, l := range f.Logical {
		parts = append(parts, l.Name, l.FullyQualifiedName)
	}
	return strings.Join(parts, "\x00")
}

// pascal turns a code into the PascalCase name SARIF rules carry: budget-exceeded gives BudgetExceeded.
func pascal(id string) string {
	var b strings.Builder
	for _, part := range strings.FieldsFunc(strings.ToLower(id), func(r rune) bool { return r == '-' || r == '_' || r == ' ' }) {
		b.WriteString(strings.ToUpper(part[:1]))
		b.WriteString(part[1:])
	}
	return b.String()
}
