package scenemarina

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestBuildErrorFormat checks that Load takes scenemodel.Build errors apart: the failing layer and object from *scenemodel.ObjectError, and the field and asset from the *sceneformat.FieldError inside it, with the detail the message after the object prefix; an error that is not an ObjectError gives only its detail.
func TestBuildErrorFormat(t *testing.T) {
	tests := []struct {
		name   string
		yaml   string
		head   string // the object prefix ObjectError writes
		detail string // how the wrapped error starts
		want   BuildFailure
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
			want:   BuildFailure{layer: "main", Object: "crate", Asset: "materials/missing.material.yaml", Field: "material"},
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
			want:   BuildFailure{layer: `we"ird`, Object: "block", Inner: "hole", Field: "csg"},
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
			want:   BuildFailure{layer: "main", Object: "rock", Asset: "models/rock.glb", Field: "csg.mesh"},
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
			f := SplitBuildError(doc, err)
			if f.Detail != strings.TrimPrefix(err.Error(), tt.head) {
				t.Errorf("detail = %q", f.Detail)
			}
			f.Detail = ""
			if f != tt.want {
				t.Errorf("splitBuildError = %+v, want %+v", f, tt.want)
			}
			if got := errors.Is(err, fs.ErrNotExist); got != tt.isNot {
				t.Errorf("errors.Is(err, fs.ErrNotExist) = %v, want %v", got, tt.isNot)
			}
		})
	}
	if f := SplitBuildError(&sceneformat.SceneDoc{}, errors.New("scenemodel: layer \"main\": boom")); f.Object != "" || f.Detail == "" {
		t.Errorf("a message without an object gave %+v", f)
	}
}

func TestSchemaMessage(t *testing.T) {
	msg, fix := SchemaMessage(`unknown key "rotY2" (known keys: id, rotX, rotY, rotZ)`)
	if msg != `unknown key "rotY2"` || fix != `did you mean "rotY"?` {
		t.Errorf("got %q, %q", msg, fix)
	}
	msg, fix = SchemaMessage(`unknown key "zzzzzzzz" (known keys: id, rotX)`)
	if msg != `unknown key "zzzzzzzz"` || fix != "kiln spec scene lists the keys" {
		t.Errorf("got %q, %q", msg, fix)
	}
	if msg, fix := SchemaMessage("want number, got string"); msg != "want number, got string" || fix != "" {
		t.Errorf("got %q, %q", msg, fix)
	}
}

func TestRemoveObject(t *testing.T) {
	doc := &sceneformat.SceneDoc{Layers: []sceneformat.LayerDoc{{Objects: []sceneformat.ObjectDoc{
		{ID: "a", Children: []sceneformat.ObjectDoc{{ID: "b"}, {ID: "c"}}},
		{ID: "d"},
	}}}}
	if !RemoveObject(doc, "b") || RemoveObject(doc, "b") {
		t.Fatal("removeObject(b) did not remove exactly once")
	}
	order, _ := scenefbx.ObjectPaths(doc)
	if want := []string{"a", "c", "d"}; !slices.Equal(order, want) {
		t.Errorf("order = %q, want %q", order, want)
	}
}
