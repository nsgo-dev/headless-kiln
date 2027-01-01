package scenemeshops

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelodshell"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// shellCoarsest is the largest error shellPlan tries, as a share of the bounding diagonal, shellFinest the smallest, which no screen shows, and shellOctave how many it tries for each halving.
	shellCoarsest = 0.25
	shellFinest   = 3e-5
	shellOctave   = 8
	// shellShape is the largest error a shell may take as a share of its middle extent, past which it no longer reads as what it is. Only a budget nothing else meets goes past it, by the shares of shellLoose, the first of them before a shell as important as shellLimb goes, such as an arm.
	shellShape = 0.16
	shellLimb  = 0.13
	// shellSheet is the share of its middle extent up to which a shell is a sheet rather than a solid.
	shellSheet = 0.02
	// shellBox is how many times farther than its bound a plain box may lie from a shell to stand for it.
	shellBox = 1.6
	// shellFull is the share of a plain box a shell fills at least for the box to stand for it farther off than shellShape has it: a wheel, an arch or a boulder fills less.
	shellFull = 0.8
	// shellBend is the largest error, as a share of its middle extent, a bent bar such as the strap over a lid may take and still read as one, and shellBent how many more triangles than edge collapses leave it is worth, which crumple it.
	shellBend = 0.11
	shellBent = 1.2
	// shellUnder is the share of its triangles a band has over the same shell at least to lie on it.
	shellUnder = 0.5
	// shellWreck is the share of its middle extent from which on an error leaves nothing of a shell but splinters.
	shellWreck = 0.5
	// shellTight is how many bounds, each half the one before, collapses that leave out the UVs of a shell are tried with.
	shellTight = 4
	// shellSpots is how many spots of a level tell how far it lies from the model.
	shellSpots = 4096
	// shellClear is how far, as a share of the bounding diagonal, a shell stands clear of the rest from, and shellMissing the share of what shows of a model that the second way of drawing a level may leave out of such.
	shellClear   = 0.05
	shellMissing = 0.2
	// shellShows is the error, as a share of the bounding diagonal, up to which no second drawing of a level makes a difference to see.
	shellShows = 0.001
	// shellAlike is the share of how far one shell stands out that another stands out at least to be its like.
	shellAlike = 0.99
	// shellCovered is how many triangles of each side of a shell are looked at to tell whether anything sees it.
	shellCovered = 6
	// shellOutline is the share of the triangles an extruded outline takes with whole columns below which edge collapses decimate it instead.
	shellOutline = 0.8
	// shellMissed weighs leaving a shell out against drawing it wrong by the same distance.
	shellMissed = 2
	// shellPatch weighs a detail of another colour than what lies under it by its area, and shellRow one of shellRowOf and more alike, such as the bolts of a flange, whose pattern shows.
	shellPatch = 45
	shellRow   = 1.4
	shellRowOf = 6
	// shellMany is how many shells alike hide that some of them are drawn finer than the others, which they are when the rest of the model leaves more than what shellSpent is short of the budget.
	shellMany  = 32
	shellSpent = 0.9
	// shellGoing is how many times the error of a level a shell may be worth and still leave to have the others drawn finer. The bolts of a flange never do: they are what tells it from a plain rim.
	shellGoing = 2.2
	// shellLine is the share of the model's bounding diagonal from which on a shell shows as a shape of its own, one as wide as that, such as the nut of a cap, or one twice as long as it is wide, such as its strap, and leaves only once its error is due.
	shellLine = 0.04
	// shellSmall is the share of the model's bounding diagonal up to which a shell is a detail a far level may leave out.
	shellSmall = 0.15
	// shellThin is the share up to which a rod or a string is one, however long.
	shellThin = 0.008
	// shellTiny is the share up to which its number of sides does not show.
	shellTiny = 0.03
	// shellVaries is how far apart two joint weights or colour channels, from 0 to 1, may lie and still count as the same.
	shellVaries = 0.02
	// shellMisses is how many finer steps in a row may be over the budget before a set of shells, whose triangles grow with every step, is not tried at another.
	shellMisses = 2
	// shellHiddenSamples is how many triangles of a shell are looked at from outside to tell whether anything sees it.
	shellHiddenSamples = 96
)

// shellKin is how many times longer, along the shortest, middle and longest side, one shell may be than another of the same make, such as the links of a chain that hangs from a longer one.
var shellKin = [3]float64{1.6, 1.6, 1.8}

// shellColumns are the shares of its error an outline may spend on losing columns before edge collapses take the rest.
var shellColumns = []float64{0.5, 0.85, 0}

// shellRoom are the shares of its budget a level may take to keep its bands from crumpling, the least that leaves nothing else out.
var shellRoom = []float64{1, 1.1, 1.2}

var shellLoose = []float64{0.23, 0.35, 0.5, 0.7, 1, math.Inf(1)}

// shellStep is an error and the share of a shell's middle extent it may not go past.
type shellStep struct{ err, shape float64 }

// shellPlan decimates a model shell by shell. Edge collapses over a whole part spend its triangles where the numbers fall, which tears a neck, flattens one bolt of a circle and keeps another; here every shell gets the triangles that bring it within one error, the same for all of them, so equal shells stay equal. Shells that are stacks of rings lose whole rings and sides (scenelodshell), the others are decimated by themselves. A shell no one sees from outside goes first, and one smaller than the error it would stand for goes whole.
type shellPlan struct {
	b     *scenemodel.Built
	opts  scenemesh.MeshProcessOptions
	diag  float64
	draws []*shellDrawable
	// groups are the shells redrawn with the same sides, most of them one alone, and sets the groups that look alike, such as the bolts of a flange, which get the same detail.
	groups [][]*shellUnit
	sets   [][][]*shellUnit
	// kinds are the sets that may go, those gather gave one price together: they go and come back as one.
	kinds [][][][]*shellUnit
	units []*shellUnit
	// seen are the triangles of the model at rest that are not hidden inside it.
	seen [][3][3]float64
	// world are all its triangles at rest, and face the surface they make, once surface has run.
	world []shellTri
	face  *shellFace
	steps []shellStep
	// bent is set while the levels are drawn the second way, which keeps bent bars bent, has a box stand only for a shell that fills it, and leaves out the sides nothing sees and then whole details before it lets shells fall apart.
	bent bool
	// charts is set while the collapses keep the borders of UV charts no texture uses, and nothing is done for the bands on a shell.
	charts bool
	// covered finds the sides of a box or a band that the shells stays reports true for hide, once look has run, and shown reports whether anything sees a triangle of the model.
	covered func(u *shellUnit, stays func(o *shellUnit) bool) scenelodshell.Sides
	shown   func(ti int32) bool
	// going are the sets that may be left out to keep the rest from falling apart, those that show least first.
	going [][][]*shellUnit
}

type shellDrawable struct {
	d   *scenemodel.Drawable
	src *scenelodshell.Source
	// first is where the vertices of each part start among src's.
	first []int
	units []*shellUnit
	// scales takes a distance in the space of each part to the world, and morphs holds the parts' morph targets.
	scales []float64
	morphs [][]scenemodel.MorphTarget
	// uvs holds the texture coordinates of src's vertices whether anything samples them or not, empty when no part has any.
	uvs [][2]float64
}

type shellUnit struct {
	in    *shellDrawable
	tris  []int32
	rings *scenelodshell.Rings
	box   *scenelodshell.Box
	band  *scenelodshell.Band
	// on is the shell a band lies on, one more than its place among the plan's, and under the error in the world the bands on a shell hold it to, 0 without any: one drawn coarser than they are shows through them.
	on    int32
	under float64
	// parts are the parts the shell has triangles in.
	parts []int
	// scale takes a distance in the drawable's space to the world.
	scale float64
	// extent is the size of the shell's bounding box in the world, sorted.
	extent [3]float64
	// missed is the error of leaving the shell out: 0 for one nothing sees, infinite for one that has to stay.
	missed float64
	hidden bool
	// lost is missed for a shell of any size, which only a level that would fall apart otherwise asks for, stays is set for one a part would be empty without, and turn is the place of the shell in the order of going, past the last for one that stays.
	lost  float64
	stays bool
	turn  int
	// varied is set where the joint influences, vertex colours or morph targets change along the shell. How far it moved says nothing about what those lose, so its rings stay, and what a budget has left over goes to it.
	varied bool
	// joined is set for one made of several that touch.
	joined bool
	// cut is set where a seam of the texture ends inside the shell and has to stay.
	cut bool
	// front is the direction one of the shell's sides faces.
	front  scenelodshell.Vec
	levels map[int]*shellLevel
	// spare holds the levels at the other setting of bent, the same ones for a shell both draw alike.
	spare map[int]*shellLevel
	// bare are the sides of its box or band the second way of drawing levels leaves out.
	bare scenelodshell.Sides
	// other holds levels, spare and bare at the other setting of charts, nil for a shell that draws alike at both.
	other *shellDrawn
	// surface finds the shell's triangles by place, once shader has run; their numbers count from its first.
	surface *scenecore7.SurfaceBVH
}

// shellDrawn is what a shell looks like at the errors.
type shellDrawn struct {
	levels, spare map[int]*shellLevel
	bare          scenelodshell.Sides
}

// shellLevel is a shell at one of the errors: left out, whole, redrawn or decimated.
type shellLevel struct {
	tris    int
	err     float64
	dropped bool
	whole   bool
	fit     scenelodshell.Fit
	// faces draws the shell as a box, where box is set, or a band.
	faces func() []scenelodshell.Face
	box   bool
	parts []scenemodel.Part
	// free is set for parts collapse has taken the UVs from.
	free bool
}

