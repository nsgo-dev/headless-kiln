package sceneface

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenebodyshapes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// FaceLandmarks is where AddFaceShapes placed the face: heights in metres at rest, the half width and half depth of the head, and which landmarks it measured from the surface (nose, mouth, neck) rather than placing by a head's usual proportions.
type FaceLandmarks struct {
	Front     string     `json:"front"`
	Center    [3]float64 `json:"center"`
	Top       float64    `json:"top"`
	Brows     float64    `json:"brows"`
	Eyes      float64    `json:"eyes"`
	Nose      float64    `json:"nose"`
	Mouth     float64    `json:"mouth"`
	Chin      float64    `json:"chin"`
	HalfWidth float64    `json:"halfWidth"`
	HalfDepth float64    `json:"halfDepth"`
	Measured  []string   `json:"measured,omitempty"`
	// Painted is where the eyes and mouth painted on the face are: those the vrm preset moves, or, without it, those the other sets leave painted, moving only the surface under them.
	Painted *PaintedFace `json:"painted,omitempty"`
	// HeadBone is the head bone whose vertices alone the face was looked for on and the shapes move, when the whole surface shows a face elsewhere, as on a body with no neck.
	HeadBone string `json:"headBone,omitempty"`
	// Doubt is why the face is likely the wrong place, empty when nothing says so.
	Doubt string `json:"doubt,omitempty"`
}

// RegionShapeDelta returns the displacement field of regions, which add where they overlap.
func RegionShapeDelta(regions []scenecore1.ShapeRegion) func(p [3]float64) [3]float64 {
	return func(p [3]float64) [3]float64 {
		var d [3]float64
		for _, r := range regions {
			if !(r.Radius > 0) {
				continue
			}
			q := scenesculpt.Dist3(p, r.Center) / r.Radius
			if q >= 1 {
				continue
			}
			w := (1 - q*q) * (1 - q*q)
			d = scenecore1.Add3(d, scenesculpt.Scale3(r.Move, w))
		}
		return d
	}
}

// ShapeDelta is a morph target given as a displacement of every rest world position.
type ShapeDelta struct {
	Name  string
	Delta func(p [3]float64) [3]float64
	// Exact gives, for the parts it names, each vertex's world displacement instead of Delta's, for parts such as a closed eyelid folded away at rest, whose vertices share their rest positions. Their normals stay as they are unless TurnExact is set.
	Exact map[*scenemodel.Part][][3]float64
	// TurnExact turns the normals of the Exact parts as the moved surface turns, as Delta's are, for displacements given per vertex because they depend on more than the rest position, such as skin weights.
	TurnExact bool
	// Share scales Delta at each vertex of the parts it names by the vertex's share of weight on the head bone (headGain), so a shape of the head leaves the body it runs into still.
	Share map[*scenemodel.Part][]float64
}

// AddShapeDeltas adds to b one morph target per shape, moving every visible vertex by the shape's displacement of its rest world position, carried into the part's own space as AddMorphShape carries a deformed copy's, with normals turned as the moved surface turns. Every drawable a shape moves gets all the shapes, in order, those that leave it still at zero, so one rig drives every part; a drawable none moves gets none. A shape may move nothing when allowEmpty is set, as viseme_sil does by definition.
func AddShapeDeltas(b *scenemodel.Built, shapes []ShapeDelta, allowEmpty bool) ([]scenecore3.AddedShape, error) {
	box, ok := scenemesh.RestWorldBounds(b)
	if !ok {
		return nil, fmt.Errorf("the model has no visible vertices")
	}
	eps := 1e-6 * float64(box.Size().Len())
	parts := scenecore5.VisibleDrawableParts(b)
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	type partFrame struct {
		world []([3]float64)
		inv   []math3d.Mat3
		ok    []bool
	}
	frames := make([]partFrame, len(parts))
	for i, dp := range parts {
		p := &dp.D.Parts[dp.Pi]
		m := scenecore5.RestVertexMatrices(dp.D, p, jms)
		n := len(p.Mesh.Positions)
		f := partFrame{world: make([][3]float64, n), inv: make([]math3d.Mat3, n), ok: make([]bool, n)}
		for v := range n {
			mv := m(v)
			w := mv.TransformPoint(p.Mesh.Positions[v])
			f.world[v] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
			f.inv[v], f.ok[v] = mv.Mat3().Inverse()
		}
		frames[i] = f
	}
	reps := make([]scenecore3.AddedShape, len(shapes))
	targets := make([][]scenemodel.MorphTarget, len(parts))
	moved := map[*scenemodel.Drawable]bool{}
	for si, s := range shapes {
		rep := scenecore3.AddedShape{Name: s.Name}
		for i, dp := range parts {
			p := &dp.D.Parts[dp.Pi]
			n := len(p.Mesh.Positions)
			t := scenemodel.MorphTarget{Name: s.Name, Positions: make([]math3d.Vec3, n)}
			any := false
			exact, isExact := s.Exact[p]
			share, shared := s.Share[p]
			for v := range n {
				var dw [3]float64
				if isExact {
					dw = exact[v]
				} else {
					dw = s.Delta(frames[i].world[v])
					if shared {
						dw = scenesculpt.Scale3(dw, headGain(share[v]))
					}
				}
				l := scenesculpt.Norm3(dw)
				if !(l > eps) {
					continue
				}
				if !frames[i].ok[v] {
					return nil, fmt.Errorf("part %d of %s: vertex %d has a singular rest transform", dp.Pi, dp.D.Object, v)
				}
				t.Positions[v] = frames[i].inv[v].MulVec3(math3d.Vec3{X: float32(dw[0]), Y: float32(dw[1]), Z: float32(dw[2])})
				rep.Vertices++
				rep.MaxMove = max(rep.MaxMove, l)
				any = true
			}
			if any {
				moved[dp.D] = true
				if !isExact || s.TurnExact {
					t.Normals = turnedNormals(p.Mesh.Positions, p.Mesh.Normals, p.Mesh.Indices, t.Positions)
				}
			}
			targets[i] = append(targets[i], t)
		}
		if rep.Vertices == 0 && !allowEmpty {
			return nil, fmt.Errorf("shape %q moves no vertex", s.Name)
		}
		rep.MaxMove = math.Round(rep.MaxMove*1e6) / 1e6
		reps[si] = rep
	}
	if len(moved) == 0 {
		return nil, fmt.Errorf("the shapes move no vertex")
	}
	byDrawable := map[*scenemodel.Drawable][][]scenemodel.MorphTarget{}
	var order []*scenemodel.Drawable
	for i, dp := range parts {
		if !moved[dp.D] {
			continue
		}
		if _, seen := byDrawable[dp.D]; !seen {
			order = append(order, dp.D)
			byDrawable[dp.D] = make([][]scenemodel.MorphTarget, len(dp.D.Parts))
		}
		byDrawable[dp.D][dp.Pi] = targets[i]
	}
	for _, d := range order {
		if err := scenemesh.AppendMorphTargets(d, byDrawable[d]); err != nil {
			return nil, err
		}
	}
	return reps, nil
}

