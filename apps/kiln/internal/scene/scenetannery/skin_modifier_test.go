package scenetannery

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
)

func TestSkinModifierValidationErrors(t *testing.T) {
	if _, err := scenelod.ParseSkinMeshSpec([]byte("unknownKey: 123\n")); err == nil {
		t.Errorf("expected error for unknown YAML key")
	}

	cases := []struct {
		name string
		spec scenelod.SkinMeshSpec
	}{
		{
			name: "no nodes",
			spec: scenelod.SkinMeshSpec{},
		},
		{
			name: "unknown edge node",
			spec: scenelod.SkinMeshSpec{
				Nodes: []scenelod.SkinNode{{ID: "a", Pos: [3]float64{0, 0, 0}, Radius: scenelod.NewSkinRadius(0.1)}},
				Edges: [][2]string{{"a", "missing"}},
			},
		},
		{
			name: "self loop",
			spec: scenelod.SkinMeshSpec{
				Nodes: []scenelod.SkinNode{{ID: "a", Pos: [3]float64{0, 0, 0}, Radius: scenelod.NewSkinRadius(0.1)}},
				Edges: [][2]string{{"a", "a"}},
			},
		},
		{
			name: "negative radius",
			spec: scenelod.SkinMeshSpec{
				Nodes: []scenelod.SkinNode{{ID: "a", Pos: [3]float64{0, 0, 0}, Radius: scenelod.NewSkinRadius(-0.1)}},
			},
		},
		{
			name: "low resolution",
			spec: scenelod.SkinMeshSpec{
				Resolution: 4,
				Nodes:      []scenelod.SkinNode{{ID: "a", Pos: [3]float64{0, 0, 0}, Radius: scenelod.NewSkinRadius(0.1)}},
			},
		},
		{
			name: "unknown root",
			spec: scenelod.SkinMeshSpec{
				Rig:   true,
				Root:  "nope",
				Nodes: []scenelod.SkinNode{{ID: "a", Pos: [3]float64{0, 0, 0}, Radius: scenelod.NewSkinRadius(0.1)}},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildSkinMesh(tc.spec); err == nil {
				t.Errorf("expected error for %s", tc.name)
			}
		})
	}
}
