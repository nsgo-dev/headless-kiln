package clitests2

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

func TestFreeCameraAndLensCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()

	// Validation errors.
	for _, args := range [][]string{
		{"render", spinScene, "-orbit", "45,25", "-camera", "cam", "-o", filepath.Join(dir, "b1.png")},
		{"render", spinScene, "-orbit", "45,25", "-view", "iso", "-o", filepath.Join(dir, "b2.png")},
		{"render", spinScene, "-cam-pos", "0,2,4", "-orbit", "45,25", "-o", filepath.Join(dir, "b3.png")},
		{"render", spinScene, "-focal-length", "2", "-o", filepath.Join(dir, "b4.png")},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("args %v: want exit %d, got %d", args, clicore.ExitUsage, code)
		}
	}

	outOrbit1 := filepath.Join(dir, "orbit1.png")
	outOrbit2 := filepath.Join(dir, "orbit2.png")
	outFree := filepath.Join(dir, "free.png")
	outWide := filepath.Join(dir, "wide.png")
	outTele := filepath.Join(dir, "tele.png")

	var d1, d2, dFree, dWide, dTele climesh.RenderResult
	for _, tc := range []struct {
		args []string
		dst  *climesh.RenderResult
	}{
		{[]string{"render", spinScene, "-size", "32x18", "-orbit", "30,25", "-o", outOrbit1, "-json"}, &d1},
		{[]string{"render", spinScene, "-size", "32x18", "-orbit", "120,25,4.0", "-o", outOrbit2, "-json"}, &d2},
		{[]string{"render", spinScene, "-size", "32x18", "-cam-pos", "0,1.5,3.5", "-look-at", "0.7,0.3,0", "-o", outFree, "-json"}, &dFree},
		{[]string{"render", spinScene, "-size", "32x18", "-focal-length", "24", "-o", outWide, "-json"}, &dWide},
		{[]string{"render", spinScene, "-size", "32x18", "-focal-length", "85", "-o", outTele, "-json"}, &dTele},
	} {
		code, stdout, stderr := clitest1.RunCapture(t, tc.args...)
		if code != clicore.ExitOK {
			t.Fatalf("args %v: exit %d, stderr=%s", tc.args, code, stderr)
		}
		clitest1.DecodeOne(t, stdout, tc.dst)
	}
	if d1.PixelSHA256 == d2.PixelSHA256 {
		t.Errorf("distinct -orbit angles rendered identical pixels")
	}
	if dWide.PixelSHA256 == dTele.PixelSHA256 {
		t.Errorf("-focal-length 24 and 85 rendered identical pixels")
	}
	if dFree.PixelSHA256 == "" {
		t.Errorf("free camera produced empty hash")
	}

	// inspect -orbit works with -pick.
	code, stInsp, stderr := clitest1.RunCapture(t, "inspect", spinScene, "-size", "32x18", "-orbit", "35,25", "-pick", "16,9", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("inspect -orbit: exit %d, stderr=%s", code, stderr)
	}
	var iDoc cliassemble3.InspectResult
	clitest1.DecodeOne(t, stInsp, &iDoc)
	if len(iDoc.Picks) != 1 {
		t.Errorf("expected 1 pick result, got %d", len(iDoc.Picks))
	}
}

