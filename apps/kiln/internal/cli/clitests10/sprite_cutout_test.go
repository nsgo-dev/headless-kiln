package clitests10

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo-game/pkg/skeletal"
)

// cutoutSpine is the part of a Spine 4 skeleton JSON the cutout writes.
type cutoutSpine struct {
	Skeleton struct {
		Spine string `json:"spine"`
	} `json:"skeleton"`
	Bones []struct {
		Name, Parent   string
		X, Y, Rotation float64
	} `json:"bones"`
	Slots []struct {
		Name, Bone, Attachment string
	} `json:"slots"`
	Skins []struct {
		Name        string
		Attachments map[string]map[string]struct {
			X, Y, Rotation float64
			Width, Height  int
		}
	} `json:"skins"`
	Animations map[string]struct {
		Bones map[string]struct {
			Rotate []struct {
				Time, Value float64
			}
			Translate []struct {
				Time, X, Y float64
			}
		}
	} `json:"animations"`
}

// spineAtlasRegions reads a Spine 4 text atlas: its page, the page size and each region's bounds.
func spineAtlasRegions(t *testing.T, data []byte) (page string, w, h int, regions map[string]image.Rectangle) {
	t.Helper()
	regions = map[string]image.Rectangle{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	name := ""
	for i := 0; sc.Scan(); i++ {
		line := sc.Text()
		key, val, ok := strings.Cut(line, ":")
		switch {
		case i == 0:
			page = line
		case !ok:
			name = line
		case key == "size" && name == "":
			fmt.Sscanf(val, "%d,%d", &w, &h)
		case key == "bounds":
			var x, y, rw, rh int
			if _, err := fmt.Sscanf(val, "%d,%d,%d,%d", &x, &y, &rw, &rh); err != nil {
				t.Fatalf("atlas region %s: bounds %q: %v", name, val, err)
			}
			regions[name] = image.Rect(x, y, x+rw, y+rh)
		}
	}
	return page, w, h, regions
}

// cutoutCamera is the orthographic side camera that draws the canvas rectangle r of a cutout at its scale.
func cutoutCamera(rig *spritesheet.CutoutRig, r image.Rectangle) *scene3d.Camera {
	cx := (float64(r.Min.X)+float64(r.Dx())/2)/rig.PPM + rig.Anchor[0]
	cy := -(float64(r.Min.Y)+float64(r.Dy())/2)/rig.PPM + rig.Anchor[1]
	centre := math3d.Vec3{Y: float32(cy), Z: float32(cx)}
	cam := scene3d.NewOrthographicCamera(centre.Sub(math3d.Vec3{X: 10}), float32(float64(r.Dy())/rig.PPM), float32(r.Dx())/float32(r.Dy()), 0.05, 30)
	cam.LookAt(centre, math3d.Vec3{Y: 1})
	return cam
}

// iou is the intersection over union of the pixels two pictures of one size cover (alpha at least half).
func iou(a, b image.Image) float64 {
	in, un := 0, 0
	for y := a.Bounds().Min.Y; y < a.Bounds().Max.Y; y++ {
		for x := a.Bounds().Min.X; x < a.Bounds().Max.X; x++ {
			_, _, _, aa := a.At(x, y).RGBA()
			_, _, _, ba := b.At(x, y).RGBA()
			if aa >= 0x8000 && ba >= 0x8000 {
				in++
			}
			if aa >= 0x8000 || ba >= 0x8000 {
				un++
			}
		}
	}
	if un == 0 {
		return 0
	}
	return float64(in) / float64(un)
}

// composite draws the parts of a cutout posed with world bone poses (Spine's convention) into canvas rectangle r, sampling the page at the nearest pixel.
func composite(sp cutoutSpine, rig *spritesheet.CutoutRig, page image.Image, world map[string][3]float64, r image.Rectangle) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for _, p := range rig.Parts {
		att := sp.Skins[0].Attachments[p.Name][p.Name]
		b := world[p.Bone]
		s, c := math.Sincos(b[2] * math.Pi / 180)
		mx, my := b[0]+att.X*c-att.Y*s, b[1]+att.X*s+att.Y*c
		rot := (b[2] + att.Rotation) * math.Pi / 180
		rs, rc := math.Sincos(-rot)
		for py := 0; py < r.Dy(); py++ {
			for px := 0; px < r.Dx(); px++ {
				X, Y := float64(r.Min.X+px)+0.5-mx, -(float64(r.Min.Y+py)+0.5)-my
				lx, ly := X*rc-Y*rs, X*rs+Y*rc
				u, v := int(math.Floor(lx+float64(att.Width)/2)), int(math.Floor(float64(att.Height)/2-ly))
				if u < 0 || v < 0 || u >= att.Width || v >= att.Height {
					continue
				}
				col := page.At(p.Region[0]+u, p.Region[1]+v)
				if _, _, _, a := col.RGBA(); a >= 0x8000 {
					out.Set(px, py, col)
				}
			}
		}
	}
	return out
}

