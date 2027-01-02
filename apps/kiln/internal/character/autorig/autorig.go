// Package autorig fits a humanoid, quadruped, bird, serpent, hexapod or spider skeleton to a triangle mesh and weights the mesh to it. It voxelises the mesh into a solid, finds landmarks from horizontal cross-sections of the solid and from medial paths through it, and weights each vertex by its geodesic distance through the solid to each bone (geodesic voxel binding), so a bone never pulls on a limb it only lies near across a gap. It imports only the standard library.
package autorig

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
)

// Mesh is a triangle mesh in the canonical frame: +Y up, the character facing +Z with its left toward +X, in metres. It may be open, non-manifold or in several parts.
type Mesh struct {
	Positions [][3]float64
	Triangles [][3]int32
}

// Voxel resolutions along the mesh's height that Options.Resolution may take.
const (
	DefaultResolution = 160
	MinResolution     = 48
	MaxResolution     = 256
)

// Options steer Fit.
type Options struct {
	// Resolution is the voxel count along the mesh's height, or along its longest extent for the creature templates (see CreatureTemplates), which lie, sprawl or spread wider than they stand tall; 0 means DefaultResolution.
	Resolution int
	// Segments is the number of spine bones a serpent's body gets between its head and its tail; 0 means DefaultSegments.
	Segments int
	// Landmarks place landmarks by name (see TemplateLandmarks) in the canonical frame, over what the fit finds. A humanoid's crotch or armpit steers the fit of the joints that depend on it; any other landmark moves only itself.
	Landmarks map[string][3]float64
	// Chains asks a humanoid fit for secondary chains of the ChainKinds named, where the mesh has hair or a skirt hanging loose for them.
	Chains []string
	// AutoSkirt adds the skirt's chains, whether or not Chains names them, when a skirt, robe or coat hangs over much of the thighs (see drapes), which only passes through the legs while it rides the hips.
	AutoSkirt bool
	// CompactSkirt fits only the four diagonal skirt sectors.
	CompactSkirt bool
	// CompactHair omits the two cheek chains and the extra crown lock.
	CompactHair bool
	// Hair marks, by vertex of the mesh, the parts named hair for FitHaired, nil when none is.
	Hair []bool
	// Fingers gives a humanoid's hands finger bones, three a finger (see fitFingers).
	Fingers bool
	// Skin marks, by vertex of the mesh, its bare skin, such as the parts kiln mesh -toon names face and skin; nil marks none. The hair chains leave skin to the body, and only with the face marked does a humanoid's hair get chains for the locks either side of it, Hair1 and Hair7: those locks lie against the cheeks, and the face, which stands out of the skull as the hair does, cannot be told from them by its shape alone.
	Skin []bool
	// LandmarksOnly stops once the landmarks and bones are placed, leaving Result.Influences and Chains empty, for a caller that needs to know where the body is but not how to skin it.
	LandmarksOnly bool
	// Rigid is the rule for a figure built of separate solid pieces, one of RigidModes; empty means RigidAuto. In a jointed figure every piece moves rigidly with one bone, except one that runs across several joints, which blends among those bones alone.
	Rigid string
	// Names are what the mesh's maker calls its parts, the surest names first. A humanoid of several solids takes from them which are its limbs and which its clothes and gear, where the words are known and the shape does not say otherwise.
	Names []PartName
	// Bind gives pieces of the mesh wholly to a bone, whatever Rigid says.
	Bind []Binding
	// Store, when it is not nil, keeps the fit for later runs that change only Fingers and Bind.
	Store Store
}

// Binding gives a piece of the mesh wholly to a bone.
type Binding struct {
	// Piece numbers the piece as Result.Pieces does, from 0; -1 takes every piece most of whose vertices are of From up to but not including To instead.
	Piece    int
	From, To int
	Bone     string
}

// LandmarkNames are the landmarks Humanoid reports, in report order: the crotch and armpits it measures first, then the joints, .L and .R the character's own left and right.
var LandmarkNames = []string{
	"crotch", "armpit.L", "armpit.R",
	"hips", "spine", "chest", "neck", "head", "headTop",
	"clavicle.L", "shoulder.L", "elbow.L", "wrist.L", "handTip.L",
	"clavicle.R", "shoulder.R", "elbow.R", "wrist.R", "handTip.R",
	"hip.L", "knee.L", "ankle.L", "toe.L",
	"hip.R", "knee.R", "ankle.R", "toe.R",
}

// How a landmark was placed.
const (
	Detected  = "detected"
	Estimated = "estimated"
	Override  = "override"
)

// Landmark is one landmark of the fit.
type Landmark struct {
	Name string
	Pos  [3]float64
	// Source is Detected, Estimated (from body proportions, because the mesh did not show it) or Override.
	Source string
}

