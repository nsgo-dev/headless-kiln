package clitests14

import (
	"image"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

const stoolCAD = `version: 1
name: stool
materials:
  paint: {color: '#a03828', roughness: 0.6}
parts:
  - {name: seat, material: paint, primitive: box, size: [1, 0.12, 1], move: [0, 0.8, 0]}
  - {name: post, material: paint, primitive: box, size: [0.3, 0.8, 0.3], move: [0, 0.4, 0]}
`

const blockCAD = `version: 1
name: block
materials:
  paint: {color: '#a03828', roughness: 0.6}
parts:
  - {name: block, material: paint, primitive: box, size: [1, 0.7, 0.8], move: [0, 0.35, 0]}
`

const floorSize = 96

// shot runs args with a square picture as output and returns it.
func shot(t *testing.T, name string, args ...string) *image.RGBA {
	t.Helper()
	out := filepath.Join(t.TempDir(), name+".png")
	args = slices.Concat(args, []string{"-o", out, "-size", "96x96", "-device", "cpu"})
	if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
		t.Fatalf("%v: exit %d, stderr=%s", args, code, stderr)
	}
	return clitest1.ReadPNG(t, out)
}

func brightness(img *image.RGBA, x, y int) int {
	c := img.RGBAAt(x, y)
	return (int(c.R)*3 + int(c.G)*6 + int(c.B)) / 10
}

// around lists the pixels of a -transparent picture that show nothing of the model.
func around(clear *image.RGBA) []image.Point {
	var ps []image.Point
	for y := range floorSize {
		for x := range floorSize {
			if clear.RGBAAt(x, y).A == 0 {
				ps = append(ps, image.Pt(x, y))
			}
		}
	}
	return ps
}

// A model file rendered without flags stands on light, nearly grey paper with one shadow, which starts at its foot, and the path tracer draws the same paper and shadow.
func TestRenderStudioFloor(t *testing.T) {
	block := filepath.Join(t.TempDir(), "block.cad.yaml")
	clitest2.WriteFile(t, block, blockCAD)
	img := shot(t, "raster", "render", block)
	paper := around(shot(t, "clear", "render", block, "-transparent"))
	if n := len(paper); n < floorSize*floorSize/5 || n > floorSize*floorSize*4/5 {
		t.Fatalf("%d of %d pixels show no model", n, floorSize*floorSize)
	}
	dark := 255
	for _, p := range []image.Point{{X: 1, Y: 1}, {X: floorSize - 2, Y: 1}, {X: 1, Y: floorSize - 2}, {X: floorSize - 2, Y: floorSize - 2}} {
		c := img.RGBAAt(p.X, p.Y)
		if lo, hi := min(c.R, c.G, c.B), max(c.R, c.G, c.B); hi-lo > 20 || lo < 150 {
			t.Errorf("the paper is %v at %v, want it light and nearly grey", c, p)
		}
		dark = min(dark, brightness(img, p.X, p.Y))
	}
	shadow := map[image.Point]bool{}
	for _, p := range paper {
		if brightness(img, p.X, p.Y) < dark-12 {
			shadow[p] = true
		}
	}
	if len(shadow) < 40 {
		t.Errorf("only %d pixels of the paper lie in shadow", len(shadow))
	}
	// The key comes from the front, so the block stands before the middle of its shadow and leaves a sliver of it on the other side.
	if blobs := largest(shadow); blobs < len(shadow)*3/4 {
		t.Errorf("the shadow falls apart: its largest piece has %d of its %d pixels", blobs, len(shadow))
	}

	traced := shot(t, "traced", "render", block, "-renderer", "pathtrace", "-spp", "8")
	off := 0
	for _, p := range paper {
		if d := brightness(img, p.X, p.Y) - brightness(traced, p.X, p.Y); d > 2 || d < -2 {
			off++
		}
	}
	// The two may disagree about pixels the model only touches.
	if off > len(paper)/50 {
		t.Errorf("the path tracer draws %d of %d pixels of the paper differently", off, len(paper))
	}

	plain := shot(t, "plain", "render", block, "-studio-floor=false")
	for _, p := range paper {
		if c := plain.RGBAAt(p.X, p.Y); c != plain.RGBAAt(1, 1) {
			t.Fatalf("-studio-floor=false draws %v at %v and %v in the corner", c, p, plain.RGBAAt(1, 1))
		}
	}
}