// worldBones composes a Spine skeleton's bones in setup pose plus each bone's offsets at key k of anim ("" for the setup pose) into world poses.
func worldBones(sp cutoutSpine, anim string, k int) map[string][3]float64 {
	w := map[string][3]float64{}
	for _, b := range sp.Bones {
		x, y, rot := b.X, b.Y, b.Rotation
		if tl, ok := sp.Animations[anim].Bones[b.Name]; ok && anim != "" {
			if len(tl.Rotate) > 0 {
				rot += tl.Rotate[k].Value
			}
			if len(tl.Translate) > 0 {
				x, y = x+tl.Translate[k].X, y+tl.Translate[k].Y
			}
		}
		p := w[b.Parent]
		s, c := math.Sincos(p[2] * math.Pi / 180)
		w[b.Name] = [3]float64{p[0] + x*c - y*s, p[1] + x*s + y*c, p[2] + rot}
	}
	return w
}

// TestSpriteCutout bakes the skinned template's walking rig into a side cutout and checks the Spine skeleton and atlas agree with each other and the page, NSGo Game loads its rig and atlas, the 2D bones sit at the projected joints in the rest pose and through the walk (in NSGo Game's runtime), the parts put back together cover the character as kiln draws it, posed and at rest, and a second bake writes the same bytes.
func TestSpriteCutout(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-in-place")
	rigGLB := filepath.Join(dir, "rig.glb")
	const fps = 10
	bake := func(name string) (clidraw.SpriteResult, map[string][]byte) {
		out := filepath.Join(dir, "out", name+".png")
		code, stdout, stderr := clitest1.RunCapture(t, "sprite", "-cutout", "side", "-size", "128x128", "-fps", fmt.Sprint(fps), "-loop", "-device", "cpu", "-o", out, "-json", rigGLB)
		var doc clidraw.SpriteResult
		clitest1.DecodeOne(t, stdout, &doc)
		if code != clicore.ExitOK || doc.Cutout == nil {
			t.Fatalf("sprite -cutout: exit %d, %+v\n%s", code, doc, stderr)
		}
		files := map[string][]byte{}
		f := doc.Cutout.Files
		for _, p := range []string{f.Image, f.Spine, f.SpineAtlas, f.Skel, f.Atlas} {
			data, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			files[strings.TrimPrefix(filepath.Base(p), name)] = data
		}
		return doc, files
	}
	doc, files := bake("hero")
	rig := doc.Cutout.CutoutRig
	if rig.View != spritesheet.CutoutSide || len(rig.Parts) != len(clitest1.ClipJoints) || len(rig.Bones) != len(clitest1.ClipJoints)+1 || len(rig.Animations) != 1 || rig.Animations[0].Name != "walk" {
		t.Fatalf("cutout of the skinned template: view %s, %d parts, %d bones, clips %+v; want one part and bone per joint (%d) and the root, and the walk", rig.View, len(rig.Parts), len(rig.Bones), rig.Animations, len(clitest1.ClipJoints))
	}

	// Spine: every name a slot, attachment or timeline uses is defined, parents come first, and each region is on the page, apart from the others, as big as its attachment.
	var sp cutoutSpine
	if err := json.Unmarshal(files[".spine.json"], &sp); err != nil {
		t.Fatalf("Spine JSON: %v", err)
	}
	if !strings.HasPrefix(sp.Skeleton.Spine, "4.") || len(sp.Skins) != 1 || sp.Skins[0].Name != "default" {
		t.Fatalf("Spine skeleton %q with skins %+v; want 4.x and one default skin", sp.Skeleton.Spine, sp.Skins)
	}
	bones := map[string]bool{}
	for i, b := range sp.Bones {
		if (i == 0) != (b.Parent == "") || (b.Parent != "" && !bones[b.Parent]) {
			t.Fatalf("Spine bone %d %q has parent %q; want only the first a root and every parent before its children", i, b.Name, b.Parent)
		}
		bones[b.Name] = true
	}
	page, pw, ph, regions := spineAtlasRegions(t, files[".atlas"])
	img, err := png.Decode(bytes.NewReader(files[".png"]))
	if err != nil {
		t.Fatal(err)
	}
	if page != filepath.Base(doc.File) || pw != img.Bounds().Dx() || ph != img.Bounds().Dy() || len(regions) != len(sp.Slots) {
		t.Fatalf("Spine atlas page %q %dx%d with %d regions; want %s %v with one region per slot (%d)", page, pw, ph, len(regions), filepath.Base(doc.File), img.Bounds().Size(), len(sp.Slots))
	}
	for i, s := range sp.Slots {
		att, ok := sp.Skins[0].Attachments[s.Name][s.Attachment]
		reg, rok := regions[s.Attachment]
		if !bones[s.Bone] || !ok || !rok || reg.Dx() != att.Width || reg.Dy() != att.Height || !reg.In(image.Rect(0, 0, pw, ph)) {
			t.Fatalf("Spine slot %+v: bone %v, attachment %+v (%v), region %v (%v); want a defined bone and an attachment the size of its region on the page", s, bones[s.Bone], att, ok, reg, rok)
		}
		for _, o := range sp.Slots[i+1:] {
			if reg.Overlaps(regions[o.Attachment]) {
				t.Fatalf("regions %s %v and %s %v overlap", s.Attachment, reg, o.Attachment, regions[o.Attachment])
			}
		}
	}
	for name, a := range sp.Animations {
		for b, tl := range a.Bones {
			if !bones[b] || (len(tl.Rotate) != 0 && len(tl.Rotate) != rig.Animations[0].Keys) || (len(tl.Translate) != 0 && len(tl.Translate) != rig.Animations[0].Keys) {
				t.Fatalf("Spine animation %s: timeline of bone %q with %d rotate and %d translate keys; want a defined bone keyed %d times", name, b, len(tl.Rotate), len(tl.Translate), rig.Animations[0].Keys)
			}
		}
	}

	// NSGo Game reads the rig and its atlas, and every slot's frame is in the atlas.
	sd, err := skeletal.Load(files[".skel.yaml"])
	if err != nil {
		t.Fatalf("skeletal.Load: %v", err)
	}
	atlas := clitest3.LoadAtlas(t, files[".png"], files[".json"])
	for _, s := range sd.Slots {
		if _, ok := atlas.Frames[sd.Skins["default"][s.Name].Frame]; !ok {
			t.Fatalf("slot %s's frame %q is not in the atlas", s.Name, sd.Skins["default"][s.Name].Frame)
		}
	}
	if a := sd.Animations["walk"]; a == nil || !a.Loop {
		t.Fatalf("NSGo walk animation %+v; want it looping (-loop)", a)
	}

	// Each joint, projected from the side, against its bone in NSGo Game's runtime and its part's pivot.
	in, err := cliassemble2.LoadRenderInputs(rigGLB, &clicore.Common{Size: clicore.Size{W: 128, H: 128}, Ss: 1, Msaa: 4})
	if err != nil {
		t.Fatal(err)
	}
	var mdl *scenemodel.Model
	for _, m := range in.Sc.Built.Models {
		mdl = m
	}
	project := func() map[string][2]float64 {
		out := map[string][2]float64{}
		for i, n := range mdl.Doc.Nodes {
			if slices.Contains(clitest1.ClipJoints, n.Name) {
				p := mdl.Nodes[i].WorldMatrix().TransformPoint(math3d.Vec3{})
				out[n.Name] = [2]float64{(float64(p.Z) - rig.Anchor[0]) * rig.PPM, -(float64(p.Y) - rig.Anchor[1]) * rig.PPM}
			}
		}
		return out
	}
	sk := skeletal.NewSkeleton(sd, atlas)
	sk.UpdateWorldTransforms()
	rest := project()
	for _, p := range rig.Parts {
		j := rest[p.Bone]
		b, _ := sk.WorldBone(p.Bone)
		if px, py := float64(p.Canvas[0])+p.Pivot[0], float64(p.Canvas[1])+p.Pivot[1]; math.Hypot(px-j[0], py-j[1]) > 1 || math.Hypot(float64(b.X)-j[0], float64(b.Y)-j[1]) > 1 {
			t.Errorf("rest pose: %s's joint projects to %v; its pivot is at (%v, %v) and NSGo Game puts its bone at (%v, %v)", p.Bone, j, px, py, b.X, b.Y)
		}
	}
	ai := slices.IndexFunc(mdl.Doc.Animations, func(a gltf.Animation) bool { return a.Name == "walk" })
	clip, err := anim3d.ClipFromGLTF(mdl.Doc, ai)
	if err != nil {
		t.Fatal(err)
	}
	poseAt := func(k int) {
		pose := clip.Sample(time.Duration(k) * time.Second / fps)
		for _, tr := range clip.Tracks {
			mdl.Nodes[tr.JointIndex].SetLocal(pose.Joints[tr.JointIndex])
		}
	}
	for k := 1; k < rig.Animations[0].Keys-1; k += 2 {
		poseAt(k)
		sk := skeletal.NewSkeleton(sd, atlas)
		if err := sk.Play("walk", true); err != nil {
			t.Fatal(err)
		}
		sk.Update(time.Duration(k) * time.Second / fps)
		for name, j := range project() {
			if b, _ := sk.WorldBone(name); math.Hypot(float64(b.X)-j[0], float64(b.Y)-j[1]) > 1 {
				t.Errorf("walk key %d: %s's joint projects to %v, NSGo Game puts its bone at (%v, %v)", k, name, j, b.X, b.Y)
			}
		}
	}

	// The parts put back together against the whole character drawn from the side, at rest and posed.
	box := image.Rect(int(rig.Bounds[0])-4, -int(rig.Bounds[1]+rig.Bounds[3])-4, int(rig.Bounds[0]+rig.Bounds[2])+4, -int(rig.Bounds[1])+4)
	draw := func() image.Image {
		sess, err := renderanime.NewSession(in.Sc.Built, rendercore.Options{W: box.Dx(), H: box.Dy(), MSAA: 4, Transparent: true, Device: rendercore.DeviceCPU})
		if err != nil {
			t.Fatal(err)
		}
		defer sess.Close()
		frame, _, err := sess.Frame(cutoutCamera(rig, box))
		if err != nil {
			t.Fatal(err)
		}
		return frame
	}
	k := 3
	poseAt(k)
	posed := draw()
	// A fresh copy of the rig for the rest pose.
	if in, err = cliassemble2.LoadRenderInputs(rigGLB, &clicore.Common{Size: clicore.Size{W: 128, H: 128}, Ss: 1, Msaa: 4}); err != nil {
		t.Fatal(err)
	}
	atRest := draw()
	restIoU, posedIoU := iou(composite(sp, rig, img, worldBones(sp, "", 0), box), atRest), iou(composite(sp, rig, img, worldBones(sp, "walk", k), box), posed)
	t.Logf("intersection over union: %.3f at rest, %.3f at walk key %d", restIoU, posedIoU, k)
	if got := restIoU; got < 0.95 {
		t.Errorf("rest pose: the parts cover %.3f of the character's pixels (intersection over union), want at least 0.95", got)
	}
	if got := posedIoU; got < 0.85 {
		t.Errorf("walk key %d: the posed parts cover %.3f of the posed character's pixels (intersection over union), want at least 0.85", k, got)
	}

	again, files2 := bake("hero2")
	if again.PixelSHA256 != doc.PixelSHA256 {
		t.Errorf("second bake's page hash %s, first %s", again.PixelSHA256, doc.PixelSHA256)
	}
	for ext, data := range files {
		other := files2[ext]
		if ext != ".png" {
			other = bytes.ReplaceAll(other, []byte("hero2.png"), []byte("hero.png"))
		}
		if !bytes.Equal(data, other) {
			t.Errorf("second bake's %s differs from the first's", ext)
		}
	}
}

// TestSpriteCutoutRefusesSheetFlags checks -cutout refuses the flags of a multi-direction sheet and a model without a skin.
func TestSpriteCutoutRefusesSheetFlags(t *testing.T) {
	dir := clitest3.ClipRig(t)
	rigGLB := filepath.Join(dir, "rig.glb")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-cutout", "side", "-dirs", "4", rigGLB}, "-dirs cannot be combined with -cutout"},
		{[]string{"-cutout", "top", rigGLB}, "-cutout must be side or front"},
		{[]string{"-cutout", "side", "-ppm", "shared", rigGLB}, "-ppm with -cutout"},
		{[]string{"-cutout", "side", "-loop=jog", rigGLB}, `no clip named "jog"`},
	} {
		code, _, stderr := clitest1.RunCapture(t, append([]string{"sprite", "-o", filepath.Join(dir, "out", "x.png")}, tc.args...)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("sprite %v: exit %d, %s; want usage error %q", tc.args, code, stderr, tc.want)
		}
	}
}
