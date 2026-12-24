package decalset

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Group tags the objects kiln decals adds to a scene, which a rerun replaces.
const Group = "kiln-decals"

// RootID is the empty object kiln decals parents its decals under.
const RootID = "kiln_decals"

// NewScene is a 3D scene drawing the level model at model, a project-relative path, for ApplyNSGo to add to.
func NewScene(name, model string) *sceneformat.SceneDoc {
	return &sceneformat.SceneDoc{Version: 4, Name: name, Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{{ID: "level", Model: model}}}}}
}

// Prune removes the objects an earlier run added, with their children.
func Prune(doc *sceneformat.SceneDoc) {
	for li := range doc.Layers {
		doc.Layers[li].Objects = prune(doc.Layers[li].Objects)
	}
}

func prune(objs []sceneformat.ObjectDoc) []sceneformat.ObjectDoc {
	out := objs[:0]
	for _, o := range objs {
		if hasGroup(&o, Group) {
			continue
		}
		o.Children = prune(o.Children)
		out = append(out, o)
	}
	return out
}

func hasGroup(o *sceneformat.ObjectDoc, g string) bool {
	for _, x := range o.Groups {
		if x == g {
			return true
		}
	}
	return false
}

// ApplyNSGo adds the plan's decals to doc's first layer under an empty RootID object, each a decal object whose box is centred on its surface point with its +Z along the surface normal, so it projects along -Z into the surface. textures is the project-relative directory holding "<texture>.png" and, for the kinds that have one, "<texture>_normal.png".
func ApplyNSGo(doc *sceneformat.SceneDoc, res *Result, textures string) error {
	if len(doc.Layers) == 0 {
		doc.Layers = append(doc.Layers, sceneformat.LayerDoc{Name: "world"})
	}
	taken := map[string]bool{}
	for li := range doc.Layers {
		sceneformat.WalkObjects(doc.Layers[li].Objects, func(o, _ *sceneformat.ObjectDoc) bool {
			taken[o.ID] = true
			return true
		})
	}
	root := sceneformat.ObjectDoc{ID: RootID, Groups: []string{Group}}
	if taken[root.ID] {
		return fmt.Errorf("decals: the scene already has an object %q", root.ID)
	}
	for _, d := range res.Decals {
		if taken[d.ID] {
			return fmt.Errorf("decals: the scene already has an object %q", d.ID)
		}
		rx, ry, rz := Euler(d.Right, d.Up, d.Normal)
		doc32 := &sceneformat.DecalDoc{Texture: textures + "/" + d.Texture + ".png", Size: [3]float32{float32(d.Size[0]), float32(d.Size[1]), float32(d.Size[2])}, Layers: res.Layers, AngleFade: &[2]float32{float32(AngleFade[0]), float32(AngleFade[1])}}
		if HasNormal(d.Texture) {
			doc32.Normal = textures + "/" + d.Texture + "_normal.png"
		}
		root.Children = append(root.Children, sceneformat.ObjectDoc{ID: d.ID, Groups: []string{Group, "decal-" + d.Rule},
			X: float32(d.Position[0]), Y: float32(d.Position[1]), PosZ: float32(d.Position[2]), RotX: float32(rx), RotY: float32(ry), RotZ: float32(rz), Decal: doc32})
	}
	doc.Layers[0].Objects = append(doc.Layers[0].Objects, root)
	return nil
}

// Euler returns the rotations about X, Y and Z, applied in that order about fixed axes (Rz * Ry * Rx, as a scene object's rotX, rotY and rotZ), that turn the X, Y and Z axes onto the orthonormal right-handed x, y and z.
func Euler(x, y, z [3]float64) (float64, float64, float64) {
	// The matrix's columns are x, y and z; row 2, column 0 is -sin(ry).
	sy := -x[2]
	if math.Abs(sy) < 1-1e-9 {
		return math.Atan2(y[2], z[2]), math.Asin(sy), math.Atan2(x[1], x[0])
	}
	// Gimbal lock: rx and rz turn about the same axis, so rx takes none of it.
	return 0, math.Copysign(math.Pi/2, sy), math.Atan2(-y[0], y[1])
}
