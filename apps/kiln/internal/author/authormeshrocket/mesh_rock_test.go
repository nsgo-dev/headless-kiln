package authormeshrocket

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func mrckTestSignedVolume(pos []math3d.Vec3, idx []uint32) float64 {
	var vol6 float64
	for i := 0; i+2 < len(idx); i += 3 {
		a := pos[idx[i]]
		b := pos[idx[i+1]]
		c := pos[idx[i+2]]
		ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
		bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
		cx, cy, cz := float64(c.X), float64(c.Y), float64(c.Z)
		crossX := by*cz - bz*cy
		crossY := bz*cx - bx*cz
		crossZ := bx*cy - by*cx
		vol6 += ax*crossX + ay*crossY + az*crossZ
	}
	return vol6 / 6.0
}

func TestMeshRockAllStylesAndRoundTrip(t *testing.T) {
	styles := []string{"boulder", "cliff", "crystal", "stalagmite", "lowpoly"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshRockOptions()
			opts.Style = style
			opts.Detail = 2

			built, rep, err := BuildMeshRock(opts)
			if err != nil {
				t.Fatalf("BuildMeshRock(%s): %v", style, err)
			}
			if rep.Style != style || rep.Radius != opts.Radius || rep.Detail != opts.Detail || rep.Seed != opts.Seed {
				t.Fatalf("unexpected report header: %+v", rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty mesh for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-6 {
				t.Fatalf("%s not grounded at Y=0: BoundsMin[1]=%g", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0.1 {
				t.Fatalf("%s has unexpectedly small height: BoundsMax[1]=%g", style, rep.BoundsMax[1])
			}

			wantFlat := style == "lowpoly" || style == "crystal"
			if rep.FlatShade != wantFlat {
				t.Fatalf("%s: FlatShade=%v, want %v", style, rep.FlatShade, wantFlat)
			}

			part := built.Drawables[0].Parts[0]
			vol := mrckTestSignedVolume(part.Mesh.Positions, part.Mesh.Indices)
			if vol <= 0 {
				t.Fatalf("%s: expected positive signed volume, got %g", style, vol)
			}

			// Verify unit-length normals and finite UVs in [0, 1].
			if len(part.Mesh.Normals) != len(part.Mesh.Positions) {
				t.Fatalf("%s: normals len %d != positions len %d", style, len(part.Mesh.Normals), len(part.Mesh.Positions))
			}
			for i, n := range part.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-4 {
					t.Fatalf("%s: vert %d normal not unit length: (%g,%g,%g) len=%g", style, i, n.X, n.Y, n.Z, l)
				}
			}
			for i, uv := range part.Mesh.UVs {
				if uv.X < -1e-5 || uv.X > 1+1e-5 || uv.Y < -1e-5 || uv.Y > 1+1e-5 {
					t.Fatalf("%s: vert %d UV out of [0,1]: (%g,%g)", style, i, uv.X, uv.Y)
				}
			}

			// Round-trip through WriteMeshRockGLB and gltf.Load.
			outPath := filepath.Join(dir, style+".glb")
			wRep, err := WriteMeshRockGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshRockGLB(%s): %v", style, err)
			}
			if wRep.Output != outPath {
				t.Fatalf("expected output %q, got %q", outPath, wRep.Output)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Meshes) != 1 || len(g.Meshes[0].Primitives) != 1 {
				t.Fatalf("%s: unexpected glTF mesh structure", style)
			}
			prim := g.Meshes[0].Primitives[0]
			if _, ok := prim.Attributes["POSITION"]; !ok {
				t.Fatalf("%s: missing POSITION", style)
			}
			if _, ok := prim.Attributes["NORMAL"]; !ok {
				t.Fatalf("%s: missing NORMAL", style)
			}
			if _, ok := prim.Attributes["TEXCOORD_0"]; !ok {
				t.Fatalf("%s: missing TEXCOORD_0", style)
			}
			if _, ok := prim.Attributes["COLOR_0"]; ok {
				t.Fatalf("%s: unexpected COLOR_0 when Moss=0", style)
			}
		})
	}
}

