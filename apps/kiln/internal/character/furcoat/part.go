package furcoat

import (
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// PartName is the name of the material of a coat's part: with the alphas of its shells, the one thing a file keeps that says what the part is.
const PartName = "fur_shells"

// Shells is how many shells part p is a coat of, 0 when it is none: a part whose material has that name in its own and whose vertices and triangles are equal layers. A coat of cards counts its layers, each of which is locks spread over all of it.
func Shells(p *scenemodel.Part) int {
	if !named(p) {
		return 0
	}
	vc := vertexColors(p)
	if vc == nil || len(p.Mesh.Indices) == 0 {
		return 0
	}
	if Cards(p) {
		return cardLayersOf(p, vc)
	}
	if l := layersOf(p); l > 1 {
		return l
	}
	// A single shell, as a coat split over several parts may have, stands at about one height. Anything else with the name has lost its layers, such as a coat simplified by another tool.
	lo, hi := vc[0].W, vc[0].W
	for _, c := range vc {
		lo, hi = min(lo, c.W), max(hi, c.W)
	}
	if hi-lo > 0.3 {
		return 0
	}
	return 1
}

// named reports whether p's material is a coat's.
func named(p *scenemodel.Part) bool {
	return masked(p, PartName) || masked(p, CardsName)
}

// masked reports whether p's material is an alpha mask with name in its own.
func masked(p *scenemodel.Part, name string) bool {
	return p.Material.AlphaMode == render3d.AlphaMask && (strings.Contains(p.SourceMaterialName(), name) || strings.Contains(p.Material.Name, name))
}

// vertexColors are the linear vertex colours of p, or nil without one for every vertex.
func vertexColors(p *scenemodel.Part) []math3d.Vec4 {
	for _, vc := range [][]math3d.Vec4{p.VertexColors, p.Mesh.LinearColors} {
		if len(vc) == len(p.Mesh.Positions) && len(vc) > 0 {
			return vc
		}
	}
	return nil
}

// Undress takes the coats out of b and returns how to put them back, for what measures or draws the bare surface.
func Undress(b *scenemodel.Built) (dress func()) {
	was := map[*scenemodel.Drawable][]scenemodel.Part{}
	for _, d := range b.Drawables {
		if d != nil && slices.ContainsFunc(d.Parts, func(p scenemodel.Part) bool { return Shells(&p) > 0 }) {
			was[d] = d.Parts
			bare := make([]scenemodel.Part, 0, len(d.Parts))
			for _, p := range d.Parts {
				if Shells(&p) == 0 {
					bare = append(bare, p)
				}
			}
			d.Parts = bare
		}
	}
	return func() {
		for d, parts := range was {
			d.Parts = parts
		}
	}
}

// Follow gives p, a coat, the weights of the surface under it, which has just been bound to a skeleton: every shell takes those of the nearest place to its root on the other parts of draws, whose vertices are in the same space as p's.
func Follow(p *scenemodel.Part, draws []*scenemodel.Drawable) bool {
	shells := Shells(p)
	if shells == 0 {
		return false
	}
	type place struct {
		skin *scenemodel.PartSkin
		v    [3]int32
	}
	var tris [][3][3]float64
	var at []place
	for _, d := range draws {
		for qi := range d.Parts {
			q := &d.Parts[qi]
			if q.Skin == nil || Shells(q) > 0 {
				continue
			}
			each(q.Mesh.Indices, len(q.Mesh.Positions), func(i, j, k int32) {
				tris = append(tris, [3][3]float64{array(q.Mesh.Positions[i]), array(q.Mesh.Positions[j]), array(q.Mesh.Positions[k])})
				at = append(at, place{q.Skin, [3]int32{i, j, k}})
			})
		}
	}
	if len(tris) == 0 {
		return false
	}
	bvh := scenecore8.NewSurfaceBVH(tris)
	n, whole := len(p.Mesh.Positions)/shells, 1
	cards := Cards(p)
	row := 1
	if cards {
		n, whole, row, shells = len(p.Mesh.Positions), lockSize(p), lockRow(p), 1
	}
	skinAt := func(pos [3]float64) ([4]uint16, math3d.Vec4, float64) {
		ti, d := bvh.Closest(pos, nil)
		tri := tris[ti]
		_, u, v := scenecore4.ClosestPointOnTri(pos, tri[0], tri[1], tri[2])
		js, ws := blendSkin(at[ti].skin, at[ti].v, [3]float64{1 - u - v, u, v})
		return js, ws, d
	}
	ps := &scenemodel.PartSkin{Joints: make([][4]uint16, len(p.Mesh.Positions)), Weights: make([]math3d.Vec4, len(p.Mesh.Positions))}
	for i := range n {
		if first := i - i%row; first != i {
			ps.Joints[i], ps.Weights[i] = ps.Joints[first], ps.Weights[first]
			continue
		}
		pos := array(p.Mesh.Positions[i])
		if cards {
			pos = rowMiddle(p, i)
		}
		js, ws, d := skinAt(pos)
		if root := i - i%whole; root != i {
			long := 0.0
			for v := root; v+row < root+whole; v += row {
				long += norm(sub(rowMiddle(p, v+row), rowMiddle(p, v)))
			}
			js, ws = mixSkin(ps.Joints[root], ps.Weights[root], js, ws, held(float64(i-root)/float64(whole-row), d, long))
		}
		for k := range shells {
			ps.Joints[k*n+i], ps.Weights[k*n+i] = js, ws
		}
	}
	p.Skin = ps
	return true
}

// Thin gives the coat in part pi of d, for a model seen from farther away, about share of its shells, evenly spread and the longest among them, under the mesh id. With too few left to look like fur it empties the part, since a distant figure is better off without.
func Thin(d *scenemodel.Drawable, pi int, share float64, id uint32) error {
	p := &d.Parts[pi]
	shells := Shells(p)
	cards := Cards(p)
	keep := kept(shells, share, cards)
	if keep >= shells {
		return nil
	}
	targets := d.MorphTargets(pi)
	weights := d.MorphWeights()
	n, ni := len(p.Mesh.Positions)/shells, len(p.Mesh.Indices)/shells
	var at []int
	for k := 1; k <= keep; k++ {
		at = append(at, (k*shells+keep/2)/keep-1)
	}
	m := p.Mesh
	m.Indices = nil
	for k, l := range at {
		for _, i := range p.Mesh.Indices[l*ni : (l+1)*ni] {
			m.Indices = append(m.Indices, i-uint32(l*n)+uint32(k*n))
		}
	}
	m.Positions, m.Normals, m.UVs, m.UV2s, m.Tangents, m.LinearColors = layers(m.Positions, n, at), layers(m.Normals, n, at), layers(m.UVs, n, at), layers(m.UV2s, n, at), layers(m.Tangents, n, at), layers(m.LinearColors, n, at)
	m.Faces = nil
	p.VertexColors = layers(p.VertexColors, n, at)
	if p.Skin != nil {
		p.Skin = &scenemodel.PartSkin{Joints: layers(p.Skin.Joints, n, at), Weights: layers(p.Skin.Weights, n, at)}
	}
	p.Mesh, p.MeshID = m, id
	if cards && keep > 0 {
		widen(p, math.Sqrt(float64(shells)/float64(keep)))
	}
	if len(targets) == 0 {
		return nil
	}
	if keep == 0 {
		targets = nil
	}
	for t := range targets {
		mt := &targets[t]
		mt.Positions, mt.Normals, mt.Tangents = layers(mt.Positions, n, at), layers(mt.Normals, n, at), layers(mt.Tangents, n, at)
	}
	if err := d.SetMorphTargets(pi, targets); err != nil {
		return err
	}
	return d.SetMorphWeights(weights)
}

// kept is how many of its shells a coat keeps of a share of them, none when they are too few to look like fur. Cards grow wider as they get fewer, so one layer of them still does.
func kept(shells int, share float64, cards bool) int {
	keep := int(math.Round(float64(shells) * share))
	if keep < min(MinShells, shells) && !cards {
		return 0
	}
	return min(keep, shells)
}

// layers are the layers at of s, each n long, or nil when s does not hold them.
func layers[T any](s []T, n int, at []int) []T {
	var out []T
	for _, l := range at {
		if (l+1)*n > len(s) {
			return nil
		}
		out = append(out, s[l*n:(l+1)*n]...)
	}
	return out
}

// Middle is the range of p's triangles, first to last, that stands for a coat where only whole triangles count, as in a traced shadow: the shell halfway up, which the eye takes for the surface of the fur. A part that is no coat, or one of cards, counts with all its n triangles.
func Middle(p *scenemodel.Part, n int) (first, last int, coat bool) {
	shells := Shells(p)
	if shells == 0 || Cards(p) {
		return 0, n, false
	}
	each := n / shells
	return shells / 2 * each, (shells/2 + 1) * each, true
}
