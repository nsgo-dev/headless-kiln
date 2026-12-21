package lightcookie

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// TestAttachProjectorNested attaches a cookie to a spot light written in flow style as another object's child, with the asset root above the scene's directory, and keeps the file's comment and mode.
func TestAttachProjectorNested(t *testing.T) {
	root := t.TempDir()
	scene := filepath.Join(root, "scenes", "hall.scene.yaml")
	if err := os.MkdirAll(filepath.Dir(scene), 0o755); err != nil {
		t.Fatal(err)
	}
	src := `version: 4
# The hall's lights.
layers:
  - name: world
    objects:
      - id: rig
        children:
          - {id: key, "y": 3, rotX: -1.5707964, light: {kind: spot, outerCone: 40}}
`
	if err := os.WriteFile(scene, []byte(src), 0o640); err != nil {
		t.Fatal(err)
	}
	// Compare with the mode the file system reports rather than 0640: Windows has no POSIX modes and reports 0666.
	before, err := os.Stat(scene)
	if err != nil {
		t.Fatal(err)
	}
	att, err := AttachProjector(AttachOptions{Scene: scene, Light: "key", Cookie: filepath.Join(root, "textures", "ies.png"), AssetRoot: root, HalfAngle: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	if att.Projector != "textures/ies.png" || *att.OuterCone != 0.5 || *att.InnerCone != 0 {
		t.Fatalf("attachment %+v", att)
	}
	data, err := os.ReadFile(scene)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "# The hall's lights.") {
		t.Errorf("the comment was lost:\n%s", data)
	}
	if st, err := os.Stat(scene); err != nil || st.Mode().Perm() != before.Mode().Perm() {
		t.Errorf("mode %v, %v; want %v", st.Mode().Perm(), err, before.Mode().Perm())
	}
	doc, err := sceneformat.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	l := doc.Layers[0].Objects[0].Children[0].Light
	if l.Projector != "textures/ies.png" || *l.OuterCone != 0.5 || l.InnerCone != 0 {
		t.Fatalf("light %+v", l)
	}
	if _, err := AttachProjector(AttachOptions{Scene: scene, Light: "key", Cookie: filepath.Join(root, "textures", "ies.png"), HalfAngle: 30}); err == nil || !strings.Contains(err.Error(), "asset root") {
		t.Errorf("a cookie outside the scene's directory: %v", err)
	}
}

// TestProjectorRoll holds the cookie roll to the frame NSGo Game projects with: right along direction x +Y, or direction x +Z for a light within about 8 degrees of vertical, measured from the light's local +X toward its local +Y.
func TestProjectorRoll(t *testing.T) {
	const q = math.Pi / 2
	for _, tc := range []struct {
		name       string
		rx, ry, rz float32
		want       float64
	}{
		{"forward", 0, 0, 0, 0},
		{"yawed", 0, q, 0, 0},
		{"rolled", 0, 0, q, -90},
		{"pitched down", -q, 0, 0, 180},
		{"pitched down and turned", -q, q, 0, 90},
		{"pitched up", q, 0, 0, 0},
	} {
		o := sceneformat.ObjectDoc{RotX: tc.rx, RotY: tc.ry, RotZ: tc.rz}
		if got := projectorRoll(sceneformat.ObjectLocalTransform3D(&o).Rot); math.Abs(got-tc.want) > 1e-3 {
			t.Errorf("%s: roll %g, want %g", tc.name, got, tc.want)
		}
	}
}