// turnedNormals returns the normal offsets of a target moving pos by delta: each vertex's own normal turned by the rotation that takes its area-weighted normal on the base surface to the one on the moved surface, so hard edges and seams keep their split normals. It returns nil when the mesh has no normals or none turns.
func turnedNormals(pos, nrm []math3d.Vec3, idx []uint32, delta []math3d.Vec3) []math3d.Vec3 {
	n := len(pos)
	if len(nrm) != n {
		return nil
	}
	moved := make([]math3d.Vec3, n)
	for v := range n {
		moved[v] = pos[v].Add(delta[v])
	}
	before, after := VertexNormals(pos, idx), VertexNormals(moved, idx)
	out := make([]math3d.Vec3, n)
	any := false
	for v := range n {
		a, b := before[v], after[v]
		if delta[v] == (math3d.Vec3{}) && a == b {
			continue
		}
		if a.Len() == 0 || b.Len() == 0 {
			continue
		}
		a, b = a.Norm(), b.Norm()
		c := float64(a.Dot(b))
		if c < -0.999 {
			continue
		}
		ax := a.Cross(b)
		x := nrm[v]
		// Rodrigues' rotation taking a to b, applied to x.
		r := x.Scale(float32(c)).Add(ax.Cross(x)).Add(ax.Scale(ax.Dot(x) / float32(1+c)))
		if d := r.Sub(x); float64(d.Len()) > 1e-6 {
			out[v] = d
			any = true
		}
	}
	if !any {
		return nil
	}
	return out
}

// vertexNormals returns the area-weighted normals of a triangle list, indexed or not.
func VertexNormals(pos []math3d.Vec3, idx []uint32) []math3d.Vec3 {
	out := make([]math3d.Vec3, len(pos))
	tri := func(a, b, c uint32) {
		if int(a) >= len(pos) || int(b) >= len(pos) || int(c) >= len(pos) {
			return
		}
		fn := pos[b].Sub(pos[a]).Cross(pos[c].Sub(pos[a]))
		out[a], out[b], out[c] = out[a].Add(fn), out[b].Add(fn), out[c].Add(fn)
	}
	if len(idx) >= 3 {
		for i := 0; i+2 < len(idx); i += 3 {
			tri(idx[i], idx[i+1], idx[i+2])
		}
	} else {
		for i := 0; i+2 < len(pos); i += 3 {
			tri(uint32(i), uint32(i+1), uint32(i+2))
		}
	}
	return out
}

// ParseShapePresets splits a comma-separated list of preset sets: the face sets, FaceShapeSets, and BodyShapeSet.
func ParseShapePresets(s string) ([]string, error) {
	known := append(slices.Clone(scenecore1.FaceShapeSets), scenebodyshapes.BodyShapeSet)
	var out []string
	for _, f := range strings.Split(s, ",") {
		f = strings.ToLower(strings.TrimSpace(f))
		if f == "" {
			continue
		}
		if !slices.Contains(known, f) {
			return nil, fmt.Errorf("unknown shape preset %q, want %s", f, strings.Join(known, ", "))
		}
		if slices.Contains(out, f) {
			return nil, fmt.Errorf("shape preset %q is given twice", f)
		}
		out = append(out, f)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("name a shape preset: %s", strings.Join(known, ", "))
	}
	return out, nil
}

// AddFaceShapes adds to b the morph targets of each preset set, visemes and arkit, generated procedurally on the face it finds in b's visible meshes at rest, Y up and facing +Z or -Z, and vrm, VRM 1.0's expressions moving the eyes and mouth painted in the base colour texture of a character facing +Z (see findPaintedFace). Given with vrm, visemes and arkit move vrm's decal too, so they close the painted eyes and open the painted mouth. On a skinned character with a head bone the skeleton tells which way it faces, and a face the whole surface shows off the vertices that bone carries is looked for on those alone (see settleFace). They are approximations: soft regions placed by measured and proportional landmarks and moved by fixed amounts, a start for an artist rather than a finished face rig.
func AddFaceShapes(b *scenemodel.Built, sets []string) ([]scenecore3.AddedShape, *FaceLandmarks, error) {
	return addFaceShapes(b, sets, 0)
}

