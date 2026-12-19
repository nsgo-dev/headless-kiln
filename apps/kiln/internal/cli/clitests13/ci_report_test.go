package clitests13

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// badGLTF is a .gltf with an error, a warning and an info finding, in a directory and under a name that need escaping in XML and in a URI.
var badGLTF = filepath.Join("clitests13", "testdata", "ci-report", "bad mesh & #1.gltf")

// TestGltfcheckReportGoldens holds gltfcheck's JUnit and SARIF reports of a known-bad asset to goldens, and the exit status to the one without -report.
func TestGltfcheckReportGoldens(t *testing.T) {
	plain, _, _ := clitest1.RunCapture(t, "gltfcheck", badGLTF)
	if plain != clicore.ExitFailed {
		t.Fatalf("gltfcheck of the bad asset exited %d, want %d", plain, clicore.ExitFailed)
	}
	for _, tc := range []struct{ format, golden string }{
		{"junit", "gltfcheck.junit.xml"},
		{"sarif", "gltfcheck.sarif.json"},
	} {
		t.Run(tc.format, func(t *testing.T) {
			code, stdout, stderr := clitest1.RunCapture(t, "gltfcheck", "-report", tc.format, badGLTF)
			if code != plain {
				t.Fatalf("exit %d with -report, %d without\n%s", code, plain, stderr)
			}
			// the report took stdout, so the text report went to stderr
			if !strings.Contains(stderr, "UNRESOLVED_REFERENCE") {
				t.Errorf("stderr lacks the text report:\n%s", stderr)
			}
			if _, again, _ := clitest1.RunCapture(t, "gltfcheck", "-report", tc.format, badGLTF); again != stdout {
				t.Fatal("two runs wrote different reports")
			}
			golden := filepath.Join("clitests13", "testdata", "ci-report", tc.golden)
			if *clitest1.Update {
				if err := os.WriteFile(golden, []byte(stdout), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.ReplaceAll(stdout, "\r\n", "\n"); got != strings.ReplaceAll(string(want), "\r\n", "\n") {
				t.Errorf("report differs from %s (rerun with -update):\n%s", golden, got)
			}
			switch tc.format {
			case "junit":
				assertWellFormedXML(t, []byte(stdout))
				if !strings.Contains(stdout, `classname="clitests13/testdata/ci-report/bad mesh &amp; #1.gltf"`) {
					t.Error("JUnit classname does not carry the escaped path")
				}
			case "sarif":
				if !strings.Contains(stdout, `"uri": "clitests13/testdata/ci-report/bad%20mesh%20&%20%231.gltf"`) {
					t.Error("SARIF uri is not the percent-encoded relative path")
				}
			}
		})
	}
}

// TestCheckReport writes check's reports to files beside its usual output, and keeps its exit status.
func TestCheckReport(t *testing.T) {
	model := filepath.Join("testdata", "assets-tiny.glb")
	plain, plainOut, _ := clitest1.RunCapture(t, "check", model, "-max-tris", "1")
	if plain != clicore.ExitFailed {
		t.Fatalf("check -max-tris 1 exited %d, want %d", plain, clicore.ExitFailed)
	}
	dir := t.TempDir()
	junit, sarif := filepath.Join(dir, "out", "check.xml"), filepath.Join(dir, "check.sarif")
	code, stdout, stderr := clitest1.RunCapture(t, "check", model, "-max-tris", "1", "-report", "junit", "-report-out", junit)
	if code != plain || stdout != plainOut {
		t.Fatalf("with -report-out: exit %d and stdout %q, want %d and %q\n%s", code, stdout, plain, plainOut, stderr)
	}
	data, err := os.ReadFile(junit)
	if err != nil {
		t.Fatal(err)
	}
	assertWellFormedXML(t, data)
	if !strings.Contains(string(data), `<testcase classname="testdata/assets-tiny.glb" name="budget-exceeded">`) || !strings.Contains(string(data), "<failure ") {
		t.Errorf("JUnit report lacks the failing budget-exceeded testcase:\n%s", data)
	}

	if code, _, stderr := clitest1.RunCapture(t, "check", model, "-max-tris", "1", "-json", "-report", "sarif", "-report-out", sarif); code != plain {
		t.Fatalf("with -json and -report-out: exit %d, want %d\n%s", code, plain, stderr)
	}
	data, err = os.ReadFile(sarif)
	if err != nil {
		t.Fatal(err)
	}
	var log struct {
		Runs []struct {
			Results []struct {
				RuleID string `json:"ruleId"`
				Level  string `json:"level"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(data, &log); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range log.Runs[0].Results {
		found = found || r.RuleID == "budget-exceeded" && r.Level == "error"
	}
	if !found {
		t.Errorf("SARIF report lacks the budget-exceeded error:\n%s", data)
	}

	// -json and a report on stdout cannot share it
	if code, _, _ := clitest1.RunCapture(t, "check", model, "-json", "-report", "sarif"); code != clicore.ExitUsage {
		t.Errorf("-json with -report on stdout exited %d, want %d", code, clicore.ExitUsage)
	}
	if code, _, _ := clitest1.RunCapture(t, "check", model, "-report", "html"); code != clicore.ExitUsage {
		t.Errorf("-report html exited %d, want %d", code, clicore.ExitUsage)
	}
}

// assertWellFormedXML fails unless data is one well-formed XML document.
func assertWellFormedXML(t *testing.T, data []byte) {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	depth, roots := 0, 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("report is not well-formed XML: %v\n%s", err, data)
		}
		switch tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
	if depth != 0 || roots != 1 {
		t.Fatalf("report has %d root elements and ends at depth %d", roots, depth)
	}
}
