package sceneface

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// The bust the ARKit tests shape, as presetHeadSculpt in the CLI tests sculpts it: a skull, a jaw with a fold between the lips at bustMouthY, a nose standing out of the face, a neck and shoulders, every part an ellipsoid mirror-symmetric about x = 0.
const bustMouthY = 1.548

// writeBust writes the bust as an OBJ in dir.
func writeBust(t *testing.T, dir string) {
	t.Helper()
	var o objWriter
	ellipsoid := func(c, radii [3]float64, lat, lon int, fold bool) {
		o.sphere(c, 1, lat, lon, func(_, n [3]float64) [3]float64 {
			p := [3]float64{c[0] + n[0]*radii[0], c[1] + n[1]*radii[1], c[2] + n[2]*radii[2]}
			if fold && p[2] > c[2] {
				// A fold between the lips across the middle of the lower face, pressed in along the surface's normal.
				d := 0.006 * math.Exp(-math.Pow((p[1]-bustMouthY)/0.003, 2)) * (1 - smooth(0.022, 0.034, math.Abs(p[0])))
				p = scenecore3.Sub3(p, scenesculpt.Scale3(scenesculpt.Unit3([3]float64{n[0] / radii[0], n[1] / radii[1], n[2] / radii[2]}), d))
			}
			return p
		}, nil)
	}
	ellipsoid([3]float64{0, 1.62, 0}, [3]float64{0.075, 0.105, 0.095}, 48, 64, false)      // skull
	ellipsoid([3]float64{0, 1.54, 0.025}, [3]float64{0.062, 0.06, 0.07}, 64, 96, true)     // jaw
	ellipsoid([3]float64{0, 1.595, 0.098}, [3]float64{0.012, 0.025, 0.018}, 16, 16, false) // nose
	ellipsoid([3]float64{0, 1.45, -0.01}, [3]float64{0.05, 0.08, 0.05}, 16, 24, false)     // neck
	ellipsoid([3]float64{0, 1.36, -0.01}, [3]float64{0.2, 0.05, 0.1}, 24, 32, false)       // shoulders
	if err := os.WriteFile(filepath.Join(dir, "bust.obj"), []byte(o.b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func smooth(a, b, x float64) float64 {
	t := min(1, max(0, (x-a)/(b-a)))
	return t * t * (3 - 2*t)
}

func loadBust(t *testing.T) *scenemodel.Built {
	t.Helper()
	dir := t.TempDir()
	writeBust(t, dir)
	sc, _, err := sceneclothedit1.LoadBytes(filepath.Join(dir, "w.scene.yaml"), scenecore8.WrapModelYAML("bust", "bust", "bust.obj"), scenecore2.LoadOptions{FS: os.DirFS(dir)})
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load: %v", err)
	}
	return sc.Built
}

// shapeField is one morph target's world displacement of every visible vertex at rest, in the order VisibleDrawableParts lists them.
type shapeField struct {
	rest  [][3]float64
	delta map[string][][3]float64
}

func shapeFields(t *testing.T, b *scenemodel.Built) shapeField {
	t.Helper()
	f := shapeField{delta: map[string][][3]float64{}}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, dp := range scenecore5.VisibleDrawableParts(b) {
		p := &dp.D.Parts[dp.Pi]
		m := scenecore5.RestVertexMatrices(dp.D, p, jms)
		at := len(f.rest)
		for v, pos := range p.Mesh.Positions {
			w := m(v).TransformPoint(pos)
			f.rest = append(f.rest, [3]float64{float64(w.X), float64(w.Y), float64(w.Z)})
		}
		names := dp.D.MorphTargetNames()
		targets := dp.D.MorphTargets(dp.Pi)
		for ti, name := range names {
			d := f.delta[name]
			for len(d) < at {
				d = append(d, [3]float64{})
			}
			for v := range p.Mesh.Positions {
				var dw [3]float64
				if ti < len(targets) && v < len(targets[ti].Positions) {
					q := m(v).Mat3().MulVec3(targets[ti].Positions[v])
					dw = [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
				}
				d = append(d, dw)
			}
			f.delta[name] = d
		}
	}
	for name, d := range f.delta {
		for len(d) < len(f.rest) {
			d = append(d, [3]float64{})
		}
		f.delta[name] = d
	}
	return f
}

// arkitRegion is where on the bust an ARKit shape may move the surface, in face heights (chin to crown) up from the chin: between lo and hi, on the face's front unless back is set, and on its own side for a shape named Left or Right.
func arkitRegion(lm *FaceLandmarks, name string) (lo, hi float64, back bool) {
	h := lm.Top - lm.Chin
	v := func(y float64) float64 { return (y - lm.Chin) / h }
	eyes, brows, nose, mouth := v(lm.Eyes), v(lm.Brows), v(lm.Nose), v(lm.Mouth)
	switch {
	case strings.HasPrefix(name, "eye"):
		return nose, brows + 0.1, false
	case strings.HasPrefix(name, "brow"):
		return eyes, 1, false
	case strings.HasPrefix(name, "noseSneer"):
		return mouth, eyes, false
	case strings.HasPrefix(name, "cheek"):
		return -0.1, eyes, false
	case strings.HasPrefix(name, "jaw"):
		// The jaw turns everything below the lips, fading down the neck and round its back.
		return math.Inf(-1), mouth + 0.01, true
	}
	return -0.1, eyes, false
}

// mirrorKey is a rest position rounded to 10 µm, mirrored about x = 0 when flip is set.
type mirrorKey [3]int64

func keyOf(p [3]float64, flip bool) mirrorKey {
	if flip {
		p[0] = -p[0]
	}
	return mirrorKey{int64(math.Round(p[0] * 1e5)), int64(math.Round(p[1] * 1e5)), int64(math.Round(p[2] * 1e5))}
}

// mirrorName is an ARKit shape's partner on the other side of the face, or the name itself for a shape on both.
func mirrorName(name string) string {
	switch {
	case strings.HasSuffix(name, "Left"):
		return strings.TrimSuffix(name, "Left") + "Right"
	case strings.HasSuffix(name, "Right"):
		return strings.TrimSuffix(name, "Right") + "Left"
	}
	return name
}

// TestARKitShapesOnBust holds the ARKit set to the contract issue #2722 asks of it, on a symmetric bust: the 52 shapes under ARKit's names in ARKit's order, each moving only its region of the face (the eyes, brows, cheeks and nose above the lips, the mouth shapes about the mouth, the jaw below the lips) and a Left or Right shape only its own side, but for jawLeft, jawRight, mouthLeft and mouthRight, which slide the whole jaw or mouth; every Left shape is the mirror image of its Right shape and every other shape of itself; jawOpen opens the mouth, dropping the lower lip and chin while the upper lip stays; the visemes follow; and a second run is the same to the bit.
func TestARKitShapesOnBust(t *testing.T) {
	b := loadBust(t)
	reps, lm, err := AddFaceShapes(b, []string{"arkit", "visemes"})
	if err != nil {
		t.Fatal(err)
	}
	if lm.Front != "+z" || math.Abs(lm.Center[0]) > 1e-6 || math.Abs(lm.Mouth-bustMouthY) > 0.008 || !slices.Contains(lm.Measured, "nose") || !slices.Contains(lm.Measured, "mouth") {
		t.Fatalf("landmarks %+v: want +z, centred, with the measured nose and the mouth at the fold at %g", lm, bustMouthY)
	}
	want := append(slices.Clone(scenecore1.ARKitShapeNames), scenecore1.VisemeShapeNames...)
	if len(scenecore1.ARKitShapeNames) != 52 || len(reps) != len(want) {
		t.Fatalf("%d shapes, want %d: the 52 ARKit shapes and the %d visemes", len(reps), len(want), len(scenecore1.VisemeShapeNames))
	}
	for i, r := range reps {
		if r.Name != want[i] || (r.Vertices == 0) != (r.Name == "viseme_sil") {
			t.Errorf("shape %d is %s moving %d vertices, want %s", i, r.Name, r.Vertices, want[i])
		}
	}
	f := shapeFields(t, b)
	h := lm.Top - lm.Chin
	at := map[mirrorKey]int{}
	for v, p := range f.rest {
		at[keyOf(p, false)] = v
	}
	for _, name := range scenecore1.ARKitShapeNames {
		d := f.delta[name]
		maxL := 0.0
		for _, dv := range d {
			maxL = max(maxL, scenesculpt.Norm3(dv))
		}
		lo, hi, back := arkitRegion(lm, name)
		// jawLeft, jawRight, mouthLeft and mouthRight slide the whole jaw or mouth toward a side; the other Left and Right shapes move their own side.
		side := 0.0
		switch {
		case slices.Contains([]string{"jawLeft", "jawRight", "mouthLeft", "mouthRight"}, name):
		case strings.HasSuffix(name, "Left"):
			side = 1
		case strings.HasSuffix(name, "Right"):
			side = -1
		}
		for v, dv := range d {
			l := scenesculpt.Norm3(dv)
			if l < 0.02*maxL {
				continue
			}
			p := f.rest[v]
			u, vv := (p[0]-lm.Center[0])/lm.HalfWidth, (p[1]-lm.Chin)/h
			if vv < lo || vv > hi || (!back && p[2] < lm.Center[2]) || side*u < -0.15 {
				t.Errorf("%s moves %v (u %.3f, v %.3f) by %.4g m, outside its region v %.3f..%.3f", name, p, u, vv, l, lo, hi)
				break
			}
		}
		// The mirror: the partner's displacement of the mirrored vertex, mirrored back.
		m := f.delta[mirrorName(name)]
		pairs := 0
		for v, p := range f.rest {
			o, ok := at[keyOf(p, true)]
			if !ok {
				continue
			}
			pairs++
			got, mir := d[v], m[o]
			mir[0] = -mir[0]
			if scenesculpt.Dist3(got, mir) > 1e-6+1e-4*maxL {
				t.Errorf("%s moves %v by %v, %s its mirror by %v", name, p, got, mirrorName(name), m[o])
				break
			}
		}
		if pairs < len(f.rest)/2 {
			t.Fatalf("only %d of %d vertices have a mirror image", pairs, len(f.rest))
		}
	}

	// jawOpen drops the lips and chin below the mouth line and leaves the upper lip.
	var upper, lower, chin []float64
	for v, p := range f.rest {
		if p[2] < lm.Center[2]+0.5*lm.HalfDepth || math.Abs(p[0]-lm.Center[0]) > 0.3*lm.HalfWidth {
			continue
		}
		dy := f.delta["jawOpen"][v][1]
		switch dv := (p[1] - lm.Mouth) / h; {
		case dv > 0.015 && dv < 0.06:
			upper = append(upper, dy)
		case dv < -0.02 && dv > -0.08:
			lower = append(lower, dy)
		case p[1] < lm.Chin+0.02*h && p[1] > lm.Chin-0.05*h:
			chin = append(chin, dy)
		}
	}
	mean := func(xs []float64) float64 {
		s := 0.0
		for _, x := range xs {
			s += x
		}
		return s / float64(max(1, len(xs)))
	}
	if len(upper) == 0 || len(lower) == 0 || len(chin) == 0 || mean(lower) > -0.02*h || mean(chin) > -0.02*h || math.Abs(mean(upper)) > 0.1*math.Abs(mean(lower)) {
		t.Errorf("jawOpen moves the upper lip %.4g m (%d), the lower lip %.4g m (%d) and the chin %.4g m (%d); want the lower lip and chin down by over %.4g m and the upper lip still", mean(upper), len(upper), mean(lower), len(lower), mean(chin), len(chin), 0.02*h)
	}

	again := loadBust(t)
	if _, _, err := AddFaceShapes(again, []string{"arkit", "visemes"}); err != nil {
		t.Fatal(err)
	}
	for i, d := range b.Drawables {
		for pi := range d.Parts {
			if !reflect.DeepEqual(d.MorphTargets(pi), again.Drawables[i].MorphTargets(pi)) {
				t.Fatalf("drawable %d part %d: a second run's targets differ", i, pi)
			}
		}
	}
}