// AddRiggedFaceShapes adds the preset sets as AddFaceShapes does to a rigged character whose facing is known, front being +1 when it faces +Z, as kiln rig turns every character it rigs, or -1 when it faces -Z, so the face is looked for on that side alone rather than on the side whose profile stands out most, which hair or a bun at the back can win on a head without a modelled nose.
func AddRiggedFaceShapes(b *scenemodel.Built, sets []string, front float64) ([]scenecore3.AddedShape, *FaceLandmarks, error) {
	if front != 1 && front != -1 {
		return nil, nil, fmt.Errorf("the face's side is +1 for +Z or -1 for -Z, got %g", front)
	}
	return addFaceShapes(b, sets, front)
}

// addFaceShapes is AddFaceShapes with the face's side fixed by front, +1 for +Z, or found when it is 0.
func addFaceShapes(b *scenemodel.Built, sets []string, front float64) ([]scenecore3.AddedShape, *FaceLandmarks, error) {
	var (
		f      *Face
		pf     *paintedFace
		dec    *decal
		decal  *scenemodel.Part
		shapes []ShapeDelta
	)
	facial := slices.ContainsFunc(sets, func(s string) bool { return s != "vrm" })
	var (
		hb   *headBone
		ferr error
	)
	if facial {
		hb = findHeadBone(b)
		if front == 0 && hb != nil {
			front = hb.front
		}
		if f, ferr = sliceFace(b, front, nil); f == nil && hb == nil {
			return nil, nil, ferr
		}
	}
	// The vrm preset draws a painted face's expressions on a decal, which the other sets then move too.
	if slices.Contains(sets, "vrm") {
		var err error
		if pf, err = FindPaintedFace(b); err != nil {
			return nil, nil, fmt.Errorf("vrm: %w", err)
		}
		dec = pf.newDecal()
		if decal, err = pf.addDecals(b, dec); err != nil {
			return nil, nil, fmt.Errorf("vrm: %w", err)
		}
	}
	// painted is the face painted on the surface when only arkit and visemes are given, which the report names so the caller can point to vrm.
	var painted *paintedFace
	if facial {
		seat := pf
		if pf == nil {
			if p, err := FindPaintedFace(b); err == nil {
				painted, seat = p, p
			}
		}
		if f, ferr = settleFace(b, hb, f, ferr, front, seat); ferr != nil {
			return nil, nil, ferr
		}
	}
	for _, set := range sets {
		switch set {
		case "vrm":
			shapes = append(shapes, dec.vrmShapes(decal)...)
		case "arkit":
			for _, name := range scenecore1.ARKitShapeNames {
				s := ShapeDelta{Name: name, Delta: f.delta(arkitMoves(f, name)), Share: f.share}
				if dec != nil {
					s = dec.faceShapeDelta(decal, s, dec.arkitDelta(name))
				}
				shapes = append(shapes, s)
			}
		case "visemes":
			for _, name := range scenecore1.VisemeShapeNames {
				var mix []faceMove
				var own [][3]float64
				if dec != nil {
					own = make([][3]float64, len(dec.rest()))
				}
				for _, c := range visemeMix[name] {
					for _, m := range arkitMoves(f, c.Shape) {
						mix = append(mix, m.Scaled(c.W))
					}
					if dec != nil {
						for v, dv := range dec.arkitDelta(c.Shape) {
							own[v] = scenecore1.Add3(own[v], scenesculpt.Scale3(dv, c.W))
						}
					}
				}
				s := ShapeDelta{Name: name, Delta: f.delta(mix), Share: f.share}
				if dec != nil {
					s = dec.faceShapeDelta(decal, s, own)
				}
				shapes = append(shapes, s)
			}
		default:
			return nil, nil, fmt.Errorf("unknown shape preset %q", set)
		}
	}
	reps, err := AddShapeDeltas(b, shapes, true)
	if err != nil {
		return nil, nil, err
	}
	var lm *FaceLandmarks
	if f != nil {
		lm = f.Landmarks()
	} else {
		lm = pf.Landmarks()
	}
	if pf != nil {
		lm.Painted = &pf.report
	} else if painted != nil {
		lm.Painted = &painted.report
	}
	return reps, lm, nil
}

// arkitEyeU is how far across the face, in half widths, arkitMoves centres each eye.
const arkitEyeU = 0.40

// eyesOn reports whether f's eye line runs through the eyes painted on pf.
func (f *Face) eyesOn(pf *paintedFace) bool {
	y := f.chin + f.Eyes*f.h
	for _, e := range pf.Eyes {
		if math.Abs(y-e.Cy) > e.Hh {
			return false
		}
	}
	return true
}

// seatOnPainted places f's features on the eyes and mouth painted on pf, keeping the depth f found: the centre line between the eyes, the half width putting them where arkitMoves moves eyes, and the face's height from the eyes down to the mouth at its usual proportions, the chin below the mouth by that.
func (f *Face) seatOnPainted(pf *paintedFace) {
	const eyesV, mouthV, noseV = 0.5, 0.2, 0.33
	l, r := pf.Eyes[1], pf.Eyes[0]
	eyeY := (l.Cy + r.Cy) / 2
	if !(eyeY > pf.Mouth.Cy) || !(l.Cx > r.Cx) {
		return
	}
	f.cx = (l.Cx + r.Cx) / 2
	f.halfW = (l.Cx - r.Cx) / 2 / arkitEyeU
	f.h = (eyeY - pf.Mouth.Cy) / (eyesV - mouthV)
	f.chin = pf.Mouth.Cy - mouthV*f.h
	f.Eyes, f.Mouth, f.Nose, f.Brows = eyesV, mouthV, noseV, eyesV+0.065
	measured := []string{"eyes"}
	if !pf.mouthPlaced {
		measured = append(measured, "mouth")
	}
	if slices.Contains(f.measured, "neck") {
		measured = append(measured, "neck")
	}
	f.measured = measured
}

