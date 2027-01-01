package sceneparams

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// noteOf is the one diagnostic of code the compile of src left, failing the test when there is none or several.
func noteOf(t *testing.T, f *sceneclothedit2.SculptField, src, code string) diag.Diagnostic {
	t.Helper()
	var got []diag.Diagnostic
	for _, d := range sceneclothedit2.SculptNoteDiagnostics("s.sculpt.yaml", []byte(src), f) {
		if d.Code == code {
			got = append(got, d)
		}
	}
	if len(got) != 1 {
		t.Fatalf("%d %s findings, want one: %v", len(got), code, got)
	}
	return got[0]
}

// samePieces reports whether two sculpts extract the same surfaces to the bit.
func samePieces(t *testing.T, a, b *sceneclothedit2.SculptField) bool {
	t.Helper()
	x, _, err := a.PolygonizeShells(scenesculpt.SculptMaxSampledTriangles)
	if err != nil {
		t.Fatal(err)
	}
	y, _, err := b.PolygonizeShells(scenesculpt.SculptMaxSampledTriangles)
	if err != nil {
		t.Fatal(err)
	}
	if len(x) != len(y) {
		return false
	}
	for k := range x {
		if len(x[k].Mesh.Indices) == 0 || !meshesEqual(x[k].Mesh, y[k].Mesh) {
			return false
		}
	}
	return true
}

// snailLids are the eyelids of a snail as an agent wrote them: a ball and the box that opens it, twice, in the groups a and b.
func snailLids(groups, a, b string) string {
	return fmt.Sprintf(`version: 1
resolution: 32
mirror: x
groups:
%sprimitives:
  - {name: head, shape: sphere, pos: [0, 1.2, 1.2], radius: 0.15}
  - {name: lidA, shape: ellipsoid, group: %[2]s, pos: [0.19, 1.403, 1.295], radii: [0.113, 0.112, 0.112]}
  - {name: lidcutA, shape: box, op: subtract, group: %[2]s, k: 0.004, pos: [0.2, 1.3, 1.395], size: [0.34, 0.29, 0.29], rot: [0.3, 0, -0.26]}
  - {name: lidB, shape: ellipsoid, group: %[3]s, pos: [0.38, 1.132, 1.3966], radii: [0.0768, 0.0762, 0.0762]}
  - {name: lidcutB, shape: box, op: subtract, group: %[3]s, k: 0.004, pos: [0.3868, 1.062, 1.4646], size: [0.2312, 0.1972, 0.1972], rot: [0.3, 0, -0.26]}
`, groups, a, b)
}

// TestSculptMemberCuts checks that a cut in a group of one shell each opens the member before it exactly as in a group of their own, that one reaching several says so, and that the last one's cut of all of them needs no word.
func TestSculptMemberCuts(t *testing.T) {
	src := snailLids("  - {name: lids, surface: separate, shells: member, resolution: 40}\n", "lids", "lids")
	f := compileShellDoc(t, src)
	apart := compileShellDoc(t, snailLids("  - {name: lidsA, surface: separate, resolution: 40}\n  - {name: lidsB, surface: separate, resolution: 40}\n", "lidsA", "lidsB"))
	if len(f.Shells) != 2 || !samePieces(t, f, apart) {
		t.Errorf("%d shells, want the two lids cut as in groups of their own", len(f.Shells))
	}
	if ds := sceneclothedit2.SculptNoteDiagnostics("s", []byte(src), f); len(ds) > 0 {
		t.Errorf("cuts that reach one lid each leave %v", ds)
	}
	// The same cut wide enough for both lids: with a third lid after it, it may have been meant for the one before it alone.
	wide := strings.Replace(src, "size: [0.2312, 0.1972, 0.1972]", "size: [1, 1, 0.3]", 1)
	if ds := sceneclothedit2.SculptNoteDiagnostics("s", []byte(wide), compileShellDoc(t, wide)); len(ds) > 0 {
		t.Errorf("a cut after every lid leaves %v", ds)
	}
	more := wide + "  - {name: lidC, shape: sphere, group: lids, pos: [0.6, 1.1, 1.4], radius: 0.05}\n"
	if d := noteOf(t, compileShellDoc(t, more), more, diag.CodeSculptMemberCut); d.Severity != diag.Warning || !strings.Contains(d.Message, "lidcutB") || !strings.Contains(d.Message, "cuts 2 of the shells") || !strings.Contains(d.Fix, "a group of their own") {
		t.Errorf("a cut through two lids with a third after it: %v", d)
	}
}

