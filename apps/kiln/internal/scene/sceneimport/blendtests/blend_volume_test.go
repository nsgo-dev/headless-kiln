package blendtests

import (
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendVolumes converts the volume fixture of package blendgen: each Volume to Mesh object draws the surface of the volume its Mesh to Volume modifier makes, as many quads as Blender's, while the volumes themselves, the one read from an OpenVDB file and the one a Volume Displace modifier moves, are reported.
func TestConvertBlendVolumes(t *testing.T) {
	data, err := os.ReadFile("../../../formats/blendgen/testdata/volume_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	quads := map[string]int{"MeshSphere": 1490, "MeshCube": 782, "MeshTorus": 3010, "MeshTorusSize": 3132, "MeshTorusAmount": 1738}
	for _, n := range doc.Nodes {
		want, ok := quads[n.Name]
		if !ok {
			continue
		}
		delete(quads, n.Name)
		tris := 0
		for _, p := range doc.Meshes[n.Mesh].Primitives {
			tris += len(p.Indices) / 3
		}
		if tris != 2*want {
			t.Errorf("%s draws %d triangles, want %d", n.Name, tris, 2*want)
		}
	}
	if len(quads) > 0 {
		t.Errorf("no meshes for %v", quads)
	}
	for _, want := range []sceneimport.Drop{
		{Kind: "object_type", Target: "VolSphere", Detail: "a volume has no glTF counterpart and is left out of the GLB, as a scene file's fog volumes take no density grid (https://github.com/nsgo-dev/nsgo-game/issues/4869); a Volume to Mesh modifier on a mesh object meshes what its Mesh to Volume modifiers make"},
		{Kind: "object_type", Target: "Cloud", Detail: "a volume has no glTF counterpart and is left out of the GLB, and kiln does not read its OpenVDB file yet (https://github.com/nsgo-dev/nsgo-game/issues/4791)"},
	} {
		if !slices.Contains(rep.Dropped, want) {
			t.Errorf("report does not drop %+v", want)
		}
	}
	for _, target := range []string{"MeshCloud", "MeshDisplaced"} {
		if !slices.ContainsFunc(rep.Dropped, func(d sceneimport.Drop) bool {
			return d.Kind == "modifier" && d.Target == target && strings.Contains(d.Detail, "volumetomesh")
		}) {
			t.Errorf("report does not drop %s's Volume to Mesh modifier: %+v", target, rep.Dropped)
		}
	}
}
