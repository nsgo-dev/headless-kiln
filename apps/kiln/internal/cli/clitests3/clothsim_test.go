package clitests3

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeClothTestBoxGLB(t *testing.T, path string) {
	t.Helper()
	hx, hy, hz := float32(0.3), float32(0.3), float32(0.3)
	cy := float32(0.3)
	verts := []math3d.Vec3{
		{X: -hx, Y: cy - hy, Z: -hz},
		{X: hx, Y: cy - hy, Z: -hz},
		{X: hx, Y: cy + hy, Z: -hz},
		{X: -hx, Y: cy + hy, Z: -hz},
		{X: -hx, Y: cy - hy, Z: hz},
		{X: hx, Y: cy - hy, Z: hz},
		{X: hx, Y: cy + hy, Z: hz},
		{X: -hx, Y: cy + hy, Z: hz},
	}
	indices := []uint32{
		4, 5, 6, 4, 6, 7,
		1, 0, 3, 1, 3, 2,
		7, 6, 2, 7, 2, 3,
		0, 1, 5, 0, 5, 4,
		5, 1, 2, 5, 2, 6,
		0, 4, 7, 0, 7, 3,
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("table")
	if err := root.AddChild(node); err != nil {
		t.Fatalf("add box child: %v", err)
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"table": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "table",
			Parts: []scenemodel.Part{{
				Mesh:       render3d.Mesh{Positions: verts, Indices: indices},
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}, Roughness: 0.8},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB box: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write box glb: %v", err)
	}
}

func TestClothSimCLIStaticDrapeAndCollide(t *testing.T) {
	dir := t.TempDir()
	boxPath := filepath.Join(dir, "table.glb")
	outPath := filepath.Join(dir, "draped.glb")
	writeClothTestBoxGLB(t, boxPath)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"clothsim",
		"-preset", "drape",
		"-size", "1.6,1.6",
		"-resolution", "12,12",
		"-collide", boxPath,
		"-floor-y", "0",
		"-thickness", "0.015",
		"-frames", "30",
		"-color", "#d8cfc2",
		"-o", outPath,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("clothsim drape exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clirestored.ClothSimResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Bytes == 0 || doc.Stats == nil {
		t.Fatalf("unexpected clothsim result: %+v", doc)
	}
	if doc.Stats.CollideTriangles != 12 || doc.Stats.CollisionHits == 0 {
		t.Fatalf("expected obstacle collision hits, got stats=%+v", doc.Stats)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("missing output glb: %v", err)
	}
}

func TestClothSimCLIAnimatedFlagAndVATPipeline(t *testing.T) {
	dir := t.TempDir()
	animPath := filepath.Join(dir, "flag_anim.glb")
	vatDir := filepath.Join(dir, "vat_out")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"clothsim",
		"-preset", "flag",
		"-resolution", "8,6",
		"-wind", "5,0,0.3",
		"-turbulence", "0.4",
		"-seed", "7",
		"-animate",
		"-loop",
		"-frames", "10",
		"-fps", "24",
		"-o", animPath,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("clothsim animate exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clirestored.ClothSimResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if !doc.OK || !doc.Stats.Animated || !doc.Stats.Loop || doc.Stats.MorphTargets != 10 {
		t.Fatalf("unexpected animated clothsim result: %+v", doc)
	}

	// Pipe the animated cloth GLB straight into kiln vat.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"vat",
		animPath,
		"-out-dir", vatDir,
		"-fps", "24",
		"-delta",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln vat on clothsim glb exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	for _, f := range []string{"pos.png", "norm.png", "mesh.glb", "vat.json"} {
		if _, err := os.Stat(filepath.Join(vatDir, f)); err != nil {
			t.Fatalf("expected VAT output %s: %v", f, err)
		}
	}
}

func TestClothSimCLIInputMeshAndUsageErrors(t *testing.T) {
	dir := t.TempDir()
	basePath := filepath.Join(dir, "base.glb")
	simPath := filepath.Join(dir, "sim.glb")

	// Generate a base cloth mesh first.
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"clothsim", "-preset", "banner", "-resolution", "6,6", "-frames", "1", "-gravity", "0", "-o", basePath}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("base clothsim exit %d: %s", code, stderr.String())
	}

	// Simulate the imported mesh with top-corners pin.
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"clothsim", basePath, "-pin", "top-corners", "-wind", "0,0,2", "-frames", "10", "-o", simPath, "-json"}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("input clothsim exit %d: %s", code, stderr.String())
	}
	var doc clirestored.ClothSimResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode input json: %v", err)
	}
	if !doc.OK || doc.Stats.PinnedParticles != 2 {
		t.Fatalf("unexpected input mesh result: %+v", doc)
	}

	// Usage error cases.
	for _, args := range [][]string{
		{"clothsim"},
		{"clothsim", "-o", filepath.Join(dir, "out.obj")},
		{"clothsim", "-loop", "-o", filepath.Join(dir, "out.glb")},
		{"clothsim", basePath, "-preset", "flag", "-o", filepath.Join(dir, "out.glb")},
		{"clothsim", "-resolution", "bad", "-o", filepath.Join(dir, "out.glb")},
		{"clothsim", "-wind", "1,2", "-o", filepath.Join(dir, "out.glb")},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d)", args, code, clicore.ExitUsage)
		}
	}
}

// TestClothSimCLIReportsStretch checks that cloth stretched by too few substeps is reported, and that the default is not (#3589).
func TestClothSimCLIReportsStretch(t *testing.T) {
	dir := t.TempDir()
	box := filepath.Join(dir, "table.glb")
	writeClothTestBoxGLB(t, box)
	run := func(extra ...string) (clirestored.ClothSimResult, bool) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		args := append([]string{"clothsim", "-preset", "drape", "-resolution", "90,90", "-frames", "30", "-collide", box, "-o", filepath.Join(dir, "cloth.glb"), "-json"}, extra...)
		if code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("clothsim %v exit %d: %s", extra, code, stderr.String())
		}
		var doc clirestored.ClothSimResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		warned := false
		for _, d := range doc.Diagnostics {
			warned = warned || d.Code == diag.CodeClothStretched
		}
		return doc, warned
	}
	if doc, warned := run(); warned || doc.Stats.MeanStretch > 0.02 {
		t.Errorf("the default substeps stretch the cloth %.1f%%, warned %v", 100*doc.Stats.MeanStretch, warned)
	}
	if doc, warned := run("-substeps", "1"); !warned || doc.Stats.MeanStretch < 0.05 {
		t.Errorf("one substep stretches the cloth %.1f%%, warned %v", 100*doc.Stats.MeanStretch, warned)
	}
	if doc, warned := run("-substeps", "1", "-stiffness", "0.2"); warned {
		t.Errorf("cloth asked to be stretchy warned at %.1f%%", 100*doc.Stats.MeanStretch)
	}
}
