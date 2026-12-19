package clitests12

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

type bedrockGeo struct {
	FormatVersion string `json:"format_version"`
	Geometry      []struct {
		Description struct {
			Identifier    string `json:"identifier"`
			TextureWidth  int    `json:"texture_width"`
			TextureHeight int    `json:"texture_height"`
		} `json:"description"`
		Bones []struct {
			Name   string     `json:"name"`
			Parent string     `json:"parent"`
			Pivot  [3]float64 `json:"pivot"`
			Cubes  []struct {
				Origin [3]float64 `json:"origin"`
				Size   [3]float64 `json:"size"`
			} `json:"cubes"`
		} `json:"bones"`
	} `json:"minecraft:geometry"`
}

func readBedrockGeo(t *testing.T, path string) bedrockGeo {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var g bedrockGeo
	if err := json.Unmarshal(data, &g); err != nil || len(g.Geometry) != 1 {
		t.Fatalf("%s: %v\n%s", path, err, data)
	}
	return g
}

func TestCLIExportBedrockBox(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "crate.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, in, [][6]float32{{0, 0, 0, 0.5, 0.25, 0.75}})
	out := filepath.Join(dir, "out", "crate.geo.json")
	code, stdout, stderr := clitest1.RunCapture(t, "export", in, "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("export: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc clibakemaps.ExportResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil || !doc.OK || doc.Bedrock == nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if doc.Bedrock.Cubes != 1 || doc.Bedrock.BoxCubes != 1 || doc.Bedrock.Identifier != "geometry.crate" {
		t.Fatalf("report %+v", doc.Bedrock)
	}
	g := readBedrockGeo(t, out)
	var cubes int
	for _, b := range g.Geometry[0].Bones {
		for _, c := range b.Cubes {
			cubes++
			// glTF's front at +Z is the entity's front at the file's -Z.
			if c.Origin != [3]float64{0, 0, -12} || c.Size != [3]float64{8, 4, 12} {
				t.Fatalf("cube origin %v size %v, want [0 0 -12] and [8 4 12]", c.Origin, c.Size)
			}
		}
	}
	if cubes != 1 {
		t.Fatalf("%d cubes", cubes)
	}
	f, err := os.Open(filepath.Join(dir, "out", "crate.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != g.Geometry[0].Description.TextureWidth || b.Dy() != g.Geometry[0].Description.TextureHeight {
		t.Fatalf("texture %v, description says %dx%d", b, g.Geometry[0].Description.TextureWidth, g.Geometry[0].Description.TextureHeight)
	}
	if _, err := os.Stat(filepath.Join(dir, "out", "crate.animation.json")); !os.IsNotExist(err) {
		t.Fatalf("a model without clips wrote animations: %v", err)
	}
}

func TestCLIExportBedrockRig(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "figure.glb")
	clitest4.WriteBedrockRigGLB(t, in)
	out := filepath.Join(dir, "figure.geo.json")
	code, stdout, stderr := clitest1.RunCapture(t, "export", in, "-o", out, "-bbmodel", "-identifier", "geometry.kiln_figure")
	if code != clicore.ExitOK {
		t.Fatalf("export: exit %d\n%s\n%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "animation.kiln_figure.swing") {
		t.Fatalf("stdout does not list the clip:\n%s", stdout)
	}
	g := readBedrockGeo(t, out)
	if g.Geometry[0].Description.Identifier != "geometry.kiln_figure" {
		t.Fatalf("identifier %q", g.Geometry[0].Description.Identifier)
	}
	bones := map[string]int{}
	for i, b := range g.Geometry[0].Bones {
		bones[b.Name] = i
	}
	bi, ok1 := bones["body"]
	ai, ok2 := bones["arm"]
	if !ok1 || !ok2 {
		t.Fatalf("bones %v", bones)
	}
	body, arm := g.Geometry[0].Bones[bi], g.Geometry[0].Bones[ai]
	// The arm on the figure's left, glTF's +X, is on the entity's left, the file's +X, as the vanilla player's leftArm is.
	if arm.Parent != "body" || arm.Pivot != [3]float64{4, 12, 0} || body.Pivot != [3]float64{0, 0, 0} {
		t.Fatalf("arm %+v body %+v", arm, body)
	}
	if len(body.Cubes) != 1 || len(arm.Cubes) != 1 {
		t.Fatalf("body has %d cubes, arm %d", len(body.Cubes), len(arm.Cubes))
	}
	if c := arm.Cubes[0]; c.Origin != [3]float64{4, 4, -1} || c.Size != [3]float64{2, 8, 2} {
		t.Fatalf("arm cube %+v", c)
	}
	data, err := os.ReadFile(filepath.Join(dir, "figure.animation.json"))
	if err != nil {
		t.Fatal(err)
	}
	var anim struct {
		Animations map[string]struct {
			Loop   bool    `json:"loop"`
			Length float64 `json:"animation_length"`
			Bones  map[string]struct {
				Rotation map[string][3]float64 `json:"rotation"`
			} `json:"bones"`
		} `json:"animations"`
	}
	if err := json.Unmarshal(data, &anim); err != nil {
		t.Fatal(err)
	}
	a, ok := anim.Animations["animation.kiln_figure.swing"]
	if !ok || !a.Loop || a.Length != 1 || len(a.Bones) != 1 {
		t.Fatalf("animation:\n%s", data)
	}
	// A turn of -60 degrees about glTF's X swings the arm forward, to +Z; turned to face north, it stays -60 about Bedrock's X, as the vanilla zombie's arms held forward are keyed at -90 (animation.zombie.attack_bare_hand).
	if r := a.Bones["arm"].Rotation["0.5"]; r != [3]float64{-60, 0, 0} {
		t.Fatalf("arm rotation at 0.5 s %v:\n%s", r, data)
	}
	proj, err := os.ReadFile(filepath.Join(dir, "figure.bbmodel"))
	if err != nil {
		t.Fatal(err)
	}
	var bb struct {
		Meta struct {
			Model string `json:"model_format"`
		} `json:"meta"`
		Elements   []json.RawMessage `json:"elements"`
		Animations []json.RawMessage `json:"animations"`
	}
	if err := json.Unmarshal(proj, &bb); err != nil || bb.Meta.Model != "bedrock" || len(bb.Elements) != 2 || len(bb.Animations) != 1 {
		t.Fatalf("bbmodel: %v %+v", err, bb.Meta)
	}
}

func TestCLIExportBedrockUsage(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "crate.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, in, [][6]float32{{0, 0, 0, 1, 1, 1}})
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-o", filepath.Join(dir, "a.glb"), "-cube-size", "2"}, "-cube-size applies only to a .geo.json output"},
		{[]string{"-o", filepath.Join(dir, "a.geo.json"), "-cube-size", "0"}, "-cube-size must be between"},
		{[]string{"-o", filepath.Join(dir, "a.geo.json"), "-quantize"}, "-quantize does not apply to a .geo.json output"},
		{[]string{"-o", filepath.Join(dir, "a.geo.json"), "-identifier", "Thing"}, "-identifier \"Thing\" must be geometry.<name>"},
	} {
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"export", in}, tc.args...)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Fatalf("%v: exit %d, want usage error %q\n%s\n%s", tc.args, code, tc.want, stdout, stderr)
		}
	}
}
