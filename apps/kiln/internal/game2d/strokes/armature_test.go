package strokes

import (
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/lottie"
)

// armDoc is a two-bone arm lying along y = 48: the upper arm from the shoulder at x = 16 to the elbow at x = 64 and the forearm on to the hand at x = 112, posed by POSES, and a stroke drawn along it every 8 pixels with STROKE's extra keys.
const armDoc = `version: 1
width: 128
height: 64
end: 9
armature:
  bones:
    - {name: upper, head: [16, 48], tail: [64, 48]}
    - {name: fore, parent: upper, head: [64, 48], tail: [112, 48]}
  poses:
POSES
layers:
  - name: arm
    modifiers: [{type: armature}]
    frames:
      - frame: 1
        strokes:
          - {thickness: 4STROKE, points: [[16, 48], [24, 48], [32, 48], [40, 48], [48, 48], [56, 48], [64, 48], [72, 48], [80, 48], [88, 48], [96, 48], [104, 48], [112, 48]]}
`

// bendPoses rotates the forearm from rest at frame 1 to 90 degrees anticlockwise on screen, pointing up, at frame 9.
const bendPoses = `    - {frame: 1, bones: {fore: {}}}
    - {frame: 9, bones: {fore: {rotation: -90}}}`

func arm(t *testing.T, poses, stroke string) *Doc {
	t.Helper()
	return parse(t, strings.NewReplacer("POSES", poses, "STROKE", stroke).Replace(armDoc))
}

func armPoints(d *Doc, frame int) []vpoint {
	return Evaluate(d, frame).layers[0].strokes[0].pts
}

// rotAbout is (x, y) turned deg degrees clockwise on screen about (cx, cy).
func rotAbout(x, y, cx, cy, deg float64) (float64, float64) {
	s, c := math.Sincos(deg * math.Pi / 180)
	dx, dy := x-cx, y-cy
	return cx + dx*c - dy*s, cy + dx*s + dy*c
}

// TestArmatureBendsTwoBoneArm checks the issue's acceptance: a two-bone arm bends its stroke at the elbow, the shoulder side staying put and the hand side turning rigidly with the forearm, eased between pose keys.
func TestArmatureBendsTwoBoneArm(t *testing.T) {
	d := arm(t, bendPoses, "")
	for i, p := range armPoints(d, 1) {
		if p.x != float64(16+8*i) || p.y != 48 {
			t.Errorf("rest pose moved point %d to %v,%v", i, p.x, p.y)
		}
	}
	for _, tc := range []struct {
		frame int
		deg   float64
	}{{5, -45}, {9, -90}} {
		pts := armPoints(d, tc.frame)
		for i, p := range pts {
			x := float64(16 + 8*i)
			wx, wy := x, 48.0
			switch {
			case x <= 40:
			case x >= 88:
				wx, wy = rotAbout(x, 48, 64, 48, tc.deg)
			default:
				continue // the elbow blends the two bones
			}
			// Automatic weights leak 1 / (1 + 24²)² of the other bone 24 pixels from the elbow.
			if math.Hypot(p.x-wx, p.y-wy) > 1e-3 {
				t.Errorf("frame %d point %d at %.3f,%.3f, want %.3f,%.3f", tc.frame, i, p.x, p.y, wx, wy)
			}
		}
		if e := pts[6]; math.Abs(e.x-64) > 1e-9 || math.Abs(e.y-48) > 1e-9 {
			t.Errorf("frame %d elbow moved to %v,%v", tc.frame, e.x, e.y)
		}
		// Bending keeps the stroke about as long: the corner is rounded off, not stretched.
		_, length := arcLengths(pts, false)
		if length > 96+1e-6 || length < 90 {
			t.Errorf("frame %d stroke length %.2f, want a little under 96", tc.frame, length)
		}
	}
	// Frame 9 draws the forearm upright and nothing where it lay.
	img := Evaluate(d, 9).Render(1)
	if a := img.RGBAAt(64, 8).A; a == 0 {
		t.Error("frame 9 draws nothing on the raised forearm")
	}
	if a := img.RGBAAt(100, 48).A; a != 0 {
		t.Errorf("frame 9 still draws the forearm at rest, alpha %d", a)
	}
	rest := Evaluate(d, 1).Render(1)
	if rest.RGBAAt(100, 48).A == 0 || rest.RGBAAt(64, 8).A != 0 {
		t.Error("frame 1 does not draw the arm at rest")
	}
}

