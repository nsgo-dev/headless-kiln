// Package bedrock writes Minecraft Bedrock entity models as the public Bedrock schemas describe them: `minecraft:geometry` (format 1.12.0, or 1.16.0 with poly meshes) of bones, cubes with per-face or box UVs and poly meshes, the texture atlas their UVs address, `*.animation.json` clips of bone rotation, position and scale keyframes, and Blockbench's `.bbmodel` of the same model.
//
// It takes a Model in glTF's frame (Y up, metres, front at +Z) and writes Bedrock's: 16 units a metre, turned half a turn about Y so that the model's front is the entity's front, north, and X mirrored as Bedrock's files are (see turn). Within a bone, a closed axis-aligned box becomes one cube, and every other surface either a poly mesh or cubes merged greedily from its voxels.
package bedrock

import (
	"errors"
	"fmt"
	"image"
	"math"
)

// UnitsPerMetre is Bedrock's model scale: a block is a metre and 16 units.
const UnitsPerMetre = 16

// Vec3 is a point or direction; Quat a rotation as x, y, z, w.
type (
	Vec3 = [3]float64
	Quat = [4]float64
)

// Model is a source model in glTF's frame: bones listed parents first, their surfaces, and clips sampled at their keys.
type Model struct {
	Bones    []Bone
	Textures []*image.NRGBA
	Clips    []Clip
}

// Bone is a node of the source hierarchy: its rest world origin and rotation, and the triangles that move with it, in its frame (rest rotation removed, scale kept), in metres.
type Bone struct {
	Name   string
	Parent int
	Origin Vec3
	Rot    Quat
	Tris   []Tri
}

// Tri is a triangle with its corners' linear base colour (material times vertex colour) and texture coordinates into Model.Textures[Tex], or no texture when Tex is negative.
type Tri struct {
	P     [3]Vec3
	Color [3][4]float64
	UV    [3][2]float64
	Tex   int
}

// Clip is an animation sampled at Times seconds: Poses[k][b] is bone b at Times[k].
type Clip struct {
	Name  string
	Times []float64
	Poses [][]Pose
}

// Pose is a bone's world origin and rotation, and its local scale over its rest scale.
type Pose struct {
	Origin Vec3
	Rot    Quat
	Scale  Vec3
}

// Packer places sprites on one atlas and returns it with each sprite's top-left corner.
type Packer func(sprites []*image.NRGBA) (*image.NRGBA, []image.Point, error)

// Options configures Export.
type Options struct {
	// Identifier is the geometry's identifier, geometry.<name>.
	Identifier string
	// CubeSize is the edge in Bedrock units of the voxels a surface that is not a box is approximated with.
	CubeSize float64
	// PolyMesh writes surfaces that are not boxes as poly meshes instead of voxel cubes.
	PolyMesh bool
	// BoxUV lays cubes out in Bedrock's box UV (the skin layout) instead of per-face UVs.
	BoxUV bool
	Pack  Packer
}

// Report is what Export wrote.
type Report struct {
	Identifier string       `json:"identifier"`
	Bones      int          `json:"bones"`
	Cubes      int          `json:"cubes"`
	BoxCubes   int          `json:"boxCubes"`
	VoxelCubes int          `json:"voxelCubes"`
	Inflated   int          `json:"inflated,omitempty"`
	PolyMeshes int          `json:"polyMeshes,omitempty"`
	Polys      int          `json:"polys,omitempty"`
	BoxUV      bool         `json:"boxUV,omitempty"`
	Texture    [2]int       `json:"texture"`
	Clips      []ClipReport `json:"clips,omitempty"`
}

// ClipReport is one written animation.
type ClipReport struct {
	Name   string  `json:"name"`
	Length float64 `json:"length"`
	Loop   bool    `json:"loop"`
	Bones  int     `json:"bones"`
	Keys   int     `json:"keys"`
}

// Result holds Export's files: the geometry, its texture and, when the model has clips, its animations.
type Result struct {
	Geometry  []byte
	Texture   *image.NRGBA
	Animation []byte
	Report    Report
	geo       *geo
}

// ErrEmpty is returned for a model without triangles.
var ErrEmpty = errors.New("bedrock: the model has no triangles")

// Export converts m to Bedrock's geometry, texture atlas and animations.
func Export(m *Model, o Options) (*Result, error) {
	if !(o.CubeSize > 0) || math.IsInf(o.CubeSize, 0) {
		return nil, fmt.Errorf("bedrock: cube size must be positive, got %v", o.CubeSize)
	}
	if o.Pack == nil {
		return nil, errors.New("bedrock: no atlas packer")
	}
	for i, b := range m.Bones {
		if b.Parent >= i {
			return nil, fmt.Errorf("bedrock: bone %q is listed before its parent", b.Name)
		}
	}
	g, err := build(m, o)
	if err != nil {
		return nil, err
	}
	if err := g.texture(m, o); err != nil {
		return nil, err
	}
	r := &Result{Texture: g.atlas, geo: g}
	r.Geometry = g.encodeGeometry()
	r.Report = g.report
	g.clips = g.keys(m)
	if len(g.clips) > 0 {
		r.Animation, r.Report.Clips = g.encodeAnimations(g.clips)
	}
	return r, nil
}