// TestSculptOrderLaid checks that a cover, a band, an eye and a cover of a group that stand before their body are built as if they stood right after it, each with one sculpt-order warning, and that a cut between the two keeps the error and says why.
func TestSculptOrderLaid(t *testing.T) {
	const head = "version: 1\nresolution: 40\ngroups: [{name: leg}]\nprimitives:\n  - {name: body, shape: sphere, pos: [0, 0.5, 0], radius: 0.2}\n"
	const thigh = "  - {name: thighS, shape: ellipsoid, pos: [0, 0.1, 0], radii: [0.1, 0.2, 0.1]%s}\n"
	const shin = "  - {name: shin, shape: sphere, pos: [0.4, 0, 0], radius: 0.08}\n"
	feathers := "  - {name: thighFeathersS, shape: panel, thickness: 0.01, cover: {on: %s, size: 0.08}}\n"
	band := "  - {name: cuff, shape: band, on: thighS, width: 0.04, thickness: 0.02}\n"
	for _, c := range []struct{ name, laid, body string }{
		{"cover", fmt.Sprintf(feathers, "thighS"), fmt.Sprintf(thigh, "")},
		{"cover of a group", fmt.Sprintf(feathers, "leg"), fmt.Sprintf(thigh, ", group: leg")},
		{"band", band, fmt.Sprintf(thigh, "")},
		{"eye", "  - {name: eye, shape: eye, style: anime, on: thighS, pos: [0, 0.1, 0.1], radius: 0.03}\n", fmt.Sprintf(thigh, "")},
		{"two covers", fmt.Sprintf(feathers, "thighS") + strings.ReplaceAll(fmt.Sprintf(feathers, "thighS"), "thighFeathersS", "more"), fmt.Sprintf(thigh, "")},
	} {
		src, sorted := head+c.laid+shin+c.body, head+shin+c.body+c.laid
		f, want := compileShellDoc(t, src), compileShellDoc(t, sorted)
		if !samePieces(t, f, want) {
			t.Errorf("%s before its body: not the surface of one after it", c.name)
		}
		if ds := sceneclothedit2.SculptNoteDiagnostics("s", []byte(sorted), want); len(ds) > 0 {
			t.Errorf("%s after its body leaves %v", c.name, ds)
		}
		if c.name == "two covers" {
			if n := len(sceneclothedit2.SculptNoteDiagnostics("s", []byte(src), f)); n != 2 {
				t.Errorf("two covers before their body leave %d findings, want one each", n)
			}
			continue
		}
		d := noteOf(t, f, src, diag.CodeSculptOrder)
		if d.Severity != diag.Warning || !strings.Contains(d.Message, "(thighS) stands after the") || !strings.Contains(d.Fix, "below primitives[") {
			t.Errorf("%s: %v", c.name, d)
		}
	}
	cut := head + fmt.Sprintf(feathers, "thighS") + "  - {name: notch, shape: box, op: subtract, pos: [0.2, 0.5, 0], size: [0.1, 0.1, 0.1]}\n" + fmt.Sprintf(thigh, "")
	doc, _ := ParseSculpt("s.sculpt.yaml", []byte(cut))
	_, err := sceneclothedit2.CompileSculpt(doc, 0)
	fe, ok := err.(*scenesculpt.SculptFieldError)
	if !ok || !strings.Contains(fe.Msg, "(thighS) does not stand before the cover") || !strings.Contains(fe.Fix, "move the cover after it") || !strings.Contains(fe.Fix, "(notch) does") {
		t.Errorf("with a cut between: %#v", err)
	}
}

