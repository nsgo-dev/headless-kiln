package clitests9

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

func TestRigCheckCLI(t *testing.T) {
	dir := t.TempDir()

	cleanPath := filepath.Join(dir, "clean.glb")
	cleanGLB := clitest2.BuildRigCheckTestGLB(t,
		[][4]uint16{{0, 1, 0, 0}, {1, 0, 0, 0}, {0, 0, 0, 0}},
		[][4]float32{{0.5, 0.5, 0, 0}, {0.8, 0.2, 0, 0}, {1, 0, 0, 0}},
		[]string{"Hips", "Spine"},
	)
	if err := os.WriteFile(cleanPath, cleanGLB, 0o644); err != nil {
		t.Fatalf("write clean glb: %v", err)
	}

	badPath := filepath.Join(dir, "bad.glb")
	badGLB := clitest2.BuildRigCheckTestGLB(t,
		[][4]uint16{{0, 1, 0, 0}, {0, 0, 0, 0}, {1, 1, 0, 0}},
		[][4]float32{{0.3, 0.2, 0, 0}, {0, 0, 0, 0}, {0.6, 0.4, 0, 0}},
		[]string{"Hips", "Spine"},
	)
	if err := os.WriteFile(badPath, badGLB, 0o644); err != nil {
		t.Fatalf("write bad glb: %v", err)
	}

	t.Run("clean_text", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"rigcheck", cleanPath}, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("expected exit %d, got %d (stderr=%s)", clicore.ExitOK, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "OK") {
			t.Fatalf("expected OK in output, got: %s", stdout.String())
		}
	})

	t.Run("clean_json", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"rigcheck", cleanPath, "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("expected exit %d, got %d (stderr=%s)", clicore.ExitOK, code, stderr.String())
		}
		var doc struct {
			OK      bool   `json:"ok"`
			Command string `json:"command"`
			Status  string `json:"status"`
			Skins   int    `json:"skins"`
			Joints  int    `json:"joints"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
		}
		if !doc.OK || doc.Command != "rigcheck" || doc.Status != "ok" || doc.Skins != 1 || doc.Joints != 2 {
			t.Fatalf("unexpected json doc: %+v", doc)
		}
	})

	t.Run("strict_fail_json", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"rigcheck", badPath, "-strict", "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitFailed {
			t.Fatalf("expected exit %d with -strict on failing rig, got %d", clicore.ExitFailed, code)
		}
		var doc struct {
			OK     bool   `json:"ok"`
			Error  string `json:"error"`
			Status string `json:"status"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal strict fail json: %v\nraw: %s", err, stdout.String())
		}
		if doc.OK || doc.Status != "fail" || !strings.Contains(doc.Error, "kiln meshskinfix "+badPath+" -o") {
			t.Fatalf("unexpected strict fail json: %+v", doc)
		}
	})

	t.Run("non_strict_fail_exits_zero", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"rigcheck", badPath, "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("expected exit %d without -strict, got %d (stderr=%s)", clicore.ExitOK, code, stderr.String())
		}
		var doc struct {
			OK     bool   `json:"ok"`
			Status string `json:"status"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v", err)
		}
		if !doc.OK || doc.Status != "fail" {
			t.Fatalf("expected ok=true status=fail, got %+v", doc)
		}
	})

	t.Run("meshskinfix_repairs_what_it_names", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run([]string{"rigcheck", badPath}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK || !strings.Contains(stdout.String(), "kiln meshskinfix "+badPath+" -o") {
			t.Fatalf("rigcheck exit %d, want the repair named: %s%s", code, stdout.String(), stderr.String())
		}
		fixedPath := filepath.Join(dir, "fixed.glb")
		stdout.Reset()
		if code := cliassetgraph.Run([]string{"meshskinfix", badPath, "-o", fixedPath}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("meshskinfix exit %d: %s", code, stderr.String())
		}
		stdout.Reset()
		if code := cliassetgraph.Run([]string{"rigcheck", fixedPath, "-strict"}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK || strings.Contains(stdout.String(), "meshskinfix") {
			t.Fatalf("rigcheck -strict of the repaired rig: exit %d: %s%s", code, stdout.String(), stderr.String())
		}
	})

	t.Run("max_bones_and_humanoid", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"rigcheck", cleanPath, "-max-bones", "1", "-humanoid", "-strict", "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitFailed {
			t.Fatalf("expected exit %d when exceeding -max-bones, got %d", clicore.ExitFailed, code)
		}
		if !strings.Contains(stdout.String(), "bone_budget_exceeded") || !strings.Contains(stdout.String(), "missing_humanoid_bones") {
			t.Fatalf("expected bone_budget_exceeded and missing_humanoid_bones in JSON: %s", stdout.String())
		}
	})

	t.Run("usage_errors", func(t *testing.T) {
		cases := [][]string{
			{"rigcheck"},
			{"rigcheck", filepath.Join(dir, "foo.txt")},
			{"rigcheck", cleanPath, "-fix", "-o", filepath.Join(dir, "out.glb")},
			{"rigcheck", cleanPath, "-o", filepath.Join(dir, "out.glb")},
			{"rigcheck", cleanPath, "-max-bones", "0"},
			{"rigcheck", cleanPath, "-tolerance", "0"},
		}
		for _, args := range cases {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr)
			if code != clicore.ExitUsage {
				t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, clicore.ExitUsage, code, stderr.String())
			}
		}
	})
}
