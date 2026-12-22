package meshpo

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

func TestMeshPodiumAllPresets(t *testing.T) {
	presets := []struct {
		name         string
		wantFinish   string
		wantTrophy   bool
		wantBackdrop bool
		wantMics     int
		minSubmeshes int
	}{
		{"olympic", "classic", true, false, 0, 5},
		{"motorsport", "racing", true, true, 0, 7},
		{"lectern", "wood", false, false, 2, 5},
		{"esports", "esports", true, false, 0, 5},
		{"award", "classic", true, true, 0, 8},
		{"marble", "marble", true, false, 0, 5},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "podium",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshpodium %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mpdmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Finish != tc.wantFinish ||
				doc.Trophy != tc.wantTrophy || doc.Backdrop != tc.wantBackdrop ||
				doc.Mics != tc.wantMics {
				t.Fatalf("unexpected resolved options: got %+v", doc.mpdmReport)
			}
			if doc.Submeshes < tc.minSubmeshes || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected mesh stats: submeshes=%d verts=%d tris=%d", doc.Submeshes, doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded on y=0, got boundsMin=%v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.5 {
				t.Fatalf("expected positive height, got boundsMax=%v", doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("glb material count %d != report submeshes %d", len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshPodiumFlagsAndMeshValidity(t *testing.T) {
	// Verify mesh validity (finite positions, unit normals, valid indices) across presets.
	for _, preset := range []string{"olympic", "motorsport", "lectern", "esports", "award", "marble"} {
		built, rep, err := mpdmBuildScene(mpdmOptions{
			preset:   preset,
			scale:    1.25,
			trophy:   true,
			backdrop: true,
			mics:     3,
			finish:   mpdmDefaultFinishForPreset(preset),
			seed:     7,
		})
		if err != nil {
			t.Fatalf("build %s: %v", preset, err)
		}
		if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
			t.Fatalf("build %s: unexpected drawables/parts", preset)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("build %s: not grounded on y=0: %v", preset, rep.BoundsMin)
		}
		for _, part := range built.Drawables[0].Parts {
			m := part.Mesh
			if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
				t.Fatalf("%s part %s: attribute length mismatch", preset, part.Material.Name)
			}
			if len(m.Indices)%3 != 0 || len(m.Indices) == 0 {
				t.Fatalf("%s part %s: invalid index count %d", preset, part.Material.Name, len(m.Indices))
			}
			for i, p := range m.Positions {
				if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
					math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
					t.Fatalf("%s part %s: non-finite pos at %d", preset, part.Material.Name, i)
				}
			}
			for i, n := range m.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("%s part %s: non-unit normal at %d (len=%f)", preset, part.Material.Name, i, l)
				}
			}
			vCount := uint32(len(m.Positions))
			for i, idx := range m.Indices {
				if idx >= vCount {
					t.Fatalf("%s part %s: index %d out of range (%d) at %d", preset, part.Material.Name, idx, vCount, i)
				}
			}
		}
	}

	// Verify -trophy, -backdrop, -mics, -scale, and -finish actually affect output.
	_, baseRep, err := mpdmBuildScene(mpdmOptions{
		preset: "olympic", scale: 1.0, trophy: false, backdrop: false, mics: 0, finish: "classic", seed: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, withTrophy, err := mpdmBuildScene(mpdmOptions{
		preset: "olympic", scale: 1.0, trophy: true, backdrop: false, mics: 0, finish: "classic", seed: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if withTrophy.Triangles <= baseRep.Triangles {
		t.Fatalf("expected trophy to add triangles: %d <= %d", withTrophy.Triangles, baseRep.Triangles)
	}
	_, withBackdrop, err := mpdmBuildScene(mpdmOptions{
		preset: "olympic", scale: 1.0, trophy: false, backdrop: true, mics: 0, finish: "classic", seed: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if withBackdrop.Triangles <= baseRep.Triangles || withBackdrop.BoundsMax[1] <= baseRep.BoundsMax[1] {
		t.Fatalf("expected backdrop to increase triangles and height")
	}
	_, withMics, err := mpdmBuildScene(mpdmOptions{
		preset: "olympic", scale: 1.0, trophy: false, backdrop: false, mics: 2, finish: "classic", seed: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if withMics.Triangles <= baseRep.Triangles {
		t.Fatalf("expected mics to add triangles")
	}
	_, scaledRep, err := mpdmBuildScene(mpdmOptions{
		preset: "olympic", scale: 2.0, trophy: false, backdrop: false, mics: 0, finish: "classic", seed: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(scaledRep.BoundsMax[1]-baseRep.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected 2x scale height: got %v, want %v", scaledRep.BoundsMax[1], baseRep.BoundsMax[1]*2.0)
	}

	// Verify all finish options via CLI plain-text run.
	dir := t.TempDir()
	for _, fin := range []string{"classic", "racing", "wood", "esports", "marble"} {
		outPath := filepath.Join(dir, "fin_"+fin+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "podium",
			"-preset", "olympic",
			"-finish", fin,
			"-scale", "1.1",
			"-trophy=true",
			"-backdrop=true",
			"-mics", "1",
			"-out", outPath,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("finish %s failed: exit %d stderr=%s", fin, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "finish="+fin) {
			t.Fatalf("expected finish=%s in stdout, got %q", fin, stdout.String())
		}
	}
}

func TestMeshPodiumDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	args := func(out string) []string {
		return []string{
			"gen", "mesh", "podium",
			"-preset", "award",
			"-finish", "marble",
			"-scale", "1.15",
			"-trophy=true",
			"-backdrop=true",
			"-mics", "2",
			"-seed", "99",
			"-out", out,
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run(args(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run A exit %d: %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(args(outB), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run B exit %d: %s", code, stderr.String())
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatal(err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output is not deterministic: lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}
}

func TestMeshPodiumUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "podium"},
		{"gen", "mesh", "podium", "extra.glb", "-out", outPath},
		{"gen", "mesh", "podium", "-preset", "invalid", "-out", outPath},
		{"gen", "mesh", "podium", "-finish", "invalid", "-out", outPath},
		{"gen", "mesh", "podium", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "podium", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "podium", "-mics", "-1", "-out", outPath},
		{"gen", "mesh", "podium", "-mics", "4", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
