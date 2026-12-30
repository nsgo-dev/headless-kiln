package clitests2

import (
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

// TestPublicCheckMatchesCLIOnExamples verifies that pkg/kiln.Check reports the
// exact same diagnostics as `kiln check` across all repository examples.
func TestPublicCheckMatchesCLIOnExamples(t *testing.T) {
	ex := func(parts ...string) string {
		return filepath.Join(append([]string{"..", "..", "examples"}, parts...)...)
	}

	cases := []struct {
		name string
		path string
		opts kiln.CheckOptions
		args []string
	}{
		{
			name: "pelican_scene",
			path: ex("pelican", "pelican.scene.yaml"),
			args: []string{"check", ex("pelican", "pelican.scene.yaml"), "-json"},
		},
		{
			name: "pelican_scene_anim",
			path: ex("pelican", "pelican.scene.yaml"),
			opts: kiln.CheckOptions{Anim: ex("pelican", "pelican.cutscene.yaml"), Loop: true},
			args: []string{"check", ex("pelican", "pelican.scene.yaml"), "-anim", ex("pelican", "pelican.cutscene.yaml"), "-loop", "-json"},
		},
		{
			name: "hop_2d_scene",
			path: ex("hop", "hop.scene.yaml"),
			args: []string{"check", ex("hop", "hop.scene.yaml"), "-json"},
		},
		{
			name: "hop_2d_scene_anim",
			path: ex("hop", "hop.scene.yaml"),
			opts: kiln.CheckOptions{Anim: ex("hop", "hop.cutscene.yaml")},
			args: []string{"check", ex("hop", "hop.scene.yaml"), "-anim", ex("hop", "hop.cutscene.yaml"), "-json"},
		},
		{
			name: "deathwing_scene",
			path: ex("deathwing", "deathwing.scene.yaml"),
			args: []string{"check", ex("deathwing", "deathwing.scene.yaml"), "-json"},
		},
		{
			name: "goblin_scene",
			path: ex("goblin", "goblin.scene.yaml"),
			args: []string{"check", ex("goblin", "goblin.scene.yaml"), "-json"},
		},
		{
			name: "goblin_cad_belt_buckle",
			path: ex("goblin", "cad", "belt_buckle.cad.yaml"),
			args: []string{"check", ex("goblin", "cad", "belt_buckle.cad.yaml"), "-json"},
		},
		{
			name: "goblin_cad_earrings",
			path: ex("goblin", "cad", "earrings.cad.yaml"),
			args: []string{"check", ex("goblin", "cad", "earrings.cad.yaml"), "-json"},
		},
		{
			name: "goblin_cad_goggles",
			path: ex("goblin", "cad", "goggles.cad.yaml"),
			args: []string{"check", ex("goblin", "cad", "goggles.cad.yaml"), "-json"},
		},
		{
			name: "goblin_cad_vest_clasps",
			path: ex("goblin", "cad", "vest_clasps.cad.yaml"),
			args: []string{"check", ex("goblin", "cad", "vest_clasps.cad.yaml"), "-json"},
		},
		{
			name: "hard_surface_sculpt",
			path: ex("sculpt", "hard-surface.sculpt.yaml"),
			args: []string{"check", ex("sculpt", "hard-surface.sculpt.yaml"), "-json"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, stdout, stderr := clitest1.RunCapture(t, tc.args...)
			var cliDoc cliassemble3.CheckResult
			clitest1.DecodeOne(t, stdout, &cliDoc)
			if cliDoc.Error != "" {
				t.Fatalf("kiln %v reported error %q (stderr=%s)", tc.args, cliDoc.Error, stderr)
			}

			res, err := kiln.Check(context.Background(), tc.path, tc.opts)
			if err != nil {
				t.Fatalf("kiln.Check(%s): %v", tc.path, err)
			}
			if len(res.Dependencies) == 0 {
				t.Errorf("kiln.Check(%s) returned empty Dependencies", tc.path)
			}

			got := make([]diag.Diagnostic, len(res.Diagnostics))
			for i, d := range res.Diagnostics {
				var sug *diag.Suggest
				if d.Suggest != nil {
					sug = &diag.Suggest{Object: d.Suggest.Object, PosDelta: d.Suggest.PosDelta}
				}
				got[i] = diag.Diagnostic{
					Severity: d.Severity,
					Code:     d.Code,
					Stage:    d.Stage,
					File:     d.File,
					Line:     d.Line,
					Column:   d.Column,
					Field:    d.Field,
					Object:   d.Object,
					Frames:   d.Frames,
					Message:  d.Message,
					Fix:      d.Fix,
					Suggest:  sug,
				}
			}
			want := cliDoc.Diagnostics
			if want == nil {
				want = []diag.Diagnostic{}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("kiln.Check diagnostics != kiln check:\n got (%d): %+v\nwant (%d): %+v", len(got), got, len(want), want)
			}
		})
	}
}

// TestPublicSpecAndSchemaMatchCLI verifies pkg/kiln.Spec, Specs, Formats, and
// Schema match `kiln spec -full` and `kiln schema` byte for byte.
func TestPublicSpecAndSchemaMatchCLI(t *testing.T) {
	if !slices.Equal(kiln.Formats(), clibakemaps.FormatNames) {
		t.Fatalf("kiln.Formats() = %v, want %v", kiln.Formats(), clibakemaps.FormatNames)
	}
	code, idxOut, stderr := clitest1.RunCapture(t, "spec", "-full")
	if code != clicore.ExitOK {
		t.Fatalf("kiln spec: exit %d %s", code, stderr)
	}
	gotIdx, err := kiln.Spec("")
	if err != nil {
		t.Fatalf("kiln.Spec(\"\"): %v", err)
	}
	if gotIdx != idxOut {
		t.Errorf("kiln.Spec(\"\") differs from `kiln spec -full`")
	}

	allSpecs, err := kiln.Specs()
	if err != nil {
		t.Fatalf("kiln.Specs(): %v", err)
	}
	for _, f := range kiln.Formats() {
		code, specOut, stderr := clitest1.RunCapture(t, "spec", f, "-full")
		if code != clicore.ExitOK {
			t.Fatalf("kiln spec %s: exit %d %s", f, code, stderr)
		}
		gotSpec, err := kiln.Spec(f)
		if err != nil {
			t.Fatalf("kiln.Spec(%s): %v", f, err)
		}
		if gotSpec != specOut {
			t.Errorf("kiln.Spec(%s) differs from `kiln spec %s -full`", f, f)
		}
		if allSpecs[f] != specOut {
			t.Errorf("kiln.Specs()[%s] differs from `kiln spec %s -full`", f, f)
		}

		code, schemaOut, stderr := clitest1.RunCapture(t, "schema", f)
		if code != clicore.ExitOK {
			t.Fatalf("kiln schema %s: exit %d %s", f, code, stderr)
		}
		gotSchema, err := kiln.Schema(f)
		if err != nil {
			t.Fatalf("kiln.Schema(%s): %v", f, err)
		}
		if string(gotSchema) != schemaOut {
			t.Errorf("kiln.Schema(%s) differs from `kiln schema %s`", f, f)
		}
	}
}