// Bone is one bone of the fitted skeleton, from its head (the joint) to its tail.
type Bone struct {
	Name string
	// Parent indexes Result.Bones, -1 for the root.
	Parent     int
	Head, Tail [3]float64
}

// BoneSpec is one bone of a template: its name and parent's, the landmarks at its head and tail, and the body region it weights.
type BoneSpec struct {
	Name, Parent, Head, Tail string
	region                   int8
}

// HumanoidBones names the bones Humanoid fits, each with its parent and the landmarks at its head and tail. The names are NSGo Game's anim3d humanoid roles, so anim3d.GuessBoneMap maps every bone to its own role, the shoulders (clavicles) to anim3d's optional shoulder roles, as Unity's and VRM's shoulder bones are named.
var HumanoidBones = []BoneSpec{
	{"Hips", "", "hips", "spine", regionTorso},
	{"Spine", "Hips", "spine", "chest", regionTorso},
	{"Chest", "Spine", "chest", "neck", regionTorso},
	{"Neck", "Chest", "neck", "head", regionTorso},
	{"Head", "Neck", "head", "headTop", regionHead},
	{"LeftShoulder", "Chest", "clavicle.L", "shoulder.L", regionShoulder},
	{"LeftUpperArm", "LeftShoulder", "shoulder.L", "elbow.L", regionArmL},
	{"LeftLowerArm", "LeftUpperArm", "elbow.L", "wrist.L", regionArmL},
	{"LeftHand", "LeftLowerArm", "wrist.L", "handTip.L", regionArmL},
	{"RightShoulder", "Chest", "clavicle.R", "shoulder.R", regionShoulder},
	{"RightUpperArm", "RightShoulder", "shoulder.R", "elbow.R", regionArmR},
	{"RightLowerArm", "RightUpperArm", "elbow.R", "wrist.R", regionArmR},
	{"RightHand", "RightLowerArm", "wrist.R", "handTip.R", regionArmR},
	{"LeftUpperLeg", "Hips", "hip.L", "knee.L", regionLegL},
	{"LeftLowerLeg", "LeftUpperLeg", "knee.L", "ankle.L", regionLegL},
	{"LeftFoot", "LeftLowerLeg", "ankle.L", "toe.L", regionLegL},
	{"RightUpperLeg", "Hips", "hip.R", "knee.R", regionLegR},
	{"RightLowerLeg", "RightUpperLeg", "knee.R", "ankle.R", regionLegR},
	{"RightFoot", "RightLowerLeg", "ankle.R", "toe.R", regionLegR},
}

// The skeleton templates Fit takes.
const (
	TemplateHumanoid  = "humanoid"
	TemplateQuadruped = "quadruped"
	TemplateBird      = "bird"
	TemplateSerpent   = "serpent"
	TemplateHexapod   = "hexapod"
	TemplateSpider    = "spider"
)

// Templates lists the skeleton templates in the order kiln names them.
var Templates = []string{TemplateHumanoid, TemplateQuadruped, TemplateBird, TemplateSerpent, TemplateHexapod, TemplateSpider}

// CreatureTemplates are the templates fitted by splitting the body into a core and the limbs leaving it, or along its medial axis, rather than by horizontal cross-sections: they voxelise along the mesh's longest extent.
var CreatureTemplates = []string{TemplateBird, TemplateSerpent, TemplateHexapod, TemplateSpider}

// The number of spine bones Options.Segments may give a serpent.
const (
	DefaultSegments = 8
	MinSegments     = 3
	MaxSegments     = 32
)

// TemplateBones returns the bones of template, a serpent's with DefaultSegments spine bones, or nil for an unknown one.
func TemplateBones(template string) []BoneSpec { return TemplateBonesN(template, DefaultSegments) }

// TemplateBonesN returns the bones of template, a serpent's with segments spine bones, or nil for an unknown template or a segment count outside MinSegments to MaxSegments.
func TemplateBonesN(template string, segments int) []BoneSpec {
	switch template {
	case TemplateHumanoid:
		return HumanoidBones
	case TemplateQuadruped:
		return QuadrupedBones
	case TemplateBird:
		return BirdBones
	case TemplateSerpent:
		return serpentBones(segments)
	case TemplateHexapod:
		return legBones(6)
	case TemplateSpider:
		return legBones(8)
	}
	return nil
}

// TemplateLandmarks returns the landmark names of template in report order, a serpent's with DefaultSegments spine bones, or nil for an unknown one.
func TemplateLandmarks(template string) []string {
	return TemplateLandmarksN(template, DefaultSegments)
}

