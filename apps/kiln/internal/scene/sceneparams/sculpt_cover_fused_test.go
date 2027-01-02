package sceneparams

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

const coverBird = `version: 1
smoothness: .02
groups: [{name: down, surface: separate}]
primitives:
- {name: body, shape: ellipsoid, pos: [0, .3, 0], radii: [.2, .22, .35]}
- {name: shoulder, shape: ellipsoid, pos: [.06, .34, .16], radii: [.17, .19, .18], k: .06}
- {name: neck, shape: capsule, a: [0, .45, .2], b: [0, .8, .3], radius: .05, k: .05}
- {name: feathers, group: down, shape: panel, thickness: .006, cover: {on: body, form: feather, size: .05, along: z}}
`

// TestSculptCoverFused checks that a cover lies on the surface its body's parts make together: it runs on over a shoulder that swells out of the body without a step, climbs the fillet of the neck and leaves the neck bare, and no plate is inside the body.
func TestSculptCoverFused(t *testing.T) {
	f := compileSculptYAML(t, coverBird)
	checkPlatesTouch(t, f)
	side := scenesculpt.Unit3([3]float64{.9, .3, .3})
	var to, dirs [][3]float64
	for k := range 4000 {
		// A spiral over the sphere, of which the part round the shoulder counts.
		y := 1 - (2*float64(k)+1)/4000
		sin, cos := math.Sincos(float64(k) * math.Pi * (3 - math.Sqrt(5)))
		r := math.Sqrt(1 - y*y)
		d := [3]float64{r * cos, y, r * sin}
		if d[0]*side[0]+d[1]*side[1]+d[2]*side[2] > .76 {
			to, dirs = append(to, [3]float64{.1, .34, .12}), append(dirs, d)
		}
	}
	if bare, all := uncovered(f, to, dirs); bare > all/100 {
		t.Errorf("%d of %d rays see the shoulder between the feathers", bare, all)
	}
	if over := f.CoverPlans[3][0].Over; len(over) != 1 || over[0] != 1 {
		t.Errorf("the cover runs on over %v, want the shoulder alone", over)
	}
	list, body := plates(f)
	near := 0
	for _, i := range list {
		cp := &f.Prims[i]
		p := scenesculpt.PlateFace(cp)
		if d := body(p); d < -.002 {
			t.Errorf("%s has the middle of its outer side %.4f m inside the body", f.Paths[i], -d)
		}
		if d := scenesculpt.EvalPrim(&f.Prims[2], p[0], p[1], p[2]); d < .03 {
			near++
		}
		if p[1] > .62 {
			t.Errorf("%s lies on the neck", f.Paths[i])
		}
	}
	if near == 0 {
		t.Error("no feather meets the neck")
	}
	if ds := sceneclothedit2.SculptNoteDiagnostics("s", []byte(coverBird), f); len(ds) > 0 {
		t.Errorf("warnings %v", ds)
	}
}

// TestSculptCoverSwell checks which parts a cover takes for its body: none that has a colour of its own, hardly blends or is steep.
func TestSculptCoverSwell(t *testing.T) {
	for _, c := range []struct {
		name, old, new string
		over           int
	}{
		{"as written", "", "", 1},
		{"its own colour", "radii: [.17, .19, .18], k: .06", "radii: [.17, .19, .18], k: .06, color: '#d8c8a0'", 0},
		{"a crease", "radii: [.17, .19, .18], k: .06", "radii: [.17, .19, .18], k: .004", 0},
		{"a knob", "pos: [.06, .34, .16], radii: [.17, .19, .18], k: .06", "pos: [.18, .34, .16], radii: [.05, .05, .05], k: .06", 0},
		{"a surface of its own", "radii: [.17, .19, .18], k: .06", "radii: [.17, .19, .18], k: .06, group: down", 0},
	} {
		f := compileSculptYAML(t, strings.Replace(coverBird, c.old, c.new, 1))
		if over := f.CoverPlans[3][0].Over; len(over) != c.over {
			t.Errorf("%s: the cover runs on over %v, want %d parts", c.name, over, c.over)
		}
	}
}

