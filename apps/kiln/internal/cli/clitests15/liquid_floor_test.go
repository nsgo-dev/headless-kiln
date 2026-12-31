package clitests15

import (
	"encoding/json"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/navarea"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/vantage"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

// liquidLevel is a generated level with a liquid and what is known of its shape.
type liquidLevel struct {
	path     string
	material string
	// dry reports whether someone can stand at p.
	dry func(p [3]float64) bool
	// maxFloor is more than the level has of dry floor in square metres.
	maxFloor float64
	// wet and land are places seen from above in the liquid and on land.
	wet, land [2]float64
}

// lavaPit is an island 18 m in radius with four bridges over a lava ring 1.2 m below it, in a rim wall whose top is out of reach.
func lavaPit(t *testing.T, dir string) liquidLevel {
	l := liquidLevel{path: filepath.Join(dir, "lava.glb"), material: "lava", maxFloor: 1400, wet: [2]float64{16.5, 16.5}, land: [2]float64{8, 4}}
	genLevel(t, l.path, "arena", "-type", "lava-pit")
	l.dry = func(p [3]float64) bool { return p[1] > -0.5 && p[1] < 4 }
	return l
}

// shore is a tropical island in a sea whose bed it goes on as.
func shore(t *testing.T, dir string) liquidLevel {
	l := liquidLevel{path: filepath.Join(dir, "island.glb"), material: "island_ocean", wet: [2]float64{-30, -30}, land: [2]float64{0, 0}}
	genLevel(t, l.path, "island", "-type", "tropical", "-radius", "20", "-height", "8", "-islets", "0", "-resolution", "64")
	sc, _, _, err := clispatial.LoadModelFile(l.path, clicore.ModelVars{})
	if err != nil {
		t.Fatal(err)
	}
	in, err := sceneobject.NavMeshInputOf(sc)
	if err != nil {
		t.Fatal(err)
	}
	var terrain [][3][3]float64
	for i, tri := range in.Tris {
		if in.Materials[in.TriMaterial[i]].Name != "island_terrain" {
			continue
		}
		terrain = append(terrain, tri)
		if mid := (tri[0][1] + tri[1][1] + tri[2][1]) / 3; mid > -1 {
			l.maxFloor += math.Abs((tri[1][0]-tri[0][0])*(tri[2][2]-tri[0][2])-(tri[1][2]-tri[0][2])*(tri[2][0]-tri[0][0])) / 2
		}
	}
	// The waves are under 0.3 m high.
	l.dry = func(p [3]float64) bool {
		h := math.Inf(-1)
		for _, tri := range terrain {
			if y, ok := heightOn(tri, p[0], p[2]); ok {
				h = max(h, y)
			}
		}
		return h > -0.8 && math.Abs(p[1]-h) < 0.4
	}
	return l
}

// heightOn is the height of the triangle at (x, z), when it lies there.
func heightOn(t [3][3]float64, x, z float64) (float64, bool) {
	d := (t[1][2]-t[2][2])*(t[0][0]-t[2][0]) + (t[2][0]-t[1][0])*(t[0][2]-t[2][2])
	if d == 0 {
		return 0, false
	}
	a := ((t[1][2]-t[2][2])*(x-t[2][0]) + (t[2][0]-t[1][0])*(z-t[2][2])) / d
	b := ((t[2][2]-t[0][2])*(x-t[2][0]) + (t[0][0]-t[2][0])*(z-t[2][2])) / d
	c := 1 - a - b
	return a*t[0][1] + b*t[1][1] + c*t[2][1], a >= -1e-6 && b >= -1e-6 && c >= -1e-6
}

func genLevel(t *testing.T, path string, args ...string) {
	t.Helper()
	if code, _, stderr := clitest1.RunCapture(t, append(append([]string{"gen", "kit"}, args...), "-o", path)...); code != clicore.ExitOK {
		t.Fatalf("gen kit %v: exit %d: %s", args, code, stderr)
	}
}

// runLevel runs a command on a level with -json into doc and returns its liquid-no-floor diagnostics.
func runLevel(t *testing.T, doc any, args ...string) []diag.Diagnostic {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append(args, "-json")...)
	if code != clicore.ExitOK {
		t.Fatalf("%v: exit %d: %s%s", args, code, stdout, stderr)
	}
	var env struct {
		Diagnostics []diag.Diagnostic `json:"diagnostics"`
	}
	for _, v := range []any{&env, doc} {
		if err := json.Unmarshal([]byte(stdout), v); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	var out []diag.Diagnostic
	for _, d := range env.Diagnostics {
		if d.Code == diag.CodeLiquidNoFloor {
			out = append(out, d)
		}
	}
	return out
}

// TestLiquidsAreNoFloor holds every command that looks for floor to the land of a lava arena and of a shore: nothing stands, walks, jumps, looks or films on the liquid or on the bed too deep under it, and each names the liquid it left out.
func TestLiquidsAreNoFloor(t *testing.T) {
	for name, build := range map[string]func(*testing.T, string) liquidLevel{"lava-pit": lavaPit, "shore": shore} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			l := build(t, dir)
			check := func(what string, pts ...[3]float64) {
				t.Helper()
				if len(pts) == 0 {
					t.Errorf("%s: none", what)
				}
				for _, p := range pts {
					if !l.dry(p) {
						t.Errorf("%s at %.2f is on the %s or its bed", what, p, l.material)
						return
					}
				}
			}
			named := func(cmd string, ds []diag.Diagnostic) {
				t.Helper()
				if len(ds) != 1 || !strings.Contains(ds[0].Message, l.material) || ds[0].Severity != diag.Info {
					t.Errorf("%s: diagnostics %v do not name %s", cmd, ds, l.material)
				}
			}

			var sp clitexpack.SpawnsResult
			named("spawns", runLevel(t, &sp, "spawns", l.path, "-o", filepath.Join(dir, "s.glb")))
			var pts [][3]float64
			for _, m := range sp.Spawns.Markers {
				pts = append(pts, m.Position)
			}
			check("a marker", pts...)

			var pa clipose.PatrolResult
			named("patrol", runLevel(t, &pa, "patrol", l.path))
			pts = nil
			for _, w := range pa.Tactical.Waypoints {
				pts = append(pts, w.Position)
			}
			check("a waypoint", pts...)
			if n := len(pts); n < 60 {
				t.Errorf("%d waypoints, want the floor covered", n)
			}
			pts = nil
			for _, v := range pa.Tactical.VantagePoints {
				if name == "lava-pit" && v.Position[1] > 4 {
					// A guard may overlook the arena from the rim wall, which is out of reach.
					continue
				}
				pts = append(pts, v.Position)
			}
			for _, c := range pa.Tactical.CoverPoints {
				pts = append(pts, c.Position)
			}
			check("a cover or vantage point", pts...)

			var nl clipose.NavlinkResult
			named("navlink", runLevel(t, &nl, "navlink", l.path))
			for _, k := range nl.NavLinks.Links {
				if name == "lava-pit" && (k.Start[1] > 4 || k.End[1] > 4) {
					// Links also join the top of the rim wall.
					continue
				}
				check("a link", k.Start, k.End)
			}

			var vc clipose.VcamsResult
			named("vcams", runLevel(t, &vc, "vcams", l.path, "-o", filepath.Join(dir, "v.scene.yaml")))
			for _, z := range vc.Vcams.Zones {
				if z.Floor != nil && z.Floor[0] < -0.8 {
					t.Errorf("camera zone %s reaches down to %v m", z.Name, z.Floor[0])
				}
				if name == "lava-pit" && z.Floor != nil && z.Floor[0] > 4 && z.Cells > 100 {
					t.Errorf("camera zone %s covers %d cells of the rim wall's top", z.Name, z.Cells)
				}
			}
			if area := float64(vc.Vcams.Floor.Cells) / 4; area == 0 || area > l.maxFloor {
				t.Errorf("the cameras' floor is %v m^2, want at most %v", area, l.maxFloor)
			}

			var mm clipose.MinimapResult
			mask := filepath.Join(dir, "mask.png")
			named("minimap", runLevel(t, &mm, "minimap", l.path, "-o", filepath.Join(dir, "m.png"), "-walkable-mask", mask))
			if on := walkableAt(t, mask, mm, l.wet); on {
				t.Errorf("the minimap has floor at %v", l.wet)
			}
			if on := walkableAt(t, mask, mm, l.land); !on {
				t.Errorf("the minimap has no floor at %v", l.land)
			}

			sc, _, _, err := clispatial.LoadModelFile(l.path, clicore.ModelVars{})
			if err != nil {
				t.Fatal(err)
			}
			for _, kind := range []string{vantage.NavMesh, vantage.Playbounds} {
				r, err := vantage.Resolve(sc, []vantage.Source{{Kind: kind}}, vantage.Sampling{Spacing: 3, Eyes: []float64{0}})
				if err != nil {
					t.Fatal(err)
				}
				pts = nil
				for _, p := range r.Eyes {
					if name == "lava-pit" && p[1] > 4 {
						continue
					}
					pts = append(pts, p)
				}
				check("an eye of -visible-from "+kind, pts...)
			}

			// -area-map makes the liquid floor again.
			for _, args := range [][]string{{"patrol", l.path}, {"spawns", l.path, "-o", filepath.Join(dir, "s2.glb")}, {"navlink", l.path}, {"vcams", l.path, "-o", filepath.Join(dir, "v2.scene.yaml")}, {"minimap", l.path, "-o", filepath.Join(dir, "m2.png"), "-walkable-mask", mask}} {
				var doc clipose.MinimapResult
				if ds := runLevel(t, &doc, append(args, "-area-map", l.material+"=walk")...); len(ds) != 0 {
					t.Errorf("%s -area-map still leaves out %v", args[0], ds)
				}
				if args[0] == "minimap" && !walkableAt(t, mask, doc, l.wet) {
					t.Errorf("minimap -area-map has no floor at %v", l.wet)
				}
			}
			if code, _, _ := clitest1.RunCapture(t, "patrol", l.path, "-area-map", "lava"); code != clicore.ExitUsage {
				t.Errorf("patrol -area-map without an area exits %d", code)
			}
		})
	}
}