// TemplateLandmarksN returns the landmark names of template in report order, a serpent's with segments spine bones, or nil for an unknown template or a segment count outside MinSegments to MaxSegments.
func TemplateLandmarksN(template string, segments int) []string {
	switch template {
	case TemplateHumanoid:
		return LandmarkNames
	case TemplateQuadruped:
		return QuadrupedLandmarkNames
	case TemplateBird:
		return BirdLandmarkNames
	case TemplateSerpent:
		return serpentLandmarks(segments)
	case TemplateHexapod:
		return legLandmarks(6)
	case TemplateSpider:
		return legLandmarks(8)
	}
	return nil
}

// SettableLandmarks returns the landmark names Options.Landmarks may place on template: its TemplateLandmarksN and, for a quadruped, those of the wings it may have.
func SettableLandmarks(template string, segments int) []string {
	names := TemplateLandmarksN(template, segments)
	if template == TemplateQuadruped {
		names = slices.Concat(names, QuadrupedWingLandmarkNames)
	}
	return names
}

// The body regions the fit splits the solid into, which a bone's geodesic distance crosses out of at a cost (see regionCost).
const (
	regionNone  int8 = -1 // solid off the body, in parts of their own
	regionTorso int8 = 0  // torso, neck and head
	regionArmL  int8 = 1
	regionArmR  int8 = 2
	regionLegL  int8 = 3
	regionLegR  int8 = 4
	regionHead  int8 = 5 // above the jaw line, and what hangs from the head
	// regionShoulder is the shoulder bones' own region, which no voxel is in: they reach into the torso and the arm alike (see regionCost and bindWeights).
	regionShoulder int8 = 6
	// regionLimb is the first of a creature's limb regions, one per wing or leg, regionLimb plus the limb's index.
	regionLimb int8 = 7
)

// Influence is one vertex's four strongest bones (indices into Result.Bones) and their weights, which sum to 1; unused slots weigh 0.
type Influence struct {
	Joints  [4]uint16
	Weights [4]float32
}

// Warning is something the fit could not see and guessed, or a sign the mesh is not posed as assumed.
type Warning struct {
	// Kind is "estimated" for landmarks placed from body proportions and "orientation" for a mesh that seems to face or stand otherwise than the canonical frame.
	Kind      string
	Landmarks []string
	Message   string
}

// Result is a fitted and weighted skeleton.
type Result struct {
	Bones      []Bone
	Landmarks  []Landmark
	Influences []Influence
	// VoxelSize is the voxel edge in metres; SolidVoxels counts the voxels inside the mesh.
	VoxelSize   float64
	SolidVoxels int
	// Open reports that the surface has a hole the outside leaks through, so the inside was taken as what the surface hides from most directions (see newGrid).
	Open bool
	// FallbackVertices counts the vertices on parts no bone passes through, which took weights by straight-line distance to the bones.
	FallbackVertices int
	Warnings         []Warning
	// Chains are the secondary chains added after the template's bones.
	Chains []Chain
	// LooseHair says that FitHaired left the hair to the caller, who can lay guides down it (see hairguide).
	LooseHair bool
	// Props are the rigid parts the hands hold, each bound wholly to its hand.
	Props []Prop
	// Jointed reports a figure built of separate solid pieces, bound piece by piece (see Options.Rigid).
	Jointed bool
	// Pieces are the mesh's connected solids, in the order of their first triangles, for a jointed figure and for Options.Bind; Piece.Bones is nil for one with weights of its own.
	Pieces []Piece
	// PartedVertices counts the vertices that lost the share of a limb they only lie close to.
	PartedVertices int
}

// Humanoid fits HumanoidBones to m and weights every vertex of m to them.
func Humanoid(m Mesh, o Options) (*Result, error) { return Fit(TemplateHumanoid, m, o) }

// Quadruped fits QuadrupedBones to m and weights every vertex of m to them.
func Quadruped(m Mesh, o Options) (*Result, error) { return Fit(TemplateQuadruped, m, o) }

// fitted is what a template's fit leaves for Fit: every landmark, what it guessed, each voxel's body region and the body's height in metres.
type fitted struct {
	lm       map[string]Landmark
	warnings []Warning
	regions  []int8
	height   float64
	// clothing is a humanoid's skirt and hair, nil for other templates.
	clothing *clothing
	// dressed is the grid of the figure with all it wears and its regions, where the body was fitted without; clothing is found on it then.
	dressed        *grid
	dressedRegions []int8
	// armpit is the height of a humanoid's lower armpit, below which its shoulder bones reach little (see bindWeights).
	armpit float64
	// flanks tells a humanoid's trunk below the armpit from the arm on the left [0] and right [1] side (see flank), nil where the fit did not follow it.
	flanks [2]func(p [3]float64) bool
	// owners gives bones whose region the fit decides, a creature's limbs', their region, over their BoneSpec's.
	owners map[string]int8
}

