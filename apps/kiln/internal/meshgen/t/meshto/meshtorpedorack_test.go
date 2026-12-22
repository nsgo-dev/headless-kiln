package meshto

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshTorpedoRackAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name           string
		wantMaterial   string
		minSubmeshes   int
		minHeightBound float64
	}{
		{name: "wwii", wantMaterial: "naval-steel", minSubmeshes: 7, minHeightBound: 2.2},
		{name: "modern", wantMaterial: "stealth-grey", minSubmeshes: 7, minHeightBound: 2.3},
		{name: "scifi", wantMaterial: "titanium-holo", minSubmeshes: 6, minHeightBound: 2.5},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "torpedorack",
				"-style", tc.name,
				"-tiers", "2",
				"-slots", "2",
				"-torpedoes", "4",
				"-loading", "stowed",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshtorpedorack %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mtrprResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Material != tc.wantMaterial ||
				doc.Tiers != 2 || doc.Slots != 2 || doc.Capacity != 4 || doc.Torpedoes != 4 ||
				doc.Loading != "stowed" || !doc.Hoist || !doc.Clamps || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeightBound {
				t.Fatalf("%s height too small: boundsMax=%v (want >= %v)", tc.name, doc.BoundsMax, tc.minHeightBound)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mtrprBuild(mtrprOptions{
				Style:     tc.name,
				Tiers:     2,
				Slots:     2,
				Torpedoes: 4,
				Loading:   "stowed",
				Hoist:     true,
				Clamps:    true,
				Material:  "auto",
				Seed:      42,
			})
			if err != nil {
				t.Fatalf("mtrprBuild %s: %v", tc.name, err)
			}
			mtrprAssertValidMesh(t, tc.name, built)
		})
	}

	// Verify plain-text stdout formatting as well.
	plainOut := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "torpedorack", "-style", "modern", "-out", plainOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run failed: exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), plainOut) || !strings.Contains(stdout.String(), "style=modern") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func mtrprAssertValidMesh(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 {
				t.Fatalf("%s part %q has 0 vertices", label, p.Material.Name)
			}
			if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
				t.Fatalf("%s part %q attribute mismatch: pos=%d norm=%d uv=%d",
					label, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
			}
			if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %q invalid index count %d", label, p.Material.Name, len(p.Mesh.Indices))
			}
			for i, v := range p.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
					math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
					math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("%s part %q non-finite pos[%d]=%v", label, p.Material.Name, i, v)
				}
			}
			for i, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("%s part %q non-unit normal[%d] len=%v", label, p.Material.Name, i, l)
				}
			}
			for i, uv := range p.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
					math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %q non-finite uv[%d]=%v", label, p.Material.Name, i, uv)
				}
			}
			for i, idx := range p.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("%s part %q index[%d]=%d out of range [0,%d)", label, p.Material.Name, i, idx, nVerts)
				}
			}
		}
	}
}

