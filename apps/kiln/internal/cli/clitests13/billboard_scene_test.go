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

// TestBillboardShaderSceneRaised draws a tree's octahedral impostor in NSGo Game through the -shader wgsl material on the CPU, from four baked views and from cameras raised 15 degrees off them, and holds its silhouette to a direct render of the tree from the same cameras: raised, a ray that first meets an atlas pixel outside the silhouette must stay on the view plane instead of reading that pixel's empty depth as the nearest height and pulling a stray piece of the tree into the gaps.
func TestBillboardShaderSceneRaised(t *testing.T) {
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
	impostor := loadBillboardScene(t, filepath.Join(out, "impostor.scene.yaml"), billboardSceneYAML("card.glb", "impostor.material.yaml", 2*m.BoundingSphere.Radius))
	direct := loadBillboardScene(t, filepath.Join(dir, "tree.scene.yaml"), billboardSceneYAML("tree.glb", "", 0))

	c := m.BoundingSphere.Center
	center := math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])}
	radius := float32(m.BoundingSphere.Radius)
	render := func(s *sceneclothedit1.Scene, cam *scene3d.Camera, w, h int) *image.RGBA {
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

	// Four baked views around the tree, low enough that the raised camera looks across the canopy.
	var low []math3d.Vec3
	for _, cell := range m.Cells {
		if d := cell.Direction; d[1] > 0.1 && d[1] < 0.6 {
			low = append(low, math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])})
		}
	}
	if len(low) < 4 {
		t.Fatalf("only %d baked views between the low and middle elevations", len(low))
	}
	views := []math3d.Vec3{low[0], low[len(low)/4], low[len(low)/2], low[3*len(low)/4]}
	const size = 128
	for i, v := range views {
		// From the baked view itself the impostor is the tree's own silhouette.
		level := raisedImpostorCamera(center, radius, v, 0, 1)
		got, _ := opaqueMask(render(impostor, level, size, size))
		want, _ := opaqueMask(render(direct, level, size, size))
		if iou := maskIoU(got, want); iou < 0.85 {
			t.Errorf("view %d %v: silhouette IoU %.3f against the tree, want at least 0.85", i, v, iou)
		}

		// Raised 15 degrees, between baked views, the blend may lose thin parts of the tree but must not draw anything where the tree is not.
		raised := raisedImpostorCamera(center, radius, v, 15, 1)
		got, _ = opaqueMask(render(impostor, raised, size, size))
		want, _ = opaqueMask(render(direct, raised, size, size))
		if f := strayFraction(got, want, size, 2); f > 0.04 {
			t.Errorf("view %d %v raised 15 degrees: %.3f of the impostor lies more than 2 pixels outside the tree, want at most 0.04", i, v, f)
		}
	}

	golden := render(impostor, raisedImpostorCamera(center, radius, views[0], 15, 64.0/36), 64, 36)
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests13", "testdata", "billboard-shader-raised.png"), golden, clitest1.PixelTolerance)
}
