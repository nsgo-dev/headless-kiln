package clitests13

import (
	"encoding/json"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// billboardSceneYAML returns an NSGo Game scene of one object drawing model, through material when it is not empty.
func billboardSceneYAML(model, material string, cullMargin float64) string {
	s := "version: 4\nname: Billboard impostor\nlayers:\n  - name: main\n    objects:\n      - id: subject\n        model: " + model + "\n"
	if material != "" {
		s += fmt.Sprintf("        material: %s\n        castShadow: \"off\"\n        extraCullMargin: %g\n", material, cullMargin)
	}
	return s
}

// loadBillboardScene writes yaml to path and builds the scene it describes.
func loadBillboardScene(t *testing.T, path, yaml string) *sceneclothedit1.Scene {
	t.Helper()
	if err := os.WriteFile(path, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	s, ds, err := sceneclothedit1.Load(path, scenecore2.LoadOptions{})
	if err != nil || s == nil || s.Built == nil {
		t.Fatalf("load %s: %v %v", path, err, ds)
	}
	return s
}

// raisedImpostorCamera returns the orthographic camera kiln billboard bakes along dir with, raised by tilt degrees toward its up axis about the bounding sphere's center, at aspect.
func raisedImpostorCamera(center math3d.Vec3, radius float32, dir math3d.Vec3, tilt, aspect float64) *scene3d.Camera {
	up := climesh.ImpostorOrthoCamera(center, radius, dir).Up()
	sin, cos := math.Sincos(tilt * math.Pi / 180)
	raised := dir.Norm().Scale(float32(cos)).Add(up.Scale(float32(sin))).Norm()
	dist := radius*2.5 + 1
	cam := scene3d.NewOrthographicCamera(center.Add(raised.Scale(dist)), radius*2, float32(aspect), 0.05, dist+radius*2+1)
	cam.LookAt(center, up)
	return cam
}

// strayFraction returns the fraction of got's pixels farther than grow pixels (in x and y) from every pixel of want, both masks size pixels wide.
func strayFraction(got, want []bool, size, grow int) float64 {
	n, stray := 0, 0
	for k, g := range got {
		if !g {
			continue
		}
		n++
		x, y := k%size, k/size
		near := false
		for yy := max(0, y-grow); yy <= min(len(want)/size-1, y+grow) && !near; yy++ {
			for xx := max(0, x-grow); xx <= min(size-1, x+grow); xx++ {
				if want[yy*size+xx] {
					near = true
					break
				}
			}
		}
		if !near {
			stray++
		}
	}
	if n == 0 {
		return 0
	}
	return float64(stray) / float64(n)
}

// impostorFit is how well an impostor's silhouette matches its model's from one camera: the share of the model's pixels it covers, and the share of its own pixels more than 2 pixels from any of the model's.
type impostorFit struct{ coverage, stray float64 }

// fitOf measures got, the impostor's opaque mask, against want, the model's, both size pixels wide.
func fitOf(got, want []bool, size int) impostorFit {
	covered, total := 0, 0
	for i, w := range want {
		if w {
			total++
			if got[i] {
				covered++
			}
		}
	}
	f := impostorFit{stray: strayFraction(got, want, size, 2)}
	if total > 0 {
		f.coverage = float64(covered) / float64(total)
	}
	return f
}

// impostorProbe is a camera an impostor is measured from: a baked view raised by elevation degrees, or the direction halfway between it and a neighbouring baked view raised the same way.
type impostorProbe struct {
	view      int
	halfway   bool
	elevation float64
	dir       math3d.Vec3
}

func (p impostorProbe) kind() string {
	if p.halfway {
		return fmt.Sprintf("halfway, raised %2.0f", p.elevation)
	}
	return fmt.Sprintf("baked view, raised %2.0f", p.elevation)
}

// impostorProbes returns, for each of views with its grid neighbour next, the probes at 15 and 30 degrees off the view and halfway to the neighbour.
func impostorProbes(views, next []math3d.Vec3) []impostorProbe {
	var out []impostorProbe
	for _, elevation := range []float64{15, 30} {
		for _, halfway := range []bool{false, true} {
			for i, v := range views {
				d := v
				if halfway {
					d = v.Add(next[i]).Norm()
				}
				out = append(out, impostorProbe{view: i, halfway: halfway, elevation: elevation, dir: d})
			}
		}
	}
	return out
}

// checkImpostorFits measures the impostor against the model from every probe, through camera, and holds each kind's mean coverage and stray to the minimum coverage and maximum stray given for its elevation.
func checkImpostorFits(t *testing.T, name string, probes []impostorProbe, measure func(impostorProbe) impostorFit, minCoverage, maxStray map[float64]float64) {
	t.Helper()
	sums := map[string]impostorFit{}
	counts := map[string]int{}
	var kinds []string
	for _, p := range probes {
		f := measure(p)
		k := p.kind()
		if counts[k] == 0 {
			kinds = append(kinds, k)
		}
		s := sums[k]
		sums[k] = impostorFit{s.coverage + f.coverage, s.stray + f.stray}
		counts[k]++
		t.Logf("%s view %d %s: coverage %.3f, stray %.3f", name, p.view, k, f.coverage, f.stray)
	}
	for _, k := range kinds {
		var e float64
		for _, p := range probes {
			if p.kind() == k {
				e = p.elevation
				break
			}
		}
		n := float64(counts[k])
		cov, stray := sums[k].coverage/n, sums[k].stray/n
		t.Logf("%s %s: mean coverage %.3f, mean stray %.3f", name, k, cov, stray)
		if cov < minCoverage[e] {
			t.Errorf("%s %s: the impostor covers %.3f of the true silhouette on average, want at least %.2f", name, k, cov, minCoverage[e])
		}
		if stray > maxStray[e] {
			t.Errorf("%s %s: %.3f of the impostor lies more than 2 pixels outside the true silhouette on average, want at most %.2f", name, k, stray, maxStray[e])
		}
	}
}

// renderCPU renders s through cam at w x h on the CPU with a transparent background.
func renderCPU(t *testing.T, s *sceneclothedit1.Scene, cam *scene3d.Camera, w, h int) *image.RGBA {
	t.Helper()
	sess, err := renderanime.NewSession(s.Built, rendercore.Options{W: w, H: h, SS: 1, MSAA: 4, FXAA: rendercore.FXAAOff, Transparent: true, Device: rendercore.DeviceCPU})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	img, _, err := sess.Frame(cam)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// treeImpostor is a tree baked by kiln billboard -mode octahedral with its -shader wgsl, drawn in NSGo Game, next to the tree itself.
type treeImpostor struct {
	impostor, direct *sceneclothedit1.Scene
	center           math3d.Vec3
	radius           float32
	// views are four baked views low enough that a raised camera looks across the canopy, and next each one's neighbour in the grid.
	views, next []math3d.Vec3
}

// bakeTreeImpostor bakes kiln tree's default tree into an 8x8 hemisphere impostor on the CPU and loads it and the tree as NSGo Game scenes.
func bakeTreeImpostor(t *testing.T) treeImpostor {
	t.Helper()
	dir := t.TempDir()
	model := filepath.Join(dir, "tree.glb")
	if code, _, stderr := clitest1.RunCapture(t, "tree", "-o", model); code != clicore.ExitOK {
		t.Fatalf("tree failed (%d): %s", code, stderr)
	}
	out := filepath.Join(dir, "impostor")
	if code, _, stderr := clitest1.RunCapture(t, "billboard", "-mode", "octahedral", "-grid", "8", "-atlas-size", "512", "-device", "cpu", "-shader", "wgsl", "-mesh", filepath.Join(out, "card.glb"), "-o", out, model); code != clicore.ExitOK {
		t.Fatalf("billboard failed (%d): %s", code, stderr)
	}
	var m mediatexdelight.ImpostorManifest
	raw, err := os.ReadFile(filepath.Join(out, "impostor.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	material := "type: material\nversion: 1\nname: Billboard impostor\nshader: shaders/kiln_impostor.wgsl\ndoubleSided: true\nfilter: linear\nrepeat: false\nparams:\n  texture:\n    impostor_albedo: albedo.png\n    impostor_depth: depth.png\n    impostor_normal: normal.png\n"
	if err := os.WriteFile(filepath.Join(out, "impostor.material.yaml"), []byte(material), 0o644); err != nil {
		t.Fatal(err)
	}
	c := m.BoundingSphere.Center
	tr := treeImpostor{
		impostor: loadBillboardScene(t, filepath.Join(out, "impostor.scene.yaml"), billboardSceneYAML("card.glb", "impostor.material.yaml", 2*m.BoundingSphere.Radius)),
		direct:   loadBillboardScene(t, filepath.Join(dir, "tree.scene.yaml"), billboardSceneYAML("tree.glb", "", 0)),
		center:   math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
		radius:   float32(m.BoundingSphere.Radius),
	}
	vec := func(d [3]float64) math3d.Vec3 {
		return math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])}
	}
	var low []mediatexdelight.ImpostorCell
	for _, cell := range m.Cells {
		if d := cell.Direction; d[1] > 0.1 && d[1] < 0.6 {
			low = append(low, cell)
		}
	}
	if len(low) < 4 {
		t.Fatalf("only %d baked views between the low and middle elevations", len(low))
	}
	for _, cell := range []mediatexdelight.ImpostorCell{low[0], low[len(low)/4], low[len(low)/2], low[3*len(low)/4]} {
		tr.views = append(tr.views, vec(cell.Direction))
		col := cell.Col + 1
		if col >= m.ShaderParams.GridSize {
			col = cell.Col - 1
		}
		for _, n := range m.Cells {
			if n.Row == cell.Row && n.Col == col {
				tr.next = append(tr.next, vec(n.Direction))
			}
		}
	}
	return tr
}

// TestBillboardShaderSceneRaised draws a tree's octahedral impostor in NSGo Game through the -shader wgsl material on the CPU and holds its silhouette to a direct render of the tree: from four baked views, and from cameras raised 15 and 30 degrees off them and off the directions halfway to their neighbours, where the shader's ray-march through each blended frame's depth must keep the trunk and branches without drawing where the tree is not.
func TestBillboardShaderSceneRaised(t *testing.T) {
	tr := bakeTreeImpostor(t)
	const size = 128
	for i, v := range tr.views {
		// From the baked view itself the impostor is the tree's own silhouette.
		level := raisedImpostorCamera(tr.center, tr.radius, v, 0, 1)
		got, _ := opaqueMask(renderCPU(t, tr.impostor, level, size, size))
		want, _ := opaqueMask(renderCPU(t, tr.direct, level, size, size))
		if iou := maskIoU(got, want); iou < 0.85 {
			t.Errorf("view %d %v: silhouette IoU %.3f against the tree, want at least 0.85", i, v, iou)
		}
	}
	checkImpostorFits(t, "tree", impostorProbes(tr.views, tr.next), func(p impostorProbe) impostorFit {
		cam := raisedImpostorCamera(tr.center, tr.radius, p.dir, p.elevation, 1)
		got, _ := opaqueMask(renderCPU(t, tr.impostor, cam, size, size))
		want, _ := opaqueMask(renderCPU(t, tr.direct, cam, size, size))
		return fitOf(got, want, size)
	}, map[float64]float64{15: 0.83, 30: 0.88}, map[float64]float64{15: 0.02, 30: 0.02})

	golden := renderCPU(t, tr.impostor, raisedImpostorCamera(tr.center, tr.radius, tr.views[0], 15, 64.0/36), 64, 36)
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests13", "testdata", "billboard-shader-raised.png"), golden, clitest1.PixelTolerance)
}