func TestArmatureDefaultEnd(t *testing.T) {
	// A cut-out file draws once and poses its bones later: without an explicit end it runs to the last pose.
	d := parse(t, strings.NewReplacer("end: 9\n", "", "POSES", bendPoses, "STROKE", "").Replace(armDoc))
	if d.End != 9 || d.Frames() != 9 {
		t.Fatalf("default end %d (%d frames), want the last pose at 9", d.End, d.Frames())
	}
	if hand := armPoints(d, d.End)[12]; math.Abs(hand.x-64) > 1e-3 || math.Abs(hand.y-0) > 1e-3 {
		t.Errorf("last frame draws the hand at %.3f,%.3f, want it raised to 64,0", hand.x, hand.y)
	}
}

func TestArmaturePoseKeys(t *testing.T) {
	// Each bone eases between the keys naming it, by the earlier key's easing, and holds outside them.
	d := arm(t, `    - {frame: 1, easing: ease-in, bones: {fore: {}}}
    - {frame: 5, bones: {upper: {}}}
    - {frame: 9, bones: {fore: {rotation: -90}}}`, ", bone: fore")
	r := d.rig()
	for _, tc := range []struct {
		t, want float64
	}{{0, 0}, {1, 0}, {5, -90 * 0.25}, {9, -90}, {20, -90}} {
		if got := r.offsets(tc.t)[1].Rotation * 180 / math.Pi; math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("forearm at frame %v turned %v degrees, want %v", tc.t, got, tc.want)
		}
	}
	if !r.moves() {
		t.Error("an armature whose forearm turns does not move")
	}
	if arm(t, "    - {frame: 3, bones: {fore: {rotation: 10}}}", "").rig().moves() {
		t.Error("an armature with one pose moves")
	}
}

func TestArmatureBindings(t *testing.T) {
	// A stroke bound to the forearm turns with it rigidly, even where it lies along the upper arm.
	pts := armPoints(arm(t, bendPoses, ", bone: fore"), 9)
	for i, p := range pts {
		wx, wy := rotAbout(float64(16+8*i), 48, 64, 48, -90)
		if math.Hypot(p.x-wx, p.y-wy) > 1e-9 {
			t.Errorf("bound point %d at %v,%v, want %v,%v", i, p.x, p.y, wx, wy)
		}
	}
	// A point's own weights blend its bones; weighting only a still bone pins it.
	d := parse(t, strings.NewReplacer("POSES", bendPoses, "STROKE", "").Replace(strings.Replace(armDoc, "[[16, 48], [24, 48]", "[{co: [88, 48], weights: {upper: 1, fore: 1}}, {co: [104, 48], weights: {upper: 0}}", 1)))
	pts = armPoints(d, 9)
	if p := pts[0]; math.Abs(p.x-76) > 1e-9 || math.Abs(p.y-36) > 1e-9 {
		t.Errorf("half-weighted point at %v,%v, want halfway between rest 88,48 and turned 64,24", p.x, p.y)
	}
	if p := pts[1]; p.x != 104 || p.y != 48 {
		t.Errorf("pinned point moved to %v,%v", p.x, p.y)
	}
}

