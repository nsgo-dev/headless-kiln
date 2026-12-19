package clitests3

import (
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
)

// traversalRig is autorig's clothed humanoid, whose arms end in hands a traversal plants.
func traversalRig(t *testing.T) string {
	t.Helper()
	rig, _ := clitest4.RigModel(t, t.TempDir(), filepath.Join("..", "character", "autorig", "testdata", "clothed.obj"))
	return rig
}

func TestClipTraversal(t *testing.T) {
	rig := traversalRig(t)
	for _, tc := range []struct {
		args   []string
		events []string
	}{
		{[]string{"vault", "-obstacle-height", "0.8", "-obstacle-depth", "0.3"}, []string{"hand_plant", "foot_release", "hand_release", "foot_plant"}},
		{[]string{"mantle"}, []string{"hand_plant", "foot_release", "foot_plant", "hand_release"}},
		{[]string{"ledge_hang"}, []string{"foot_release", "hand_plant"}},
		{[]string{"shimmy", "-side", "left", "-distance", "0.25"}, []string{"hand_release", "hand_plant"}},
	} {
		code, r := clitest3.ClipOn(t, rig, append(tc.args, "-springs", "off")...)
		if code != clicore.ExitOK || r.Gait == nil {
			t.Fatalf("clip %v: exit %d %s", tc.args, code, r.Error)
		}
		g := r.Gait
		if g.ObstacleHeight <= 0 || g.ObstacleDepth <= 0 || g.ObstacleFront <= 0 || g.PlantError > 1e-3 || g.HandError > 1e-3 {
			t.Errorf("clip %v report = %+v", tc.args, g)
		}
		var names []string
		for _, e := range glbClipEvents(t, rig, r.Clip) {
			if !slices.Contains(names, e.Name) {
				names = append(names, e.Name)
			}
		}
		for _, want := range tc.events {
			if !slices.Contains(names, want) {
				t.Errorf("clip %v: events %v lack %s", tc.args, names, want)
			}
		}
	}
}

func TestClipTraversalFromNavlink(t *testing.T) {
	rig := traversalRig(t)
	links := filepath.Join("testdata", "traversal.navlinks.json")
	for _, tc := range []struct {
		op      string
		clips   []string
		links   [][]int
		heights []float64
		skipped bool
	}{
		{"vault", []string{"vault_60cm", "vault_90cm"}, [][]int{{1, 2}, {3}}, []float64{0.6, 0.9}, false},
		{"mantle", []string{"mantle_100cm", "mantle_150cm"}, [][]int{{4, 5}, {6}}, []float64{1, 1.5}, true},
	} {
		code, r := clitest3.ClipOn(t, rig, tc.op, "-from-navlink", links, "-springs", "off")
		if code != clicore.ExitOK {
			t.Fatalf("clip %s -from-navlink: exit %d %s", tc.op, code, r.Error)
		}
		var got []string
		for i, tr := range r.Traversals {
			got = append(got, tr.Clip)
			if i < len(tc.links) && !slices.Equal(tr.Links, tc.links[i]) {
				t.Errorf("%s links = %v, want %v", tr.Clip, tr.Links, tc.links[i])
			}
			if tr.HandError > 1e-3 || tr.PlantError > 1e-3 {
				t.Errorf("%s hand error %g, plant error %g", tr.Clip, tr.HandError, tr.PlantError)
			}
		}
		if !slices.Equal(got, tc.clips) {
			t.Fatalf("clip %s -from-navlink made %v, want %v", tc.op, got, tc.clips)
		}
		for i, tr := range r.Traversals {
			if want := tc.heights[i]; math.Abs(tr.ObstacleHeight-want) > 1e-6 {
				t.Errorf("%s obstacle height %g, want %g", tr.Clip, tr.ObstacleHeight, want)
			}
		}
		names := clipNames(t, rig)
		for _, c := range tc.clips {
			if !slices.Contains(names, c) {
				t.Errorf("%s lacks %s: %v", rig, c, names)
			}
		}
		warned := slices.ContainsFunc(r.Diagnostics, func(d diag.Diagnostic) bool {
			return d.Code == diag.CodeAnimUnsupported && strings.Contains(d.Message, "links 7")
		})
		if warned != tc.skipped {
			t.Errorf("clip %s: warned of the unreachable link 7: %v, want %v (%+v)", tc.op, warned, tc.skipped, r.Diagnostics)
		}
	}
}

func TestClipTraversalFlags(t *testing.T) {
	rig := filepath.Join(t.TempDir(), "rig.glb")
	links := filepath.Join("testdata", "traversal.navlinks.json")
	for _, tc := range []struct {
		args []string
		msg  string
	}{
		{[]string{"vault", "-height-bucket", "0.2", rig}, "needs -from-navlink"},
		{[]string{"vault", "-from-navlink", links, "-obstacle-height", "1", rig}, "does not take -obstacle-height"},
		{[]string{"mantle", "-from-navlink", links, "-name", "m", rig}, "does not take -name"},
		{[]string{"vault", "-from-navlink", links, "-height-bucket", "0", rig}, "-height-bucket must be"},
		{[]string{"ledge_hang", "-from-navlink", links, rig}, "does not take -from-navlink"},
		{[]string{"vault", "-obstacle-depth", "-1", rig}, "-obstacle-depth must be positive"},
		{[]string{"mantle", "-side", "left", rig}, "does not take -side"},
	} {
		code, st, stderr := clitest1.RunCapture(t, append([]string{"clip"}, tc.args...)...)
		if code != clicore.ExitUsage || !strings.Contains(st+stderr, tc.msg) {
			t.Errorf("clip %v: exit %d\n%s%s\nwant a usage error mentioning %q", tc.args, code, st, stderr, tc.msg)
		}
	}
}

// glbClipEvents returns the events of the clip name in the .glb at path.
func glbClipEvents(t *testing.T, path, name string) []anim3d.ClipEvent {
	t.Helper()
	doc := clitest1.LoadDoc(t, path)
	for i, a := range doc.Animations {
		if a.Name == name {
			c, err := anim3d.ClipFromGLTF(doc, i)
			if err != nil {
				t.Fatal(err)
			}
			return c.Events
		}
	}
	t.Fatalf("%s has no clip %q", path, name)
	return nil
}

// clipNames returns the names of the clips in the .glb at path.
func clipNames(t *testing.T, path string) []string {
	t.Helper()
	var names []string
	for _, a := range clitest1.LoadDoc(t, path).Animations {
		names = append(names, a.Name)
	}
	return names
}
