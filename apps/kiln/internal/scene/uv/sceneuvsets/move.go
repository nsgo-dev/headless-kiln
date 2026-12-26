package sceneuvsets

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/ktx2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Left is a map that had to be left out because its coordinates do not fit in the UV sets there are.
type Left struct {
	Object   string // the scene object the part belongs to
	Material string // the material's name
	Map      Map
}

func (l Left) String() string {
	return fmt.Sprintf("the %s map of material %q, which is read at other texture coordinates than its base colour", l.Map, l.Material)
}

// Diagnostics warns that the model file cannot keep left.
func Diagnostics(file string, left []Left) []diag.Diagnostic {
	var out []diag.Diagnostic
	for _, l := range left {
		out = append(out, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeBakeInputIgnored, Stage: diag.StageBake, File: file, Object: l.Object, Message: "the model cannot keep " + l.String() + ", so it is dropped"})
	}
	return out
}

// ToFirst moves the coordinates the base colour is read at into the first UV set of b's parts, transform included, so a tool that samples, repaints or rewrites the texture at Mesh.UVs is right. The maps read elsewhere keep coordinates of their own, on the second set where they need it. Parts whose base colour reads the first set as it is are not touched. It returns the maps that no longer fit, which it takes out of their materials. only, when not nil, picks the parts.
func ToFirst(b *scenemodel.Built, only func(*scenemodel.Drawable, *scenemodel.Part) bool) []Left {
	mv := newMover(b)
	mv.keep(b, only)
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			if only == nil || only(d, &d.Parts[pi]) {
				mv.part(d, pi, nil)
			}
		}
	}
	return unique(mv.left)
}

// OneSet returns b with every map read at the first UV set as it is, for a format that knows only that one; the maps it leaves out because they are read elsewhere than the base colour are those Misfits lists. b is not changed, and returned itself when it needs nothing. With scale a part whose maps share one scale and offset of the first set keeps them in Material.UVTransform, for a format that has those.
func OneSet(b *scenemodel.Built, scale bool) *scenemodel.Built {
	return oneSet(b, b, scale)
}

// OneSetLike is OneSet for a scene whose materials are drawn on the geometry of like, which has the same parts: OneSet(like, scale) says where the first UV set is.
func OneSetLike(b, like *scenemodel.Built, scale bool) *scenemodel.Built {
	if b == nil || like == nil || len(b.Drawables) != len(like.Drawables) {
		return b
	}
	return oneSet(b, like, scale)
}

func oneSet(b, like *scenemodel.Built, scale bool) *scenemodel.Built {
	if b == nil {
		return nil
	}
	// likePart returns the part whose geometry part pi of drawable i draws on.
	likePart := func(i, pi int) *scenemodel.Part {
		if d := like.Drawables[i]; d != nil && pi < len(d.Parts) {
			return &d.Parts[pi]
		}
		return &b.Drawables[i].Parts[pi]
	}
	fits := true
	for i, d := range b.Drawables {
		for pi := 0; d != nil && pi < len(d.Parts); pi++ {
			fits = fits && partOneSet(&d.Parts[pi], scale) && partOneSet(likePart(i, pi), scale)
		}
	}
	if fits {
		return b
	}
	out := *b
	out.Drawables = slices.Clone(b.Drawables)
	mv := newMover(b)
	for i, d := range out.Drawables {
		if d == nil {
			continue
		}
		nd := *d
		nd.Parts = slices.Clone(d.Parts)
		out.Drawables[i] = &nd
		for pi := range nd.Parts {
			if partOneSet(likePart(i, pi), scale) && partOneSet(&nd.Parts[pi], scale) {
				continue
			}
			if lead := partLead(likePart(i, pi)); lead == nil || !plain(*lead, scale) {
				if like == b {
					lead = nil
				}
				mv.part(&nd, pi, lead)
			}
			leaveOthers(&nd.Parts[pi], scale)
		}
	}
	return &out
}