// face is the frame AddFaceShapes works in: u across the face in half head widths, positive toward the face's own left; v up from the chin in face heights (chin to crown); w forward from the head's centre in half depths.
type Face struct {
	cx, dc, Fwd  float64 `json:"-" yaml:"-" xml:"-"`
	halfW, halfD float64
	chin, h      float64
	top          float64
	Mouth, Nose  float64 `json:"-" yaml:"-" xml:"-"` // in v
	Eyes, Brows  float64 `json:"-" yaml:"-" xml:"-"` // in v
	measured     []string
	// bone and share are the head bone and its share of each vertex's weight when the face was found on its vertices alone, and doubt is why the face is likely misplaced.
	bone  string
	share map[*scenemodel.Part][]float64
	doubt string
}

func (f *Face) Coords(p [3]float64) (u, v, w float64) {
	return (p[0] - f.cx) * f.Fwd / f.halfW, (p[1] - f.chin) / f.h, (p[2] - f.dc) * f.Fwd / f.halfD
}

// world turns a face-frame offset (left, up, forward), in face heights, into world metres.
func (f *Face) World(d [3]float64) [3]float64 {
	return [3]float64{d[0] * f.h * f.Fwd, d[1] * f.h, d[2] * f.h * f.Fwd}
}

func (f *Face) Landmarks() *FaceLandmarks {
	r := func(x float64) float64 { return math.Round(x*1e4)/1e4 + 0 }
	front := "+z"
	if f.Fwd < 0 {
		front = "-z"
	}
	return &FaceLandmarks{
		Front:     front,
		Center:    [3]float64{r(f.cx), r(f.chin + f.Eyes*f.h), r(f.dc)},
		Top:       r(f.top),
		Brows:     r(f.chin + f.Brows*f.h),
		Eyes:      r(f.chin + f.Eyes*f.h),
		Nose:      r(f.chin + f.Nose*f.h),
		Mouth:     r(f.chin + f.Mouth*f.h),
		Chin:      r(f.chin),
		HalfWidth: r(f.halfW),
		HalfDepth: r(f.halfD),
		Measured:  f.measured,
		HeadBone:  f.bone,
		Doubt:     f.doubt,
	}
}

// faceMove is one soft region of the face moved by d (left, up, forward, in face heights), or, with collapse set, pressed down toward the line v = lid as a closing eyelid is; or, with jaw set, the jaw turned open by jaw radians and slid by d.
type faceMove struct {
	u, v, ru, rv float64
	d            [3]float64
	collapse     float64
	lid          float64
	jaw          bool
	angle        float64
}

func (m faceMove) Scaled(s float64) faceMove {
	m.d = scenesculpt.Scale3(m.d, s)
	m.collapse *= s
	m.angle *= s
	return m
}

// delta returns the displacement field of moves on f.
func (f *Face) delta(moves []faceMove) func(p [3]float64) [3]float64 {
	return func(p [3]float64) [3]float64 {
		u, v, w := f.Coords(p)
		var off [3]float64
		for _, m := range moves {
			if m.jaw {
				off = scenecore1.Add3(off, f.jawOffset(m, u, v, w))
				continue
			}
			// Only the front of the head carries the face; the back of the skull at the same height stays.
			gate := sceneproctex.Smoothstep(0, 0.45, w)
			if gate == 0 {
				continue
			}
			du, dv := (u-m.u)/m.ru, (v-m.v)/m.rv
			q := du*du + dv*dv
			if q >= 1 {
				continue
			}
			wt := (1 - q) * (1 - q) * gate
			d := m.d
			if m.collapse > 0 && v > m.lid {
				d[1] -= m.collapse * (v - m.lid)
			}
			off = scenecore1.Add3(off, scenesculpt.Scale3(d, wt))
		}
		return f.World(off)
	}
}

// jawOffset turns the lower face open about a hinge below the ears and slides it by m.d: everything below the mouth line moves in full, fading across the lips, toward the sides of the face and down the neck.
func (f *Face) jawOffset(m faceMove, u, v, w float64) [3]float64 {
	wt := 1 - sceneproctex.Smoothstep(f.Mouth-0.018, f.Mouth+0.006, v)
	wt *= 1 - sceneproctex.Smoothstep(0.75, 1.05, math.Abs(u))
	wt *= sceneproctex.Smoothstep(-0.3, -0.02, v)
	wt *= sceneproctex.Smoothstep(-0.6, 0.1, w)
	if wt == 0 {
		return [3]float64{}
	}
	off := m.d
	if m.angle != 0 {
		// The hinge sits a little behind the head's centre at about the base of the nose; forward points turn down.
		fy, fz := v-(f.Nose-0.02), (w+0.15)*f.halfD/f.h
		s, c := math.Sincos(m.angle)
		off[1] += -fz*s + fy*c - fy
		off[2] += fz*c + fy*s - fz
	}
	return scenesculpt.Scale3(off, wt)
}