// Fit fits template's bones to m and weights every vertex of m to them.
func Fit(template string, m Mesh, o Options) (*Result, error) {
	key := ""
	if o.Store != nil && !o.LandmarksOnly {
		key = fitKey(template, m, o)
		if b := loadBound(o.Store.Load(key), m); b != nil {
			return b.finish(m, o)
		}
	}
	b, err := bindMesh(template, m, o)
	if err != nil {
		return nil, err
	}
	if o.LandmarksOnly {
		return &b.Result, nil
	}
	if key != "" {
		o.Store.Save(key, b.data())
	}
	return b.finish(m, o)
}

// bindMesh is Fit but for the finger bones and the pieces Options.Bind names.
func bindMesh(template string, m Mesh, o Options) (*bound, error) {
	segments := o.Segments
	if segments == 0 {
		segments = DefaultSegments
	}
	if !slices.Contains(Templates, template) {
		return nil, fmt.Errorf("autorig: unknown template %q (want one of %s)", template, strings.Join(Templates, ", "))
	}
	if o.Segments != 0 && template != TemplateSerpent {
		return nil, fmt.Errorf("autorig: segments need the serpent template")
	}
	if segments < MinSegments || segments > MaxSegments {
		return nil, fmt.Errorf("autorig: %d segments is outside %d to %d", segments, MinSegments, MaxSegments)
	}
	bones, names := TemplateBonesN(template, segments), TemplateLandmarksN(template, segments)
	if len(m.Triangles) == 0 || len(m.Positions) == 0 {
		return nil, errors.New("autorig: the mesh has no triangles")
	}
	if o.Skin != nil && len(o.Skin) != len(m.Positions) {
		return nil, fmt.Errorf("autorig: %d skin marks for %d vertices", len(o.Skin), len(m.Positions))
	}
	for _, t := range m.Triangles {
		for _, v := range t {
			if v < 0 || int(v) >= len(m.Positions) {
				return nil, fmt.Errorf("autorig: a triangle names vertex %d of %d", v, len(m.Positions))
			}
		}
	}
	for _, p := range m.Positions {
		for _, c := range p {
			if math.IsNaN(c) || math.IsInf(c, 0) {
				return nil, errors.New("autorig: the mesh has a vertex that is not finite")
			}
		}
	}
	for _, k := range o.Chains {
		if !slices.Contains(ChainKinds, k) {
			return nil, fmt.Errorf("autorig: unknown chain %q (want %s)", k, strings.Join(ChainKinds, " or "))
		}
		if template != TemplateHumanoid {
			return nil, fmt.Errorf("autorig: %s chains need the humanoid template", k)
		}
	}
	if o.Fingers && template != TemplateHumanoid {
		return nil, errors.New("autorig: fingers need the humanoid template")
	}
	for name := range o.Landmarks {
		if settable := SettableLandmarks(template, segments); !slices.Contains(settable, name) {
			return nil, fmt.Errorf("autorig: unknown %s landmark %q (want one of %s)", template, name, strings.Join(settable, ", "))
		}
	}
	rigid := o.Rigid
	if rigid == "" {
		rigid = RigidAuto
	}
	if !slices.Contains(RigidModes, rigid) {
		return nil, fmt.Errorf("autorig: unknown rigid mode %q (want one of %s)", rigid, strings.Join(RigidModes, ", "))
	}
	res := o.Resolution
	if res == 0 {
		res = DefaultResolution
	}
	if res < MinResolution || res > MaxResolution {
		return nil, fmt.Errorf("autorig: resolution %d is outside %d to %d", res, MinResolution, MaxResolution)
	}
	var pm *pieceMesh
	var fromPieces map[string][3]float64
	// drs is a humanoid of several solids, its clothes and gear among them.
	var drs *dressed
	if !o.LandmarksOnly {
		pm = splitPieces(m)
		if template == TemplateHumanoid && rigid != RigidOff {
			fromPieces = pieceLandmarks(pm, m, res)
			drs = dress(m, pm, o.Names)
		}
	}
	g, open := newGridAlong(m, res, slices.Contains(CreatureTemplates, template))
	f, err := newFitter(g, res, o.Landmarks)
	if err != nil {
		return nil, err
	}
	var fit fitted
	// fitErr is why the fit failed, when the figure's pieces may still place its joints.
	var fitErr error
	// held is each vertex held by the left (1) or right (2) hand, nil when they hold nothing; cut is what of the solid they hold.
	var held []int8
	var cut []bool
	var neck *neckCut
	// bare is the body's solid when it was fitted without what it wears.
	var bare *bareFit
	all := g
	switch template {
	case TemplateQuadruped:
		q := &quadFitter{fitter: f}
		if err := q.fit(); err != nil {
			return nil, err
		}
		fit = fitted{lm: q.lm, warnings: q.warnings, regions: q.regions(), height: q.height()}
		if q.wings {
			bones, names = slices.Concat(bones, QuadrupedWingBones), slices.Concat(names, QuadrupedWingLandmarkNames)
		}
	case TemplateBird, TemplateSerpent, TemplateHexapod, TemplateSpider:
		c := &creatureFitter{fitter: f}
		var err error
		switch template {
		case TemplateBird:
			err = c.fitBird()
		case TemplateSerpent:
			err = c.fitSerpent(segments)
		case TemplateHexapod:
			err = c.fitLegged(6)
		default:
			err = c.fitLegged(8)
		}
		if err != nil {
			return nil, err
		}
		fit = fitted{lm: c.lm, warnings: c.warnings, regions: c.regions(), height: c.span(), owners: c.owners}
	default:
		armTop := [2]int{}
		f, armTop, err = fitApart(f, o.Landmarks)
		body := m
		if drs != nil {
			// Without what is worn over it the body shows its joints better.
			if bf := drs.fitBare(m, res, o.Landmarks); bf != nil && (err != nil || drs.clearer(bf.fitter, f, o.Landmarks)) {
				f, armTop, body, err, bare = bf.fitter, bf.top, bf.mesh, nil, bf
				g = f.g
				f.tall = drs.height
			}
		}
		if err != nil {
			if fromPieces == nil {
				return nil, err
			}
			fitErr = err
			// The cross-sections do not show this figure's limbs, but its pieces do.
			fit = fitted{lm: f.lm, regions: make([]int8, len(g.solid)), height: f.height()}
			break
		}
		if held, cut = f.props(body); held != nil {
			// Fit again without what the hands hold, which drew the arms' paths, and so the hands, out along it.
			for v, c := range cut {
				if c {
					g.solid[v] = false
				}
			}
			if f, err = newFitter(g, res, o.Landmarks); err != nil {
				return nil, err
			}
			f.armTop = armTop
			if err := f.fit(); err != nil {
				return nil, err
			}
		}
		f.mirrorArm()
		neck = f.neck
		regions := f.regions()
		fit = fitted{lm: f.lm, warnings: f.warnings, regions: regions, height: f.height(), clothing: f.clothing(regions, m, o), armpit: math.Min(f.lm["armpit.L"].Pos[1], f.lm["armpit.R"].Pos[1]), flanks: [2]func([3]float64) bool{f.flank(0), f.flank(1)}}
		if bare != nil && drs.hides(bare.out) {
			// The skirt or the hair hangs on what the bare body shows none of.
			if w := f.dress(all); w != nil {
				rs := w.regions()
				if c := w.clothing(rs, m, o); c != nil {
					fit.clothing, fit.dressed, fit.dressedRegions = c, all, rs
				}
			}
		}
	}
	out := &Result{VoxelSize: g.h, Open: open, Warnings: unguessed(fit.warnings, o.Landmarks)}
	for _, s := range g.solid {
		if s {
			out.SolidVoxels++
		}
	}
	index := map[string]int{}
	owners := make([]int8, len(bones))
	for i, hb := range bones {
		index[hb.Name] = i
		owners[i] = hb.region
		if r, ok := fit.owners[hb.Name]; ok {
			owners[i] = r
		}
	}
	// skeleton places the bones at the landmarks as they are now.
	skeleton := func() ([]Bone, error) {
		var out []Bone
		for _, hb := range bones {
			b := Bone{Name: hb.Name, Parent: -1, Head: fit.lm[hb.Head].Pos, Tail: fit.lm[hb.Tail].Pos}
			if hb.Parent != "" {
				b.Parent = index[hb.Parent]
			}
			if length(sub(b.Tail, b.Head)) < 1e-6 {
				return nil, fmt.Errorf("autorig: bone %s has its tail at its head (landmarks %s and %s coincide); move one with a landmark override", hb.Name, hb.Head, hb.Tail)
			}
			out = append(out, b)
		}
		return out, nil
	}
	var fig *jointed
	if fromPieces != nil {
		// Where the pieces show a whole jointed figure, its joints are theirs.
		saw := maps.Clone(fit.lm)
		for name, p := range fromPieces {
			if at, ok := o.Landmarks[name]; ok {
				fit.lm[name] = Landmark{Name: name, Pos: at, Source: Override}
			} else {
				fit.lm[name] = Landmark{Name: name, Pos: p, Source: Detected}
			}
		}
		sk, err := skeleton()
		if err == nil && (matchPieces(pm, sk).cut || rigid == RigidOn) {
			out.Warnings = slices.DeleteFunc(out.Warnings, func(w Warning) bool { return w.Kind == Estimated })
			held = nil
		} else {
			fit.lm = saw
			if fitErr != nil {
				return nil, fitErr
			}
		}
	}
	if out.Bones, err = skeleton(); err != nil {
		return nil, err
	}
	if pm != nil && rigid != RigidOff && len(pm.pieces) > 1 && (pm.parted() || rigid == RigidOn) {
		if fig = matchPieces(pm, out.Bones); fig.cut || rigid == RigidOn {
			// The balls at a jointed figure's joints say where those are better than the fit does.
			moved := false
			for b, at := range fig.snap() {
				if name := bones[b].Head; o.Landmarks[name] != at && fit.lm[name].Source != Override {
					fit.lm[name] = Landmark{Name: name, Pos: at, Source: Detected}
					moved = true
				}
			}
			if moved {
				if out.Bones, err = skeleton(); err != nil {
					return nil, err
				}
				linked := fig.linked
				fig = matchPieces(pm, out.Bones)
				fig.linked = linked
			}
			out.Jointed = true
		} else {
			fig = nil
		}
	}
	if fig != nil {
		drs = nil
	}
	var spare []int
	if drs != nil {
		spare = pm.claim()
		drs.match(out.Bones)
		shown := drs.refine(fit.lm, o.Landmarks)
		if out.Bones, err = skeleton(); err != nil {
			return nil, err
		}
		// What the solids show is no guess any more.
		out.Warnings = unguessed(out.Warnings, shown)
	}
	for _, name := range names {
		out.Landmarks = append(out.Landmarks, fit.lm[name])
	}
	if o.LandmarksOnly {
		return &bound{Result: *out}, nil
	}
	var pinned []int
	if drs != nil {
		drs.match(out.Bones)
		carried := drs.carried(out.Bones)
		for i, b := range carried {
			if b < 0 {
				continue
			}
			if held == nil {
				held = make([]int8, len(m.Positions))
			}
			for _, v := range pm.pieces[i].Vertices {
				held[v] = 1
				if b == index["RightHand"] {
					held[v] = 2
				}
			}
		}
		drs.clothed = fit.clothing != nil && !o.AutoSkirt
		drs.assign(carried)
	}
	if held != nil {
		pinned = make([]int, len(m.Positions))
		for v, s := range held {
			pinned[v] = -1
			if s > 0 {
				pinned[v] = index[[2]string{"LeftHand", "RightHand"}[s-1]]
			}
		}
	}
	if fig != nil {
		out.Influences = make([]Influence, len(m.Positions))
		for v := range out.Influences {
			out.Influences[v].Weights[0] = 1
		}
	} else {
		skip := pinned
		if drs != nil {
			// What rides on another solid, or hangs clear of the body, does not take its weights from the bones through it.
			skip = make([]int, len(m.Positions))
			for v, on := range drs.blended(fit.dressed == nil) {
				if skip[v] = -1; !on || fit.dressed != nil && bare.out[pm.of[v]] || pinned != nil && pinned[v] >= 0 {
					skip[v] = 0
				}
			}
		}
		falloff := falloffShare
		if template == TemplateQuadruped {
			falloff = quadFalloffShare
		}
		out.Influences, out.FallbackVertices = bindWeights(g, m, out.Bones, fit.regions, owners, fit.height, fit.armpit, falloff, skip)
		if drs != nil {
			for v, b := range skip {
				if b >= 0 {
					out.Influences[v].Weights[0] = 1
				}
			}
			if fit.dressed != nil {
				// What the body was fitted without, a coat or a robe with sleeves, is bound in the figure with all it wears.
				loose := make([]int, len(m.Positions))
				for v, on := range drs.blended(true) {
					if loose[v] = 0; on && skip[v] >= 0 && (pinned == nil || pinned[v] < 0) {
						loose[v] = -1
					}
				}
				infl, _ := bindWeights(fit.dressed, m, out.Bones, fit.dressedRegions, owners, fit.height, fit.armpit, falloff, loose)
				for v, b := range loose {
					if b < 0 {
						out.Influences[v] = infl[v]
					}
				}
			}
		}
	}
	if template == TemplateHumanoid && fig == nil {
		smoothShoulders(g, m, out.Bones, out.Influences)
		rigidFeet(g, m, out.Bones, out.Influences)
		if neck != nil {
			headShare(g, m, out.Bones, fit.regions, neck, out.Influences)
		}
	}
	if fig != nil {
		fig.bind()
		fig.weigh(out.Influences, func(v int32) bool { return pinned != nil && pinned[v] >= 0 })
	}
	var solid func(v int) bool
	if fig != nil {
		// A piece on one bone stays solid, whatever lies close to it.
		solid = func(v int) bool { return pm.of[v] >= 0 && len(pm.pieces[pm.of[v]].Bones) == 1 }
	}
	out.PartedVertices = partLimbs(pm, fit.height, out.Bones, out.Influences, solid)
	if c := fit.clothing; c != nil && (fig == nil || len(o.Chains) > 0) {
		chainBones, chains := c.chainBones(out.Bones)
		base := len(out.Bones)
		out.Bones = append(out.Bones, chainBones...)
		out.Chains = chains
		on := g
		if fit.dressed != nil {
			on = fit.dressed
		}
		c.apply(on, on.solid, m, out.Bones, base, out.Influences)
	}
	if drs != nil {
		drs.restrict(out.Bones, out.Influences)
	}
	var below []bool
	if template == TemplateHumanoid && fig == nil {
		below = freeFlanks(m, out.Bones, out.Influences, [2][3]float64{fit.lm["armpit.L"].Pos, fit.lm["armpit.R"].Pos}, fit.flanks, fit.height)
	}
	if fig == nil {
		soft := template == TemplateQuadruped && drs == nil && pinned == nil
		var s skin
		if soft {
			s = skinOf(m)
			keepTrunk(m, s, out.Bones, out.Influences, fit.height)
		}
		settle(m, out.Bones, pinned, out.Influences, below, drs)
		if soft {
			keepTrunk(m, s, out.Bones, out.Influences, fit.height)
			evenBends(m, s, out.Bones, out.Influences, fit.height)
			// On a coarse mesh the evening may have stretched a triangle again.
			settle(m, out.Bones, pinned, out.Influences, below, drs)
		}
		if _, wings := index["LeftWingUpper"]; wings {
			if template == TemplateBird {
				toes(m, out.Bones, out.Influences)
			}
			if feathers := pm.vanes(m); feathers != nil {
				var wings [2][]*Piece
				if template == TemplateBird {
					wings = [2][]*Piece{pm.onWing(m, "Left", out.Bones, out.Influences), pm.onWing(m, "Right", out.Bones, out.Influences)}
				}
				stiffen(feathers, out.Bones, out.Influences)
				out.Bones = quills(m, wings, out.Bones, out.Influences)
			}
		}
	}
	if drs == nil && fig == nil && f.stubs != nil {
		f.stubs.bind(m, out.Bones, pinned, out.Influences)
	}
	if drs != nil {
		drs.restrict(out.Bones, out.Influences)
		drs.flexBoots(out.Influences)
		drs.tuck(out.Influences)
		drs.ride(out.Bones, out.Influences)
		drs.clad(out.Influences)
		drs.underPlates(out.Influences)
		if f.stubs != nil {
			f.stubs.bind(m, out.Bones, pinned, out.Influences)
		}
		drs.report(out.Influences)
		for _, v := range spare {
			pm.of[v] = -1
		}
		pm.carryLoose(out.Influences)
	}
	b := &bound{Result: *out, Pinned: pinned, Solids: fig != nil || drs != nil, Carry: fig != nil, pm: pm}
	if drs != nil {
		b.cuff(drs.atWrist(out.Bones))
	}
	return b, nil
}