// Misfits lists the maps OneSet leaves out of b's visible parts: those read at another UV set or transform than the base colour.
func Misfits(b *scenemodel.Built) []Left {
	var out []Left
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			lead := partLead(&d.Parts[pi])
			for _, m := range partSurfaces(&d.Parts[pi]) {
				if m.own {
					lead = nil
				}
				if l, ok := leading(m.Material); lead == nil && ok {
					lead = &l
				}
				for s := range numMaps {
					if !fixed(m.Material) && s.used(m.Material) && Resolve(m.Material, s) != *lead {
						out = append(out, Left{d.Object, m.name, s})
					}
				}
			}
		}
	}
	return unique(out)
}

// leaveOthers takes the maps out of p's materials that are not read at the first UV set as it is, or with scale at one scale and offset of it.
func leaveOthers(p *scenemodel.Part, scale bool) {
	for _, m := range partSurfaces(p) {
		if fixed(m.Material) {
			continue
		}
		lead, ok := leading(m.Material)
		if !ok || !plain(lead, scale) {
			lead = render3d.TextureUV{Transform: render3d.IdentityUVTransform()}
		}
		for s := range numMaps {
			if s.used(m.Material) && Resolve(m.Material, s) != lead {
				leave(m.Material, s)
			}
		}
		Clear(m.Material)
		if !lead.Transform.IsIdentity() {
			m.UVTransform = lead.Transform
		}
	}
}

// plain reports whether uv reads the first UV set as it is, or with scale at a scale and offset.
func plain(uv render3d.TextureUV, scale bool) bool {
	t := uv.Transform
	return uv.UVSet == 0 && (t.IsIdentity() || scale && t.Rotation == 0 && t.Center == (math3d.Vec2{}))
}

// partLead returns the coordinates the first UV set of p is to hold: those of its material, or without a map of the first of its variants that has one. It is nil when nothing says.
func partLead(p *scenemodel.Part) *render3d.TextureUV {
	for _, m := range partSurfaces(p) {
		if m.own {
			break
		}
		if fixed(m.Material) {
			return nil
		}
		if lead, ok := leading(m.Material); ok {
			if lead.UVSet == 1 && len(p.Mesh.Positions) > 0 && len(p.Mesh.UV2s) != len(p.Mesh.Positions) {
				lead.UVSet = 0
			}
			return &lead
		}
	}
	return nil
}

// unique drops repeated entries, which the parts of one object that draw with one material give.
func unique(left []Left) []Left {
	var out []Left
	for _, l := range left {
		if !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return out
}

// fixed reports whether m reads its maps in a way of its own, by projection or in its shader, which stays as it is.
func fixed(m *scenemodel.Material) bool {
	return m.Triplanar || m.Shader != nil || m.ShaderGraph != nil
}

// surface is a material a mesh draws with, the field that holds its id, and its name; own marks a detail level's own material, which draws on that level's mesh alone.
type surface struct {
	*scenemodel.Material
	id   *uint32
	name string
	own  bool
}

// partSurfaces returns the materials of p, its variants and its detail levels, p's first.
func partSurfaces(p *scenemodel.Part) []surface {
	out := []surface{{&p.Material, &p.MaterialID, p.MaterialExportName(), false}}
	for i := range p.Variants {
		v := &p.Variants[i]
		out = append(out, surface{&v.Material, &v.MaterialID, v.MaterialExportName(), false})
	}
	for _, m := range p.OwnLODMaterials() {
		out = append(out, surface{m, nil, m.Name, true})
	}
	return out
}

// partOneSet reports whether every map of p reads the first UV set as it is, or with scale at the scale and offset Material.UVTransform holds.
func partOneSet(p *scenemodel.Part, scale bool) bool {
	for _, m := range partSurfaces(p) {
		lead, ok := leading(m.Material)
		if fixed(m.Material) || !ok {
			continue
		}
		if !plain(lead, scale) || !lead.Transform.IsIdentity() && lead != shared(m.Material) {
			return false
		}
		for s := range numMaps {
			if s.used(m.Material) && Resolve(m.Material, s) != lead {
				return false
			}
		}
	}
	return true
}

type (
	// move is what happens to a mesh: the first set takes the coordinates at lead, and with keepFirst the second one those it held. With follow the tangents turn and mirror as the coordinates do, else they are mirrored by signs.
	move struct {
		lead      render3d.TextureUV
		keepFirst bool
		follow    bool
		signs     [2]float32
	}
	meshKey struct {
		id uint32
		move
	}
	matKey struct {
		id   uint32
		left string
	}
	turnKey struct {
		tex         *scenemodel.Texture
		rot         float32
		first, last [2]float32
	}
	mover struct {
		left     []Left
		meshes   map[meshKey]uint32
		mats     map[matKey]uint32
		matFirst map[uint32]string
		turns    map[turnKey]*scenemodel.Texture
		nextMesh uint32
		nextMat  uint32
	}
)

func newMover(b *scenemodel.Built) *mover {
	mv := &mover{meshes: map[meshKey]uint32{}, mats: map[matKey]uint32{}, matFirst: map[uint32]string{}, turns: map[turnKey]*scenemodel.Texture{}}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			mv.nextMesh, mv.nextMat = max(mv.nextMesh, p.MeshID+1), max(mv.nextMat, p.MaterialID+1)
			for j := range p.Variants {
				mv.nextMat = max(mv.nextMat, p.Variants[j].MaterialID+1)
			}
			for j := range p.LODs {
				mv.nextMesh, mv.nextMat = max(mv.nextMesh, p.LODs[j].MeshID+1), max(mv.nextMat, p.LODs[j].MaterialID+1)
			}
		}
	}
	return mv
}

