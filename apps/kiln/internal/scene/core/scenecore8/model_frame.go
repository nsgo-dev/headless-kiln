package scenecore8

import (
	"fmt"
	"path"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
)

const (
	// ModelFileTag is the node tag, set as an object group, of the object a loader made to draw a standalone model file: it is no node of the model, so a .glb written from the scene holds the model's own root nodes in its place (sceneexportglb.ExportGLBWith).
	ModelFileTag = "kiln_model_file"
	// PreviewTag is the node tag of the camera, lights and floor LoadModelFS adds to look at a model file, which are left out of a .glb written from it.
	PreviewTag = "kiln_preview"
)

// WrapModelYAML is a one-object scene named name whose object id, tagged ModelFileTag, draws the model file base, slash-separated relative to the scene, in the default frame of its format.
func WrapModelYAML(name, id, base string) []byte {
	f, _ := scenecore7.MeshFrame(path.Ext(base), "", "")
	return fmt.Appendf(nil, "version: 4\nname: %s\nlayers:\n  - name: main\n    objects:\n      - id: %s\n        groups: [%s]\n%s        model: %q\n", name, id, ModelFileTag, f.ObjectYAML("        ", 1), base)
}
