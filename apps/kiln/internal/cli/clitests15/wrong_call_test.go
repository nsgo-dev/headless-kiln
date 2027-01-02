package clitests15

import (
	"image"
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
)

// wrongCallInputs works in a new directory holding cube.glb, in.png, walk.glb, a rig with the clip walk, and two.glb, that rig with two clips.
func wrongCallInputs(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	clitest3.WriteTestGLB(t, "cube.glb", "block", clitest1.MakeCLISharpCube(1), nil)
	clikittest.WriteNRGBA(t, "in.png", clikittest.Sprite(64, 32, true))
	clitest4.WritePlantedWalkGLB(t, "walk.glb")
	if code, _, stderr := clitest1.RunCapture(t, "animsplit", "walk.glb", "-ranges", "first:0-0.5,second:0.5-1", "-o", "two.glb"); code != clicore.ExitOK {
		t.Fatalf("animsplit: exit %d, %s", code, stderr)
	}
}

// refused runs each call, whose text is split at spaces, and fails the test unless it exits 2 saying want and leaves nothing named out.
func refused(t *testing.T, calls [][2]string) {
	t.Helper()
	for _, c := range calls {
		code, _, stderr := clitest1.RunCapture(t, strings.Fields(c[0])...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, c[1]) {
			t.Errorf("kiln %s: exit %d, %q; want a usage error with %q", c[0], code, stderr, c[1])
		}
		ents, err := os.ReadDir(".")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range ents {
			if strings.HasPrefix(e.Name(), "out") {
				t.Errorf("kiln %s wrote %s", c[0], e.Name())
			}
		}
	}
}

// TestWrongClipIsUsage names a clip the model does not have, and leaves out -clip where the model has two: both are wrong calls in every command that plays or edits a clip.
func TestWrongClipIsUsage(t *testing.T) {
	wrongCallInputs(t)
	refused(t, [][2]string{
		{"animadd walk.glb -base-clip zz -o out.glb", `clip "zz"`},
		{"animadd walk.glb -ref-clip zz -o out.glb", `clip "zz"`},
		{"animcompress walk.glb -clip zz -o out.glb", `clip "zz"`},
		{"animfilter walk.glb -clip zz -o out.glb", `clip "zz"`},
		{"animloop walk.glb -clip zz -o out.glb", `clip "zz"`},
		{"animpose two.glb -o out.glb", "2 clips"},
		{"animpose walk.glb -clip zz -o out.glb", `clip "zz"`},
		{"animreverse walk.glb -clip zz -o out.glb", `clip "zz"`},
		{"animscale walk.glb -clip zz -pos-scale 2 -o out.glb", `clip "zz"`},
		{"animstat walk.glb -clip zz", `clip "zz"`},
		{"animtraj two.glb -o out.json", "2 clips"},
		{"animtraj walk.glb -clip zz -o out.json", `clip "zz"`},
		{"animtrim walk.glb -clip zz -start 0 -end 0.5 -o out.glb", `clip "zz"`},
		{"bvh walk.glb -clip zz -o out.bvh", `clip "zz"`},
		{"frames walk.glb -clip zz -o out", `clip "zz"`},
		{"meshcache export two.glb -o out.pc2", "2 "},
		{"meshcache export walk.glb -clip zz -o out.pc2", `clip "zz"`},
		{"pose bake two.glb -t 0.1 -o out.glb", "2 clips"},
		{"pose bake walk.glb -clip zz -t 0.1 -o out.glb", `clip "zz"`},
		{"rigidbody walk.glb -source-clip zz -o out.glb", `clip "zz"`},
		{"corrective walk.glb -clip zz -all -o out.glb", `clip "zz"`},
		{"rootmotion walk.glb -clip zz -o out.glb", `clip "zz"`},
		{"simbones two.glb -o out.glb", "2 embedded"},
		{"smear two.glb -o out.glb", "2 clips"},
		{"sprite walk.glb -clip zz -o out.png", `clip "zz"`},
		{"vat walk.glb -clip zz -o out", `clip "zz"`},
	})
}