// bindPieces gives the pieces the bindings name wholly to their bones.
func bindPieces(pm *pieceMesh, bind []Binding, index map[string]int, infl []Influence) error {
	for _, bd := range bind {
		b, ok := index[bd.Bone]
		if !ok {
			return fmt.Errorf("autorig: no bone %q to bind a piece to", bd.Bone)
		}
		if bd.Piece >= len(pm.pieces) {
			return fmt.Errorf("autorig: no piece %d to bind to %s: the mesh has %d", bd.Piece+1, bd.Bone, len(pm.pieces))
		}
		found := false
		for i := range pm.pieces {
			p := &pm.pieces[i]
			if bd.Piece >= 0 && i != bd.Piece {
				continue
			}
			if bd.Piece < 0 {
				in := 0
				for _, v := range p.Vertices {
					if int(v) >= bd.From && int(v) < bd.To {
						in++
					}
				}
				if 2*in <= len(p.Vertices) {
					continue
				}
			}
			found = true
			p.Bones = []int{b}
			for _, v := range p.Vertices {
				infl[v] = Influence{Joints: [4]uint16{uint16(b)}, Weights: [4]float32{1}}
			}
		}
		if !found {
			return fmt.Errorf("autorig: no piece of the mesh to bind to %s", bd.Bone)
		}
	}
	return nil
}

