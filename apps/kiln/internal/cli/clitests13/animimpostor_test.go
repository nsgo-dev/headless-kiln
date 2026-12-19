package clitests13

import (
	"bytes"
	"encoding/json"
	"image"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/animimpostor"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// runAnimimpostor bakes rig into out and returns its report.
func runAnimimpostor(t *testing.T, rig, out string, extra ...string) clidraw.AnimimpostorResult {
	t.Helper()
	args := append([]string{"animimpostor", rig, "-o", out, "-json"}, extra...)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	var doc clidraw.AnimimpostorResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK || doc.Impostor == nil {
		t.Fatalf("kiln %s: exit %d %s\n%s", strings.Join(args, " "), code, doc.Error, stderr)
	}
	return doc
}

// impostorCell crops view v of frame g out of its albedo page.
func impostorCell(t *testing.T, dir string, m *animimpostor.Metadata, v, g int) *image.RGBA {
	t.Helper()
	page := clitest2.DecodePNGFile(t, filepath.Join(dir, m.Atlas.Albedo[m.Frames[g].Page]))
	x := int(math.Round((m.Frames[g].UVOffset[0] + m.Views[v].UVOffset[0]) * float64(m.Atlas.Width)))
	y := int(math.Round((m.Frames[g].UVOffset[1] + m.Views[v].UVOffset[1]) * float64(m.Atlas.Height)))
	out := image.NewRGBA(image.Rect(0, 0, m.Cell.Width, m.Cell.Height))
	draw.Draw(out, out.Rect, page, image.Pt(x, y), draw.Src)
	return out
}

// cellCamera rebuilds, from the metadata alone, the camera that drew view v with the character's root moved by shift from rest.
func cellCamera(m *animimpostor.Metadata, v int, shift math3d.Vec3) *scene3d.Camera {
	vec := func(a [3]float64) math3d.Vec3 {
		return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
	}
	right, up, dir := vec(m.Views[v].Right), vec(m.Views[v].Up), vec(m.Views[v].Direction)
	c := m.Cell
	target := vec(m.Pivot.World).Sub(right.Scale(float32((c.Pivot[0] - 0.5) * c.WorldWidth))).Sub(up.Scale(float32((0.5 - c.Pivot[1]) * c.WorldHeight))).Add(shift)
	dist := float32(m.Bounds.Radius*4 + c.WorldHeight + 2)
	cam := scene3d.NewOrthographicCamera(target.Add(dir.Scale(dist)), float32(c.WorldHeight), float32(c.Width)/float32(c.Height), 0.05, 3*dist)
	cam.LookAt(target, up)
	return cam
}

// rootNode returns the model node named name.
func rootNode(t *testing.T, b *scenemodel.Built, name string) *scene3d.Node {
	t.Helper()
	for _, m := range b.Models {
		for i, n := range m.Doc.Nodes {
			if n.Name == name && m.Nodes[i] != nil {
				return m.Nodes[i]
			}
		}
	}
	t.Fatalf("no node %q", name)
	return nil
}

func worldOf(n *scene3d.Node) math3d.Vec3 { return n.WorldMatrix().TransformPoint(math3d.Vec3{}) }

// opaqueMask returns which pixels of img are opaque (alpha above half) and their bounding box.
func opaqueMask(img *image.RGBA) ([]bool, image.Rectangle) {
	b := img.Bounds()
	mask := make([]bool, b.Dx()*b.Dy())
	box := image.Rectangle{}
	for y := range b.Dy() {
		for x := range b.Dx() {
			if img.Pix[y*img.Stride+x*4+3] > 127 {
				mask[y*b.Dx()+x] = true
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return mask, box
}

// TestAnimimpostor bakes Kiln's own skinned template character, with a travelling walk and an idle, into 8 yaw views of 8 frames each, and holds the bake to the clips: the grid and metadata, each cell's silhouette against a direct render through the camera the metadata describes, a pivot that stays at the feet, root motion that matches the walk, byte-identical reruns, and an NSGo Game scene that plays the clips.
func TestAnimimpostor(t *testing.T) {
	dir := clitest3.ClipRig(t)
	walk := clitest3.ClipRun(t, dir, "walk", "-cadence", "120")
	clitest3.ClipRun(t, dir, "idle")
	rig := filepath.Join(dir, "rig.glb")
	out := filepath.Join(dir, "imp")
	doc := runAnimimpostor(t, rig, out, "-clips", "walk,idle", "-views", "8", "-frames", "8", "-size", "32x48", "-depth", "-ktx2")
	m := doc.Impostor

	t.Run("grid", func(t *testing.T) {
		if m.Layout != animimpostor.LayoutYaw || len(m.Views) != 8 || len(m.Frames) != 16 || len(m.Clips) != 2 {
			t.Fatalf("layout %s, %d views, %d frames, %d clips; want yaw, 8, 16, 2", m.Layout, len(m.Views), len(m.Frames), len(m.Clips))
		}
		// 16 frames of 8 views of 32x48 cells: blocks of 256x48 packed 2 across and 8 down.
		a := m.Atlas
		if a.Width != 512 || a.Height != 384 || a.Pages != 1 || a.BlockCols != 2 || a.BlockRows != 8 || a.ViewCols != 8 || a.ViewRows != 1 {
			t.Fatalf("atlas %+v, want one 512x384 page of 2x8 blocks of 8x1 views", a)
		}
		if m.Cell.UVScale != [2]float64{0.0625, 0.125} || m.Cell.Pivot[0] != 0.5 || m.Cell.Pivot[1] < 0.9 || m.Cell.Pivot[1] > 1 {
			t.Fatalf("cell %+v: want uv scale 1/16 x 1/8 and the pivot at the bottom centre", m.Cell)
		}
		for i, v := range m.Views {
			if v.Azimuth != float64(i)*45 || v.Col != i || v.Row != 0 || v.UVOffset != [2]float64{float64(i) * 0.0625, 0} {
				t.Errorf("view %d = %+v, want azimuth %d at column %d", i, v, i*45, i)
			}
		}
		for ci, want := range []string{"walk", "idle"} {
			c := m.Clips[ci]
			if c.Name != want || c.FirstFrame != ci*8 || c.Frames != 8 || len(c.RootMotion) != 8 || !c.Loop {
				t.Errorf("clip %d = %+v, want looping %s at frames %d-%d", ci, c, want, ci*8, ci*8+7)
			}
		}
		for g, f := range m.Frames {
			want := [2]float64{float64(g%2) * 0.5, float64(g/2) * 0.125}
			if f.Index != g || f.Frame != g%8 || f.UVOffset != want || f.Page != 0 {
				t.Errorf("frame %d = %+v, want frame %d at %v", g, f, g%8, want)
			}
		}
		for _, f := range []string{"albedo.png", "normal.png", "depth.png", "albedo.ktx2", "normal.ktx2", "depth.ktx2", animimpostor.MeshFile, animimpostor.SceneFile, animimpostor.MetadataFile, "strips/00_walk.png", "strips/01_idle.png"} {
			if _, err := os.Stat(filepath.Join(out, f)); err != nil {
				t.Errorf("missing %s: %v", f, err)
			}
		}
		if b := clitest2.DecodePNGFile(t, filepath.Join(out, "albedo.png")).Bounds(); b.Dx() != 512 || b.Dy() != 384 {
			t.Errorf("albedo.png is %v", b)
		}
		var onDisk animimpostor.Metadata
		data, err := os.ReadFile(filepath.Join(out, animimpostor.MetadataFile))
		if err != nil || json.Unmarshal(data, &onDisk) != nil || onDisk.PixelSHA256 != m.PixelSHA256 || onDisk.Mesh != animimpostor.MeshFile {
			t.Fatalf("impostor.json does not match the report: %v", err)
		}
	})

	sc, err := cliassemble2.LoadRenderInputs(rig, &clicore.Common{Size: clicore.Size{W: 32, H: 48}, Ss: 1, Msaa: 4})
	if err != nil {
		t.Fatal(err)
	}
	b := sc.Sc.Built
	root := rootNode(t, b, m.Root.Node)
	rest := worldOf(root)
	poser := func(name string) *sceneclothproxy.ClipPoser {
		p, err := sceneclothproxy.NewClipPoser(b, name)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}

	t.Run("silhouette", func(t *testing.T) {
		sess, err := renderanime.NewSession(b, rendercore.Options{W: 32, H: 48, SS: 1, MSAA: 4, FXAA: rendercore.FXAAOff, Transparent: true, Device: rendercore.DeviceCPU})
		if err != nil {
			t.Fatal(err)
		}
		defer sess.Close()
		p := poser("walk")
		defer p.Restore()
		for _, c := range [][2]int{{0, 0}, {2, 3}, {5, 6}, {7, 1}} {
			v, g := c[0], c[1]
			p.Pose(m.Frames[g].Time)
			r := worldOf(root)
			direct, _, err := sess.Frame(cellCamera(m, v, math3d.Vec3{X: r.X - rest.X, Z: r.Z - rest.Z}))
			if err != nil {
				t.Fatal(err)
			}
			got, _ := opaqueMask(impostorCell(t, out, m, v, g))
			want, _ := opaqueMask(direct)
			inter, union := 0, 0
			for i := range got {
				if got[i] && want[i] {
					inter++
				}
				if got[i] || want[i] {
					union++
				}
			}
			if union == 0 || float64(inter)/float64(union) < 0.97 {
				t.Errorf("view %d frame %d: silhouette IoU %d/%d against a direct render, want at least 0.97", v, g, inter, union)
			}
		}
	})

	t.Run("pivot", func(t *testing.T) {
		pivotRow := m.Cell.Pivot[1] * float64(m.Cell.Height)
		for g := range 8 {
			// The lowest foot stands on the pivot's row in every frame of the front and side views.
			for _, v := range []int{0, 2} {
				_, box := opaqueMask(impostorCell(t, out, m, v, g))
				if math.Abs(float64(box.Max.Y)-pivotRow) > 1.5 {
					t.Errorf("view %d frame %d: feet end at row %d, pivot at %.2f", v, g, box.Max.Y, pivotRow)
				}
			}
		}
		// Kept in the cells, the same walk crosses the side view by its travel; in place, its last frame stands where its first does.
		keep := runAnimimpostor(t, rig, filepath.Join(dir, "keep"), "-clips", "walk", "-views", "4", "-frames", "8", "-size", "32x48", "-root-motion", "keep", "-scene=false", "-mesh", "none")
		drift := func(dir string, m *animimpostor.Metadata, v int) float64 {
			_, first := opaqueMask(impostorCell(t, dir, m, v, 0))
			_, last := opaqueMask(impostorCell(t, dir, m, v, 7))
			return math.Abs(float64(last.Min.X+last.Max.X-first.Min.X-first.Max.X) / 2)
		}
		if inPlace, kept := drift(out, m, 2), drift(filepath.Join(dir, "keep"), keep.Impostor, 1); kept < 4 || inPlace > 1.5 {
			t.Errorf("the side view's last frame stands %.1f px from its first in place and %.1f px kept; want the travel only when kept", inPlace, kept)
		}
	})

	t.Run("root motion", func(t *testing.T) {
		c := m.Clips[0]
		travel := math.Hypot(c.CycleMotion[0], c.CycleMotion[1])
		if math.Abs(c.Speed-walk.Gait.Speed) > 0.02*walk.Gait.Speed || math.Abs(travel-walk.Gait.Speed*walk.Gait.Duration) > 0.02*travel {
			t.Fatalf("walk travels %v (speed %v), kiln clip reports %v m/s over %v s", c.CycleMotion, c.Speed, walk.Gait.Speed, walk.Gait.Duration)
		}
		for n, rm := range c.RootMotion {
			want := float64(n) / float64(c.Frames)
			got := (rm[0]*c.CycleMotion[0] + rm[1]*c.CycleMotion[1]) / (travel * travel)
			if math.Abs(got-want) > 0.05 {
				t.Errorf("frame %d: %.3f of the cycle's travel, want %.3f", n, got, want)
			}
		}
		p := poser("walk")
		defer p.Restore()
		p.Pose(0)
		start := worldOf(root)
		for n, rm := range c.RootMotion {
			p.Pose(m.Frames[n].Time)
			r := worldOf(root)
			if math.Abs(rm[0]-float64(r.X-start.X)) > 1e-5 || math.Abs(rm[1]-float64(r.Z-start.Z)) > 1e-5 {
				t.Errorf("frame %d: root motion %v, the clip moves its root %v", n, rm, r.Sub(start))
			}
		}
		if idle := m.Clips[1]; idle.Speed > 1e-3 {
			t.Errorf("idle travels at %v m/s", idle.Speed)
		}
	})

	t.Run("hemi", func(t *testing.T) {
		h := runAnimimpostor(t, rig, filepath.Join(dir, "hemi"), "-clips", "idle", "-layout", "hemi", "-views", "4", "-frames", "2", "-size", "24x24", "-mesh", "cross", "-scene=false").Impostor
		if h.Grid != 4 || len(h.Views) != 16 || len(h.Frames) != 2 || h.Atlas.ViewCols != 4 || h.Atlas.ViewRows != 4 || h.Atlas.Width != 192 || h.Atlas.Height != 96 {
			t.Fatalf("hemi bake: grid %d, %d views, %d frames, atlas %+v; want 16 views of 4x4 blocks side by side", h.Grid, len(h.Views), len(h.Frames), h.Atlas)
		}
		for _, v := range h.Views {
			if v.OctUV == nil || v.Direction[1] < -1e-6 || math.Abs(v.OctUV[0]-float64(v.Col)/3) > 1e-5 || math.Abs(v.OctUV[1]-float64(v.Row)/3) > 1e-5 {
				t.Errorf("view %+v: want an upper-hemisphere direction decoded from (col, row) / 3", v)
			}
		}
		code, _, _ := clitest1.RunCapture(t, "animimpostor", rig, "-frames", "4", "-fps", "12", "-o", filepath.Join(dir, "bad"))
		if code != clicore.ExitUsage {
			t.Errorf("-frames with -fps: exit %d, want the usage code", code)
		}
	})

	t.Run("deterministic", func(t *testing.T) {
		again := filepath.Join(dir, "again")
		runAnimimpostor(t, rig, again, "-clips", "walk,idle", "-views", "8", "-frames", "8", "-size", "32x48", "-depth", "-ktx2")
		for _, f := range []string{"albedo.png", "normal.png", "depth.png", "albedo.ktx2", animimpostor.MeshFile, animimpostor.SceneFile, animimpostor.MetadataFile, "strips/00_walk.png"} {
			a, errA := os.ReadFile(filepath.Join(out, f))
			b, errB := os.ReadFile(filepath.Join(again, f))
			if errA != nil || errB != nil || !bytes.Equal(a, b) {
				t.Errorf("%s differs between two runs (%v, %v)", f, errA, errB)
			}
		}
	})

	t.Run("scene", func(t *testing.T) {
		// NSGo Game plays each clip's front-view strip as a sprite3d flipbook.
		s, ds, err := sceneclothedit1.Load(filepath.Join(out, animimpostor.SceneFile), scenecore2.LoadOptions{})
		if err != nil || s == nil || s.Built == nil || len(s.Built.Sprites3D) != 2 {
			t.Fatalf("load scene: %v %v", err, ds)
		}
		frame := func(at time.Duration) *image.RGBA {
			s.Built.SeekTime(at)
			cam, ok := s.Built.ActiveCamera(64.0 / 36)
			if !ok {
				t.Fatal("scene has no camera")
			}
			sess, err := renderanime.NewSession(s.Built, rendercore.Options{W: 64, H: 36, SS: 1, MSAA: 4, Device: rendercore.DeviceCPU})
			if err != nil {
				t.Fatal(err)
			}
			defer sess.Close()
			img, _, err := sess.Frame(cam)
			if err != nil {
				t.Fatal(err)
			}
			return img
		}
		if s.Built.Sprites3D[0].Doc.Frames != [2]int{8, 1} {
			t.Errorf("walk sprite grid %v, want 8x1", s.Built.Sprites3D[0].Doc.Frames)
		}
		first, later := frame(0), frame(time.Duration(float64(time.Second)*2.5/m.Clips[0].FPS))
		if bytes.Equal(first.Pix, later.Pix) {
			t.Error("the scene shows the same picture at two times: the sprites do not play")
		}
		gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "anim", "animimpostor-scene.png"), later, clitest1.PixelTolerance)
	})
}