// TestSculptShellsFit checks that rings too fine for the triangles left are sampled at the finest resolution that fits, with one warning for their group, while the surfaces that fit keep theirs, and that the limit stays an error when that would be less than half.
func TestSculptShellsFit(t *testing.T) {
	const src = "version: 1\nresolution: 40\nmirror: x\ngroups:\n  - {name: suit, surface: separate, resolution: 48}\n  - {name: hoses, surface: separate, shells: member, resolution: 128}\nprimitives:\n  - {name: body, shape: sphere, pos: [0, 0, 0], radius: 0.2, mirror: false}\n  - {name: chest, shape: sphere, pos: [0, 0.5, 0], radius: 0.2, mirror: false, group: suit}\n  - {name: hoseRib, shape: torus, pos: [0.3, 0, 0], radius: 0.05, tubeRadius: 0.015, group: hoses, repeat: {count: 5, offset: [0, 0.1, 0]}}\n"
	full, _, err := compileShellDoc(t, src).PolygonizeShells(scenesculpt.SculptMaxSampledTriangles)
	if err != nil {
		t.Fatal(err)
	}
	total, rings := 0, 0
	for _, p := range full {
		total += len(p.Mesh.Indices) / 3
		if p.Tag > 1 {
			rings += len(p.Mesh.Indices) / 3
		}
	}
	ctx := context.Background()
	f := compileShellDoc(t, src)
	limit := total - rings/2
	if _, _, err := f.PolygonizeShells(limit); err == nil || !strings.Contains(err.Error(), "set resolution to about") {
		t.Fatalf("PolygonizeShells, which measures, gave %v", err)
	}
	got, _, err := f.PolygonizeFittedShellsCtx(ctx, limit)
	if err != nil {
		t.Fatal(err)
	}
	used := 0
	for k := range got {
		used += len(got[k].Mesh.Indices) / 3
		if same := meshesEqual(got[k].Mesh, full[k].Mesh); same != (got[k].Tag < 2) {
			t.Errorf("piece %d, tag %d: unchanged %v", k, got[k].Tag, same)
		}
	}
	res := f.Shells[1].Field.Res
	if used > limit || used < limit*8/10 || res >= 128 || res < 64 || f.Shells[0].Field.Res != 48 {
		t.Errorf("%d of %d triangles, rings at %d", used, limit, res)
	}
	ds := sceneclothedit2.LoweredDiagnostics("s.sculpt.yaml", []byte(src), f)
	if len(ds) != 1 || ds[0].Code != diag.CodeSculptResolutionLowered || ds[0].Severity != diag.Warning || ds[0].Line == 0 || ds[0].Field != "groups[1].resolution" || !strings.Contains(ds[0].Message, "(hoses)") || !strings.Contains(ds[0].Message, fmt.Sprintf("resolution %d, not 128", res)) || !strings.Contains(ds[0].Fix, fmt.Sprintf("resolution: %d", res)) {
		t.Errorf("warnings %v", ds)
	}
	// Rerunning at the resolution the warning names gives the same surfaces without one.
	said := compileShellDoc(t, strings.Replace(src, "resolution: 128", fmt.Sprintf("resolution: %d", res), 1))
	if again, _, err := said.PolygonizeFittedShellsCtx(ctx, limit); err != nil || !meshesEqual(again[2].Mesh, got[2].Mesh) || len(sceneclothedit2.LoweredDiagnostics("s", nil, said)) > 0 {
		t.Errorf("at the resolution named: %v", err)
	}
	if _, _, err := compileShellDoc(t, src).PolygonizeFittedShellsCtx(ctx, total-rings*9/10); err == nil {
		t.Error("rings at less than half their resolution were built")
	}
}

// TestSculptShellsFitBesideEyes checks that an eye, which is drawn without a grid, counts with the triangles it has and keeps them when the shells beside it are sampled more coarsely, and that a cut in its group leaves it alone.
func TestSculptShellsFitBesideEyes(t *testing.T) {
	const src = "version: 1\nresolution: 40\ngroups:\n  - {name: face, surface: separate, shells: member, resolution: 128}\nprimitives:\n  - {name: head, shape: sphere, pos: [0, 0, 0], radius: 0.2}\n  - {name: eye, shape: eye, style: anime, on: head, group: face, pos: [0.06, 0.04, 0.19], radius: 0.04}\n  - {name: brow, shape: torus, pos: [0.3, 0, 0], radius: 0.05, tubeRadius: 0.015, group: face}\n  - {name: notch, shape: box, op: subtract, pos: [0.3, 0, 0.05], size: [0.02, 0.02, 0.02], group: face}\n"
	full, _, err := compileShellDoc(t, src).PolygonizeShells(scenesculpt.SculptMaxSampledTriangles)
	if err != nil || len(full) != 3 || !full[1].Fixed {
		t.Fatalf("%d surfaces, %v; want the head, the eye and the brow", len(full), err)
	}
	total := 0
	for _, p := range full {
		total += len(p.Mesh.Indices) / 3
	}
	f := compileShellDoc(t, src)
	limit := total - len(full[2].Mesh.Indices)/6
	got, _, err := f.PolygonizeFittedShellsCtx(context.Background(), limit)
	if err != nil {
		t.Fatal(err)
	}
	if !meshesEqual(got[0].Mesh, full[0].Mesh) || !meshesEqual(got[1].Mesh, full[1].Mesh) || meshesEqual(got[2].Mesh, full[2].Mesh) {
		t.Error("want the brow alone sampled more coarsely")
	}
	if ds := sceneclothedit2.LoweredDiagnostics("s.sculpt.yaml", []byte(src), f); len(ds) != 1 || !strings.Contains(ds[0].Message, "one of the group's shells was") {
		t.Errorf("warnings %v", ds)
	}
	if ds := sceneclothedit2.SculptNoteDiagnostics("s", []byte(src), f); len(ds) > 0 {
		t.Errorf("a cut of the brow leaves %v", ds)
	}
}
