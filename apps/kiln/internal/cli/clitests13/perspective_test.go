package clitests13

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecamsolve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// The view every test here photographs: a 320 x 240 image of the box [0, 1] x [0, 0.8] x [0, 0.6], one corner on the origin and its edges along the axes, from a camera up and to the front right.
const (
	imgW, imgH = 320, 240
	focal      = 260.0
)

var boxSize = [3]float64{1, 0.8, 0.6}

// trueCamera is the camera the reference images are made with.
func trueCamera() scenecamsolve.Camera {
	pos, target := [3]float64{1.7, 1.4, 2.1}, [3]float64{0.5, 0.35, 0.3}
	fwd := unit(sub(target, pos))
	right := unit(cross(fwd, [3]float64{0, 1, 0}))
	return scenecamsolve.Camera{Focal: focal, Principal: [2]float64{imgW / 2, imgH / 2}, Right: right, Up: cross(right, fwd), Forward: fwd, Position: pos}
}

func trueSpec() *scenecore5.ReferenceCamera {
	c := trueCamera()
	r := c.Euler()
	return &scenecore5.ReferenceCamera{Position: c.Position[:], Rotation: r[:], FOV: c.FOV(imgH)}
}

func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func unit(a [3]float64) [3]float64 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func boxCAD(s float64) string {
	return fmt.Sprintf("version: 1\nname: box\nunits: m\nparts:\n  - name: box\n    primitive: box\n    size: [%g, %g, %g]\n    move: [%g, %g, %g]\n", boxSize[0]*s, boxSize[1]*s, boxSize[2]*s, boxSize[0]*s/2, boxSize[1]*s/2, boxSize[2]*s/2)
}

// boxFace is the face of the box the ray from o along d meets first, as 0 to 5 (-x, +x, -y, +y, -z, +z), or -1.
func boxFace(o, d [3]float64) int {
	t0, t1, face := math.Inf(-1), math.Inf(1), -1
	for a := range 3 {
		if d[a] == 0 {
			if o[a] < 0 || o[a] > boxSize[a] {
				return -1
			}
			continue
		}
		n, f := (0-o[a])/d[a], (boxSize[a]-o[a])/d[a]
		side := 0
		if n > f {
			n, f, side = f, n, 1
		}
		if n > t0 {
			t0, face = n, 2*a+side
		}
		t1 = min(t1, f)
	}
	if t0 > t1 || t1 < 0 {
		return -1
	}
	return face
}

// faceColors are the box's faces in the reference's colour image.
var faceColors = [6]color.NRGBA{{200, 60, 50, 255}, {220, 70, 60, 255}, {60, 180, 70, 255}, {70, 200, 80, 255}, {50, 70, 200, 255}, {60, 80, 220, 255}}

// writeBoxPhoto writes the true camera's view of the box: each face its colour, the background transparent.
func writeBoxPhoto(t *testing.T, path string) {
	t.Helper()
	cam := trueCamera()
	img := image.NewNRGBA(image.Rect(0, 0, imgW, imgH))
	for y := range imgH {
		for x := range imgW {
			if f := boxFace(cam.Position, cam.Ray([2]float64{float64(x) + 0.5, float64(y) + 0.5})); f >= 0 {
				img.SetNRGBA(x, y, faceColors[f])
			}
		}
	}
	if err := climesh.WritePNGFile(path, img); err != nil {
		t.Fatal(err)
	}
}

// boxEdges is the true camera's view of the box's edges along axis a, each drawn towards +a, as -lines values.
func boxEdges(a int, jitter float64) string {
	cam := trueCamera()
	var parts []string
	b, c := (a+1)%3, (a+2)%3
	for k, i := range [4][2]float64{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
		var p [3]float64
		p[b], p[c] = i[0]*boxSize[b], i[1]*boxSize[c]
		q := p
		q[a] = boxSize[a]
		pp, _ := cam.Project(p)
		qp, _ := cam.Project(q)
		// A fixed ±jitter pattern over the endpoints.
		j := jitter * float64(1-2*(k%2))
		parts = append(parts, fmt.Sprintf("%.3f,%.3f,%.3f,%.3f", pp[0]+j, pp[1]-j, qp[0]-j, qp[1]+j))
	}
	return scenecamsolve.AxisName(a) + "=" + strings.Join(parts, ",")
}