// keep reserves the material ids of the parts only leaves out for them, when moving would change those materials.
func (mv *mover) keep(b *scenemodel.Built, only func(*scenemodel.Drawable, *scenemodel.Part) bool) {
	for _, d := range b.Drawables {
		for pi := 0; only != nil && d != nil && pi < len(d.Parts); pi++ {
			p := &d.Parts[pi]
			if partOneSet(p, false) || only(d, p) {
				continue
			}
			for _, m := range partSurfaces(p) {
				if m.id != nil {
					mv.matFirst[*m.id] = "kept"
				}
			}
		}
	}
}

// part moves part pi of d and its coarser levels, to lead when it is not nil. A level with a material of its own is moved by that one.
func (mv *mover) part(d *scenemodel.Drawable, pi int, lead *render3d.TextureUV) {
	p := &d.Parts[pi]
	if lead == nil {
		lead = partLead(p)
	}
	for i, g := range partGroups(p) {
		if m := g.mats[0].Material; i > 0 {
			lead = nil
			if l, ok := leading(m); ok && !fixed(m) {
				if l.UVSet == 1 && len(g.geoms[0].mesh.UV2s) != len(g.geoms[0].mesh.Positions) {
					l.UVSet = 0
				}
				lead = &l
			}
		}
		mv.group(d, pi, lead, g.mats, g.geoms, p.Lightmap != nil)
	}
	syncLevel0(p)
}

// partGroup is meshes of a part and the materials they draw with.
type partGroup struct {
	mats  []surface
	geoms []geometry
}

// partGroups returns the meshes of p, those that draw with its material and variants first, then each detail level with a material of its own. The variants, levels and materials are p's own afterwards, to be changed.
func partGroups(p *scenemodel.Part) []partGroup {
	p.LODs = slices.Clone(p.LODs)
	p.Variants = slices.Clone(p.Variants)
	out := []partGroup{{partSurfaces(p)[:1+len(p.Variants)], []geometry{{&p.Mesh, &p.MeshID, 0}}}}
	for k := 1; k < len(p.LODs); k++ {
		p.LODs[k].Extra = slices.Clone(p.LODs[k].Extra)
		for x := range 1 + len(p.LODs[k].Extra) {
			lv, level := &p.LODs[k], k
			if x > 0 {
				lv, level = &p.LODs[k].Extra[x-1], -1
			}
			g := geometry{&lv.Mesh, &lv.MeshID, level}
			if lv.Material == nil {
				out[0].geoms = append(out[0].geoms, g)
				continue
			}
			m := *lv.Material
			lv.Material = &m
			out = append(out, partGroup{[]surface{{&m, &lv.MaterialID, m.Name, true}}, []geometry{g}})
		}
	}
	return out
}

