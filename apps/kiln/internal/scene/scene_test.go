package scene

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

var update = flag.Bool("update", false, "rewrite testdata/*.diag.json from the current output")

// golden is what a *.diag.json file holds for one scene.
type golden struct {
	Built       bool              `json:"built"`
	Skipped     []string          `json:"skipped"`
	Diagnostics []diag.Diagnostic `json:"diagnostics"`
}

// load loads testdata/name.scene.yaml and rewrites each diagnostic's file to its base name, so goldens hold on every OS.
func load(t *testing.T, name string, o LoadOptions) (*Scene, []diag.Diagnostic, error) {
	t.Helper()
	s, ds, err := Load(filepath.Join("testdata", name+".scene.yaml"), o)
	if s == nil {
		t.Fatalf("Load(%s): no scene: %v", name, err)
	}
	for i := range ds {
		if ds[i].File != "" {
			ds[i].File = filepath.Base(ds[i].File)
		}
	}
	return s, ds, err
}

func TestLoadGolden(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "*.scene.yaml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no testdata scenes: %v", err)
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".scene.yaml")
		t.Run(name, func(t *testing.T) {
			s, ds, err := load(t, name, LoadOptions{})
			if err != nil && !errors.Is(err, ErrNotBuilt) {
				t.Fatalf("Load: %v", err)
			}
			if (err == nil) != (s.Built != nil) {
				t.Fatalf("Load error %v with Built %v", err, s.Built != nil)
			}
			g := golden{Built: s.Built != nil, Skipped: s.Skipped, Diagnostics: ds}
			if g.Skipped == nil {
				g.Skipped = []string{}
			}
			if g.Diagnostics == nil {
				g.Diagnostics = []diag.Diagnostic{}
			}
			got, err := json.MarshalIndent(g, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, '\n')
			path := filepath.Join("testdata", name+".diag.json")
			if *update {
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v (run go test ./internal/scene -run TestLoadGolden -update)", err)
			}
			if !bytes.Equal(got, bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))) {
				t.Errorf("diagnostics differ from %s (rerun with -update after checking them):\n%s", path, got)
			}
		})
	}
}

// lineOf returns the 1-based line of the first line of testdata/name.scene.yaml that contains text, searching from the line that declares object (the whole file when object is ""; the instancing object for an "outer/inner" id).
func lineOf(t *testing.T, name, object, text string) int {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	start := 0
	object, _, _ = strings.Cut(object, "/") // an instanced object is declared by its instance
	if object != "" {
		start = slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) == "- id: "+object })
		if start < 0 {
			t.Fatalf("%s: no object %q", name, object)
		}
	}
	for i := start; i < len(lines); i++ {
		if strings.Contains(lines[i], text) {
			return i + 1
		}
	}
	t.Fatalf("%s: no line contains %q after object %q", name, text, object)
	return 0
}

