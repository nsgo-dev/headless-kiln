package climesh

import (
	"image"
	"image/color"
	"math"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// StudioFloorHelp is the help of -studio-floor.
const StudioFloorHelp = "stand a model file under kiln's studio lights on a seamless paper floor with one soft shadow (lit and clay shading, png); false leaves a plain backdrop"

// PaperHelp is the help of -paper.
const PaperHelp = "`#rrggbb` colour of the paper a model file stands on under kiln's studio lights, which also tints the light it throws back (default the one of warm oat, slate and light mist that sets the model off, or the backdrop of a -studio-preset that has one)"

// ErrNoPaper is the usage error of -paper where no studio floor is drawn.
func ErrNoPaper() error {
	return clicore.Usagef("-paper colours the studio floor, which only a model file under kiln's studio lights stands on: it is not drawn for a scene file, with lights or a sky of your own, in linear formats, with depth of field, or under another -shading than lit or clay")
}

// StudioFloor is the paper floor under the model of a run.
type StudioFloor struct {
	// Y is the height the floor lies at: the lowest point of the model over all the poses the run shows.
	Y float32
	// Paper is the colour of its sheet.
	Paper core.Color
	// Occlude darkens the creases of the model and where its parts meet, which the path tracer does by itself and toon shading does without.
	Occlude bool
	// bare is whether the frames leave the model's fur out, which then touches the floor and shades it no more than it shows.
	bare bool
}

// stage is what OutputFlags.SetStage measures once for all the frames of a run.
type stage struct {
	floor *StudioFloor
	// look is how the studio shows the model of the run, or nil before SetStage.
	look *scenecore7.StudioLook
	// traced is set once the GPU has path-traced a frame of the run.
	traced bool
	// gpuOnly is whether a picture that the GPU cannot trace is not wanted.
	gpuOnly bool
	// points outline what a posed run frames in all its poses, and bounds is their box, so that its camera stands still. They are empty for a run without a clip and for one that travels.
	points []math3d.Vec3
	bounds math3d.AABB
}

// Floor is the studio floor SetStage found for the run, or nil.
func (o *OutputFlags) Floor() *StudioFloor { return o.stage.floor }

// backdrop is what shows through glass, or 0 without a floor.
func (s *stage) backdrop() core.Color {
	if s.floor == nil {
		return 0
	}
	return s.floor.Paper
}

// NewStudioFloor returns the floor under b's model as posed now, or nil when b is not under studio lights before their own backdrop, or has nothing to stand on it. The floor becomes part of the room that lights b. paper is the colour of -paper, or nil for the studio's own.
func NewStudioFloor(b *scenemodel.Built, shading string, paper *color.RGBA) *StudioFloor {
	if shading != rendercore.ShadingLit && shading != rendercore.ShadingClay {
		return nil
	}
	if !scenecore7.StudioLit(b) || b.Environment.Doc.Sky != nil || len(b.FogVolumes) > 0 || len(b.SmokeDomains) > 0 || rendercore.AnyCameraHasDOF(b) {
		return nil
	}
	f := &StudioFloor{Occlude: !scenecore5.AllToonShaded(b), bare: rendercore.BareShading(shading)}
	var ok bool
	if f.Y, ok = f.lowest(b, nil); !ok {
		return nil
	}
	sheet := scenecore7.PaperFor(b)
	if paper != nil {
		sheet = core.RGB(uint32(paper.R)<<16 | uint32(paper.G)<<8 | uint32(paper.B))
	}
	scenecore7.StandOnPaper(b, renderlookdev.LinearColor(sheet))
	f.Paper = sheet
	return f
}

// lowest is the height of the lowest point the frames show of b as posed now, false when there is none. posed is that pose where it has been measured, or nil.
func (f *StudioFloor) lowest(b *scenemodel.Built, posed scenecore6.PosedParts) (float32, bool) {
	if f.bare {
		defer furcoat.Undress(b)()
		posed = nil // It has the coats among its parts.
	}
	bounds, ok, err := scenecore8.TargetPosedBounds(b, "", posed)
	return bounds.Min.Y, ok && err == nil
}

// standReplica lights b, a replica of the scene SetStage prepared, from the paper that scene stands on.
func (o *OutputFlags) standReplica(b *scenemodel.Built) {
	if f := o.stage.floor; f != nil {
		scenecore7.StandOnPaper(b, renderlookdev.LinearColor(f.Paper))
	}
}

// Shadow measures the shadow b leaves on the floor in its present pose, for pictures of w x h pixels.
func (f *StudioFloor) Shadow(b *scenemodel.Built, w, h int) *renderlookdev.GroundShadow {
	if f.bare {
		defer furcoat.Undress(b)()
	}
	return renderlookdev.NewGroundShadow(b, renderlookdev.StudioKeyDir(b), renderlookdev.StudioFloorLamp, f.Y, max(w, h))
}

// Draw completes sf, a frame of b drawn without a background, with the floor and shadow; region is the part of the w x h frame it shows.
func (f *StudioFloor) Draw(sf *SampledFrame, b *scenemodel.Built, shadow *renderlookdev.GroundShadow, w, h int, region image.Rectangle) {
	opts := renderlookdev.StudioFloorOptions{Backdrop: f.Paper, FullW: w, FullH: h, Region: region}
	draw := func(dst image.Image) {
		if f.Occlude {
			shadow.Occlude(dst, sf.Cam, opts)
		}
		renderlookdev.ApplyStudioFloor(dst, sf.Cam, shadow, opts)
	}
	draw(sf.Img)
	if sf.Preview != nil && image.Image(sf.Preview) != sf.Img {
		draw(sf.Preview)
	}
}

// SetStage prepares o for the frames of a run that shows sc, or clip's poses of it at times, after the lighting and visibility overrides: whether a model file stands on the studio floor and is denoised and, for a clip, what the camera has to keep in view. model is whether sc was loaded from a model file rather than a scene. It leaves clip at the first of times. It fails when -paper has no floor to colour.
func (o *OutputFlags) SetStage(sc *sceneclothedit1.Scene, clip *animimport.Clip, times []time.Duration, model bool) error {
	o.stage = stage{}
	b := sc.Built
	if model && o.studioFloor && !o.Transparent && !o.bgColorSet && o.bgImg == nil && len(o.holdoutIDs) == 0 && o.Panorama == "" && o.Stereo == "" && o.OnionSkin == 0 && o.Dof == nil && o.WantsBeauty() && !rendercore.IsLinearFormat(o.Format) && o.Tonemap != rendercore.ToneMapFalseColor {
		if o.stage.floor = NewStudioFloor(b, o.Shading, o.paper); o.stage.floor != nil && o.Renderer == RendererPathtrace {
			o.stage.floor.Occlude = false
		}
	}
	if o.paper != nil && o.stage.floor == nil {
		return ErrNoPaper()
	}
	look := scenecore7.StudioLookOf(b, o.drawsBare())
	o.stage.look = &look
	if model && !o.denoiseSet && o.Renderer == RendererPathtrace && !rendercore.IsLinearFormat(o.Format) && scenecore7.StudioRoom(b) != nil {
		// A picture of a product shows no speckle.
		o.denoise = true
	}
	if clip == nil || len(times) == 0 {
		return nil
	}
	var l outline
	var widest float32
	for _, t := range times {
		clip.Pose(t)
		posed := scenecore6.PoseParts(b)
		if f := o.stage.floor; f != nil {
			if y, ok := f.lowest(b, posed); ok {
				f.Y = min(f.Y, y)
			}
		}
		if bounds, ok, err := scenecore8.TargetPosedBounds(b, o.FrameObject, posed); err == nil && ok {
			widest = max(widest, bounds.Size().Len())
			l.add(b, o.FrameObject, bounds, posed)
		}
	}
	clip.Pose(times[0])
	// A model that walks off would be small in a frame that holds its whole way: its camera follows it.
	if l.have && l.bounds.Size().Len() <= maxClipSpread*widest {
		o.stage.points, o.stage.bounds = l.points, l.bounds
	}
	return nil
}

// maxClipSpread is how many times the size of its largest pose a clip may reach for the camera to stand still.
const maxClipSpread = 2.2

// outlineCells is how many columns across each side of a pose outline looks at.
const outlineCells = 96

// outline gathers the points of poses that a camera fitted to all of them needs: the ends of each of a grid of columns through a pose, which miss its silhouette by no more than a column's width.
type outline struct {
	points []math3d.Vec3
	bounds math3d.AABB
	have   bool
	// ends are the lowest and the highest point of each column of a pose, and used whether it has any.
	ends [outlineCells][outlineCells][2]math3d.Vec3
	used [outlineCells][outlineCells]bool
}

// add looks at the pose b is in now, which posed was measured in.
func (l *outline) add(b *scenemodel.Built, objectID string, bounds math3d.AABB, posed scenecore6.PosedParts) {
	if l.have {
		l.bounds = l.bounds.Union(bounds)
	} else {
		l.bounds, l.have = bounds, true
	}
	l.used = [outlineCells][outlineCells]bool{}
	any := false
	size := bounds.Size()
	cell := func(v, lo, side float32) int {
		if !(side > 0) {
			return 0
		}
		return min(int((v-lo)/side*outlineCells), outlineCells-1)
	}
	_ = scenecore7.VisitPosed(b, objectID, posed, func(p math3d.Vec3) {
		any = true
		i, j := cell(p.X, bounds.Min.X, size.X), cell(p.Z, bounds.Min.Z, size.Z)
		if i < 0 || j < 0 {
			return // It is not a number.
		}
		e := &l.ends[i][j]
		if !l.used[i][j] {
			l.used[i][j] = true
			*e = [2]math3d.Vec3{p, p}
		}
		if p.Y < e[0].Y {
			e[0] = p
		}
		if p.Y > e[1].Y {
			e[1] = p
		}
	})
	if !any {
		// Points and lines have no vertices to visit.
		corners := scenecore4.BoxCorners(bounds)
		l.points = append(l.points, corners[:]...)
		return
	}
	for i := range outlineCells {
		for j := range outlineCells {
			if l.used[i][j] {
				l.points = append(l.points, l.ends[i][j][0], l.ends[i][j][1])
			}
		}
	}
}

// targetBounds is the box of -frame-object or the whole model as posed now, or over the whole of a clip whose camera stands still.
func (o *OutputFlags) targetBounds(b *scenemodel.Built, clip *animimport.Clip) (math3d.AABB, bool, error) {
	if clip != nil && len(o.stage.points) > 0 {
		return o.stage.bounds, true, nil
	}
	return scenecore8.TargetBounds(b, o.FrameObject)
}

// fitCamera is cam moved until -frame-object, or the whole model without it, fills the frame in its present pose, or in all of them for a clip.
func (o *OutputFlags) fitCamera(b *scenemodel.Built, clip *animimport.Clip, bounds math3d.AABB, cam *scene3d.Camera, aspect float32) *scene3d.Camera {
	margin := float32(scenecore8.FitMargin)
	if o.stage.floor != nil && o.FrameObject == "" {
		margin = scenecore8.StageMargin(bounds)
	}
	if clip == nil {
		return scenecore8.FitCameraWithin(b, o.FrameObject, bounds, cam, aspect, margin)
	}
	return scenecore6.FitCamera(cam, aspect, margin, func(fn func(math3d.Vec3)) {
		for _, p := range o.stage.points {
			fn(p)
		}
	})
}

// drawsBare reports whether a frame is rendered without its background, which is then left transparent or drawn by ApplyPostOverlays.
func (o *OutputFlags) drawsBare() bool {
	return o.Transparent || o.bgColorSet || o.bgImg != nil || o.stage.floor != nil
}

// OverlaysNeedPose reports whether ApplyPostOverlays draws something of the scene itself, which must then stand in the frame's pose again.
func (o *OutputFlags) OverlaysNeedPose() bool {
	return o.stage.floor != nil || o.ShadowCatcher || o.Freestyle || o.Grid || o.Bounds || o.Wireframe || o.Skeleton || o.Gizmos || o.Colliders || o.LookdevBalls
}

// overBackdrop lays straight linear colour pix with coverage alpha over a backdrop of one colour.
func overBackdrop(pix []math3d.Vec3, alpha []uint8, backdrop math3d.Vec3) {
	for i := range pix {
		a := float32(alpha[i]) / math.MaxUint8
		pix[i] = pix[i].Scale(a).Add(backdrop.Scale(1 - a))
	}
}

// exposure is what the studio gives the model of the run in a traced picture, unless the picture has a tone curve of its own or none.
func (o *OutputFlags) exposure() scenecore7.StudioExposure {
	if o.stage.look == nil || o.Tonemap != "" || rendercore.IsLinearFormat(o.Format) {
		return scenecore7.StudioExposure{}
	}
	return o.stage.look.Exposure
}

// look is what the traced room does for the metal of the model.
func (o *OutputFlags) look() scenecore7.StudioLook {
	if o.stage.look == nil {
		return scenecore7.StudioLook{}
	}
	return *o.stage.look
}

// StandReplica gives b, another copy of the scene of the run, the light of the paper the model of the run stands on.
func (o *OutputFlags) StandReplica(b *scenemodel.Built) {
	if f := o.stage.floor; f != nil {
		scenecore7.StandOnPaper(b, renderlookdev.LinearColor(f.Paper))
	}
}

// toneMap is img as a picture shows it, under the exposure the studio gives the model of the run.
func (o *OutputFlags) toneMap(img *lightbake.CameraImage, opts render3d.ToneMapOptions) *image.RGBA {
	if e := o.exposure(); e.Active() {
		shown := *img
		shown.Pix = make([]math3d.Vec3, len(img.Pix))
		for i, c := range img.Pix {
			shown.Pix[i] = e.Expose(c, opts.Exposure)
		}
		img, opts.Exposure = &shown, 1
	}
	return img.ToneMap(opts)
}