func TestMeshRockDetailLevels(t *testing.T) {
	wantTris := map[int]int{
		1: 80,
		2: 320,
		3: 1280,
		4: 5120,
	}
	prevTris := 0
	for detail := 1; detail <= 4; detail++ {
		opts := DefaultMeshRockOptions()
		opts.Style = "boulder"
		opts.Detail = detail
		_, rep, err := BuildMeshRock(opts)
		if err != nil {
			t.Fatalf("detail %d: %v", detail, err)
		}
		if rep.Triangles != wantTris[detail] {
			t.Fatalf("detail %d: got %d tris, want %d", detail, rep.Triangles, wantTris[detail])
		}
		if rep.Triangles <= prevTris {
			t.Fatalf("detail %d did not increase triangles: %d <= %d", detail, rep.Triangles, prevTris)
		}
		prevTris = rep.Triangles
	}

	// Crystal style also increases triangle count with Detail.
	opts1 := DefaultMeshRockOptions()
	opts1.Style = "crystal"
	opts1.Detail = 1
	_, r1, err := BuildMeshRock(opts1)
	if err != nil {
		t.Fatalf("crystal detail 1: %v", err)
	}
	opts2 := opts1
	opts2.Detail = 3
	_, r2, err := BuildMeshRock(opts2)
	if err != nil {
		t.Fatalf("crystal detail 3: %v", err)
	}
	if r2.Triangles <= r1.Triangles {
		t.Fatalf("crystal detail 3 (%d tris) should exceed detail 1 (%d tris)", r2.Triangles, r1.Triangles)
	}
}

func TestMeshRockFlatShadeOverride(t *testing.T) {
	// Boulder with FlatShade=true -> unwelded vertices == 3 * Triangles.
	opts := DefaultMeshRockOptions()
	opts.Style = "boulder"
	opts.Detail = 2
	opts.FlatShade = true
	opts.FlatShadeSet = true
	_, repFlat, err := BuildMeshRock(opts)
	if err != nil {
		t.Fatalf("boulder flat: %v", err)
	}
	if !repFlat.FlatShade || repFlat.Vertices != repFlat.Triangles*3 {
		t.Fatalf("expected flat unwelded boulder, got %+v", repFlat)
	}

	// Lowpoly with FlatShade=false explicitly set -> smooth shared vertices < 3 * Triangles.
	optsSmooth := DefaultMeshRockOptions()
	optsSmooth.Style = "lowpoly"
	optsSmooth.Detail = 2
	optsSmooth.FlatShade = false
	optsSmooth.FlatShadeSet = true
	_, repSmooth, err := BuildMeshRock(optsSmooth)
	if err != nil {
		t.Fatalf("lowpoly smooth: %v", err)
	}
	if repSmooth.FlatShade || repSmooth.Vertices >= repSmooth.Triangles*3 {
		t.Fatalf("expected smooth welded lowpoly, got %+v", repSmooth)
	}
}