// TestLoadFindings pins the finding each fixture exists for, independently of the goldens: its code, severity, object and line.
func TestLoadFindings(t *testing.T) {
	type want struct {
		code, severity, object string
		at                     string // text on the line the finding must point at, the first such line from the object's own; "" for no line
		column                 bool   // the column must be known too
	}
	tests := []struct {
		name  string
		built bool
		wants []want
	}{
		{"clean", true, nil},
		{"unknown-field", false, []want{{diag.CodeSchema, diag.Error, "", "rotY2: 0.5", true}}},
		{"radians", true, []want{{diag.CodeRadiansExpected, diag.Warning, "crate", "rotY: 90", true}}},
		{"z-mesh", true, []want{{diag.CodeZIsDrawOrder, diag.Warning, "crate", "z: 2", true}}},
		{"csg-mesh", false, []want{{diag.CodeParse, diag.Error, "", "csg:", true}}},
		{"first-subtract", true, []want{{diag.CodeCSGFirstOpIgnored, diag.Warning, "hole", "op: subtract", true}}},
		{"spin-negative", false, []want{{diag.CodeParse, diag.Error, "", "[-0.1, 0]", true}}},
		{"winding", true, []want{{diag.CodePolygonWinding, diag.Info, "wedge_body", "points:", true}}},
		{"disjoint-union", true, []want{{diag.CodeCSGDisjointUnion, diag.Warning, "pair", "csg:", true}}},
		{"shadow-lights", true, []want{{diag.CodeExtraShadowLight, diag.Warning, "fill", "shadows: true", true}}},
		{"multi-fail", true, []want{
			{diag.CodeMissingAsset, diag.Error, "crate", "material: materials/missing", true},
			{diag.CodeCSGFailed, diag.Error, "hole", "csg:", true},
			{diag.CodeObjectSkipped, diag.Info, "crate", "id: crate", true},
			{diag.CodeObjectSkipped, diag.Info, "block", "id: block", true},
		}},
		{"duplicate-id", false, []want{{diag.CodeParse, diag.Error, "", "", false}}},
		{"nested", true, []want{{diag.CodeRadiansExpected, diag.Warning, "finger", "rotZ: 45", true}}},
		{"instance", true, []want{
			{diag.CodeMissingAsset, diag.Error, "widget/knob", "id: widget", true},
			{diag.CodeObjectSkipped, diag.Info, "widget/knob", "id: widget", true},
		}},
		{"misc", true, []want{
			{diag.CodeUnrenderedField, diag.Info, "", "kind: procedural", true},
			{diag.CodeUnrenderedField, diag.Info, "", "antialiasing:", true},
			{diag.CodeUnrenderedField, diag.Info, "", "glow:", true},
			{diag.CodeUnrenderedField, diag.Info, "sun", "softness: 0.5", true},
			{diag.CodeRotationIs2D, diag.Warning, "puck", "rotation: 0.5", true},
			{diag.CodeScaledParent, diag.Warning, "stretch", "scaleX: 2", true},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, ds, _ := load(t, tt.name, LoadOptions{})
			if got := s.Built != nil; got != tt.built {
				t.Errorf("built = %v, want %v", got, tt.built)
			}
			if tt.wants == nil {
				for _, d := range ds {
					if d.Severity != diag.Info {
						t.Errorf("unexpected finding: %s", d)
					}
				}
				return
			}
			for _, w := range tt.wants {
				line := 0
				if w.at != "" {
					line = lineOf(t, tt.name, w.object, w.at)
				}
				i := slices.IndexFunc(ds, func(d diag.Diagnostic) bool {
					return d.Code == w.code && d.Object == w.object && (line == 0 || d.Line == line)
				})
				if i < 0 {
					t.Errorf("no %s finding on %q at line %d in:\n%s", w.code, w.object, line, dump(ds))
					continue
				}
				d := ds[i]
				if d.Severity != w.severity {
					t.Errorf("%s: severity %s, want %s", w.code, d.Severity, w.severity)
				}
				if w.at != "" && d.Line == 0 {
					t.Errorf("%s: no line", w.code)
				}
				if w.column && d.Column == 0 {
					t.Errorf("%s: no column", w.code)
				}
				if d.File != tt.name+".scene.yaml" {
					t.Errorf("%s: file %q", w.code, d.File)
				}
			}
		})
	}
}

// TestParseFailureStillLints checks that a file that does not parse still gets its lints and the schema issues parse did not reach.
func TestParseFailureStillLints(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.scene.yaml")
	data := `version: 4
layers:
  - name: main
    objects:
      - id: a
        rotY2: 1
        mesh: box
      - id: b
        rotY: 90
        meshh: box
`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	s, ds, err := Load(path, LoadOptions{})
	if !errors.Is(err, ErrNotBuilt) || s.Built != nil || s.Doc != nil {
		t.Fatalf("Load = %v, built %v", err, s.Built != nil)
	}
	type key struct {
		code, severity string
		line           int
	}
	var got []key
	for _, d := range ds {
		got = append(got, key{d.Code, d.Severity, d.Line})
	}
	want := []key{
		{diag.CodeSchema, diag.Error, 6},
		{diag.CodeRadiansExpected, diag.Warning, 9},
		{diag.CodeSchema, diag.Error, 10},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v:\n%s", got, want, dump(ds))
	}
	if d := ds[2]; d.Field != "layers[0].objects[1].meshh" || d.Fix != `did you mean "mesh"?` {
		t.Errorf("schema finding %+v", d)
	}
	// Parse also refuses rotY2; its finding is the duplicate, so the schema one with the hint is what is kept.
	if d := ds[0]; d.Field != "layers[0].objects[0].rotY2" || d.Fix != `did you mean "rotY"?` {
		t.Errorf("schema finding %+v", d)
	}
}

