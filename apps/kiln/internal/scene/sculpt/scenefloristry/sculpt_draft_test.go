package scenefloristry

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneoffice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// fullFieldSilhouette evaluates the exact orthographic silhouette of f and all
// of its separate shells (including single-sided mirrored shells) through cam.
func fullFieldSilhouette(f *sceneclothedit2.SculptField, cam *scene3d.Camera, w, h int) mediacore.Mask {
	out := mediacore.NewMask(w, h)
	merge := func(bits []bool) {
		for i, on := range bits {
			if on {
				out.Bits[i] = true
			}
		}
	}
	if !f.NoMain {
		bits, _ := f.Silhouette(cam, w, h)
		merge(bits)
	}
	for k := range f.Shells {
		sh := &f.Shells[k]
		sf := sh.Field
		if sh.Mirror >= 0 {
			// Single-sided mirrored shells only bound one half of the mirror axis;
			// widen a shallow copy symmetrically so Silhouette traces both halves.
			cp := *sf
			ax := sh.Mirror
			box := sf.Bounds()
			lo, hi := scenecore3.V64(box.Min), scenecore3.V64(box.Max)
			halfSpan := max(math.Abs(lo[ax]), math.Abs(hi[ax]))
			nHalf := int(math.Ceil(halfSpan / sf.InternalVoxel))
			cp.MirAx = ax
			cp.Half = nHalf
			cp.MinB[ax] = -float64(nHalf) * sf.InternalVoxel
			switch ax {
			case 0:
				cp.Nx = 2 * nHalf
			case 1:
				cp.Ny = 2 * nHalf
			default:
				cp.Nz = 2 * nHalf
			}
			sf = &cp
		}
		bits, _ := sf.Silhouette(cam, w, h)
		merge(bits)
	}
	return out
}

// meshOrthoSilhouette rasterizes all triangles of sc into an orthographic mask
// matching ReferenceCamera cam (pixel centres at x+0.5, y+0.5).
func meshOrthoSilhouette(sc *sceneclothedit1.Scene, cam *scene3d.Camera, w, h int) mediacore.Mask {
	out := mediacore.NewMask(w, h)
	if sc == nil || sc.Built == nil {
		return out
	}
	pos := scenecore3.V64(cam.Pos)
	right := scenecore3.V64(cam.Right())
	up := scenecore3.V64(cam.Up())
	ph := float64(cam.Projection.OrthoHeight) / float64(h)
	pw := float64(cam.Projection.OrthoHeight) * float64(cam.Projection.Aspect) / float64(w)
	invPW := 1.0 / pw
	invPH := 1.0 / ph
	halfW := float64(w) * 0.5
	halfH := float64(h) * 0.5
	edge := func(ax, ay, bx, by, px, py float64) float64 {
		return (px-ax)*(by-ay) - (py-ay)*(bx-ax)
	}
	for _, d := range sc.Built.Drawables {
		if d == nil {
			continue
		}
		var wm math3d.Mat4
		hasWM := d.Node != nil
		if hasWM {
			wm = d.Node.WorldMatrix()
		}
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			proj := make([][2]float64, len(m.Positions))
			for i, p := range m.Positions {
				if hasWM {
					p = wm.TransformPoint(p)
				}
				rel := scenecore3.Vec3Sub(scenecore3.V64(p), pos)
				proj[i] = [2]float64{
					halfW + scenecore3.Vec3Dot(rel, right)*invPW,
					halfH - scenecore3.Vec3Dot(rel, up)*invPH,
				}
			}
			for t := 0; t+2 < len(m.Indices); t += 3 {
				a, b, c := proj[m.Indices[t]], proj[m.Indices[t+1]], proj[m.Indices[t+2]]
				area := edge(a[0], a[1], b[0], b[1], c[0], c[1])
				if math.Abs(area) < 1e-12 {
					continue
				}
				minX := max(0, int(math.Floor(min(a[0], min(b[0], c[0])))))
				maxX := min(w-1, int(math.Floor(max(a[0], max(b[0], c[0])))))
				minY := max(0, int(math.Floor(min(a[1], min(b[1], c[1])))))
				maxY := min(h-1, int(math.Floor(max(a[1], max(b[1], c[1])))))
				for y := minY; y <= maxY; y++ {
					py := float64(y) + 0.5
					for x := minX; x <= maxX; x++ {
						if out.Bits[y*w+x] {
							continue
						}
						px := float64(x) + 0.5
						e0 := edge(a[0], a[1], b[0], b[1], px, py)
						e1 := edge(b[0], b[1], c[0], c[1], px, py)
						e2 := edge(c[0], c[1], a[0], a[1], px, py)
						if (area > 0 && e0 >= 0 && e1 >= 0 && e2 >= 0) || (area < 0 && e0 <= 0 && e1 <= 0 && e2 <= 0) {
							out.Bits[y*w+x] = true
						}
					}
				}
			}
		}
	}
	return out
}

