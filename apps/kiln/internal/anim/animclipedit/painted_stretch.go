package animclipedit

import (
	"cmp"
	"image"
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

const (
	// PaintedStretchLimit is how many times its length at rest an edge that crosses painted colours may grow to in a clip before the paint looks smeared.
	PaintedStretchLimit = 2
	// paintedContrast is the difference in a channel, as a share of its range, between two colours that an edge crosses for it to be a painted one.
	paintedContrast = 0.3
	// paintedLeast is what the smeared edges of a pose grow by in all, as a share of the figure's height, before they are seen: the edge of a sleeve at an armpit gives a little in every wave.
	paintedLeast = 0.15
	// paintedFrames is the most poses a clip is looked at in.
	paintedFrames = 24
	// paintedLooks is how many clips, the worst first, are looked at for paint that can be seen.
	paintedLooks = 4
	// paintedFur is how near fur has to be to hide an edge, as a share of the figure's height.
	paintedFur = 0.02
)

// PaintedStretch is the pose of a model's clips that pulls its paint apart most.
type PaintedStretch struct {
	Clip string
	// Time is in seconds.
	Time float64
	// Edges is how many edges across painted colours grow past PaintedStretchLimit in it, Grown by how much in all, as a share of the figure's height, and Ratio what the worst grows to, in lengths at rest.
	Edges int
	Grown float64
	Ratio float64
	// At is the middle of the worst edge at rest, Posed where the pose takes it, and Bones what its ends follow, the strongest first.
	At    [3]float64
	Posed [3]float64
	Bones []string
}

// paintedEdge joins two vertices of a skinned primitive whose surface changes colour between them.
type paintedEdge struct {
	a, b int
	rest float32
}

// paintedMesh is the painted edges of a primitive on a skinned node, and the vertices they end at.
type paintedMesh struct {
	node, skin int
	prim       *gltf.Primitive
	edges      []paintedEdge
	verts      []uint32
}

// FindPaintedStretch plays the clips of doc and finds where they pull paint apart: the edges of its skinned meshes that go from one colour of the base colour texture or the vertex colours to a clearly different one and grow to more than PaintedStretchLimit times their length. What lies under fur shells is left out, and so are these, whose strands hide it, and so is what the pose lets nobody see, such as skin under a waistcoat. ok is false when that is too little to notice.
func FindPaintedStretch(doc *gltf.Document) (worst PaintedStretch, ok bool, err error) {
	if len(doc.Animations) == 0 || len(doc.Skins) == 0 {
		return worst, false, nil
	}
	meshes, solid, height := paintedMeshes(doc)
	if len(meshes) == 0 {
		return worst, false, nil
	}
	player, err := anim3d.NewPlayer(doc)
	if err != nil {
		return worst, false, err
	}
	player.SetLoop(false)
	// The worst pose of each clip, the worst first.
	type pose struct {
		clip  int
		time  float64
		grown float64
	}
	var poses []pose
	for ai := range doc.Animations {
		if err := player.Play(ai); err != nil {
			return worst, false, err
		}
		dur := player.Duration().Seconds()
		if !(dur > 0) {
			continue
		}
		most := pose{clip: ai}
		for _, t := range paintedTimes(dur) {
			player.Seek(time.Duration(t * float64(time.Second)))
			got, _, _, err := stretchOf(meshes, player, height, nil)
			if err != nil {
				return worst, false, err
			}
			if got.Grown > most.grown {
				most.time, most.grown = t, got.Grown
			}
		}
		if most.grown > paintedLeast {
			poses = append(poses, most)
		}
	}
	slices.SortStableFunc(poses, func(a, b pose) int { return cmp.Compare(b.grown, a.grown) })
	for _, p := range poses[:min(len(poses), paintedLooks)] {
		if err := player.Play(p.clip); err != nil {
			return worst, false, err
		}
		player.Seek(time.Duration(p.time * float64(time.Second)))
		seen, err := inSight(solid, player, height)
		if err != nil {
			return worst, false, err
		}
		got, pm, at, err := stretchOf(meshes, player, height, seen)
		if err != nil {
			return worst, false, err
		}
		if got.Grown > paintedLeast {
			va, vb := pm.verts[at.a], pm.verts[at.b]
			got.Clip, got.Time = doc.Animations[p.clip].Name, p.time
			got.At = vec64(pm.prim.Positions[va].Lerp(pm.prim.Positions[vb], 0.5))
			got.Bones = pm.bones(doc, va, vb)
			return got, true, nil
		}
	}
	return worst, false, nil
}

// stretchOf measures the painted edges of meshes as player poses them now, those that seen shows, or all for nil. pm and at are the worst of them, pm nil when none has grown past PaintedStretchLimit.
func stretchOf(meshes []paintedMesh, player *anim3d.Player, height float64, seen func(math3d.Vec3) bool) (pose PaintedStretch, pm *paintedMesh, at paintedEdge, err error) {
	var mats []math3d.Mat4
	for m := range meshes {
		if mats, err = player.SkinMatricesForNodeInto(meshes[m].node, mats); err != nil {
			return pose, nil, at, err
		}
		pos := meshes[m].pose(meshes[m].verts, mats)
		for _, ed := range meshes[m].edges {
			long := float64(pos[ed.a].Dist(pos[ed.b]))
			r := long / float64(ed.rest)
			if !(r > PaintedStretchLimit) || math.IsInf(r, 0) {
				continue
			}
			mid := pos[ed.a].Lerp(pos[ed.b], 0.5)
			if seen != nil && !seen(mid) {
				continue
			}
			pose.Edges++
			pose.Grown += (long - float64(ed.rest)) / height
			if r > pose.Ratio {
				pose.Ratio, pm, at = r, &meshes[m], ed
				pose.Posed = vec64(mid)
			}
		}
	}
	return pose, pm, at, nil
}

func vec64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

// paintedTimes are the times of a clip of dur seconds to look at, its ends among them.
func paintedTimes(dur float64) []float64 {
	fps := max(1, min(12, int(paintedFrames/dur)))
	times := animcore.FrameTimes(dur, fps)
	if len(times) <= paintedFrames+1 {
		return times
	}
	times = times[:0]
	for k := range paintedFrames + 1 {
		times = append(times, dur*float64(k)/paintedFrames)
	}
	return times
}

// paintedMeshes finds the painted edges of doc's skinned meshes, solid all of these without their fur, and how tall they stand at rest.
func paintedMeshes(doc *gltf.Document) (painted, solid []paintedMesh, height float64) {
	images := map[int]image.Image{}
	lo, hi := float32(math.Inf(1)), float32(math.Inf(-1))
	var out []paintedMesh
	var fur []math3d.Vec3
	for ni := range doc.Nodes {
		n := &doc.Nodes[ni]
		if n.Mesh < 0 || n.Mesh >= len(doc.Meshes) || n.Skin < 0 || n.Skin >= len(doc.Skins) {
			continue
		}
		prims := doc.Meshes[n.Mesh].Primitives
		for pi := range prims {
			p := &prims[pi]
			if p.Mode != gltf.ModeTriangles || len(p.Joints0) != len(p.Positions) || len(p.Weights0) != len(p.Positions) {
				continue
			}
			for _, v := range p.Positions {
				lo, hi = min(lo, v.Y), max(hi, v.Y)
			}
			if p.Material >= 0 && p.Material < len(doc.Materials) && doc.Materials[p.Material].Name == furcoat.PartName {
				fur = append(fur, p.Positions...)
				continue
			}
			out = append(out, paintedMesh{node: ni, skin: n.Skin, prim: p})
		}
	}
	height = float64(hi - lo)
	if !(height > 0) || math.IsInf(height, 0) {
		return nil, nil, 0
	}
	solid = slices.Clone(out)
	hidden := nearAny(fur, float32(paintedFur*height))
	for m := range out {
		out[m].findEdges(paintOf(doc, out[m].prim, images), float32(5e-4*height))
		pm := &out[m]
		pm.edges = slices.DeleteFunc(pm.edges, func(e paintedEdge) bool {
			a, b := pm.prim.Positions[pm.verts[e.a]], pm.prim.Positions[pm.verts[e.b]]
			return hidden(a) && hidden(b) || hidden(a.Lerp(b, 0.5))
		})
	}
	return slices.DeleteFunc(out, func(pm paintedMesh) bool { return len(pm.edges) == 0 }), solid, height
}

// nearAny returns what tells whether a place is within about reach of one of points.
func nearAny(points []math3d.Vec3, reach float32) func(math3d.Vec3) bool {
	cell := func(p math3d.Vec3) [3]int32 {
		at := p.Scale(1 / reach)
		return [3]int32{int32(math.Floor(float64(at.X))), int32(math.Floor(float64(at.Y))), int32(math.Floor(float64(at.Z)))}
	}
	full := map[[3]int32]bool{}
	for _, p := range points {
		full[cell(p)] = true
	}
	return func(p math3d.Vec3) bool {
		if len(full) == 0 {
			return false
		}
		c := cell(p)
		for i := range int32(27) {
			if full[[3]int32{c[0] + i%3 - 1, c[1] + i/3%3 - 1, c[2] + i/9 - 1}] {
				return true
			}
		}
		return false
	}
}

// paintOf returns the colour of p part of the way from vertex a to b, or nil where it is all of one.
func paintOf(doc *gltf.Document, p *gltf.Primitive, images map[int]image.Image) func(a, b uint32, t float32) [3]float32 {
	var img image.Image
	var uvs []math3d.Vec2
	var ref *gltf.TextureRef
	if p.Material >= 0 && p.Material < len(doc.Materials) {
		ref = doc.Materials[p.Material].BaseColorTexture
	}
	if ref != nil && ref.TextureIndex >= 0 && ref.TextureIndex < len(doc.Textures) {
		ii := doc.Textures[ref.TextureIndex].ImageIndex()
		if _, ok := images[ii]; !ok {
			// A picture that cannot be read is another check's to report.
			images[ii], _ = doc.DecodeImage(ii)
		}
		img = images[ii]
		switch ref.EffectiveTexCoord() {
		case 0:
			uvs = p.TexCoords0
		case 1:
			uvs = p.TexCoords1
		}
	}
	textured := img != nil && len(uvs) == len(p.Positions) && !img.Bounds().Empty()
	coloured := len(p.Colors0) == len(p.Positions)
	if !textured && !coloured {
		return nil
	}
	return func(a, b uint32, t float32) [3]float32 {
		c := [3]float32{1, 1, 1}
		if textured {
			uv := ref.ApplyUV(math3d.Vec2{X: uvs[a].X + t*(uvs[b].X-uvs[a].X), Y: uvs[a].Y + t*(uvs[b].Y-uvs[a].Y)})
			r := img.Bounds()
			texel := func(x float32, n int) int {
				f := float64(x) - math.Floor(float64(x))
				return min(n-1, max(0, int(f*float64(n))))
			}
			cr, cg, cb, _ := img.At(r.Min.X+texel(uv.X, r.Dx()), r.Min.Y+texel(uv.Y, r.Dy())).RGBA()
			c = [3]float32{float32(cr) / 0xffff, float32(cg) / 0xffff, float32(cb) / 0xffff}
		}
		if coloured {
			va, vb := p.Colors0[a], p.Colors0[b]
			for k, x := range [3][2]float32{{va.X, vb.X}, {va.Y, vb.Y}, {va.Z, vb.Z}} {
				// Vertex colours are linear, and what the eye tells apart is nearer their square roots.
				c[k] *= float32(math.Sqrt(float64(max(0, x[0]+t*(x[1]-x[0])))))
			}
		}
		return c
	}
}

// findEdges collects the edges of pm no shorter than least along which paint changes colour.
func (pm *paintedMesh) findEdges(paint func(a, b uint32, t float32) [3]float32, least float32) {
	if paint == nil {
		return
	}
	p := pm.prim
	slot := make([]int, len(p.Positions))
	use := func(v uint32) int {
		if slot[v] == 0 {
			pm.verts = append(pm.verts, v)
			slot[v] = len(pm.verts)
		}
		return slot[v] - 1
	}
	edges := make([][2]uint32, 0, corners(p))
	for t := 0; t+2 < corners(p); t += 3 {
		for k := range 3 {
			a, b := corner(p, t+k), corner(p, t+(k+1)%3)
			if max(a, b) < uint32(len(p.Positions)) {
				edges = append(edges, [2]uint32{min(a, b), max(a, b)})
			}
		}
	}
	slices.SortFunc(edges, func(a, b [2]uint32) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1])) })
	for _, e := range slices.Compact(edges) {
		rest := p.Positions[e[0]].Dist(p.Positions[e[1]])
		if !(rest >= least) {
			continue
		}
		const steps = 6
		var lo, hi [3]float32
		for k := range steps + 1 {
			c := paint(e[0], e[1], float32(k)/steps)
			if k == 0 {
				lo, hi = c, c
			}
			for x := range 3 {
				lo[x], hi[x] = min(lo[x], c[x]), max(hi[x], c[x])
			}
		}
		if max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2]) > paintedContrast {
			pm.edges = append(pm.edges, paintedEdge{a: use(e[0]), b: use(e[1]), rest: rest})
		}
	}
}

