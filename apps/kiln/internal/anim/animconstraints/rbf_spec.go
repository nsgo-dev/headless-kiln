package animconstraints

import (
	"reflect"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// RBFFormat describes the kiln driver -rbf file, reflected from the Go types ParseRBFYAML decodes, for kiln spec rbf.
func RBFFormat() (*formspec.Format, error) {
	names := map[string]string{"RBFFile": "File", "RBFDriver": "Driver", "RBFPose": "Pose"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[RBFFile](), formspec.StructOptions{
		Name: func(n string) string {
			if m, ok := names[n]; ok {
				return m
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"RBFFile.rbf":              {Required: true, Doc: "at least one"},
			"RBFDriver.name":           {Required: true, Doc: "unique, no spaces or slashes; names the poses clip and the Unreal pose asset"},
			"RBFDriver.sources":        {Required: true, Doc: "joints whose rotations from rest make up a pose"},
			"RBFDriver.distance":       {Default: RBFDistanceQuaternion, Enum: RBFDistances, Doc: "angle between rotations, between their twist axes, or between their twists"},
			"RBFDriver.twistAxis":      {Default: "auto", Enum: []string{"auto", "x", "y", "z"}, Doc: "local axis swing and twist measure about; auto is the one nearest the first child"},
			"RBFDriver.radius":         {Unit: "deg", Doc: "Gaussian kernel width; 0 is the mean distance between the poses"},
			"RBFDriver.normalize":      {Doc: "scale pose weights down to sum to 1 wherever they sum above 1"},
			"RBFDriver.regularization": {Default: strconv.FormatFloat(rbfDefaultRegularization, 'g', -1, 64), Doc: "added to the kernel matrix's diagonal"},
			"RBFDriver.outputs":        {Required: true, Doc: "<node>/<channel> of kiln driver: morph:<target>, loc_x..loc_z, rot_x..rot_z (Euler radians) or scale_x..scale_z, added to the animated value"},
			"RBFDriver.poses":          {Required: true, Doc: "targets; a rest pose with zero values is added unless one sits at rest"},
			"RBFPose.name":             {Default: "pose<index>", Doc: "unique"},
			"RBFPose.clip":             {Doc: "clip the sources' rotations are read from"},
			"RBFPose.time":             {Unit: "s", Doc: "in clip"},
			"RBFPose.rotations":        {Unit: "deg", Doc: "Euler XYZ from rest by source, over clip's; sources left out stay at rest"},
			"RBFPose.quaternions":      {Doc: "[x, y, z, w] from rest by source, not with its rotation"},
			"RBFPose.values":           {Required: true, Doc: "one per output"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "rbf",
		Title: "kiln rbf: *.rbf.yaml, radial basis function pose drivers blending correctives between target poses; bake with kiln driver <rig.glb> -rbf <file> -o out.glb",
		Notes: []string{
			"Types: s string, b bool, n number, vN N numbers, [t] list, {name:t} mapping. ! required, =default.",
		},
		Root:    root,
		BareKey: "rbf",
		Example: rbfExample,
	}, nil
}

const rbfExample = `rbf:
  - name: shoulder_l
    sources: [upper_arm_l]
    distance: swing
    radius: 50
    outputs: [Body/morph:shoulder_up, shoulder_helper_l/loc_y]
    poses:
      - {name: up, rotations: {upper_arm_l: [0, 0, 90]}, values: [1, 0.02]}
      - {name: forward, clip: reach, time: 1, values: [0, 0]}
`