// newShellPlan prepares to decimate b shell by shell the way opts has it, leaving the drawables of whole as they are, or returns nil when edge collapses over the parts serve it as well: when it is one shell, which has no other to share its triangles with and meets a count to the triangle that whole rings and sides would fall short of, or has attributes only the simplifier carries. diag is the bounding diagonal of b.
func newShellPlan(ctx context.Context, b *scenemodel.Built, opts scenemesh.MeshProcessOptions, diag float64, whole map[*scenemodel.Drawable]bool) (*shellPlan, error) {
	if diag <= 0 {
		return nil, nil
	}
	p := &shellPlan{b: b, opts: opts, diag: diag}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	var world []shellTri
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		own := !whole[d]
		if own {
			for pi := range d.Parts {
				if len(d.Parts[pi].Mesh.Custom) > 0 || !scenecore2.SkinLengthsMatch(&d.Parts[pi]) {
					return nil, nil
				}
			}
		}
		sd := newShellDrawable(d)
		if len(sd.src.Tris) == 0 {
			continue
		}
		at := sd.world(jms)
		base := len(p.units)
		of := make([]int32, len(sd.src.Tris))
		if own {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			p.draws = append(p.draws, sd)
			sd.measure(jms)
			units, err := sd.shells(ctx, opts, shellFinest*diag)
			if err != nil {
				return nil, err
			}
			for i, u := range units {
				for _, t := range u.tris {
					of[t] = int32(base + i)
				}
				p.units = append(p.units, u)
			}
			p.measure(sd, at)
		} else {
			for i := range of {
				of[i] = -1
			}
		}
		still := d.Skin == nil && len(d.MorphTargetNames()) == 0
		for t, tri := range sd.src.Tris {
			m := &d.Parts[sd.src.Parts[t]].Material
			world = append(world, shellTri{
				p: [3][3]float64{at[tri[0]], at[tri[1]], at[tri[2]]}, unit: of[t], d: d, still: still,
				solid: m.AlphaMode == render3d.AlphaOpaque && m.Transmission == 0 && m.DepthWrite != scenemodel.DepthWriteOff, material: d.Parts[sd.src.Parts[t]].MaterialID,
			})
		}
	}
	if len(p.units) < 2 {
		return nil, nil
	}
	if err := p.look(ctx, world); err != nil {
		return nil, err
	}
	for _, t := range world {
		if t.unit < 0 || !p.units[t.unit].hidden {
			p.seen = append(p.seen, t.p)
		}
	}
	// From fine to coarse, and then turned round.
	shape, loose := shellShape, shellLoose
	for e := shellFinest; e < shellCoarsest; e *= math.Exp2(1.0 / shellOctave) {
		if e > shellLimb && shape == shellShape {
			for ; loose[0] < 0.5; loose = loose[1:] {
				shape = loose[0]
				p.steps = append(p.steps, shellStep{diag * shellLimb, shape})
			}
		}
		p.steps = append(p.steps, shellStep{diag * e, shape})
	}
	for _, shape := range loose {
		p.steps = append(p.steps, shellStep{diag * shellCoarsest, shape})
	}
	slices.Reverse(p.steps)
	p.group()
	p.match()
	p.gather()
	p.keepParts()
	p.queue()
	return p, nil
}

func newShellDrawable(d *scenemodel.Drawable) *shellDrawable {
	sd := &shellDrawable{d: d, src: &scenelodshell.Source{}}
	normals, textured, mapped := true, false, false
	for pi := range d.Parts {
		m := &d.Parts[pi].Mesh
		normals = normals && len(m.Normals) == len(m.Positions)
		mapped = mapped || len(m.UVs) == len(m.Positions) && len(m.UVs) > 0
		textured = textured || len(m.UVs) == len(m.Positions) && len(m.UVs) > 0 && (hasTexture(&d.Parts[pi].Material) || slices.ContainsFunc(d.Parts[pi].Variants, func(v scenemodel.PartVariant) bool { return hasTexture(&v.Material) }))
	}
	for pi := range d.Parts {
		m := &d.Parts[pi].Mesh
		base := int32(len(sd.src.Pos))
		sd.first = append(sd.first, int(base))
		for v, q := range m.Positions {
			sd.src.Pos = append(sd.src.Pos, vec64(q))
			if normals {
				sd.src.Normals = append(sd.src.Normals, vec64(m.Normals[v]))
			}
			if mapped {
				var uv [2]float64
				if len(m.UVs) == len(m.Positions) {
					uv = [2]float64{float64(m.UVs[v].X), float64(m.UVs[v].Y)}
				}
				sd.uvs = append(sd.uvs, uv)
			}
		}
		tri := func(a, b, c uint32) {
			sd.src.Tris = append(sd.src.Tris, [3]int32{base + int32(a), base + int32(b), base + int32(c)})
			sd.src.Parts = append(sd.src.Parts, int32(pi))
		}
		if len(m.Indices) > 0 {
			for i := 0; i+2 < len(m.Indices); i += 3 {
				tri(m.Indices[i], m.Indices[i+1], m.Indices[i+2])
			}
		} else {
			for i := 0; i+2 < len(m.Positions); i += 3 {
				tri(uint32(i), uint32(i+1), uint32(i+2))
			}
		}
	}
	if textured {
		sd.src.UVs = sd.uvs
	}
	return sd
}

// hasTexture reports whether m samples a texture, which the UVs of its parts then place.
func hasTexture(m *scenemodel.Material) bool {
	return slices.ContainsFunc([]*scenemodel.Texture{
		m.BaseColorTexture, m.NormalTexture, m.MetallicRoughnessTexture, m.RoughnessTexture, m.OcclusionTexture, m.EmissiveTexture,
		m.ClearcoatTexture, m.ClearcoatRoughnessTexture, m.ClearcoatNormalTexture, m.TransmissionTexture, m.ThicknessTexture, m.AnisotropyTexture,
		m.SheenColorTexture, m.SheenRoughnessTexture, m.SubsurfaceTexture, m.SubsurfaceColorTexture, m.SpecularTexture, m.SpecularColorTexture,
		m.IridescenceTexture, m.IridescenceThicknessTexture, m.HeightTexture, m.DisplacementTexture, m.TintMaskTexture,
		m.DetailAlbedoTexture, m.DetailNormalTexture, m.DetailMaskTexture, m.OutlineWidthSource.Texture,
		m.Toon.ShadeMultiplyTexture, m.Toon.ShadingShiftTexture, m.Toon.RimMultiplyTexture, m.Toon.UVAnimationMaskTexture,
	}, func(t *scenemodel.Texture) bool { return t != nil })
}

func vec64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

// world returns where the vertices of sd lie at rest.
func (sd *shellDrawable) world(jms map[*scenemodel.Skin][]math3d.Mat4) [][3]float64 {
	var out [][3]float64
	for pi := range sd.d.Parts {
		p := &sd.d.Parts[pi]
		at := scenecore5.RestVertexMatrices(sd.d, p, jms)
		for v, q := range p.Mesh.Positions {
			out = append(out, vec64(at(v).TransformPoint(q)))
		}
	}
	return out
}

// measure sets the scales and the morph targets of sd's parts.
func (sd *shellDrawable) measure(jms map[*scenemodel.Skin][]math3d.Mat4) {
	sd.scales, sd.morphs = make([]float64, len(sd.d.Parts)), make([][]scenemodel.MorphTarget, len(sd.d.Parts))
	for pi := range sd.d.Parts {
		if sd.scales[pi] = partScale(sd.d, &sd.d.Parts[pi], jms); sd.scales[pi] == 0 {
			sd.scales[pi] = 1
		}
		if len(sd.d.MorphTargetNames()) > 0 {
			sd.morphs[pi] = sd.d.MorphTargets(pi)
		}
	}
}

// varies reports whether the joint influences, the vertex colours or the morph targets of tris change within a part. Morph targets that move all of it alike, up to still in the world, do not count.
func (sd *shellDrawable) varies(tris []int32, still float64) bool {
	first := map[int32]int32{}
	for _, t := range tris {
		pi := sd.src.Parts[t]
		for _, v := range sd.src.Tris[t] {
			v -= int32(sd.first[pi])
			if o, ok := first[pi]; !ok {
				first[pi] = v
			} else if sd.differ(int(pi), o, v, still) {
				return true
			}
		}
	}
	return false
}

// differ reports whether vertices a and b of part pi have other joint influences, colours or morph targets.
func (sd *shellDrawable) differ(pi int, a, b int32, still float64) bool {
	p := &sd.d.Parts[pi]
	apart := func(x, y math3d.Vec4) bool {
		return max(math.Abs(float64(x.X-y.X)), math.Abs(float64(x.Y-y.Y)), math.Abs(float64(x.Z-y.Z)), math.Abs(float64(x.W-y.W))) > shellVaries
	}
	n := len(p.Mesh.Positions)
	if scenecore2.PartSkinned(sd.d, p) {
		weight := func(v int32, joint uint16) (w float64) {
			at := p.Skin.Weights[v]
			for k, x := range [4]float32{at.X, at.Y, at.Z, at.W} {
				if p.Skin.Joints[v][k] == joint {
					w += float64(x)
				}
			}
			return w
		}
		for _, v := range [2]int32{a, b} {
			for _, joint := range p.Skin.Joints[v] {
				if math.Abs(weight(a, joint)-weight(b, joint)) > shellVaries {
					return true
				}
			}
		}
	}
	if len(p.VertexColors) == n && apart(p.VertexColors[a], p.VertexColors[b]) || len(p.Mesh.LinearColors) == n && apart(p.Mesh.LinearColors[a], p.Mesh.LinearColors[b]) {
		return true
	}
	if len(p.Mesh.Colors) == n {
		for shift := 0; shift < 32; shift += 8 {
			if math.Abs(float64((p.Mesh.Colors[a]>>shift)&0xFF)-float64((p.Mesh.Colors[b]>>shift)&0xFF)) > 255*shellVaries {
				return true
			}
		}
	}
	for _, m := range sd.morphs[pi] {
		if len(m.Positions) == n && float64(m.Positions[a].Sub(m.Positions[b]).Len())*sd.scales[pi] > still {
			return true
		}
		for _, set := range m.Colors {
			if len(set) == n && apart(set[a], set[b]) {
				return true
			}
		}
	}
	return false
}

