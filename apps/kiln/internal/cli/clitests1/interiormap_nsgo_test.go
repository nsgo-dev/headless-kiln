package clitests1

import (
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/interiormap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
)

// Wall classes of the test's flat-coloured atlas, which paints every cell's back wall, left wall, right wall, floor and ceiling a colour of their own.
const (
	wallNone = iota
	wallBack
	wallLeft
	wallRight
	wallFloor
	wallCeiling
)

// wallAt is the wall a bake camera BackWallRatio(depth) of a cell from the back wall sees at cell point (x, y), from 0 to 1 with y down.
func wallAt(x, y, depth float64) int {
	dx, dy := x-0.5, y-0.5
	switch half := interiormap.BackWallRatio(depth) / 2; {
	case math.Abs(dx) < half && math.Abs(dy) < half:
		return wallBack
	case math.Abs(dx) > math.Abs(dy) && dx < 0:
		return wallLeft
	case math.Abs(dx) > math.Abs(dy):
		return wallRight
	case dy < 0:
		return wallCeiling
	}
	return wallFloor
}

var wallColors = map[int]color.RGBA{wallBack: {230, 20, 20, 255}, wallLeft: {20, 210, 20, 255}, wallRight: {20, 20, 230, 255}, wallFloor: {210, 20, 210, 255}, wallCeiling: {210, 210, 20, 255}}

// wallOf classifies a rendered pixel by the wall colour it shows, wallNone for anything else.
func wallOf(c color.RGBA) int {
	r, g, b := int(c.R), int(c.G), int(c.B)
	switch {
	case r > g+80 && b > g+80:
		return wallFloor
	case r > g+80 && r > b+80:
		return wallBack
	case g > r+80 && g > b+80:
		return wallLeft
	case b > r+80 && b > g+80:
		return wallRight
	case r > b+80 && g > b+80:
		return wallCeiling
	}
	return wallNone
}

// interiormapNSGo runs kiln interiormap -engine nsgo on a two-floor modern building, writing the NSGo Game files into a directory below the atlas's, and returns the result and that directory.
func interiormapNSGo(t *testing.T) (climatops.InteriormapResult, string) {
	t.Helper()
	dir := t.TempDir()
	sc, _, err := scenespline.BuildBuilding(scenespline.BuildingSpec{Style: scenespline.BuildingStyleModern, Floors: 2, Seed: 2})
	if err != nil {
		t.Fatal(err)
	}
	glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "building.glb")
	if err := os.WriteFile(in, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "nsgo")
	code, stdout, stderr := clitest1.RunCapture(t, "interiormap", "-atlas", filepath.Join(dir, "rooms.png"), "-rooms", "2", "-variants", "unlit,lit", "-cell", "32", "-depth", "1", "-device", "cpu",
		"-facade", in, "-o", filepath.Join(out, "block.glb"), "-lit-ratio", "0.5", "-engine", "nsgo", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("interiormap failed (%d): %s %s", code, stderr, stdout)
	}
	var doc climatops.InteriormapResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout)
	}
	if doc.NSGo == nil || doc.Facade == nil || len(doc.Facade.Windows) == 0 {
		t.Fatalf("result %s", stdout)
	}
	return doc, out
}