func TestMeshTorpedoRackConfigurationsAndLoadingStates(t *testing.T) {
	// Torpedo count increases triangle count monotonically across all styles.
	for _, style := range []string{"wwii", "modern", "scifi"} {
		_, rep0, err := mtrprBuild(mtrprOptions{Style: style, Tiers: 2, Slots: 2, Torpedoes: 0, Hoist: true, Clamps: true, Seed: 7})
		if err != nil {
			t.Fatalf("%s torpedoes=0: %v", style, err)
		}
		_, rep2, err := mtrprBuild(mtrprOptions{Style: style, Tiers: 2, Slots: 2, Torpedoes: 2, Hoist: true, Clamps: true, Seed: 7})
		if err != nil {
			t.Fatalf("%s torpedoes=2: %v", style, err)
		}
		_, rep4, err := mtrprBuild(mtrprOptions{Style: style, Tiers: 2, Slots: 2, Torpedoes: 4, Hoist: true, Clamps: true, Seed: 7})
		if err != nil {
			t.Fatalf("%s torpedoes=4: %v", style, err)
		}
		if !(rep0.Triangles < rep2.Triangles && rep2.Triangles < rep4.Triangles) {
			t.Fatalf("%s expected tris(0)<tris(2)<tris(4), got %d, %d, %d", style, rep0.Triangles, rep2.Triangles, rep4.Triangles)
		}

		// Loading state "ready" extends forward Z bound compared to "stowed".
		_, repStowed, err := mtrprBuild(mtrprOptions{Style: style, Tiers: 2, Slots: 2, Torpedoes: 3, Loading: "stowed", Hoist: true, Clamps: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s stowed: %v", style, err)
		}
		builtLoading, repLoading, err := mtrprBuild(mtrprOptions{Style: style, Tiers: 2, Slots: 2, Torpedoes: 3, Loading: "loading", Hoist: true, Clamps: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s loading: %v", style, err)
		}
		mtrprAssertValidMesh(t, style+"-loading", builtLoading)
		if math.Abs(repLoading.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s loading not grounded: %v", style, repLoading.BoundsMin)
		}

		builtReady, repReady, err := mtrprBuild(mtrprOptions{Style: style, Tiers: 2, Slots: 2, Torpedoes: 3, Loading: "ready", Hoist: true, Clamps: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s ready: %v", style, err)
		}
		mtrprAssertValidMesh(t, style+"-ready", builtReady)
		if repReady.BoundsMax[2] <= repStowed.BoundsMax[2]+0.5 {
			t.Fatalf("%s ready maxZ (%v) should exceed stowed maxZ (%v)", style, repReady.BoundsMax[2], repStowed.BoundsMax[2])
		}
	}

	// Disabling hoist and clamps reduces triangle count.
	_, fullRep, err := mtrprBuild(mtrprOptions{Style: "wwii", Tiers: 2, Slots: 2, Torpedoes: 4, Hoist: true, Clamps: true, Seed: 1})
	if err != nil {
		t.Fatalf("full wwii: %v", err)
	}
	_, noHoistRep, err := mtrprBuild(mtrprOptions{Style: "wwii", Tiers: 2, Slots: 2, Torpedoes: 4, Hoist: false, Clamps: true, Seed: 1})
	if err != nil {
		t.Fatalf("no hoist wwii: %v", err)
	}
	_, noClampsRep, err := mtrprBuild(mtrprOptions{Style: "wwii", Tiers: 2, Slots: 2, Torpedoes: 4, Hoist: true, Clamps: false, Seed: 1})
	if err != nil {
		t.Fatalf("no clamps wwii: %v", err)
	}
	if noHoistRep.Triangles >= fullRep.Triangles || noHoistRep.BoundsMax[1] >= fullRep.BoundsMax[1] {
		t.Fatalf("expected disabling hoist to reduce tris and height: full=(%d, %v) noHoist=(%d, %v)",
			fullRep.Triangles, fullRep.BoundsMax[1], noHoistRep.Triangles, noHoistRep.BoundsMax[1])
	}
	if noClampsRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected disabling clamps to reduce tris: full=%d noClamps=%d", fullRep.Triangles, noClampsRep.Triangles)
	}

	// All material presets build cleanly.
	for _, mat := range []string{"auto", "naval-steel", "olive-drab", "weathered-iron", "stealth-grey", "titanium-holo"} {
		built, _, err := mtrprBuild(mtrprOptions{Style: "modern", Tiers: 1, Slots: 2, Torpedoes: 2, Material: mat, Hoist: true, Clamps: true, Seed: 5})
		if err != nil {
			t.Fatalf("material %s: %v", mat, err)
		}
		mtrprAssertValidMesh(t, "mat-"+mat, built)
	}
}

func TestMeshTorpedoRackDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mtrprOptions{
		Style:     "scifi",
		Tiers:     3,
		Slots:     2,
		Torpedoes: 5,
		Loading:   "loading",
		Hoist:     true,
		Clamps:    true,
		Material:  "titanium-holo",
		Seed:      1337,
	}
	if _, err := mtrprWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mtrprWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected byte-identical deterministic GLB output (lenA=%d lenB=%d)", len(rawA), len(rawB))
	}
}

func TestMeshTorpedoRackCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "missing_output",
			args: []string{"gen", "mesh", "torpedorack"},
			want: "-out",
		},
		{
			name: "invalid_style",
			args: []string{"gen", "mesh", "torpedorack", "-out", outPath, "-style", "steampunk"},
			want: "-style",
		},
		{
			name: "tiers_out_of_range",
			args: []string{"gen", "mesh", "torpedorack", "-out", outPath, "-tiers", "5"},
			want: "-tiers",
		},
		{
			name: "slots_out_of_range",
			args: []string{"gen", "mesh", "torpedorack", "-out", outPath, "-slots", "0"},
			want: "-slots",
		},
		{
			name: "torpedoes_exceed_capacity",
			args: []string{"gen", "mesh", "torpedorack", "-out", outPath, "-tiers", "2", "-slots", "2", "-torpedoes", "5"},
			want: "-torpedoes",
		},
		{
			name: "invalid_loading",
			args: []string{"gen", "mesh", "torpedorack", "-out", outPath, "-loading", "fired"},
			want: "-loading",
		},
		{
			name: "invalid_material",
			args: []string{"gen", "mesh", "torpedorack", "-out", outPath, "-material", "wood"},
			want: "-material",
		},
		{
			name: "negative_width",
			args: []string{"gen", "mesh", "torpedorack", "-out", outPath, "-width", "-1"},
			want: "-width",
		},
		{
			name: "extra_positional",
			args: []string{"gen", "mesh", "torpedorack", "-out", outPath, "extra"},
			want: "positional",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("%s: stderr=%q does not contain %q", tc.name, stderr.String(), tc.want)
			}
		})
	}
}