// syncLevel0 gives p's level 0, which is the part itself, its mesh.
func syncLevel0(p *scenemodel.Part) {
	if len(p.LODs) > 0 {
		p.LODs[0].Mesh, p.LODs[0].MeshID = p.Mesh, p.MeshID
	}
}

// FreeSecond makes b's parts read no map at the second UV set, for a tool that drops it or writes other coordinates there: a material that reads all its maps at it reads them at the first set, which takes its coordinates. It changes nothing and returns an error when a material reads maps at both sets. only, when not nil, picks the parts.
func FreeSecond(b *scenemodel.Built, only func(*scenemodel.Drawable, *scenemodel.Part) bool) error {
	picked := func(d *scenemodel.Drawable, p *scenemodel.Part) bool { return only == nil || only(d, p) }
	// second reports whether a material of mats reads a map at the second set of a mesh that has one.
	second := func(mesh *render3d.Mesh, mats []surface) (bool, error) {
		var on [2]string
		if len(mesh.Positions) == 0 || len(mesh.UV2s) != len(mesh.Positions) {
			return false, nil
		}
		for _, m := range mats {
			if fixed(m.Material) {
				continue
			}
			for s := range numMaps {
				if s.used(m.Material) {
					on[Resolve(m.Material, s).UVSet] = fmt.Sprintf("the %s map of material %q", s, m.name)
				}
			}
			if on[0] == "" && m.DetailMaskTexture != nil {
				on[0] = fmt.Sprintf("the detail mask of material %q", m.name)
			}
			if set := rest(m.Material).UVSet; on[set] == "" && hasFollowers(m.Material) {
				on[set] = fmt.Sprintf("a map of material %q", m.name)
			}
		}
		if on[0] != "" && on[1] != "" {
			return false, fmt.Errorf("%s is read at the second UV set and %s at the first, so the second set cannot be given up; bake the maps onto one set first, for example with kiln bakemaps", on[1], on[0])
		}
		return on[1] != "", nil
	}
	moves := false
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := d.Parts[pi]
			if !picked(d, &p) {
				continue
			}
			for _, g := range partGroups(&p) {
				is, err := second(g.geoms[0].mesh, g.mats)
				if err != nil {
					return fmt.Errorf("%s: %w", d.Object, err)
				}
				moves = moves || is
			}
		}
	}
	if !moves {
		return nil
	}
	mv := newMover(b)
	mv.keep(b, only)
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !picked(d, p) {
				continue
			}
			for _, g := range partGroups(p) {
				if is, _ := second(g.geoms[0].mesh, g.mats); !is {
					continue
				}
				mk := move{lead: render3d.TextureUV{UVSet: 1, Transform: render3d.IdentityUVTransform()}, follow: true, signs: [2]float32{1, 1}}
				for _, gm := range g.geoms {
					if len(gm.mesh.UV2s) == len(gm.mesh.Positions) && len(gm.mesh.Positions) > 0 {
						mv.mesh(d, pi, gm, mk, tangentMap(g.mats[0].Material) != numMaps)
						mv.renumberMesh(gm.id, mk)
					}
				}
				for _, m := range g.mats {
					if fixed(m.Material) {
						continue
					}
					m.UVTexCoord, m.DetailUVSet = 0, 0
					uvs := slots{core: m.SlotUVs}
					if m.LobeUVs != nil {
						uvs.lobes = *m.LobeUVs
					}
					for s := range numMaps {
						s.slot(&uvs).UVSet = 0
					}
					m.SlotUVs = uvs.core
					if m.LobeUVs != nil {
						m.LobeUVs = &uvs.lobes
					}
					mv.renumber(m.id, "")
				}
			}
			syncLevel0(p)
		}
	}
	return nil
}