// interiormapRenderCPU renders s through cam at w x h on the CPU with a transparent background.
func interiormapRenderCPU(t *testing.T, s *sceneclothedit1.Scene, cam *scene3d.Camera, w, h int) *image.RGBA {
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

// frontWindows returns the windows facing the way most of them face.
func frontWindows(ws []interiormap.Window) []interiormap.Window {
	key := func(w interiormap.Window) [2]int64 {
		return [2]int64{int64(math.Round(w.Normal[0] * 10)), int64(math.Round(w.Normal[2] * 10))}
	}
	count := map[[2]int64]int{}
	var best [2]int64
	for _, w := range ws {
		count[key(w)]++
		if count[key(w)] > count[best] {
			best = key(w)
		}
	}
	var out []interiormap.Window
	for _, w := range ws {
		if key(w) == best {
			out = append(out, w)
		}
	}
	return out
}

func vec3Of(a [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

// windowAxes returns a window's outward normal and the world directions of its +u and its -v, as kiln interiormap levels them.
func windowAxes(w interiormap.Window) (n, right, up math3d.Vec3) {
	n = vec3Of(w.Normal)
	right = math3d.Vec3{Y: 1}.Cross(n).Norm()
	return n, right, n.Cross(right)
}

// TestInteriormapNSGoScene loads the material and scene kiln interiormap -engine nsgo writes with NSGo Game and draws them on the CPU: the windows' model carries each window's cell in TEXCOORD_0, every window pixel shows the wall the Go reference interiormap.CellUV finds for its view ray, the back wall slides across the window as the camera swings off its axis, and an oblique view of the facade matches its golden.
func TestInteriormapNSGoScene(t *testing.T) {
	doc, out := interiormapNSGo(t)
	n := doc.NSGo
	for _, p := range []string{n.Scene, n.Shell, n.Windows, n.Material, n.Shader} {
		if filepath.Dir(p) != out {
			t.Errorf("%s is not beside the facade in %s", p, out)
		}
	}
	// -atlas lies outside the project, the directory of -o, so the material binds a copy beside the facade.
	if n.Atlas != filepath.Join(out, "rooms.png") {
		t.Errorf("atlas %s, want the copy in %s", n.Atlas, out)
	}

	raw, err := os.ReadFile(n.Material)
	if err != nil {
		t.Fatal(err)
	}
	mat, err := resource.ParseAs[*resource.Material](raw)
	if err != nil {
		t.Fatalf("material: %v\n%s", err, raw)
	}
	s := mat.Params.Scalars
	if mat.Shader != interiormap.WGSLFile || mat.Params.Textures[interiormap.WGSLRooms].Path != "rooms.png" || mat.Filter != "linear" || mat.Repeat == nil || *mat.Repeat ||
		s[interiormap.WGSLCols] != 2 || s[interiormap.WGSLRows] != 2 || s[interiormap.WGSLDepth] != 1 || s[interiormap.WGSLCell] != 32 {
		t.Errorf("material:\n%s", raw)
	}

	sraw, err := os.ReadFile(n.Scene)
	if err != nil {
		t.Fatal(err)
	}
	sdoc, err := sceneformat.ParseWith(sraw, sceneformat.ParseOptions{File: n.Scene})
	if err != nil {
		t.Fatal(err)
	}
	var shell, windows *sceneformat.ObjectDoc
	lights := 0
	for i := range sdoc.Layers[0].Objects {
		switch o := &sdoc.Layers[0].Objects[i]; {
		case o.ID == interiormap.NSGoObjectShell:
			shell = o
		case o.ID == interiormap.NSGoObjectWindows:
			windows = o
		case o.Light != nil:
			lights++
		}
	}
	if shell == nil || windows == nil || lights == 0 || shell.Model != "block.shell.glb" || shell.Material != "" || windows.Model != "block.windows.glb" || windows.Material != "block.interior.material.yaml" {
		t.Fatalf("scene:\n%s", sraw)
	}

	scene, ds, err := sceneclothedit1.Load(n.Scene, scenecore2.LoadOptions{})
	if err != nil || scene == nil || scene.Built == nil {
		t.Fatalf("load %s: %v %v", n.Scene, err, ds)
	}
	// Every window vertex's TEXCOORD_0.x lies in [2*cell, 2*cell+1] for the cell TEXCOORD_1 names, and nothing of the shell draws as a window.
	cells := map[int]bool{}
	for _, d := range scene.Built.Drawables {
		for _, p := range d.Parts {
			if d.Object != interiormap.NSGoObjectWindows {
				if p.Material.Shader != nil {
					t.Errorf("shell part %q draws through a custom shader", p.Material.Name)
				}
				continue
			}
			if p.Material.Shader == nil || len(p.Mesh.UV2s) != len(p.Mesh.UVs) {
				t.Fatalf("window part %q: shader %v, %d UVs and %d UV2s", p.Material.Name, p.Material.Shader != nil, len(p.Mesh.UVs), len(p.Mesh.UV2s))
			}
			for i, uv := range p.Mesh.UVs {
				c := p.Mesh.UV2s[i].X
				if u := uv.X - interiormap.NSGoCellStride*c; u < -1e-4 || u > 1+1e-4 {
					t.Fatalf("window vertex %d: TEXCOORD_0 %v for cell %g", i, uv, c)
				}
				cells[int(c)] = true
			}
		}
	}
	if len(cells) < 2 {
		t.Errorf("the windows show cells %v, want several", cells)
	}

	// The oblique golden draws the facade with the rooms it baked.
	cx, radius := interiormap.Bounds(scene.Built)
	front := frontWindows(doc.Facade.Windows)
	fn, fright, _ := windowAxes(front[0])
	center := vec3Of(cx)
	gdir := fn.Scale(float32(math.Cos(35 * math.Pi / 180))).Add(fright.Scale(float32(math.Sin(35 * math.Pi / 180)))).Add(math3d.Vec3{Y: 0.15}).Norm()
	gdist := 2.4 * radius
	gcam := scene3d.NewPerspectiveCamera(center.Add(gdir.Scale(float32(gdist))), float32(2*math.Asin(radius/gdist)/1.6), 64.0/36, float32(gdist*0.05), float32(gdist+2*radius))
	gcam.LookAt(center, math3d.Vec3{Y: 1})
	golden := interiormapRenderCPU(t, scene, gcam, 64, 36)
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests1", "testdata", "interiormap-nsgo-oblique.png"), golden, clitest1.PixelTolerance)

	// Repaint the bound atlas wall by wall, so each window pixel tells which wall it shows.
	ar := doc.Atlas.AtlasReport
	flat := image.NewRGBA(image.Rect(0, 0, ar.Width, ar.Height))
	for y := range ar.Height {
		for x := range ar.Width {
			cxp := (float64(x%ar.Cell) + 0.5) / float64(ar.Cell)
			cyp := (float64(y%ar.Cell) + 0.5) / float64(ar.Cell)
			flat.SetRGBA(x, y, wallColors[wallAt(cxp, cyp, ar.Depth)])
		}
	}
	if err := mediaexr.WritePNG(n.Atlas, flat); err != nil {
		t.Fatal(err)
	}
	flatScene, ds, err := sceneclothedit1.Load(n.Scene, scenecore2.LoadOptions{})
	if err != nil || flatScene == nil {
		t.Fatalf("load %s: %v %v", n.Scene, err, ds)
	}

	w := front[len(front)/2]
	wn, wright, wup := windowAxes(w)
	wc := vec3Of(w.Center)
	const size = 96
	span := max(w.Width, w.Height)
	dist := 2.5 * span
	fov := 2 * math.Atan(0.6*span/dist)
	// look renders the window from dist away, swung yaw degrees about the vertical toward its +u side, and returns, for the pixels well inside it, the share showing the wall CellUV predicts, the mean u of the back wall's pixels, and the pixel counts of the left and right walls.
	look := func(yaw float64) (agree, backU float64, left, right int) {
		sin, cos := math.Sincos(yaw * math.Pi / 180)
		dir := wn.Scale(float32(cos)).Add(wright.Scale(float32(sin)))
		cam := scene3d.NewPerspectiveCamera(wc.Add(dir.Scale(float32(dist))), float32(fov), 1, float32(dist*0.1), float32(dist*4))
		cam.LookAt(wc, math3d.Vec3{Y: 1})
		img := interiormapRenderCPU(t, flatScene, cam, size, size)
		fwd := cam.Rot.RotateVec3(math3d.Vec3{Z: -1})
		camR := cam.Rot.RotateVec3(math3d.Vec3{X: 1})
		camU := cam.Rot.RotateVec3(math3d.Vec3{Y: 1})
		th := math.Tan(fov / 2)
		known, same, backs := 0, 0, 0
		for y := range size {
			for x := range size {
				nx := float32((2*(float64(x)+0.5)/size - 1) * th)
				ny := float32((1 - 2*(float64(y)+0.5)/size) * th)
				d := fwd.Add(camR.Scale(nx)).Add(camU.Scale(ny)).Norm()
				tt := wc.Sub(cam.Pos).Dot(wn) / d.Dot(wn)
				hit := cam.Pos.Add(d.Scale(tt)).Sub(wc)
				u := float64(hit.Dot(wright))/w.Width + 0.5
				v := -float64(hit.Dot(wup))/w.Height + 0.5
				if u < 0.1 || u > 0.9 || v < 0.1 || v > 0.9 {
					continue
				}
				got := wallOf(img.RGBAAt(x, y))
				if got == wallNone {
					continue
				}
				cu, cv := interiormap.CellUV(u, v, [3]float64{float64(d.Dot(wright)), -float64(d.Dot(wup)), -float64(d.Dot(wn))}, ar.Depth)
				// Within a texel of a corner of the room, linear filtering blends two walls, so only the rest counts.
				want, e := wallAt(cu, cv, ar.Depth), 1/float64(ar.Cell)
				if wallAt(cu-e, cv, ar.Depth) != want || wallAt(cu+e, cv, ar.Depth) != want || wallAt(cu, cv-e, ar.Depth) != want || wallAt(cu, cv+e, ar.Depth) != want {
					continue
				}
				known++
				if got == want {
					same++
				}
				switch got {
				case wallBack:
					backs++
					backU += u
				case wallLeft:
					left++
				case wallRight:
					right++
				}
			}
		}
		if known < size*size/8 {
			t.Fatalf("yaw %g: only %d pixels inside the window show a wall", yaw, known)
		}
		return float64(same) / float64(known), backU / float64(max(backs, 1)), left, right
	}
	agree, back, left, right := look(0)
	t.Logf("head-on: %.3f agree with CellUV, back wall at u %.3f, left %d, right %d", agree, back, left, right)
	if agree < 0.98 {
		t.Errorf("head-on, %.3f of the window shows the wall CellUV finds, want at least 0.98", agree)
	}
	if math.Abs(back-0.5) > 0.03 {
		t.Errorf("head-on, the back wall centres at u %.3f, want 0.5", back)
	}
	oAgree, oBack, oLeft, oRight := look(30)
	t.Logf("30 degrees off: %.3f agree with CellUV, back wall at u %.3f, left %d, right %d", oAgree, oBack, oLeft, oRight)
	if oAgree < 0.98 {
		t.Errorf("30 degrees off, %.3f of the window shows the wall CellUV finds, want at least 0.98", oAgree)
	}
	// Seen from its +u side, the room's left wall opens up and the back wall slides toward the camera.
	if oBack < back+0.15 {
		t.Errorf("30 degrees off, the back wall centres at u %.3f against %.3f head-on: it does not slide with the view", oBack, back)
	}
	if oLeft < 3*max(oRight, 1) || oLeft <= left {
		t.Errorf("30 degrees off, the left wall covers %d pixels and the right %d (head-on %d and %d): the side walls do not turn with the view", oLeft, oRight, left, right)
	}
}

func TestInteriormapNSGoUsage(t *testing.T) {
	for _, args := range [][]string{
		{"interiormap", "-atlas", "a.png", "-facade", "b.glb", "-o", "o.glb", "-engine", "godot"},
		{"interiormap", "-facade", "b.glb", "-o", "o.glb", "-engine", "nsgo"},
		{"interiormap", "-atlas", "a.png", "-engine", "nsgo"},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}
