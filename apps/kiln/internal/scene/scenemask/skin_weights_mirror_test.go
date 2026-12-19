package scenemask

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneskinweights"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// mirrorTestJoints pairs as LeftArm/RightArm, thigh.L/thigh.R and hand_l/hand_r, with Hips in the middle.
var mirrorTestJoints = []string{"Hips", "LeftArm", "RightArm", "thigh.L", "thigh.R", "hand_l", "hand_r"}

var mirrorTestSwap = map[uint16]uint16{0: 0, 1: 2, 2: 1, 3: 4, 4: 3, 5: 6, 6: 5}

// mirrorTestBody is a symmetric 9x9 sheet over x, y in [-1, 1], its +x side weighted by position to the left joints and Hips, its -x side to Hips and RightArm at random, and its centre column lopsided to LeftArm.
func mirrorTestBody() *scenemodel.Built {
	const n = 9
	var pos []math3d.Vec3
	var joints [][4]uint16
	var weights []math3d.Vec4
	for iy := range n {
		for ix := range n {
			x := float32(ix-4) / 4
			y := float32(iy-4) / 4
			pos = append(pos, math3d.Vec3{X: x, Y: y})
			switch {
			case ix > 4:
				a := 0.1 + 0.05*float32(ix-4)
				h := 0.05 + 0.03*float32(iy)
				joints = append(joints, [4]uint16{1, 3, 5, 0})
				weights = append(weights, math3d.Vec4{X: a, Y: 0.3, Z: h, W: 1 - a - 0.3 - h})
			case ix < 4:
				joints = append(joints, [4]uint16{0, 2, 0, 0})
				w := 0.1 * float32((ix*7+iy*3)%9)
				weights = append(weights, math3d.Vec4{X: 1 - w, Y: w})
			default:
				joints = append(joints, [4]uint16{1, 0, 0, 0})
				weights = append(weights, math3d.Vec4{X: 1})
			}
		}
	}
	var idx []uint32
	for iy := range n - 1 {
		for ix := range n - 1 {
			a := uint32(iy*n + ix)
			idx = append(idx, a, a+1, a+n, a+1, a+n+1, a+n)
		}
	}
	return makeTestSkinnedScene(mirrorTestJoints, pos, idx, joints, weights)
}

func weightMap(j [4]uint16, w math3d.Vec4) map[uint16]float64 {
	m := map[uint16]float64{}
	for k, c := range [4]float32{w.X, w.Y, w.Z, w.W} {
		if c > 0 {
			m[j[k]] += float64(c)
		}
	}
	return m
}

func swappedMap(m map[uint16]float64) map[uint16]float64 {
	out := map[uint16]float64{}
	for j, w := range m {
		out[mirrorTestSwap[j]] += w
	}
	return out
}

func sameWeights(a, b map[uint16]float64, eps float64) bool {
	for _, m := range []map[uint16]float64{a, b} {
		for j := range m {
			if math.Abs(a[j]-b[j]) > eps {
				return false
			}
		}
	}
	return true
}