func TestMeshRockMossVertexColors(t *testing.T) {
	opts := DefaultMeshRockOptions()
	opts.Style = "boulder"
	opts.Detail = 3
	opts.Moss = 0.8

	built, _, err := BuildMeshRock(opts)
	if err != nil {
		t.Fatalf("BuildMeshRock(moss): %v", err)
	}
	part := built.Drawables[0].Parts[0]
	if len(part.VertexColors) != len(part.Mesh.Positions) {
		t.Fatalf("expected %d vertex colors, got %d", len(part.Mesh.Positions), len(part.VertexColors))
	}

	var topGreenSum, botGreenSum float64
	var topCount, botCount int
	for i, n := range part.Mesh.Normals {
		c := part.VertexColors[i]
		// Greenness dominance: G - R (moss #4a6b3a has strong positive G-R, rock #7a7670 has negative G-R).
		greenDom := float64(c.Y - c.X)
		if n.Y > 0.7 {
			topGreenSum += greenDom
			topCount++
		} else if n.Y < -0.5 {
			botGreenSum += greenDom
			botCount++
		}
	}
	if topCount == 0 || botCount == 0 {
		t.Fatalf("insufficient top (%d) or bottom (%d) vertices", topCount, botCount)
	}
	topMean := topGreenSum / float64(topCount)
	botMean := botGreenSum / float64(botCount)
	if topMean <= botMean+0.02 {
		t.Fatalf("expected top vertices to be greener than bottom vertices: top(G-R)=%g, bottom(G-R)=%g", topMean, botMean)
	}

	// Verify COLOR_0 is written to GLB.
	outPath := filepath.Join(t.TempDir(), "mossy.glb")
	if _, err := WriteMeshRockGLB(outPath, opts); err != nil {
		t.Fatalf("WriteMeshRockGLB(moss): %v", err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read mossy.glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load(mossy.glb): %v", err)
	}
	if _, ok := g.Meshes[0].Primitives[0].Attributes["COLOR_0"]; !ok {
		t.Fatalf("expected COLOR_0 attribute in mossy GLB")
	}
}

func TestMeshRockSeedDistinctAndDeterministic(t *testing.T) {
	dir := t.TempDir()
	opts1 := DefaultMeshRockOptions()
	opts1.Style = "cliff"
	opts1.Detail = 2
	opts1.Seed = 42

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshRockGLB(p1, opts1); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := WriteMeshRockGLB(p2, opts1); err != nil {
		t.Fatalf("write b: %v", err)
	}
	b1, _ := os.ReadFile(p1)
	b2, _ := os.ReadFile(p2)
	if !bytes.Equal(b1, b2) {
		t.Fatalf("identical options produced different GLB bytes")
	}

	// Different seed produces distinct silhouette.
	opts2 := opts1
	opts2.Seed = 99
	built1, _, err := BuildMeshRock(opts1)
	if err != nil {
		t.Fatalf("seed 42: %v", err)
	}
	built2, _, err := BuildMeshRock(opts2)
	if err != nil {
		t.Fatalf("seed 99: %v", err)
	}
	pos1 := built1.Drawables[0].Parts[0].Mesh.Positions
	pos2 := built2.Drawables[0].Parts[0].Mesh.Positions
	var maxDiff float64
	for i := range pos1 {
		dx := float64(pos1[i].X - pos2[i].X)
		dy := float64(pos1[i].Y - pos2[i].Y)
		dz := float64(pos1[i].Z - pos2[i].Z)
		d := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if d > maxDiff {
			maxDiff = d
		}
	}
	if maxDiff < 0.05 {
		t.Fatalf("different seeds produced nearly identical silhouettes (maxDiff=%g)", maxDiff)
	}
}

func TestMeshRockInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshRockOptions)
	}{
		{"bad style", func(o *MeshRockOptions) { o.Style = "pebble" }},
		{"zero radius", func(o *MeshRockOptions) { o.Radius = 0 }},
		{"neg radius", func(o *MeshRockOptions) { o.Radius = -1 }},
		{"nan radius", func(o *MeshRockOptions) { o.Radius = math.NaN() }},
		{"zero scaleY", func(o *MeshRockOptions) { o.ScaleY = 0 }},
		{"low detail", func(o *MeshRockOptions) { o.Detail = 0 }},
		{"high detail", func(o *MeshRockOptions) { o.Detail = 6 }},
		{"neg roughness", func(o *MeshRockOptions) { o.Roughness = -0.1 }},
		{"high roughness", func(o *MeshRockOptions) { o.Roughness = 1.5 }},
		{"neg moss", func(o *MeshRockOptions) { o.Moss = -0.1 }},
		{"high moss", func(o *MeshRockOptions) { o.Moss = 1.2 }},
		{"bad color", func(o *MeshRockOptions) { o.Color = "grey" }},
		{"bad moss color", func(o *MeshRockOptions) { o.MossColor = "#12345" }},
		{"neg count", func(o *MeshRockOptions) { o.Count = -1 }},
		{"high count", func(o *MeshRockOptions) { o.Count = 30 }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshRockOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshRock(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshRockGLB("", DefaultMeshRockOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