// pose returns where the vertices verts of pm go under the skin's matrices.
func (pm *paintedMesh) pose(verts []uint32, mats []math3d.Mat4) []math3d.Vec3 {
	out := make([]math3d.Vec3, len(verts))
	for i, v := range verts {
		w := pm.prim.Weights0[v]
		for k, x := range [4]float32{w.X, w.Y, w.Z, w.W} {
			if j := int(pm.prim.Joints0[v][k]); x != 0 && j < len(mats) {
				out[i] = out[i].Add(mats[j].TransformPoint(pm.prim.Positions[v]).Scale(x))
			}
		}
	}
	return out
}

// bones names what the two ends of an edge follow with at least a fifth of their weight, the strongest first.
func (pm *paintedMesh) bones(doc *gltf.Document, ends ...uint32) []string {
	share := map[int]float32{}
	for _, v := range ends {
		w := pm.prim.Weights0[v]
		for k, x := range [4]float32{w.X, w.Y, w.Z, w.W} {
			share[int(pm.prim.Joints0[v][k])] += x / float32(len(ends))
		}
	}
	joints := doc.Skins[pm.skin].Joints
	var js []int
	for j, x := range share {
		if x > 0.2 && j < len(joints) && joints[j] >= 0 && joints[j] < len(doc.Nodes) {
			js = append(js, j)
		}
	}
	slices.SortFunc(js, func(a, b int) int { return cmp.Or(cmp.Compare(share[b], share[a]), cmp.Compare(a, b)) })
	var out []string
	for _, j := range js {
		out = append(out, doc.Nodes[joints[j]].Name)
	}
	return out
}
