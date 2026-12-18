package assetgraph

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// testPNG encodes a w x h image filled with c.
func testPNG(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// testGLB packs doc and bin into a binary glTF file.
func testGLB(t *testing.T, doc map[string]any, bin []byte) []byte {
	t.Helper()
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	var out bytes.Buffer
	total := 12 + 8 + len(js)
	if len(bin) > 0 {
		total += 8 + len(bin)
	}
	for _, v := range []uint32{0x46546C67, 2, uint32(total), uint32(len(js)), 0x4E4F534A} {
		_ = binary.Write(&out, binary.LittleEndian, v)
	}
	out.Write(js)
	if len(bin) > 0 {
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(bin)))
		_ = binary.Write(&out, binary.LittleEndian, uint32(0x004E4942))
		out.Write(bin)
	}
	return out.Bytes()
}

// embeddedGLB is a .glb with one material whose base colour is img, embedded.
func embeddedGLB(t *testing.T, img []byte, material string) []byte {
	return testGLB(t, map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []any{map[string]any{"byteLength": len(img)}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": len(img)}},
		"images":      []any{map[string]any{"bufferView": 0, "mimeType": "image/png", "name": "albedo"}},
		"textures":    []any{map[string]any{"source": 0}},
		"materials": []any{map[string]any{
			"name":                 material,
			"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0}, "roughnessFactor": 0.5},
		}},
	}, img)
}