func TestArmatureHierarchy(t *testing.T) {
	// Turning the upper arm turns the whole arm about the shoulder, the forearm following its parent, whatever the weights.
	pts := armPoints(arm(t, "    - {frame: 1, bones: {upper: {rotation: 90}}}", ""), 1)
	for i, p := range pts {
		wx, wy := rotAbout(float64(16+8*i), 48, 16, 48, 90)
		if math.Hypot(p.x-wx, p.y-wy) > 1e-9 {
			t.Errorf("point %d at %v,%v, want %v,%v", i, p.x, p.y, wx, wy)
		}
	}
	// Location moves a root's head on the canvas and scale stretches a bone along its length.
	pts = armPoints(arm(t, "    - {frame: 1, bones: {upper: {location: [10, -4]}, fore: {scale: [2, 1]}}}", ", bone: fore"), 1)
	for i, p := range pts {
		wx := 64 + 2*float64(8*i-48) + 10
		if math.Abs(p.x-wx) > 1e-9 || math.Abs(p.y-44) > 1e-9 {
			t.Errorf("point %d at %v,%v, want %v,44", i, p.x, p.y, wx)
		}
	}
}

func TestArmatureOnlyBendsItsLayers(t *testing.T) {
	d := arm(t, bendPoses, "")
	d.Layers[0].Modifiers = nil
	for i, p := range armPoints(d, 9) {
		if p.x != float64(16+8*i) || p.y != 48 {
			t.Errorf("a layer without the armature modifier moved point %d", i)
		}
	}
}

func TestArmatureParseErrors(t *testing.T) {
	for _, tc := range []struct {
		name, from, to, field string
	}{
		{"unknown parent", "parent: upper", "parent: shin", "armature.bones[1].parent"},
		{"zero-length bone", "tail: [112, 48]", "tail: [64, 48]", "armature.bones[1].tail"},
		{"unknown pose bone", "fore: {rotation: -90}", "hand: {rotation: -90}", "armature.poses[1].bones.hand"},
		{"pose order", "frame: 9, bones", "frame: 1, bones", "armature.poses[1].frame"},
		{"unknown stroke bone", "thickness: 4", "thickness: 4, bone: hand", "layers[0].frames[0].strokes[0].bone"},
		{"unknown weight bone", "[16, 48], [24", "{co: [16, 48], weights: {hand: 1}}, [24", "layers[0].frames[0].strokes[0].points[0].weights"},
		{"empty weights", "[16, 48], [24", "{co: [16, 48], weights: {}}, [24", "layers[0].frames[0].strokes[0].points[0].weights"},
	} {
		src := strings.Replace(strings.NewReplacer("POSES", bendPoses, "STROKE", "").Replace(armDoc), tc.from, tc.to, 1)
		_, ds := Parse("x.strokes.yaml", []byte(src))
		if len(ds) != 1 || ds[0].Field != tc.field {
			t.Errorf("%s: diagnostics %v, want one on %s", tc.name, ds, tc.field)
		}
	}
	for _, tc := range []struct {
		name, from, to, field string
	}{
		// Without an end the range runs to the last pose, so a far-off pose must meet the frame limit like a far-off keyframe.
		{"far-off pose", "frame: 9, bones", "frame: 5000000, bones", "end"},
		{"pose before frame 1", "frame: 1, bones", "frame: 0, bones", "armature.poses[0].frame"},
	} {
		src := strings.Replace(strings.NewReplacer("end: 9\n", "", "POSES", bendPoses, "STROKE", "").Replace(armDoc), tc.from, tc.to, 1)
		_, ds := Parse("x.strokes.yaml", []byte(src))
		if len(ds) != 1 || ds[0].Field != tc.field {
			t.Errorf("%s: diagnostics %v, want one on %s", tc.name, ds, tc.field)
		}
	}
	_, ds := Parse("x.strokes.yaml", []byte("version: 1\nwidth: 8\nheight: 8\nlayers:\n  - modifiers: [{type: armature}]\n    frames: [{frame: 1}]\n"))
	if len(ds) != 1 || ds[0].Field != "layers[0].modifiers[0].type" {
		t.Errorf("armature modifier without an armature: diagnostics %v", ds)
	}
}