func TestDuplicateIDLine(t *testing.T) {
	_, ds, _ := load(t, "duplicate-id", LoadOptions{})
	want := lineOf(t, "duplicate-id", "", "x: 1") - 1 // the second "- id: crate"
	if len(ds) != 1 || ds[0].Code != diag.CodeParse || ds[0].Line != want || !strings.Contains(ds[0].Message, `"crate"`) {
		t.Errorf("want one parse error at line %d naming crate, got:\n%s", want, dump(ds))
	}
}

func dump(ds []diag.Diagnostic) string {
	var b strings.Builder
	for _, d := range ds {
		b.WriteString(d.String())
		b.WriteByte('\n')
	}
	return b.String()
}

// TestMultiFailBuildsTheRest checks that one run reports both bad objects and that everything else is built.
func TestMultiFailBuildsTheRest(t *testing.T) {
	s, ds, err := load(t, "multi-fail", LoadOptions{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if want := []string{"crate", "block"}; !slices.Equal(s.Skipped, want) {
		t.Errorf("Skipped = %q, want %q", s.Skipped, want)
	}
	for _, id := range []string{"cam", "sun", "ground", "ball"} {
		if s.Built.Objects[id] == nil {
			t.Errorf("%q was not built", id)
		}
	}
	for _, id := range []string{"crate", "block", "block_body", "hole"} {
		if s.Built.Objects[id] != nil {
			t.Errorf("skipped %q was built", id)
		}
		if slices.Contains(s.Order, id) {
			t.Errorf("skipped %q is in Order", id)
		}
	}
	if len(s.Built.Drawables) != 2 {
		t.Errorf("%d drawables, want 2 (ground, ball)", len(s.Built.Drawables))
	}
	if !diag.HasErrors(ds) {
		t.Error("no error reported")
	}
}

func TestLocateNestedChild(t *testing.T) {
	s, _, err := load(t, "nested", LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	path, line, col := s.Locate("finger", "rotZ")
	if want := "layers[0].objects[3].children[0].children[0].children[0].rotZ"; path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
	if want := lineOf(t, "nested", "finger", "rotZ: 45"); line != want || col == 0 {
		t.Errorf("line, col = %d, %d, want line %d", line, col, want)
	}
	if _, line, _ := s.Locate("hand", ""); line != lineOf(t, "nested", "hand", "id: hand") {
		t.Errorf("hand at line %d", line)
	}
	// A field the object does not spell out falls back to the object.
	if _, line, _ := s.Locate("hand", "scaleX"); line != lineOf(t, "nested", "hand", "id: hand") {
		t.Errorf("hand.scaleX at line %d", line)
	}
	if path, line, _ := s.Locate("nope", "x"); path != "" || line != 0 {
		t.Errorf("unknown id located at %q line %d", path, line)
	}
	if want := []string{"cam", "sun", "ground", "rig", "arm", "hand", "finger"}; !slices.Equal(s.Order, want) {
		t.Errorf("Order = %q, want %q", s.Order, want)
	}
}

func TestObjectPathInstanced(t *testing.T) {
	s := &Scene{paths: map[string]string{"outer": "layers[0].objects[1]"}}
	for id, want := range map[string]string{"outer": "layers[0].objects[1]", "outer/inner": "layers[0].objects[1]", "outer/a/b": "layers[0].objects[1]"} {
		if got, ok := s.ObjectPath(id); !ok || got != want {
			t.Errorf("ObjectPath(%q) = %q, %v", id, got, ok)
		}
	}
	if _, ok := s.ObjectPath("other/inner"); ok {
		t.Error("ObjectPath found an unknown instance")
	}
}

func TestCameraOverride(t *testing.T) {
	s, ds, err := load(t, "clean", LoadOptions{Camera: "cam2"})
	if err != nil {
		t.Fatalf("Load: %v\n%s", err, dump(ds))
	}
	current := map[string]bool{}
	walkDoc(s.Doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		if o.Camera != nil {
			current[o.ID] = o.Camera.Current
		}
	})
	if want := map[string]bool{"cam": false, "cam2": true}; !mapsEqual(current, want) {
		t.Errorf("current = %v, want %v", current, want)
	}
	data, err := sceneformat.Encode(s.Doc)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if _, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: "override.scene.yaml"}); err != nil {
		t.Fatalf("the overridden document does not parse: %v", err)
	}
	if c, ok := s.Built.ActiveCameraObject(); !ok || c.Object != "cam2" {
		t.Errorf("active camera = %v, %v, want cam2", c, ok)
	}
	// The file's own document keeps its choice.
	if !s.src.Layers[0].Objects[0].Camera.Current {
		t.Error("the override changed the parsed file document")
	}
}