// largest is the size of the biggest connected part of ps.
func largest(ps map[image.Point]bool) int {
	best := 0
	seen := map[image.Point]bool{}
	for p := range ps {
		if seen[p] {
			continue
		}
		seen[p] = true
		todo, n := []image.Point{p}, 0
		for len(todo) > 0 {
			q := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			n++
			for _, d := range []image.Point{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
				if r := q.Add(d); ps[r] && !seen[r] {
					seen[r] = true
					todo = append(todo, r)
				}
			}
		}
		best = max(best, n)
	}
	return best
}

// The post is darker right under the seat than near its foot's height once its creases are shaded, which the toon look and -transparent do without.
func TestStudioFloorShadesCreases(t *testing.T) {
	stool := filepath.Join(t.TempDir(), "stool.cad.yaml")
	clitest2.WriteFile(t, stool, stoolCAD)
	args := []string{"render", stool, "-view", "front"}
	open, shaded := shot(t, "open", append(args, "-studio-floor=false")...), shot(t, "shaded", args...)
	column := func(img *image.RGBA) (under, middle int) {
		top := 0
		for y := range floorSize {
			// The seat is the wide part, so the pixel beside the post tells where it ends.
			if a, b := img.RGBAAt(floorSize/2, y), img.RGBAAt(floorSize/4, y); a.R > a.B+30 && b.R > b.B+30 {
				top = y
			}
		}
		return brightness(img, floorSize/2, top+3), brightness(img, floorSize/2, top+floorSize/3)
	}
	u0, m0 := column(open)
	u1, m1 := column(shaded)
	if u1*m0 >= u0*m1*95/100 {
		t.Errorf("under the seat the post is %d of %d, and %d of %d without the floor; want it darker", u1, m1, u0, m0)
	}
}

// A part framed by -frame-object fills the picture, and a clip is framed once for all its poses.
func TestFrameObjectAndClipFill(t *testing.T) {
	dir := t.TempDir()
	scene := filepath.Join(dir, "posts.scene.yaml")
	clitest2.WriteFile(t, scene, `version: 4
name: Posts
layers:
  - name: main
    objects:
      - id: sun
        "y": 4
        rotX: -0.9
        light:
          kind: directional
      - id: wall
        posZ: -5
        mesh: box
      - id: post
        x: 2
        scaleY: 2
        mesh: box
`)
	img := shot(t, "post", "render", scene, "-frame-object", "post", "-isolate", "post", "-transparent", "-orbit", "30,20")
	if h := height(img); h < floorSize*80/100 || h > floorSize*95/100 {
		t.Errorf("the post is %d of %d pixels high", h, floorSize)
	}

	walk := filepath.Join(dir, "walk.glb")
	clitest4.WritePlantedWalkGLB(t, walk)
	out := filepath.Join(dir, "frames")
	if code, _, stderr := clitest1.RunCapture(t, "frames", walk, "-fps", "4", "-transparent", "-size", "96x96", "-device", "cpu", "-o", out); code != clicore.ExitOK {
		t.Fatalf("frames: exit %d, stderr=%s", code, stderr)
	}
	all := image.NewRGBA(image.Rect(0, 0, floorSize, floorSize))
	for _, name := range clitest1.FrameFiles(t, out) {
		frame := clitest1.ReadPNG(t, filepath.Join(out, name))
		for i, a := range frame.Pix {
			all.Pix[i] = max(all.Pix[i], a)
		}
	}
	box := visible(all)
	if side := max(box.Dx(), box.Dy()); side < floorSize*80/100 || side > floorSize*95/100 || box.Min.X == 0 || box.Min.Y == 0 || box.Max.X == floorSize || box.Max.Y == floorSize {
		t.Errorf("the walk covers %v of a %d pixel frame", box, floorSize)
	}
}