// arkitMoves returns the regions ARKit shape name moves on f. Left is the face's own left.
func arkitMoves(f *Face, name string) []faceMove {
	side := 1.0
	base := name
	switch {
	case strings.HasSuffix(name, "Left"):
		base = strings.TrimSuffix(name, "Left")
	case strings.HasSuffix(name, "Right"):
		base, side = strings.TrimSuffix(name, "Right"), -1
	}
	e, mo, n, br := f.Eyes, f.Mouth, f.Nose, f.Brows
	const eyeU, cornerU = arkitEyeU, 0.36
	mv := func(u, v, ru, rv float64, d [3]float64) faceMove {
		return faceMove{u: u, v: v, ru: ru, rv: rv, d: d}
	}
	both := func(u, v, ru, rv float64, d [3]float64) []faceMove {
		return []faceMove{mv(u, v, ru, rv, d), mv(-u, v, ru, rv, [3]float64{-d[0], d[1], d[2]})}
	}
	s := side
	switch base {
	case "eyeBlink":
		return []faceMove{
			{u: s * eyeU, v: e + 0.02, ru: 0.24, rv: 0.06, collapse: 1, lid: e - 0.015},
			mv(s*eyeU, e-0.035, 0.22, 0.03, [3]float64{0, 0.008, 0}),
		}
	case "eyeLookDown":
		return []faceMove{mv(s*eyeU, e, 0.14, 0.035, [3]float64{0, -0.008, 0})}
	case "eyeLookUp":
		return []faceMove{mv(s*eyeU, e, 0.14, 0.035, [3]float64{0, 0.008, 0})}
	case "eyeLookIn":
		return []faceMove{mv(s*eyeU, e, 0.14, 0.035, [3]float64{-s * 0.008, 0, 0})}
	case "eyeLookOut":
		return []faceMove{mv(s*eyeU, e, 0.14, 0.035, [3]float64{s * 0.008, 0, 0})}
	case "eyeSquint":
		return []faceMove{
			mv(s*eyeU, e-0.03, 0.24, 0.035, [3]float64{0, 0.012, 0.002}),
			mv(s*eyeU, e+0.03, 0.24, 0.03, [3]float64{0, -0.006, 0}),
		}
	case "eyeWide":
		return []faceMove{mv(s*eyeU, e+0.03, 0.26, 0.04, [3]float64{0, 0.012, 0})}
	case "jawOpen":
		return []faceMove{{jaw: true, angle: 0.22}}
	case "jawForward":
		return []faceMove{{jaw: true, d: [3]float64{0, 0, 0.03}}}
	case "jaw":
		return []faceMove{{jaw: true, d: [3]float64{s * 0.035, 0, 0}}}
	case "mouthClose":
		return []faceMove{
			mv(0, mo+0.015, 0.42, 0.03, [3]float64{0, -0.01, 0}),
			mv(0, mo-0.015, 0.42, 0.03, [3]float64{0, 0.01, 0}),
		}
	case "mouthFunnel":
		return append([]faceMove{
			mv(0, mo, 0.5, 0.07, [3]float64{0, 0, 0.025}),
			mv(0, mo+0.02, 0.35, 0.03, [3]float64{0, 0.008, 0}),
			mv(0, mo-0.02, 0.35, 0.03, [3]float64{0, -0.008, 0}),
		}, both(cornerU, mo, 0.18, 0.05, [3]float64{-0.02, 0, 0})...)
	case "mouthPucker":
		return append([]faceMove{mv(0, mo, 0.5, 0.07, [3]float64{0, 0, 0.03})},
			both(cornerU, mo, 0.2, 0.05, [3]float64{-0.035, 0, 0})...)
	case "mouth":
		return []faceMove{mv(0, mo, 0.6, 0.08, [3]float64{s * 0.03, 0, 0})}
	case "mouthSmile":
		return []faceMove{
			mv(s*cornerU, mo+0.005, 0.26, 0.08, [3]float64{s * 0.022, 0.034, -0.01}),
			mv(s*0.45, mo+0.12, 0.25, 0.08, [3]float64{0, 0.012, 0.006}),
		}
	case "mouthFrown":
		return []faceMove{mv(s*cornerU, mo, 0.24, 0.07, [3]float64{0, -0.03, 0})}
	case "mouthDimple":
		return []faceMove{mv(s*cornerU, mo, 0.2, 0.05, [3]float64{s * 0.008, 0, -0.012})}
	case "mouthStretch":
		return []faceMove{mv(s*cornerU, mo, 0.22, 0.06, [3]float64{s * 0.035, -0.008, -0.006})}
	case "mouthRollLower":
		return []faceMove{mv(0, mo-0.018, 0.4, 0.025, [3]float64{0, 0.004, -0.012})}
	case "mouthRollUpper":
		return []faceMove{mv(0, mo+0.018, 0.4, 0.025, [3]float64{0, -0.004, -0.012})}
	case "mouthShrugLower":
		return []faceMove{mv(0, mo-0.04, 0.45, 0.06, [3]float64{0, 0.012, 0.004})}
	case "mouthShrugUpper":
		return []faceMove{mv(0, mo+0.02, 0.4, 0.035, [3]float64{0, 0.01, 0})}
	case "mouthPress":
		return []faceMove{
			mv(s*0.2, mo+0.015, 0.25, 0.03, [3]float64{0, -0.004, -0.003}),
			mv(s*0.2, mo-0.015, 0.25, 0.03, [3]float64{0, 0.004, -0.003}),
		}
	case "mouthLowerDown":
		return []faceMove{mv(s*0.18, mo-0.018, 0.25, 0.03, [3]float64{0, -0.018, 0})}
	case "mouthUpperUp":
		return []faceMove{mv(s*0.18, mo+0.018, 0.25, 0.03, [3]float64{0, 0.018, 0})}
	case "browDown":
		return []faceMove{mv(s*eyeU, br, 0.3, 0.05, [3]float64{-s * 0.006, -0.018, 0.002})}
	case "browInnerUp":
		return both(0.15, br, 0.2, 0.05, [3]float64{0, 0.02, 0})
	case "browOuterUp":
		return []faceMove{mv(s*0.6, br, 0.25, 0.05, [3]float64{0, 0.02, 0})}
	case "cheekPuff":
		return both(0.55, mo+0.06, 0.3, 0.1, [3]float64{0.02, 0, 0.012})
	case "cheekSquint":
		return []faceMove{mv(s*0.42, e-0.08, 0.25, 0.05, [3]float64{0, 0.012, 0.003})}
	case "noseSneer":
		return []faceMove{mv(s*0.14, n+0.02, 0.12, 0.05, [3]float64{0, 0.012, 0.002})}
	case "tongueOut":
		return []faceMove{mv(0, mo-0.015, 0.2, 0.03, [3]float64{0, -0.006, 0.015})}
	}
	return nil
}

