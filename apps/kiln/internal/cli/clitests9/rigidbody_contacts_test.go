package clitests9

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

const rigidContactScene = `version: 4
name: Drop
layers:
  - name: main
    objects:
      - id: crate
        "y": 1.75
        mesh: box
`

func TestRigidbodyContactEventsReachClipAndEngines(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "drop.scene.yaml")
	clitest2.WriteFile(t, scenePath, rigidContactScene)
	bodies := clitest3.WriteRigidBodies(t, dir, "bodies:\n  - match: crate\n    shape: box\n    surface: wood\n")
	args := []string{scenePath, "-bodies", bodies, "-ground", "-ground-surface", "concrete", "-frames", "48", "-contact-events"}

	for _, engine := range animimport.Engines {
		out := filepath.Join(dir, engine, "drop.glb")
		doc := clitest4.RunRigidbody(t, append(args, "-o", out, "-events-sidecar", engine)...)
		c := doc.Contacts
		if c == nil || len(c.Events) != 1 {
			t.Fatalf("%s: want one contact event, got %+v", engine, c)
		}
		e := c.Events[0]
		if want := math.Sqrt(2 * 9.81 * 1.25); e.A != "crate" || e.B != "ground" || e.SurfaceA != "wood" || e.SurfaceB != "concrete" || math.Abs(e.Speed-want)/want > 0.02 {
			t.Fatalf("%s: unexpected event %+v", engine, e)
		}
		if doc.Bodies[0].Surface != "wood" {
			t.Fatalf("%s: body surface %q", engine, doc.Bodies[0].Surface)
		}

		gdoc, _ := clitest3.RigidClip(t, out, "rigidbody")
		clips, err := animimport.EngineClipsFromGLTF(gdoc)
		if err != nil {
			t.Fatal(err)
		}
		ev := clips[len(clips)-1].Events
		if len(ev) != 1 || ev[0].Name != "contact" || ev[0].Payload != "wood|concrete" || ev[0].Data["a"] != "crate" || ev[0].Data["speed"] != e.Speed {
			t.Fatalf("%s: clip events %+v", engine, ev)
		}

		if len(doc.Sidecars) == 0 {
			t.Fatalf("%s: no sidecar written", engine)
		}
		raw, err := os.ReadFile(doc.Sidecars[0])
		if err != nil {
			t.Fatal(err)
		}
		side := string(raw)
		for _, want := range []string{"contact", "wood|concrete", strconv.FormatFloat(e.Speed, 'f', -1, 64)} {
			if !strings.Contains(side, want) {
				t.Errorf("%s sidecar %s lacks %q:\n%s", engine, doc.Sidecars[0], want, side)
			}
		}
		if engine != animimport.EngineUnity && !strings.Contains(side, "crate") {
			t.Errorf("%s sidecar lacks the body names:\n%s", engine, side)
		}
	}

	// Two bakes write the same bytes.
	a, b := filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")
	clitest4.RunRigidbody(t, append(args, "-o", a)...)
	clitest4.RunRigidbody(t, append(args, "-o", b)...)
	ra, _ := os.ReadFile(a)
	rb, _ := os.ReadFile(b)
	if len(ra) == 0 || !bytes.Equal(ra, rb) {
		t.Fatal("contact event bakes are not deterministic")
	}
}

func TestRigidbodyContactUsageErrors(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "drop.scene.yaml")
	clitest2.WriteFile(t, scenePath, rigidContactScene)
	for _, args := range [][]string{
		{"rigidbody", scenePath, "-contact-min-speed", "1"},
		{"rigidbody", scenePath, "-contact-window", "0.5"},
		{"rigidbody", scenePath, "-contact-max-per-frame", "2"},
		{"rigidbody", scenePath, "-ground-surface", "stone"},
		{"rigidbody", scenePath, "-contact-events", "-contact-min-speed", "-1"},
		{"rigidbody", scenePath, "-contact-events", "-contact-window", "-1"},
		{"rigidbody", scenePath, "-contact-events", "-contact-max-per-frame", "-1"},
		{"rigidbody", scenePath, "-contact-events", "-ground", "-ground-surface", "Stone"},
		{"rigidbody", scenePath, "-events-sidecar", "maya"},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: want exit %d, got %d", args, clicore.ExitUsage, code)
		}
	}
}
