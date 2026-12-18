package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/anim3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/autorig"
)

// writeBoxesOBJ writes boxes, each a min and max corner, as one .obj file.
func writeBoxesOBJ(t *testing.T, path string, boxes [][2][3]float64) {
	t.Helper()
	var b strings.Builder
	for n, bx := range boxes {
		for c := range 8 {
			p := bx[0]
			for a := range 3 {
				if c&(1<<a) != 0 {
					p[a] = bx[1][a]
				}
			}
			fmt.Fprintf(&b, "v %g %g %g\n", p[0], p[1], p[2])
		}
		o := n * 8
		for _, f := range [][4]int{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 4, 6, 2}, {1, 3, 7, 5}} {
			fmt.Fprintf(&b, "f %d %d %d %d\n", o+f[0]+1, o+f[1]+1, o+f[2]+1, o+f[3]+1)
		}
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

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
	writeBoxesOBJ(t, obj, boxes)
	mapFile := filepath.Join(dir, "spider.bonemap.yaml")
	_, rr := rigModel(t, dir, obj, "-template", "spider", "-voxels", "64", "-map-out", mapFile)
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
	if code, _, _ := runCapture(t, "rig", obj, "-template", "spider", "-segments", "5"); code != ExitUsage {
		t.Errorf("-segments with -template spider: exit %d, want a usage error", code)
	}
	if code, _, _ := runCapture(t, "rig", obj, "-template", "serpent", "-segments", "50"); code != ExitUsage {
		t.Errorf("-segments 50: exit %d, want a usage error", code)
	}
	if code, _, _ := runCapture(t, "rig", obj, "-map-out", "x.json"); code != ExitUsage {
		t.Errorf("-map-out x.json: exit %d, want a usage error", code)
	}
}