func pixelOf(p [3]float64) string {
	q, _ := trueCamera().Project(p)
	return fmt.Sprintf("%.3f,%.3f", q[0], q[1])
}

func runReference(t *testing.T, args ...string) (int, clitexpack.RefPerspectiveResult, string) {
	t.Helper()
	code, stdout, stderr := clitest1.RunApp(t, nil, append(append([]string{"reference", "-perspective"}, args...), "-json")...)
	var doc clitexpack.RefPerspectiveResult
	clitest1.DecodeOne(t, stdout, &doc)
	return code, doc, stderr
}

// checkSolved holds a solved view's camera to the true one: focal length within 1%, rotation within 0.5 degrees and position within 1% of the distance.
func checkSolved(t *testing.T, v clitexpack.RefPerspectiveView, tol float64) {
	t.Helper()
	want := trueCamera()
	if e := math.Abs(v.Camera.FocalPixels-focal) / focal; e > tol {
		t.Errorf("focal %v px, want %v", v.Camera.FocalPixels, focal)
	}
	r, u, f := scenecamsolve.EulerAxes(v.Camera.Rotation)
	got := scenecamsolve.Camera{Right: r, Up: u, Forward: f}
	if a := scenecamsolve.RotationAngle(got, want); a > 50*tol {
		t.Errorf("rotation %v° off", a)
	}
	d := sub(v.Camera.Position, want.Position)
	if e := math.Sqrt(d[0]*d[0]+d[1]*d[1]+d[2]*d[2]) / math.Sqrt(want.Position[0]*want.Position[0]+want.Position[1]*want.Position[1]+want.Position[2]*want.Position[2]); e > tol {
		t.Errorf("position %v, want %v", v.Camera.Position, want.Position)
	}
}

