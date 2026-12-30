package cmdg

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func runGround(t *testing.T, args ...string) groundResult {
	t.Helper()
	var out, errOut bytes.Buffer
	if code := Run(append([]string{"ground", "-size", "6", "-texture", "256", "-json"}, args...), strings.NewReader(""), &out, &errOut); code != ExitOK {
		t.Fatalf("ground %v exits %d: %s%s", args, code, out.String(), errOut.String())
	}
	var doc groundResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestGroundStandsProps(t *testing.T) {
	dir := t.TempDir()
	hut, ground := filepath.Join(dir, "hut.glb"), filepath.Join(dir, "ground.glb")
	var out, errOut bytes.Buffer
	if code := Run([]string{"greenhouse", "-o", hut}, strings.NewReader(""), &out, &errOut); code != ExitOK {
		t.Fatal(errOut.String())
	}
	flags := []string{"-relief", "0.5", "-prop", hut + "@0,0.5,30,0.2", "-prop", hut + "@-2,-2,0,0.1"}
	doc := runGround(t, append(flags, "-at", "0,0.5;-2,-2", "-at", "99,0", "-o", ground)...)
	if len(doc.Props) != 2 || doc.Props[0].Name == doc.Props[1].Name || doc.Placed["stones"] == 0 || len(doc.Clearings) != 1 {
		t.Fatalf("result %+v", doc)
	}
	if len(doc.Heights) != 3 || doc.Heights[2].Height != nil {
		t.Fatalf("heights %+v, want two and none off the ground", doc.Heights)
	}
	for i, p := range doc.Props {
		// The hut stands on its own zero, a hair below the ground there.
		if gap := p.Position[1] - *doc.Heights[i].Height; gap > 0.0002 || gap < -0.04 {
			t.Errorf("%s stands %.4f m above the ground", p.Name, gap)
		}
	}
	raw, err := os.ReadFile(ground)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, n := range g.Nodes {
		have[n.Name] = true
	}
	for _, n := range []string{"ground", "ground_sides", "ground_grass", "ground_stones", "hut"} {
		if !have[n] {
			t.Errorf("no node %s among %v", n, have)
		}
	}
	runGround(t, append(flags, "-o", ground)...)
	if again, _ := os.ReadFile(ground); !bytes.Equal(raw, again) {
		t.Error("two runs wrote different files")
	}
	asked := runGround(t, append(flags, "-at", "0,0.5")...)
	if asked.File != "" || math.Abs(*asked.Heights[0].Height-*doc.Heights[0].Height) > 1e-9 {
		t.Errorf("asking alone gives %+v, building gave %+v", asked.Heights, doc.Heights[0])
	}
}

func TestGroundUsage(t *testing.T) {
	out := filepath.Join(t.TempDir(), "g.glb")
	for _, args := range [][]string{
		{}, {"-o", "g.obj"}, {"-o", out, "-size", "0"}, {"-o", out, "-size", "4x"}, {"-o", out, "-biome", "moon"}, {"-o", out, "-edge", "torn"},
		{"-o", out, "-clearing", "1,2"}, {"-o", out, "-path", "1,2"}, {"-o", out, "-texture", "300"}, {"-o", out, "-stones", "-1"},
		{"-o", out, "-prop", "x.glb"}, {"-o", out, "-prop", "x.glb@1"}, {"-at", "1"}, {"-o", out, "hut.glb"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"ground"}, args...), strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Errorf("ground %v exits %d, want %d", args, code, ExitUsage)
		}
	}
}
