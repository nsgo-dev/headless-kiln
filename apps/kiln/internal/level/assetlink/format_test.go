package assetlink

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

func TestParseErrors(t *testing.T) {
	cases := []struct{ src, field string }{
		{"", ""},
		{"version: 2\nsource: a.glb\n", "version"},
		{"version: 1\n", "source"},
		{"version: 1\nsource: /abs/a.glb\n", "source"},
		{"version: 1\nsource: a.gltf\n", "source"},
		{"version: 1\nsource: a.glb\nextra: 1\n", "extra"},
		{"version: 1\nsource: a.glb\nmaterials: [{color: '#ffffff'}]\n", "materials[0].slot"},
		{"version: 1\nsource: a.glb\nmaterials: [{slot: Paint}]\n", "materials[0]"},
		{"version: 1\nsource: a.glb\nmaterials: [{slot: Paint, color: red}]\n", "materials[0].color"},
		{"version: 1\nsource: a.glb\nmaterials: [{slot: Paint, roughness: 2}]\n", "materials[0].roughness"},
		{"version: 1\nsource: a.glb\nmaterials: [{slot: Paint, preset: velvet}]\n", "materials[0].preset"},
		{"version: 1\nsource: a.glb\nmaterials: [{slot: Paint, alphaMode: hidden}]\n", "materials[0].alphaMode"},
		{"version: 1\nsource: a.glb\ntransform: {scale: [1, 0, 1]}\n", "transform.scale"},
		{"version: 1\nsource: a.glb\nmorphs: {smile: .nan}\n", "morphs.smile"},
	}
	for _, c := range cases {
		_, err := Parse("a.link.yaml", []byte(c.src))
		e, ok := loaderr.As(err)
		if !ok {
			t.Errorf("%q: error %v, want a located error", c.src, err)
			continue
		}
		if e.Field != c.field || e.File != "a.link.yaml" {
			t.Errorf("%q: field %q in %q, want %q", c.src, e.Field, e.File, c.field)
		}
	}
}

func TestFormatExampleParses(t *testing.T) {
	f, err := Format()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse("crate.link.yaml", []byte(f.Example)); err != nil {
		t.Fatal(err)
	}
}