// geometry is a mesh, the field that holds its id, and the detail level of the part it is, or -1 for a further piece of a level, which has no morph targets to set.
type geometry struct {
	mesh  *render3d.Mesh
	id    *uint32
	level int
}

// group moves the meshes geoms, which draw with mats, to the coordinates to, those the first UV set is to hold.
func (mv *mover) group(d *scenemodel.Drawable, pi int, to *render3d.TextureUV, mats []surface, geoms []geometry, lightmap bool) {
	if to == nil {
		for _, m := range mats {
			if !fixed(m.Material) { // it has no map, and may get one
				Clear(m.Material)
			}
		}
		return
	}
	lead := *to
	if plain(lead, false) {
		return
	}
	main := mats[0].Material
	n := len(geoms[0].mesh.Positions)
	second := n > 0 && len(geoms[0].mesh.UV2s) == n
	// The maps read elsewhere keep coordinates of their own: from those the first set will hold, or from the set they are on now, for which the first set may have to move to the second.
	type other struct {
		mat     int
		s       Map
		at      render3d.TextureUV
		onFirst bool
	}
	var others []other
	need0, need1 := false, lightmap || second && lead.UVSet == 0
	for mi, m := range mats {
		for s := range numMaps {
			at := Resolve(m.Material, s)
			if n > 0 && !second {
				at.UVSet = 0
			}
			if !s.used(m.Material) || at == lead {
				continue
			}
			o := other{mat: mi, s: s, at: at}
			if at.UVSet == lead.UVSet {
				if t, ok := relative(at.Transform, lead.Transform); ok {
					o.at, o.onFirst = render3d.TextureUV{Transform: t}, true
				}
			}
			if !o.onFirst {
				need0, need1 = need0 || at.UVSet == 0, need1 || at.UVSet == 1
			}
			others = append(others, o)
		}
	}
	mk := move{lead: lead, keepFirst: need0 && !need1, signs: [2]float32{1, 1}, follow: true}
	for mi, m := range mats {
		var uvs slots
		lost := ""
		// The tangents are for the UV set of the normal map, or without one of the clear coat's.
		framed := tangentMap(m.Material)
		follow := framed == numMaps || Resolve(m.Material, framed) == lead
		for _, o := range others {
			if o.mat != mi {
				continue
			}
			if !o.onFirst && o.at.UVSet == 0 {
				if !mk.keepFirst {
					lost += o.s.String() + ","
					leave(m.Material, o.s)
					mv.left = append(mv.left, Left{d.Object, m.name, o.s})
					continue
				}
				o.at.UVSet = 1
			}
			*o.s.slot(&uvs) = o.at
			if mi == 0 && o.s == framed {
				// The renderer mirrors a map's tangents by the signs of its scale, which may be others now.
				was, now := signsOf(Resolve(m.Material, framed)), signsOf(o.at)
				mk.signs = [2]float32{was[0] * now[0], was[1] * now[1]}
			}
		}
		if m.DetailMaskTexture != nil { // always read at the first set as it is
			lost += "detail mask,"
			mv.left = append(mv.left, Left{d.Object, m.name, Detail})
			m.DetailMaskTexture = nil
		}
		if mi == 0 {
			mk.follow = follow
		}
		if m.ClearcoatNormalTexture != nil {
			mv.coatNormal(m.Material, lead, &uvs, mk, framed)
		}
		if rot := lead.Transform.Rotation; follow && rot != 0 {
			m.NormalTexture = mv.turned(m.NormalTexture, rot, [2]float32{1, 1}, [2]float32{1, 1})
			if Resolve(m.Material, Detail) == lead {
				m.DetailNormalTexture = mv.turned(m.DetailNormalTexture, rot, [2]float32{1, 1}, [2]float32{1, 1})
			}
			if m.Anisotropy.Strength != 0 {
				m.Anisotropy.Rotation += rot
			}
		}
		Clear(m.Material)
		uvs.set(m.Material)
		mv.renumber(m.id, lost)
	}
	for _, g := range geoms {
		if len(g.mesh.UVs) == 0 || len(g.mesh.UVs) != len(g.mesh.Positions) {
			continue
		}
		mv.mesh(d, pi, g, mk, tangentMap(main) != numMaps)
		mv.renumberMesh(g.id, mk)
	}
}

