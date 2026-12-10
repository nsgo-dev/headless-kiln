// Package autorig fits a humanoid skeleton to a triangle mesh and weights the mesh to it. It voxelises the mesh into a solid, finds landmarks from horizontal cross-sections of the solid and from medial paths through it, and weights each vertex by its geodesic distance through the solid to each bone (geodesic voxel binding), so a bone never pulls on a limb it only lies near across a gap. It imports only the standard library.
package autorig

import (
	"errors"
	"fmt"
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

// Options steer Humanoid.
type Options struct {
	// Resolution is the voxel count along the mesh's height; 0 means DefaultResolution.
	Resolution int
	// Landmarks place landmarks by name (see LandmarkNames) in the canonical frame, over what the fit finds. A crotch or armpit steers the fit of the joints that depend on it; a joint moves only itself.
	Landmarks map[string][3]float64
}

// LandmarkNames are the landmarks Humanoid reports, in report order: the crotch and armpits it measures first, then the joints, .L and .R the character's own left and right.
var LandmarkNames = []string{
	"crotch", "armpit.L", "armpit.R",
	"hips", "spine", "chest", "neck", "head", "headTop",
	"shoulder.L", "elbow.L", "wrist.L", "handTip.L",
	"shoulder.R", "elbow.R", "wrist.R", "handTip.R",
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

// HumanoidBones names the bones Humanoid fits, each with its parent and the landmarks at its head and tail. The names are NSGo Game's anim3d humanoid roles, so anim3d.GuessBoneMap maps every bone to its own role.
var HumanoidBones = []struct {
	Name, Parent, Head, Tail string
	region                   int8
}{
	{"Hips", "", "hips", "spine", regionTorso},
	{"Spine", "Hips", "spine", "chest", regionTorso},
	{"Chest", "Spine", "chest", "neck", regionTorso},
	{"Neck", "Chest", "neck", "head", regionTorso},
	{"Head", "Neck", "head", "headTop", regionTorso},
	{"LeftUpperArm", "Chest", "shoulder.L", "elbow.L", regionArmL},
	{"LeftLowerArm", "LeftUpperArm", "elbow.L", "wrist.L", regionArmL},
	{"LeftHand", "LeftLowerArm", "wrist.L", "handTip.L", regionArmL},
	{"RightUpperArm", "Chest", "shoulder.R", "elbow.R", regionArmR},
	{"RightLowerArm", "RightUpperArm", "elbow.R", "wrist.R", regionArmR},
	{"RightHand", "RightLowerArm", "wrist.R", "handTip.R", regionArmR},
	{"LeftUpperLeg", "Hips", "hip.L", "knee.L", regionLegL},
	{"LeftLowerLeg", "LeftUpperLeg", "knee.L", "ankle.L", regionLegL},
	{"LeftFoot", "LeftLowerLeg", "ankle.L", "toe.L", regionLegL},
	{"RightUpperLeg", "Hips", "hip.R", "knee.R", regionLegR},
	{"RightLowerLeg", "RightUpperLeg", "knee.R", "ankle.R", regionLegR},
	{"RightFoot", "RightLowerLeg", "ankle.R", "toe.R", regionLegR},
}

// The body regions the fit splits the solid into, which a bone's geodesic distance crosses out of at a cost (see regionCost).
const (
	regionNone  int8 = -1 // solid off the body, in parts of their own
	regionTorso int8 = 0  // torso, neck and head
	regionArmL  int8 = 1
	regionArmR  int8 = 2
	regionLegL  int8 = 3
	regionLegR  int8 = 4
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
}

// Humanoid fits HumanoidBones to m and weights every vertex of m to them.
func Humanoid(m Mesh, o Options) (*Result, error) {
	if len(m.Triangles) == 0 || len(m.Positions) == 0 {
		return nil, errors.New("autorig: the mesh has no triangles")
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
	for name := range o.Landmarks {
		if !slices.Contains(LandmarkNames, name) {
			return nil, fmt.Errorf("autorig: unknown landmark %q (want one of %s)", name, strings.Join(LandmarkNames, ", "))
		}
	}
	res := o.Resolution
	if res == 0 {
		res = DefaultResolution
	}
	if res < MinResolution || res > MaxResolution {
		return nil, fmt.Errorf("autorig: resolution %d is outside %d to %d", res, MinResolution, MaxResolution)
	}
	g, open := newGrid(m, res)
	f, err := newFitter(g, res, o.Landmarks)
	if err != nil {
		return nil, err
	}
	if err := f.fit(); err != nil {
		return nil, err
	}
	out := &Result{VoxelSize: g.h, Open: open, Warnings: f.warnings}
	for _, s := range g.solid {
		if s {
			out.SolidVoxels++
		}
	}
	for _, name := range LandmarkNames {
		out.Landmarks = append(out.Landmarks, f.lm[name])
	}
	index := map[string]int{}
	for i, hb := range HumanoidBones {
		b := Bone{Name: hb.Name, Parent: -1, Head: f.lm[hb.Head].Pos, Tail: f.lm[hb.Tail].Pos}
		if hb.Parent != "" {
			b.Parent = index[hb.Parent]
		}
		if length(sub(b.Tail, b.Head)) < 1e-6 {
			return nil, fmt.Errorf("autorig: bone %s has its tail at its head (landmarks %s and %s coincide); move one with a landmark override", hb.Name, hb.Head, hb.Tail)
		}
		index[hb.Name] = i
		out.Bones = append(out.Bones, b)
	}
	owners := make([]int8, len(HumanoidBones))
	for i, hb := range HumanoidBones {
		owners[i] = hb.region
	}
	out.Influences, out.FallbackVertices = bindWeights(g, m, out.Bones, f.regions(), owners, f.height())
	return out, nil
}
