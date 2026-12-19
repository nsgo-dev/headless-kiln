package clitests4

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// driverTestGLB writes a Head with morph targets blink and smile and a morphanim clip "talk" animating smile.
func driverTestGLB(t *testing.T, dir string) string {
	t.Helper()
	face, anim := filepath.Join(dir, "face.glb"), filepath.Join(dir, "talk.glb")
	clitest2.ManmTestWriteMorphGLB(t, face)
	if code, _, stderr := clitest1.RunCapture(t, "morphanim", face, "-target", "smile", "-clip", "talk", "-o", anim); code != clicore.ExitOK {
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
		code, stdout, stderr := clitest1.RunCapture(t, "driver", in, "-drivers", file, "-clip", "talk", "-o", out, "-json")
		if code != clicore.ExitOK {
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
		{"driver", in, "-driver", "Head/loc_x = 1"},
		{"driver", in, "-o", out, "-bake=false", "-driver", "Head/loc_x = 1"},
		{"driver", in, "-o", out, "-driver", "Head/morph:blink = 1 - x; w = single_prop:Head/morph:smile"},
		{"driver", in, "-o", out, "-driver", "Head/morph:blink = (1 - w; w = single_prop:Head/morph:smile"},
		{"driver", in, "-o", out, "-driver", "Head/morph:blink = w; w = sideways:Head/loc_x"},
		{"driver", in, "-o", out, "-drivers", bad},
		{"driver", in, "-o", out, "-fps", "-1", "-driver", "Head/loc_x = 1"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v = %d, want ExitUsage; stderr=%s", args, code, stderr)
		}
	}
	for _, args := range [][]string{
		{"driver", in, "-o", out, "-json", "-driver", "Head/loc_x = d; d = distance:Head,Tail"},
		{"driver", in, "-o", out, "-json"},
	} {
		code, stdout, _ := clitest1.RunCapture(t, args...)
		var doc clicore.JSONResult
		if code != clicore.ExitFailed || json.Unmarshal([]byte(stdout), &doc) != nil || doc.OK || doc.Error == "" {
			t.Errorf("%v: %d %s", args, code, stdout)
		}
	}
}

func TestDriverCLIExport(t *testing.T) {
	dir := t.TempDir()
	in := driverTestGLB(t, dir)
	rule := "Head/morph:blink = 1 - w; w = single_prop:Head/morph:smile"
	stored, side := filepath.Join(dir, "stored.glb"), filepath.Join(dir, "drivers.json")
	if code, _, stderr := clitest1.RunCapture(t, "driver", in, "-driver", rule, "-bake=false", "-export-json", side, "-o", stored); code != clicore.ExitOK {
		t.Fatalf("export: %d %s", code, stderr)
	}
	var exp struct {
		Version int `json:"version"`
		Drivers []struct {
			Channel string  `json:"channel"`
			Program []any   `json:"program"`
			Rest    float64 `json:"rest"`
		} `json:"drivers"`
	}
	data, err := os.ReadFile(side)
	if err != nil || json.Unmarshal(data, &exp) != nil || exp.Version != 1 || len(exp.Drivers) != 1 || exp.Drivers[0].Channel != "morph:blink" || fmt.Sprint(exp.Drivers[0].Program) != "[1 $w -]" || exp.Drivers[0].Rest != 1 {
		t.Fatalf("sidecar %s (%v)", data, err)
	}
	inBytes, _ := os.ReadFile(in)
	storedDoc, err := gltf.Load(clitest1.MustRead(t, stored), nil)
	if err != nil {
		t.Fatal(err)
	}
	inDoc, _ := gltf.Load(inBytes, nil)
	if len(storedDoc.Animations[0].Channels) != len(inDoc.Animations[0].Channels) {
		t.Error("-bake=false changed the clip")
	}

	// Baking with no driver flags uses the stored drivers and matches baking the rule; without -export the output stores none.
	fromStored, fromRule := filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")
	if code, _, stderr := clitest1.RunCapture(t, "driver", stored, "-clip", "talk", "-o", fromStored); code != clicore.ExitOK {
		t.Fatalf("stored bake: %d %s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "driver", in, "-driver", rule, "-clip", "talk", "-o", fromRule); code != clicore.ExitOK {
		t.Fatalf("rule bake: %d %s", code, stderr)
	}
	a, _ := gltf.Load(clitest1.MustRead(t, fromStored), nil)
	b, _ := gltf.Load(clitest1.MustRead(t, fromRule), nil)
	for i := range b.Animations[0].Channels {
		if !slices.Equal(a.Animations[0].Channels[i].Values, b.Animations[0].Channels[i].Values) {
			t.Errorf("channel %d differs between the stored and the rule bake", i)
		}
	}
	if bytes.Contains(clitest1.MustRead(t, fromRule), []byte("kiln_drivers")) || !bytes.Contains(clitest1.MustRead(t, fromStored), []byte("kiln_drivers")) {
		t.Error("kiln_drivers written without -export, or lost by a bake")
	}
}