// TestReferencePerspectiveCompare solves a photo of a box from two axes' lines, an origin and a scale, then compares models through the solved camera: the box itself matches almost exactly as a CAD part, a scene object and a sculpt, a box 15% larger about the origin does not, and the reference and camera scene it writes read back.
func TestReferencePerspectiveCompare(t *testing.T) {
	dir := t.TempDir()
	photo := filepath.Join(dir, "box.png")
	writeBoxPhoto(t, photo)
	ref := filepath.Join(dir, "ref", "box.reference.yaml")
	overlay := filepath.Join(dir, "overlay.png")
	code, doc, stderr := runReference(t, photo, "-lines", boxEdges(0, 0), "-lines", boxEdges(2, 0), "-origin", pixelOf([3]float64{}), "-scale", "x="+pixelOf([3]float64{})+","+pixelOf([3]float64{1, 0, 0})+",1", "-o", ref, "-overlay", overlay)
	if code != clicore.ExitOK || len(doc.Views) != 1 || doc.Output != ref || doc.Overlay != overlay {
		t.Fatalf("reference exit %d: %s\n%+v", code, stderr, doc)
	}
	v := doc.Views[0]
	checkSolved(t, v, 0.01)
	if v.Method != "vanishing" || !v.Scaled || v.Max > 0.01 || len(v.Vanishing) != 2 || math.Abs(v.Camera.Aspect-4.0/3) > 1e-6 || v.Camera.SensorWidth != 36 {
		t.Errorf("view %+v", v)
	}
	data, err := os.ReadFile(ref)
	if err != nil {
		t.Fatal(err)
	}
	rd, ds := sceneparams.ParseReference(ref, data)
	if len(ds) > 0 || rd.Views[0].Camera == nil || rd.Views[0].Solve == nil || rd.Views[0].Solve.Scale == nil {
		t.Fatalf("reference %s: %v", data, ds)
	}
	// The solved y axis, 0.6 m long from the origin, lands where the true camera shows it.
	if f, err := os.Open(overlay); err != nil {
		t.Error(err)
	} else {
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		q, _ := trueCamera().Project([3]float64{0, 0.3, 0})
		r, g, b, _ := img.At(int(q[0]), int(q[1])).RGBA()
		if g < 2*r || g < 2*b {
			t.Errorf("overlay at the y axis %v is %d,%d,%d, not green", q, r>>8, g>>8, b>>8)
		}
	}
	for _, f := range []string{"box-perspective.png", "box-perspective-color.png"} {
		if _, err := os.Stat(filepath.Join(dir, "ref", f)); err != nil {
			t.Error(err)
		}
	}
	scene, err := os.ReadFile(doc.Scene)
	if err != nil || doc.Scene != filepath.Join(dir, "ref", "box.camera.yaml") || !strings.Contains(string(scene), "current: true") {
		t.Fatalf("camera scene %s: %v\n%s", doc.Scene, err, scene)
	}
	if code, out, _ := clitest1.RunCapture(t, "check", doc.Scene, "-json"); code != clicore.ExitOK {
		t.Errorf("kiln check of the camera scene: exit %d\n%s", code, out)
	}

	compare := func(name, model string) clibakemaps.CompareView {
		t.Helper()
		code, doc, stderr := clitest3.RunCompare(t, model, ref, "-o", filepath.Join(dir, name+"-compare.png"))
		if code != clicore.ExitOK || len(doc.Views) != 1 {
			t.Fatalf("%s: compare exit %d: %s\n%+v", name, code, stderr, doc)
		}
		if doc.Views[0].Projection != "perspective" {
			t.Errorf("%s: projection %q", name, doc.Views[0].Projection)
		}
		return doc.Views[0]
	}
	cad := compare("cad", clitest1.WriteTestFile(t, filepath.Join(dir, "box.cad.yaml"), boxCAD(1)))
	if cad.IoU < 0.98 {
		t.Errorf("CAD box IoU %v", cad.IoU)
	}
	big := compare("big", clitest1.WriteTestFile(t, filepath.Join(dir, "big.cad.yaml"), boxCAD(1.15)))
	if big.IoU > 0.9 || big.IoU > cad.IoU-0.05 || big.Area.Delta <= 0 {
		t.Errorf("15%% larger box IoU %v (true %v), area delta %v", big.IoU, cad.IoU, big.Area.Delta)
	}
	sceneBox := compare("scene", clitest1.WriteTestFile(t, filepath.Join(dir, "box.yaml"), "version: 4\nname: box\nlayers:\n  - name: main\n    objects:\n      - id: box\n        x: 0.5\n        \"y\": 0.4\n        posZ: 0.3\n        csg:\n          shape: box\n          size: [1, 0.8, 0.6]\n"))
	if sceneBox.IoU < 0.97 {
		t.Errorf("scene box IoU %v", sceneBox.IoU)
	}
	sculpt := compare("sculpt", clitest1.WriteTestFile(t, filepath.Join(dir, "box.sculpt.yaml"), "version: 1\nresolution: 64\nprimitives:\n  - {shape: box, pos: [0.5, 0.4, 0.3], size: [1, 0.8, 0.6]}\n"))
	if sculpt.IoU < 0.95 {
		t.Errorf("sculpt box IoU %v", sculpt.IoU)
	}
	bigSculpt := compare("big-sculpt", clitest1.WriteTestFile(t, filepath.Join(dir, "big.sculpt.yaml"), "version: 1\nresolution: 64\nprimitives:\n  - {shape: box, pos: [0.575, 0.46, 0.345], size: [1.15, 0.92, 0.69]}\n"))
	if bigSculpt.IoU > sculpt.IoU-0.05 {
		t.Errorf("15%% larger sculpt IoU %v (true %v)", bigSculpt.IoU, sculpt.IoU)
	}
}

