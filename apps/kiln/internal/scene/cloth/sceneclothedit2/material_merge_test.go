package sceneclothedit2

import (
	"encoding/binary"
	"encoding/json"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestNameMaterials checks that the given names replace the exporter's "material_<id>", a repeated name taking a ".001" suffix, and that a material without a given name keeps its own.
func TestNameMaterials(t *testing.T) {
	tri := scenemodel.Part{}
	tri.Mesh.Positions = []math3d.Vec3{{}, {X: 1}, {Y: 1}}
	tri.Mesh.Indices = []uint32{0, 1, 2}
	sc := WrapSculptAsScene("kit", []scenemodel.Part{tri, tri, tri})
	for i := range sc.Built.Drawables[0].Parts {
		sc.Built.Drawables[0].Parts[i].Material.BaseColor = math3d.Vec4{X: float32(i) / 3, W: 1}
	}
	scenelod.NameMaterials(sc.Built, map[uint32]string{1: "brass", 2: "brass"})
	named, err := sceneexportglb.EncodeGLBFull(sc.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Materials []struct {
			Name string `json:"name"`
		} `json:"materials"`
	}
	jLen := binary.LittleEndian.Uint32(named[12:16])
	if err := json.Unmarshal(named[20:20+jLen], &doc); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range doc.Materials {
		names = append(names, m.Name)
	}
	if !slices.Equal(names, []string{"brass", "brass.001", "material_3"}) {
		t.Errorf("names = %v, want [brass brass.001 material_3]", names)
	}
}