// TestArmatureRoundTripAndDeterminism checks the YAML of an armature, its poses, a stroke's bone and a point's weights survives a round trip, and the posed frames render the same on every run.
func TestArmatureRoundTripAndDeterminism(t *testing.T) {
	src := strings.Replace(strings.NewReplacer("POSES", bendPoses, "STROKE", "").Replace(armDoc), "[[16, 48], [24, 48]", "[{co: [16, 48], weights: {upper: 0.25, fore: 0.75}}, [24, 48]", 1)
	src += "          - {bone: fore, points: [[70, 40], [90, 40]]}\n"
	d := parse(t, src)
	y, err := d.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	back, ds := Parse("back", y)
	if len(ds) > 0 {
		t.Fatalf("emitted YAML does not parse: %v\n%s", ds, y)
	}
	if y2, _ := back.Marshal(); !bytes.Equal(y, y2) {
		t.Errorf("YAML changes on a round trip:\n%s\n%s", y, y2)
	}
	for _, want := range []string{"armature:", "parent: upper", "rotation: -90", "bone: fore", "weights:"} {
		if !bytes.Contains(y, []byte(want)) {
			t.Errorf("emitted YAML lacks %q:\n%s", want, y)
		}
	}
	for n := 1; n <= 9; n++ {
		a, b := armPoints(d, n), armPoints(back, n)
		for i := range a {
			if a[i].x != b[i].x || a[i].y != b[i].y {
				t.Fatalf("frame %d point %d differs after a round trip", n, i)
			}
		}
	}
	_, first := Bake(back, 0.5)
	_, second := Bake(back, 0.5)
	for i := range first {
		if !bytes.Equal(first[i].Pix, second[i].Pix) {
			t.Fatalf("frame %d differs between runs", i+1)
		}
	}
}

// TestArmatureSVG checks each posed frame's SVG parses and puts its joints where the bent stroke's points are.
func TestArmatureSVG(t *testing.T) {
	d := arm(t, bendPoses, "")
	for _, n := range []int{1, 5, 9} {
		pts := armPoints(d, n)
		dec := xml.NewDecoder(bytes.NewReader(Evaluate(d, n).SVG(1)))
		var circles [][2]float64
		for {
			tok, err := dec.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("frame %d: SVG does not parse: %v", n, err)
			}
			if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "circle" {
				var c [2]float64
				for _, a := range se.Attr {
					switch a.Name.Local {
					case "cx":
						c[0], _ = strconv.ParseFloat(a.Value, 64)
					case "cy":
						c[1], _ = strconv.ParseFloat(a.Value, 64)
					}
				}
				circles = append(circles, c)
			}
		}
		if len(circles) != len(pts) {
			t.Fatalf("frame %d: %d joints for %d points", n, len(circles), len(pts))
		}
		for i, c := range circles {
			if math.Abs(c[0]-pts[i].x) > 1e-3 || math.Abs(c[1]-pts[i].y) > 1e-3 {
				t.Errorf("frame %d joint %d at %v, want %v,%v", n, i, c, pts[i].x, pts[i].y)
			}
		}
	}
}

