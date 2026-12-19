package clireport

import (
	"encoding/xml"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// The JUnit report is the shape Jenkins, GitLab and the GitHub test-report actions read: one testsuite for the run, one testcase per checked file and rule. A testcase with an error finding fails with one <failure> listing them all; warnings and infos go in its <system-out>, which those tools show without failing. A file with no findings is one passing testcase named after the command.

type junitSuites struct {
	XMLName  xml.Name     `xml:"testsuites"`
	Name     string       `xml:"name,attr"`
	Tests    int          `xml:"tests,attr"`
	Failures int          `xml:"failures,attr"`
	Errors   int          `xml:"errors,attr"`
	Skipped  int          `xml:"skipped,attr"`
	Suites   []junitSuite `xml:"testsuite"`
}

type junitSuite struct {
	Name       string          `xml:"name,attr"`
	Tests      int             `xml:"tests,attr"`
	Failures   int             `xml:"failures,attr"`
	Errors     int             `xml:"errors,attr"`
	Skipped    int             `xml:"skipped,attr"`
	Properties []junitProperty `xml:"properties>property,omitempty"`
	Cases      []junitCase     `xml:"testcase"`
}

type junitProperty struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

type junitCase struct {
	Classname string        `xml:"classname,attr"`
	Name      string        `xml:"name,attr"`
	Failure   *junitFailure `xml:"failure,omitempty"`
	SystemOut string        `xml:"system-out,omitempty"`
}

type junitFailure struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr"`
	Body    string `xml:",chardata"`
}

func writeJUnit(w io.Writer, run *Run, workDir string) error {
	p := prepare(run, workDir)
	name := "kiln " + run.Command
	suite := junitSuite{Name: name, Properties: []junitProperty{
		{Name: "errors", Value: strconv.Itoa(countSeverity(p.findings, diag.Error))},
		{Name: "warnings", Value: strconv.Itoa(countSeverity(p.findings, diag.Warning))},
		{Name: "infos", Value: strconv.Itoa(countSeverity(p.findings, diag.Info))},
	}}
	for _, asset := range p.assets {
		// the findings of one file, grouped by rule in rule order
		var rules []string
		byRule := map[string][]Finding{}
		for _, f := range p.findings {
			if f.File != asset {
				continue
			}
			if _, ok := byRule[f.Rule]; !ok {
				rules = append(rules, f.Rule)
			}
			byRule[f.Rule] = append(byRule[f.Rule], f)
		}
		if len(rules) == 0 {
			suite.Cases = append(suite.Cases, junitCase{Classname: asset, Name: run.Command})
			continue
		}
		slices.Sort(rules)
		for _, rule := range rules {
			c := junitCase{Classname: asset, Name: rule}
			var failed, other []string
			first := ""
			for _, f := range byRule[rule] {
				if f.Severity == diag.Error {
					if first == "" {
						first = f.Message
					}
					failed = append(failed, describeLine(f))
				} else {
					other = append(other, describeLine(f))
				}
			}
			if len(failed) > 0 {
				msg := first
				if len(failed) > 1 {
					msg = strconv.Itoa(len(failed)) + " errors; first: " + first
				}
				c.Failure = &junitFailure{Message: msg, Type: rule, Body: strings.Join(failed, "\n")}
				suite.Failures++
			}
			if len(other) > 0 {
				c.SystemOut = strings.Join(other, "\n")
			}
			suite.Cases = append(suite.Cases, c)
		}
	}
	suite.Tests = len(suite.Cases)
	doc := junitSuites{Name: name, Tests: suite.Tests, Failures: suite.Failures, Suites: []junitSuite{suite}}
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}