// tangentMap returns the map whose UV set the tangents of m's meshes are for, or numMaps when m has none in tangent space.
func tangentMap(m *scenemodel.Material) Map {
	switch {
	case m.NormalTexture != nil:
		return Normal
	case m.ClearcoatNormalTexture != nil:
		return ClearcoatNormal
	}
	return numMaps
}

// coatNormal turns and mirrors the directions m's clear coat normal map holds to the frame it is read in once mk has moved the coordinates to lead. That is the mesh's tangents when the map reads the UV set they are for, the one of m's map framed, and otherwise the directions its own coordinates grow in, which turn with them exactly where they are not stretched over the surface. uvs holds where the maps besides those at lead are read then.
func (mv *mover) coatNormal(m *scenemodel.Material, lead render3d.TextureUV, uvs *slots, mk move, framed Map) {
	was, now := Resolve(m, ClearcoatNormal), canonical(*ClearcoatNormal.slot(uvs))
	if now.UVSet != 0 { // its set holds the coordinates it did
		return
	}
	turn, mirror := lead.Transform.Rotation, signsOf(lead)
	if !mk.follow && Resolve(m, framed).UVSet == was.UVSet {
		turn, mirror = 0, mk.signs
	}
	in := signsOf(was)
	m.ClearcoatNormalTexture = mv.turned(m.ClearcoatNormalTexture, turn, [2]float32{in[0] * mirror[0], in[1] * mirror[1]}, signsOf(now))
}

// signsOf returns the signs of uv's scale, by which the renderer mirrors the frame of a map in tangent space.
func signsOf(uv render3d.TextureUV) [2]float32 {
	s := uv.Transform.Normalized().Scale
	return [2]float32{sign(s[0]), sign(s[1])}
}

// renumberMesh gives a moved mesh an id of its own, the same for the same mesh moved the same way.
func (mv *mover) renumberMesh(id *uint32, mk move) {
	k := meshKey{*id, mk}
	if _, ok := mv.meshes[k]; !ok {
		mv.meshes[k] = mv.nextMesh
		mv.nextMesh++
	}
	*id = mv.meshes[k]
}

func sign(v float32) float32 {
	if v < 0 {
		return -1
	}
	return 1
}

// leave takes map s out of m.
func leave(m *scenemodel.Material, s Map) {
	for _, t := range s.textures(m) {
		*t = nil
	}
}

// renumber keeps a material's id for the first result of moving it and gives another one to a result that lost other maps.
func (mv *mover) renumber(id *uint32, lost string) {
	first, seen := mv.matFirst[*id]
	if !seen {
		mv.matFirst[*id] = lost
		return
	}
	if first == lost {
		return
	}
	k := matKey{*id, lost}
	if _, ok := mv.mats[k]; !ok {
		mv.mats[k] = mv.nextMat
		mv.nextMat++
	}
	*id = mv.mats[k]
}