func writeFiles(t *testing.T, dir string, files map[string][]byte) {
	t.Helper()
	for name, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// testProject writes a project of two scenes: models embedding one image twice, a model with an external texture, two material files with the same parameters, an orphan texture and a reference to a model that is not there.
func testProject(t *testing.T) (string, map[string][]byte) {
	red := testPNG(t, 4, 4, color.NRGBA{R: 255, A: 255})
	files := map[string][]byte{
		"a.scene.yaml": []byte(`version: 4
layers:
  - name: main
    objects:
      - id: hero
        model: models/hero.glb
      - id: crate
        model: models/crate.glb
      - id: floor
        mesh: plane
        material: materials/floor.material.yaml
      - id: ghost
        model: models/ghost.glb
`),
		"b.scene.yaml": []byte(`version: 4
layers:
  - name: main
    objects:
      - id: prop
        model: models/prop.glb
      - id: wall
        mesh: plane
        material: materials/wall.material.yaml
`),
		"materials/floor.material.yaml": []byte("type: material\nversion: 1\nname: Floor\nbaseColor: '#808080'\normMap: textures/orm.png\n"),
		"materials/wall.material.yaml":  []byte("type: material\nversion: 1\nname: Wall\nbaseColor: '#808080'\normMap: textures/orm.png\n"),
		"textures/orm.png":              testPNG(t, 2, 2, color.NRGBA{G: 200, A: 255}),
		"textures/orphan.png":           testPNG(t, 8, 8, color.NRGBA{B: 255, A: 255}),
		"models/hero.glb":               embeddedGLB(t, red, "Red"),
		"models/hero.sculpt.yaml":       []byte("version: 1\n"),
		"models/crate.glb":              embeddedGLB(t, red, "CrateRed"),
		"models/tex/wood.png":           testPNG(t, 4, 4, color.NRGBA{R: 120, G: 80, B: 40, A: 255}),
		"models/prop.glb": testGLB(t, map[string]any{
			"asset":     map[string]any{"version": "2.0"},
			"images":    []any{map[string]any{"uri": "tex/wood.png"}},
			"textures":  []any{map[string]any{"source": 0}},
			"materials": []any{map[string]any{"name": "Wood", "pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0}}}},
		}, nil),
	}
	dir := t.TempDir()
	writeFiles(t, dir, files)
	return dir, files
}

func hasEdge(r *Report, from, to, field string) bool {
	return slices.ContainsFunc(r.Edges, func(e Edge) bool { return e.From == from && e.To == to && e.Field == field })
}

func TestBuildReportsGraphOrphansMissingDuplicatesAndSizes(t *testing.T) {
	dir, files := testProject(t)
	r, err := Build(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.scene.yaml", "b.scene.yaml"}; !slices.Equal(r.Roots, want) {
		t.Errorf("roots = %v, want %v", r.Roots, want)
	}
	for _, e := range []Edge{
		{From: "a.scene.yaml", To: "models/hero.glb", Field: "model"},
		{From: "a.scene.yaml", To: "models/crate.glb", Field: "model"},
		{From: "a.scene.yaml", To: "materials/floor.material.yaml", Field: "material"},
		{From: "b.scene.yaml", To: "models/prop.glb", Field: "model"},
		{From: "materials/floor.material.yaml", To: "textures/orm.png", Field: "texture"},
		{From: "models/prop.glb", To: "models/tex/wood.png", Field: "image"},
		{From: "models/hero.glb", To: "models/hero.sculpt.yaml", Field: FieldSource},
	} {
		if !hasEdge(r, e.From, e.To, e.Field) {
			t.Errorf("no edge %s -> %s (%s) in %+v", e.From, e.To, e.Field, r.Edges)
		}
	}
	if len(r.Missing) != 1 || r.Missing[0].File != "a.scene.yaml" || r.Missing[0].Value != "models/ghost.glb" || r.Missing[0].Target != "models/ghost.glb" || r.Missing[0].Line != 13 {
		t.Errorf("missing = %+v, want models/ghost.glb from a.scene.yaml:13", r.Missing)
	}
	if want := []string{"textures/orphan.png"}; !slices.Equal(r.Unused, want) {
		t.Errorf("unused = %v, want %v", r.Unused, want)
	}
	if r.UnusedBytes != int64(len(files["textures/orphan.png"])) {
		t.Errorf("unused bytes = %d, want %d", r.UnusedBytes, len(files["textures/orphan.png"]))
	}

	if len(r.DuplicateTextures) != 1 {
		t.Fatalf("duplicate textures = %+v, want one group", r.DuplicateTextures)
	}
	tg := r.DuplicateTextures[0]
	if len(tg.Items) != 2 || tg.Items[0].File != "models/crate.glb" || tg.Items[1].File != "models/hero.glb" || tg.Items[0].Image == nil || *tg.Items[0].Image != 0 || tg.Width != 4 || tg.Format != "png" {
		t.Errorf("duplicate texture group = %+v", tg)
	}
	if tg.RedundantBytes != tg.Items[1].Bytes {
		t.Errorf("redundant bytes = %d, want the second copy's %d", tg.RedundantBytes, tg.Items[1].Bytes)
	}

	var groups [][]string
	for _, g := range r.DuplicateMaterials {
		var names []string
		for _, it := range g.Items {
			names = append(names, it.File)
		}
		groups = append(groups, names)
	}
	slices.SortFunc(groups, func(a, b []string) int { return strings.Compare(a[0], b[0]) })
	want := [][]string{{"materials/floor.material.yaml", "materials/wall.material.yaml"}, {"models/crate.glb", "models/hero.glb"}}
	if len(groups) != 2 || !slices.Equal(groups[0], want[0]) || !slices.Equal(groups[1], want[1]) {
		t.Errorf("duplicate materials = %v, want %v", groups, want)
	}

	var total, models int64
	for name, data := range files {
		total += int64(len(data))
		if strings.HasPrefix(name, "models/") {
			models += int64(len(data))
		}
	}
	if r.TotalBytes != total {
		t.Errorf("total bytes = %d, want %d", r.TotalBytes, total)
	}
	folder := func(p string) Size {
		for _, s := range r.Folders {
			if s.Path == p {
				return s
			}
		}
		return Size{}
	}
	if s := folder("models"); s.Bytes != models || s.Files != 5 {
		t.Errorf("models folder = %+v, want 5 files, %d bytes", s, models)
	}
	if s := folder("."); s.Bytes != total || s.Files != len(files) {
		t.Errorf("root folder = %+v, want %d files, %d bytes", s, len(files), total)
	}
	bWant := int64(len(files["b.scene.yaml"]) + len(files["models/prop.glb"]) + len(files["models/tex/wood.png"]) + len(files["materials/wall.material.yaml"]) + len(files["textures/orm.png"]))
	if len(r.RootSizes) != 2 || r.RootSizes[1] != (Size{Path: "b.scene.yaml", Files: 5, Bytes: bWant}) {
		t.Errorf("root sizes = %+v, want b.scene.yaml at 5 files, %d bytes", r.RootSizes, bWant)
	}

	var dot bytes.Buffer
	if err := WriteDOT(&dot, r); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{`"a.scene.yaml" -> "models/hero.glb" [label="model"]`, `"missing:models/ghost.glb"`, `"textures/orphan.png" [label="textures/orphan.png\n`} {
		if !strings.Contains(dot.String(), s) {
			t.Errorf("DOT lacks %s:\n%s", s, dot.String())
		}
	}
}

func TestBuildIsDeterministic(t *testing.T) {
	dir, _ := testProject(t)
	var first []byte
	for i := 0; i < 3; i++ {
		r, err := Build(dir, Options{})
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = b
		} else if !bytes.Equal(b, first) {
			t.Fatalf("run %d differs:\n%s\n%s", i, first, b)
		}
	}
}

func TestBuildRootsAndPipelines(t *testing.T) {
	dir, _ := testProject(t)
	r, err := Build(dir, Options{Roots: []string{"b.*.yaml"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"a.scene.yaml", "models/hero.glb", "materials/floor.material.yaml", "textures/orphan.png"} {
		if !slices.Contains(r.Unused, p) {
			t.Errorf("with root b.scene.yaml, %s is not unused: %v", p, r.Unused)
		}
	}
	if slices.Contains(r.Unused, "textures/orm.png") {
		t.Errorf("textures/orm.png, which b.scene.yaml reaches through wall.material.yaml, is unused")
	}
	if _, err := Build(dir, Options{Roots: []string{"nothing/*.yaml"}}); err == nil {
		t.Error("a root that names no file is not an error")
	}

	// A pipeline that builds the missing model from a sculpt makes the sculpt used and names the step that would write the model.
	writeFiles(t, dir, map[string][]byte{"assets.pipeline.yaml": []byte("steps: {}\n"), "models/ghost.sculpt.yaml": []byte("version: 1\n")})
	r, err = Build(dir, Options{Pipeline: func(file string) ([]PipelineStep, error) {
		if filepath.Base(file) != "assets.pipeline.yaml" {
			t.Errorf("pipeline file %s", file)
		}
		return []PipelineStep{{Name: "ghost", Line: 2, Inputs: []string{"models/ghost.sculpt.yaml"}, Outputs: []string{"models/ghost.glb"}}}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(r.Unused, "models/ghost.sculpt.yaml") || slices.Contains(r.Unused, "assets.pipeline.yaml") {
		t.Errorf("unused = %v, want the pipeline and its input used", r.Unused)
	}
	if len(r.Missing) != 1 || r.Missing[0].ProducedBy != "assets.pipeline.yaml step ghost" || r.Missing[0].BuiltFrom != "models/ghost.sculpt.yaml" {
		t.Errorf("missing = %+v, want models/ghost.glb produced by the pipeline", r.Missing)
	}
	if !hasEdge(r, "models/ghost.glb", "models/ghost.sculpt.yaml", FieldPipeline) {
		t.Errorf("no pipeline edge in %+v", r.Edges)
	}
}
