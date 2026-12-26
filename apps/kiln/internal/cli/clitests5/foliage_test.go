package clitests5

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestFoliageCLIRoundTripPivotAndSphericalNormals(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "bush.glb")
	outPath := filepath.Join(dir, "bush-wind.glb")

	// Build a mesh with a root stem (y=0..1) and two disconnected leaf cards at +X and -X.
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			// Root stem triangle (y=0..1)
			{X: 0, Y: 0, Z: 0},
			{X: 0.1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
			// Leaf card 1 (+X, y=1..2)
			{X: 0.8, Y: 1.0, Z: 0.0},
			{X: 0.8, Y: 1.0, Z: 0.4},
			{X: 1.2, Y: 2.0, Z: 0.4},
			{X: 1.2, Y: 2.0, Z: 0.0},
			// Leaf card 2 (-X, y=1..2)
			{X: -0.8, Y: 1.0, Z: 0.0},
			{X: -0.8, Y: 1.0, Z: -0.4},
			{X: -1.2, Y: 2.0, Z: -0.4},
			{X: -1.2, Y: 2.0, Z: 0.0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1},
			{X: 0, Y: -1, Z: 0}, {X: 0, Y: -1, Z: 0}, {X: 0, Y: -1, Z: 0}, {X: 0, Y: -1, Z: 0},
			{X: 0, Y: -1, Z: 0}, {X: 0, Y: -1, Z: 0}, {X: 0, Y: -1, Z: 0}, {X: 0, Y: -1, Z: 0},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0.5, Y: 1},
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
		},
		Indices: []uint32{
			0, 1, 2,
			3, 4, 5, 3, 5, 6,
			7, 8, 9, 7, 9, 10,
		},
	}
	clitest3.WriteTestGLB(t, inPath, "bush", mesh, nil)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"foliage", inPath,
		"-bake-pivot",
		"-spherical-normals",
		"-normal-blend", "1.0",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln foliage exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var res climatops.FoliageResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal foliage json: %v\n%s", err, stdout.String())
	}
	if !res.OK || res.Command != "foliage" {
		t.Fatalf("unexpected foliage result: %+v", res)
	}
	if res.TotalVertices != 11 || res.IslandCount != 3 {
		t.Fatalf("vertices/islands = (%d, %d), want (11, 3)", res.TotalVertices, res.IslandCount)
	}
	if !res.BakedPivot || res.PivotMode != "xz" || !res.SphericalNormals || res.NormalBlend != 1.0 {
		t.Fatalf("unexpected bake flags in report: %+v", res)
	}

	// Reload the exported GLB and verify COLOR_0, TEXCOORD_1, and spherical NORMAL survived round-trip.
	reloaded, ds, err := climesh.LoadMeshInput(outPath)
	if err != nil || (len(ds) > 0 && reloaded == nil) {
		t.Fatalf("reload foliage glb: %v", err)
	}
	part := reloaded.Built.Drawables[0].Parts[0]
	n := len(part.Mesh.Positions)
	if len(part.VertexColors) != n || n == 0 {
		t.Fatalf("reloaded COLOR_0 len = %d, positions = %d", len(part.VertexColors), n)
	}
	if len(part.Mesh.UV2s) != n {
		t.Fatalf("reloaded TEXCOORD_1 (UV2s) len = %d, want %d", len(part.Mesh.UV2s), n)
	}
	if len(part.Mesh.Normals) != n {
		t.Fatalf("reloaded NORMAL len = %d, want %d", len(part.Mesh.Normals), n)
	}

	findIdx := func(target math3d.Vec3) int {
		for i, p := range part.Mesh.Positions {
			if p.Sub(target).Len() < 1e-4 {
				return i
			}
		}
		t.Fatalf("vertex at %v not found in reloaded mesh", target)
		return -1
	}

	rootIdx := findIdx(math3d.Vec3{X: 0, Y: 0, Z: 0})
	topPlusX := findIdx(math3d.Vec3{X: 1.2, Y: 2.0, Z: 0.0})
	topMinusX := findIdx(math3d.Vec3{X: -1.2, Y: 2.0, Z: 0.0})

	// Root pinned to R=0; canopy top R~1.
	if part.VertexColors[rootIdx].X > 1e-4 {
		t.Errorf("reloaded root R = %v, want 0", part.VertexColors[rootIdx].X)
	}
	if math.Abs(float64(part.VertexColors[topPlusX].X)-1.0) > 1e-2 {
		t.Errorf("reloaded top R = %v, want 1", part.VertexColors[topPlusX].X)
	}

	// Distinct phase B across the two leaf islands.
	if math.Abs(float64(part.VertexColors[topPlusX].Z-part.VertexColors[topMinusX].Z)) < 1e-3 {
		t.Errorf("expected distinct B phases for +X and -X islands, got %v and %v",
			part.VertexColors[topPlusX].Z, part.VertexColors[topMinusX].Z)
	}

	// Distinct TEXCOORD_1 pivot X for +X vs -X leaf cards.
	if part.Mesh.UV2s[topPlusX].X <= 0.7 || part.Mesh.UV2s[topMinusX].X >= 0.3 {
		t.Errorf("reloaded TEXCOORD_1 X: +X=%v -X=%v, want >0.7 and <0.3",
			part.Mesh.UV2s[topPlusX].X, part.Mesh.UV2s[topMinusX].X)
	}

	// Spherical normal at (+1.2, 2.0, 0.0) should point +X and +Y (outward from canopy center (0, 1, 0)).
	nPlusX := part.Mesh.Normals[topPlusX]
	if nPlusX.X <= 0.5 || nPlusX.Y <= 0.4 {
		t.Errorf("reloaded spherical normal at +X top = %v, want +X and +Y outward", nPlusX)
	}
}

