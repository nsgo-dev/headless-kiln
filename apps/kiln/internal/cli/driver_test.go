package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
)

// driverTestGLB writes a Head with morph targets blink and smile and a morphanim clip "talk" animating smile.
func driverTestGLB(t *testing.T, dir string) string {
	t.Helper()
	face, anim := filepath.Join(dir, "face.glb"), filepath.Join(dir, "talk.glb")
	manmTestWriteMorphGLB(t, face)
	if code, _, stderr := runCapture(t, "morphanim", face, "-target", "smile", "-clip", "talk", "-o", anim); code != ExitOK {
		t.Fatalf("morphanim: %d %s", code, stderr)
	}
	return anim
}

func TestDriverCLI(t *testing.T) {
	dir := t.TempDir()
	in := driverTestGLB(t, dir)
	file := filepath.Join(dir, "drivers.yaml")
	src := "- target: {node: Head, channel: \"morph:blink\"}\n  expression: 1 - w\n  variables:\n    - {name: w, type: single_prop, node: Head, channel: \"morph:smile\"}\n"
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var outs [2][]byte
	for i := range outs {
		out := filepath.Join(dir, "out.glb")
		code, stdout, stderr := runCapture(t, "driver", in, "-drivers", file, "-clip", "talk", "-o", out, "-json")
		if code != ExitOK {
			t.Fatalf("driver: %d %s", code, stderr)
		}
		var doc struct {
			OK      bool     `json:"ok"`
			Clip    string   `json:"clip"`
			Frames  int      `json:"frames"`
			Outputs []any    `json:"outputs"`
			Chans   []string `json:"channels"`
		}
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil || !doc.OK || doc.Clip != "talk" || doc.Frames < 2 || len(doc.Outputs) != 1 || len(doc.Chans) != 1 {
			t.Fatalf("json %s (%v)", stdout, err)
		}
		var err error
		if outs[i], err = os.ReadFile(out); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(outs[0], outs[1]) {
		t.Error("two runs differ")
	}
	doc, err := gltf.Load(outs[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	var moving bool
	for _, ch := range doc.Animations[0].Channels {
		if ch.Path != gltf.PathWeights {
			continue
		}
		for k := range ch.Times {
			blink, smile := ch.Values[2*k], ch.Values[2*k+1]
			if math.Abs(float64(blink+smile)-1) > 1e-5 {
				t.Errorf("key %d: blink %v, smile %v, want them to sum to 1", k, blink, smile)
			}
			moving = moving || smile > 0.1
		}
	}
	if !moving {
		t.Error("the smile weight never moves")
	}
}

func TestDriverCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in := driverTestGLB(t, dir)
	out := filepath.Join(dir, "out.glb")
	bad := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(bad, []byte("drivers:\n  - target: {node: Head, channel: loc_x}\n    expression: nope + 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"driver", in, "-o", out},
		{"driver", in, "-driver", "Head/loc_x = 1"},
		{"driver", in, "-o", out, "-driver", "Head/morph:blink = 1 - x; w = single_prop:Head/morph:smile"},
		{"driver", in, "-o", out, "-driver", "Head/morph:blink = (1 - w; w = single_prop:Head/morph:smile"},
		{"driver", in, "-o", out, "-driver", "Head/morph:blink = w; w = sideways:Head/loc_x"},
		{"driver", in, "-o", out, "-drivers", bad},
		{"driver", in, "-o", out, "-fps", "-1", "-driver", "Head/loc_x = 1"},
	} {
		if code, _, stderr := runCapture(t, args...); code != ExitUsage {
			t.Errorf("%v = %d, want ExitUsage; stderr=%s", args, code, stderr)
		}
	}
	code, stdout, _ := runCapture(t, "driver", in, "-o", out, "-json", "-driver", "Head/loc_x = d; d = distance:Head,Tail")
	var doc result
	if code != ExitFailed || json.Unmarshal([]byte(stdout), &doc) != nil || doc.OK || doc.Error == "" {
		t.Errorf("unknown node: %d %s", code, stdout)
	}
}
