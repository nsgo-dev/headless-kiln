package sceneautorig

import (
	"errors"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// AutoRigOptions steer AutoRig.
type AutoRigOptions struct {
	// Template is the skeleton to fit, one of autorig.Templates; empty means humanoid.
	Template string
	// Up and Front are the axes the character stands along and faces in the loaded model: +x, -x, +y, -y, +z or -z; empty means +y and +z.
	Up, Front string
	// Resolution is the voxel count along the character's height (a creature template's longest extent); 0 means autorig.DefaultResolution.
	Resolution int
	// Segments is a serpent's spine bone count; 0 means autorig.DefaultSegments.
	Segments int
	// Landmarks place autorig landmarks by name, in the loaded model's frame.
	Landmarks map[string][3]float64
	// OrientBone gives each joint the rest frame boneRestRotation turns along its bone, instead of the world axes.
	OrientBone bool
	// Chains asks a humanoid for secondary chains of the autorig.ChainKinds named.
	Chains []string
	// AutoSkirt adds a humanoid's skirt chains when a skirt, robe or coat hangs over much of its thighs.
	AutoSkirt bool
	// CompactSkirt fits only the four diagonal skirt sectors.
	CompactSkirt bool
	// Fingers gives a humanoid's hands finger bones.
	Fingers bool
	// CompactHair omits the two cheek chains and the extra crown lock.
	CompactHair bool
	// LooseHair fits the skeleton to the body under long loose hair, which follows the head, for hairrig to give it chains.
	LooseHair bool
	// Rigid is autorig's rule for a figure built of separate solid pieces, one of autorig.RigidModes; empty means auto.
	Rigid string
	// Bind gives pieces of the model wholly to one bone each: a piece's number in AutoRigReport.Pieces, or the name of a node or material whose pieces it takes, to the bone.
	Bind map[string]string
	// PartNames are the names of the model's connected solids kiln sculpt or kiln cad left in the file (see ReadPartNames), nil for none.
	PartNames *autorig.PartNames
	// Store, when it is not nil, keeps the fit for later runs that change only Fingers and Bind.
	Store autorig.Store
}

// AutoRigChain is one secondary chain AutoRig added, for a spring track to swing from its root joint to its tip joint. Helper is a skirt chain's root's parent, a joint under Hips at the root's place that no spring turns, which kiln clip keys to make the skirt follow the thighs.
type AutoRigChain struct {
	Kind   string   `json:"kind"`
	Joints []string `json:"joints"`
	Helper string   `json:"helper,omitempty"`
}

// AutoRigBone is one joint AutoRig added, in the output's frame.
type AutoRigBone struct {
	Name   string         `json:"name"`
	Parent string         `json:"parent,omitempty"`
	Head   scenecore2.Vec `json:"head"`
	Tail   scenecore2.Vec `json:"tail"`
	// Vertices counts the vertices the bone weighs above zero.
	Vertices int `json:"vertices"`
	// Color is the bone's "#rrggbb" in a skin weight preview, when one was drawn.
	Color string `json:"color,omitempty"`
}

// AutoRigLandmark is one landmark of the fit, in the output's frame.
type AutoRigLandmark struct {
	Name   string         `json:"name"`
	Pos    scenecore2.Vec `json:"pos"`
	Source string         `json:"source"`
}

// AutoRigProp is a rigid part a hand holds, such as a weapon fused into the mesh, that AutoRig bound wholly to the hand's joint so it moves without bending; Min and Max bound its vertices in the output's frame.
type AutoRigProp struct {
	Bone     string         `json:"bone"`
	Vertices int            `json:"vertices"`
	Min      scenecore2.Vec `json:"min"`
	Max      scenecore2.Vec `json:"max"`
}

// AutoRigPiece is one connected solid of a jointed or a dressed figure, such as a shin, a joint ball or a belt, in the output's frame.
type AutoRigPiece struct {
	// Piece numbers it from 1, as AutoRigOptions.Bind takes it.
	Piece int    `json:"piece"`
	Node  string `json:"node,omitempty"`
	// Name is what the sculpt calls it.
	Name string `json:"name,omitempty"`
	// Bones are the bones it follows: one when it moves rigidly, more when it bends between them, none when it blends as a figure of one piece does.
	Bones    []string       `json:"bones,omitempty"`
	Vertices int            `json:"vertices"`
	Min      scenecore2.Vec `json:"min"`
	Max      scenecore2.Vec `json:"max"`
}

// AutoRigReport says how AutoRig rigged a model.
type AutoRigReport struct {
	// Turned reports that the meshes were turned to stand along +Y facing +Z.
	Turned    bool              `json:"turned,omitempty"`
	Bones     []AutoRigBone     `json:"bones"`
	Landmarks []AutoRigLandmark `json:"landmarks"`
	// VoxelSize is the voxel edge in metres the fit and the weights worked at.
	VoxelSize float64 `json:"voxelSize"`
	// OpenSurface reports that the mesh has a hole its inside leaks through, so the inside was taken as what the surface hides from most directions.
	OpenSurface bool `json:"openSurface,omitempty"`
	Vertices    int  `json:"vertices"`
	// FallbackVertices counts the vertices on parts no bone passes through, weighted by straight-line distance to the bones.
	FallbackVertices int `json:"fallbackVertices,omitempty"`
	MaxInfluences    int `json:"maxInfluences"`
	// Chains are the secondary chains, root first.
	Chains []AutoRigChain `json:"chains,omitempty"`
	// LooseHair says that the hair hangs in locks of its own, which hairrig gives better chains than AutoRig (see AutoRigOptions.LooseHair).
	LooseHair bool `json:"-"`
	// Props are the rigid parts the hands hold.
	Props []AutoRigProp `json:"props,omitempty"`
	// Jointed reports a figure built of separate solid pieces, bound piece by piece; Pieces lists them, and those of a figure dressed in solids of their own.
	Jointed bool           `json:"jointed,omitempty"`
	Pieces  []AutoRigPiece `json:"pieces,omitempty"`
	// Warnings are what the fit guessed or doubted.
	Warnings []autorig.Warning `json:"-"`
	// DroppedLODs names the drawables whose coarser LOD levels were dropped, since a skinned part has none.
	DroppedLODs []string `json:"-"`
}

// ErrAlreadySkinned is the error AutoRig returns for a model that already has a skin.
var ErrAlreadySkinned = errors.New("the model is already skinned")

// rigAxes maps an axis name to its unit vector.
var rigAxes = map[string][3]float64{"+x": {1, 0, 0}, "-x": {-1, 0, 0}, "+y": {0, 1, 0}, "-y": {0, -1, 0}, "+z": {0, 0, 1}, "-z": {0, 0, -1}}

// RigTurn returns the rotation from a model standing along up and facing front to one standing along +Y facing +Z, as the rows (left, up, front); left is up × front, the character's own left.
func RigTurn(up, front string) ([3][3]float64, error) {
	if up == "" {
		up = "+y"
	}
	if front == "" {
		front = "+z"
	}
	u, ok := rigAxes[strings.ToLower(up)]
	if !ok {
		return [3][3]float64{}, fmt.Errorf("up axis %q is not +x, -x, +y, -y, +z or -z", up)
	}
	f, ok := rigAxes[strings.ToLower(front)]
	if !ok {
		return [3][3]float64{}, fmt.Errorf("front axis %q is not +x, -x, +y, -y, +z or -z", front)
	}
	if u[0]*f[0]+u[1]*f[1]+u[2]*f[2] != 0 {
		return [3][3]float64{}, fmt.Errorf("up axis %s and front axis %s are not perpendicular", up, front)
	}
	l := [3]float64{u[1]*f[2] - u[2]*f[1], u[2]*f[0] - u[0]*f[2], u[0]*f[1] - u[1]*f[0]}
	return [3][3]float64{l, u, f}, nil
}

func Turn(r [3][3]float64, p [3]float64) [3]float64 {
	var out [3]float64
	for a := range 3 {
		out[a] = r[a][0]*p[0] + r[a][1]*p[1] + r[a][2]*p[2]
	}
	return out
}

func TurnVec3(r [3][3]float64, v math3d.Vec3) math3d.Vec3 {
	t := Turn(r, [3]float64{float64(v.X), float64(v.Y), float64(v.Z)})
	return math3d.Vec3{X: float32(t[0]), Y: float32(t[1]), Z: float32(t[2])}
}