// TestReferencePerspectiveSolveInFile solves the perspective views of a reference file from their solve measurements, in place: three axes' lines with a tenth of a pixel of jitter, which also give the principal point (scenecamsolve's tests hold the solve to ±1 px of noise), and eight point correspondences; the cameras land in the file, which compare then reads.
func TestReferencePerspectiveSolveInFile(t *testing.T) {
	dir := t.TempDir()
	writeBoxPhoto(t, filepath.Join(dir, "box.png"))
	lines := func(a int) string {
		_, v, _ := strings.Cut(boxEdges(a, 0.1), "=")
		var segs []string
		nums := strings.Split(v, ",")
		for k := 0; k < len(nums); k += 4 {
			segs = append(segs, "["+strings.Join(nums[k:k+4], ", ")+"]")
		}
		return "[" + strings.Join(segs, ", ") + "]"
	}
	var points strings.Builder
	for i := range 8 {
		p := [3]float64{float64(i&1) * boxSize[0], float64(i>>1&1) * boxSize[1], float64(i>>2&1) * boxSize[2]}
		fmt.Fprintf(&points, "        - {pixel: [%s], point: [%g, %g, %g]}\n", pixelOf(p), p[0], p[1], p[2])
	}
	o, x := pixelOf([3]float64{}), pixelOf([3]float64{1, 0, 0})
	ref := clitest1.WriteTestFile(t, filepath.Join(dir, "box.reference.yaml"), fmt.Sprintf(`# A photo, solved twice.
version: 1
views:
  - view: perspective
    image: box.png
    solve:
      lines: {x: %s, y: %s, z: %s}
      origin: [%s]
      scale: {axis: x, from: [%s], to: [%s], length: 1}
  - view: perspective
    image: box.png
    solve:
      points:
%s`, lines(0), lines(1), lines(2), o, o, x, points.String()))
	code, doc, stderr := runReference(t, ref)
	if code != clicore.ExitOK || len(doc.Views) != 2 || doc.Output != ref {
		t.Fatalf("reference exit %d: %s\n%+v", code, stderr, doc)
	}
	checkSolved(t, doc.Views[0], 0.02)
	if !doc.Views[0].PrincipalSolved || doc.Views[0].RMS > 0.2 {
		t.Errorf("lines view %+v", doc.Views[0])
	}
	checkSolved(t, doc.Views[1], 0.001)
	if doc.Views[1].Method != "points" || len(doc.Views[1].Residuals) != 8 || doc.Views[1].Max > 0.01 {
		t.Errorf("points view %+v", doc.Views[1])
	}
	data, err := os.ReadFile(ref)
	if err != nil {
		t.Fatal(err)
	}
	rd, ds := sceneparams.ParseReference(ref, data)
	if len(ds) > 0 || rd.Views[0].Camera == nil || rd.Views[1].Camera == nil || !strings.Contains(string(data), "# A photo, solved twice.") {
		t.Fatalf("reference %s: %v", data, ds)
	}
	// Solving again replaces the cameras rather than adding keys.
	if code, _, stderr := runReference(t, ref); code != clicore.ExitOK {
		t.Fatalf("second solve exit %d: %s", code, stderr)
	}
	again, _ := os.ReadFile(ref)
	if strings.Count(string(again), "camera:") != 2 {
		t.Errorf("after a second solve:\n%s", again)
	}
	code, cdoc, stderr := clitest3.RunCompare(t, clitest1.WriteTestFile(t, filepath.Join(dir, "box.cad.yaml"), boxCAD(1)), ref, "-o", filepath.Join(dir, "compare.png"))
	if code != clicore.ExitOK || len(cdoc.Views) != 2 || cdoc.Views[1].IoU < 0.98 || cdoc.Views[0].IoU < 0.95 {
		t.Fatalf("compare exit %d: %s\n%+v", code, stderr, cdoc.Views)
	}
}

