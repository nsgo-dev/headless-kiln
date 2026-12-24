package spritephysics

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/nsgo-game/pkg/physics"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/assetcheck"
)

// teeLowestRow is the lowest opaque row of the tee frame, whose untrimmed 24x24 sprite is transparent below it.
const teeLowestRow = 15

// nsgoTestSheet traces two frames at tolerance 0: tee, a T (a cap over a narrower stem) in the top of an untrimmed 24x24 frame with the centre pivot, so its pieces are concave together and its bounding box reaches 8 pixels below its lowest opaque row; and ring, the ring of engineSheet trimmed out of a 12x10 sprite with its pivot at the bottom centre.
func nsgoTestSheet(t *testing.T) (*Sheet, []byte) {
	t.Helper()
	img := paint(32, 24, func(x, y int) bool {
		if x < 24 {
			return y >= 4 && y < 9 && x >= 2 && x < 22 || y >= 9 && y <= teeLowestRow && x >= 9 && x < 15
		}
		x -= 24
		return x >= 1 && x < 7 && y >= 1 && y < 7 && !(x >= 3 && x < 5 && y >= 3 && y < 5)
	})
	atlas := `{"frames":{
		"tee":{"frame":{"x":0,"y":0,"w":24,"h":24},"rotated":false,"trimmed":false,"spriteSourceSize":{"x":0,"y":0,"w":24,"h":24},"sourceSize":{"w":24,"h":24}},
		"ring":{"frame":{"x":24,"y":0,"w":8,"h":8},"rotated":false,"trimmed":true,"spriteSourceSize":{"x":3,"y":1,"w":8,"h":8},"sourceSize":{"w":12,"h":10},"pivot":{"x":0.5,"y":1}}}}`
	af, err := mediasprite.SpriteAtlasFrames([]byte(atlas), 32, 24)
	if err != nil {
		t.Fatal(err)
	}
	opts := DefaultOptions()
	opts.Tolerance, opts.MinArea = 0, 1
	s, err := Trace(img, "sheet.png", AtlasFrames(af, "sheet", nil), opts)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return s, buf.Bytes()
}

// writeNSGoProject writes the sheet, its NSGo Game atlas and its scene of body kind into a fresh project directory, and returns it.
func writeNSGoProject(t *testing.T, s *Sheet, sheetPNG []byte, kind string) string {
	t.Helper()
	dir := t.TempDir()
	atlas, err := EncodeNSGoAtlas(s, "sheet.png")
	if err != nil {
		t.Fatal(err)
	}
	scene, err := EncodeNSGoScene(s, "sheet", "sheet.nsgo", EngineOptions{Body: kind})
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"sheet.png": sheetPNG, "sheet.nsgo.json": atlas, "sheet.scene.yaml": scene} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// buildNSGoScene parses the project's scene strictly, its physics components checked against NSGo Game's own schema, and builds it and its physics with NSGo Game's project resolver, as the game would.
func buildNSGoScene(t *testing.T, dir string) (*sceneformat.BuiltScene, *sceneformat.PhysicsScene) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "sheet.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	reg := sceneformat.NewComponentRegistry()
	if err := sceneformat.RegisterPhysicsComponents(reg); err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: "sheet.scene.yaml", Components: reg})
	if err != nil {
		t.Fatal(err)
	}
	res := project.NewResolver(os.DirFS(dir)).ForScene("sheet.scene.yaml")
	built, err := sceneformat.Build(doc, res)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := sceneformat.BuildPhysics(built, nil, res)
	if err != nil {
		t.Fatal(err)
	}
	return built, ps
}

func frameNamed(t *testing.T, s *Sheet, name string) FrameShapes {
	t.Helper()
	for _, f := range s.Frames {
		if f.Name == name {
			return f
		}
	}
	t.Fatalf("no frame %q", name)
	return FrameShapes{}
}

func loopArea(pts [][2]float64) float64 {
	a := 0.0
	for i := range pts {
		j := (i + 1) % len(pts)
		a += pts[i][0]*pts[j][1] - pts[j][0]*pts[i][1]
	}
	return a / 2
}