// mesh gives g's mesh the coordinates mk says, with the tangents and morph targets that go with them. The slices it replaces are left as they are, since other parts may share them.
func (mv *mover) mesh(d *scenemodel.Drawable, pi int, g geometry, mk move, normalMap bool) {
	m := g.mesh
	n := len(m.Positions)
	t := mk.lead.Transform
	second := mk.lead.UVSet == 1 && len(m.UV2s) == n
	var targets []scenemodel.MorphTarget
	if g.level == 0 {
		targets = d.MorphTargets(pi)
	} else if g.level > 0 {
		targets = d.LODMorphTargets(pi, g.level)
	}
	turn := mk.signs
	rot := 0.0
	if mk.follow {
		turn, rot = [2]float32{sign(t.Scale[0]), sign(t.Scale[1])}, float64(t.Rotation)
	}
	retarget := false
	for i := range targets {
		retarget = retarget || slices.ContainsFunc(targets[i].TexCoords, func(uv []math3d.Vec2) bool { return len(uv) > 0 }) || len(targets[i].Tangents) > 0 && (rot != 0 || turn != [2]float32{1, 1})
	}
	weights := d.MorphWeights()
	if retarget {
		unmorph(m, targets, weights)
	}

	raw0 := m.UVs
	m.UVs = apply(m, mk.lead)
	if second && t.IsIdentity() {
		m.UVs = slices.Clone(m.UVs)
	}
	base := m.Tangents
	if len(base) == n && n > 0 {
		if mk.follow && second && !normalMap { // the tangents were for the first set
			raw := render3d.Mesh{Positions: m.Positions, Normals: m.Normals, UVs: m.UV2s, Indices: m.Indices}
			if raw.GenerateMikkTSpaceTangents() == nil {
				base = raw.Tangents
			}
		}
		if m.Tangents = base; rot != 0 || turn != [2]float32{1, 1} {
			m.Tangents = make([]math3d.Vec4, n)
			for i, tan := range base {
				m.Tangents[i] = turnTangent(tan, normalAt(m, i), rot, turn)
			}
		}
	}
	if mk.keepFirst {
		m.UV2s = raw0
	}

	if !retarget {
		return
	}
	lin := t
	lin.Offset, lin.Center = [2]float32{}, math3d.Vec2{}
	for i := range targets {
		mt := &targets[i]
		var d0, d1 []math3d.Vec2
		if len(mt.TexCoords) > 0 {
			d0 = mt.TexCoords[0]
		}
		if len(mt.TexCoords) > 1 {
			d1 = mt.TexCoords[1]
		}
		lead := d0
		if second {
			lead = d1
		}
		moved := make([]math3d.Vec2, len(lead))
		for v, uv := range lead {
			moved[v] = lin.Apply(uv)
		}
		if mk.keepFirst {
			d1 = d0
		}
		if len(moved) > 0 || len(d1) > 0 || len(mt.TexCoords) > 2 {
			mt.TexCoords = append([][]math3d.Vec2{moved, d1}, mt.TexCoords[min(2, len(mt.TexCoords)):]...)
		}
		if len(mt.Tangents) == n && len(base) == n && len(m.Tangents) == n {
			for v, dt := range mt.Tangents {
				nrm := normalAt(m, v)
				if len(mt.Normals) == n {
					nrm = nrm.Add(mt.Normals[v])
				}
				full := math3d.Vec4{X: base[v].X + dt.X, Y: base[v].Y + dt.Y, Z: base[v].Z + dt.Z, W: base[v].W}
				full = turnTangent(full, nrm, rot, turn)
				mt.Tangents[v] = math3d.Vec3{X: full.X - m.Tangents[v].X, Y: full.Y - m.Tangents[v].Y, Z: full.Z - m.Tangents[v].Z}
			}
		}
	}
	var err error
	if g.level == 0 {
		err = d.SetMorphTargets(pi, targets)
	} else {
		err = d.SetLODMorphTargets(pi, g.level, targets)
	}
	if err != nil {
		panic(fmt.Sprintf("sceneuvsets: %v", err)) // the targets are those the part had, at the same lengths
	}
	if len(weights) > 0 {
		d.SetMorphWeights(weights)
	}
}

// unmorph takes weights of targets off m, which a model with initial weights is loaded with, since SetMorphTargets takes the mesh as the base shape.
func unmorph(m *render3d.Mesh, targets []scenemodel.MorphTarget, weights []float32) {
	if !slices.ContainsFunc(weights, func(w float32) bool { return w != 0 }) {
		return
	}
	m.Positions, m.Normals, m.UVs, m.UV2s, m.Tangents = slices.Clone(m.Positions), slices.Clone(m.Normals), slices.Clone(m.UVs), slices.Clone(m.UV2s), slices.Clone(m.Tangents)
	for ti, w := range weights {
		if ti >= len(targets) || w == 0 {
			continue
		}
		t := &targets[ti]
		for i, p := range t.Positions {
			m.Positions[i] = m.Positions[i].Sub(p.Scale(w))
		}
		for set, uvs := range [][]math3d.Vec2{m.UVs, m.UV2s} {
			if set < len(t.TexCoords) && len(t.TexCoords[set]) == len(uvs) {
				for i, uv := range t.TexCoords[set] {
					uvs[i] = uvs[i].Sub(uv.Scale(w))
				}
			}
		}
	}
}

