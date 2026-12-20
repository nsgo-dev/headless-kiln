package mediasprite

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// cardfitTestSheet draws a cols x rows sheet of cw x ch frames, each a different blob of ellipses with soft edges.
func cardfitTestSheet(cols, rows, cw, ch int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, cols*cw, rows*ch))
	for f := range cols * rows {
		ox, oy := (f%cols)*cw, (f/cols)*ch
		for y := range ch {
			for x := range cw {
				a := 0.0
				for k := range 3 {
					cx := float64(cw) * (0.3 + 0.2*float64((f+k)%3))
					cy := float64(ch) * (0.35 + 0.15*float64((f*2+k)%3))
					rx, ry := float64(cw)*(0.12+0.04*float64(k)), float64(ch)*(0.1+0.05*float64((f+k)%2))
					d := math.Hypot((float64(x)+0.5-cx)/rx, (float64(y)+0.5-cy)/ry)
					a = max(a, min(max((1.2-d)*2, 0), 1))
				}
				img.SetNRGBA(ox+x, oy+y, color.NRGBA{200, 120, 40, uint8(math.Round(a * 255))})
			}
		}
	}
	return img
}

// checkCovers fails when a pixel of the frame above the threshold, grown by dilate and clipped to the frame, pokes out of poly.
func checkCovers(t *testing.T, img *image.NRGBA, f CardfitFrame, poly [][2]float64, threshold, dilate float64) {
	t.Helper()
	for y := range f.H {
		for x := range f.W {
			if float64(img.NRGBAAt(f.X+x, f.Y+y).A) <= threshold*255 {
				continue
			}
			for _, c := range [][2]float64{{-dilate, -dilate}, {1 + dilate, -dilate}, {-dilate, 1 + dilate}, {1 + dilate, 1 + dilate}} {
				p := cfPt{min(max(float64(x)+c[0], 0), float64(f.W)), min(max(float64(y)+c[1], 0), float64(f.H))}
				if !CardfitContains(poly, p, 1e-3) {
					t.Fatalf("frame %s: pixel corner %v outside polygon %v", f.Name, p, poly)
				}
			}
		}
	}
}