func fullFieldAllBounds(f *sceneclothedit2.SculptField) math3d.AABB {
	box := f.Bounds()
	for k := range f.Shells {
		sb := f.Shells[k].Field.Bounds()
		if ax := f.Shells[k].Mirror; ax >= 0 {
			lo, hi := scenecore3.V64(sb.Min), scenecore3.V64(sb.Max)
			h := max(math.Abs(lo[ax]), math.Abs(hi[ax]))
			lo[ax], hi[ax] = -h, h
			sb.Min = math3d.Vec3{X: float32(lo[0]), Y: float32(lo[1]), Z: float32(lo[2])}
			sb.Max = math3d.Vec3{X: float32(hi[0]), Y: float32(hi[1]), Z: float32(hi[2])}
		}
		box.Min = math3d.Vec3{X: min(box.Min.X, sb.Min.X), Y: min(box.Min.Y, sb.Min.Y), Z: min(box.Min.Z, sb.Min.Z)}
		box.Max = math3d.Vec3{X: max(box.Max.X, sb.Max.X), Y: max(box.Max.Y, sb.Max.Y), Z: max(box.Max.Z, sb.Max.Z)}
	}
	return box
}

type draftSilhouetteSpec struct {
	minIoU        float64
	minRecall     float64
	maxUnderDepth float64
}

func evaluateSilhouetteMatch(model, ref mediacore.Mask, spec draftSilhouetteSpec) (ok bool, iou, recall, maxUnder float64) {
	cmp := mediacore.CompareMasks(model, ref, 0)
	iou = cmp.IoU
	if cmp.Reference > 0 {
		recall = float64(cmp.Intersection) / float64(cmp.Reference)
	} else {
		recall = 1
	}
	for _, r := range cmp.Regions {
		if r.Kind == mediacore.RegionUnder && r.Depth > maxUnder {
			maxUnder = r.Depth
		}
	}
	ok = iou >= spec.minIoU && recall >= spec.minRecall && maxUnder <= spec.maxUnderDepth
	return ok, iou, recall, maxUnder
}

func TestSculptDraftSilhouetteMatchesFullSDF(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping example sculpt silhouette test in -short mode")
	}
	const size = 80
	views := []string{scenecore4.ViewFront, scenecore4.ViewRight, scenecore4.ViewBack, scenecore4.ViewTop}
	spec := draftSilhouetteSpec{
		minIoU:        0.90,
		minRecall:     0.94,
		maxUnderDepth: 2.0,
	}

	cases := []struct {
		name string
		path string
	}{
		{"goblin", filepath.Join("../../..", "..", "examples", "goblin", "goblin_body.sculpt.yaml")},
		{"deathwing", filepath.Join("../../..", "..", "examples", "deathwing", "deathwing.sculpt.yaml")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile(tc.path)
			if err != nil {
				t.Skipf("example not found: %v", err)
			}
			doc, ds := sceneparams.ParseSculpt(tc.path, raw)
			if len(ds) > 0 {
				t.Fatalf("ParseSculpt: %v", ds)
			}

			// Reference: exact full-resolution SDF silhouette across all surfaces.
			fullField, err := sceneclothedit2.CompileSculptCtx(context.Background(), doc, 0)
			if err != nil {
				t.Fatalf("CompileSculptCtx(full): %v", err)
			}
			box := fullFieldAllBounds(fullField)
			sz := box.Size()
			mpp := float64(max(sz.X, max(sz.Y, sz.Z))) * 1.15 / float64(size)
			anchorPx := [2]float64{float64(size) / 2, float64(size) / 2}

			// New draft build.
			draftField, err := sceneoffice.CompileSculptDraftCtx(context.Background(), doc)
			if err != nil {
				t.Fatalf("CompileSculptDraftCtx: %v", err)
			}
			draftSc, _, err := BuildSculptShellSceneCtx(context.Background(), doc.Name, draftField, scenesculpt.SculptSurfaceOptions{})
			if err != nil {
				t.Fatalf("BuildSculptShellSceneCtx(draft): %v", err)
			}

			// Legacy res=36 draft (must FAIL the same silhouette check).
			legacyDoc := *doc
			if len(legacyDoc.Groups) > 0 {
				legacyDoc.Groups = append([]scenesculpt.SculptGroup(nil), legacyDoc.Groups...)
				for i := range legacyDoc.Groups {
					if legacyDoc.Groups[i].Resolution != nil && *legacyDoc.Groups[i].Resolution > 36 {
						r := 36
						legacyDoc.Groups[i].Resolution = &r
					}
				}
			}
			legacyField, err := sceneclothedit2.CompileSculptCtx(context.Background(), &legacyDoc, 36)
			if err != nil {
				t.Fatalf("CompileSculptCtx(legacy 36): %v", err)
			}
			legacySc, _, err := BuildSculptShellSceneCtx(context.Background(), doc.Name, legacyField, scenesculpt.SculptSurfaceOptions{})
			if err != nil {
				t.Fatalf("BuildSculptShellSceneCtx(legacy 36): %v", err)
			}

			legacyFailed := false
			for _, view := range views {
				cam, err := scenecore6.ReferenceCamera(view, size, size, mpp, anchorPx, box.Center(), box)
				if err != nil {
					t.Fatalf("ReferenceCamera(%s): %v", view, err)
				}
				refMask := fullFieldSilhouette(fullField, cam, size, size)
				draftMask := meshOrthoSilhouette(draftSc, cam, size, size)
				legacyMask := meshOrthoSilhouette(legacySc, cam, size, size)

				ok, iou, recall, maxUnder := evaluateSilhouetteMatch(draftMask, refMask, spec)
				t.Logf("%s %-5s draft:  IoU=%.4f recall=%.4f maxUnder=%.2fpx", tc.name, view, iou, recall, maxUnder)
				if !ok {
					t.Errorf("%s %s draft silhouette mismatch: IoU=%.4f (want >=%.2f), recall=%.4f (want >=%.2f), maxUnder=%.2fpx (want <=%.2f)",
						tc.name, view, iou, spec.minIoU, recall, spec.minRecall, maxUnder, spec.maxUnderDepth)
				}

				lok, liou, lrecall, lunder := evaluateSilhouetteMatch(legacyMask, refMask, spec)
				t.Logf("%s %-5s legacy: IoU=%.4f recall=%.4f maxUnder=%.2fpx (pass=%v)", tc.name, view, liou, lrecall, lunder, lok)
				if !lok {
					legacyFailed = true
				}
			}
			if !legacyFailed {
				t.Errorf("%s: silhouette check unexpectedly passed on legacy res=36 draft; thresholds are too loose", tc.name)
			}
		})
	}
}