type visemePart struct {
	Shape string  `json:"-" yaml:"-" xml:"-"`
	W     float64 `json:"-" yaml:"-" xml:"-"`
}

// visemeMix builds each viseme from the ARKit shapes, after the mouth shapes the Oculus viseme reference shows.
var visemeMix = map[string][]visemePart{
	"viseme_sil": nil,
	"viseme_PP":  {{"mouthPressLeft", 1}, {"mouthPressRight", 1}, {"mouthRollLower", 0.3}, {"mouthRollUpper", 0.3}},
	"viseme_FF":  {{"jawOpen", 0.1}, {"mouthRollLower", 0.7}, {"mouthUpperUpLeft", 0.3}, {"mouthUpperUpRight", 0.3}},
	"viseme_TH":  {{"jawOpen", 0.2}, {"tongueOut", 0.4}, {"mouthUpperUpLeft", 0.1}, {"mouthUpperUpRight", 0.1}},
	"viseme_DD":  {{"jawOpen", 0.25}, {"mouthStretchLeft", 0.2}, {"mouthStretchRight", 0.2}},
	"viseme_kk":  {{"jawOpen", 0.3}, {"mouthStretchLeft", 0.3}, {"mouthStretchRight", 0.3}},
	"viseme_CH":  {{"jawOpen", 0.15}, {"mouthFunnel", 0.6}, {"mouthPucker", 0.2}, {"mouthUpperUpLeft", 0.2}, {"mouthUpperUpRight", 0.2}},
	"viseme_SS":  {{"jawOpen", 0.1}, {"mouthStretchLeft", 0.5}, {"mouthStretchRight", 0.5}, {"mouthSmileLeft", 0.2}, {"mouthSmileRight", 0.2}},
	"viseme_nn":  {{"jawOpen", 0.2}, {"mouthStretchLeft", 0.15}, {"mouthStretchRight", 0.15}},
	"viseme_RR":  {{"jawOpen", 0.15}, {"mouthPucker", 0.4}, {"mouthFunnel", 0.3}},
	"viseme_aa":  {{"jawOpen", 0.7}, {"mouthLowerDownLeft", 0.3}, {"mouthLowerDownRight", 0.3}, {"mouthUpperUpLeft", 0.15}, {"mouthUpperUpRight", 0.15}},
	"viseme_E":   {{"jawOpen", 0.4}, {"mouthStretchLeft", 0.4}, {"mouthStretchRight", 0.4}, {"mouthUpperUpLeft", 0.2}, {"mouthUpperUpRight", 0.2}},
	"viseme_I":   {{"jawOpen", 0.25}, {"mouthStretchLeft", 0.6}, {"mouthStretchRight", 0.6}, {"mouthSmileLeft", 0.2}, {"mouthSmileRight", 0.2}},
	"viseme_O":   {{"jawOpen", 0.45}, {"mouthFunnel", 0.8}},
	"viseme_U":   {{"jawOpen", 0.15}, {"mouthPucker", 0.9}, {"mouthFunnel", 0.3}},
}

// faceSlices is the head cut by horizontal planes: at each plane the points where triangle edges cross it.
type faceSlices struct {
	lo, step float64
	xs, zs   [][]float64
}

func (s *faceSlices) Y(i int) float64 { return s.lo + (float64(i)+0.5)*s.step }

// minHeadShare is the least share of the model's height a head found above a neck spans: a figure eight heads tall has one an eighth of it, so anything under a sixteenth that narrows and widens again is a protrusion above the head.
const minHeadShare = 1.0 / 16

// FindFace locates the head in b's visible meshes at rest and the face on it: the one the whole surface shows (sliceFace), looking the way the skeleton faces when it tells, or, when that lies off the vertices a head bone carries, the one on those vertices (settleFace).
func FindFace(b *scenemodel.Built) (*Face, error) {
	hb := findHeadBone(b)
	front := 0.0
	if hb != nil {
		front = hb.front
	}
	f, err := sliceFace(b, front, nil)
	return settleFace(b, hb, f, err, front, nil)
}