// TestReferencePerspectiveErrors checks that measurements no camera fits are errors naming why, and that compare refuses a perspective view it has no camera for.
func TestReferencePerspectiveErrors(t *testing.T) {
	dir := t.TempDir()
	photo := filepath.Join(dir, "box.png")
	writeBoxPhoto(t, photo)
	code, doc, _ := runReference(t, photo, "-lines", "x=10,10,200,10,10,100,200,100", "-lines", boxEdges(2, 0), "-o", filepath.Join(dir, "par.reference.yaml"))
	if ds := doc.Diagnostics; code != clicore.ExitFailed || len(ds) != 1 || ds[0].Code != diag.CodeReferenceInvalid || !strings.Contains(ds[0].Message, "parallel") {
		t.Errorf("parallel lines: exit %d, %+v", code, ds)
	}
	var flat []string
	for i := range 8 {
		p := [3]float64{float64(i%4) * 0.3, 0, float64(i/4) * 0.5}
		flat = append(flat, "-point", pixelOf(p)+"="+fmt.Sprintf("%g,%g,%g", p[0], p[1], p[2]))
	}
	code, doc, _ = runReference(t, append([]string{photo, "-o", filepath.Join(dir, "flat.reference.yaml")}, flat...)...)
	if ds := doc.Diagnostics; code != clicore.ExitFailed || len(ds) != 1 || !strings.Contains(ds[0].Message, "one plane") {
		t.Errorf("coplanar points: exit %d, %+v", code, ds)
	}
	if code, _, stderr := clitest1.RunApp(t, nil, "reference", "-perspective", photo, "-height", "1"); code != clicore.ExitUsage || !strings.Contains(stderr, "-height") {
		t.Errorf("-perspective -height: exit %d: %s", code, stderr)
	}
	if code, _, stderr := clitest1.RunApp(t, nil, "reference", photo, "-lines", boxEdges(0, 0)); code != clicore.ExitUsage || !strings.Contains(stderr, "-perspective") {
		t.Errorf("-lines without -perspective: exit %d: %s", code, stderr)
	}

	unsolved := clitest1.WriteTestFile(t, filepath.Join(dir, "unsolved.reference.yaml"), "version: 1\nviews:\n  - view: perspective\n    image: box.png\n    solve:\n      lines: {x: [[1, 2, 3, 4], [5, 6, 7, 9]]}\n")
	code, cdoc, _ := clitest3.RunCompare(t, clitest1.WriteTestFile(t, filepath.Join(dir, "box.cad.yaml"), boxCAD(1)), unsolved)
	if ds := cdoc.Diagnostics; code != clicore.ExitFailed || len(ds) != 1 || ds[0].Field != "views[0].view" || !strings.Contains(ds[0].Message, "no camera") {
		t.Errorf("unsolved perspective view: exit %d, %+v", code, ds)
	}
	// An orthographic scale on a perspective view, and a camera on an orthographic one, are errors at their keys.
	for _, c := range []struct{ name, view, field string }{
		{"scale", "  - view: perspective\n    image: box.png\n    metresPerPixel: 0.01\n    camera: {position: [1, 1, 1], fov: 40}\n", "views[0].metresPerPixel"},
		{"camera", "  - view: front\n    image: box.png\n    metresPerPixel: 0.01\n    anchor: {pixel: [0, 0]}\n    camera: {position: [1, 1, 1], fov: 40}\n", "views[0].camera"},
		{"fov", "  - view: perspective\n    image: box.png\n    camera: {position: [1, 1, 1], fov: 190}\n", "views[0].camera.fov"},
	} {
		path := filepath.Join(dir, c.name+".reference.yaml")
		data := "version: 1\nviews:\n" + c.view
		_, ds := sceneparams.ParseReference(path, []byte(data))
		if len(ds) != 1 || ds[0].Field != c.field || ds[0].Line == 0 {
			t.Errorf("%s: %+v", c.name, ds)
		}
	}
}