func TestCardfitSheetCoversOpaquePixels(t *testing.T) {
	img := cardfitTestSheet(4, 2, 48, 40)
	frames, err := CardfitGridFrames("fx", img.Bounds().Dx(), img.Bounds().Dy(), 4, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []int{4, 6, 8} {
		for _, dilate := range []float64{0, 1, 2.5} {
			s, err := FitCardfitSheet(img, "fx.png", frames, CardfitOptions{Verts: k, Threshold: 0.02, Dilate: dilate})
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range s.Frames {
				if f.Empty || f.Vertices > k || f.Vertices < 3 || len(f.UVs) != f.Vertices || len(f.Triangles) != f.Vertices-2 {
					t.Fatalf("k=%d frame %s: %d vertices, %d uvs, %d triangles", k, f.Name, f.Vertices, len(f.UVs), len(f.Triangles))
				}
				checkCovers(t, img, f.CardfitFrame, f.Pixels, 0.02, dilate)
				for i, uv := range f.UVs {
					if uv[0] < 0 || uv[0] > 1 || uv[1] < 0 || uv[1] > 1 || math.Abs(uv[0]*float64(f.W)-f.Pixels[i][0]) > 1e-3 {
						t.Fatalf("frame %s: uv %v does not match pixel %v", f.Name, uv, f.Pixels[i])
					}
				}
				if dilate == 0 && f.Area > f.TrimArea+1e-6 {
					t.Fatalf("k=%d frame %s: polygon area %v above trimmed rectangle %v", k, f.Name, f.Area, f.TrimArea)
				}
			}
			if dilate == 0 && !(s.AreaVsTrim > 0 && s.AreaVsTrim <= 1) {
				t.Fatalf("k=%d: areaVsTrim %v", k, s.AreaVsTrim)
			}
		}
	}
}

func TestCardfitCircleOctagon(t *testing.T) {
	const size, r = 96, 30.0
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			if math.Hypot(float64(x)+0.5-size/2, float64(y)+0.5-size/2) <= r {
				img.SetNRGBA(x, y, color.NRGBA{255, 255, 255, 255})
			}
		}
	}
	frames := []CardfitFrame{{Name: "circle", W: size, H: size, SourceW: size, SourceH: size}}
	s, err := FitCardfitSheet(img, "circle.png", frames, CardfitOptions{Verts: 8, Threshold: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	f := s.Frames[0]
	// The pixel squares reach at most r + sqrt(2)/2 from the centre, and the least octagon around a circle of radius R is the regular one, 8 tan(pi/8) R^2.
	outer := r + math.Sqrt2/2
	best := 8 * math.Tan(math.Pi/8) * outer * outer
	if f.Vertices != 8 || f.Area < math.Pi*r*r || f.Area > best*1.01 {
		t.Fatalf("octagon: %d vertices, area %.1f, want 8 and within [%.1f, %.1f]", f.Vertices, f.Area, math.Pi*r*r, best*1.01)
	}
	t.Logf("octagon area %.1f, regular octagon %.1f, circle %.1f", f.Area, best, math.Pi*outer*outer)
	checkCovers(t, img, f.CardfitFrame, f.Pixels, 0.5, 0)
	s4, _ := FitCardfitSheet(img, "circle.png", frames, CardfitOptions{Verts: 4, Threshold: 0.5})
	if a := s4.Frames[0].Area; a > 4*outer*outer*1.01 || a < f.Area {
		t.Fatalf("quad area %.1f, want at most the bounding square %.1f and at least the octagon %.1f", a, 4*outer*outer, f.Area)
	}
}

func TestCardfitUnionCoversEveryFrame(t *testing.T) {
	img := cardfitTestSheet(3, 2, 40, 40)
	frames, _ := CardfitGridFrames("fx", 120, 80, 3, 2)
	s, err := FitCardfitSheet(img, "fx.png", frames, CardfitOptions{Verts: 8, Threshold: 0.02, Dilate: 1, Union: true})
	if err != nil {
		t.Fatal(err)
	}
	if s.Mode != "union" {
		t.Fatalf("mode %q", s.Mode)
	}
	for _, f := range s.Frames {
		if f.Vertices > 8 || !equalPts(f.Pixels, s.Frames[0].Pixels) {
			t.Fatalf("frame %s: union polygon differs between frames", f.Name)
		}
		for _, g := range s.Frames {
			checkCovers(t, img, g.CardfitFrame, f.Pixels, 0.02, 1)
		}
	}
	if _, err := FitCardfitSheet(img, "fx.png", []CardfitFrame{frames[0], {Name: "small", W: 10, H: 10}}, CardfitOptions{Verts: 8, Union: true}); err == nil {
		t.Fatal("union of frames of different sizes did not fail")
	}
}

func equalPts(a, b [][2]float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestCardfitDeterministicAndEngines(t *testing.T) {
	img := cardfitTestSheet(2, 2, 32, 32)
	frames, _ := CardfitGridFrames("fx", 64, 64, 2, 2)
	var first []byte
	for range 2 {
		s, err := FitCardfitSheet(img, "fx.png", frames, CardfitOptions{Verts: 8, Threshold: 0.02, Dilate: 1})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(s)
		if first != nil && !bytes.Equal(first, b) {
			t.Fatal("two fits of the same sheet differ")
		}
		first = b
	}
	s, _ := FitCardfitSheet(img, "fx.png", frames, CardfitOptions{Verts: 8, Threshold: 0.02, Dilate: 1})

	tp, err := EncodeCardfitTexturePacker(s)
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseCardfitFrames(tp)
	if err != nil || len(back) != 4 || back[2].Name != "fx_2" || back[2].X != 0 || back[2].Y != 32 {
		t.Fatalf("texturepacker frames read back as %+v, %v", back, err)
	}
	var tpDoc struct {
		Frames map[string]struct {
			Vertices   [][2]float64 `json:"vertices"`
			VerticesUV [][2]float64 `json:"verticesUV"`
			Triangles  [][3]int     `json:"triangles"`
		} `json:"frames"`
	}
	if err := json.Unmarshal(tp, &tpDoc); err != nil {
		t.Fatal(err)
	}
	f3 := tpDoc.Frames["fx_3"]
	if len(f3.Vertices) != s.Frames[3].Vertices || f3.VerticesUV[0][0] != s.Frames[3].Pixels[0][0]+32 || len(f3.Triangles) != len(f3.Vertices)-2 {
		t.Fatalf("texturepacker fx_3 = %+v", f3)
	}

	u, err := EncodeCardfitUnity(s)
	if err != nil {
		t.Fatal(err)
	}
	var uDoc struct {
		Frames []struct {
			Name      string    `json:"name"`
			Vertices  []float64 `json:"vertices"`
			Triangles []int     `json:"triangles"`
		} `json:"frames"`
	}
	if err := json.Unmarshal(u, &uDoc); err != nil || len(uDoc.Frames) != 4 {
		t.Fatalf("unity json: %v", err)
	}
	for i, f := range uDoc.Frames {
		if len(f.Vertices) != 2*s.Frames[i].Vertices || len(f.Triangles)%3 != 0 {
			t.Fatalf("unity frame %s: %d coords, %d indices", f.Name, len(f.Vertices), len(f.Triangles))
		}
		// Sprite.rect space is y up: the top of the frame is y = h.
		if math.Abs(f.Vertices[1]-(32-s.Frames[i].Pixels[0][1])) > 1e-3 {
			t.Fatalf("unity frame %s: y %v for image y %v", f.Name, f.Vertices[1], s.Frames[i].Pixels[0][1])
		}
		for j := 0; j < len(f.Vertices); j += 2 {
			if f.Vertices[j] < 0 || f.Vertices[j] > 32 || f.Vertices[j+1] < 0 || f.Vertices[j+1] > 32 {
				t.Fatalf("unity frame %s: vertex outside Sprite.rect", f.Name)
			}
		}
	}

	g := string(EncodeCardfitGodot(s))
	if strings.Count(g, "type=\"Polygon2D\"") != 4 || !strings.Contains(g, "res://fx.png") || strings.Count(g, "visible = false") != 3 {
		t.Fatalf("godot scene:\n%s", g)
	}

	py, err := EncodeCardfitUnreal(s, 2, 2)
	if err != nil || !bytes.Contains(py, []byte("BVC_EIGHT_VERTICES")) || !bytes.Contains(py, []byte(`"sub_images_horizontal", 2`)) || !bytes.Contains(py, []byte(`"alpha_threshold", 0.02`)) {
		t.Fatalf("unreal script (%v):\n%s", err, py)
	}
	s.MaxVerts = 6
	if _, err := EncodeCardfitUnreal(s, 2, 2); err == nil {
		t.Fatal("unreal accepted 6 vertices")
	}
}

func TestParseCardfitFramesKeepsOrderAndTrim(t *testing.T) {
	data := []byte(`{"frames": {
		"b": {"frame": {"x": 10, "y": 0, "w": 8, "h": 6}, "rotated": false, "trimmed": true, "spriteSourceSize": {"x": 2, "y": 3, "w": 8, "h": 6}, "sourceSize": {"w": 16, "h": 16}},
		"a": {"frame": {"x": 0, "y": 0, "w": 10, "h": 10}, "rotated": false, "trimmed": false, "spriteSourceSize": {"x": 0, "y": 0, "w": 10, "h": 10}, "sourceSize": {"w": 10, "h": 10}}
	}, "meta": {}}`)
	fr, err := ParseCardfitFrames(data)
	if err != nil || len(fr) != 2 || fr[0].Name != "b" || fr[0].OffsetX != 2 || fr[0].SourceW != 16 || fr[1].Name != "a" {
		t.Fatalf("frames %+v, %v", fr, err)
	}
	if _, err := ParseCardfitFrames([]byte(`{"frames": [{"filename": "r", "frame": {"x": 0, "y": 0, "w": 4, "h": 4}, "rotated": true}]}`)); err == nil {
		t.Fatal("rotated frame accepted")
	}
	kiln, err := ParseCardfitFrames([]byte(`{"trimmed": true, "cellWidth": 32, "cellHeight": 32, "frames": [{"name": "S_0001", "x": 4, "y": 0, "w": 12, "h": 20, "trim": [5, 6, 12, 20]}]}`))
	if err != nil || len(kiln) != 1 || kiln[0].Name != "S_0001" || kiln[0].X != 4 || kiln[0].OffsetY != 6 || kiln[0].SourceH != 32 {
		t.Fatalf("kiln frames %+v, %v", kiln, err)
	}
}

// TestCardfitNSGoScene encodes a trimmed frame, an empty frame and two frames of one name as an NSGo Game scene and reads the polygon2d cards back with NSGo Game: each card's points are its fitted pixels moved by the trim offset about the untrimmed frame's centre, its uv the same pixels on the sheet, and the empty frame keeps its grid cell without an object.
func TestCardfitNSGoScene(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	for y := 2; y < 8; y++ {
		for x := 22; x < 28; x++ {
			img.SetNRGBA(x, y, color.NRGBA{200, 80, 40, 255})
		}
	}
	for y := 4; y < 16; y++ {
		for x := 3; x < 9; x++ {
			img.SetNRGBA(x, y, color.NRGBA{40, 80, 200, 255})
		}
	}
	frames := []CardfitFrame{
		{Name: "a", X: 0, Y: 0, W: 10, H: 20, SourceW: 10, SourceH: 20},
		{Name: "b", X: 20, Y: 0, W: 10, H: 10, OffsetX: 3, OffsetY: 5, SourceW: 16, SourceH: 20},
		{Name: "a", X: 0, Y: 0, W: 10, H: 20, SourceW: 10, SourceH: 20},
		{Name: "blank", X: 30, Y: 10, W: 10, H: 10, SourceW: 10, SourceH: 10},
	}
	s, err := FitCardfitSheet(img, "fx.png", frames, CardfitOptions{Verts: 8, Threshold: 0.02, Dilate: 1})
	if err != nil {
		t.Fatal(err)
	}
	data, err := EncodeCardfitNSGo(s, "fx-cutout")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.Parse(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if doc.VirtualWidth != 32 || doc.VirtualHeight != 40 || len(doc.Layers) != 1 {
		t.Fatalf("scene %vx%v, %d layers; want a 2x2 grid of 16x20 cells", doc.VirtualWidth, doc.VirtualHeight, len(doc.Layers))
	}
	objs := doc.Layers[0].Objects
	if len(objs) != 3 || objs[0].ID != "a" || objs[1].ID != "b" || objs[2].ID != "a_2" {
		t.Fatalf("objects %+v", objs)
	}
	// Cell i of 16x20 puts a frame of sw x sh with its top left at ((i%2)*16 + (16-sw)/2, (i/2)*20 + (20-sh)/2) and its origin at that plus half its size.
	wantPos := [][2]float32{{8, 10}, {24, 10}, {8, 30}}
	for i, o := range objs {
		f := s.Frames[i]
		if o.X != wantPos[i][0] || o.Y != wantPos[i][1] {
			t.Errorf("%s at %v, %v; want %v", o.ID, o.X, o.Y, wantPos[i])
		}
		poly, ok, err := sceneformat.ExtractPolygon2D(&o, nil)
		if err != nil || !ok {
			t.Fatalf("%s: polygon2d %v, %v", o.ID, ok, err)
		}
		if poly.Texture.URI != "fx.png" || len(poly.Points) != f.Vertices || len(poly.UV) != f.Vertices || f.Vertices < 4 {
			t.Fatalf("%s: texture %q, %d points, %d uv, want %d", o.ID, poly.Texture.URI, len(poly.Points), len(poly.UV), f.Vertices)
		}
		for j, p := range f.Pixels {
			px := p[0] + float64(f.OffsetX) - float64(f.SourceW)/2
			py := p[1] + float64(f.OffsetY) - float64(f.SourceH)/2
			if math.Abs(float64(poly.Points[j].X)-px) > 1e-4 || math.Abs(float64(poly.Points[j].Y)-py) > 1e-4 {
				t.Errorf("%s point %d = %v, want %v, %v", o.ID, j, poly.Points[j], px, py)
			}
			if math.Abs(float64(poly.UV[j].X)-(p[0]+float64(f.X))) > 1e-4 || math.Abs(float64(poly.UV[j].Y)-(p[1]+float64(f.Y))) > 1e-4 {
				t.Errorf("%s uv %d = %v, want %v on the sheet", o.ID, j, poly.UV[j], p)
			}
		}
	}
	again, _ := EncodeCardfitNSGo(s, "fx-cutout")
	if !bytes.Equal(data, again) {
		t.Fatal("two encodings differ")
	}
}