// TestArmatureLottie checks a posed layer's Lottie path is keyed at every frame with the raster's bent points, its width and colour still, and that an armature that does not move bends a still path.
func TestArmatureLottie(t *testing.T) {
	d := arm(t, bendPoses, "")
	a, notes := d.Lottie("arm")
	if len(notes) != 0 || len(a.Layers) != 1 {
		t.Fatalf("%d layers, notes %q", len(a.Layers), notes)
	}
	items := groupItems(t, a.Layers[0])[0]
	path, _ := find[lottie.Path](items)
	st, _ := find[lottie.Stroke](items)
	if len(st.Width.Keys) != 0 || len(st.Color.Keys) != 0 {
		t.Errorf("width or colour animated: %+v", st)
	}
	if len(path.Shape.Keys) != 9 {
		t.Fatalf("path has %d keys, want one per frame", len(path.Shape.Keys))
	}
	for k, key := range path.Shape.Keys {
		pts := armPoints(d, k+1)
		if key.Time != float64(k) || key.Ease != lottie.Linear || len(key.Shape.Vertices) != len(pts) {
			t.Fatalf("key %d at %v with %d vertices", k, key.Time, len(key.Shape.Vertices))
		}
		for i, v := range key.Shape.Vertices {
			if math.Abs(v[0]-pts[i].x) > 1e-9 || math.Abs(v[1]-pts[i].y) > 1e-9 {
				t.Errorf("key %d vertex %d at %v, want %v,%v", k, i, v, pts[i].x, pts[i].y)
			}
		}
	}
	if _, err := a.Marshal(); err != nil {
		t.Fatal(err)
	}

	still := arm(t, "    - {frame: 1, bones: {fore: {rotation: -90}}}", ", bone: fore")
	a, _ = still.Lottie("still")
	path, _ = find[lottie.Path](groupItems(t, a.Layers[0])[0])
	b, ok := path.Shape.Static.(lottie.Bezier)
	if !ok {
		t.Fatalf("a still armature's path is animated: %+v", path.Shape)
	}
	if v := b.Vertices[len(b.Vertices)-1]; math.Abs(v[0]-64) > 1e-9 || math.Abs(v[1]) > 1e-9 {
		t.Errorf("still path ends at %v, want the raised hand at 64,0", v)
	}

	// A tween runs before the bones bend it, so even a still pose curves a tweened stroke round the elbow, and the path is keyed as the raster draws it.
	tween := parse(t, strings.NewReplacer("POSES", "    - {frame: 1, bones: {fore: {rotation: -90}}}", "    modifiers:", "    interpolate: true\n    modifiers:", "points: [[16, 48], [24, 48], [32, 48], [40, 48], [48, 48], [56, 48], [64, 48], [72, 48], [80, 48], [88, 48], [96, 48], [104, 48], [112, 48]]}", "points: [[30, 48], [40, 48]]}\n      - frame: 9\n        strokes:\n          - {thickness: 4, points: [[90, 48], [100, 48]]}", "STROKE", "").Replace(armDoc))
	a, notes = tween.Lottie("tween")
	if len(notes) != 0 {
		t.Fatalf("notes %q", notes)
	}
	path, _ = find[lottie.Path](groupItems(t, a.Layers[0])[0])
	if len(path.Shape.Keys) <= 2 {
		t.Fatalf("tweened path has %d keys, want the bend sampled", len(path.Shape.Keys))
	}
	for _, key := range path.Shape.Keys {
		frame := int(key.Time) + 1
		pts := armPoints(tween, frame)
		if float64(frame-1) != key.Time || len(key.Shape.Vertices) != len(pts) {
			t.Fatalf("key at %v with %d vertices", key.Time, len(key.Shape.Vertices))
		}
		for i, v := range key.Shape.Vertices {
			if math.Abs(v[0]-pts[i].x) > 1e-9 || math.Abs(v[1]-pts[i].y) > 1e-9 {
				t.Errorf("frame %d vertex %d at %v, want %v,%v", frame, i, v, pts[i].x, pts[i].y)
			}
		}
	}
}

// TestArmatureNSGo checks the NSGo Game scene of a posed frame builds with its line through the bent stroke's points.
func TestArmatureNSGo(t *testing.T) {
	d := arm(t, bendPoses, "")
	for _, n := range []int{5, 9} {
		_, built, notes := buildNSGo(t, d, n)
		if len(notes) != 0 {
			t.Errorf("notes %q", notes)
		}
		line := built.Layers[0].Lines[0].Line
		pts := armPoints(d, n)
		if len(line.Points) != len(pts) {
			t.Fatalf("frame %d: line of %d points, stroke of %d", n, len(line.Points), len(pts))
		}
		for i, p := range line.Points {
			if math.Abs(float64(p.X)-pts[i].x) > 1e-3 || math.Abs(float64(p.Y)-pts[i].y) > 1e-3 {
				t.Errorf("frame %d point %d at %v, want %v,%v", n, i, p, pts[i].x, pts[i].y)
			}
		}
	}
}

func TestArmatureFormatSpec(t *testing.T) {
	f, err := Format()
	if err != nil {
		t.Fatal(err)
	}
	spec := formspec.Spec(f)
	for _, want := range []string{"armature", "bones", "poses", "rotation", "weights", "parent"} {
		if !strings.Contains(spec, want) {
			t.Errorf("spec lacks %q:\n%s", want, spec)
		}
	}
}
