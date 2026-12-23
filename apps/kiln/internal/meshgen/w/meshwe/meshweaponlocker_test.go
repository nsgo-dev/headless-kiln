package meshwe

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

func TestMeshWeaponLockerAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"military", "scifi", "police"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "weaponlocker",
				"-style", style,
				"-width", "1.20",
				"-depth", "0.62",
				"-height", "2.05",
				"-open", "0.65",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh weaponlocker %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mwplkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != style {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 || doc.WeaponCount < 4 {
				t.Fatalf("expected rich multi-material weapon locker for %s, got %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v boundsMax=%v", style, doc.BoundsMin, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: gltf materials=%d, report submeshes=%d", style, len(g.Materials), doc.Submeshes)
			}

			// Verify style-specific signature materials.
			mwplkAssertHasMaterial := func(want string) {
				t.Helper()
				for _, m := range doc.Materials {
					if m == want {
						return
					}
				}
				t.Fatalf("style %s missing expected material %q in %v", style, want, doc.Materials)
			}
			switch style {
			case "military":
				mwplkAssertHasMaterial("military_olive_drab_steel")
				mwplkAssertHasMaterial("military_rack_led_strip")
			case "scifi":
				mwplkAssertHasMaterial("scifi_dark_titanium")
				mwplkAssertHasMaterial("scifi_cyan_led_strip")
				mwplkAssertHasMaterial("armored_viewport_glass")
			case "police":
				mwplkAssertHasMaterial("police_matte_navy_steel")
				mwplkAssertHasMaterial("police_vault_chrome")
				mwplkAssertHasMaterial("police_vault_led_strip")
			}
		})
	}
}

func TestMeshWeaponLockerOpenLitAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Closed doors (open=0) vs wide-open doors (open=1) must expand forward Z extent.
	_, repClosed, err := mwplkBuild(mwplkOptions{
		Style: "police", Width: 1.20, Depth: 0.62, Height: 2.05, Open: 0.0, Lit: true, Seed: 3,
	})
	if err != nil {
		t.Fatalf("mwplkBuild closed: %v", err)
	}
	_, repOpen, err := mwplkBuild(mwplkOptions{
		Style: "police", Width: 1.20, Depth: 0.62, Height: 2.05, Open: 1.0, Lit: true, Seed: 3,
	})
	if err != nil {
		t.Fatalf("mwplkBuild open: %v", err)
	}
	if repOpen.BoundsMax[2] <= repClosed.BoundsMax[2]+0.20 {
		t.Fatalf("expected open doors to extend forward in +Z: closed=%v open=%v", repClosed.BoundsMax[2], repOpen.BoundsMax[2])
	}

	// -lit=false must disable emissive on interior lights and keypad indicator.
	builtUnlit, repUnlit, err := mwplkBuild(mwplkOptions{
		Style: "scifi", Width: 1.40, Depth: 0.70, Height: 2.20, Open: 0.5, Lit: false, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mwplkBuild unlit: %v", err)
	}
	if repUnlit.Lit {
		t.Fatalf("expected report Lit=false")
	}
	for _, d := range builtUnlit.Drawables {
		for _, p := range d.Parts {
			e := p.Material.Emissive
			if e.X != 0 || e.Y != 0 || e.Z != 0 {
				t.Fatalf("unlit locker part %s should have zero emissive, got %+v", p.Material.Name, e)
			}
		}
	}

	// Custom dimensions must scale bounding height and width cleanly.
	outPath := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "weaponlocker",
		"-style", "military",
		"-width", "1.80",
		"-depth", "0.80",
		"-height", "2.50",
		"-open", "0.0",
		"-lit=false",
		"-seed", "19",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom dims exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=military") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
	_, repWide, err := mwplkBuild(mwplkOptions{
		Style: "military", Width: 1.80, Depth: 0.80, Height: 2.50, Open: 0.0, Lit: false, Seed: 19,
	})
	if err != nil {
		t.Fatalf("mwplkBuild wide: %v", err)
	}
	if repWide.BoundsMax[1] < 2.45 {
		t.Fatalf("expected custom height ~2.50m, got boundsMaxY=%v", repWide.BoundsMax[1])
	}
	if repWide.WeaponCount < 6 {
		t.Fatalf("expected wider locker to hold more rifles, got weaponCount=%d", repWide.WeaponCount)
	}
}

func TestMeshWeaponLockerDeterminismAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mwplkOptions{
		Style:  "scifi",
		Width:  1.25,
		Depth:  0.65,
		Height: 2.10,
		Open:   0.75,
		Lit:    true,
		Seed:   42,
	}
	if _, err := mwplkWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mwplkWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical deterministic GLB output")
	}

	// Validate finite positions/UVs, unit normals, valid indices, and grounding across all styles.
	for _, style := range []string{"military", "scifi", "police"} {
		built, rep, err := mwplkBuild(mwplkOptions{
			Style:  style,
			Width:  1.20,
			Depth:  0.62,
			Height: 2.05,
			Open:   0.65,
			Lit:    true,
			Seed:   11,
		})
		if err != nil {
			t.Fatalf("mwplkBuild(%s): %v", style, err)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style %s not grounded on y=0: minY=%v", style, rep.BoundsMin[1])
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				nPos := len(p.Mesh.Positions)
				if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
					t.Fatalf("style %s part %s attribute length mismatch", style, p.Material.Name)
				}
				if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("style %s part %s invalid index count %d", style, p.Material.Name, len(p.Mesh.Indices))
				}
				for _, idx := range p.Mesh.Indices {
					if int(idx) >= nPos {
						t.Fatalf("style %s part %s index %d out of range [0,%d)", style, p.Material.Name, idx, nPos)
					}
				}
				for i, v := range p.Mesh.Positions {
					if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
						math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
						math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("style %s part %s non-finite position at %d", style, p.Material.Name, i)
					}
				}
				for i, uv := range p.Mesh.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("style %s part %s non-finite UV at %d", style, p.Material.Name, i)
					}
				}
				for i, n := range p.Mesh.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("style %s part %s non-unit normal at %d (len=%v)", style, p.Material.Name, i, l)
					}
				}
			}
		}
	}
}

func TestMeshWeaponLockerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "weaponlocker"},
		{"gen", "mesh", "weaponlocker", "extra.glb", "-o", outPath},
		{"gen", "mesh", "weaponlocker", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "weaponlocker", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "weaponlocker", "-width", "5.0", "-o", outPath},
		{"gen", "mesh", "weaponlocker", "-depth", "0.1", "-o", outPath},
		{"gen", "mesh", "weaponlocker", "-depth", "3.0", "-o", outPath},
		{"gen", "mesh", "weaponlocker", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "weaponlocker", "-height", "5.0", "-o", outPath},
		{"gen", "mesh", "weaponlocker", "-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "weaponlocker", "-open", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
