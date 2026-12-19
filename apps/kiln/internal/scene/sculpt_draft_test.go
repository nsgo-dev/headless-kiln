package scene

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediacore"
)

// fullFieldSilhouette evaluates the exact orthographic silhouette of f and all
// of its separate shells (including single-sided mirrored shells) through cam.
func fullFieldSilhouette(f *SculptField, cam *scene3d.Camera, w, h int) mediacore.Mask {
	out := mediacore.NewMask(w, h)
	merge := func(bits []bool) {
		for i, on := range bits {
			if on {
				out.Bits[i] = true
			}
		}
	}
	if !f.noMain {
		bits, _ := f.Silhouette(cam, w, h)
		merge(bits)
	}
	for k := range f.shells {
		sh := &f.shells[k]
		sf := sh.field
		if sh.mirror >= 0 {
			// Single-sided mirrored shells only bound one half of the mirror axis;
			// widen a shallow copy symmetrically so Silhouette traces both halves.
			cp := *sf
			ax := sh.mirror
			box := sf.Bounds()
			lo, hi := v64(box.Min), v64(box.Max)
			halfSpan := max(math.Abs(lo[ax]), math.Abs(hi[ax]))
			nHalf := int(math.Ceil(halfSpan / sf.voxel))
			cp.mirAx = ax
			cp.half = nHalf
			cp.minB[ax] = -float64(nHalf) * sf.voxel
			switch ax {
			case 0:
				cp.nx = 2 * nHalf
			case 1:
				cp.ny = 2 * nHalf
			default:
				cp.nz = 2 * nHalf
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
func meshOrthoSilhouette(sc *Scene, cam *scene3d.Camera, w, h int) mediacore.Mask {
	out := mediacore.NewMask(w, h)
	if sc == nil || sc.Built == nil {
		return out
	}
	pos := v64(cam.Pos)
	right := v64(cam.Right())
	up := v64(cam.Up())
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
				rel := vec3Sub(v64(p), pos)
				proj[i] = [2]float64{
					halfW + vec3Dot(rel, right)*invPW,
					halfH - vec3Dot(rel, up)*invPH,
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

func fullFieldAllBounds(f *SculptField) math3d.AABB {
	box := f.Bounds()
	for k := range f.shells {
		sb := f.shells[k].field.Bounds()
		if ax := f.shells[k].mirror; ax >= 0 {
			lo, hi := v64(sb.Min), v64(sb.Max)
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

func TestSculptDraftExamplesConnected(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping example sculpt draft test in -short mode")
	}
	cases := []struct {
		name string
		path string
	}{
		{"goblin", filepath.Join("..", "..", "examples", "goblin", "goblin_body.sculpt.yaml")},
		{"deathwing", filepath.Join("..", "..", "examples", "deathwing", "deathwing.sculpt.yaml")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile(tc.path)
			if err != nil {
				t.Skipf("example not found: %v", err)
			}
			doc, ds := ParseSculpt(tc.path, raw)
			if len(ds) > 0 {
				t.Fatalf("ParseSculpt: %v", ds)
			}
			df, err := CompileSculptDraftCtx(context.Background(), doc)
			if err != nil {
				t.Fatalf("CompileSculptDraftCtx: %v", err)
			}
			sc, _, err := BuildSculptShellSceneCtx(context.Background(), doc.Name, df, SculptSurfaceOptions{})
			if err != nil {
				t.Fatalf("BuildSculptShellSceneCtx: %v", err)
			}
			if _, err := PaintSculptCtx(context.Background(), sc, df, math3d.Mat4Identity(), true); err != nil {
				t.Fatalf("PaintSculptCtx: %v", err)
			}
			own, err := AnalyzeSculptOwnersCtx(context.Background(), sc, df, math3d.Mat4Identity(), raw)
			if err != nil {
				t.Fatalf("AnalyzeSculptOwnersCtx: %v", err)
			}
			if len(own.Fragments) > 0 {
				t.Errorf("%s draft main solid has %d floating fragments, want 0: %+v", tc.name, len(own.Fragments), own.Fragments)
			}
			for id, info := range AnalyzeTopology(sc) {
				if !info.Watertight {
					t.Errorf("%s draft object %q is not watertight (boundary=%d nonManifold=%d)", tc.name, id, info.BoundaryEdges, info.NonManifoldEdges)
				}
			}

			// Verify deathwing's wing_membranes shell has no scattered loose fragments
			// (only the two mirrored wings).
			if tc.name == "deathwing" {
				for k := range df.shells {
					sh := &df.shells[k]
					if df.groups[sh.group].name != "wing_membranes" {
						continue
					}
					mesh, _, _, err := sh.field.PolygonizeStatsCtx(context.Background())
					if err != nil {
						t.Fatalf("wing_membranes polygonize: %v", err)
					}
					if sh.mirror >= 0 {
						mesh = withReflection(mesh, sh.mirror)
					}
					wsc := WrapSculptAsScene("wing_membranes", []scenemodel.Part{{Mesh: mesh}})
					info := AnalyzeTopology(wsc)["wing_membranes"]
					if info.Shells != 2 {
						t.Errorf("deathwing draft wing_membranes has %d connected shells, want 2 (left and right wings, no loose fragments)", info.Shells)
					}
				}
			}
		})
	}
}

func TestSculptDraftSilhouetteMatchesFullSDF(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping example sculpt silhouette test in -short mode")
	}
	const size = 80
	views := []string{ViewFront, ViewRight, ViewBack, ViewTop}
	spec := draftSilhouetteSpec{
		minIoU:        0.90,
		minRecall:     0.94,
		maxUnderDepth: 2.0,
	}

	cases := []struct {
		name string
		path string
	}{
		{"goblin", filepath.Join("..", "..", "examples", "goblin", "goblin_body.sculpt.yaml")},
		{"deathwing", filepath.Join("..", "..", "examples", "deathwing", "deathwing.sculpt.yaml")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile(tc.path)
			if err != nil {
				t.Skipf("example not found: %v", err)
			}
			doc, ds := ParseSculpt(tc.path, raw)
			if len(ds) > 0 {
				t.Fatalf("ParseSculpt: %v", ds)
			}

			// Reference: exact full-resolution SDF silhouette across all surfaces.
			fullField, err := CompileSculptCtx(context.Background(), doc, 0)
			if err != nil {
				t.Fatalf("CompileSculptCtx(full): %v", err)
			}
			box := fullFieldAllBounds(fullField)
			sz := box.Size()
			mpp := float64(max(sz.X, max(sz.Y, sz.Z))) * 1.15 / float64(size)
			anchorPx := [2]float64{float64(size) / 2, float64(size) / 2}

			// New draft build.
			draftField, err := CompileSculptDraftCtx(context.Background(), doc)
			if err != nil {
				t.Fatalf("CompileSculptDraftCtx: %v", err)
			}
			draftSc, _, err := BuildSculptShellSceneCtx(context.Background(), doc.Name, draftField, SculptSurfaceOptions{})
			if err != nil {
				t.Fatalf("BuildSculptShellSceneCtx(draft): %v", err)
			}

			// Legacy res=36 draft (must FAIL the same silhouette check).
			legacyDoc := *doc
			if len(legacyDoc.Groups) > 0 {
				legacyDoc.Groups = append([]SculptGroup(nil), legacyDoc.Groups...)
				for i := range legacyDoc.Groups {
					if legacyDoc.Groups[i].Resolution != nil && *legacyDoc.Groups[i].Resolution > 36 {
						r := 36
						legacyDoc.Groups[i].Resolution = &r
					}
				}
			}
			legacyField, err := CompileSculptCtx(context.Background(), &legacyDoc, 36)
			if err != nil {
				t.Fatalf("CompileSculptCtx(legacy 36): %v", err)
			}
			legacySc, _, err := BuildSculptShellSceneCtx(context.Background(), doc.Name, legacyField, SculptSurfaceOptions{})
			if err != nil {
				t.Fatalf("BuildSculptShellSceneCtx(legacy 36): %v", err)
			}

			legacyFailed := false
			for _, view := range views {
				cam, err := ReferenceCamera(view, size, size, mpp, anchorPx, box.Center(), box)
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