// TestOrbitAroundLookAt checks that -orbit circles -look-at at the given elevation and distance with the scene camera's field of view (spin's is 45 degrees), and that -focal-length still overrides it.
func TestOrbitAroundLookAt(t *testing.T) {
	inspectCam := func(args ...string) *scenescatter.CameraInfo {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"inspect", clitest1.SpinScene, "-size", "32x18", "-json"}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("inspect %v: exit %d, stderr=%s", args, code, stderr)
		}
		var doc cliassemble3.InspectResult
		clitest1.DecodeOne(t, stdout, &doc)
		if doc.Camera == nil {
			t.Fatalf("inspect %v: no camera", args)
		}
		return doc.Camera
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-3 }
	cam := inspectCam("-orbit", "90,14,3.5", "-look-at", "0,0.72,0")
	el := 14 * math.Pi / 180
	want := scenecore2.Vec{3.5 * math.Cos(el), 0.72 + 3.5*math.Sin(el), 0}
	for i := range want {
		if !near(cam.Position[i], want[i]) {
			t.Fatalf("-orbit 90,14,3.5 -look-at 0,0.72,0: camera at %v, want %v", cam.Position, want)
		}
	}
	for i, f := range []float64{-math.Cos(el), -math.Sin(el), 0} {
		if !near(cam.Forward[i], f) {
			t.Fatalf("camera forward %v does not point at -look-at", cam.Forward)
		}
	}
	if !near(cam.FOVDeg, 45) {
		t.Errorf("-orbit fov = %v, want the scene camera's 45", cam.FOVDeg)
	}
	if fov := inspectCam("-orbit", "90,14,3.5", "-focal-length", "50").FOVDeg; !near(fov, float64(scenecore4.FocalLengthToFOVDeg(50))) {
		t.Errorf("-orbit -focal-length 50 fov = %v", fov)
	}
}

func TestLookdevShadingAndDenoiseCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()

	// Validation: -matcap requires -shading matcap; -denoise requires -renderer pathtrace.
	if code, _, _ := clitest1.RunCapture(t, "render", spinScene, "-matcap", "pearl", "-o", filepath.Join(dir, "bad1.png")); code != clicore.ExitUsage {
		t.Errorf("-matcap without -shading matcap: want exit %d, got %d", clicore.ExitUsage, code)
	}
	if code, _, _ := clitest1.RunCapture(t, "render", spinScene, "-denoise", "-o", filepath.Join(dir, "bad2.png")); code != clicore.ExitUsage {
		t.Errorf("-denoise without -renderer pathtrace: want exit %d, got %d", clicore.ExitUsage, code)
	}

	// UV checker, MatCap presets, and AO shading.
	var dUV, dClay, dPearl, dChrome, dAO climesh.RenderResult
	for _, tc := range []struct {
		args []string
		dst  *climesh.RenderResult
	}{
		{[]string{"render", spinScene, "-size", "32x18", "-shading", "uv", "-o", filepath.Join(dir, "uv.png"), "-json"}, &dUV},
		{[]string{"render", spinScene, "-size", "32x18", "-shading", "matcap", "-matcap", "clay", "-o", filepath.Join(dir, "mc-clay.png"), "-json"}, &dClay},
		{[]string{"render", spinScene, "-size", "32x18", "-shading", "matcap", "-matcap", "pearl", "-o", filepath.Join(dir, "mc-pearl.png"), "-json"}, &dPearl},
		{[]string{"render", spinScene, "-size", "32x18", "-shading", "matcap", "-matcap", "chrome", "-o", filepath.Join(dir, "mc-chrome.png"), "-json"}, &dChrome},
		{[]string{"render", spinScene, "-size", "32x18", "-shading", "ao", "-o", filepath.Join(dir, "ao.png"), "-json"}, &dAO},
	} {
		code, stdout, stderr := clitest1.RunCapture(t, tc.args...)
		if code != clicore.ExitOK {
			t.Fatalf("args %v: exit %d, stderr=%s", tc.args, code, stderr)
		}
		clitest1.DecodeOne(t, stdout, tc.dst)
	}
	if dClay.PixelSHA256 == dPearl.PixelSHA256 || dPearl.PixelSHA256 == dChrome.PixelSHA256 {
		t.Errorf("expected distinct hashes across matcap presets")
	}
	if dUV.PixelSHA256 == dAO.PixelSHA256 {
		t.Errorf("expected UV checker and AO to differ")
	}

	// Verify AO image is grayscale and has occluded crevices (< 255).
	aoImg := clitest2.DecodePNGFile(t, filepath.Join(dir, "ao.png"))
	minAO := uint8(255)
	for y := range 18 {
		for x := range 32 {
			c := aoImg.RGBAAt(x, y)
			if c.R != c.G || c.G != c.B {
				t.Fatalf("AO pixel (%d,%d) is not grayscale: %+v", x, y, c)
			}
			if c.R < minAO {
				minAO = c.R
			}
		}
	}
	if minAO == 255 {
		t.Errorf("expected AO pass to darken geometry crevices below 255")
	}

	// Pathtrace denoiser + pathtrace -region.
	outPT := filepath.Join(dir, "pt-raw.png")
	outPTD := filepath.Join(dir, "pt-denoise.png")
	outPTR := filepath.Join(dir, "pt-region.png")

	var dPT, dPTD, dPTR climesh.RenderResult
	code, stPT, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-renderer", "pathtrace", "-spp", "4", "-bounces", "2", "-o", outPT, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pathtrace raw: exit %d, stderr=%s", code, stderr)
	}
	clitest1.DecodeOne(t, stPT, &dPT)

	code, stPTD, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-renderer", "pathtrace", "-spp", "4", "-bounces", "2", "-denoise", "-o", outPTD, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pathtrace denoise: exit %d, stderr=%s", code, stderr)
	}
	clitest1.DecodeOne(t, stPTD, &dPTD)
	if dPTD.PixelSHA256 == dPT.PixelSHA256 {
		t.Errorf("expected -denoise to filter low-SPP pathtrace output")
	}

	code, stPTR, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-renderer", "pathtrace", "-spp", "4", "-bounces", "1", "-region", "4,2,16,12", "-o", outPTR, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pathtrace region: exit %d, stderr=%s", code, stderr)
	}
	clitest1.DecodeOne(t, stPTR, &dPTR)
	if dPTR.Width != 16 || dPTR.Height != 12 {
		t.Errorf("pathtrace region dims=%dx%d, want 16x12", dPTR.Width, dPTR.Height)
	}
}

func TestSkeletonGizmosAndUVCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()

	outBase := filepath.Join(dir, "base.png")
	outSkel := filepath.Join(dir, "skel.png")
	outGiz := filepath.Join(dir, "gizmos.png")
	var dBase, dSkel, dGiz climesh.RenderResult
	for _, tc := range []struct {
		args []string
		dst  *climesh.RenderResult
	}{
		{[]string{"render", spinScene, "-size", "48x27", "-o", outBase, "-json"}, &dBase},
		{[]string{"render", spinScene, "-size", "48x27", "-skeleton", "-o", outSkel, "-json"}, &dSkel},
		{[]string{"render", spinScene, "-size", "48x27", "-orbit", "45,30", "-gizmos", "-o", outGiz, "-json"}, &dGiz},
	} {
		code, stdout, stderr := clitest1.RunCapture(t, tc.args...)
		if code != clicore.ExitOK {
			t.Fatalf("args %v: exit %d, stderr=%s", tc.args, code, stderr)
		}
		clitest1.DecodeOne(t, stdout, tc.dst)
	}
	if dSkel.PixelSHA256 == dBase.PixelSHA256 {
		t.Errorf("-skeleton overlay did not draw any rig bones/joints")
	}
	// Compare -orbit 45,30 without gizmos vs with gizmos.
	outOrbitClean := filepath.Join(dir, "orbit-clean.png")
	code, stOC, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "48x27", "-orbit", "45,30", "-o", outOrbitClean, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("orbit clean: exit %d, stderr=%s", code, stderr)
	}
	var dOC climesh.RenderResult
	clitest1.DecodeOne(t, stOC, &dOC)
	if dGiz.PixelSHA256 == dOC.PixelSHA256 {
		t.Errorf("-gizmos overlay did not draw light/camera gizmos")
	}

	// kiln uv layout export & audit.
	uvOut := filepath.Join(dir, "uv-layout.png")
	code, stUV, stderr := clitest1.RunCapture(t, "uv", spinScene, "-size", "128", "-o", uvOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv: exit %d, stderr=%s", code, stderr)
	}
	var uDoc cliuv.UvResult
	clitest1.DecodeOne(t, stUV, &uDoc)
	if len(uDoc.Objects) < 2 {
		t.Fatalf("expected at least 2 UV objects, got %+v", uDoc.Objects)
	}
	if !uDoc.Objects["crate"].HasUV || uDoc.Objects["crate"].Coverage <= 0 {
		t.Errorf("expected crate to have UVs with coverage > 0: %+v", uDoc.Objects["crate"])
	}
	uvImg := clitest2.DecodePNGFile(t, uvOut)
	if uvImg.Bounds().Dx() != 128 || uvImg.Bounds().Dy() != 128 {
		t.Errorf("uv PNG size=%v, want 128x128", uvImg.Bounds())
	}
}