// fitApart fits f, and where that leaves an arm guessed or finds none, tries again with the arms cut loose from what they hang against (see separateArms) and keeps the better of the two, with the topmost layer of each arm it cut loose.
func fitApart(f *fitter, over map[string][3]float64) (*fitter, [2]int, error) {
	guesses := func(f *fitter) int {
		n := 0
		for _, w := range unguessed(f.warnings, over) {
			for _, l := range w.Landmarks {
				if name, _, ok := strings.Cut(l, "."); ok && slices.Contains([]string{"shoulder", "elbow", "wrist", "handTip"}, name) {
					n++
				}
			}
		}
		return n
	}
	err := f.fit()
	if err == nil && guesses(f) == 0 {
		return f, [2]int{}, nil
	}
	g := f.g
	whole := slices.Clone(g.solid)
	apart, err2 := newFitter(g, f.res, over)
	if err2 != nil {
		return f, [2]int{}, err
	}
	tops, cut := apart.separateArms()
	if cut {
		if apart, err2 = newFitter(g, f.res, over); err2 != nil {
			copy(g.solid, whole)
			return f, [2]int{}, err
		}
	}
	apart.armTop = tops
	if tops != [2]int{} && apart.fit() == nil && (err != nil || guesses(apart) < guesses(f)) {
		return apart, tops, nil
	}
	copy(g.solid, whole)
	return f, [2]int{}, err
}

