package clitest4

import (
	"fmt"
	"image"
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// BillboardSceneYAML returns an NSGo Game scene of one object drawing model, through material when it is not empty.
func BillboardSceneYAML(model, material string, cullMargin float64) string {
	s := "version: 4\nname: Billboard impostor\nlayers:\n  - name: main\n    objects:\n      - id: subject\n        model: " + model + "\n"
	if material != "" {
		s += fmt.Sprintf("        material: %s\n        castShadow: \"off\"\n        extraCullMargin: %g\n", material, cullMargin)
	}
	return s
}

// LoadBillboardScene writes yaml to path and builds the scene it describes.
func LoadBillboardScene(t *testing.T, path, yaml string) *sceneclothedit1.Scene {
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

// RaisedImpostorCamera returns the orthographic camera kiln billboard bakes along dir with, raised by tilt degrees toward its up axis about the bounding sphere's center, at aspect.
func RaisedImpostorCamera(center math3d.Vec3, radius float32, dir math3d.Vec3, tilt, aspect float64) *scene3d.Camera {
	return SpanImpostorCamera(center, radius, dir, tilt, aspect, 1)
}

// SpanImpostorCamera is RaisedImpostorCamera with a view span times as high, the bounding sphere's diameter filling 1/span of it.
func SpanImpostorCamera(center math3d.Vec3, radius float32, dir math3d.Vec3, tilt, aspect float64, span float32) *scene3d.Camera {
	up := climesh.ImpostorOrthoCamera(center, radius, dir).Up()
	sin, cos := math.Sincos(tilt * math.Pi / 180)
	raised := dir.Norm().Scale(float32(cos)).Add(up.Scale(float32(sin))).Norm()
	dist := radius*2.5 + 1
	cam := scene3d.NewOrthographicCamera(center.Add(raised.Scale(dist)), radius*2*span, float32(aspect), 0.05, dist+radius*2+1)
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

// impostorFit is how well an impostor's silhouette matches its model's from one camera: the share of the model's pixels it covers, and the share of its own pixels more than a tolerance from any of the model's.
type impostorFit struct{ coverage, stray float64 }

// fitOf measures got, the impostor's opaque mask, against want, the model's, both size pixels wide, counting as stray the impostor's pixels more than grow pixels from any of the model's.
func fitOf(got, want []bool, size, grow int) impostorFit {
	covered, total := 0, 0
	for i, w := range want {
		if w {
			total++
			if got[i] {
				covered++
			}
		}
	}
	f := impostorFit{stray: strayFraction(got, want, size, grow)}
	if total > 0 {
		f.coverage = float64(covered) / float64(total)
	}
	return f
}

// ImpostorProbe is a camera an impostor is measured from: a baked view raised by Elevation degrees, or the direction halfway between it and a neighbouring baked view raised the same way.
type ImpostorProbe struct {
	View      int
	Halfway   bool
	Elevation float64
	Dir       math3d.Vec3
}

func (p ImpostorProbe) kind() string {
	if p.Halfway {
		return fmt.Sprintf("halfway, raised %2.0f", p.Elevation)
	}
	return fmt.Sprintf("baked view, raised %2.0f", p.Elevation)
}

// ImpostorProbes returns, for each of views with its grid neighbour next, the probes at 15 and 30 degrees off the view and halfway to the neighbour.
func ImpostorProbes(views, next []math3d.Vec3) []ImpostorProbe {
	var out []ImpostorProbe
	for _, elevation := range []float64{15, 30} {
		for _, halfway := range []bool{false, true} {
			for i, v := range views {
				d := v
				if halfway {
					d = v.Add(next[i]).Norm()
				}
				out = append(out, ImpostorProbe{View: i, Halfway: halfway, Elevation: elevation, Dir: d})
			}
		}
	}
	return out
}

// CheckImpostorFits measures the impostor's opaque mask against the model's, both size pixels wide, from every probe, through masks, and holds each kind's mean coverage and stray, the impostor's pixels more than grow pixels from the model's, to the minimum coverage and maximum stray given for its elevation.
func CheckImpostorFits(t *testing.T, name string, probes []ImpostorProbe, size, grow int, masks func(ImpostorProbe) (got, want []bool), minCoverage, maxStray map[float64]float64) {
	t.Helper()
	sums := map[string]impostorFit{}
	counts := map[string]int{}
	var kinds []string
	for _, p := range probes {
		got, want := masks(p)
		f := fitOf(got, want, size, grow)
		k := p.kind()
		if counts[k] == 0 {
			kinds = append(kinds, k)
		}
		s := sums[k]
		sums[k] = impostorFit{s.coverage + f.coverage, s.stray + f.stray}
		counts[k]++
		t.Logf("%s view %d %s: coverage %.3f, stray %.3f", name, p.View, k, f.coverage, f.stray)
	}
	for _, k := range kinds {
		var e float64
		for _, p := range probes {
			if p.kind() == k {
				e = p.Elevation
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
			t.Errorf("%s %s: %.3f of the impostor lies more than %d pixels outside the true silhouette on average, want at most %.2f", name, k, stray, grow, maxStray[e])
		}
	}
}

// CPURenderOptions renders at w x h on the CPU with a transparent background.
func CPURenderOptions(w, h int) rendercore.Options {
	return rendercore.Options{W: w, H: h, SS: 1, MSAA: 4, FXAA: rendercore.FXAAOff, Transparent: true, Device: rendercore.DeviceCPU}
}

// RenderCPU renders s through cam at w x h on the CPU with a transparent background.
func RenderCPU(t *testing.T, s *sceneclothedit1.Scene, cam *scene3d.Camera, w, h int) *image.RGBA {
	t.Helper()
	sess, err := renderanime.NewSession(s.Built, CPURenderOptions(w, h))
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

// CPUMasks opens one render session of s, size pixels square, on the CPU for the rest of the test and returns a function that renders it through a camera and returns the opaque mask.
func CPUMasks(t *testing.T, s *sceneclothedit1.Scene, size int) func(*scene3d.Camera) []bool {
	t.Helper()
	sess, err := renderanime.NewSession(s.Built, CPURenderOptions(size, size))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sess.Close() })
	return func(cam *scene3d.Camera) []bool {
		img, _, err := sess.Frame(cam)
		if err != nil {
			t.Fatal(err)
		}
		mask, _ := OpaqueMask(img)
		return mask
	}
}

// OpaqueMask returns which pixels of img are opaque (alpha above half) and their bounding box.
func OpaqueMask(img *image.RGBA) ([]bool, image.Rectangle) {
	b := img.Bounds()
	mask := make([]bool, b.Dx()*b.Dy())
	box := image.Rectangle{}
	for y := range b.Dy() {
		for x := range b.Dx() {
			if img.Pix[y*img.Stride+x*4+3] > 127 {
				mask[y*b.Dx()+x] = true
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return mask, box
}

// MaskIoU returns the intersection over union of two opaque masks of the same size.
func MaskIoU(a, b []bool) float64 {
	inter, union := 0, 0
	for i := range a {
		if a[i] && b[i] {
			inter++
		}
		if a[i] || b[i] {
			union++
		}
	}
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}