// TestSculptCoverHidden checks the warning for plates buried by parts that come after them, and for a cover most of whose plates its body's neighbours take.
func TestSculptCoverHidden(t *testing.T) {
	const late = "- {name: saddle, shape: ellipsoid, pos: [0, .42, 0], radii: [.2, .2, .2], k: .02}\n"
	src := coverBird + late
	d := noteOf(t, compileSculptYAML(t, src), src, diag.CodeSculptCoverHidden)
	if d.Severity != diag.Warning || d.Line != 8 || !strings.Contains(d.Message, "buried in saddle") || !strings.Contains(d.Fix, "move the cover below") {
		t.Errorf("a part after the cover: %v", d)
	}
	lines := strings.SplitAfter(coverBird, "\n")
	src = strings.Join(lines[:len(lines)-2], "") + "- {name: cloak, shape: ellipsoid, pos: [0, .36, .05], radii: [.25, .26, .36]}\n" + lines[len(lines)-2]
	d = noteOf(t, compileSculptYAML(t, src), src, diag.CodeSculptCoverHidden)
	if d.Line != 9 || !strings.Contains(d.Message, "would lie inside cloak") || !strings.Contains(d.Fix, "one group with body") {
		t.Errorf("a part over the body: %v", d)
	}
}

// TestSculptCoverPieceResolution checks that a cover's plates, shells of their own, are sampled by their own thickness whatever their group's resolution, which its other members keep.
func TestSculptCoverPieceResolution(t *testing.T) {
	for _, set := range []string{"32", "200"} {
		src := strings.Replace(coverBird, "surface: separate}", "surface: separate, shells: member, resolution: "+set+"}", 1)
		src += "- {name: quill, group: down, shape: capsule, a: [.4, .1, 0], b: [.4, .7, 0], radius: .004}\n"
		f := compileSculptYAML(t, src)
		for k := range f.Shells {
			sh := &f.Shells[k]
			res := sh.Field.Res
			if !f.Prims[sh.Member].Plate {
				if strconv.Itoa(res) != set {
					t.Errorf("%s is sampled at %d, want its group's %s", sh.Path, res, set)
				}
				continue
			}
			if res < 48 || res > 110 {
				t.Errorf("%s is sampled at %d", sh.Path, res)
			}
			if thin := scenesculpt.PrimThickness(&f.Prims[sh.Member]); thin < 2.4*sh.Field.Voxel() {
				t.Errorf("%s is %.1f voxels thick at %d", sh.Path, thin/sh.Field.Voxel(), res)
			}
		}
	}
}

const layerRock = `version: 1
resolution: 64
groups: [{name: moss, surface: separate}, {name: caps, surface: separate}]
primitives:
- {name: rock, shape: ellipsoid, pos: [0, .2, 0], radii: [.5, .3, .6]}
- {name: step, shape: box, pos: [.3, .1, .5], size: [.5, .4, .4], round: .02}
- {name: moss, group: moss, shape: layer, pos: [0, .4, 0], radii: [.42, .25, .5], thickness: .03}
- {name: stems, group: caps, shape: capsule, a: [0, -.05, 0], b: [0, .08, 0], radius: .012, repeat: {at: [[0, .9, 0], [.2, .3, .2], [-.3, .1, -.2], [.1, .6, -.3, 1.4]], on: moss}}
- {name: tops, group: caps, shape: ellipsoid, pos: [0, .09, 0], radii: [.03, .02, .03], repeat: {at: [[0, .9, 0], [.2, .3, .2], [-.3, .1, -.2], [.1, .6, -.3, 1.4]], on: moss}}
`

