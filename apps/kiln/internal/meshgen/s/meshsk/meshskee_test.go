package meshsk

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshSkeeAllPresetsAndValidity(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name      string
		wantLanes int
		wantTheme string
	}{
		{"classic", 1, "boardwalk"},
		{"neon", 1, "neon"},
		{"vintage", 1, "vintage"},
		{"double", 2, "boardwalk"},
		{"compact", 1, "boardwalk"},
		{"carnival", 1, "carnival"},
	}

	var classicWidth, doubleWidth float64
	var classicLen, compactLen float64

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "skee",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshskee %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mskeResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Lanes != tc.wantLanes || doc.Theme != tc.wantTheme {
				t.Fatalf("preset=%s lanes=%d theme=%s, want %s/%d/%s", doc.Preset, doc.Lanes, doc.Theme, tc.name, tc.wantLanes, tc.wantTheme)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 7 {
				t.Fatalf("unexpected counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: minY=%v", tc.name, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 1.8 {
				t.Fatalf("preset %s unexpectedly short: maxY=%v", tc.name, doc.BoundsMax[1])
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != 7 {
				t.Fatalf("preset %s: expected 7 materials in GLB, got %d", tc.name, len(g.Materials))
			}

			// Verify mesh validity via direct builder inspection.
			built, _, err := mskeBuild(mskeOptions{
				Preset:  tc.name,
				Scale:   1.0,
				Length:  0,
				Balls:   5,
				Cage:    true,
				Tickets: true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mskeBuild(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("preset %s part %s attribute count mismatch", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("preset %s part %s has non-finite position", tc.name, p.Material.Name)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset %s part %s index %d out of range [0,%d)", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}

			w := doc.BoundsMax[0] - doc.BoundsMin[0]
			switch tc.name {
			case "classic":
				classicWidth = w
				classicLen = doc.Length
			case "double":
				doubleWidth = w
			case "compact":
				compactLen = doc.Length
			}
		})
	}

	if doubleWidth <= classicWidth*1.5 {
		t.Fatalf("expected double width (%.3f) to exceed 1.5x classic width (%.3f)", doubleWidth, classicWidth)
	}
	if compactLen >= classicLen {
		t.Fatalf("expected compact length (%.3f) < classic length (%.3f)", compactLen, classicLen)
	}
}

func TestMeshSkeeFlagsAndThemes(t *testing.T) {
	dir := t.TempDir()

	// Plain text output with custom flags and theme override.
	outPlain := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "skee",
		"-preset", "classic",
		"-theme", "neon",
		"-scale", "1.5",
		"-length", "3.6",
		"-balls", "9",
		"-cage=true",
		"-tickets=true",
		"-seed", "7",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshskee custom exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "theme=neon") || !strings.Contains(stdout.String(), "balls=9") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Verify all themes are accepted.
	for _, th := range []string{"boardwalk", "neon", "vintage", "carnival"} {
		_, rep, err := mskeBuild(mskeOptions{
			Preset:  "classic",
			Scale:   1.0,
			Balls:   5,
			Cage:    true,
			Tickets: true,
			Theme:   th,
			Seed:    1,
		})
		if err != nil || rep.Theme != th {
			t.Fatalf("theme %s failed: rep=%+v err=%v", th, rep, err)
		}
	}

	// Balls=0 omits the skee_balls submesh.
	_, repFull, err := mskeBuild(mskeOptions{Preset: "classic", Scale: 1.0, Balls: 5, Cage: true, Tickets: true, Seed: 1})
	if err != nil {
		t.Fatalf("full build: %v", err)
	}
	_, repNoBalls, err := mskeBuild(mskeOptions{Preset: "classic", Scale: 1.0, Balls: 0, Cage: true, Tickets: true, Seed: 1})
	if err != nil {
		t.Fatalf("no-balls build: %v", err)
	}
	if repNoBalls.Submeshes != 6 {
		t.Fatalf("expected 6 submeshes with balls=0, got %d", repNoBalls.Submeshes)
	}

	// Cage=false reduces geometry.
	_, repNoCage, err := mskeBuild(mskeOptions{Preset: "classic", Scale: 1.0, Balls: 5, Cage: false, Tickets: true, Seed: 1})
	if err != nil {
		t.Fatalf("no-cage build: %v", err)
	}
	if repNoCage.Triangles >= repFull.Triangles {
		t.Fatalf("expected cage=false tris (%d) < full tris (%d)", repNoCage.Triangles, repFull.Triangles)
	}

	// Tickets=false reduces geometry.
	_, repNoTickets, err := mskeBuild(mskeOptions{Preset: "classic", Scale: 1.0, Balls: 5, Cage: true, Tickets: false, Seed: 1})
	if err != nil {
		t.Fatalf("no-tickets build: %v", err)
	}
	if repNoTickets.Triangles >= repFull.Triangles {
		t.Fatalf("expected tickets=false tris (%d) < full tris (%d)", repNoTickets.Triangles, repFull.Triangles)
	}

	// Scale=2.0 doubles bounds.
	_, repScaled, err := mskeBuild(mskeOptions{Preset: "classic", Scale: 2.0, Balls: 5, Cage: true, Tickets: true, Seed: 1})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-repFull.BoundsMax[1]*2.0) > 1e-2 {
		t.Fatalf("expected scaled maxY %.4f == 2 * %.4f", repScaled.BoundsMax[1], repFull.BoundsMax[1])
	}
}

func TestMeshSkeeDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mskeOptions{
		Preset:  "carnival",
		Scale:   1.0,
		Length:  3.2,
		Balls:   8,
		Cage:    true,
		Tickets: true,
		Theme:   "carnival",
		Seed:    12345,
	}
	if _, err := mskeWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mskeWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 99999
	if _, err := mskeWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("identical seed produced non-identical GLB outputs")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds unexpectedly produced identical GLB outputs")
	}
}

func TestMeshSkeeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "skee"},
		{"gen", "mesh", "skee", "extra.glb", "-out", outPath},
		{"gen", "mesh", "skee", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "skee", "-theme", "unknown", "-out", outPath},
		{"gen", "mesh", "skee", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "skee", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "skee", "-scale", "25", "-out", outPath},
		{"gen", "mesh", "skee", "-length", "0.5", "-out", outPath},
		{"gen", "mesh", "skee", "-length", "10.0", "-out", outPath},
		{"gen", "mesh", "skee", "-balls", "-1", "-out", outPath},
		{"gen", "mesh", "skee", "-balls", "10", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