func mapsEqual(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

func TestCameraUnknown(t *testing.T) {
	for _, tt := range []struct{ camera, wantIn string }{
		{"nope", `"cam", "cam2"`},
		{"ground", `"cam", "cam2"`}, // an object, but not a camera
	} {
		s, ds, err := load(t, "clean", LoadOptions{Camera: tt.camera})
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		i := slices.IndexFunc(ds, func(d diag.Diagnostic) bool { return d.Code == diag.CodeCameraUnknown })
		if i < 0 {
			t.Fatalf("-camera %s: no camera-unknown in\n%s", tt.camera, dump(ds))
		}
		if d := ds[i]; d.Severity != diag.Error || d.Object != tt.camera || !strings.Contains(d.Message, tt.wantIn) {
			t.Errorf("-camera %s: %s", tt.camera, d)
		}
		if c, ok := s.Built.ActiveCameraObject(); !ok || c.Object != "cam" {
			t.Errorf("-camera %s: active camera changed to %v", tt.camera, c)
		}
	}
}

// TestBuildErrorFormat pins the scenemodel.Build error messages Load takes apart to find the failing object; if upstream changes them, this fails before positions silently disappear.
func TestBuildErrorFormat(t *testing.T) {
	tests := []struct {
		name   string
		yaml   string
		head   string // the object prefix Build writes
		detail string // how the wrapped error starts
		want   buildFailure
		isNot  bool
	}{
		{
			name: "missing material",
			yaml: `version: 4
layers:
  - name: main
    objects:
      - id: crate
        mesh: box
        material: materials/missing.material.yaml
`,
			head:   `scenemodel: layer "main" object "crate": `,
			detail: `material "materials/missing.material.yaml": `,
			want:   buildFailure{layer: "main", object: "crate", asset: "materials/missing.material.yaml", field: "material"},
			isNot:  true,
		},
		{
			name: "csg child",
			yaml: `version: 4
layers:
  - name: "we\"ird"
    objects:
      - id: block
        csg: {op: union}
        children:
          - id: block_body
            csg: {shape: box, size: [1, 1, 1]}
          - id: hole
            csg: {shape: sphere, radius: 0.6, segments: 64, rings: 32, op: subtract}
`,
			head:   `scenemodel: layer "we\"ird" object "block": `,
			detail: `csg combine "hole" (subtract): `,
			want:   buildFailure{layer: `we"ird`, object: "block", inner: "hole", field: "csg"},
		},
		{
			name: "missing csg mesh",
			yaml: `version: 4
layers:
  - name: main
    objects:
      - id: rock
        csg: {shape: mesh, mesh: models/rock.glb}
`,
			head:   `scenemodel: layer "main" object "rock": `,
			detail: `model "models/rock.glb": `,
			want:   buildFailure{layer: "main", object: "rock", asset: "models/rock.glb", field: "csg.mesh"},
			isNot:  true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := sceneformat.Parse([]byte(tt.yaml))
			if err != nil {
				t.Fatal(err)
			}
			assets := scenemodel.NewAssets(os.DirFS(t.TempDir()))
			_, err = scenemodel.Build(doc, scene3d.NewScene().Root(), assets)
			if err == nil {
				t.Fatal("Build succeeded")
			}
			if !strings.HasPrefix(err.Error(), tt.head+tt.detail) {
				t.Fatalf("Build error %q does not start with %q", err, tt.head+tt.detail)
			}
			f := splitBuildError(doc, err)
			if f.detail != strings.TrimPrefix(err.Error(), tt.head) {
				t.Errorf("detail = %q", f.detail)
			}
			f.detail = ""
			if f != tt.want {
				t.Errorf("splitBuildError = %+v, want %+v", f, tt.want)
			}
			if got := errors.Is(err, fs.ErrNotExist); got != tt.isNot {
				t.Errorf("errors.Is(err, fs.ErrNotExist) = %v, want %v", got, tt.isNot)
			}
		})
	}
	if f := splitBuildError(&sceneformat.SceneDoc{}, errors.New("scenemodel: layer \"main\": boom")); f.object != "" || f.detail == "" {
		t.Errorf("a message without an object gave %+v", f)
	}
}