// TestNothingButLiquid has the commands that need floor say that a level of water alone has none because it is water.
func TestNothingButLiquid(t *testing.T) {
	dir := t.TempDir()
	sea := filepath.Join(dir, "sea.glb")
	if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "water", "-o", sea); code != clicore.ExitOK {
		t.Fatalf("gen mesh water: exit %d: %s", code, stderr)
	}
	for _, args := range [][]string{{"spawns", sea, "-o", filepath.Join(dir, "s.glb")}, {"vcams", sea, "-o", filepath.Join(dir, "v.scene.yaml")}} {
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code == clicore.ExitOK || !strings.Contains(stdout+stderr, "-area-map 'water=walk'") {
			t.Errorf("%s: exit %d: %s%s", args[0], code, stdout, stderr)
		}
	}
	var doc clipose.PatrolResult
	if ds := runLevel(t, &doc, "patrol", sea); len(ds) != 1 || doc.Waypoints != 0 {
		t.Errorf("patrol: %d waypoints, diagnostics %v", doc.Waypoints, ds)
	}
}

// walkableAt reports whether the walkable mask of a minimap is set at the world position at, in x and z.
func walkableAt(t *testing.T, mask string, mm clipose.MinimapResult, at [2]float64) bool {
	t.Helper()
	f, err := os.Open(mask)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	m := mm.Meta.WorldToPixel
	r, _, _, _ := img.At(int(m[0]*at[0]+m[1]*at[1]+m[2]), int(m[3]*at[0]+m[4]*at[1]+m[5])).RGBA()
	return r > 0x8000
}