// unguessed drops from warnings the landmarks placed by hand, and a warning about guessed landmarks once none is left: what the caller set is no guess.
func unguessed(warnings []Warning, over map[string][3]float64) []Warning {
	var out []Warning
	for _, w := range warnings {
		if w.Kind == Estimated && len(w.Landmarks) > 0 {
			w.Landmarks = slices.DeleteFunc(slices.Clone(w.Landmarks), func(n string) bool { _, ok := over[n]; return ok })
			if len(w.Landmarks) == 0 {
				continue
			}
		}
		out = append(out, w)
	}
	return out
}

// ankleBand and ankleSkin are how far below and above the ankle, as shares of its height over the soles, rigidFeet hands a leg's skin from the foot to the shin. The skin above gives more, as a shoe's upper or a heel does not bend, and a band as short above as below tears when the foot rolls over its toes.
const (
	ankleBand = 0.2
	ankleSkin = 0.6
)

// rigidFeet shares each leg's skin between its shin and its foot by height alone: below the ankle less ankleBand of its height, the foot takes all of it, above the ankle plus ankleSkin of it, the shin, and between the two the shin's share rises smoothly. The geodesic binding splits a heel or a boot's back, as near the shin's end as the foot's start, between the two, so a planted foot bending at the ankle drags its heel down into the ground and bends the boot like a sausage; a shoe or boot is rigid, and turns only at the ankle.
func rigidFeet(g *grid, m Mesh, bones []Bone, infl []Influence) {
	index := map[string]uint16{}
	for i, b := range bones {
		index[b.Name] = uint16(i)
	}
	ground := math.Inf(1)
	for _, p := range m.Positions {
		ground = math.Min(ground, p[1])
	}
	for _, side := range []string{"Left", "Right"} {
		shin, ok1 := index[side+"LowerLeg"]
		foot, ok2 := index[side+"Foot"]
		if !ok1 || !ok2 {
			continue
		}
		ankle := bones[foot].Head[1]
		below, above := math.Max(ankleBand*(ankle-ground), g.h), math.Max(ankleSkin*(ankle-ground), g.h)
		for v, in := range infl {
			var both float64
			for k := range 4 {
				if j := in.Joints[k]; in.Weights[k] > 0 && (j == shin || j == foot) {
					both += float64(in.Weights[k])
				}
			}
			if both == 0 {
				continue
			}
			s := smoothstep(ankle-below, ankle+above, m.Positions[v][1])
			w := weights{}
			w.addInfluence(in, 1)
			w[shin], w[foot] = both*s, both*(1-s)
			infl[v] = w.influence()
		}
	}
}

// shoulderReach is how far, in voxels, smoothShoulders blends a shoulder's vertices with those near them.
const shoulderReach = 3

// smoothShoulders blends the weights of every vertex on a clavicle with those of the other such vertices near it, joined to it or not. A puffed sleeve or a jacket over the shoulder is several layers of cloth whose vertices the voxel binding splits between the chest, the clavicle and the upper arm along steps of the voxel grid, and one layer can fall to a bone its neighbour a millimetre away does not: when the arm lifts, as kiln vrm's T-pose does, those layers pull apart, tearing holes in the sleeve.
func smoothShoulders(g *grid, m Mesh, bones []Bone, infl []Influence) {
	arm := map[uint16]bool{}
	for i, b := range bones {
		switch b.Name {
		case "LeftShoulder", "RightShoulder":
			arm[uint16(i)] = true
		}
	}
	set := make([]bool, len(infl))
	any := false
	for v, in := range infl {
		for k := range 4 {
			if in.Weights[k] > 0 && arm[in.Joints[k]] {
				set[v], any = true, true
			}
		}
	}
	if any {
		spatialSmooth(m, infl, set, shoulderReach*g.h, 3)
	}
}