// shells takes sd apart. Open shells that are no stacks of rings but touch each other stay together, so that the simplifier keeps them joined. still is how far apart morph targets may move two vertices and count as moving them alike.
func (sd *shellDrawable) shells(ctx context.Context, opts scenemesh.MeshProcessOptions, still float64) ([]*shellUnit, error) {
	weld := sd.src.Weld()
	var out, rest []*shellUnit
	for _, tris := range sd.src.Shells() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		u := &shellUnit{in: sd, tris: tris, varied: sd.varies(tris, still), levels: map[int]*shellLevel{}, spare: map[int]*shellLevel{}}
		// Losing rings and sides moves the open borders that LockBorder keeps.
		if opts.Simplify == nil && !u.varied && (!opts.LockBorder || sd.src.Closed(tris)) {
			u.rings = scenelodshell.FindRings(sd.src, tris)
			// A ring or a side that goes would close a seam that ends there, which only FreeSeams allows.
			if u.cut = u.rings != nil && len(sd.uvs) > 0 && !opts.FreeSeams && u.rings.Cut(sd.uvs); u.cut {
				u.rings = nil
			}
		}
		if u.rings != nil {
			u.front = u.rings.Front()
		}
		out = append(out, u)
		if u.rings == nil && (opts.Simplify != nil || !sd.src.Closed(tris)) {
			rest = append(rest, u)
		}
	}
	owner := map[int32]*shellUnit{}
	into := map[*shellUnit]*shellUnit{}
	root := func(u *shellUnit) *shellUnit {
		for into[u] != nil {
			u = into[u]
		}
		return u
	}
	for _, u := range rest {
		for _, t := range u.tris {
			for _, v := range sd.src.Tris[t] {
				o := owner[weld[v]]
				if o == nil {
					owner[weld[v]] = u
					continue
				}
				if a, b := root(o), root(u); a != b {
					into[b] = a
				}
			}
		}
	}
	for _, u := range rest {
		if r := root(u); r != u {
			r.tris = append(r.tris, u.tris...)
			r.joined = true
		}
	}
	for _, u := range out {
		if u.joined {
			u.varied = sd.varies(u.tris, still)
		}
		if u.rings == nil && !u.joined && !u.varied && !u.cut && opts.Simplify == nil {
			u.box = scenelodshell.FindBox(sd.src, u.tris)
		}
		if (u.rings == nil || !u.rings.Round()) && !u.joined && !u.varied && !u.cut && opts.Simplify == nil && (u.box == nil || u.box.Full < shellFull) {
			u.band = scenelodshell.FindBand(sd.src, u.tris)
		}
	}
	out = slices.DeleteFunc(out, func(u *shellUnit) bool { return into[u] != nil })
	for _, u := range out {
		slices.Sort(u.tris)
		for _, t := range u.tris {
			if pi := int(sd.src.Parts[t]); !slices.Contains(u.parts, pi) {
				u.parts = append(u.parts, pi)
			}
		}
		slices.Sort(u.parts)
	}
	sd.units = out
	return out, nil
}

// measure sets the size of sd's shells, whose vertices lie at at.
func (p *shellPlan) measure(sd *shellDrawable, at [][3]float64) {
	for _, u := range sd.units {
		lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for _, t := range u.tris {
			for _, v := range sd.src.Tris[t] {
				for a := range 3 {
					lo[a], hi[a] = min(lo[a], at[v][a]), max(hi[a], at[v][a])
				}
			}
		}
		u.extent = scenecore3.Sub3(hi, lo)
		slices.Sort(u.extent[:])
		for _, pi := range u.parts {
			u.scale = max(u.scale, sd.scales[pi])
		}
		if u.rings != nil {
			// The box of a rod that lies askew is wider than the rod.
			if girth := u.rings.Girth() * u.scale; girth > 0 {
				u.extent[0], u.extent[1] = min(u.extent[0], girth), min(u.extent[1], girth)
			}
		}
	}
}

// shellTri is a triangle of the model at rest.
type shellTri struct {
	p            [3][3]float64
	unit         int32
	d            *scenemodel.Drawable
	still, solid bool
	material     uint32
}

// look finds the shells nothing outside the model sees and what leaving each small one out would cost.
func (p *shellPlan) look(ctx context.Context, world []shellTri) error {
	tris := make([][3][3]float64, len(world))
	for i, t := range world {
		tris[i] = t.p
	}
	bvh := scenecore8.NewSurfaceBVH(tris)
	p.world = world
	of := make([][]int32, len(p.units))
	for i, t := range world {
		if t.unit >= 0 {
			of[t.unit] = append(of[t.unit], int32(i))
		}
	}
	inParallel(ctx, len(p.units), func(i int) { p.hide(i, of[i], world, bvh) })
	inParallel(ctx, len(p.units), func(i int) { p.price(i, of[i], world, bvh) })
	for _, u := range p.units {
		if u.on > 0 {
			o, bend := p.units[u.on-1], shellBend*u.extent[1]
			if o.under == 0 || bend < o.under {
				o.under = bend
			}
		}
	}
	for _, u := range p.units {
		if u.alike() {
			u.spare = u.levels
		}
	}
	index := map[*shellUnit]int{}
	for i, u := range p.units {
		index[u] = i
	}
	p.covered = func(u *shellUnit, stays func(o *shellUnit) bool) scenelodshell.Sides {
		return p.cover(u, of[index[u]], world, bvh, stays)
	}
	p.shown = func(ti int32) bool {
		return world[ti].unit >= 0 && shellTriSeen(bvh, world, ti, p.diag, func(t *shellTri) bool { return t.solid && t.d == world[ti].d })
	}
	return ctx.Err()
}

