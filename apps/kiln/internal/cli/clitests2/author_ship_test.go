package clitests2

import (
	"context"
	"fmt"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
)

// TestLibraryBuildsWhatShips checks that the library builds a sculpt as kiln sculpt writes it, with the shipped .glb's triangles (the file's triangles budget), materials and baked textures, and that a library budget check of the sculpt and of an assembly holding it finds what kiln check -budget finds on the shipped files.
func TestLibraryBuildsWhatShips(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	sculpt := write("blob.sculpt.yaml", "version: 1\nresolution: 48\ntriangles: 1500\naoDarken: 0.5\nprimitives:\n  - {shape: sphere, radius: 0.3, color: '#a05030'}\n  - {shape: capsule, a: [0, 0.2, 0], b: [0, 0.5, 0], radius: 0.08, color: '#3050a0'}\n")
	buckle, err := filepath.Abs("../../examples/goblin/cad/earrings.cad.yaml")
	if err != nil {
		t.Fatal(err)
	}
	assembly := write("blob.assembly.yaml", "version: 1\nparts:\n  - {id: body, sculpt: blob.sculpt.yaml}\n  - {id: ring, cad: '"+filepath.ToSlash(buckle)+"', pos: [0.35, 0, 0]}\n")
	budget, err := authorglb.BudgetPreset("mobile")
	if err != nil {
		t.Fatal(err)
	}
	budget.MaxTriangles = 1000

	shipped, _, _, err := cliassemble2.LoadModelGLB(sculpt, clicore.ModelVars{NoCache: true})
	if err != nil || shipped == nil {
		t.Fatalf("building the shipped .glb: %v", err)
	}
	built, err := authorglb.Build(context.Background(), sculpt, authorbuild.BuildOptions{})
	if err != nil {
		t.Fatalf("library build: %v", err)
	}
	want, got := sceneprop.MeasureAsset(shipped), sceneprop.MeasureAsset(built.Scene)
	if got.Triangles != want.Triangles || got.Materials != want.Materials || len(got.Textures) != len(want.Textures) || len(want.Textures) == 0 {
		t.Errorf("library build has %d triangles, %d materials and %d textures, the shipped .glb %d, %d and %d", got.Triangles, got.Materials, len(got.Textures), want.Triangles, want.Materials, len(want.Textures))
	}

	for _, path := range []string{sculpt, assembly} {
		code, stdout, stderr := clitest1.RunCapture(t, "check", path, "-budget", "mobile", "-max-tris", "1000", "-no-cache", "-json")
		if code != clicore.ExitOK && code != clicore.ExitFailed {
			t.Fatalf("%s: kiln check: exit %d, stderr=%s", path, code, stderr)
		}
		var cr cliassemble3.CheckResult
		clitest1.DecodeOne(t, stdout, &cr)
		res, err := authorglb.Check(context.Background(), path, authorglb.CheckOptions{Budget: budget})
		if err != nil {
			t.Fatalf("%s: library check: %v", path, err)
		}
		if w, g := budgetFindings(cr.Diagnostics), budgetFindings(res.Diagnostics); !slices.Equal(g, w) || len(w) == 0 {
			t.Errorf("%s: library budget findings\n%v\nkiln check -budget\n%v", filepath.Base(path), g, w)
		}
	}
}

// budgetFindings lists the findings of a budget check in ds, each as its code and message.
func budgetFindings(ds []diag.Diagnostic) []string {
	var out []string
	for _, d := range ds {
		switch d.Code {
		case diag.CodeBudgetExceeded, diag.CodeAssetMissingUV, diag.CodeAssetNotGrounded, diag.CodeAssetNotWatertight, diag.CodeTexelDensitySpread, diag.CodePBRAlbedoRange, diag.CodePBRMetallicRange, diag.CodePBRDuplicateEmissive:
			out = append(out, fmt.Sprintf("%s: %s", d.Code, d.Message))
		}
	}
	slices.Sort(out)
	return out
}
