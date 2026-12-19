package scenecore8

import (
	"fmt"
	"path"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
)

// WrapModelYAML is a one-object scene named name whose object id draws the model file base, slash-separated relative to the scene, in the default frame of its format.
func WrapModelYAML(name, id, base string) []byte {
	f, _ := scenecore7.MeshFrame(path.Ext(base), "", "")
	return fmt.Appendf(nil, "version: 4\nname: %s\nlayers:\n  - name: main\n    objects:\n      - id: %s\n%s        model: %q\n", name, id, f.ObjectYAML("        ", 1), base)
}
