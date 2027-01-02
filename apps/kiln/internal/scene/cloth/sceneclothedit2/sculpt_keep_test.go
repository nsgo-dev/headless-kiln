package sceneclothedit2

import (
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

const keepSculpt = `version: 1
resolution: 64
mirror: x
colorBlend: 0.03
skinBlend: 0.06
materials:
  - {name: skin, color: '#80a040'}
  - {name: cloth, color: '#a03020'}
bones:
  - {name: hip, head: [0, 0, 0], tail: [0, 0.3, 0]}
  - {name: arm, parent: hip, head: [0.1, 0.3, 0], tail: [0.4, 0.3, 0]}
groups:
  - {name: hand, k: 0.02}
  - {name: bite, op: subtract, k: 0.01}
primitives:
  - {shape: ellipsoid, pos: [0, 0.15, 0], radii: [0.12, 0.2, 0.1], material: skin, bone: hip}
  - {shape: capsule, a: [0.1, 0.3, 0], b: [0.35, 0.3, 0], radius: 0.03, k: 0.03, material: cloth, bone: arm}
  - {shape: sphere, pos: [0.38, 0.3, 0], radius: 0.04, group: hand, material: skin, bone: arm}
  - {shape: tube, points: [{pos: [0.38, 0.3, 0], radius: 0.02}, {pos: [0.44, 0.32, 0.02], radius: 0.012}, {pos: [0.48, 0.3, 0.03], radius: 0.004}], k: 0.01, group: hand, material: cloth}
  - {shape: box, pos: [0.38, 0.33, 0], size: [0.02, 0.03, 0.2], op: subtract, group: hand}
  - {shape: sphere, pos: [0, 0.2, 0.1], radius: 0.03, group: bite}
  - {shape: sphere, pos: [0.03, 0.2, 0.11], radius: 0.02, group: bite, k: 0.01}
  - {shape: sphere, pos: [0.05, 0.05, 0.09], radius: 0.04, op: paint, color: '#ffffff', colorBlend: 0.01}
  - {shape: torus, pos: [0, 0.34, 0], radius: 0.08, tubeRadius: 0.015, k: 0.005, material: cloth}
`

// TestKeepsGiveTheFullWeights folds random points of every brick over the brick's own list and over every primitive, in each mode a mesh pass uses, and wants the same weights: what a list drops must hold no weight there at all.
func TestKeepsGiveTheFullWeights(t *testing.T) {
	docs := map[string][]byte{"keep.sculpt.yaml": []byte(keepSculpt)}
	examples := filepath.Join("..", "..", "..", "..", "examples")
	for _, name := range []string{"goblin/goblin_body.sculpt.yaml", "pelican/models/head.sculpt.yaml", "sculpt/anime-figure.sculpt.yaml"} {
		data, err := os.ReadFile(filepath.Join(examples, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		docs[name] = data
	}
	for name, data := range docs {
		t.Run(name, func(t *testing.T) {
			doc, ds := sceneparams.ParseSculpt(name, data)
			if doc == nil {
				t.Fatal(ds)
			}
			f, err := CompileSculpt(doc, 0)
			if err != nil {
				t.Fatal(err)
			}
			rng := rand.New(rand.NewPCG(1, 2))
			want, got := make([]float64, len(f.Prims)), make([]float64, len(f.Prims))
			wm, gm := make([]bool, len(f.Prims)), make([]bool, len(f.Prims))
			dropped := 0
			for _, m := range []struct {
				mode scenesculpt.BlendMode
				minK float64
			}{{scenesculpt.BlendColour, 0}, {scenesculpt.BlendBones, f.SkinBlend}, {scenesculpt.BlendShape, 0}} {
				cur := f.NewKeeps(m.mode, m.minK).Cursor()
				for range 4000 {
					tag := int32(rng.IntN(len(f.Shells) + 1))
					if tag == 0 && f.NoMain {
						tag = 1
					}
					sf := f.SurfaceField(tag)
					// Most points lie within a few voxels of a primitive, where weights are shared.
					var p [3]float64
					b := sf.Bounds()
					lo, hi := [3]float32{b.Min.X, b.Min.Y, b.Min.Z}, [3]float32{b.Max.X, b.Max.Y, b.Max.Z}
					for a := range p {
						p[a] = float64(lo[a]) + rng.Float64()*float64(hi[a]-lo[a])
					}
					near, keep := cur.At(tag, p[0], p[1], p[2])
					if near != sf {
						t.Fatalf("At(%d) returned another surface's field", tag)
					}
					dropped += len(f.Prims) - len(keep.Prims)
					sf.BlendOf(nil, p[0], p[1], p[2], m.minK, want, wm, m.mode)
					sf.BlendOf(keep, p[0], p[1], p[2], m.minK, got, gm, m.mode)
					for i := range want {
						// The sign of a zero is dropped with the rest: nothing downstream reads a weight of zero.
						if want[i] != got[i] || want[i] != 0 && wm[i] != gm[i] {
							t.Fatalf("mode %d at %v, surface %d: %s weighs %v (mirrored %v) over the brick's list, %v (%v) over every primitive", m.mode, p, tag, f.Paths[i], got[i], gm[i], want[i], wm[i])
						}
					}
				}
			}
			if dropped == 0 {
				t.Error("no list dropped a primitive, so this compared nothing")
			}
		})
	}
}

const bandSculpt = `version: 1
mirror: x
groups:
- {name: coat}
- {name: straps, surface: separate, shells: member}
primitives:
- {name: torso, group: coat, shape: tube, mirror: false, section: ellipse, up: [0, 0, 1], points: [{pos: [0, .5, -.004], radius: .083, width: .025}, {pos: [0, .42, 0], radius: .099, width: .028}, {pos: [0, .3257, .008], radius: .099, width: .04}, {pos: [0, .2, .011], radius: .1135, width: .0455}, {pos: [0, .1, .012], radius: .12, width: .047}]}
- {name: sleeve, group: coat, shape: tube, k: .008, points: [{pos: [.07, .482, -.018], radius: .045}, {pos: [.133, .462, -.024], radius: .049}, {pos: [.177, .395, -.03], radius: .042}, {pos: [.221, .294, -.036], radius: .036}]}
- {name: hem, group: coat, shape: band, on: torso, pos: [0, .209, 0], width: .024, thickness: .004}
- {group: coat, shape: box, op: subtract, k: .004, mirror: false, pos: [0, .1, 0], size: [.37, .2, .6]}
- {name: belt, group: straps, shape: band, on: coat, pos: [0, .3257, 0], width: .046, thickness: .01}
- {name: cuff, group: straps, shape: band, on: sleeve, pos: [.2, .34, -.033], rot: [0, 0, -2.7], width: .03, thickness: .006}
`

func bandField(t *testing.T) *SculptField {
	t.Helper()
	doc, ds := sceneparams.ParseSculpt("band.sculpt.yaml", []byte(bandSculpt))
	if doc == nil {
		t.Fatal(ds)
	}
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// TestLaidOnSolidReadsOnlyWhatIsNear reads the bodies bands lie on by cube and in full, finely divided as a bake has them, and wants the same distances off a fraction of the sub-segments.
func TestLaidOnSolidReadsOnlyWhatIsNear(t *testing.T) {
	f := bandField(t)
	smooth := f.SmoothTubes()
	if smooth == nil {
		t.Fatal("the tubes are as fine as they get, so this compares nothing")
	}
	rng := rand.New(rand.NewPCG(6, 1))
	for _, f := range []*SculptField{f, smooth} {
		g := &SculptField{Prims: f.Prims, Groups: f.Groups, noDetail: true}
		for name, whole := range map[string]*coverSolid{
			"group":  coverSolidOf(g, f.Groups[0].Members, 0, true),
			"torso":  coverSolidOf(g, []int32{0}, 0, false),
			"sleeve": coverSolidOf(g, []int32{1}, 0, false),
		} {
			if name == "sleeve" {
				whole.half = true
				whole.bound()
			}
			near := *whole
			near.divide(.003)
			if near.cells == nil {
				t.Fatalf("%s: a body of tubes is read whole", name)
			}
			segs, all, close := 0, 0, 0
			for _, m := range whole.terms[0].members {
				if tube := f.Prims[m].Tube; tube != nil {
					all += len(tube.Segs)
				}
			}
			for range 20000 {
				var p [3]float64
				for a := range p {
					p[a] = whole.lo[a] + (whole.hi[a]-whole.lo[a])*(1.4*rng.Float64()-.2)
				}
				want := whole.dist(p)
				if got := near.dist(p); got != want {
					t.Fatalf("%s: %v is %v from the body by its cube, %v in full", name, p, got, want)
				}
				if want > -.002 && want < .01 {
					close++
					for _, keep := range near.cell(p).terms {
						segs += len(keep.Segs)
					}
				}
			}
			if close == 0 || segs > (all/6+2)*close {
				t.Errorf("%s: a sample by the surface reads %.1f of %d sub-segments on average, want a sixth at most", name, float64(segs)/float64(close), all)
			}
			t.Logf("%s: %.1f of %d sub-segments", name, float64(segs)/float64(close), all)
		}
	}
}

// TestFarBandIsNotRead counts how often samples of a body's own surface, away from the band in its group, read the body again for the band: never.
func TestFarBandIsNotRead(t *testing.T) {
	f := bandField(t)
	hem := &f.Prims[2]
	read := 0
	body := coverSolidOf(&SculptField{Prims: f.Prims, Groups: f.Groups, noDetail: true}, []int32{0}, 0, false)
	hem.Lay = hem.Lay.Over(func(p [3]float64) float64 {
		read++
		return body.dist(p)
	})
	rng := rand.New(rand.NewPCG(8, 1))
	by, far := 0, 0
	for range 20000 {
		p := [3]float64{.2*rng.Float64() - .1, .2 + .3*rng.Float64(), .3*rng.Float64() - .15}
		d := body.dist(p)
		if d < -.005 || d > .005 {
			continue
		}
		read = 0
		f.SDF(p[0], p[1], p[2])
		if p[1]-.209 > .012+.006 {
			if far++; read > 0 {
				t.Fatalf("a sample at %v, %v above the band and %v off the body, reads the body %d times for the band", p, p[1]-.221, d, read)
			}
		} else if read > 0 {
			by++
		}
	}
	if by == 0 || far < 500 {
		t.Errorf("%d samples by the band and %d away from it: this compared nothing", by, far)
	}
}

// TestPrimsLoseEarly holds that what evaluates a primitive only as far as it matters, past a distance to lose to, over the sub-segments a region keeps or from the nearer side of a mirror, gives the exact distance wherever it matters, on random sculpts with every shape and on a panel lying on a solid.
func TestPrimsLoseEarly(t *testing.T) {
	conform := `version: 1
resolution: 48
mirror: x
primitives:
  - {name: body, shape: ellipsoid, pos: [0, 0, 0], radii: [0.3, 0.4, 0.25]}
  - {shape: panel, pos: [0, 0, 0], thickness: 0.02, conform: 0.005, wrap: [[0.32, 0.1], [0.32, -0.1]], outline: [[-0.1, 0], [0.1, 0], [0.1, 0.1], [-0.1, 0.1]]}
  - {shape: tube, k: 0.02, points: [{pos: [0.2, 0.1, 0], radius: 0.03}, {pos: [0.3, 0.3, 0.1], radius: 0.02, width: 0.03}, {pos: [0.5, 0.2, 0], radius: 0.01}]}
`
	lost, exact := map[string]int{}, map[string]int{}
	finer := 0
	for seed := range uint64(60) {
		g := sculptFuzzer{Rand: rand.New(rand.NewPCG(seed, 9))}
		src := conform
		if seed > 0 {
			src = g.sculpt()
		}
		doc, ds := sceneparams.ParseSculpt("t.sculpt.yaml", []byte(src))
		if len(ds) > 0 {
			t.Fatalf("sculpt %d: %v\n%s", seed, ds, src)
		}
		f, err := CompileSculpt(doc, 0)
		if err != nil {
			continue
		}
		smooth := f.SmoothTubes()
		size := 0.0
		for a, n := range [3]int{f.Nx, f.Ny, f.Nz} {
			size = max(size, f.GridCoord(a, n)-f.MinB[a])
		}
		for range 60 {
			var c [3]float64
			for a := range 3 {
				c[a] = f.MinB[a] + g.in(-0.2, 1.2)*size
			}
			r := size * g.log(0.002, 0.1)
			find := func(k *scenesculpt.SculptKeep) {
				f.Bound(c[0], c[1], c[2], r, k)
				f.Nearer(c[0], c[1], c[2], r, k)
			}
			plain, k := &scenesculpt.SculptKeep{}, scenesculpt.KeepOf(find)
			find(plain)
			if !slices.Equal(k.Prims, plain.Prims) || !slices.Equal(k.Segs, plain.Segs) || !slices.Equal(k.Span, plain.Span) || cap(k.Segs) > len(k.Segs)+16 {
				t.Fatalf("sculpt %d: the region keeps %v %v %v in room for %d pieces, want %v %v %v in no more than that", seed, k.Prims, k.Segs, k.Span, cap(k.Segs), plain.Prims, plain.Segs, plain.Span)
			}
			var listed, whole scenesculpt.SculptKeep
			if smooth != nil {
				smooth.Bound(c[0], c[1], c[2], r, &listed)
				whole.Whole = true
				smooth.Bound(c[0], c[1], c[2], r, &whole)
				smooth.Nearer(c[0], c[1], c[2], r, &whole)
			}
			for range 8 {
				d := [3]float64{g.NormFloat64(), g.NormFloat64(), g.NormFloat64()}
				s := r * math.Cbrt(g.Float64()) / scenesculpt.Norm3(d)
				x, y, z := c[0]+d[0]*s, c[1]+d[1]*s, c[2]+d[2]*s
				if got, want := f.SdfOf(&k, x, y, z), f.SDF(x, y, z); got != want {
					t.Fatalf("sculpt %d: the field is %v over what the region keeps, %v over everything\n%s", seed, got, want, src)
				}
				if smooth != nil {
					finer++
					if got, want := smooth.SdfOf(&whole, x, y, z), smooth.SdfOf(&listed, x, y, z); got != want {
						t.Fatalf("sculpt %d: with its tubes divided finely the field is %v over whole tubes, %v over their lists\n%s", seed, got, want, src)
					}
				}
				for i := range f.Prims {
					cp := &f.Prims[i]
					want := scenesculpt.EvalPrim(cp, x, y, z)
					lose := want + g.in(-0.3, 0.1)*size*g.log(0.01, 1)
					got := scenesculpt.EvalPrimSegs(cp, nil, lose, x, y, z)
					if want < lose && got != want || want >= lose && got < lose {
						t.Fatalf("sculpt %d primitive %d (%s): %v, or anything from %v, comes out as %v\n%s", seed, i, cp.Shape, want, lose, got, src)
					}
					if got == want {
						exact[cp.Shape]++
					} else {
						lost[cp.Shape]++
					}
					one, _ := f.PrimDistance(i, x, y, z)
					if got := f.PrimDistanceOf(i, nil, x, y, z); got != one {
						t.Fatalf("sculpt %d primitive %d (%s): %v from the nearer side, %v from its own\n%s", seed, i, cp.Shape, got, one, src)
					}
				}
			}
		}
	}
	if finer == 0 {
		t.Error("no sculpt had tubes to divide finely")
	}
	for _, shape := range []string{"ellipsoid", "panel", "tube"} {
		if lost[shape] == 0 || exact[shape] == 0 {
			t.Errorf("%s: %d distances lost early and %d came out exact, so one of them was not exercised", shape, lost[shape], exact[shape])
		}
	}
}