// sliceFace finds the head and the face on it from slices of b's visible meshes at rest, or of the triangles h carries alone when h is given, with the face's side fixed by front, +1 for +Z or -1 for -Z, or found when it is 0. It slices the model horizontally; from the top down the head widens and then, on a model with a neck, narrows into it before the shoulders widen again. The face side is the one whose central profile has a nose standing out of it (+Z without one), the chin is where that profile falls back toward the neck, the mouth is the deepest notch of the profile between the lips, and eyes and brows sit at a head's usual proportions above the chin.
func sliceFace(b *scenemodel.Built, front float64, h *headBone) (*Face, error) {
	box, ok := scenemesh.RestWorldBounds(b)
	if !ok {
		return nil, fmt.Errorf("the model has no visible vertices")
	}
	lo, hi := float64(box.Min.Y), float64(box.Max.Y)
	if h != nil {
		if !h.found {
			return nil, fmt.Errorf("the head bone %q carries no vertices", h.name)
		}
		lo, hi = h.lo[1], h.hi[1]
	}
	if !(hi > lo) {
		return nil, fmt.Errorf("the model is flat; a face needs a head with height")
	}
	// Among the head's own vertices only the neck under it is not the head, so a narrowing in their upper half is a bun or a hat's pompom.
	minHead := minHeadShare * (hi - lo)
	if h != nil {
		minHead = (hi - lo) / 2
	}
	const nb = 160
	sl := &faceSlices{lo: lo, step: (hi - lo) / nb, xs: make([][]float64, nb), zs: make([][]float64, nb)}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, dp := range scenecore5.VisibleDrawableParts(b) {
		p := &dp.D.Parts[dp.Pi]
		m := scenecore5.RestVertexMatrices(dp.D, p, jms)
		w := make([][3]float64, len(p.Mesh.Positions))
		for v, pos := range p.Mesh.Positions {
			q := m(v).TransformPoint(pos)
			w[v] = [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
		}
		onHead := func(a, b, c int) bool {
			if h == nil {
				return true
			}
			s := h.share[p]
			return min(s[a], s[b], s[c]) >= headCarried
		}
		tri := func(a, b, c [3]float64) {
			ylo, yhi := min(a[1], b[1], c[1]), max(a[1], b[1], c[1])
			i0 := max(0, int(math.Ceil((ylo-lo)/sl.step-0.5)))
			i1 := min(nb-1, int(math.Floor((yhi-lo)/sl.step-0.5)))
			for i := i0; i <= i1; i++ {
				y := sl.Y(i)
				for _, e := range [3][2][3]float64{{a, b}, {b, c}, {c, a}} {
					p, q := e[0], e[1]
					if p[1] == q[1] || (p[1]-y)*(q[1]-y) > 0 {
						continue
					}
					t := (y - p[1]) / (q[1] - p[1])
					sl.xs[i] = append(sl.xs[i], p[0]+t*(q[0]-p[0]))
					sl.zs[i] = append(sl.zs[i], p[2]+t*(q[2]-p[2]))
				}
			}
		}
		idx := p.Mesh.Indices
		if len(idx) >= 3 {
			for i := 0; i+2 < len(idx); i += 3 {
				if int(max(idx[i], idx[i+1], idx[i+2])) < len(w) && onHead(int(idx[i]), int(idx[i+1]), int(idx[i+2])) {
					tri(w[idx[i]], w[idx[i+1]], w[idx[i+2]])
				}
			}
		} else {
			for i := 0; i+2 < len(w); i += 3 {
				if onHead(i, i+1, i+2) {
					tri(w[i], w[i+1], w[i+2])
				}
			}
		}
	}
	width := make([]float64, nb)
	for i := range nb {
		width[i] = -1
		if len(sl.xs[i]) > 0 {
			width[i] = slices.Max(sl.xs[i]) - slices.Min(sl.xs[i])
		}
	}
	top := nb - 1
	for top >= 0 && width[top] < 0 {
		top--
	}
	if top < 4 {
		return nil, fmt.Errorf("the model has too little surface to find a face on")
	}
	// Walk down from the crown: the widest slice so far is the head's, a slice narrower by a fifth starts the neck, and widening past the narrowest neck slice by a third is the shoulders.
	wmax, widest, neck := 0.0, top, -1
	wmin := math.Inf(1)
	neckFound := false
	for i := top; i >= 0; i-- {
		w := width[i]
		if w < 0 {
			continue
		}
		if neck < 0 || wmin >= 0.8*wmax {
			if w > wmax {
				wmax, widest, neck, wmin = w, i, -1, math.Inf(1)
				continue
			}
		}
		if w < wmin {
			wmin, neck = w, i
		}
		if wmin < 0.8*wmax && w > 1.3*wmin {
			if sl.Y(top)-sl.Y(neck) < minHead {
				// Too short to be a head: a thin lock standing off the crown, as an ahoge does, or a pompom on a hat. The head starts where the model widens again.
				top, wmax, widest, neck, wmin = i, w, i, -1, math.Inf(1)
				continue
			}
			neckFound = true
			break
		}
	}
	bottom := 0
	if neckFound {
		bottom = neck
	}
	for bottom < top && width[bottom] < 0 {
		bottom++
	}
	headSpan := sl.Y(top) - sl.Y(bottom)
	if !(headSpan > 0) || wmax <= 0 {
		return nil, fmt.Errorf("found no head: the model has no slice wider than a point")
	}
	cx := (slices.Max(sl.xs[widest]) + slices.Min(sl.xs[widest])) / 2
	halfW := wmax / 2
	zlo, zhi := math.Inf(1), math.Inf(-1)
	for i := bottom; i <= top; i++ {
		for k, x := range sl.xs[i] {
			if math.Abs(x-cx) <= halfW {
				zlo, zhi = min(zlo, sl.zs[i][k]), max(zhi, sl.zs[i][k])
			}
		}
	}
	dc, halfD := (zlo+zhi)/2, (zhi-zlo)/2
	if !(halfD > 0) {
		return nil, fmt.Errorf("found no head: the head has no depth")
	}
	// profile returns the farthest the central band reaches along dir at each slice, NaN where it has no surface.
	profile := func(dir float64) []float64 {
		out := make([]float64, nb)
		for i := range nb {
			out[i] = math.NaN()
			for k, x := range sl.xs[i] {
				if math.Abs(x-cx) <= 0.12*halfW {
					z := (sl.zs[i][k] - dc) * dir
					if math.IsNaN(out[i]) || z > out[i] {
						out[i] = z
					}
				}
			}
		}
		return out
	}
	// prominence is how far a slice of the profile stands out of the slices k above and below it.
	prominence := func(pr []float64, i, k int) float64 {
		if i-k < bottom || i+k > top || math.IsNaN(pr[i]) || math.IsNaN(pr[i-k]) || math.IsNaN(pr[i+k]) {
			return math.Inf(-1)
		}
		return pr[i] - (pr[i-k]+pr[i+k])/2
	}
	k := max(1, int(math.Round(0.05*headSpan/sl.step)))
	bestNose := func(pr []float64) (int, float64) {
		at, best := -1, math.Inf(-1)
		for i := bottom + int(0.2*float64(top-bottom)); i <= bottom+int(0.75*float64(top-bottom)); i++ {
			if p := prominence(pr, i, k); p > best {
				at, best = i, p
			}
		}
		return at, best
	}
	plus, minus := profile(1), profile(-1)
	np, sp := bestNose(plus)
	nm, sm := bestNose(minus)
	f := &Face{cx: cx, dc: dc, Fwd: 1, halfW: halfW, halfD: halfD, top: sl.Y(top)}
	pr, noseAt, noseScore := plus, np, sp
	if front < 0 || (front == 0 && sm > sp && sm > 0.04*halfD) {
		f.Fwd, pr, noseAt, noseScore = -1, minus, nm, sm
	}
	hasNose := noseAt >= 0 && noseScore > 0.04*halfD
	if hasNose {
		f.measured = append(f.measured, "nose")
	}
	if neckFound {
		f.measured = append(f.measured, "neck")
	}
	// The chin is the lowest slice whose profile still reaches past halfway from the neck's front to the face's.
	front, frontAt := math.Inf(-1), top
	for i := bottom; i <= top; i++ {
		if !math.IsNaN(pr[i]) && pr[i] > front {
			front, frontAt = pr[i], i
		}
	}
	if hasNose {
		frontAt = noseAt
	}
	neckFront := pr[bottom]
	for j := bottom; math.IsNaN(neckFront) && j < top; j++ {
		neckFront = pr[j]
	}
	chinAt := bottom
	for i := frontAt; i > bottom; i-- {
		if !math.IsNaN(pr[i]) && pr[i] < neckFront+0.45*(front-neckFront) {
			chinAt = i + 1
			break
		}
	}
	f.chin = sl.Y(chinAt)
	if chinAt == bottom {
		f.chin = sl.Y(bottom) - sl.step/2
	}
	f.h = f.top + sl.step/2 - f.chin
	// A nose sits about a third of the way up from the chin; a chin the profile puts far from that is replaced by the proportion.
	const noseV = 0.33
	if hasNose {
		ny := sl.Y(noseAt)
		if v := (ny - f.chin) / f.h; v < 0.22 || v > 0.45 {
			f.chin = ny - noseV/(1-noseV)*(f.top-ny)
			f.h = f.top + sl.step/2 - f.chin
		}
		f.Nose = (ny - f.chin) / f.h
	} else {
		f.Nose = noseV
	}
	if !(f.h > 0) {
		return nil, fmt.Errorf("found no face: the head has no height above its chin")
	}
	// The lips part at the deepest notch of the profile between the chin and the nose: the slice the profile dips under on both sides, by the lesser of the farthest it reaches within kk slices above and below. Measuring against both sides keeps the hollow under an overhanging nose, which stands out of the profile on one side only, from passing for the mouth.
	notch := func(i, k int) float64 {
		if i-k < bottom || i+k > top || math.IsNaN(pr[i]) {
			return math.Inf(-1)
		}
		below, above := math.Inf(-1), math.Inf(-1)
		for j := 1; j <= k; j++ {
			if !math.IsNaN(pr[i-j]) {
				below = max(below, pr[i-j])
			}
			if !math.IsNaN(pr[i+j]) {
				above = max(above, pr[i+j])
			}
		}
		return min(below, above) - pr[i]
	}
	f.Mouth = 0.2
	kk := max(1, int(math.Round(0.025*f.h/sl.step)))
	best, mouthFound := 0.006*f.h, false
	for i := bottom; i <= top; i++ {
		v := (sl.Y(i) - f.chin) / f.h
		if v < 0.14 || v > min(0.27, f.Nose-0.05) {
			continue
		}
		if p := notch(i, kk); p > best {
			best, f.Mouth, mouthFound = p, v, true
		}
	}
	if mouthFound {
		f.measured = append(f.measured, "mouth")
	}
	f.Eyes = math.Max(0.5, f.Nose+0.15)
	f.Brows = f.Eyes + 0.065
	return f, nil
}