// TestSculptLayer checks that a layer lies on the surface its body makes, whole although only one part is named, follows a turned and scaled copy, and refuses what it cannot be.
func TestSculptLayer(t *testing.T) {
	f := compileSculptYAML(t, layerRock)
	moss := &f.Prims[2]
	if moss.MirrorAxis != "" || moss.Lay.Thickness() != .03 {
		t.Fatalf("the layer is %+v", moss)
	}
	if fringe := &f.Prims[3]; fringe.Op != "paint" || fringe.Group != -1 || fringe.Mat != moss.Mat {
		t.Errorf("the layer's edge on the rock is %+v, want a paint of its material", fringe)
	}
	rock := &f.Prims[0]
	for _, x := range []float64{-.1, 0, .12} {
		// Down from above, the layer starts a little over the rock.
		y := 1.0
		for scenesculpt.EvalPrim(moss, x, y, .05) > 0 && y > 0 {
			y -= .0005
		}
		if d := scenesculpt.EvalPrim(rock, x, y, .05); d < .008 || d > .05 {
			t.Errorf("the layer's top at %g is %.4f m over the rock, want about .03", x, d)
		}
	}
	for _, c := range []struct{ old, new, want string }{
		{"radii: [.42, .25, .5]", "radii: [0, .25, .5]", "ellipsoid"},
		{"pos: [0, .4, 0]", "pos: [0, 3, 0]", "does not reach"},
		{"thickness: .03", "thickness: .03, op: paint, color: '#ffffff'", "lies over a body"},
		{"thickness: .03", "thickness: .03, radius: 1", "takes no radius"},
		{"thickness: .03", "thickness: .03, ragged: 2", "from 0"},
		{"thickness: .03", "thickness: .03, on: nothing", "no primitive or group"},
		{"round: .02", "round: .02, ragged: 1", "only a layer"},
		{"{at: [[0, .9, 0], [.2, .3, .2], [-.3, .1, -.2], [.1, .6, -.3, 1.4]], on: moss}}\n- {name: tops", "{count: 3, offset: [.1, 0, 0], on: moss}}\n- {name: tops", "have no place"},
	} {
		src := strings.Replace(layerRock, c.old, c.new, 1)
		if src == layerRock {
			t.Fatalf("%q is not in the sculpt", c.old)
		}
		if msg := compileSculptErr(t, src); !strings.Contains(msg, c.want) {
			t.Errorf("%s: %q, want %q", c.new, msg, c.want)
		}
	}
}

// TestSculptPlanted checks that the copies of a repeat stand on the ground it names, the parts of one written with the same places together, and that a foot left in the air is said.
func TestSculptPlanted(t *testing.T) {
	f := compileSculptYAML(t, layerRock)
	moss := &f.Prims[2]
	for k := range 4 {
		stem, top := &f.Prims[4+k], &f.Prims[8+k]
		s := scenesculpt.Dist3(stem.A, stem.B) / .13
		foot := scenesculpt.EvalPrim(moss, stem.A[0], stem.A[1], stem.A[2])
		if foot > -.3*stem.R1 {
			t.Errorf("copy %d has its foot %.4f m from the inside of the moss", k, foot)
		}
		if head := scenesculpt.EvalPrim(moss, stem.B[0], stem.B[1], stem.B[2]); head < .03*s {
			t.Errorf("copy %d has its top %.4f m over the moss", k, head)
		}
		if d := scenesculpt.Dist3(stem.B, top.Pos); math.Abs(d-.01*s) > 1e-9 {
			t.Errorf("copy %d has its cap %.4f m from the top of its stem, want %.4f", k, d, .01*s)
		}
	}
	for _, d := range sceneclothedit2.SculptNoteDiagnostics("s.sculpt.yaml", []byte(layerRock), f) {
		if d.Code == diag.CodeSculptFootFloats {
			t.Errorf("planted stems: %v", d)
		}
	}
	src := strings.ReplaceAll(layerRock, ", on: moss}", "}")
	d := noteOf(t, compileSculptYAML(t, src), src, diag.CodeSculptFootFloats)
	if d.Line != 8 || !strings.Contains(d.Message, "of its 4 copies hang") || !strings.Contains(d.Fix, "on: moss") {
		t.Errorf("stems in the air: %v", d)
	}
	// What hangs from something by its top, stands on the floor or lies is no stem in the air.
	src = `version: 1
resolution: 48
groups: [{name: bits, surface: separate}]
primitives:
- {name: beam, shape: box, pos: [0, 1, 0], size: [1, .1, .1]}
- {name: cord, group: bits, shape: capsule, a: [.3, .96, 0], b: [.3, .8, 0], radius: .01}
- {name: bob, group: bits, shape: sphere, pos: [.3, .79, 0], radius: .03}
- {name: post, group: bits, shape: capsule, a: [-.3, .01, 0], b: [-.3, .2, 0], radius: .01}
- {name: knob, group: bits, shape: sphere, pos: [-.3, .2, 0], radius: .03}
- {name: rod, group: bits, shape: capsule, a: [-.1, .5, 0], b: [.1, .5, 0], radius: .01}
`
	for _, d := range sceneclothedit2.SculptNoteDiagnostics("s.sculpt.yaml", []byte(src), compileSculptYAML(t, src)) {
		if d.Code == diag.CodeSculptFootFloats {
			t.Errorf("no foot hangs here: %v", d)
		}
	}
}

