package clitests9

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
)

// TestRigSpiderBoneMap rigs a box spider, eight L-shaped legs off a box body, with -template spider and -map-out, and reads the bone map back as a valid custom profile mapping every bone; -segments goes only with a serpent.
func TestRigSpiderBoneMap(t *testing.T) {
	dir := t.TempDir()
	boxes := [][2][3]float64{{{-0.06, 0.06, -0.15}, {0.06, 0.16, 0.12}}}
	for _, z := range []float64{0.09, 0.03, -0.03, -0.09} {
		for _, s := range []float64{1, -1} {
			arm := [2][3]float64{{0.05, 0.1, z - 0.012}, {0.2, 0.124, z + 0.012}}
			post := [2][3]float64{{0.176, 0, z - 0.012}, {0.2, 0.124, z + 0.012}}
			for _, bx := range []*[2][3]float64{&arm, &post} {
				if s < 0 {
					bx[0][0], bx[1][0] = -bx[1][0], -bx[0][0]
				}
			}
			boxes = append(boxes, arm, post)
		}
	}
	obj := filepath.Join(dir, "spider.obj")
	clitest2.WriteBoxesOBJ(t, obj, boxes)
	mapFile := filepath.Join(dir, "spider.bonemap.yaml")
	_, rr := clitest4.RigModel(t, dir, obj, "-template", "spider", "-voxels", "64", "-map-out", mapFile)
	if rr.Template != "spider" || rr.BoneMap != mapFile || len(rr.Bones) != len(autorig.TemplateBones("spider")) {
		t.Fatalf("template %q, bone map %q, %d bones", rr.Template, rr.BoneMap, len(rr.Bones))
	}
	data, err := os.ReadFile(mapFile)
	if err != nil {
		t.Fatal(err)
	}
	m, err := anim3d.DecodeBoneMap(data)
	if err != nil {
		t.Fatal(err)
	}
	p, err := m.ResolveProfile()
	if err != nil || p.Name != "spider" || len(p.Roles) != len(rr.Bones) || p.Roles[0].Name != "Thorax" || p.Roles[0].Parent != "" {
		t.Fatalf("profile %+v, %v", p, err)
	}
	for _, b := range rr.Bones {
		if m.Bones[b.Name] != b.Name {
			t.Errorf("role %s maps to %q", b.Name, m.Bones[b.Name])
		}
	}
	if code, _, _ := clitest1.RunCapture(t, "rig", obj, "-template", "spider", "-segments", "5"); code != clicore.ExitUsage {
		t.Errorf("-segments with -template spider: exit %d, want a usage error", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "rig", obj, "-template", "serpent", "-segments", "50"); code != clicore.ExitUsage {
		t.Errorf("-segments 50: exit %d, want a usage error", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "rig", obj, "-map-out", "x.json"); code != clicore.ExitUsage {
		t.Errorf("-map-out x.json: exit %d, want a usage error", code)
	}
}