// TestWrongChoiceNamesTheFlag gives a choice that does not exist to the flags whose error named another flag or none, or that exited 1.
func TestWrongChoiceNamesTheFlag(t *testing.T) {
	wrongCallInputs(t)
	refused(t, [][2]string{
		{"animcompress walk.glb -channels zz -o out.glb", "-channels: invalid channel"},
		{"animsmooth walk.glb -channels zz -o out.glb", "-channels"},
		{"animsnap walk.glb -channels zz -o out.glb", "-channels: invalid channel"},
		{"camera cube.glb -preset zz -o out.yaml", `-preset: unknown camera preset "zz"`},
		{"collision cube.glb -mode zz -o out.glb", "-mode: want hull"},
		{"daylight -biome zz -o out.json", `-biome: unknown daylight biome "zz"`},
		{"emitter -shape zz -o out.json", `-shape "zz": want `},
		{"emitter -style zz -o out.json", `-style "zz": want `},
		{"ibl -sky-preset zz -irradiance out.hdr", "-sky-preset: "},
		{"lighting cube.glb -style zz -o out.yaml", `-style: unknown lighting rig style "zz"`},
		{"mood a.scene.yaml -preset zz -o out.yaml", `-preset: unknown mood preset "zz"`},
		{"sky -preset zz -o out.hdr", "-preset: "},
		{"terrain -style zz -o out.glb", `-style: unknown terrain style "zz"`},
	})
}

// TestEmptyEditIsUsage gives an editing command no edit, or one that only another mode reads: neither writes a copy of the input as if it were edited.
func TestEmptyEditIsUsage(t *testing.T) {
	wrongCallInputs(t)
	const none = "nothing to change: pass "
	refused(t, [][2]string{
		{"animoffset walk.glb -o out.glb", none},
		{"animscale walk.glb -o out.glb", none},
		{"animshift walk.glb -o out.glb", none},
		{"extrude -style voxel -o out.glb", "-style needs -image"},
		{"extrude -pivot center -o out.glb", "-pivot needs -image"},
		{"lattice cube.glb -o out.glb", none},
		{"texchannel in.png -o out.png", none},
		{"texchannelmix in.png -o out.png", none},
		{"texcolorgrade in.png -o out.png", none},
		{"texcolorize in.png -o out.png", none},
		{"texcolorize in.png -target-saturation 0.5 -o out.png", "-target-saturation needs -mode colorize"},
		{"texlevels in.png -o out.png", none},
		{"texrotate in.png -o out.png", "nothing to change: pass -angle"},
	})
}

// TestModelClipHints asks for a moment of a model without naming a clip, and for a clip it does not have: the error names the model's clips and how to show them.
func TestModelClipHints(t *testing.T) {
	wrongCallInputs(t)
	const moment, frames = "-anim walk -t <seconds>", "kiln frames -clip walk walk.glb"
	var calls [][2]string
	for _, call := range []string{"render", "views", "showcase"} {
		for _, want := range []string{"-t needs -anim", "clips walk", moment, frames} {
			calls = append(calls, [2]string{call + " walk.glb -t 0.5 -o out.png", want})
		}
		for _, want := range []string{"there is no run", moment, frames} {
			calls = append(calls, [2]string{call + " walk.glb -anim run -t 0.5 -o out.png", want})
		}
		calls = append(calls, [2]string{call + " cube.glb -t 0.5 -o out.png", "-t needs -anim: without an animation nothing moves"})
	}
	calls = append(calls, [2]string{"render walk.glb -anim walk -t 100 -o out.png", "past the end of walk"})
	refused(t, calls)
}

// TestModelClipAsAnim renders two moments of a model's own clip by the clip's name, seen from the side: with the feet apart and with the legs passing each other.
func TestModelClipAsAnim(t *testing.T) {
	walk := walkingBody(t)
	at := func(seconds string) *image.NRGBA {
		t.Helper()
		out := "walk-" + seconds + ".png"
		runOK(t, "render", walk, "-view", "left", "-size", "96", "-device", "cpu", "-anim", "walk", "-t", seconds, "-o", out)
		return clikittest.ReadNRGBA(t, out)
	}
	apart, passing := at("0"), at("0.25")
	moved := 0
	for i := 0; i < len(apart.Pix); i += 4 {
		if d := int(apart.Pix[i]) - int(passing.Pix[i]); d > 16 || d < -16 {
			moved++
		}
	}
	if least := len(apart.Pix) / 4 / 100; moved < least {
		t.Errorf("the walk moves %d pixels of the model, want at least %d", moved, least)
	}
}
