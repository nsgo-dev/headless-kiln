package blendtests

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendDeterministic converts fixtures whose meshes kiln once built in an order Go's map iteration chose, Decimate's Collapse and Planar modes, the Skin modifier's branch smoothing and the UV maps Geometry Nodes subdivision rebuilds, several times in one process and holds every GLB to the first byte for byte: the same inputs give the same bytes.
func TestConvertBlendDeterministic(t *testing.T) {
	const runs = 8
	for _, file := range []string{
		"../../../formats/blendgen/testdata/decimate_b52.blend",
		"../../../formats/blendgen/testdata/skin_b52.blend",
		"../../../formats/blendgeo/testdata/mesh/subdiv_b52.blend",
	} {
		t.Run(path.Base(file), func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var first []byte
			for run := range runs {
				glb, _, err := sceneimport.ConvertBlend(data, os.DirFS(path.Dir(file)), ".", sceneimport.BlendOptions{})
				if err != nil {
					t.Fatal(err)
				}
				if run == 0 {
					first = glb
					continue
				}
				if !bytes.Equal(glb, first) {
					t.Fatalf("run %d wrote a GLB of %d bytes, sha256 %x; run 0 wrote %d bytes, sha256 %x", run, len(glb), sha256.Sum256(glb), len(first), sha256.Sum256(first))
				}
			}
		})
	}
}
