package authorcore

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func mgrvCheckMeshIntegrity(t *testing.T, label string, m *render3d.Mesh) {
	t.Helper()
	n := len(m.Positions)
	if n == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
		t.Fatalf("%s: invalid vertex/index counts: verts=%d indices=%d", label, n, len(m.Indices))
	}
	if len(m.Normals) != n || len(m.UVs) != n {
		t.Fatalf("%s: attribute mismatch: pos=%d norm=%d uv=%d", label, n, len(m.Normals), len(m.UVs))
	}
	for i := 0; i < n; i++ {
		p := m.Positions[i]
		if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
			math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
			t.Fatalf("%s: non-finite position at %d: %+v", label, i, p)
		}
		no := m.Normals[i]
		l := math.Sqrt(float64(no.X*no.X + no.Y*no.Y + no.Z*no.Z))
		if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
			t.Fatalf("%s: non-unit normal at %d: %+v (len=%v)", label, i, no, l)
		}
		uv := m.UVs[i]
		if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
			math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
			t.Fatalf("%s: non-finite UV at %d: %+v", label, i, uv)
		}
	}

	// Verify signed volume > 0 (outward CCW winding).
	var vol6 float64
	for i := 0; i < len(m.Indices); i += 3 {
		i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			t.Fatalf("%s: index out of range at tri %d", label, i/3)
		}
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		cx := float64(p1.Y)*float64(p2.Z) - float64(p1.Z)*float64(p2.Y)
		cy := float64(p1.Z)*float64(p2.X) - float64(p1.X)*float64(p2.Z)
		cz := float64(p1.X)*float64(p2.Y) - float64(p1.Y)*float64(p2.X)
		vol6 += float64(p0.X)*cx + float64(p0.Y)*cy + float64(p0.Z)*cz
	}
	if vol6 <= 0 {
		t.Fatalf("%s: expected positive outward signed volume, got %v", label, vol6/6.0)
	}
}

func TestMeshGraveAllStylesAndGrounding(t *testing.T) {
	for _, style := range MeshGraveStyles() {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshGraveOptions()
			opts.Style = style
			opts.Wear = 0.0

			built, rep, err := BuildMeshGraveBuilt(opts)
			if err != nil {
				t.Fatalf("BuildMeshGraveBuilt(%s): %v", style, err)
			}
			if built == nil || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 1 {
				t.Fatalf("unexpected built structure for %s", style)
			}
			if rep.Style != style || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != 1 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at Y=0: minY=%v", style, rep.BoundsMin[1])
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 0.05 {
				t.Fatalf("%s maxY=%v, want ~%v", style, rep.BoundsMax[1], opts.Height)
			}
			mgrvCheckMeshIntegrity(t, style, &built.Drawables[0].Parts[0].Mesh)
		})
	}
}

func TestMeshGraveMoundSubmesh(t *testing.T) {
	for _, style := range MeshGraveStyles() {
		t.Run(style, func(t *testing.T) {
			baseOpts := DefaultMeshGraveOptions()
			baseOpts.Style = style
			_, repBase, err := BuildMeshGraveBuilt(baseOpts)
			if err != nil {
				t.Fatalf("base build: %v", err)
			}

			moundOpts := baseOpts
			moundOpts.Mound = true
			built, repMound, err := BuildMeshGraveBuilt(moundOpts)
			if err != nil {
				t.Fatalf("mound build: %v", err)
			}
			if repMound.Submeshes != 2 || len(built.Drawables[0].Parts) != 2 {
				t.Fatalf("%s: expected 2 submeshes with -mound, got %d", style, repMound.Submeshes)
			}
			if len(repMound.Materials) != 2 || repMound.Materials[0] != "grave_stone" || repMound.Materials[1] != "grave_mound" {
				t.Fatalf("%s: unexpected materials: %v", style, repMound.Materials)
			}
			if math.Abs(repMound.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s with mound not grounded at Y=0: minY=%v", style, repMound.BoundsMin[1])
			}
			if repMound.BoundsMax[2] <= repBase.BoundsMax[2]+0.05 {
				t.Fatalf("%s mound should extend +Z bounds: base=%v mound=%v", style, repBase.BoundsMax[2], repMound.BoundsMax[2])
			}
			mgrvCheckMeshIntegrity(t, style+"-stone", &built.Drawables[0].Parts[0].Mesh)
			mgrvCheckMeshIntegrity(t, style+"-mound", &built.Drawables[0].Parts[1].Mesh)
		})
	}
}