// TestSculptLayerOnGroup checks that the edge of a layer over a separate group is drawn on that, whose shell stays whole, and not on what stands out of it.
func TestSculptLayerOnGroup(t *testing.T) {
	f := compileSculptYAML(t, `version: 1
resolution: 48
groups: [{name: shell, surface: separate}, {name: moss, surface: separate}]
materials: [{name: moss, color: '#00ff00'}]
primitives:
- {name: floor, shape: box, pos: [0, -.5, 0], size: [1, .1, 1]}
- {name: post, shape: box, pos: [0, .6, 0], size: [.03, .4, .03]}
- {name: dome, group: shell, shape: ellipsoid, pos: [0, .27, 0], radii: [.36, .32, .45]}
- {name: moss, group: moss, shape: layer, material: moss, on: shell, pos: [0, .58, 0], radii: [.27, .13, .3], thickness: .03}
`)
	fringe := &f.Prims[4]
	if fringe.Op != "paint" {
		t.Fatalf("primitive 4 is %+v, want the edge of the layer", fringe)
	}
	if d := scenesculpt.EvalPrim(fringe, 0, .59, 0); d > 0 {
		t.Errorf("the dome's top is %.4f m outside the edge's paint", d)
	}
	if d := scenesculpt.EvalPrim(fringe, 0, .66, .015); d <= 0 {
		t.Errorf("the post is %.4f m inside the edge's paint", -d)
	}
	if pieces, _, err := f.PolygonizeShells(scenesculpt.SculptMaxSampledTriangles); err != nil || len(pieces) != 3 {
		t.Errorf("%d surfaces are whole, want 3: %v", len(pieces), err)
	}
}

// TestSculptLayerOnCover checks that a layer lies on the plates of a cover that it names, or whose group it names, and not on the body under them.
func TestSculptLayerOnCover(t *testing.T) {
	for _, on := range []string{"plates", "shell"} {
		for _, group := range []string{"shell", ""} {
			if on == "shell" && group == "" {
				continue
			}
			src := strings.ReplaceAll(`version: 1
groups: [{name: shell, surface: separate}, {name: moss, surface: separate}]
primitives:
- {name: dome, group: GROUP, shape: ellipsoid, pos: [0, .3, 0], radii: [.36, .32, .45]}
- {name: plates, group: GROUP, shape: panel, thickness: .05, cover: {on: dome, size: .19}}
- {name: moss, group: moss, shape: layer, on: ON, pos: [0, .6, 0], radii: [.3, .2, .35], thickness: .02, ragged: 0}
`, "ON", on)
			if group == "" {
				src = strings.ReplaceAll(src, "group: GROUP, ", "")
			} else {
				src = strings.ReplaceAll(src, "GROUP", group)
			}
			f := compileSculptYAML(t, src)
			moss := &f.Prims[len(f.Prims)-1]
			for _, p := range [][2]float64{{0, 0}, {.08, .1}, {-.1, .05}} {
				down := func(d func(y float64) float64) float64 {
					for y := 1.0; y > 0; y -= .001 {
						if d(y) <= 0 {
							return y
						}
					}
					return 0
				}
				stone := down(func(y float64) float64 {
					d := math.Inf(1)
					for i := range f.Prims[:len(f.Prims)-1] {
						d = min(d, scenesculpt.EvalPrim(&f.Prims[i], p[0], y, p[1]))
					}
					return d
				})
				top := down(func(y float64) float64 { return scenesculpt.EvalPrim(moss, p[0], y, p[1]) })
				if h := top - stone; h < .008 || h > .05 {
					t.Errorf("on %s, group %q: the layer's top is %.3f m over the plates at %v, want about .02", on, group, h, p)
				}
			}
		}
	}
}
