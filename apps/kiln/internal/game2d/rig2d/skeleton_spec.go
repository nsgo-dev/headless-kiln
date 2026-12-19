package rig2d

import (
	"reflect"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// SkeletonFormat describes the kiln rig2d -skeleton file, reflected from the Go types ParseSkeleton decodes, for kiln spec skeleton2d.
func SkeletonFormat() (*formspec.Format, error) {
	names := map[string]string{"Skeleton": "File", "SkeletonBone": "Bone", "SkeletonPart": "Part"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[Skeleton](), formspec.StructOptions{
		Name: func(n string) string { return names[n] },
		Notes: map[string]formspec.Note{
			"Skeleton.bones":      {Required: true, Doc: "at least one"},
			"Skeleton.parts":      {Doc: "by part name: a PNG's file stem, an Aseprite layer or a .psd or .ora sprite's part"},
			"SkeletonBone.name":   {Required: true, Doc: "unique"},
			"SkeletonBone.parent": {Doc: "a bone's name; exactly one bone, the root, has none"},
			"SkeletonBone.head":   {Required: true, Doc: "pixels within " + strconv.Itoa(maxCoord) + "; the root's head is the origin"},
			"SkeletonBone.tail":   {Required: true, Doc: "at least half a pixel from head"},
			"SkeletonPart.bones":  {Doc: "the only bones that may move the part; default all"},
			"SkeletonPart.bone":   {Doc: "its slot's bone; default the one carrying most of its weight"},
			"Skeleton.roles":      {Doc: "by bone name: its role in -clips, " + strings.Join(BoneRoles, ", ") + "; default inferred from the bone names and hierarchy"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "skeleton2d",
		Title: "kiln skeleton2d: *.skeleton.yaml, the bones of a 2D mesh rig and the bones each part may follow; rig with kiln rig2d -in <sprite> -skeleton <file> -o <dir>, which writes one to edit when it guesses a skeleton",
		Notes: []string{
			"Types: s string, v2 [x, y], [t] list, {name:t} mapping. ! required. Canvas pixels from the top left, y down.",
		},
		Root:    root,
		Example: skeletonExample,
	}, nil
}

const skeletonExample = `bones:
  - {name: hips, head: [64, 90], tail: [64, 70]}
  - {name: chest, parent: hips, head: [64, 70], tail: [64, 40]}
  - {name: arm_l, parent: chest, head: [52, 44], tail: [30, 60]}
parts:
  arm: {bones: [arm_l, chest], bone: arm_l}
roles:
  arm_l: upper_arm_l
`