func TestMeshGraveTiltAndGrounding(t *testing.T) {
	baseOpts := DefaultMeshGraveOptions()
	baseOpts.Style = "headstone"
	baseOpts.Height = 1.5
	baseOpts.Wear = 0
	_, rep0, err := BuildMeshGraveBuilt(baseOpts)
	if err != nil {
		t.Fatalf("tilt=0 build: %v", err)
	}

	tiltOpts := baseOpts
	tiltOpts.Tilt = 18.0
	built, repTilt, err := BuildMeshGraveBuilt(tiltOpts)
	if err != nil {
		t.Fatalf("tilt=18 build: %v", err)
	}
	if math.Abs(repTilt.BoundsMin[1]) > 1e-5 {
		t.Fatalf("tilted monument not grounded at Y=0: minY=%v", repTilt.BoundsMin[1])
	}
	// Positive Z rotation leans upper stone toward -X past the plinth edge.
	if repTilt.BoundsMin[0] >= rep0.BoundsMin[0]-0.05 {
		t.Fatalf("expected +18 deg tilt to shift minX negative: base=%v tilted=%v", rep0.BoundsMin[0], repTilt.BoundsMin[0])
	}
	mgrvCheckMeshIntegrity(t, "headstone-tilted", &built.Drawables[0].Parts[0].Mesh)
}

func TestMeshGraveWearAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "g1.glb")
	out2 := filepath.Join(dir, "g2.glb")
	outDiffSeed := filepath.Join(dir, "g3.glb")
	outNoWear := filepath.Join(dir, "g4.glb")

	opts := DefaultMeshGraveOptions()
	opts.Style = "pointed"
	opts.Mound = true
	opts.Tilt = -10.5
	opts.Wear = 0.65
	opts.Seed = 42

	rep1, err := BuildMeshGraveGLB(out1, opts)
	if err != nil {
		t.Fatalf("BuildMeshGraveGLB 1: %v", err)
	}
	rep2, err := BuildMeshGraveGLB(out2, opts)
	if err != nil {
		t.Fatalf("BuildMeshGraveGLB 2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic byte-identical GLB output")
	}
	if rep1.Bytes != len(b1) || rep2.Bytes != len(b2) {
		t.Fatalf("report bytes mismatch: rep=%d actual=%d", rep1.Bytes, len(b1))
	}

	// Verify valid glTF/GLB round-trip via gltf.Load.
	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Materials) != 2 {
		t.Fatalf("unexpected gltf doc: meshes=%d materials=%d", len(doc.Meshes), len(doc.Materials))
	}

	// Different seed must produce different bytes.
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := BuildMeshGraveGLB(outDiffSeed, optsDiff); err != nil {
		t.Fatalf("BuildMeshGraveGLB diff seed: %v", err)
	}
	bDiff, err := os.ReadFile(outDiffSeed)
	if err != nil {
		t.Fatalf("read outDiffSeed: %v", err)
	}
	if bytes.Equal(b1, bDiff) {
		t.Fatalf("expected different seed to produce different GLB geometry")
	}

	// Zero wear must differ from high wear.
	optsClean := opts
	optsClean.Wear = 0
	if _, err := BuildMeshGraveGLB(outNoWear, optsClean); err != nil {
		t.Fatalf("BuildMeshGraveGLB clean: %v", err)
	}
	bClean, err := os.ReadFile(outNoWear)
	if err != nil {
		t.Fatalf("read outNoWear: %v", err)
	}
	if bytes.Equal(b1, bClean) {
		t.Fatalf("expected wear=0.65 to differ from wear=0")
	}
}

func TestMeshGraveValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshGraveOptions)
	}{
		{"unknown style", func(o *MeshGraveOptions) { o.Style = "pyramid" }},
		{"negative height", func(o *MeshGraveOptions) { o.Height = -1 }},
		{"tiny height", func(o *MeshGraveOptions) { o.Height = 0.01 }},
		{"huge width", func(o *MeshGraveOptions) { o.Width = 50 }},
		{"tilt too low", func(o *MeshGraveOptions) { o.Tilt = -26 }},
		{"tilt too high", func(o *MeshGraveOptions) { o.Tilt = 26 }},
		{"wear negative", func(o *MeshGraveOptions) { o.Wear = -0.1 }},
		{"wear over 1", func(o *MeshGraveOptions) { o.Wear = 1.2 }},
		{"bad stone color", func(o *MeshGraveOptions) { o.StoneColor = "gray" }},
		{"bad mound color", func(o *MeshGraveOptions) { o.MoundColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshGraveOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshGraveBuilt(opts); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}

	if _, err := BuildMeshGraveGLB("", DefaultMeshGraveOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
