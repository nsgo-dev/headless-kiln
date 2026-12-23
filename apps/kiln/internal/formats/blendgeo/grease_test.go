package blendgeo

import (
	"encoding/base64"
	"encoding/binary"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// greaseTruth is a Grease Pencil component as Blender evaluates it: its depth order, materials and layer attributes, and each layer's name, opacity, transform column by column and the drawing it shows.
type greaseTruth struct {
	Depth3D    bool                 `json:"depth_3d"`
	Materials  []*string            `json:"materials"`
	Attributes map[string]attrTruth `json:"attributes"`
	Layers     []struct {
		Name    string  `json:"name"`
		Opacity float64 `json:"opacity"`
		Matrix  string  `json:"matrix"`
		Drawing *struct {
			CurveOffsets string               `json:"curve_offsets"`
			Attributes   map[string]attrTruth `json:"attributes"`
		} `json:"drawing"`
	} `json:"layers"`
}

// compareGreasePencil compares Grease Pencil component gp with Blender's, prefixing reports with where it is.
func compareGreasePencil(t *testing.T, at string, gp *gn.GreasePencil, w *greaseTruth) {
	t.Helper()
	switch {
	case w == nil:
		if gp != nil && len(gp.Layers) > 0 {
			t.Errorf("%sa Grease Pencil of %d layers, Blender none", at, len(gp.Layers))
		}
		return
	case gp == nil:
		t.Errorf("%sno Grease Pencil, Blender %d layers", at, len(w.Layers))
		return
	}
	if gp.Depth3D != w.Depth3D {
		t.Errorf("%sdepth order 3D %v, Blender %v", at, gp.Depth3D, w.Depth3D)
	}
	var mats, wantMats []string
	for _, m := range gp.Materials {
		mats = append(mats, materialName(m))
	}
	for _, n := range w.Materials {
		name := ""
		if n != nil {
			name = *n
		}
		wantMats = append(wantMats, name)
	}
	if !slices.Equal(mats, wantMats) {
		t.Errorf("%sGrease Pencil materials %q, Blender %q", at, mats, wantMats)
	}
	if len(gp.Layers) != len(w.Layers) {
		t.Errorf("%s%d layers, Blender %d", at, len(gp.Layers), len(w.Layers))
		return
	}
	compareAttributes(t, at+"layers ", gp.Attrs(), w.Attributes, nil)
	for i, l := range gp.Layers {
		wl := w.Layers[i]
		lat := at + "layer " + string(rune('0'+i)) + " "
		if l.Name != wl.Name {
			t.Errorf("%sname %q, Blender %q", lat, l.Name, wl.Name)
		}
		if math.Abs(float64(l.Opacity)-wl.Opacity) > floatTol {
			t.Errorf("%sopacity %v, Blender %v", lat, l.Opacity, wl.Opacity)
		}
		raw, err := base64.StdEncoding.DecodeString(wl.Matrix)
		if err != nil || len(raw) != 64 {
			t.Fatalf("%smatrix %q", lat, wl.Matrix)
		}
		for k, got := range l.Transform {
			if want := float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[4*k:]))); !closeTo(float64(got), want, floatTol) {
				t.Errorf("%stransform %v, Blender's element %d %v", lat, l.Transform, k, want)
				break
			}
		}
		if wl.Drawing == nil {
			t.Errorf("%sa drawing, Blender none", lat)
			continue
		}
		compareInts(t, lat+"curve offsets", l.Drawing.CurveOffsets, wl.Drawing.CurveOffsets)
		compareAttributes(t, lat, l.Drawing.Attrs(), wl.Drawing.Attributes, nil)
	}
}

// TestGreasePencil holds the Grease Pencil component, Object Info on a Grease Pencil object, Curves to Grease Pencil, Grease Pencil to Curves, Merge Layers, Named Layer Selection and Set Grease Pencil Color, Depth and Softness to Blender.
func TestGreasePencil(t *testing.T) { checkGeometryFixture(t, "curve/grease_b52") }
