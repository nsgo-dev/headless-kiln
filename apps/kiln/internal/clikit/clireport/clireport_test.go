package clireport

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"flag"
	"io"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// specialRun has a path, names and messages that need escaping in XML and in a URI, a control character XML cannot carry, and findings without a file or line.
func specialRun() *Run {
	return &Run{
		Command: "check",
		Inputs:  []string{"assets/a b&c #1.glb", "assets/clean.glb"},
		Findings: Diagnostics([]diag.Diagnostic{
			{Severity: diag.Warning, Code: diag.CodeNamePrefix, Stage: diag.StageLint, File: "assets/a b&c #1.glb", Field: "meshes[0].name", Object: `Rock <"big">`, Message: "name lacks SM_ & co.", Fix: "rename it SM_Rock"},
			{Severity: diag.Error, Code: diag.CodeBudgetExceeded, Stage: diag.StageScene, Message: "12 > 10 triangles\x01"},
			{Severity: diag.Error, Code: diag.CodeBudgetExceeded, Stage: diag.StageScene, File: "assets/a b&c #1.glb", Message: "3 > 2 materials"},
			{Severity: diag.Info, Code: diag.CodePolygonWinding, Stage: diag.StageLint, File: "scenes/x:y.yaml", Line: 7, Column: 3, Message: "reversed", Frames: [][2]int{{1, 3}}},
		}),
	}
}

func encode(t *testing.T, format string, run *Run) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := Encode(&b, format, run, ""); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestJUnitWellFormed(t *testing.T) {
	data := encode(t, JUnit, specialRun())
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	var cases []string
	failures := 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("not well-formed: %v\n%s", err, data)
		}
		if se, ok := tok.(xml.StartElement); ok {
			switch se.Name.Local {
			case "testcase":
				var cls, name string
				for _, a := range se.Attr {
					switch a.Name.Local {
					case "classname":
						cls = a.Value
					case "name":
						name = a.Value
					}
				}
				cases = append(cases, cls+"|"+name)
			case "failure":
				failures++
			}
		}
	}
	want := []string{
		"assets/a b&c #1.glb|budget-exceeded",
		"assets/a b&c #1.glb|name-prefix",
		"assets/clean.glb|check",
		"scenes/x:y.yaml|polygon-winding",
	}
	if !slices.Equal(cases, want) {
		t.Errorf("testcases %q, want %q", cases, want)
	}
	if failures != 1 {
		t.Errorf("%d failures, want 1 (the two budget errors share one)", failures)
	}
	for _, s := range []string{`classname="assets/a b&amp;c #1.glb"`, `Rock &lt;&#34;big&#34;&gt;`, `tests="4" failures="1"`, "2 errors; first:"} {
		if !bytes.Contains(data, []byte(s)) {
			t.Errorf("JUnit lacks %s:\n%s", s, data)
		}
	}
	if bytes.Contains(data, []byte("\x01")) {
		t.Error("JUnit carries a control character XML 1.0 forbids")
	}
}

func TestSARIFRequiredFields(t *testing.T) {
	data := encode(t, SARIF, specialRun())
	var log map[string]any
	if err := json.Unmarshal(data, &log); err != nil {
		t.Fatal(err)
	}
	str := func(v any, path ...string) string {
		t.Helper()
		for _, p := range path {
			m, ok := v.(map[string]any)
			if !ok {
				t.Fatalf("%v: not an object at %s", path, p)
			}
			v = m[p]
		}
		s, ok := v.(string)
		if !ok || s == "" {
			t.Fatalf("%v: want a non-empty string, got %v", path, v)
		}
		return s
	}
	if str(log, "version") != "2.1.0" || str(log, "$schema") != SARIFSchema {
		t.Fatal("wrong version or schema")
	}
	runs := log["runs"].([]any)
	if len(runs) != 1 {
		t.Fatalf("%d runs", len(runs))
	}
	run := runs[0].(map[string]any)
	if str(run, "tool", "driver", "name") != "kiln" {
		t.Error("driver name")
	}
	rules := run["tool"].(map[string]any)["driver"].(map[string]any)["rules"].([]any)
	var ids []string
	for _, r := range rules {
		ids = append(ids, str(r, "id"))
		str(r, "shortDescription", "text")
		str(r, "fullDescription", "text")
		str(r, "help", "text")
		if lv := str(r, "defaultConfiguration", "level"); !slices.Contains([]string{"error", "warning", "note"}, lv) {
			t.Errorf("rule level %q", lv)
		}
	}
	if !slices.Equal(ids, []string{"budget-exceeded", "name-prefix", "polygon-winding"}) {
		t.Errorf("rules %q", ids)
	}
	results := run["results"].([]any)
	if len(results) != 4 {
		t.Fatalf("%d results, want 4", len(results))
	}
	uris := map[string]bool{}
	for _, r := range results {
		rm := r.(map[string]any)
		id := str(r, "ruleId")
		if idx := int(rm["ruleIndex"].(float64)); ids[idx] != id {
			t.Errorf("ruleIndex %d is %s, result is %s", idx, ids[idx], id)
		}
		if lv := str(r, "level"); !slices.Contains([]string{"error", "warning", "note"}, lv) {
			t.Errorf("level %q", lv)
		}
		str(r, "message", "text")
		locs := rm["locations"].([]any)
		if len(locs) != 1 {
			t.Fatalf("%d locations", len(locs))
		}
		uris[str(locs[0], "physicalLocation", "artifactLocation", "uri")] = true
		if str(locs[0], "physicalLocation", "artifactLocation", "uriBaseId") != SrcRoot {
			t.Error("relative uri without %SRCROOT%")
		}
		region := locs[0].(map[string]any)["physicalLocation"].(map[string]any)["region"].(map[string]any)
		if line, _ := region["startLine"].(float64); line < 1 {
			t.Errorf("startLine %v", region["startLine"])
		}
		if fp := rm["partialFingerprints"].(map[string]any); len(fp) == 0 {
			t.Error("no partialFingerprints")
		}
	}
	for _, u := range []string{"assets/a%20b&c%20%231.glb", "scenes/x:y.yaml"} {
		if !uris[u] {
			t.Errorf("no result at %s; uris %v", u, uris)
		}
	}
	if !bytes.Contains(data, []byte(`"name": "Rock <\"big\">"`)) || !bytes.Contains(data, []byte(`"fullyQualifiedName": "meshes[0].name"`)) {
		t.Errorf("logical location of the node is missing:\n%s", data)
	}
	if !bytes.Contains(data, []byte("reversed [frames 1-3]")) || !bytes.Contains(data, []byte("; fix: rename it SM_Rock")) {
		t.Error("message lacks frames or fix")
	}
}

