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
		if doc.OK || doc.Status != "fail" || doc.Error == "" {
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

	t.Run("fix_and_recheck_strict", func(t *testing.T) {
		fixedPath := filepath.Join(dir, "fixed.glb")
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"rigcheck", badPath, "-fix", "-o", fixedPath, "-strict", "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("expected exit %d after -fix, got %d (stdout=%s stderr=%s)", clicore.ExitOK, code, stdout.String(), stderr.String())
		}
		var doc struct {
			OK     bool   `json:"ok"`
			Output string `json:"output"`
			Status string `json:"status"`
			Fixed  *struct {
				RepairedPrimitives int `json:"repairedPrimitives"`
			} `json:"fixed"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal fix json: %v", err)
		}
		if !doc.OK || doc.Status != "ok" || doc.Output != fixedPath || doc.Fixed == nil || doc.Fixed.RepairedPrimitives != 1 {
			t.Fatalf("unexpected fix json doc: %+v", doc)
		}

		// Re-run rigcheck -strict on the written file.
		var reOut, reErr bytes.Buffer
		reCode := cliassetgraph.Run([]string{"rigcheck", fixedPath, "-strict"}, strings.NewReader(""), &reOut, &reErr)
		if reCode != clicore.ExitOK {
			t.Fatalf("recheck -strict expected exit %d, got %d (stdout=%s stderr=%s)", clicore.ExitOK, reCode, reOut.String(), reErr.String())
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
			{"rigcheck", cleanPath, "-fix"},
			{"rigcheck", cleanPath, "-o", filepath.Join(dir, "out.glb")},
			{"rigcheck", cleanPath, "-fix", "-o", filepath.Join(dir, "out.obj")},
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