func TestMaterialImportMeshScopesAndBackdropCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	redMat := filepath.Join("testdata", "materials", "red.material.yaml")
	dir := t.TempDir()

	// 1. kiln material shader ball preview.
	matSphere := filepath.Join(dir, "red-sphere.png")
	matTorus := filepath.Join(dir, "red-torus.png")
	code, stMS, stderr := clitest1.RunCapture(t, "material", redMat, "-shape", "sphere", "-size", "48x48", "-o", matSphere, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("material sphere: exit %d, stderr=%s", code, stderr)
	}
	code, stMT, stderr := clitest1.RunCapture(t, "material", redMat, "-shape", "torus", "-size", "48x48", "-o", matTorus, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("material torus: exit %d, stderr=%s", code, stderr)
	}
	var mSphere, mTorus climesh.MaterialResult
	clitest1.DecodeOne(t, stMS, &mSphere)
	clitest1.DecodeOne(t, stMT, &mTorus)
	if mSphere.PixelSHA256 == "" || mSphere.PixelSHA256 == mTorus.PixelSHA256 {
		t.Errorf("material preview hashes wrong: sphere=%q torus=%q", mSphere.PixelSHA256, mTorus.PixelSHA256)
	}

	// 2. kiln mesh: subdivide + normalize + center + ground + unwrap-uv -> .glb, then decimate -> .obj.
	subGLB := filepath.Join(dir, "crate-sub.glb")
	code, stMesh1, stderr := clitest1.RunCapture(t, "mesh", spinScene, "-only", "crate", "-subdivide", "1", "-center", "-ground", "-normalize-size", "2.0", "-unwrap-uv", "-o", subGLB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln mesh subdivide: exit %d, stderr=%s", code, stderr)
	}
	var mr1 climesh.MeshResult
	clitest1.DecodeOne(t, stMesh1, &mr1)
	if mr1.AfterTriangles != mr1.BeforeTriangles*4 {
		t.Errorf("subdivide 1 tris: before=%d after=%d, want 4x", mr1.BeforeTriangles, mr1.AfterTriangles)
	}
	if mr1.UVCharts == 0 {
		t.Errorf("expected -unwrap-uv to produce UV charts")
	}
	if mr1.Bounds == nil || math.Abs(mr1.Bounds.Min[1]) > 1e-2 || math.Abs((mr1.Bounds.Max[1]-mr1.Bounds.Min[1])-2.0) > 1e-2 {
		t.Errorf("expected grounded 2m bounds, got %+v", mr1.Bounds)
	}

	decOBJ := filepath.Join(dir, "crate-dec.obj")
	code, stMesh2, stderr := clitest1.RunCapture(t, "mesh", subGLB, "-decimate", "0.5", "-o", decOBJ, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln mesh decimate: exit %d, stderr=%s", code, stderr)
	}
	var mr2 climesh.MeshResult
	clitest1.DecodeOne(t, stMesh2, &mr2)
	if mr2.AfterTriangles >= mr2.BeforeTriangles || mr2.AfterTriangles == 0 {
		t.Errorf("expected decimate to reduce triangles: before=%d after=%d", mr2.BeforeTriangles, mr2.AfterTriangles)
	}

	// 3. kiln import on the generated .glb with -preview.
	impScene := filepath.Join(dir, "crate-imported.scene.yaml")
	impPrev := filepath.Join(dir, "crate-preview.png")
	code, stImp, stderr := clitest1.RunCapture(t, "import", subGLB, "-normalize-size", "1.5", "-o", impScene, "-preview", impPrev, "-size", "32x24", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln import: exit %d, stderr=%s", code, stderr)
	}
	var impDoc clibakemaps.ImportResult
	clitest1.DecodeOne(t, stImp, &impDoc)
	if impDoc.Triangles == 0 || impDoc.Preview != impPrev {
		t.Errorf("import result unexpected: %+v", impDoc)
	}
	if _, err := os.Stat(impPrev); err != nil {
		t.Errorf("missing import preview %q: %v", impPrev, err)
	}
	// Verify generated scene passes kiln check cleanly.
	if code, _, stderr := clitest1.RunCapture(t, "check", impScene); code != clicore.ExitOK {
		t.Errorf("imported scene failed kiln check (exit %d): %s", code, stderr)
	}

	// 4. kiln scopes on PNG + visual chart.
	chartPath := filepath.Join(dir, "scopes.png")
	code, stSc, stderr := clitest1.RunCapture(t, "scopes", matSphere, "-o", chartPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln scopes: exit %d, stderr=%s", code, stderr)
	}
	var scDoc clitintmask.ScopesResult
	clitest1.DecodeOne(t, stSc, &scDoc)
	if scDoc.Width != 48 || scDoc.Height != 48 || scDoc.MeanLuma <= 0 {
		t.Errorf("scopes metrics unexpected: %+v", scDoc)
	}
	chartImg := clitest2.DecodePNGFile(t, chartPath)
	if chartImg.Bounds().Dx() != 512 || chartImg.Bounds().Dy() != 256 {
		t.Errorf("scopes chart dims=%v, want 512x256", chartImg.Bounds())
	}

	// 5. Compositor backdrop: -bg-color and -bg-image.
	outBgCol := filepath.Join(dir, "bg-col.png")
	code, _, stderr = clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-bg-color", "#ff00aa", "-o", outBgCol, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("-bg-color render: exit %d, stderr=%s", code, stderr)
	}
	bgColImg := clitest2.DecodePNGFile(t, outBgCol)
	// Top-left corner (0,0) sees sky and must equal exact #ff00aa.
	c00 := bgColImg.RGBAAt(0, 0)
	if c00 != (color.RGBA{R: 255, G: 0, B: 170, A: 255}) {
		t.Errorf("top-left pixel with -bg-color #ff00aa = %+v, want (255,0,170,255)", c00)
	}

	// Create a solid green backplate PNG and composite over it.
	platePath := filepath.Join(dir, "plate.png")
	plate := image.NewRGBA(image.Rect(0, 0, 16, 9))
	for y := range 9 {
		for x := range 16 {
			plate.SetRGBA(x, y, color.RGBA{R: 20, G: 210, B: 60, A: 255})
		}
	}
	if err := mediaexr.WritePNG(platePath, plate); err != nil {
		t.Fatal(err)
	}
	outBgImg := filepath.Join(dir, "bg-img.png")
	code, _, stderr = clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-bg-image", platePath, "-o", outBgImg, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("-bg-image render: exit %d, stderr=%s", code, stderr)
	}
	bgImgOut := clitest2.DecodePNGFile(t, outBgImg)
	cPlate := bgImgOut.RGBAAt(0, 0)
	if cPlate != (color.RGBA{R: 20, G: 210, B: 60, A: 255}) {
		t.Errorf("top-left pixel with -bg-image = %+v, want (20,210,60,255)", cPlate)
	}
}