// inParallel calls do for every number below n, several at a time, until ctx ends.
func inParallel(ctx context.Context, n int, do func(i int)) {
	var wg sync.WaitGroup
	next := make(chan int)
	for range min(runtime.GOMAXPROCS(0), n) {
		wg.Go(func() {
			for i := range next {
				if ctx.Err() == nil {
					do(i)
				}
			}
		})
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
}

// hide sets whether nothing sees shell i, whose triangles are own. Only the surfaces of its own drawable hide it: a game may open the lid of a chest, a clip in the file or not.
func (p *shellPlan) hide(i int, own []int32, world []shellTri, bvh *scenecore7.SurfaceBVH) {
	u := p.units[i]
	if p.opts.KeepHidden || !world[own[0]].still {
		return
	}
	u.hidden = true
	for k := 0; k < len(own) && u.hidden; k += max(1, len(own)/shellHiddenSamples) {
		u.hidden = !shellTriSeen(bvh, world, own[k], p.diag, func(t *shellTri) bool { return t.solid && t.d == u.in.d })
	}
}

// price sets what leaving shell i out costs.
func (p *shellPlan) price(i int, own []int32, world []shellTri, bvh *scenecore7.SurfaceBVH) {
	u := p.units[i]
	if u.hidden {
		return
	}
	u.missed, u.lost = math.Inf(1), math.Inf(1)
	stride := max(1, len(own)/shellHiddenSamples)
	size := scenecore4.Vec3Len(u.extent)
	large := size > shellSmall*p.diag && u.extent[1] > shellThin*p.diag
	// far is how far the shell stands out from the larger ones, which stay longer, and under the material most of it lies on.
	far, same, other := 0.0, 0, 0
	on := map[int32]int{}
	for k := 0; k < len(own); k += stride {
		t := &world[own[k]]
		center := scale3(scenecore1.Add3(t.p[0], scenecore1.Add3(t.p[1], t.p[2])), 1.0/3)
		for _, q := range [][3]float64{t.p[0], t.p[1], t.p[2], center} {
			ti, dist := bvh.Closest(q, func(ti int32) bool {
				o := world[ti].unit
				return o < 0 || !p.units[o].hidden && scenecore4.Vec3Len(p.units[o].extent) > 1.001*size
			})
			if ti < 0 {
				return
			}
			far = max(far, dist)
			on[world[ti].unit]++
			if world[ti].material == t.material {
				same++
			} else {
				other++
			}
		}
	}
	if u.band != nil {
		for o, n := range on {
			if o >= 0 && float64(n) > shellUnder*float64(same+other) {
				u.on = o + 1
			}
		}
	}
	u.lost = shellMissed * far
	if other > same {
		// A patch of another colour, such as an eye, is missed however flat it lies, the more the larger it is.
		u.lost = max(u.lost, shellPatch*u.extent[1]*u.extent[1]/p.diag)
	}
	if !large {
		u.missed = u.lost
	}
}

// cover returns the sides of u, a box or a band whose triangles are own, that it and the shells of its drawable stays reports true for hide, such as the back of a strap on a chest.
func (p *shellPlan) cover(u *shellUnit, own []int32, world []shellTri, bvh *scenecore7.SurfaceBVH, stays func(o *shellUnit) bool) scenelodshell.Sides {
	if p.opts.KeepHidden || !world[own[0]].still {
		return 0
	}
	var side func(p, n scenelodshell.Vec) int
	switch {
	case u.band != nil:
		side = u.band.Side
	case u.box != nil:
		side = u.box.Side
	default:
		return 0
	}
	var of [6][]int32
	for k, t := range u.tris {
		v := u.in.src.Tris[t]
		a, b, c := u.in.src.Pos[v[0]], u.in.src.Pos[v[1]], u.in.src.Pos[v[2]]
		n := scenecore3.Cross3(scenecore3.Sub3(b, a), scenecore3.Sub3(c, a))
		if l := scenecore4.Vec3Len(n); l > 0 {
			if s := side(scale3(scenecore1.Add3(a, scenecore1.Add3(b, c)), 1.0/3), scale3(n, 1/l)); s >= 0 {
				of[s] = append(of[s], own[k])
			}
		}
	}
	var bare scenelodshell.Sides
	for s, tris := range of {
		seen := len(tris) == 0
		for k := 0; k < len(tris) && !seen; k += max(1, len(tris)/shellCovered) {
			seen = shellTriSeen(bvh, world, tris[k], p.diag, func(t *shellTri) bool {
				return t.solid && t.d == u.in.d && (p.units[t.unit] == u || stays(p.units[t.unit]))
			})
		}
		if !seen {
			bare |= 1 << s
		}
	}
	return bare
}

// shellRays are the directions shellTriSeen looks in, spread evenly over the sphere.
var shellRays = func() [][3]float64 {
	const n = 96
	out := make([][3]float64, n)
	golden := math.Pi * (3 - math.Sqrt(5))
	for i := range n {
		y := 1 - (float64(i)+0.5)*2/n
		r := math.Sqrt(1 - y*y)
		out[i] = [3]float64{math.Cos(golden*float64(i)) * r, y, math.Sin(golden*float64(i)) * r}
	}
	return out
}()

// shellTriSeen reports whether a ray from the middle or near a corner of triangle ti leaves the model past the triangles hides takes.
func shellTriSeen(bvh *scenecore7.SurfaceBVH, world []shellTri, ti int32, diag float64, hides func(t *shellTri) bool) bool {
	t := &world[ti]
	center := scale3(scenecore1.Add3(t.p[0], scenecore1.Add3(t.p[1], t.p[2])), 1.0/3)
	n := scenecore3.Cross3(scenecore3.Sub3(t.p[1], t.p[0]), scenecore3.Sub3(t.p[2], t.p[0]))
	dirs := shellRays
	if l := scenecore4.Vec3Len(n); l > 0 {
		dirs = append([][3]float64{scale3(n, 1/l), scale3(n, -1/l)}, dirs...)
	}
	eps := 1e-5 * diag
	for k := -1; k < 3; k++ {
		o := center
		if k >= 0 {
			for a := range 3 {
				o[a] += 0.95 * (t.p[k][a] - center[a])
			}
		}
		for _, d := range dirs {
			hit := false
			bvh.Walk(o, d, eps, 2*diag, func(i int32) bool {
				if i == ti || !hides(&world[i]) {
					return true
				}
				if at, ok := scenecore6.RayTri(o, d, &bvh.Tris[i]); ok && at > eps {
					hit = true
					return false
				}
				return true
			})
			if !hit {
				return true
			}
		}
	}
	return false
}

// group puts the shells that stand around one line inside each other together, to be redrawn with the same sides.
func (p *shellPlan) group() {
	type turned struct {
		u *shellUnit
		x scenelodshell.Axis
		// lo and hi bound the line along the X axis, with room for one a little askew beside it.
		lo, hi float64
	}
	for _, sd := range p.draws {
		var turn []turned
		parent := map[*shellUnit]*shellUnit{}
		root := func(u *shellUnit) *shellUnit {
			for parent[u] != nil {
				u = parent[u]
			}
			return u
		}
		for _, u := range sd.units {
			if u.hidden || u.rings == nil {
				continue
			}
			x, ok := u.rings.Axis()
			if !ok {
				continue
			}
			room := 0.03*x.Radius + 0.05*scenecore4.Vec3Len(scenecore3.Sub3(x.To, x.From))
			turn = append(turn, turned{u, x, min(x.From[0], x.To[0]) - room, max(x.From[0], x.To[0]) + room})
		}
		// Only lines side by side are compared, so that a field of thousands of studs takes no time for each pair of them.
		slices.SortStableFunc(turn, func(a, b turned) int { return cmp.Compare(a.lo, b.lo) })
		var beside []turned
		for _, t := range turn {
			beside = slices.DeleteFunc(beside, func(o turned) bool { return o.hi < t.lo })
			for _, o := range beside {
				if a, b := root(o.u), root(t.u); a != b && t.x.Nested(o.x) {
					parent[b] = a
				}
			}
			beside = append(beside, t)
		}
		at := map[*shellUnit]int{}
		for _, u := range sd.units {
			r := root(u)
			i, ok := at[r]
			if !ok {
				i = len(p.groups)
				at[r] = i
				p.groups = append(p.groups, nil)
			}
			p.groups[i] = append(p.groups[i], u)
		}
	}
	for _, g := range p.groups {
		if len(g) < 2 {
			continue
		}
		for _, u := range g {
			u.front = g[0].front
		}
	}
}

// match finds the groups that look alike and gives their shells one size and one price for leaving them out, so that they change together.
func (p *shellPlan) match() {
	type look struct{ shells, tris, columns, seen int }
	of := func(g []*shellUnit) look {
		l := look{shells: len(g)}
		for _, u := range g {
			l.tris += len(u.tris)
			if u.rings != nil {
				l.columns += u.rings.Columns()
			}
			if u.hidden {
				l.seen++
			}
		}
		return l
	}
	at := map[look][]int{}
	for _, g := range p.groups {
		l := of(g)
		found := -1
		for _, i := range at[l] {
			o := p.sets[i][0]
			same := true
			for k, u := range g {
				for a := range 3 {
					// A hexagon's box is up to a sixth wider one way than the other.
					same = same && math.Abs(u.extent[a]-o[k].extent[a]) <= 0.2*max(u.extent[a], o[k].extent[a])
				}
			}
			if same {
				found = i
				break
			}
		}
		if found < 0 {
			found = len(p.sets)
			p.sets = append(p.sets, nil)
			at[l] = append(at[l], found)
		}
		p.sets[found] = append(p.sets[found], g)
	}
	for _, set := range p.sets {
		for k := range set[0] {
			extent, missed := set[0][k].extent, set[0][k].missed
			for _, g := range set {
				missed = max(missed, g[k].missed)
				for a := range 3 {
					extent[a] = max(extent[a], g[k].extent[a])
				}
			}
			if len(set) >= shellRowOf {
				missed *= shellRow
			}
			for _, g := range set {
				g[k].extent, g[k].missed = extent, missed
			}
		}
	}
}

// gather gives sets of the same make and about the same size, such as the links of a chain that lie at different angles, one price for leaving them out, the mean of theirs: all of them go, or none.
func (p *shellPlan) gather() {
	kin := func(a, b *shellUnit) bool {
		for k := range 3 {
			if max(a.extent[k], b.extent[k]) > shellKin[k]*min(a.extent[k], b.extent[k]) {
				return false
			}
		}
		return a.in == b.in && len(a.tris) == len(b.tris) && slices.Equal(a.parts, b.parts) && (a.rings == nil) == (b.rings == nil) && (a.rings == nil || a.rings.Columns() == b.rings.Columns())
	}
	for _, set := range p.sets {
		u := set[0][0]
		if u.hidden || math.IsInf(u.missed, 1) {
			continue
		}
		i := -1
		if len(set[0]) == 1 {
			i = slices.IndexFunc(p.kinds, func(k [][][]*shellUnit) bool { return len(k[0][0]) == 1 && kin(k[0][0][0], u) })
		}
		if i < 0 {
			i = len(p.kinds)
			p.kinds = append(p.kinds, nil)
		}
		p.kinds[i] = append(p.kinds[i], set)
	}
	for _, kind := range p.kinds {
		if len(kind[0][0]) > 1 {
			continue
		}
		missed, count := 0.0, 0
		for _, set := range kind {
			missed += set[0][0].missed * float64(len(set))
			count += len(set)
		}
		missed /= float64(count)
		for _, set := range kind {
			for _, g := range set {
				g[0].missed = missed
			}
		}
	}
}

// bound is the error, in its drawable's own space, u may take at one of the steps of p, and the one its shape stands.
func (p *shellPlan) bound(u *shellUnit, step int) (e, shape float64) {
	// The same distance shows more on the body of the model than on a detail of it.
	weigh := min(max(math.Cbrt(shellSmall*p.diag/max(u.extent[1], 1e-9*p.diag)), 0.6), 1.2)
	e = p.allowed(weigh * p.steps[step].err / u.scale)
	if p.bent && !p.charts && u.under > 0 {
		e = min(e, u.under/u.scale)
	}
	// A shell without a width, such as one of triangles that have come down to a point, has no shape to keep, however loose the step.
	if u.extent[1] > 0 {
		shape = p.steps[step].shape * u.extent[1] / u.scale
	}
	return e, shape
}

// allowed is the distance e in a drawable's own space, held to the largest the options take.
func (p *shellPlan) allowed(e float64) float64 {
	if p.opts.MaxError > 0 {
		return min(e, float64(p.opts.MaxError))
	}
	return e
}

// alike reports whether both settings of bent draw u the same.
func (u *shellUnit) alike() bool { return u.box == nil && u.band == nil && u.under == 0 }

// solid reports whether u is a solid rather than a sheet.
func (u *shellUnit) solid() bool { return u.extent[0] > shellSheet*u.extent[1] }

// goes reports whether u may be left out at an error of err in the world.
func (p *shellPlan) goes(u *shellUnit, err float64) bool {
	if p.opts.MaxError > 0 {
		err = min(err, float64(p.opts.MaxError)*u.scale)
	}
	return u.missed <= err
}

// misfit reports whether the box of u looks like another thing than u: a wheel, an arch or a boulder fills too little of it.
func (u *shellUnit) misfit() bool {
	return u.box.Full < shellFull && u.box.Error*u.scale > shellShape*u.extent[1]
}

// ready brings the shells of each of groups within the error of step.
func (p *shellPlan) ready(ctx context.Context, groups [][]*shellUnit, step int) error {
	errs := make([]error, len(groups))
	inParallel(ctx, len(groups), func(i int) { errs[i] = p.at(ctx, groups[i], step) })
	return cmp.Or(ctx.Err(), errors.Join(errs...))
}

// at brings the shells of group g within the error of step.
func (p *shellPlan) at(ctx context.Context, g []*shellUnit, step int) error {
	if g[0].levels[step] != nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(g) == 1 {
		u := g[0]
		var l *shellLevel
		e, shape := p.bound(u, step)
		if u.rings != nil {
			fit, ok := u.rings.At(ctx, scenelodshell.Look{Bound: e, Shape: shape, Front: u.front, Tiny: u.extent[1] < shellTiny*p.diag})
			l = ringLevel(u, fit, ok)
		}
		if u.rings == nil || !u.rings.Round() {
			// A solid keeps the triangles of a box, below which it falls flat, unless nothing else meets the budget. One whose UVs are left out keeps them up to the last step, as the borders of its charts would have it, and so does a board.
			least := 1
			free := !p.charts && p.unmapped(u) && !math.IsInf(p.steps[step].shape, 1)
			if u.solid() && (free || p.steps[step].shape < shellWreck) || free && u.box != nil {
				least = min(scenelodshell.BoxTriangles, len(u.tris))
			}
			// Whole columns take as many triangles around the bore of a gear as around its teeth, so an outline spends a part of its error on losing columns and the rest on edge collapses.
			var best *shellLevel
			for _, share := range shellColumns {
				parts := u.source()
				if u.rings == nil {
					share = 0
				}
				if share > 0 {
					if fit, ok := u.rings.At(ctx, scenelodshell.Look{Bound: share * e, Shape: share * shape}); ok && !fit.Whole {
						parts = u.redrawn(fit.Faces)
					}
				}
				sopts := render3d.SimplifyOptions{TargetTriangles: least, MaxError: float32((1 - share) * min(e, shape)), LockBorder: p.opts.LockBorder}
				reach := p.allowed(1.5 * min(e, shape))
				var c *shellLevel
				var err error
				// Collapses past their bound have filled the hollow of a body or folded it, which a tighter one keeps them from.
				for tight := 0; free && c == nil && tight < shellTight; tight++ {
					o := sopts
					o.MaxError /= float32(int(1) << tight)
					if c, err = p.collapse(u, slices.Clone(parts), o, true); err != nil {
						return err
					}
					if !u.near(c.parts, reach) {
						c = nil
					}
				}
				if c == nil {
					if c, err = p.collapse(u, parts, sopts, false); err != nil {
						return err
					}
				}
				if best == nil && u.rings == nil || (best == nil || c.tris < best.tris) && u.near(c.parts, reach) {
					best = c
				}
				if u.rings == nil {
					break
				}
			}
			if l == nil || best != nil && float64(best.tris) < shellOutline*float64(l.tris) {
				l = best
				l.err = min(e, shape) * u.scale
			}
			own := min(e, shape)
			var bare scenelodshell.Sides
			if p.bent && p.steps[step].shape > shellShape {
				bare = u.bare
			}
			// A box looks made on purpose where as few collapses leave a skewed one, so it may lie a little farther off.
			if u.box != nil && u.box.Error <= p.allowed(shellBox*own) && !(p.bent && u.misfit()) && scenelodshell.BoxTriangles <= l.tris && (u.box.Error <= own || l.tris <= 2*scenelodshell.BoxTriangles) {
				l = &shellLevel{tris: scenelodshell.BoxTriangles - 2*bare.Len(), err: u.box.Error * u.scale, box: true, faces: func() []scenelodshell.Face { return u.box.Faces(bare) }}
			}
			if p.bent && u.band != nil {
				bend := shellBend * u.extent[1] / u.scale
				if b, ok := u.band.At(min(own, bend)); ok && b.Triangles < len(u.tris) && (own > bend || float64(b.Triangles) <= shellBent*float64(l.tris)) {
					l = &shellLevel{tris: b.Triangles - 2*b.Lengths()*bare.Len(), err: b.Error * u.scale, faces: func() []scenelodshell.Face { return b.Faces(bare) }}
				}
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		u.levels[step] = l
		return nil
	}
	var sides []int
	for _, u := range g {
		sides = append(sides, u.rings.Sides(false)...)
	}
	slices.Sort(sides)
	sides = slices.Compact(sides)
	best := math.MaxInt
	for _, m := range sides {
		sum := 0
		var fits []*shellLevel
		for _, u := range g {
			e, shape := p.bound(u, step)
			fit, ok := u.rings.At(ctx, scenelodshell.Look{Bound: e, Shape: shape, Sides: m, Front: u.front, Fixed: true})
			if !ok && m < u.rings.Columns() {
				break
			}
			l := ringLevel(u, fit, ok)
			fits, sum = append(fits, l), sum+l.tris
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(fits) == len(g) && sum < best {
			best = sum
			for i, u := range g {
				u.levels[step] = fits[i]
			}
		}
	}
	return nil
}

func ringLevel(u *shellUnit, fit scenelodshell.Fit, ok bool) *shellLevel {
	if !ok || fit.Whole || fit.Triangles >= len(u.tris) {
		return &shellLevel{tris: len(u.tris), whole: true}
	}
	return &shellLevel{tris: fit.Triangles, err: fit.Error * u.scale, fit: fit}
}

// unmapped reports whether u has UVs that no texture uses.
func (p *shellPlan) unmapped(u *shellUnit) bool {
	if p.opts.Simplify != nil || len(u.in.src.UVs) > 0 {
		return false
	}
	any := false
	for _, pi := range u.parts {
		m := &u.in.d.Parts[pi].Mesh
		if len(m.UV2s) > 0 {
			return false
		}
		any = any || len(m.UVs) > 0
	}
	return any
}

// collapse decimates u, whose parts are parts, by itself. With free set it leaves out their UVs, for mapped to put back: the simplifier keeps the borders of their charts at any cost, and a body cut into a chart for each of its sides has nothing but borders to give.
func (p *shellPlan) collapse(u *shellUnit, parts []scenemodel.Part, sopts render3d.SimplifyOptions, free bool) (*shellLevel, error) {
	if free {
		for k := range parts {
			parts[k].Mesh.UVs = nil
		}
	}
	d := &scenemodel.Drawable{Object: u.in.d.Object, Node: u.in.d.Node, Skin: u.in.d.Skin, Parts: parts}
	if len(d.Parts) > 1 && p.opts.Simplify == nil && !p.opts.FreeSeams && scenemesh.Joinable(d) {
		if err := scenemesh.DecimateJoined(d, sopts, &scenemesh.MeshMutator{}, "-decimate"); err != nil {
			return nil, fmt.Errorf("%s decimate: %w", d.Object, err)
		}
	} else if groups := p.meeting(d); len(groups) == 1 && len(groups[0]) == len(d.Parts) {
		if err := scenemesh.DecimateMeeting(d, groups[0], sopts, p.opts.FreeSeams, &scenemesh.MeshMutator{}, "-decimate"); err != nil {
			return nil, fmt.Errorf("%s decimate: %w", d.Object, err)
		}
	} else {
		total := 0
		for pi := range d.Parts {
			total += partTriangles(&d.Parts[pi])
		}
		for pi := range d.Parts {
			o := sopts
			if o.TargetTriangles > 1 {
				o.TargetTriangles = max(1, o.TargetTriangles*partTriangles(&d.Parts[pi])/total)
			}
			m, vc, skin, err := decimatePart(d, pi, p.opts, o)
			if err != nil {
				return nil, fmt.Errorf("%s part %d decimate: %w", d.Object, u.parts[pi], err)
			}
			d.Parts[pi].Mesh, d.Parts[pi].VertexColors, d.Parts[pi].Skin = m, vc, skin
		}
	}
	l := &shellLevel{parts: d.Parts, free: free, err: float64(sopts.MaxError) * u.scale}
	for pi := range d.Parts {
		l.tris += partTriangles(&d.Parts[pi])
	}
	if l.tris >= len(u.tris) {
		return &shellLevel{tris: len(u.tris), whole: true}, nil
	}
	return l, nil
}

// meeting returns the groups of d's parts to decimate as one surface, which only JoinMeeting asks for.
func (p *shellPlan) meeting(d *scenemodel.Drawable) [][]int {
	if len(d.Parts) < 2 || p.opts.Simplify != nil || !p.opts.JoinMeeting {
		return nil
	}
	return scenemesh.MeetingGroups(d)
}

// source returns u's own share of the parts it lies in.
func (u *shellUnit) source() []scenemodel.Part {
	out := make([]scenemodel.Part, len(u.parts))
	for k, pi := range u.parts {
		p := &u.in.d.Parts[pi]
		b := newPartBuilder(p)
		for _, t := range u.tris {
			if int(u.in.src.Parts[t]) == pi {
				b.copyTriangle(u.in.src.Tris[t], int32(u.in.first[pi]))
			}
		}
		out[k] = *p
		out[k].Mesh, out[k].VertexColors, out[k].Skin = b.mesh, b.vc, b.skin
	}
	return out
}

// mapped returns part k of u as l has it, with the UVs collapse left out, from the chart of the source under each triangle.
func (u *shellUnit) mapped(l *shellLevel, k int) *scenemodel.Part {
	part := &l.parts[k]
	n := len(part.Mesh.Positions)
	if !l.free || n == 0 || len(u.in.d.Parts[u.parts[k]].Mesh.UVs) == 0 {
		return part
	}
	m, from := scenemesh.ReprojectUVs(u.source()[k].Mesh, part.Mesh)
	part.Mesh, part.VertexColors = m, scenemesh.ExpandVec4(part.VertexColors, from, n)
	if part.Skin != nil && len(part.Skin.Joints) == n {
		part.Skin = scenemesh.ExpandSkin(part.Skin, from)
	}
	return part
}

// near reports whether every corner of u lies within reach of parts, a decimated piece of it whose parts are not nil. Edge collapses guess their error, and guess it too low where a thin outline folds in.
func (u *shellUnit) near(parts []scenemodel.Part, reach float64) bool {
	if parts == nil {
		return true
	}
	var tris [][3][3]float64
	for pi := range parts {
		m := &parts[pi].Mesh
		for i := 0; i+2 < len(m.Indices); i += 3 {
			tris = append(tris, [3][3]float64{vec64(m.Positions[m.Indices[i]]), vec64(m.Positions[m.Indices[i+1]]), vec64(m.Positions[m.Indices[i+2]])})
		}
	}
	if len(tris) == 0 {
		return false
	}
	bvh := scenecore8.NewSurfaceBVH(tris)
	for _, t := range u.tris {
		for _, v := range u.in.src.Tris[t] {
			if at, _ := bvh.ClosestWithin(u.in.src.Pos[v], nil, reach); at < 0 {
				return false
			}
		}
	}
	return true
}

// redrawn returns the parts u lies in with faces as their geometry.
func (u *shellUnit) redrawn(faces func() []scenelodshell.Face) []scenemodel.Part {
	made := faces()
	out := make([]scenemodel.Part, len(u.parts))
	for k, pi := range u.parts {
		p := &u.in.d.Parts[pi]
		b := newPartBuilder(p)
		for i := range made {
			if int(made[i].Part) == pi {
				b.addFace(&made[i], int32(u.in.first[pi]))
			}
		}
		out[k] = *p
		out[k].Mesh, out[k].VertexColors, out[k].Skin = b.mesh, b.vc, b.skin
	}
	return out
}

// level returns the parts of the model at budget triangles, for those that change, and what it left out. One of a model with UVs no texture uses is drawn with the borders of their charts as well where its error shows, which is kept where it lies closer to the model: a border holds a round body where it happens to run along it. The root of the mean square tells the two apart, since a fold lies far off but is small.
func (p *shellPlan) level(ctx context.Context, budget int) (map[*scenemodel.Part]scenemesh.PartMesh, *scenelod.ShellReport, error) {
	pick, parts, err := p.nearest(ctx, budget)
	if err != nil {
		return nil, nil, err
	}
	if !slices.ContainsFunc(p.units, p.unmapped) {
		return parts, p.count(pick), ctx.Err()
	}
	if lost, added := p.off(parts); lost.rms+added.rms > shellShows*p.diag {
		p.chart()
		defer p.chart()
		second, redrawn, err := p.nearest(ctx, budget)
		if err != nil {
			return nil, nil, err
		}
		if triangles(second) <= budget || triangles(pick) > budget {
			if lost2, added2 := p.off(redrawn); lost2.rms+added2.rms < lost.rms+added.rms {
				pick, parts = second, redrawn
			}
		}
	}
	return parts, p.count(pick), ctx.Err()
}

// nearest draws the model at budget triangles. A level with bent bars, misfit boxes or shells fallen apart is drawn a second way, which is kept where it lies closer to the model.
func (p *shellPlan) nearest(ctx context.Context, budget int) (map[*shellUnit]*shellLevel, map[*scenemodel.Part]scenemesh.PartMesh, error) {
	pick, step, err := p.draw(ctx, budget)
	if err != nil {
		return nil, nil, err
	}
	parts := p.assemble(pick)
	wrong := p.steps[step].shape >= shellWreck || slices.ContainsFunc(p.units, func(u *shellUnit) bool { return pick[u].box && u.misfit() })
	if p.opts.Simplify == nil && (wrong || slices.ContainsFunc(p.units, func(u *shellUnit) bool { return u.band != nil && !pick[u].dropped && !pick[u].whole })) {
		p.turn()
		defer p.turn()
		// A level over its triangles leaves the second as many.
		budget = max(budget, triangles(pick))
		// Smoother bands alone are not worth a detail, but ones that would crumple are worth a few triangles more.
		room := shellRoom[:1]
		if !p.charts && slices.ContainsFunc(p.units, func(u *shellUnit) bool {
			return u.band != nil && pick[u].parts != nil && pick[u].err > shellBend*u.extent[1]
		}) {
			room = shellRoom
		}
		var second map[*shellUnit]*shellLevel
		fewer, most := true, budget
		for i := 0; i < len(room) && fewer; i++ {
			budget = int(room[i] * float64(most))
			if second, _, err = p.draw(ctx, budget); err != nil {
				return nil, nil, err
			}
			fewer = !wrong && slices.ContainsFunc(p.units, func(u *shellUnit) bool { return second[u].dropped && !pick[u].dropped })
		}
		if triangles(second) <= budget && !fewer && p.missing(pick, second) <= shellMissing {
			redrawn := p.assemble(second)
			lost, added := p.off(parts)
			lost2, added2 := p.off(redrawn)
			if lost2.mean <= lost.mean && lost2.mean+added2.mean < lost.mean+added.mean {
				pick, parts = second, redrawn
			}
		}
	}
	return pick, parts, ctx.Err()
}

// triangles returns how many triangles pick has.
func triangles(pick map[*shellUnit]*shellLevel) int {
	sum := 0
	for _, l := range pick {
		sum += l.tris
	}
	return sum
}

// missing returns the share of what shows of the model that lies on shells second leaves out and first does not and that stand clear of the rest. A body without its walls lies close enough to the model, but it is another thing.
func (p *shellPlan) missing(first, second map[*shellUnit]*shellLevel) float64 {
	face := p.surface()
	n := 0
	for _, ti := range face.of {
		if u := p.units[p.world[ti].unit]; second[u].dropped && !first[u].dropped && u.lost > shellClear*p.diag {
			n++
		}
	}
	return float64(n) / float64(max(len(face.of), 1))
}

// surface returns the model with spots on what shows of it.
func (p *shellPlan) surface() *shellFace {
	if p.face != nil {
		return p.face
	}
	tris := make([][3][3]float64, len(p.world))
	for i := range p.world {
		tris[i] = p.world[i].p
	}
	f := newShellFace(tris)
	f.spread(shellSpots)
	seen := make([]bool, len(f.of))
	inParallel(context.Background(), len(seen), func(i int) { seen[i] = p.shown(f.of[i]) })
	k := 0
	for i, ok := range seen {
		if ok {
			f.spots[k], f.of[k] = f.spots[i], f.of[i]
			k++
		}
	}
	f.spots, f.of = f.spots[:k], f.of[:k]
	p.face = f
	return f
}

// shellOff is how far the spots of a surface lie from another: on average, and as the root of the mean square.
type shellOff struct{ mean, rms float64 }

// off returns how far what shows of the model lies from parts, the new geometry of its parts, which grows with what is left out, and how far parts lie from the model, at spots spread evenly over both. Each is measured to the surface that looks the same way: a body fallen flat lies near its own front with its back.
func (p *shellPlan) off(parts map[*scenemodel.Part]scenemesh.PartMesh) (lost, added shellOff) {
	var made [][3][3]float64
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, sd := range p.draws {
		for pi := range sd.d.Parts {
			part := sd.d.Parts[pi]
			if m, ok := parts[&sd.d.Parts[pi]]; ok {
				part.Mesh, part.VertexColors, part.Skin = m.Mesh, m.VertexColors, m.Skin
			}
			at := scenecore5.RestVertexMatrices(sd.d, &part, jms)
			spot := func(i uint32) [3]float64 { return vec64(at(int(i)).TransformPoint(part.Mesh.Positions[i])) }
			for i := 0; i+2 < len(part.Mesh.Indices); i += 3 {
				made = append(made, [3][3]float64{spot(part.Mesh.Indices[i]), spot(part.Mesh.Indices[i+1]), spot(part.Mesh.Indices[i+2])})
			}
		}
	}
	if len(made) == 0 {
		return shellOff{math.Inf(1), math.Inf(1)}, shellOff{math.Inf(1), math.Inf(1)}
	}
	level := newShellFace(made)
	level.spread(shellSpots)
	face := p.surface()
	return face.far(level, p.diag), level.far(face, p.diag)
}

// shellFace is a surface with spots on it, to measure it against another.
type shellFace struct {
	tris    [][3][3]float64
	normals [][3]float64
	areas   []float64
	bvh     *scenecore7.SurfaceBVH
	spots   [][3]float64
	// of is the triangle each spot lies on.
	of []int32
}

func newShellFace(tris [][3][3]float64) *shellFace {
	f := &shellFace{tris: tris, normals: make([][3]float64, len(tris)), areas: make([]float64, len(tris)), bvh: scenecore8.NewSurfaceBVH(tris)}
	for i, t := range tris {
		n := scenecore3.Cross3(scenecore3.Sub3(t[1], t[0]), scenecore3.Sub3(t[2], t[0]))
		if f.areas[i] = scenecore4.Vec3Len(n); f.areas[i] > 0 {
			f.normals[i] = scale3(n, 1/f.areas[i])
		}
	}
	return f
}

// spread puts n spots on f, evenly.
func (f *shellFace) spread(n int) {
	whole := 0.0
	for _, a := range f.areas {
		whole += a
	}
	i, before := 0, 0.0
	for k := range n {
		at := (float64(k) + 0.5) / float64(n) * whole
		for i < len(f.tris)-1 && before+f.areas[i] < at {
			before += f.areas[i]
			i++
		}
		// The additive recurrence of the plastic number covers the triangles without clumps.
		u, v := math.Mod(0.5+0.7548776662466927*float64(k), 1), math.Mod(0.5+0.5698402909980532*float64(k), 1)
		if u+v > 1 {
			u, v = 1-u, 1-v
		}
		t := f.tris[i]
		f.spots = append(f.spots, scenecore1.Add3(t[0], scenecore1.Add3(scale3(scenecore3.Sub3(t[1], t[0]), u), scale3(scenecore3.Sub3(t[2], t[0]), v))))
		f.of = append(f.of, int32(i))
	}
}

// far returns how far the spots of f lie from the triangles of o that look their way, up to most.
func (f *shellFace) far(o *shellFace, most float64) shellOff {
	far := make([]float64, len(f.spots))
	inParallel(context.Background(), len(far), func(i int) {
		n := f.normals[f.of[i]]
		ti, d := o.bvh.ClosestWithin(f.spots[i], func(ti int32) bool { return scenecore3.Dot3(n, o.normals[ti]) > 0.5 }, most)
		if far[i] = d; ti < 0 {
			far[i] = most
		}
	})
	sum, squares := 0.0, 0.0
	for _, d := range far {
		sum += d
		squares += d * d
	}
	n := float64(max(len(far), 1))
	return shellOff{sum / n, math.Sqrt(squares / n)}
}

// draw picks how each shell looks at budget triangles, and returns the step of p it does so at. The error is the smallest that brings the model within budget; what the budget has left then goes to the shells it makes the largest difference to.
func (p *shellPlan) draw(ctx context.Context, budget int) (map[*shellUnit]*shellLevel, int, error) {
	pick := map[*shellUnit]*shellLevel{}
	if p.bent {
		p.uncover(func(u *shellUnit) func(o *shellUnit) bool {
			return func(o *shellUnit) bool { return o.turn > u.turn || o.turn == len(p.going) }
		})
	}
	all := func(step int) (int, error) {
		if err := p.ready(ctx, p.groups, step); err != nil {
			return 0, err
		}
		sum := 0
		for _, g := range p.groups {
			for _, u := range g {
				pick[u] = u.levels[step]
				if p.goes(u, p.steps[step].err) {
					pick[u] = &shellLevel{dropped: true, err: u.missed}
				}
				sum += pick[u].tris
			}
		}
		return sum, nil
	}
	// The triangles grow as the error falls: lo is within budget, or the coarsest step there is, hi is not.
	lo, hi := 0, len(p.steps)
	for hi-lo > 1 {
		mid := (lo + hi) / 2
		n, err := all(mid)
		if err != nil {
			return nil, 0, err
		}
		if n <= budget {
			lo = mid
		} else {
			hi = mid
		}
	}
	if lo == 0 {
		// Nothing may fit: the loosest step is not always the smallest then.
		least := math.MaxInt
		for step := range len(shellLoose) + 1 {
			n, err := all(step)
			if err != nil {
				return nil, 0, err
			}
			if n < least || n <= budget {
				lo, least = step, n
			}
		}
	}
	// The second way never lets shells fall apart.
	count := all
	if p.bent && p.steps[lo].shape >= shellWreck {
		lo = slices.IndexFunc(p.steps, func(s shellStep) bool { return s.shape < shellWreck })
		n, err := all(lo)
		if err != nil {
			return nil, 0, err
		}
		gone := p.leave(pick, n, budget)
		// What is left hides more sides than what stays whatever goes, which leaves room for some to come back.
		p.uncover(func(u *shellUnit) func(o *shellUnit) bool { return func(o *shellUnit) bool { return !pick[o].dropped } })
		count = func(step int) (int, error) {
			n, err := all(step)
			return p.comeBack(pick, gone, n, budget), err
		}
	}
	if p.steps[lo].shape == shellShape {
		// A few details that are about to go anyway may leave now, where that draws all the rest finer.
		going := slices.DeleteFunc(slices.Clone(p.kinds), func(kind [][][]*shellUnit) bool {
			return len(kind[0][0]) > 1 || price(kind) > shellGoing*p.steps[lo].err || p.shows(kind) && price(kind) > p.steps[lo].err || slices.ContainsFunc(kind, func(set [][]*shellUnit) bool {
				return len(set) >= shellRowOf || slices.ContainsFunc(set, func(g []*shellUnit) bool { return !math.IsInf(g[0].missed, 1) && !p.goes(g[0], math.Inf(1)) })
			})
		})
		slices.SortStableFunc(going, func(a, b [][][]*shellUnit) int { return cmp.Compare(price(a), price(b)) })
		trim := func(step int) (int, error) {
			n, err := all(step)
			for _, kind := range going {
				if n <= budget {
					break
				}
				for _, set := range kind {
					for _, g := range set {
						if math.IsInf(g[0].missed, 1) {
							continue
						}
						n -= pick[g[0]].tris
						pick[g[0]] = &shellLevel{dropped: true, err: g[0].missed}
					}
				}
			}
			return n, err
		}
		from, misses := lo, 0
		for step := from + 1; len(going) > 0 && step <= min(from+shellOctave, len(p.steps)-1) && misses < shellMisses; step++ {
			n, err := trim(step)
			if err != nil {
				return nil, 0, err
			}
			if misses++; n <= budget {
				lo, misses = step, 0
			}
		}
		if lo > from {
			count = trim
		}
	}
	sum, err := count(lo)
	if err != nil {
		return nil, 0, err
	}
	if sum > budget && !p.bent {
		if sum, err = p.keepForms(ctx, pick, lo, sum); err != nil {
			return nil, 0, err
		}
	}
	if err = p.spend(ctx, pick, lo, sum, budget); err != nil {
		return nil, 0, err
	}
	return pick, lo, nil
}

// turn changes p from one way of drawing levels to the other.
func (p *shellPlan) turn() {
	p.bent = !p.bent
	for _, u := range p.units {
		u.levels, u.spare = u.spare, u.levels
	}
}

// chart changes p from keeping the borders of UV charts no texture uses to leaving them out, or back.
func (p *shellPlan) chart() {
	p.charts = !p.charts
	for _, u := range p.units {
		if u.other == nil {
			if !p.unmapped(u) && u.under == 0 {
				continue
			}
			u.other = &shellDrawn{levels: map[int]*shellLevel{}, spare: map[int]*shellLevel{}}
			if u.alike() {
				u.other.spare = u.other.levels
			}
		}
		now := shellDrawn{u.levels, u.spare, u.bare}
		u.levels, u.spare, u.bare = u.other.levels, u.other.spare, u.other.bare
		*u.other = now
	}
}

// uncover finds the sides of the boxes and bands that the shells of stays hide, and has the levels that show others drawn anew.
func (p *shellPlan) uncover(stays func(u *shellUnit) func(o *shellUnit) bool) {
	inParallel(context.Background(), len(p.units), func(i int) {
		u := p.units[i]
		if u.hidden || u.box == nil && u.band == nil {
			return
		}
		if bare := p.covered(u, stays(u)); bare != u.bare {
			u.bare = bare
			maps.DeleteFunc(u.levels, func(step int, l *shellLevel) bool { return p.steps[step].shape > shellShape && l.faces != nil })
		}
	})
}

// queue puts the sets a level may leave out to keep the rest from falling apart in order, those that show least first: flat and small ones, such as the straps on a chest before the plates under them.
func (p *shellPlan) queue() {
	shows := func(set [][]*shellUnit) (most float64) {
		for _, g := range set {
			for _, u := range g {
				if u.stays || u.lost > p.allowed(shellCoarsest*p.diag/u.scale)*u.scale {
					return math.Inf(1)
				}
				most = max(most, u.lost*math.Sqrt(u.extent[1]*u.extent[2]))
			}
		}
		return most
	}
	p.going = slices.DeleteFunc(slices.Clone(p.sets), func(set [][]*shellUnit) bool { return math.IsInf(shows(set), 1) })
	slices.SortStableFunc(p.going, func(a, b [][]*shellUnit) int { return cmp.Compare(shows(a), shows(b)) })
	for _, u := range p.units {
		u.turn = len(p.going)
	}
	for i, set := range p.going {
		for _, g := range set {
			for _, u := range g {
				u.turn = i
			}
		}
	}
}

// leave has the first sets of p.going leave pick, which takes sum triangles, until it is within budget, and returns their groups.
func (p *shellPlan) leave(pick map[*shellUnit]*shellLevel, sum, budget int) [][]*shellUnit {
	var gone [][]*shellUnit
	for _, set := range p.going {
		if sum <= budget {
			break
		}
		for _, g := range set {
			for _, u := range g {
				sum -= pick[u].tris
				pick[u] = &shellLevel{dropped: true, err: u.lost}
			}
		}
		gone = append(gone, set...)
	}
	return gone
}

// comeBack leaves the groups of gone out of pick, which takes sum triangles, but for those that fit into half of what budget has left, and returns the new sum.
func (p *shellPlan) comeBack(pick map[*shellUnit]*shellLevel, gone [][]*shellUnit, sum, budget int) int {
	takes := func(g []*shellUnit) (n int) {
		for _, u := range g {
			n += pick[u].tris
		}
		return n
	}
	for _, g := range gone {
		sum -= takes(g)
	}
	// Half of what is left over goes to the shape of the rest.
	budget = (sum + budget) / 2
	// Those that stand out alike, such as the straps on the corners of a chest, come back together.
	gone = slices.Clone(gone)
	slices.SortStableFunc(gone, func(a, b []*shellUnit) int { return cmp.Compare(b[0].lost, a[0].lost) })
	for len(gone) > 0 {
		n, alike := 0, 0
		for alike < len(gone) && gone[alike][0].lost >= shellAlike*gone[0][0].lost {
			n += takes(gone[alike])
			alike++
		}
		if sum+n <= budget {
			sum += n
		} else {
			for _, g := range gone[:alike] {
				for _, u := range g {
					pick[u] = &shellLevel{dropped: true, err: u.lost}
				}
			}
		}
		gone = gone[alike:]
	}
	return sum
}

// keepForms gives the solid shells that make up the form of the model back the triangles of a box where the loosest steps took them, as pick has the shells at step, and returns the new sum. It is for a budget out of reach, which a body fallen flat, such as that of a crate, does not reach either.
func (p *shellPlan) keepForms(ctx context.Context, pick map[*shellUnit]*shellLevel, step, sum int) (int, error) {
	for _, g := range p.groups {
		u := g[0]
		if len(g) > 1 || pick[u].dropped || !u.solid() || u.extent[1] <= shellSmall*p.diag {
			continue
		}
		had := pick[u].tris
		for s := step + 1; s < len(p.steps) && pick[u].tris < min(scenelodshell.BoxTriangles, len(u.tris)); s++ {
			if err := p.at(ctx, g, s); err != nil {
				return 0, err
			}
			pick[u] = u.levels[s]
		}
		sum += pick[u].tris - had
	}
	return sum, nil
}

// price is what leaving out the shells of kind that may go costs.
func price(kind [][][]*shellUnit) float64 {
	least := math.Inf(1)
	for _, set := range kind {
		for _, g := range set {
			least = min(least, g[0].missed)
		}
	}
	return least
}

// shows reports whether a shell of kind shows as a shape of its own.
func (p *shellPlan) shows(kind [][][]*shellUnit) bool {
	return slices.ContainsFunc(kind, func(set [][]*shellUnit) bool {
		e := set[0][0].extent
		return e[1] > shellLine*p.diag || e[2] > max(shellLine*p.diag, 2*e[1])
	})
}

// keepParts has every part whose shells may all go keep the largest of them, since a part and its material stay part of the model, one that has no like if there is: one bolt left of eight looks like a mistake.
func (p *shellPlan) keepParts() {
	alone := map[*shellUnit]bool{}
	for _, set := range p.sets {
		for _, u := range set[0] {
			alone[u] = len(set) == 1
		}
	}
	for _, sd := range p.draws {
		for pi := range sd.d.Parts {
			var keep *shellUnit
			for _, u := range sd.units {
				if !slices.Contains(u.parts, pi) {
					continue
				}
				if keep == nil || cmp.Or(cmp.Compare(b2i(math.IsInf(u.missed, 1)), b2i(math.IsInf(keep.missed, 1))), cmp.Compare(b2i(!u.hidden), b2i(!keep.hidden)), cmp.Compare(b2i(alone[u]), b2i(alone[keep])), cmp.Compare(u.extent[2], keep.extent[2])) > 0 {
					keep = u
				}
			}
			if keep != nil {
				keep.missed, keep.hidden, keep.stays = math.Inf(1), false, true
			}
		}
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// spend gives the triangles the budget has left to one set of shells after another, the largest first, each a finer step at a time while it fits.
func (p *shellPlan) spend(ctx context.Context, pick map[*shellUnit]*shellLevel, step, sum, budget int) error {
	size := func(set [][]*shellUnit) (s float64) {
		for _, u := range set[0] {
			s = max(s, u.extent[1]*u.extent[2])
		}
		return s
	}
	order := slices.Clone(p.sets)
	slices.SortStableFunc(order, func(a, b [][]*shellUnit) int { return cmp.Compare(size(b), size(a)) })
	// try takes sets to the step finer, once ready has them there, where the budget has the triangles for it, and counts in misses how often in a row it had not.
	try := func(sets [][][]*shellUnit, finer int, misses *int) {
		more := 0
		for _, set := range sets {
			for _, g := range set {
				for _, u := range g {
					if !p.goes(u, p.steps[finer].err) {
						more += u.levels[finer].tris - pick[u].tris
					}
				}
			}
		}
		if more > 0 && sum+more > budget {
			*misses++
			return
		}
		if *misses = 0; more <= 0 {
			return
		}
		for _, set := range sets {
			for _, g := range set {
				for _, u := range g {
					if !p.goes(u, p.steps[finer].err) {
						pick[u] = u.levels[finer]
					}
				}
			}
		}
		sum += more
	}
	gone := func(set [][]*shellUnit) bool {
		return slices.ContainsFunc(set, func(g []*shellUnit) bool {
			return slices.ContainsFunc(g, func(u *shellUnit) bool { return pick[u].dropped })
		})
	}
	kindMisses, setMisses := make([]int, len(p.kinds)), make([]int, len(order))
	for finer := step + 1; finer < min(step+17, len(p.steps)) && sum < budget; finer++ {
		back := make([]bool, len(p.kinds))
		var groups [][]*shellUnit
		added := map[*shellUnit]bool{}
		add := func(set [][]*shellUnit) {
			for _, g := range set {
				if !added[g[0]] {
					added[g[0]] = true
					groups = append(groups, g)
				}
			}
		}
		for i, kind := range p.kinds {
			if back[i] = kindMisses[i] < shellMisses && slices.ContainsFunc(kind, gone); back[i] {
				for _, set := range kind {
					add(set)
				}
			}
		}
		for i, set := range order {
			if setMisses[i] < shellMisses && !gone(set) {
				add(set)
			}
		}
		if err := p.ready(ctx, groups, finer); err != nil {
			return err
		}
		// What the step before left out comes back first: a missing bolt shows more than a coarser body.
		for i, kind := range p.kinds {
			if back[i] {
				try(kind, finer, &kindMisses[i])
			}
		}
		for i, set := range order {
			if setMisses[i] < shellMisses && !gone(set) {
				try(order[i:i+1], finer, &setMisses[i])
			}
		}
	}
	sum, err := p.fill(ctx, pick, sum, budget)
	if err != nil {
		return err
	}
	// The largest decimated shell takes the rest to the triangle.
	for _, set := range order {
		u := set[0][0]
		l := pick[u]
		if len(set) > 1 || len(set[0]) > 1 || l.parts == nil || u.rings != nil || budget-sum < 2 {
			continue
		}
		finer, err := p.collapse(u, u.source(), render3d.SimplifyOptions{TargetTriangles: l.tris + budget - sum, MaxError: p.opts.MaxError, LockBorder: p.opts.LockBorder}, l.free)
		if err != nil {
			return err
		}
		if n := sum - l.tris + finer.tris; n <= budget && finer.tris > l.tris {
			pick[u], sum = finer, n
		}
		break
	}
	// Studs in their hundreds take one step together or none, which may leave a good part of the budget over: then some of them, spread evenly, take the next.
	for _, set := range order {
		if len(set) < shellMany || float64(sum) > shellSpent*float64(budget) || gone(set) {
			continue
		}
		for finer := step + 1; finer < min(step+17, len(p.steps)); finer++ {
			if err := p.ready(ctx, set, finer); err != nil {
				return err
			}
			// Studs that look alike may still take different numbers of triangles, so the dearest of them says how many fit.
			more := 0
			for _, g := range set {
				one := 0
				for _, u := range g {
					one += u.levels[finer].tris - pick[u].tris
				}
				more = max(more, one)
			}
			if more <= 0 {
				continue
			}
			n := max(0, min(len(set), (budget-sum)/more))
			for k := range n {
				for _, u := range set[k*len(set)/n] {
					sum += u.levels[finer].tris - pick[u].tris
					pick[u] = u.levels[finer]
				}
			}
			break
		}
	}
	return nil
}

// fill shares the triangles the budget has left over sum among the shells that vary, by how many each has lost, and returns the new sum. An elbow or a stripe on a straight tube is flat, so the distance the steps go by takes it first and never brings it back.
func (p *shellPlan) fill(ctx context.Context, pick map[*shellUnit]*shellLevel, sum, budget int) (int, error) {
	var units []*shellUnit
	lost := 0
	for _, u := range p.units {
		if l := pick[u]; u.varied && !l.dropped && !l.whole {
			units, lost = append(units, u), lost+len(u.tris)-l.tris
		}
	}
	room := budget - sum
	if lost <= 0 || room < 2 {
		return sum, nil
	}
	share := min(1, float64(room)/float64(lost))
	made, errs := make([]*shellLevel, len(units)), make([]error, len(units))
	inParallel(ctx, len(units), func(i int) {
		u := units[i]
		has := pick[u].tris
		if more := int(share * float64(len(u.tris)-has)); more > 0 {
			made[i], errs[i] = p.collapse(u, u.source(), render3d.SimplifyOptions{TargetTriangles: has + more, MaxError: p.opts.MaxError, LockBorder: p.opts.LockBorder}, pick[u].free)
		}
	})
	if err := cmp.Or(ctx.Err(), errors.Join(errs...)); err != nil {
		return sum, err
	}
	for i, u := range units {
		if l := made[i]; l != nil && l.tris > pick[u].tris && sum+l.tris-pick[u].tris <= budget {
			sum += l.tris - pick[u].tris
			pick[u] = l
		}
	}
	return sum, nil
}

// count returns what pick leaves out, or nil when it leaves nothing out.
func (p *shellPlan) count(pick map[*shellUnit]*shellLevel) *scenelod.ShellReport {
	var c scenelod.ShellReport
	for _, u := range p.units {
		switch {
		case !pick[u].dropped:
		case u.hidden:
			c.Hidden++
			c.HiddenTriangles += len(u.tris)
		default:
			c.Dropped++
		}
	}
	if c.Hidden+c.Dropped == 0 {
		return nil
	}
	if c.Hidden > 0 {
		c.Seen = p.seen
	}
	return &c
}

// assemble returns the new geometry of the parts whose shells pick changes.
func (p *shellPlan) assemble(pick map[*shellUnit]*shellLevel) map[*scenemodel.Part]scenemesh.PartMesh {
	out := map[*scenemodel.Part]scenemesh.PartMesh{}
	for _, sd := range p.draws {
		changed := map[int]bool{}
		for _, u := range sd.units {
			if !pick[u].whole {
				for _, pi := range u.parts {
					changed[pi] = true
				}
			}
		}
		for pi := range sd.d.Parts {
			if !changed[pi] {
				continue
			}
			b := newPartBuilder(&sd.d.Parts[pi])
			first := int32(sd.first[pi])
			for _, u := range sd.units {
				l := pick[u]
				k := slices.Index(u.parts, pi)
				switch {
				case k < 0 || l.dropped:
				case l.whole:
					for _, t := range u.tris {
						if int(sd.src.Parts[t]) == pi {
							b.copyTriangle(sd.src.Tris[t], first)
						}
					}
				case l.parts != nil:
					b.append(u.mapped(l, k), u.shader())
				default:
					faces := l.fit.Faces
					if l.faces != nil {
						faces = l.faces
					}
					for _, f := range faces() {
						if int(f.Part) == pi {
							b.addFace(&f, first)
						}
					}
				}
			}
			out[&sd.d.Parts[pi]] = scenemesh.PartMesh{Mesh: b.mesh, VertexColors: b.vc, Skin: b.skin}
		}
	}
	return out
}