// TestNSGoAtlasAndScene checks that NSGo Game reads the atlas and scene kiln writes as kiln means them: game check passes, every frame keeps its pivot, trim and pieces, and the colliders the scene builds are kiln's pieces where the sprite stands.
func TestNSGoAtlasAndScene(t *testing.T) {
	s, sheetPNG := nsgoTestSheet(t)
	if tee, ring := frameNamed(t, s, "tee"), frameNamed(t, s, "ring"); tee.Stats.Pieces < 2 || tee.Stats.Holes != 0 || ring.Stats.Holes != 1 {
		t.Fatalf("tee should be concave and ring a ring: %+v %+v", tee.Stats, ring.Stats)
	}
	dir := writeNSGoProject(t, s, sheetPNG, BodyStatic)
	rep, err := assetcheck.Check(os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK() || rep.Scenes != 1 || rep.Atlases != 1 {
		t.Fatalf("game check: %d scenes, %d atlases, problems %+v", rep.Scenes, rep.Atlases, rep.Problems)
	}
	atlas, err := project.NewResolver(os.DirFS(dir)).Atlas("sheet.nsgo")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range s.Frames {
		nf, ok := atlas.Frames[f.Name]
		if !ok {
			t.Fatalf("atlas lacks frame %q", f.Name)
		}
		if float64(nf.PivotX) != f.Pivot[0] || float64(nf.PivotY) != f.Pivot[1] || int(nf.OffsetX) != f.OffsetX || int(nf.OffsetY) != f.OffsetY || int(nf.Width) != f.SourceW || int(nf.Height) != f.SourceH {
			t.Fatalf("frame %q reads back as %+v", f.Name, nf)
		}
		var pieces [][][2]float64
		for _, p := range f.Polygons {
			pieces = append(pieces, p.Pieces...)
		}
		if len(nf.Shapes) != len(pieces) {
			t.Fatalf("frame %q has %d shapes, want %d", f.Name, len(nf.Shapes), len(pieces))
		}
		for i, piece := range pieces {
			for k, v := range piece {
				if got := nf.Shapes[i][k]; math.Abs(float64(got.X)-v[0]) > 1e-4 || math.Abs(float64(got.Y)-v[1]) > 1e-4 {
					t.Fatalf("frame %q shape %d vertex %d is %v, want %v", f.Name, i, k, got, v)
				}
			}
		}
	}

	_, ps := buildNSGoScene(t, dir)
	frames, xs, ys, _, _ := NSGoLayout(s)
	for fi, f := range frames {
		var built []physics.Shape
		for _, b := range ps.World2D.Bodies {
			if b.Tag == f.Name {
				built = append(built, b.Shape)
			}
		}
		var pieces [][][2]float64
		for _, p := range f.Polygons {
			pieces = append(pieces, p.Pieces...)
		}
		if len(built) != len(pieces) {
			t.Fatalf("%s builds %d collider parts, want one per piece, %d", f.Name, len(built), len(pieces))
		}
		for i, piece := range pieces {
			sh := built[i]
			if sh.Kind != physics.ShapePolygon {
				t.Fatalf("%s part %d is a %v", f.Name, i, sh.Kind)
			}
			want := make([][2]float64, len(piece))
			for k, v := range piece {
				want[k] = [2]float64{v[0] - f.Pivot[0] + xs[fi], v[1] - f.Pivot[1] + ys[fi]}
			}
			got := make([][2]float64, sh.Polygon.Count)
			for k := range got {
				got[k] = [2]float64{float64(sh.Polygon.Vertices[k].X), float64(sh.Polygon.Vertices[k].Y)}
			}
			// NewPolygon drops vertices lying on an edge, so each built vertex is one of the piece's and both enclose the same area.
			for _, g := range got {
				near := false
				for _, w := range want {
					near = near || math.Hypot(g[0]-w[0], g[1]-w[1]) < 1e-3
				}
				if !near {
					t.Fatalf("%s part %d vertex %v is none of the piece's %v", f.Name, i, g, want)
				}
			}
			if ga, wa := loopArea(got), loopArea(want); math.Abs(ga-wa) > 1e-3 || wa <= 0 {
				t.Fatalf("%s part %d encloses %v, the piece %v", f.Name, i, ga, wa)
			}
		}
	}
}

// TestNSGoSpriteRestsOnOutline drops the tee's dynamic body onto a static floor in NSGo Game's 2D physics and checks that it comes to rest on its lowest opaque row, 8 pixels below which its frame's box would have stopped it.
func TestNSGoSpriteRestsOnOutline(t *testing.T) {
	s, sheetPNG := nsgoTestSheet(t)
	_, ps := buildNSGoScene(t, writeNSGoProject(t, s, sheetPNG, BodyDynamic))
	tee := frameNamed(t, s, "tee")
	bottom := 0.0
	for _, p := range tee.Polygons {
		for _, piece := range p.Pieces {
			for _, v := range piece {
				bottom = max(bottom, v[1])
			}
		}
	}
	if bottom != teeLowestRow+1 {
		t.Fatalf("the tee's pieces reach y %v, want the bottom of row %d", bottom, teeLowestRow)
	}
	const floorTop = 96.0
	ps.Rigid2D.GravityY = 600
	ps.Rigid2D.AddBody(physics.NewRigidBox(200, floorTop+10, 800, 20, 0))
	for range 240 {
		ps.Step(time.Second / 60)
	}
	b, ok := ps.Bodies2D[tee.Name]
	if !ok {
		t.Fatalf("no body for %s", tee.Name)
	}
	bo := b.UserData.(*sceneformat.BuiltObject)
	y := float64(bo.Sprite.Y)
	want := floorTop - (bottom - tee.Pivot[1])
	box := floorTop - (float64(tee.SourceH) - tee.Pivot[1])
	if math.Abs(y-want) > 0.5 || math.Abs(float64(bo.Sprite.Rotation)) > 0.01 {
		t.Fatalf("the tee rests with its origin at y %v turned %v, want y %v on its outline (its frame's box would stop at %v)", y, bo.Sprite.Rotation, want, box)
	}
	if rb := ps.RigidBodies2D[tee.Name]; math.Abs(float64(rb.VY)) > 1 {
		t.Fatalf("the tee still moves at %v", rb.VY)
	}
}

// TestNSGoDynamicSpriteKeepsPieces checks that NSGo Game gives the tee's dynamic body a compound of its pieces rather than their convex hull, which would fill the notches beside its stem.
func TestNSGoDynamicSpriteKeepsPieces(t *testing.T) {
	s, sheetPNG := nsgoTestSheet(t)
	_, ps := buildNSGoScene(t, writeNSGoProject(t, s, sheetPNG, BodyDynamic))
	tee := frameNamed(t, s, "tee")
	pieces := 0
	for _, p := range tee.Polygons {
		pieces += len(p.Pieces)
	}
	if pieces < 2 {
		t.Fatalf("the tee has %d pieces, want a concave outline of several", pieces)
	}
	rb, ok := ps.RigidBodies2D[tee.Name]
	if !ok {
		t.Fatalf("no rigid body for %s", tee.Name)
	}
	if rb.Shape.Kind != physics.ShapeCompound || rb.Shape.Compound == nil || len(rb.Shape.Compound.Children) != pieces {
		t.Fatalf("the tee's dynamic body collides on a %v, want a compound of its %d pieces", rb.Shape.Kind, pieces)
	}
}