// TestDeterministic holds both formats to the same bytes whatever order the findings come in.
func TestDeterministic(t *testing.T) {
	for _, format := range []string{JUnit, SARIF} {
		a := specialRun()
		b := specialRun()
		slices.Reverse(b.Findings)
		if x, y := encode(t, format, a), encode(t, format, b); !bytes.Equal(x, y) {
			t.Errorf("%s depends on the findings' order", format)
		}
	}
}

func TestURI(t *testing.T) {
	wd := filepath.FromSlash("/work/repo")
	abs := func(p string) string { return filepath.FromSlash(p) }
	if runtime.GOOS == "windows" {
		wd = `C:\work\repo`
		abs = func(p string) string { return `C:` + filepath.FromSlash(p) }
	}
	cases := []struct {
		path, want string
		rel        bool
	}{
		{"a b/c#1.glb", "a%20b/c%231.glb", true},
		{"100%.glb", "100%25.glb", true},
		{"x:y.glb", "./x:y.glb", true},
		{"dir/../é.glb", "%C3%A9.glb", true},
		{abs("/work/repo/assets/m.glb"), "assets/m.glb", true},
	}
	for _, c := range cases {
		got, rel := URI(c.path, wd)
		if got != c.want || rel != c.rel {
			t.Errorf("URI(%q) = %q, %v; want %q, %v", c.path, got, rel, c.want, c.rel)
		}
	}
	got, rel := URI(abs("/elsewhere/a b.glb"), wd)
	if rel || !strings.HasPrefix(got, "file:///") || !strings.HasSuffix(got, "/elsewhere/a%20b.glb") {
		t.Errorf("outside the work dir: %q, %v", got, rel)
	}
}

func TestFlags(t *testing.T) {
	for _, c := range []struct {
		args   []string
		asJSON bool
		ok     bool
	}{
		{nil, false, true},
		{[]string{"-report", "junit"}, false, true},
		{[]string{"-report", "SARIF"}, false, true},
		{[]string{"-report", "html"}, false, false},
		{[]string{"-report-out", "r.xml"}, false, false},
		{[]string{"-report", "sarif"}, true, false},
		{[]string{"-report", "sarif", "-report-out", "-"}, true, false},
		{[]string{"-report", "sarif", "-report-out", "r.sarif"}, true, true},
	} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		f := Define(fs)
		if err := fs.Parse(c.args); err != nil {
			t.Fatal(err)
		}
		if err := f.Validate(c.asJSON); (err == nil) != c.ok {
			t.Errorf("%q json=%v: err %v, want ok=%v", c.args, c.asJSON, err, c.ok)
		}
	}
	var out, errOut bytes.Buffer
	f := &Flags{Format: JUnit}
	if f.Stdout(&out, &errOut) != &errOut {
		t.Error("a report on stdout should move the command's output to stderr")
	}
	f.Out = "r.xml"
	if f.Stdout(&out, &errOut) != &out {
		t.Error("a report in a file should leave the command's output on stdout")
	}
}