func TestMirrorSkinWeightsSymmetrizesBody(t *testing.T) {
	for _, dir := range []string{"+to-", "-to+"} {
		t.Run(dir, func(t *testing.T) {
			sign := float32(1)
			if dir == "-to+" {
				sign = -1
			}
			b := mirrorTestBody()
			ps := b.Drawables[0].Parts[0]
			beforeJ := slices.Clone(ps.Skin.Joints)
			beforeW := slices.Clone(ps.Skin.Weights)
			rep, err := sceneskinweights.MirrorSkinWeights(b, scenelod.MirrorWeightsOptions{Axis: "x", Dir: dir})
			if err != nil {
				t.Fatal(err)
			}
			if rep.MirroredBones != 3 {
				t.Errorf("MirroredBones = %d, want 3", rep.MirroredBones)
			}
			if rep.MirrorExact != 36 || rep.MirrorNearest != 0 || rep.MirrorMissing != 0 || len(rep.NoMirror) != 0 {
				t.Errorf("exact/nearest/missing = %d/%d/%d (%d listed), want 36/0/0", rep.MirrorExact, rep.MirrorNearest, rep.MirrorMissing, len(rep.NoMirror))
			}
			if rep.MirrorCentre != 9 {
				t.Errorf("MirrorCentre = %d, want 9", rep.MirrorCentre)
			}
			if rep.Vertices != 81 {
				t.Errorf("Vertices = %d, want 81", rep.Vertices)
			}
			byPos := map[[2]float32]int{}
			for v, p := range ps.Mesh.Positions {
				byPos[[2]float32{p.X, p.Y}] = v
			}
			for v, p := range ps.Mesh.Positions {
				got := weightMap(ps.Skin.Joints[v], ps.Skin.Weights[v])
				if s := weightSum(ps.Skin.Weights[v]); p.X*sign <= 0 && math.Abs(float64(s)-1) > 1e-6 {
					t.Errorf("v%d weight sum = %v, want 1", v, s)
				}
				switch c := p.X * sign; {
				case c > 0:
					if ps.Skin.Joints[v] != beforeJ[v] || ps.Skin.Weights[v] != beforeW[v] {
						t.Errorf("source v%d changed: %v %v, was %v %v", v, ps.Skin.Joints[v], ps.Skin.Weights[v], beforeJ[v], beforeW[v])
					}
				case c < 0:
					m := byPos[[2]float32{-p.X, p.Y}]
					if want := swappedMap(weightMap(ps.Skin.Joints[m], ps.Skin.Weights[m])); !sameWeights(got, want, 1e-6) {
						t.Errorf("target v%d = %v, want its mirror v%d swapped, %v", v, got, m, want)
					}
				default:
					if !sameWeights(got, swappedMap(got), 1e-6) {
						t.Errorf("centre v%d = %v, not symmetric", v, got)
					}
				}
			}

			again := mirrorTestBody()
			if _, err := sceneskinweights.MirrorSkinWeights(again, scenelod.MirrorWeightsOptions{Axis: "x", Dir: dir}); err != nil {
				t.Fatal(err)
			}
			ap := again.Drawables[0].Parts[0].Skin
			if !slices.Equal(ap.Joints, ps.Skin.Joints) || !slices.Equal(ap.Weights, ps.Skin.Weights) {
				t.Error("a second run gave different weights")
			}
		})
	}
}

