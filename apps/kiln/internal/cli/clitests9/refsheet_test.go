package clitests9

import (
	"encoding/json"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
)

// TestReferenceSheet checks that kiln reference splits a sheet into its views by their columns, drops the labels and specks, scales every view by the stated height of the tallest side view, anchors a side view at its subject's bottom centre and a top view at its centre, and writes masks and a reference file that kiln compare reads, against which a ball of that size standing on the origin matches closely; keyed by colour, and by alpha on a transparent sheet.
func TestReferenceSheet(t *testing.T) {
	for _, c := range []struct {
		name string
		bg   color.NRGBA
		key  string
	}{
		{"color", color.NRGBA{R: 232, G: 228, B: 216, A: 255}, "color"},
		{"alpha", color.NRGBA{}, "alpha"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			sheet := clitest2.WriteSheet(t, dir, c.bg)
			out := filepath.Join(dir, "ref", "ball.reference.yaml")
			code, doc, stderr := clitest4.RunReference(t, sheet, "-height", "0.6", "-views", "front,right,top", "-o", out)
			if code != clicore.ExitOK || doc.Output != out || doc.Key != c.key || len(doc.Views) != 3 {
				t.Fatalf("exit %d: %s\n%+v", code, stderr, doc)
			}
			if c.key == "color" && (doc.Background != "#e8e4d8" || doc.Tolerance != 32) {
				t.Errorf("background %q tolerance %d", doc.Background, doc.Tolerance)
			}
			for k, v := range doc.Views {
				// The disc covers pixels 20 to 139 on each axis, so the subject is 120 px and the scale 0.6 / 120.
				if v.Box[2] != 120 || v.Box[3] != 120 || math.Abs(v.MetresPerPixel-0.005) > 1e-12 || v.DroppedPixels != 20 {
					t.Errorf("%s: %+v", v.View, v)
				}
				// Padded by 8 px round the disc's columns and down to the labels' last row, 187.
				if v.Rect != [4]int{80 + 160*k - 68, 32, 136, 164} {
					t.Errorf("%s rect %v", v.View, v.Rect)
				}
				wantY := float64(v.Box[1] + 120)
				if v.View == "top" {
					wantY = float64(v.Box[1] + 60)
				}
				if v.Anchor != [2]float64{float64(v.Box[0] + 60), wantY} {
					t.Errorf("%s anchor %v, box %v", v.View, v.Anchor, v.Box)
				}
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			ref, ds := sceneparams.ParseReference(out, data)
			if ref == nil || len(ds) > 0 || len(ref.Views) != 3 || ref.Views[1].Image != "ball-right.png" {
				t.Fatalf("reference %s: %v", data, ds)
			}
			ball := clitest1.WriteTestFile(t, filepath.Join(dir, "ball.sculpt.yaml"), "version: 1\nresolution: 64\nprimitives:\n  - {shape: sphere, pos: [0, 0.3, 0], radius: 0.3}\n")
			code, cmp, stderr := clitest3.RunCompare(t, ball, out, "-o", filepath.Join(dir, "c.png"))
			if code != clicore.ExitOK || len(cmp.Views) != 3 {
				t.Fatalf("compare exit %d: %s", code, stderr)
			}
			for _, v := range cmp.Views {
				if v.IoU < 0.97 {
					t.Errorf("%s iou %v", v.View, v.IoU)
				}
			}
			// The same views by explicit rectangles give the same masks.
			out2 := filepath.Join(dir, "rects.reference.yaml")
			code, doc2, stderr := clitest4.RunReference(t, sheet, "-height", "0.6", "-views", "front,right,top", "-o", out2, "-rect", "front="+rectArg(doc.Views[0].Rect), "-rect", "right="+rectArg(doc.Views[1].Rect), "-rect", "top="+rectArg(doc.Views[2].Rect))
			if code != clicore.ExitOK {
				t.Fatalf("rects exit %d: %s", code, stderr)
			}
			for k := range doc.Views {
				a, _ := os.ReadFile(filepath.Join(filepath.Dir(out), doc.Views[k].Image))
				b, _ := os.ReadFile(filepath.Join(dir, doc2.Views[k].Image))
				if string(a) != string(b) {
					t.Errorf("%s: the explicit rectangle gives another mask", doc.Views[k].View)
				}
			}
		})
	}
}

func rectArg(r [4]int) string {
	b, _ := json.Marshal(r)
	return strings.Trim(string(b), "[]")
}

// TestReferenceSheetErrors checks the usage errors and the failure to split a sheet into the views named.
func TestReferenceSheetErrors(t *testing.T) {
	dir := t.TempDir()
	sheet := clitest2.WriteSheet(t, dir, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	for _, c := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"no height", []string{sheet}, clicore.ExitUsage, "-height is required"},
		{"bad view", []string{sheet, "-height", "1", "-views", "side"}, clicore.ExitUsage, "is not a view"},
		{"only top", []string{sheet, "-height", "1", "-views", "top"}, clicore.ExitUsage, "needs a front"},
		{"bad bg", []string{sheet, "-height", "1", "-bg", "green"}, clicore.ExitUsage, "-bg must be"},
		{"bad tol", []string{sheet, "-height", "1", "-tolerance", "300"}, clicore.ExitUsage, "-tolerance must be"},
		{"bad rect", []string{sheet, "-height", "1", "-rect", "front=1,2,3"}, clicore.ExitUsage, "is not VIEW=X,Y,W,H"},
		{"some rects", []string{sheet, "-height", "1", "-views", "front,top", "-rect", "front=0,0,10,10"}, clicore.ExitUsage, "gives 1 of the 2 views"},
		{"rect outside", []string{sheet, "-height", "1", "-rect", "front=400,0,100,10"}, clicore.ExitUsage, "reaches outside"},
		{"output", []string{sheet, "-height", "1", "-o", filepath.Join(dir, "x.yaml")}, clicore.ExitUsage, "must end in .reference.yaml"},
		{"count", []string{sheet, "-height", "1", "-views", "front,right", "-o", filepath.Join(dir, "c.reference.yaml")}, clicore.ExitFailed, "found 3 subjects side by side (x 20-139, x 180-299, x 340-459), but -views names 2"},
	} {
		code, _, stderr := clitest4.RunReference(t, c.args...)
		if code != c.code || !strings.Contains(stderr, c.want) {
			t.Errorf("%s: exit %d, stderr %q, want exit %d mentioning %q", c.name, code, stderr, c.code, c.want)
		}
	}
}
