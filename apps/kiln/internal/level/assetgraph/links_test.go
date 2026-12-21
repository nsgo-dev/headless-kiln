package assetgraph

import (
	"image/color"
	"slices"
	"testing"
)

// TestBuildFollowsLinks holds that a kiln link output leads to its link file and the link file to the model it links, so a source shared by several instances is reached through every scene that places one, an instance not built yet names the link that builds it (a .link.yml one here, so both spellings are followed), and neither the link files nor the shared source are grouped, since the game loads only the outputs.
func TestBuildFollowsLinks(t *testing.T) {
	red := testPNG(t, 4, 4, color.NRGBA{R: 255, A: 255})
	dir := t.TempDir()
	writeFiles(t, dir, map[string][]byte{
		"dock.scene.yaml":            []byte("version: 4\nlayers:\n  - name: main\n    objects:\n      - id: crate\n        model: props/crate_blue.glb\n"),
		"mine.scene.yaml":            []byte("version: 4\nlayers:\n  - name: main\n    objects:\n      - id: crate\n        model: props/crate_rusty.glb\n"),
		"props/crate.glb":            embeddedGLB(t, red, "Paint"),
		"props/crate_blue.link.yaml": []byte("version: 1\nsource: crate.glb\nmaterials: [{slot: Paint, color: '#0000ff'}]\n"),
		"props/crate_blue.glb":       embeddedGLB(t, red, "Paint"),
		"props/crate_rusty.link.yml": []byte("version: 1\nsource: crate.glb\nvariant: rusty\n"),
	})
	r, err := Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []Edge{
		{From: "dock.scene.yaml", To: "props/crate_blue.glb", Field: "model"},
		{From: "props/crate_blue.glb", To: "props/crate_blue.link.yaml", Field: FieldSource},
		{From: "props/crate_blue.link.yaml", To: "props/crate.glb", Field: FieldLink},
		{From: "props/crate_rusty.glb", To: "props/crate_rusty.link.yml", Field: FieldSource},
		{From: "props/crate_rusty.link.yml", To: "props/crate.glb", Field: FieldLink},
	} {
		if !hasEdge(r, e.From, e.To, e.Field) {
			t.Errorf("no edge %s -> %s (%s) in %+v", e.From, e.To, e.Field, r.Edges)
		}
	}
	if len(r.Missing) != 1 || r.Missing[0].Target != "props/crate_rusty.glb" || r.Missing[0].BuiltFrom != "props/crate_rusty.link.yml" {
		t.Errorf("missing = %+v, want the unbuilt props/crate_rusty.glb built from its link", r.Missing)
	}
	if len(r.Unused) != 0 {
		t.Errorf("unused = %v, want none: the scenes reach the links and the source through them", r.Unused)
	}
	for _, root := range []string{"dock.scene.yaml", "mine.scene.yaml"} {
		if !r.g.reach(root)["props/crate.glb"] {
			t.Errorf("%s does not reach the shared source", root)
		}
	}

	_, rep, err := Groups(r, GroupOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var grouped []string
	for _, g := range rep.Groups {
		grouped = append(grouped, g.Files...)
	}
	if !slices.Contains(grouped, "props/crate_blue.glb") {
		t.Errorf("grouped files %v leave out the built link", grouped)
	}
	for _, p := range []string{"props/crate.glb", "props/crate_blue.link.yaml", "props/crate_rusty.link.yml"} {
		if slices.Contains(grouped, p) {
			t.Errorf("%s, which only builds a link, is grouped: %v", p, grouped)
		}
	}
}
