package clitests12

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

type vweightDoc struct {
	OK                bool    `json:"ok"`
	Error             string  `json:"error"`
	File              string  `json:"file"`
	Affected          int     `json:"affected"`
	Changed           int     `json:"changed"`
	Added             int     `json:"added"`
	Members           int     `json:"members"`
	Pruned            int     `json:"pruned"`
	MaxInfluences     int     `json:"maxInfluences"`
	MaxWeightSumError float64 `json:"maxWeightSumError"`
	MinWeight         float64 `json:"minWeight"`
	MaxWeight         float64 `json:"maxWeight"`
}

func runVWeight(t *testing.T, args ...string) (int, vweightDoc, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"vweight"}, args...), nil, &stdout, &stderr)
	var doc vweightDoc
	if code != clicore.ExitUsage {
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("json: %v\n%s\n%s", err, stdout.String(), stderr.String())
		}
	}
	return code, doc, stderr.String()
}

func TestVWeightCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "rig.glb")
	glb := clitest2.BuildRigCheckTestGLB(t,
		[][4]uint16{{0, 1, 2, 3}, {0, 1, 0, 0}, {1, 0, 0, 0}},
		[][4]float32{{0.25, 0.25, 0.25, 0.25}, {0.5, 0.5, 0, 0}, {1, 0, 0, 0}},
		[]string{"Root", "Spine", "Chest", "Head", "Tail"},
	)
	if err := os.WriteFile(in, glb, 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("edit adds a joint and stays normalized", func(t *testing.T) {
		out := filepath.Join(dir, "edit.glb")
		code, doc, stderr := runVWeight(t, "edit", in, "-vgroup", "joint:Tail", "-default", "0.4", "-add-threshold", "0.1", "-o", out, "-json")
		if code != clicore.ExitOK || !doc.OK {
			t.Fatalf("exit %d: %+v %s", code, doc, stderr)
		}
		if doc.Added != 3 || doc.Members != 3 || doc.Pruned != 1 || doc.MaxInfluences > 4 || doc.MaxWeightSumError > 1e-6 {
			t.Fatalf("report %+v", doc)
		}
		sc, _, err := climesh.LoadMeshInput(out)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range sc.Built.Drawables {
			for _, p := range d.Parts {
				if p.Skin == nil {
					continue
				}
				for v, w := range p.Skin.Weights {
					n := 0
					for _, x := range [4]float32{w.X, w.Y, w.Z, w.W} {
						if x > 0 {
							n++
						}
					}
					if s := float64(w.X + w.Y + w.Z + w.W); math.Abs(s-1) > 1e-5 || n > 4 {
						t.Fatalf("vertex %d weights %v", v, w)
					}
				}
			}
		}

		// The same run writes the same bytes.
		again := filepath.Join(dir, "edit-again.glb")
		if code, _, _ := runVWeight(t, "edit", in, "-vgroup", "joint:Tail", "-default", "0.4", "-add-threshold", "0.1", "-o", again, "-json"); code != clicore.ExitOK {
			t.Fatal(code)
		}
		a, _ := os.ReadFile(out)
		b, _ := os.ReadFile(again)
		if !bytes.Equal(a, b) {
			t.Fatal("vweight output is not deterministic")
		}
	})

	t.Run("mix and proximity write color channels", func(t *testing.T) {
		out := filepath.Join(dir, "mix.glb")
		code, doc, stderr := runVWeight(t, "mix", in, "-vgroup", "color:r", "-vgroup-b", "joint:Root", "-mix-mode", "multiply", "-mix-set", "all", "-o", out, "-json")
		if code != clicore.ExitOK || doc.Affected != 3 {
			t.Fatalf("exit %d: %+v %s", code, doc, stderr)
		}
		if doc.MinWeight != 0 || doc.MaxWeight != 0.5 || doc.Members != 3 {
			t.Fatalf("mix weights %+v", doc)
		}
		out = filepath.Join(dir, "prox.glb")
		code, doc, stderr = runVWeight(t, "proximity", in, "-vgroup", "color:g", "-target", "Head", "-min-dist", "1", "-max-dist", "0", "-falloff", "smooth", "-o", out, "-json")
		if code != clicore.ExitOK || doc.Affected != 3 || !doc.OK {
			t.Fatalf("exit %d: %+v %s", code, doc, stderr)
		}
	})

	t.Run("groups file", func(t *testing.T) {
		groups := filepath.Join(dir, "g.modifiers.yaml")
		if err := os.WriteFile(groups, []byte("vertexGroups:\n  all: {type: sphere, radius: 10}\nmodifiers: []\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		code, doc, stderr := runVWeight(t, "edit", in, "-vgroup", "joint:Spine", "-falloff", "sharp", "-mask", "group:all", "-mask-factor", "0.5", "-groups", groups, "-o", filepath.Join(dir, "g.glb"), "-json")
		if code != clicore.ExitOK || doc.Changed != 2 {
			t.Fatalf("exit %d: %+v %s", code, doc, stderr)
		}
	})

	t.Run("human summary", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run([]string{"vweight", "edit", in, "-vgroup", "joint:Root", "-invert", "-o", filepath.Join(dir, "h.glb")}, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("exit %d: %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "edit joint:Root") {
			t.Fatalf("summary %q", stdout.String())
		}
	})

	t.Run("missing joint fails with json", func(t *testing.T) {
		code, doc, _ := runVWeight(t, "edit", in, "-vgroup", "joint:Nope", "-o", filepath.Join(dir, "x.glb"), "-json")
		if code != clicore.ExitFailed || doc.OK || !strings.Contains(doc.Error, "Nope") {
			t.Fatalf("exit %d: %+v", code, doc)
		}
	})

	t.Run("usage errors", func(t *testing.T) {
		o := filepath.Join(dir, "bad.glb")
		for name, args := range map[string][]string{
			"no op":              {in, "-vgroup", "joint:Root", "-o", o},
			"bad op":             {"blur", in, "-vgroup", "joint:Root", "-o", o},
			"no group":           {"edit", in, "-o", o},
			"bad channel":        {"edit", in, "-vgroup", "uv:0", "-o", o},
			"bad falloff":        {"edit", in, "-vgroup", "joint:Root", "-falloff", "wobbly", "-o", o},
			"curve no points":    {"edit", in, "-vgroup", "joint:Root", "-falloff", "curve", "-o", o},
			"bad curve":          {"edit", in, "-vgroup", "joint:Root", "-falloff", "curve", "-curve", "0.5:0,0.2:1", "-o", o},
			"mix flag on edit":   {"edit", in, "-vgroup", "joint:Root", "-mix-mode", "add", "-o", o},
			"edit flag on mix":   {"mix", in, "-vgroup", "joint:Root", "-vgroup-b", "color:r", "-add-threshold", "0.5", "-o", o},
			"bad mix mode":       {"mix", in, "-vgroup", "joint:Root", "-vgroup-b", "color:r", "-mix-mode", "screen", "-o", o},
			"and without b":      {"mix", in, "-vgroup", "joint:Root", "-o", o},
			"no target":          {"proximity", in, "-vgroup", "joint:Root", "-o", o},
			"bad mode":           {"proximity", in, "-vgroup", "joint:Root", "-target", "Head", "-mode", "near", "-o", o},
			"nearest on object":  {"proximity", in, "-vgroup", "joint:Root", "-target", "Head", "-nearest", "face", "-o", o},
			"negative dist":      {"proximity", in, "-vgroup", "joint:Root", "-target", "Head", "-min-dist", "-1", "-o", o},
			"mask factor":        {"edit", in, "-vgroup", "joint:Root", "-mask-factor", "2", "-o", o},
			"max influences":     {"edit", in, "-vgroup", "joint:Root", "-max-influences", "5", "-o", o},
			"seed not random":    {"edit", in, "-vgroup", "joint:Root", "-seed", "3", "-o", o},
			"group without file": {"edit", in, "-vgroup", "joint:Root", "-mask", "group:x", "-o", o},
			"obj output":         {"edit", in, "-vgroup", "joint:Root", "-o", filepath.Join(dir, "bad.obj")},
		} {
			if code, _, stderr := runVWeight(t, args...); code != clicore.ExitUsage {
				t.Errorf("%s: exit %d, want usage (%s)", name, code, stderr)
			}
		}
	})
}

func TestVWeightSpecFlagNames(t *testing.T) {
	err := scenevertex.ValidateVWeightSpec(scenevertex.VWeightSpec{Op: scenevertex.VWeightEdit, Group: "joint:A", GroupB: "joint:B"})
	if err == nil || !strings.Contains(clitexpack.VweightFlagNames(err), "-vgroup-b") {
		t.Fatalf("got %v", err)
	}
}