// TestGeneratedLiquidsAreNamed holds the generators of water and lava to materials that say so.
func TestGeneratedLiquidsAreNamed(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	for _, c := range []struct {
		args       []string
		file, want string
	}{
		{[]string{"mesh", "water", "-o", at("water.glb")}, "water.glb", "water"},
		{[]string{"mesh", "waterbody", "-o", at("river.glb")}, "river.glb", "water"},
		{[]string{"kit", "island", "-type", "volcanic", "-o", at("volcanic.glb")}, "volcanic.glb", "water,lava"},
		{[]string{"kit", "biome", "-biome", "volcanic", "-o", at("lavaland")}, filepath.Join("lavaland", "water.glb"), "lava"},
		{[]string{"kit", "biome", "-biome", "coastal", "-o", at("coast")}, filepath.Join("coast", "water.glb"), "water"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"gen"}, c.args...)...); code != clicore.ExitOK {
			t.Fatalf("gen %v: exit %d: %s", c.args, code, stderr)
		}
		sc, _, _, err := clispatial.LoadModelFile(at(c.file), clicore.ModelVars{})
		if err != nil {
			t.Fatal(err)
		}
		in, err := sceneobject.NavMeshInputOf(sc)
		if err != nil {
			t.Fatal(err)
		}
		_, liquids := navarea.Ground(in, nil)
		var got []string
		for _, l := range liquids {
			got = append(got, l.Surface)
		}
		// A sea may be in more than one material.
		if strings.Join(slices.Compact(got), ",") != c.want {
			t.Errorf("gen %v: liquids %v, want %s", c.args, liquids, c.want)
		}
	}
}