// TestProjectPerspectiveRoundTrip paints a box from a perspective photo through its camera and renders the painted box through the same camera, unlit: each face comes back in the colour the photo gave it. -sharpness 1 keeps the one view's weight on the faces it sees obliquely well above the fill's.
func TestProjectPerspectiveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	writeBoxPhoto(t, filepath.Join(dir, "box.png"))
	c := trueSpec()
	ref := clitest1.WriteTestFile(t, filepath.Join(dir, "box.reference.yaml"), fmt.Sprintf("version: 1\nviews:\n  - view: perspective\n    image: box.png\n    color: box.png\n    camera: {position: [%g, %g, %g], rotation: [%g, %g, %g], fov: %g}\n", c.Position[0], c.Position[1], c.Position[2], c.Rotation[0], c.Rotation[1], c.Rotation[2], c.FOV))
	cad := clitest1.WriteTestFile(t, filepath.Join(dir, "box.cad.yaml"), boxCAD(1))
	glb := filepath.Join(dir, "box.glb")
	if code, _, stderr := clitest1.RunApp(t, nil, "cad", cad, "-o", glb, "-json"); code != clicore.ExitOK {
		t.Fatalf("cad exit %d: %s", code, stderr)
	}
	painted := filepath.Join(dir, "painted.glb")
	code, stdout, stderr := clitest1.RunApp(t, nil, "project", glb, ref, "-register", "none", "-sharpness", "1", "-size", "256", "-o", painted, "-json")
	var pdoc clitexpack.ProjectResult
	clitest1.DecodeOne(t, stdout, &pdoc)
	if code != clicore.ExitOK || len(pdoc.Views) != 1 || pdoc.Views[0].IoUBefore < 0.98 {
		t.Fatalf("project exit %d: %s\n%+v", code, stderr, pdoc.ProjectResult)
	}
	cam := trueCamera()
	r := cam.Euler()
	scene := clitest1.WriteTestFile(t, filepath.Join(dir, "painted.yaml"), fmt.Sprintf("version: 4\nname: painted\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        x: %g\n        \"y\": %g\n        posZ: %g\n        rotX: %g\n        rotY: %g\n        rotZ: %g\n        camera:\n          fov: %g\n          current: true\n      - id: box\n        model: painted.glb\n", cam.Position[0], cam.Position[1], cam.Position[2], r[0], r[1], r[2], cam.FOV(imgH)))
	render := filepath.Join(dir, "render.png")
	if code, _, stderr := clitest1.RunApp(t, nil, "render", scene, "-device", "cpu", "-shading", "unlit", "-size", fmt.Sprintf("%dx%d", imgW, imgH), "-o", render); code != clicore.ExitOK {
		t.Fatalf("render exit %d: %s", code, stderr)
	}
	img, err := clibakemaps.ReadImage(render)
	if err != nil {
		t.Fatal(err)
	}
	// Pixels three or more from any face edge, where neither the photo nor the render blends two faces.
	inner, close := 0, 0
	for y := 3; y < imgH-3; y++ {
		for x := 3; x < imgW-3; x++ {
			f := boxFace(cam.Position, cam.Ray([2]float64{float64(x) + 0.5, float64(y) + 0.5}))
			if f < 0 {
				continue
			}
			same := true
			for _, d := range [4][2]int{{-3, 0}, {3, 0}, {0, -3}, {0, 3}} {
				same = same && boxFace(cam.Position, cam.Ray([2]float64{float64(x+d[0]) + 0.5, float64(y+d[1]) + 0.5})) == f
			}
			if !same {
				continue
			}
			inner++
			got := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			want := faceColors[f]
			if absDiff(got.R, want.R) <= 16 && absDiff(got.G, want.G) <= 16 && absDiff(got.B, want.B) <= 16 {
				close++
			}
		}
	}
	if inner < 1000 || float64(close) < 0.95*float64(inner) {
		t.Errorf("%d of %d inner pixels render within 16 of their face's colour", close, inner)
	}
}

func boundsOfBox() math3d.AABB {
	return math3d.AABB{Max: math3d.Vec3{X: float32(boxSize[0]), Y: float32(boxSize[1]), Z: float32(boxSize[2])}}
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// TestPerspectiveReferenceCameraMatchesPinhole checks that the scene camera a perspective reference builds, lens shift included, projects points where the pinhole camera does.
func TestPerspectiveReferenceCameraMatchesPinhole(t *testing.T) {
	want := trueCamera()
	want.Principal = [2]float64{171.5, 112.25}
	r := want.Euler()
	spec := &scenecore5.ReferenceCamera{Position: want.Position[:], Rotation: r[:], FOV: want.FOV(imgH), PrincipalPoint: want.Principal[:]}
	cam, err := scenecore6.PerspectiveReferenceCamera(spec, imgW, imgH, boundsOfBox())
	if err != nil {
		t.Fatal(err)
	}
	vp := cam.ViewProj()
	for i := range 8 {
		p := [3]float64{float64(i&1) * boxSize[0], float64(i>>1&1) * boxSize[1], float64(i>>2&1) * boxSize[2]}
		q, _ := want.Project(p)
		clip := vp.MulVec4(math3d.Vec4{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2]), W: 1})
		x := (float64(clip.X/clip.W) + 1) / 2 * imgW
		y := (1 - float64(clip.Y/clip.W)) / 2 * imgH
		if math.Hypot(x-q[0], y-q[1]) > 1e-2 {
			t.Errorf("corner %d: matrix puts it at (%.3f, %.3f), the pinhole at (%.3f, %.3f)", i, x, y, q[0], q[1])
		}
	}
}