func TestMirrorSkinWeightsKeepsSymmetricCentre(t *testing.T) {
	b := mirrorTestBody()
	ps := b.Drawables[0].Parts[0]
	for v, p := range ps.Mesh.Positions {
		if p.X == 0 {
			ps.Skin.Joints[v] = [4]uint16{1, 2, 0, 0}
			ps.Skin.Weights[v] = math3d.Vec4{X: 0.5, Y: 0.5}
		}
	}
	rep, err := sceneskinweights.MirrorSkinWeights(b, scenelod.MirrorWeightsOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.MirrorCentre != 0 || rep.Mirrored != 36 {
		t.Errorf("centre/mirrored = %d/%d, want 0/36", rep.MirrorCentre, rep.Mirrored)
	}
}

func TestMirrorSkinWeightsNearestSurface(t *testing.T) {
	b := mirrorTestBody()
	ps := b.Drawables[0].Parts[0]
	// Lift one target vertex off the sheet, so its mirror lies 0.05 above the source surface and no source vertex is there.
	moved := 4*9 + 1
	ps.Mesh.Positions[moved].Z = 0.05
	rep, err := sceneskinweights.MirrorSkinWeights(b, scenelod.MirrorWeightsOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.MirrorExact != 35 || rep.MirrorNearest != 1 || len(rep.NoMirror) != 1 {
		t.Fatalf("exact/nearest = %d/%d (%d listed), want 35/1", rep.MirrorExact, rep.MirrorNearest, len(rep.NoMirror))
	}
	nm := rep.NoMirror[0]
	if nm.Vertex != moved || nm.Part != 0 || math.Abs(nm.Distance-0.05) > 1e-6 {
		t.Errorf("NoMirror = %+v, want vertex %d at distance 0.05", nm, moved)
	}
	// Straight below the lifted mirror is source vertex (ix 7, iy 4), so the interpolation lands on it.
	src := 4*9 + 7
	want := swappedMap(weightMap(ps.Skin.Joints[src], ps.Skin.Weights[src]))
	if got := weightMap(ps.Skin.Joints[moved], ps.Skin.Weights[moved]); !sameWeights(got, want, 1e-6) {
		t.Errorf("moved vertex = %v, want %v", got, want)
	}
}

func TestMirrorSkinWeightsKeepsVerticesWithoutSource(t *testing.T) {
	// A part wholly on the target side, such as one shoe, has nothing to copy from.
	positions := []math3d.Vec3{{X: -1}, {X: -2}, {X: -1, Y: 1}}
	joints := [][4]uint16{{2, 0, 0, 0}, {2, 0, 0, 0}, {0, 2, 0, 0}}
	weights := []math3d.Vec4{{X: 1}, {X: 1}, {X: 0.25, Y: 0.75}}
	b := makeTestSkinnedScene(mirrorTestJoints, positions, []uint32{0, 1, 2}, joints, weights)
	rep, err := sceneskinweights.MirrorSkinWeights(b, scenelod.MirrorWeightsOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.MirrorMissing != 3 || rep.Mirrored != 0 || len(rep.NoMirror) != 3 || rep.NoMirror[0].Distance != -1 {
		t.Errorf("report = %+v, want 3 missing, none mirrored", rep)
	}
	ps := b.Drawables[0].Parts[0].Skin
	if !slices.Equal(ps.Joints, joints) || !slices.Equal(ps.Weights, weights) {
		t.Errorf("weights changed: %v %v", ps.Joints, ps.Weights)
	}
}

func TestMirrorSkinWeightsTolerance(t *testing.T) {
	b := mirrorTestBody()
	ps := b.Drawables[0].Parts[0]
	moved := 4*9 + 1
	ps.Mesh.Positions[moved].Y += 0.001
	rep, err := sceneskinweights.MirrorSkinWeights(b, scenelod.MirrorWeightsOptions{Tolerance: 0.01})
	if err != nil {
		t.Fatal(err)
	}
	if rep.MirrorExact != 36 || rep.MirrorNearest != 0 {
		t.Errorf("exact/nearest = %d/%d, want 36/0 within the tolerance", rep.MirrorExact, rep.MirrorNearest)
	}
	for _, tol := range []float64{-1, math.NaN(), math.Inf(1)} {
		if _, err := sceneskinweights.MirrorSkinWeights(mirrorTestBody(), scenelod.MirrorWeightsOptions{Tolerance: tol}); err == nil {
			t.Errorf("tolerance %v: no error", tol)
		}
	}
}

func TestBuildMirrorBoneMapPartners(t *testing.T) {
	b := makeTestSkinnedScene([]string{"Hips", "J_Bip_L_UpperArm", "J_Bip_R_UpperArm", "LeftHand", "RightHand", "thigh.L", "thigh.R", "foot_l", "foot_r"}, nil, nil, nil, nil)
	sk := b.Skins[0]
	m, pairs := scenelod.BuildMirrorBoneMap(sk, nil)
	if pairs != 3 || m[1] != 1 || m[3] != 4 || m[5] != 6 || m[7] != 8 || m[8] != 7 {
		t.Errorf("by names: map %v, %d pairs, want Left/Right, .L/.R and _l/_r paired", m, pairs)
	}
	// A partner function pairs what the side markers miss, and the markers pair the rest.
	partners := func(names []string) []int {
		p := make([]int, len(names))
		for i := range p {
			p[i] = i
		}
		p[1], p[2] = 2, 1
		return p
	}
	m, pairs = scenelod.BuildMirrorBoneMap(sk, partners)
	if pairs != 4 || m[1] != 2 || m[2] != 1 || m[3] != 4 || m[0] != 0 {
		t.Errorf("with partners: map %v, %d pairs, want 4", m, pairs)
	}
}
