package clitests2

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TestBakeNamesLeftOutLights bakes and checks a room whose light has no bake: setting, which would bake to black lightmaps: bake fails and check warns, both naming the light and the line to add, unless the environment lights the room.
func TestBakeNamesLeftOutLights(t *testing.T) {
	realtime := strings.Replace(clitest1.BakeRoomScene, "          bake: static\n", "", 1)
	find := func(ds []diag.Diagnostic) *diag.Diagnostic {
		for i := range ds {
			if ds[i].Code == diag.CodeBakeNoLight {
				return &ds[i]
			}
		}
		return nil
	}
	for _, tc := range []struct {
		name, scene string
		// bake and check are the severity each reports bake-no-light with, "" for none.
		bake, check string
		names       bool
	}{
		{"static", clitest1.BakeRoomScene, "", "", false},
		{"realtime", realtime, diag.Error, diag.Warning, true},
		{"mixed", strings.Replace(clitest1.BakeRoomScene, "bake: static", "bake: mixed", 1), "", "", false},
		{"dark environment", strings.Replace(realtime, "layers:", "environment:\n  ambientIntensity: 0\n  sky:\n    kind: color\n    color: '#000000'\nlayers:", 1), diag.Error, diag.Warning, true},
		{"ambient", strings.Replace(realtime, "layers:", "environment:\n  ambientIntensity: 0.5\nlayers:", 1), "", "", false},
		{"sky", strings.Replace(realtime, "layers:", "environment:\n  ambientIntensity: 0\n  sky:\n    kind: color\n    color: '#406080'\nlayers:", 1), "", "", false},
		{"nothing lightmapped", strings.ReplaceAll(realtime, "static: true", "static: false"), "", "", false},
		{"no intensity", strings.Replace(clitest1.BakeRoomScene, "bake: static", "bake: static\n          intensity: 0", 1), diag.Error, diag.Warning, false},
		// The black light takes part in the bake and lights nothing.
		{"black light", strings.Replace(clitest1.BakeRoomScene, "bake: static", "bake: static\n          color: '#000000'", 1), diag.Warning, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			scene := filepath.Join(dir, "room.scene.yaml")
			if err := os.WriteFile(scene, []byte(tc.scene), 0o644); err != nil {
				t.Fatal(err)
			}
			verify := func(command string, d *diag.Diagnostic, want string) {
				t.Helper()
				if want == "" {
					if d != nil {
						t.Errorf("%s reported %+v, want nothing", command, d)
					}
					return
				}
				if d == nil || d.Severity != want {
					t.Fatalf("%s reported %+v, want %s %s", command, d, want, diag.CodeBakeNoLight)
				}
				if tc.names && (d.Object != "sun" || d.Line == 0 || !strings.Contains(d.Message, `leaves out "sun"`) || !strings.Contains(d.Fix, `bake: static under light: of "sun"`)) {
					t.Errorf("%s reported %+v, want the light left out and the line to add", command, d)
				}
			}
			_, stdout, _ := clitest1.RunCapture(t, "check", scene, "-json")
			var checked cliassemble3.CheckResult
			clitest1.DecodeOne(t, stdout, &checked)
			verify("check", find(checked.Diagnostics), tc.check)

			code, stdout, stderr := clitest1.RunCapture(t, "bake", scene, "-resolution", "64", "-texels-per-unit", "4", "-samples", "4", "-no-probes", "-json")
			var baked cliassetgraph.BakeResult
			clitest1.DecodeOne(t, stdout, &baked)
			verify("bake", find(baked.Diagnostics), tc.bake)
			if failed := code != clicore.ExitOK; failed != (tc.bake == diag.Error || tc.name == "nothing lightmapped") {
				t.Errorf("bake: exit %d, stderr=%s, diagnostics %+v", code, stderr, baked.Diagnostics)
			}
			if _, err := os.Stat(filepath.Join(dir, "room.lightmaps.yaml")); tc.bake == diag.Error && err == nil {
				t.Error("a failed bake wrote a sidecar")
			}
		})
	}
}

// TestBakeReportsBrokenObjectFirst bakes a room nothing lights but whose block cannot be built: the block might have been its light, so bake reports the block rather than the missing light.
func TestBakeReportsBrokenObjectFirst(t *testing.T) {
	scene := filepath.Join(t.TempDir(), "room.scene.yaml")
	doc := strings.Replace(clitest1.BakeRoomScene, "          bake: static\n", "", 1)
	doc = strings.Replace(doc, "mesh: box\n", "mesh: box\n        material: missing.material.yaml\n", 1)
	if err := os.WriteFile(scene, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ := clitest1.RunCapture(t, "bake", scene, "-no-probes", "-json")
	var baked cliassetgraph.BakeResult
	clitest1.DecodeOne(t, stdout, &baked)
	if code == clicore.ExitOK || len(baked.Diagnostics) != 1 || baked.Diagnostics[0].Code != diag.CodeBakeFailed || !strings.Contains(baked.Diagnostics[0].Message, "missing.material.yaml") {
		t.Errorf("exit %d, diagnostics %+v, want %s for the missing material", code, baked.Diagnostics, diag.CodeBakeFailed)
	}
}