func TestFoliageCLITextOutputAndTreeIntegration(t *testing.T) {
	dir := t.TempDir()
	treePath := filepath.Join(dir, "oak.glb")
	outPath := filepath.Join(dir, "oak-foliage.glb")

	// Generate a procedural tree with `kiln gen mesh tree`, then run `kiln foliage` on it in text mode.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"gen", "mesh", "tree", "-style", "bush", "-seed", "1", "-o", treePath}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln gen mesh tree exit=%d stderr=%s", code, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"foliage", treePath, "-bake-pivot", "-spherical-normals", "-o", outPath}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln foliage exit=%d stderr=%s", code, stderr.String())
	}
	text := stdout.String()
	for _, want := range []string{"vertices", "islands", "R(sway)", "G(bend)", "B(phase)", "A(flutter)"} {
		if !strings.Contains(text, want) {
			t.Errorf("text output missing %q:\n%s", want, text)
		}
	}
}

func TestFoliageCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "dummy.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"no args", []string{"foliage"}},
		{"bad sway-power", []string{"foliage", inPath, "-sway-power", "-1"}},
		{"bad normal-blend", []string{"foliage", inPath, "-normal-blend", "1.5"}},
		{"bad pivot-mode", []string{"foliage", inPath, "-pivot-mode", "invalid"}},
		{"bad output ext", []string{"foliage", inPath, "-o", filepath.Join(dir, "out.txt")}},
		{"pivot painter with bake-pivot", []string{"foliage", inPath, "-pivot-painter", "-bake-pivot"}},
		{"pivot painter to obj", []string{"foliage", inPath, "-pivot-painter", "-o", filepath.Join(dir, "out.obj")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
			if code != clicore.ExitUsage {
				t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", tc.args, code, clicore.ExitUsage, stderr.String())
			}
		})
	}
}

func TestFoliageCLIPivotPainterTextures(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sapling.glb")
	outPath := filepath.Join(dir, "sapling-pp.glb")

	// A trunk quad standing on the ground and one leaf quad standing on its top edge.
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -0.1, Y: 0, Z: 0}, {X: 0.1, Y: 0, Z: 0}, {X: 0.1, Y: 2, Z: 0}, {X: -0.1, Y: 2, Z: 0},
			{X: 0, Y: 2, Z: -0.05}, {X: 0, Y: 2, Z: 0.05}, {X: 0, Y: 2.5, Z: 0.05}, {X: 0, Y: 2.5, Z: -0.05},
		},
		UVs:     make([]math3d.Vec2, 8),
		Indices: []uint32{0, 1, 2, 0, 2, 3, 4, 5, 6, 4, 6, 7},
	}
	clitest3.WriteTestGLB(t, inPath, "sapling", mesh, nil)

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"foliage", inPath, "-pivot-painter", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln foliage exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var res climatops.FoliageResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal foliage json: %v\n%s", err, stdout.String())
	}
	pp := res.PivotPainter
	if pp == nil || len(pp.Elements) != 2 || pp.Elements[1].Parent != 0 || pp.Elements[1].Depth != 1 {
		t.Fatalf("pivot painter report = %+v, want a trunk and one leaf parented to it", pp)
	}
	if len(res.PivotTextures) != 2 {
		t.Fatalf("pivot textures = %v, want two", res.PivotTextures)
	}
	for _, path := range res.PivotTextures {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		img, err := mediaexr.DecodeEXR(f)
		f.Close()
		if err != nil || img.Width != pp.Width || img.Height != pp.Height {
			t.Fatalf("decode %s: %v (%+v)", path, err, img)
		}
	}

	reloaded, _, err := climesh.LoadMeshInput(outPath)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	part := reloaded.Built.Drawables[0].Parts[0]
	if len(part.Mesh.UV2s) != len(part.Mesh.Positions) {
		t.Fatalf("reloaded TEXCOORD_1 len = %d, want %d", len(part.Mesh.UV2s), len(part.Mesh.Positions))
	}
	for i, p := range part.Mesh.Positions {
		want := 0
		if p.Y > 2.0001 || (p.Y > 1.9999 && p.X == 0) {
			want = 1
		}
		if got := authorsolidify.PivotPainterIndex(part.Mesh.UV2s[i], pp.Width, pp.Height); got != want {
			t.Errorf("vertex %v decodes to element %d, want %d", p, got, want)
		}
	}

	// Without the flag the output carries no pivot painter data.
	stdout.Reset()
	if code := cliassetgraph.Run([]string{"foliage", inPath, "-o", filepath.Join(dir, "plain.glb"), "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("plain foliage exit=%d", code)
	}
	if strings.Contains(stdout.String(), "pivotPainter") || strings.Contains(stdout.String(), "pivotTextures") {
		t.Errorf("default foliage output mentions pivot painter: %s", stdout.String())
	}
}
