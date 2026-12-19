package scenelod

import (
	"reflect"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// SkinFormat describes the *.skin.yaml file, reflected from the Go types ParseSkinMeshSpec decodes, for kiln spec skin.
func SkinFormat() (*formspec.Format, error) {
	names := map[string]string{"SkinMeshSpec": "File", "SkinNode": "Node"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[SkinMeshSpec](), formspec.StructOptions{
		Name: func(n string) string {
			if m, ok := names[n]; ok {
				return m
			}
			return n
		},
		Types: map[reflect.Type]*formspec.Type{
			reflect.TypeFor[SkinRadius](): formspec.AnyOf(formspec.Num(), formspec.List(formspec.Num()).Labeled("[rx,ry]")),
		},
		Notes: map[string]formspec.Note{
			"SkinMeshSpec.name":       {Doc: "mesh name; default the file's stem"},
			"SkinMeshSpec.nodes":      {Required: true},
			"SkinMeshSpec.edges":      {Doc: "[id, id] pairs joined by a tube that blends between their radii"},
			"SkinMeshSpec.resolution": {Default: strconv.Itoa(DefaultSkinMeshResolution), Doc: "voxels along the longest axis, " + strconv.Itoa(scenesculpt.SculptMinResolution) + ".." + strconv.Itoa(scenesculpt.SculptMaxResolution)},
			"SkinMeshSpec.blend":      {Default: strconv.FormatFloat(DefaultSkinMeshBlend, 'g', -1, 64), Doc: "smooth-union width relative to the edge radius; 0 is a sharp union"},
			"SkinMeshSpec.smooth":     {Doc: "Taubin smoothing passes"},
			"SkinMeshSpec.subdivide":  {Doc: "Loop subdivision levels, 0.." + strconv.Itoa(MaxSkinMeshSubdivide)},
			"SkinMeshSpec.color":      {Default: "'" + DefaultSkinMeshColor + "'", Doc: "base colour"},
			"SkinMeshSpec.roughness":  {Default: strconv.FormatFloat(DefaultSkinMeshRoughness, 'g', -1, 64), Doc: "0..1"},
			"SkinMeshSpec.metallic":   {Doc: "0..1"},
			"SkinMeshSpec.rig":        {Doc: "add an armature, one joint per node in a tree from root, and bind skin weights"},
			"SkinMeshSpec.root":       {Doc: "rig root node id; default the node marked root, else one named root, else the first"},
			"SkinNode.id":             {Required: true, Doc: "unique; with rig, the joint name"},
			"SkinNode.pos":            {Required: true, Unit: "m"},
			"SkinNode.radius":         {Default: strconv.FormatFloat(DefaultSkinMeshRadius, 'g', -1, 64), Unit: "m", Doc: "cross-section radius, or [rx, ry] for an ellipse"},
			"SkinNode.root":           {Doc: "rig root"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "skin",
		Title: "kiln skin: *.skin.yaml, Blender Skin modifier-style graphs of nodes and edges swept into one watertight organic mesh; build with kiln skinmesh <file> -o out.glb",
		Notes: []string{
			"Types: s string, b bool, i integer, n number. ! required, =default. Metres.",
			"Command-line flags of kiln skinmesh override the file's keys.",
		},
		Root:    root,
		Example: skinExample,
	}, nil
}

const skinExample = `name: arm
nodes:
  - {id: shoulder, pos: [0, 1.4, 0], radius: 0.09, root: true}
  - {id: elbow, pos: [0.3, 1.2, 0], radius: 0.06}
  - {id: hand, pos: [0.55, 1.15, 0.05], radius: [0.05, 0.03]}
edges:
  - [shoulder, elbow]
  - [elbow, hand]
resolution: 40
rig: true
`

// PoseFormat describes the *.pose.yaml file, reflected from the Go types UnmarshalPoseYAML decodes, for kiln spec pose.
func PoseFormat() (*formspec.Format, error) {
	names := map[string]string{"PoseAsset": "File", "BonePose": "Bone"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[PoseAsset](), formspec.StructOptions{
		Name: func(n string) string {
			if m, ok := names[n]; ok {
				return m
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"PoseAsset.version":    {Default: strconv.Itoa(PoseAssetVersion)},
			"PoseAsset.name":       {Doc: "pose name"},
			"PoseAsset.source":     {Doc: "model the pose was saved from; not read"},
			"PoseAsset.clip":       {Doc: "clip the pose was sampled from; not read"},
			"PoseAsset.time":       {Unit: "s", Doc: "time in clip; not read"},
			"PoseAsset.bones":      {Required: true, Doc: "by bone node name, at least one; bones left out keep their rest"},
			"BonePose.translation": {Unit: "m", Doc: "local, from the parent bone"},
			"BonePose.rotation":    {Unit: "deg", Doc: "local Euler XYZ; read only without quaternion"},
			"BonePose.quaternion":  {Doc: "local [x, y, z, w], used over rotation when given"},
			"BonePose.scale":       {Doc: "local"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "pose",
		Title: "kiln pose: *.pose.yaml, pose library entries of per-bone local transforms; save with kiln pose save <rig.glb>, apply with kiln pose apply <rig.glb> -pose <file>",
		Notes: []string{
			"Types: s string, b bool, i integer, n number, {name:t} mapping. ! required, =default. Metres, degrees.",
			"A key left out of a bone keeps that part of its rest transform. kiln grip writes hand poses in this format.",
		},
		Root:    root,
		Example: poseExample,
	}, nil
}

const poseExample = `version: 1
name: wave
bones:
  RightArm:
    rotation: [0, 0, -75]
  RightForeArm:
    rotation: [0, -40, 0]
  RightHand:
    quaternion: [0, 0, 0.258819, 0.965926]
`