func normalAt(m *render3d.Mesh, i int) math3d.Vec3 {
	if i < len(m.Normals) {
		return m.Normals[i]
	}
	return math3d.Vec3{}
}

// turnTangent returns the tangent of coordinates turned by rot from those t is for, after mirroring them by signs. glTF's bitangent, cross(n, t) times t.W, points against V.
func turnTangent(t math3d.Vec4, n math3d.Vec3, rot float64, signs [2]float32) math3d.Vec4 {
	tan := math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z}
	bit := n.Cross(tan).Scale(t.W * signs[1])
	s, c := math.Sincos(rot)
	out := tan.Scale(float32(c) * signs[0]).Sub(bit.Scale(float32(s)))
	if l := out.Len(); l > 1e-8 {
		out = out.Scale(1 / l)
	}
	return math3d.Vec4{X: out.X, Y: out.Y, Z: out.Z, W: t.W * signs[0] * signs[1]}
}

// turned returns the normal map t for coordinates turned by rot, its directions mirrored by the signs first before the turn and by last after it: the renderer keeps the tangents of the coordinates before their transform, so with the turn in the coordinates, and in the tangents an importer makes from them, the directions the texels hold have to turn too.
func (mv *mover) turned(t *scenemodel.Texture, rot float32, first, last [2]float32) *scenemodel.Texture {
	if none := [2]float32{1, 1}; t == nil || rot == 0 && first == none && last == none {
		return t
	}
	k := turnKey{t, rot, first, last}
	if out, ok := mv.turns[k]; ok {
		return out
	}
	out := t
	img := t.Image
	if img == nil && t.KTX2 != nil {
		if dec, err := ktx2.DecodeRGBA(t.KTX2.Bytes, 0); err == nil {
			img = dec
		}
	}
	if img != nil {
		nt := *t
		nt.Image, nt.Encoded, nt.KTX2 = turnNormals(img, float64(rot), first, last), nil, nil
		out = &nt
	}
	mv.turns[k] = out
	return out
}

func turnNormals(img image.Image, rot float64, first, last [2]float32) image.Image {
	s, c := math.Sincos(rot)
	// Quarter turns are exact.
	if math.Abs(s) < 1e-6 || math.Abs(c) < 1e-6 {
		s, c = math.Round(s), math.Round(c)
	}
	b := img.Bounds()
	turn := func(x, y, most float64) (float64, float64) {
		x, y = (2*x/most-1)*float64(first[0]), (2*y/most-1)*float64(first[1])
		at := func(v float64) float64 { return math.Round(min(max((v+1)/2*most, 0), most)) }
		return at((c*x - s*y) * float64(last[0])), at((s*x + c*y) * float64(last[1]))
	}
	switch img.(type) {
	case *image.NRGBA64, *image.RGBA64, *image.Gray16:
		out := image.NewNRGBA64(image.Rect(0, 0, b.Dx(), b.Dy()))
		for y := range b.Dy() {
			for x := range b.Dx() {
				p := color.NRGBA64Model.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA64)
				r, g := turn(float64(p.R), float64(p.G), 0xffff)
				p.R, p.G = uint16(r), uint16(g)
				out.SetNRGBA64(x, y, p)
			}
		}
		return out
	}
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			p := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			r, g := turn(float64(p.R), float64(p.G), 0xff)
			p.R, p.G = uint8(r), uint8(g)
			out.SetNRGBA(x, y, p)
		}
	}
	return out
}