func TestPointerPath(t *testing.T) {
	v := map[string]any{
		"layers": []any{map[string]any{"objects": []any{map[string]any{"id": "a", "a/b": 1}}}},
	}
	tests := map[string]string{
		"":                             "",
		"/layers":                      "layers",
		"/layers/0/objects/0/id":       "layers[0].objects[0].id",
		"/layers/0/objects/0/a~1b":     "layers[0].objects[0].a/b",
		"/layers/0/objects/5/children": "layers[0].objects[5].children",
		"/missing/3":                   "missing[3]",
	}
	for ptr, want := range tests {
		if got := pointerPath(v, ptr); got != want {
			t.Errorf("pointerPath(%q) = %q, want %q", ptr, got, want)
		}
	}
}

func TestSchemaMessage(t *testing.T) {
	msg, fix := schemaMessage(`unknown key "rotY2" (known keys: id, rotX, rotY, rotZ)`)
	if msg != `unknown key "rotY2"` || fix != `did you mean "rotY"?` {
		t.Errorf("got %q, %q", msg, fix)
	}
	msg, fix = schemaMessage(`unknown key "zzzzzzzz" (known keys: id, rotX)`)
	if msg != `unknown key "zzzzzzzz"` || fix != "remove the key" {
		t.Errorf("got %q, %q", msg, fix)
	}
	if msg, fix := schemaMessage("want number, got string"); msg != "want number, got string" || fix != "" {
		t.Errorf("got %q, %q", msg, fix)
	}
}

func TestSchemaIssuesOnParsedFileAreWarnings(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "null.scene.yaml")
	// The schema refuses null for an optional field that Parse accepts.
	data := "version: 4\nname: null\nlayers:\n  - name: main\n    objects:\n      - id: a\n        mesh: box\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	s, ds, err := Load(path, LoadOptions{})
	if err != nil {
		t.Fatalf("Load: %v\n%s", err, dump(ds))
	}
	if s.Built == nil {
		t.Fatal("not built")
	}
	i := slices.IndexFunc(ds, func(d diag.Diagnostic) bool { return d.Code == diag.CodeSchema })
	if i < 0 {
		t.Fatalf("no schema finding in\n%s", dump(ds))
	}
	if d := ds[i]; d.Severity != diag.Warning || d.Field != "name" || d.Line != 2 {
		t.Errorf("schema finding %+v", d)
	}
}

func TestLoadMissingFile(t *testing.T) {
	s, ds, err := Load(filepath.Join(t.TempDir(), "none.scene.yaml"), LoadOptions{})
	if s != nil || ds != nil || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Load = %v, %v, %v", s, ds, err)
	}
}

func TestRemoveObject(t *testing.T) {
	doc := &sceneformat.SceneDoc{Layers: []sceneformat.LayerDoc{{Objects: []sceneformat.ObjectDoc{
		{ID: "a", Children: []sceneformat.ObjectDoc{{ID: "b"}, {ID: "c"}}},
		{ID: "d"},
	}}}}
	if !removeObject(doc, "b") || removeObject(doc, "b") {
		t.Fatal("removeObject(b) did not remove exactly once")
	}
	order, _ := objectPaths(doc)
	if want := []string{"a", "c", "d"}; !slices.Equal(order, want) {
		t.Errorf("order = %q, want %q", order, want)
	}
}

// TestZDrawOrderKeepsFraction checks that z-is-draw-order quotes z as the file spells it: parsing truncates z to an integer, and a fix built from that would move the object to the wrong depth.
func TestZDrawOrderKeepsFraction(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "z-mesh.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ z, want string }{{"2.9", "2.9"}, {"0.5", "0.5"}, {"-3", "-3"}} {
		dir := t.TempDir()
		path := filepath.Join(dir, "z.scene.yaml")
		if err := os.WriteFile(path, []byte(strings.Replace(string(data), "z: 2\n", "z: "+tt.z+"\n", 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		_, ds, _ := Load(path, LoadOptions{})
		var found bool
		for _, d := range ds {
			if d.Code != diag.CodeZIsDrawOrder {
				continue
			}
			found = true
			if d.Fix != "posZ: "+tt.want || !strings.HasPrefix(d.Message, "z: "+tt.want+" ") {
				t.Errorf("z: %s: finding %s", tt.z, d)
			}
		}
		if !found {
			t.Errorf("z: %s: no z-is-draw-order finding in:\n%s", tt.z, dump(ds))
		}
	}
}