func height(img *image.RGBA) int { return visible(img).Dy() }

// visible is the box of what a -transparent picture shows.
func visible(img *image.RGBA) image.Rectangle {
	var box image.Rectangle
	for y := range floorSize {
		for x := range floorSize {
			if img.RGBAAt(x, y).A > 0 {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

// A turntable of a model file stands on the same paper, and -studio-preset lights it like the other renders.
func TestTurntableStudioFloorAndPreset(t *testing.T) {
	stool := filepath.Join(t.TempDir(), "stool.cad.yaml")
	clitest2.WriteFile(t, stool, stoolCAD)
	frame := func(args ...string) *image.RGBA {
		t.Helper()
		out := t.TempDir()
		args = slices.Concat([]string{"turntable", stool, "-frames", "2", "-size", "96x96", "-sheet=false", "-device", "cpu", "-o", out}, args)
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d, stderr=%s", args, code, stderr)
		}
		return clitest1.ReadPNG(t, filepath.Join(out, clitest1.FrameFiles(t, out)[0]))
	}
	usual, plain, rim := frame(), frame("-studio-floor=false"), frame("-studio-preset", "rim")
	if a, b := brightness(usual, floorSize/2, 2), brightness(plain, floorSize/2, 2); a <= b+15 {
		t.Errorf("the paper is no brighter than the plain backdrop: %d and %d", a, b)
	}
	if slices.Equal(usual.Pix, rim.Pix) {
		t.Error("-studio-preset rim changed nothing")
	}
	if code, _, stderr := clitest1.RunCapture(t, "turntable", stool, "-studio-preset", "nonsense", "-o", t.TempDir()); code != clicore.ExitUsage {
		t.Errorf("-studio-preset nonsense: exit %d, stderr=%s", code, stderr)
	}
}

const glossCAD = `version: 1
name: gloss
materials:
  lacquer: {color: '#08080a', roughness: 0.06}
parts:
  - {name: ball, material: lacquer, primitive: sphere, radius: 0.5, segments: 96, move: [0, 0.5, 0]}
`

// A path-traced ball of black lacquer shows the key and the rim light as softboxes, a nearly white patch each, on a dark surface, and no point of light.
func TestGlossShowsSoftboxes(t *testing.T) {
	ball := filepath.Join(t.TempDir(), "gloss.cad.yaml")
	clitest2.WriteFile(t, ball, glossCAD)
	img := shot(t, "gloss", "render", ball, "-renderer", "pathtrace", "-orbit", "30,13")
	bright, dark, inside := map[image.Point]bool{}, 0, 0
	for y := range floorSize {
		for x := range floorSize {
			if dx, dy := x-floorSize/2, y-floorSize/2; dx*dx+dy*dy > 35*35 {
				continue
			}
			inside++
			switch v := brightness(img, x, y); {
			case v > 170:
				bright[image.Pt(x, y)] = true
			case v < 110:
				dark++
			}
		}
	}
	if dark < inside*4/5 {
		t.Errorf("%d of the %d pixels on the ball are dark, want nearly all", dark, inside)
	}
	whole := len(bright)
	if whole < 20 || whole > inside/10 {
		t.Errorf("%d of the %d pixels on the ball are bright, want a softbox or two", whole, inside)
	}
	if n := largest(bright); n < 12 {
		t.Errorf("the largest bright patch has %d pixels, no more than a point of light", n)
	}
}

const whiteAndChromeCAD = `version: 1
name: pair
materials:
  enamel: {color: '#f2f2f0', roughness: 0.3}
  chrome: {color: '#f0f0f0', roughness: 0.04, metallic: 1}
parts:
  - {name: enamel, material: enamel, primitive: sphere, radius: 0.5, segments: 96, move: [-0.5, 0.5, 0]}
  - {name: chrome, material: chrome, primitive: sphere, radius: 0.5, segments: 96, move: [0.5, 0.5, 0]}
`

// A path-traced white ball keeps its shading, and a chrome one shows light and dark shapes rather than a glow.
func TestTracedWhiteAndChrome(t *testing.T) {
	pair := filepath.Join(t.TempDir(), "pair.cad.yaml")
	clitest2.WriteFile(t, pair, whiteAndChromeCAD)
	img := shot(t, "pair", "render", pair, "-renderer", "pathtrace", "-orbit", "0,10")
	look := func(left, right int) (burnt, dark, light, all int) {
		for y := range floorSize {
			for x := left; x < right; x++ {
				if dx, dy := x-(left+right)/2, y-floorSize/2; dx*dx+dy*dy > 17*17 {
					continue
				}
				all++
				switch v := brightness(img, x, y); {
				case v >= 254:
					burnt++
					light++
				case v > 200:
					light++
				case v < 90:
					dark++
				}
			}
		}
		return burnt, dark, light, all
	}
	if burnt, dark, _, all := look(4, floorSize/2); burnt*50 > all || dark > 0 {
		t.Errorf("of the %d pixels on the white ball %d are plain white and %d dark", all, burnt, dark)
	}
	if _, dark, light, all := look(floorSize/2, floorSize-4); dark*6 < all || light*10 < all {
		t.Errorf("of the %d pixels on the chrome ball %d are dark and %d light, want plenty of both", all, dark, light)
	}
}

const mattCAD = `version: 1
name: matt
materials:
  soot: {color: '#101010', roughness: 1}
parts:
  - {name: ball, material: soot, primitive: sphere, radius: 0.5, segments: 96, move: [0, 0.5, 0]}
`

// A softbox that hangs right behind a path-traced model leaves no bright line around it: a ball of soot is nowhere brighter than the backdrop beside it.
func TestLampsBehindTheModelStayOut(t *testing.T) {
	ball := filepath.Join(t.TempDir(), "matt.cad.yaml")
	clitest2.WriteFile(t, ball, mattCAD)
	for _, orbit := range []string{"146,-35", "-22,-25"} {
		img := shot(t, "matt", "render", ball, "-renderer", "pathtrace", "-orbit="+orbit)
		paper := 0
		for i := range floorSize {
			for _, p := range []image.Point{{X: i, Y: 0}, {X: 0, Y: i}, {X: floorSize - 1, Y: i}} {
				paper = max(paper, brightness(img, p.X, p.Y))
			}
		}
		for y := range floorSize {
			for x := range floorSize {
				if v := brightness(img, x, y); v > paper+25 {
					t.Errorf("-orbit %s: pixel %d,%d has brightness %d, the backdrop at most %d", orbit, x, y, v, paper)
				}
			}
		}
	}
}

// Every copy of a model that frames are drawn from side by side stands on the same paper, so the light does not change from frame to frame.
func TestFramesWorkersShareThePaper(t *testing.T) {
	dir := t.TempDir()
	walk := filepath.Join(dir, "walk.glb")
	clitest4.WritePlantedWalkGLB(t, walk)
	frames := func(workers string) (pix [][]uint8) {
		out := filepath.Join(dir, "w"+workers)
		if code, _, stderr := clitest1.RunCapture(t, "frames", walk, "-fps", "4", "-size", "48x48", "-device", "cpu", "-workers", workers, "-o", out); code != clicore.ExitOK {
			t.Fatalf("frames: exit %d, stderr=%s", code, stderr)
		}
		for _, name := range clitest1.FrameFiles(t, out) {
			pix = append(pix, clitest1.ReadPNG(t, filepath.Join(out, name)).Pix)
		}
		return pix
	}
	if alone, shared := frames("1"), frames("3"); !slices.EqualFunc(alone, shared, slices.Equal) {
		t.Error("the frames differ between -workers 1 and 3")
	}
}