// A sheet far thinner than a draft voxel, flat, wrapped or lying on a body, stays whole in the draft and within its outline.
func TestSculptDraftKeepsPanelsWhole(t *testing.T) {
	const size = 96
	for name, src := range map[string]string{
		"flat": `
groups: [{name: wings, surface: separate, shells: member, resolution: 400}]
frames: [{name: wing, pos: [.1, .9, .2], rot: [0, .5, .35]}]
primitives:
  - {shape: sphere, pos: [0, .5, 0], radius: .2}
  - {frame: wing, shape: panel, group: wings, thickness: .006, outline: [[0,-.04],[.26,.2],[.52,.42],[.88,.4],[1.2,.18],[.98,.12],[.84,-.12],[.66,0],[.48,-.26],[.32,-.12],[.06,-.3]]}
`,
		"wrapped": `
groups: [{name: cape, surface: separate, resolution: 400}]
primitives:
  - {shape: sphere, pos: [0, .5, 0], radius: .1}
  - {shape: panel, group: cape, thickness: .006, wrap: [[.3, 1.4], [.5, .2]], outline: [[-1.2, 0], [1.2, 0], [1.2, 1.1], [-1.2, 1.1]]}
`,
	} {
		t.Run(name, func(t *testing.T) {
			doc, ds := sceneparams.ParseSculpt("x.sculpt.yaml", []byte("version: 1\nmirror: x\nresolution: 64\n"+src))
			if len(ds) > 0 {
				t.Fatal(ds)
			}
			full, err := sceneclothedit2.CompileSculptCtx(t.Context(), doc, 0)
			if err != nil {
				t.Fatal(err)
			}
			draft, err := sceneoffice.CompileSculptDraftCtx(t.Context(), doc)
			if err != nil {
				t.Fatal(err)
			}
			sc, _, err := BuildSculptShellSceneCtx(t.Context(), name, draft, scenesculpt.SculptSurfaceOptions{})
			if err != nil {
				t.Fatal(err)
			}
			box := fullFieldAllBounds(full)
			sz := box.Size()
			cam, err := scenecore6.ReferenceCamera(scenecore4.ViewFront, size, size, float64(max(sz.X, sz.Y))*1.1/size, [2]float64{size / 2, size / 2}, box.Center(), box)
			if err != nil {
				t.Fatal(err)
			}
			ok, iou, recall, under := evaluateSilhouetteMatch(meshOrthoSilhouette(sc, cam, size, size), fullFieldSilhouette(full, cam, size, size), draftSilhouetteSpec{minIoU: .9, minRecall: .94, maxUnderDepth: 2})
			if !ok {
				t.Errorf("draft against the full field: IoU %.3f, recall %.3f, falls short by %.1f px", iou, recall, under)
			}
		})
	}
}
