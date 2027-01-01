// Package spritesheet bakes 3D scenes into 2D spritesheets and their atlases: every subject, clip, direction and frame rendered into a cell, packed onto one sheet and described in Kiln's JSON or TexturePacker's, with Aseprite frame tags and slices that NSGo Game's sprite.LoadAtlas reads. kiln sprite and the Go API's BakeSprite both call Bake.
package spritesheet

import (
	"errors"
	"fmt"
	"image"
	"math"
	"regexp"
	"runtime"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/motionvec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/parallel"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// UsageError is an option that cannot work, named by its kiln sprite flag; kiln sprite exits with its usage code on one.
type UsageError struct{ Msg string }

func (e *UsageError) Error() string { return e.Msg }

func usagef(format string, args ...any) error {
	return &UsageError{Msg: fmt.Sprintf(format, args...)}
}

// Subject is one thing the sheet shows: the scene at Scene, or only its object Object and that object's descendants.
type Subject struct {
	// ID names the subject's frames and tags; "" for the one subject of a sprite without -subjects.
	ID     string
	Scene  string
	Object string
}

// Clip is one clip to play: the timeline cutscene File, named Name in frame and tag names ("" for a single unnamed clip), looping when Loop is set. With Load, which binds a clip to a loaded scene, it is a clip of the model instead, and File is what messages call it.
type Clip struct {
	Name string
	File string
	Loop bool
	Load func(sc *sceneclothedit1.Scene, o animimport.Options) (*animimport.Clip, []diag.Diagnostic, error)
}

// Loader loads and builds the scene or model at path for a w x h cell.
type Loader func(path string) (*sceneclothedit1.Scene, []diag.Diagnostic, error)

// Options are what Bake bakes, as kiln sprite's flags set them.
type Options struct {
	Subjects []Subject
	// Clips are played on every subject; empty bakes a static sprite. They need the subjects to share one scene, the one the cutscenes name.
	Clips []Clip
	// W and H are the cell size in pixels.
	W, H int
	FPS  int
	// Dirs is the number of evenly spaced directions, 1, 2, 4, 8 or 16, the first at StartAngle degrees of azimuth (0 looks at the front, +Z) and all at Elevation degrees.
	Dirs                  int
	Elevation, StartAngle float64
	// Ortho uses orthographic cameras; without it, FOV is the perspective cameras' vertical field of view in degrees.
	Ortho       bool
	FOV         float64
	SS, MSAA    int
	Transparent bool
	Studio      bool
	Shading     string
	// Target frames one object of a sprite without subjects; Isolate and Hide restrict what is drawn, Hide also for subjects.
	Target        string
	Isolate, Hide []string
	PixelArt      *PixelArtOptions
	Trim, POT     bool
	// Fit frames each subject tightly at one scale for all its cells, Margin pixels from every edge (orthographic only). PPM fixes that scale, in pixels per metre, for every subject; SharedScale uses the largest at which every subject fits.
	Fit         bool
	Margin      int
	PPM         float64
	SharedScale bool
	// Points are object ids or bones projected into every frame; Hitboxes are object ids whose projected bounding boxes every frame records.
	Points, Hitboxes []string
	// Mirror renders only the directions on one side of the front and mirrors them for the other.
	Mirror bool
	// NormalMap and DepthMap bake pixel-aligned companion camera-space normal and linear depth atlases alongside the beauty sheet.
	NormalMap bool
	DepthMap  bool
	// EmissionMap bakes a pixel-aligned companion of the emission pass (black where nothing glows); MaskMap one packed as MaskChannels.
	EmissionMap bool
	MaskMap     bool
	// Motion bakes a companion sheet of each frame's screen-space motion to the next frame of its clip, encoded by motionvec.Encode with range MotionRange, as a fraction of the cell (0 for the smallest that holds every offset).
	Motion      bool
	MotionRange float64
	// Impostor, when > 0, bakes an Impostor x Impostor octahedral impostor grid instead of azimuth -dirs.
	Impostor     int
	ImpostorMode string
	Device       string
	Workers      int
	// Image is the sheet's file name the atlas records.
	Image string
	Load  Loader
	// OnDevice, when set, is called once with the device the first session opened on.
	OnDevice func(rendercore.DeviceInfo)
	// OnCell, when set, is called with 0 before the first cell and after each with how many of total are rendered.
	OnCell func(done, total int)
}

// Result is a baked sheet.
type Result struct {
	Sheet       *image.RGBA
	NormalSheet *image.RGBA
	DepthSheet  *image.RGBA
	// EmissionSheet and MaskSheet are the -emission-map and -mask-map companions.
	EmissionSheet *image.RGBA
	MaskSheet     *image.RGBA
	// MotionSheet holds screen-space motion vectors for frame blending.
	MotionSheet *image.RGBA
	Atlas       *Atlas
	Diagnostics []diag.Diagnostic
	Device      rendercore.DeviceInfo
	// Workers is the most cells rendered at once.
	Workers int
	// Empty says a sprite without subjects had nothing visible to frame; Sheet and Atlas are nil.
	Empty bool
}

var (
	clipName    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)
	notClipName = regexp.MustCompile(`[^A-Za-z0-9]+`)
)

// validate checks o, naming the kiln sprite flag at fault.
func (o *Options) validate() error {
	if len(o.Subjects) == 0 {
		return usagef("nothing to bake: give a scene or -subjects")
	}
	scenes := map[string]bool{}
	ids := map[string]bool{}
	for _, s := range o.Subjects {
		if s.Scene == "" {
			return usagef("subject %q has no scene", s.ID)
		}
		scenes[s.Scene] = true
		if len(o.Subjects) > 1 && s.ID == "" {
			return usagef("every one of several subjects needs an id")
		}
		if ids[s.ID] {
			return usagef("-subjects: %q is listed twice", s.ID)
		}
		ids[s.ID] = true
	}
	names := map[string]bool{}
	for _, c := range o.Clips {
		switch {
		case c.Name == "" && len(o.Clips) > 1:
			return usagef("-anim: name every one of several clips, as name=file")
		case c.Name != "" && !clipName.MatchString(c.Name):
			return usagef("-anim: clip name %q must be letters, digits and '-', starting with a letter or digit", c.Name)
		case names[c.Name]:
			return usagef("-anim: clip %q is given twice", c.Name)
		}
		names[c.Name] = true
	}
	if len(o.Clips) > 0 && len(scenes) > 1 {
		return usagef("-anim and -clip play on one scene or model; subjects from other files cannot share them")
	}
	if o.ImpostorMode != "" && o.ImpostorMode != ImpostorModeHemi && o.ImpostorMode != ImpostorModeFull {
		return usagef("-impostor-mode must be %s or %s, got %q", ImpostorModeHemi, ImpostorModeFull, o.ImpostorMode)
	}
	if o.Impostor != 0 {
		if o.Impostor < MinImpostorGrid || o.Impostor > MaxImpostorGrid {
			return usagef("-impostor must be between %d and %d, got %d", MinImpostorGrid, MaxImpostorGrid, o.Impostor)
		}
		if o.Trim {
			return usagef("-impostor requires a uniform grid and cannot be combined with -trim")
		}
		if o.Mirror {
			return usagef("-impostor cannot be combined with -mirror")
		}
		if len(o.Clips) > 0 {
			return usagef("-impostor bakes a static octahedral atlas and cannot be combined with -anim or -clip")
		}
		if len(o.Subjects) > 1 {
			return usagef("-impostor bakes one subject per atlas and cannot be combined with multiple -subjects")
		}
		if !o.Ortho {
			return usagef("-impostor requires orthographic projection (-ortho)")
		}
	} else {
		switch o.Dirs {
		case 1, 2, 4, 8, 16:
		default:
			return usagef("-dirs must be 1, 2, 4, 8 or 16, got %d", o.Dirs)
		}
	}
	if o.W < 1 || o.H < 1 {
		return usagef("-size must be positive, got %dx%d", o.W, o.H)
	}
	if o.FPS < 1 || o.FPS > animcore.MaxFPS {
		return usagef("-fps must be between 1 and %d, got %d", animcore.MaxFPS, o.FPS)
	}
	if !finite(o.Elevation) || o.Elevation < -85 || o.Elevation > 89 {
		return usagef("-elevation must be between -85 and 89 degrees, got %v", o.Elevation)
	}
	if !finite(o.StartAngle) {
		return usagef("-start-angle must be finite, got %v", o.StartAngle)
	}
	if !o.Ortho && (!finite(o.FOV) || o.FOV < 10 || o.FOV > 120) {
		return usagef("-fov must be between 10 and 120 degrees, got %v", o.FOV)
	}
	if o.SS < 1 || o.SS > rendercore.MaxSS {
		return usagef("-ss must be between 1 and %d, got %d", rendercore.MaxSS, o.SS)
	}
	if o.MSAA != 1 && o.MSAA != 4 {
		return usagef("-msaa must be 1 or 4, got %d", o.MSAA)
	}
	if o.Workers < 0 {
		return usagef("-workers must be 0 (automatic) or more, got %d", o.Workers)
	}
	if o.Margin < 0 || 2*o.Margin >= min(o.W, o.H) {
		return usagef("-margin must be at least 0 and leave room in the %dx%d cell, got %d", o.W, o.H, o.Margin)
	}
	if !finite(o.PPM) || o.PPM < 0 {
		return usagef("-ppm must be a positive number of pixels per metre, got %v", o.PPM)
	}
	if (o.PPM > 0 || o.SharedScale) && !o.Fit {
		return usagef("-ppm sets the scale of -fit framing, which needs -ortho and -fit")
	}
	if o.PixelArt != nil {
		if err := o.PixelArt.validate(); err != nil {
			return err
		}
		if o.SS != 1 {
			return usagef("-ss cannot be combined with -pixel-art: -oversample sets its internal size")
		}
	}
	if _, err := rendercore.ParseShading(o.Shading); err != nil {
		return usagef("-shading: %v", err)
	}
	for _, list := range []struct {
		flag string
		ids  []string
	}{{"-points", o.Points}, {"-hitboxes", o.Hitboxes}} {
		seen := map[string]bool{}
		for _, id := range list.ids {
			if id == "" || seen[id] {
				return usagef("%s: %q is empty or listed twice", list.flag, id)
			}
			seen[id] = true
		}
	}
	if o.Motion && len(o.Clips) == 0 {
		return usagef("-motion-vectors needs -anim or -clip: a static sprite does not move")
	}
	if !finite(o.MotionRange) || o.MotionRange < 0 {
		return usagef("-motion-range must be auto or a positive fraction of the cell, got %v", o.MotionRange)
	}
	if o.Load == nil {
		return errors.New("spritesheet: no Loader")
	}
	return nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// world is one loaded copy of a scene with the clips bound to it.
type world struct {
	sc    *sceneclothedit1.Scene
	clips []*animimport.Clip
	// travel is how far each clip carries its figure from its first pose to its last, which the camera goes along with; see clipTravel.
	travel []math3d.Vec3
	// cur is the clip posed last, -1 when the scene is at rest.
	cur int
}

// pose sets the scene to frame n of clip ci, first putting back the pose of another clip posed before, so every pose depends only on its clip and frame; ci -1 is the rest pose.
func (w *world) pose(ci, n int) {
	if w.cur >= 0 && w.cur != ci {
		w.clips[w.cur].Reset()
	}
	w.cur = ci
	if ci >= 0 {
		w.clips[ci].Pose(w.clips[ci].Time(n))
	}
}

// along returns how far the camera has gone with the figure of clip ci at its frame n.
func (w *world) along(ci, n int) math3d.Vec3 {
	if ci < 0 || w.clips[ci].Length() <= 0 {
		return math3d.Vec3{}
	}
	return w.travel[ci].Scale(float32(float64(w.clips[ci].Time(n)) / float64(w.clips[ci].Length())))
}

func (w *world) particles() []*particles.Emitter3D {
	if w.cur < 0 {
		return nil
	}
	return w.clips[w.cur].ActiveParticles3D()
}

// load loads the scene at path and binds the clips to it. It returns the diagnostics, with a nil world when one is an error or nothing was built.
func (o *Options) load(path string) (*world, []diag.Diagnostic, error) {
	sc, ds, err := o.Load(path)
	if err != nil {
		return nil, ds, err
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return nil, ds, nil
	}
	if o.Studio {
		scenecore8.ApplyStudioLighting(sc.Built)
	}
	w := &world{sc: sc, cur: -1}
	for _, c := range o.Clips {
		opts := animimport.Options{FPS: o.FPS, Loop: c.Loop, Aspect: float32(o.W) / float32(o.H)}
		var clip *animimport.Clip
		var ads []diag.Diagnostic
		if c.Load != nil {
			clip, ads, err = c.Load(sc, opts)
		} else {
			clip, ads, err = animimport.Load(c.File, sc, opts)
		}
		if err != nil {
			return nil, ds, err
		}
		ds = append(ds, ads...)
		if clip == nil || diag.HasErrors(ads) {
			diag.Sort(ds)
			return nil, ds, nil
		}
		if clip.Frames < 1 {
			return nil, ds, usagef("%s is %v long, less than one frame at -fps %d", c.File, clip.Length(), o.FPS)
		}
		var travel math3d.Vec3
		if c.Loop && c.Load != nil {
			travel = clipTravel(sc.Built, clip)
		}
		w.clips, w.travel = append(w.clips, clip), append(w.travel, travel)
	}
	diag.Sort(ds)
	return w, ds, nil
}

// plan is how one subject is framed.
type plan struct {
	subj         Subject
	target       string
	isolate      []string
	anchor       math3d.Vec3
	sphereCenter math3d.Vec3
	sphereRadius float32
	cams         []*scene3d.Camera
	ext          extents
	place        fitPlace
	placed       bool
	frames       []int // indices into the atlas's frames
}

// mirrorOf returns, for each direction, the direction whose mirror image it is when -mirror renders only the other side: itself for a rendered direction. The mirror is taken about the front (azimuth 0, +Z), so a subject must be symmetric left to right.
func mirrorOf(azimuths []float64) ([]int, error) {
	src := make([]int, len(azimuths))
	for d, az := range azimuths {
		src[d] = d
		if az <= 180+1e-9 {
			continue
		}
		want := 360 - az
		found := -1
		for e, other := range azimuths {
			if math.Abs(other-want) < 1e-6 {
				found = e
			}
		}
		if found < 0 {
			return nil, usagef("-mirror needs every direction's mirror image about the front among the directions: none is at %v degrees; use a -start-angle that is a multiple of half the step between directions", round4(want))
		}
		src[d] = found
	}
	return src, nil
}

// Bake renders the sheet o describes.
func Bake(o Options) (*Result, error) {
	if err := o.validate(); err != nil {
		return nil, err
	}
	res := &Result{}
	subjectsMode := o.Subjects[0].ID != ""

	// One loaded copy of the scene the current subject is in, kept while the next subjects share it.
	var cur *world
	curPath := ""
	use := func(path string) (*world, bool, error) {
		if cur != nil && curPath == path {
			return cur, true, nil
		}
		w, ds, err := o.load(path)
		res.Diagnostics = append(res.Diagnostics, ds...)
		if err != nil || w == nil {
			return nil, false, err
		}
		cur, curPath = w, path
		return w, true, nil
	}

	impostorMode := o.ImpostorMode
	if impostorMode == "" {
		impostorMode = ImpostorModeHemi
	}
	var octDirs []math3d.Vec3
	var azimuths []float64
	var mirror []int
	if o.Impostor > 0 {
		octDirs = OctahedralGridDirections(o.Impostor, impostorMode)
	} else {
		azimuths = make([]float64, o.Dirs)
		step := 360.0 / float64(o.Dirs)
		for d := range azimuths {
			az := math.Mod(o.StartAngle+float64(d)*step, 360)
			if az < 0 {
				az += 360
			}
			azimuths[d] = az
		}
		mirror = make([]int, o.Dirs)
		for d := range mirror {
			mirror[d] = d
		}
		if o.Mirror {
			var err error
			if mirror, err = mirrorOf(azimuths); err != nil {
				return nil, err
			}
		}
	}

	// Each subject is framed over every frame of every clip, so it neither rescales nor jitters from one to the next.
	type pose struct{ clip, n int }
	var poses []pose
	plans := make([]*plan, len(o.Subjects))
	aspect := float32(o.W) / float32(o.H)
	for si, s := range o.Subjects {
		w, ok, err := use(s.Scene)
		if err != nil || !ok {
			return res, err
		}
		if poses == nil {
			poses = []pose{{-1, 0}}
			if len(w.clips) > 0 {
				poses = nil
				for ci, c := range w.clips {
					for n := 1; n <= c.Frames; n++ {
						poses = append(poses, pose{ci, n})
					}
				}
			}
		}
		p := &plan{subj: s, target: o.Target, isolate: o.Isolate}
		if s.Object != "" {
			p.target, p.isolate = s.Object, []string{s.Object}
		}
		restore, err := scenecore6.ApplyVisibility(w.sc.Built, p.isolate, o.Hide)
		if err != nil {
			return res, usagef("%v", err)
		}
		var bounds math3d.AABB
		have := false
		for _, ps := range poses {
			w.pose(ps.clip, ps.n)
			fb, ok, err := scenecore8.TargetBounds(w.sc.Built, p.target)
			at := w.along(ps.clip, ps.n)
			fb.Min, fb.Max = fb.Min.Sub(at), fb.Max.Sub(at)
			if err != nil {
				restore()
				return res, usagef("-target: %v", err)
			}
			if ok {
				if !have {
					bounds, have = fb, true
				} else {
					bounds = bounds.Union(fb)
				}
			}
		}
		if !have {
			restore()
			w.pose(-1, 0)
			if !subjectsMode {
				res.Empty = true
				return res, nil
			}
			return res, usagef("-subjects: %q has nothing visible to bake", s.ID)
		}
		// The ground anchor, centre X/Z and bottom Y, is each frame's pivot.
		p.anchor = math3d.Vec3{X: (bounds.Min.X + bounds.Max.X) * 0.5, Y: bounds.Min.Y, Z: (bounds.Min.Z + bounds.Max.Z) * 0.5}
		if o.Impostor > 0 {
			p.sphereCenter, p.sphereRadius, err = boundingSphere(w.sc.Built, p.target, bounds)
			if err != nil {
				restore()
				return res, usagef("-target: %v", err)
			}
			p.cams = make([]*scene3d.Camera, len(octDirs))
			for d, dir := range octDirs {
				p.cams[d] = ImpostorCamera(p.sphereCenter, p.sphereRadius, dir, aspect)
			}
		} else {
			p.sphereCenter = bounds.Center()
			p.sphereRadius = bounds.Size().Len() * 0.5
			p.cams = make([]*scene3d.Camera, o.Dirs)
			for d, az := range azimuths {
				if o.Ortho {
					p.cams[d] = scenecore6.OrbitOrthoCamera(bounds, float32(az), float32(o.Elevation), aspect)
				} else {
					p.cams[d] = scenecore7.OrbitCamera(bounds, float32(az), float32(o.Elevation), 0, float32(o.FOV), aspect)
				}
			}
			if o.Fit {
				for _, ps := range poses {
					w.pose(ps.clip, ps.n)
					if err := p.ext.measure(w.sc.Built, p.target, moved(p.cams, w.along(ps.clip, ps.n)), p.anchor.Add(w.along(ps.clip, ps.n))); err != nil {
						restore()
						return res, usagef("-target: %v", err)
					}
				}
			}
		}
		w.pose(-1, 0)
		restore()
		plans[si] = p
	}

	// Scale: each subject's own, the largest every subject fits at, or -ppm. A subject with no extent on screen keeps the bounding-sphere framing.
	var shared float64
	if o.Fit && o.Impostor == 0 {
		switch {
		case o.PPM > 0:
			shared = o.PPM
		case o.SharedScale:
			shared = math.Inf(1)
			for _, p := range plans {
				if s, ok := p.ext.scale(o.W, o.H, o.Margin); ok {
					shared = min(shared, s)
				}
			}
		}
		if math.IsInf(shared, 0) {
			shared = 0
		}
		most := math.Inf(1)
		for _, p := range plans {
			if shared == 0 {
				p.place, p.placed = p.ext.fit(o.W, o.H, o.Margin)
				continue
			}
			if _, ok := p.ext.scale(o.W, o.H, o.Margin); !ok {
				continue
			}
			var m float64
			p.place, m = p.ext.place(shared, o.W, o.H, o.Margin)
			p.placed = true
			most = min(most, m)
		}
		if shared > 0 && most < shared {
			if o.PPM > 0 && most < o.PPM*(1-1e-9) {
				best := math.Inf(1)
				for _, p := range plans {
					if f, ok := p.ext.fit(o.W, o.H, o.Margin); ok {
						best = min(best, f.pxPerMetre)
					}
				}
				return res, usagef("-ppm %v draws a subject past the -margin of its cell; every subject fits at -ppm %.4g or less", o.PPM, math.Floor(best*1e4)/1e4)
			}
			shared = min(shared, most)
			for _, p := range plans {
				p.place.pxPerMetre = shared
			}
		}
		for _, p := range plans {
			if p.placed {
				for d := range p.cams {
					p.cams[d] = p.place.camera(p.cams[d], p.anchor, o.W, o.H)
				}
			}
		}
	}

	// The frames, subject by subject, clip by clip, direction by direction; mirrored directions point at the frames they mirror.
	at := &Atlas{
		Version:    1,
		Image:      o.Image,
		CellWidth:  o.W,
		CellHeight: o.H,
		Directions: o.Dirs,
		Ortho:      o.Ortho,
		Elevation:  o.Elevation,
		Trimmed:    o.Trim,
		PowerOfTwo: o.POT,
		Mirror:     o.Mirror,
		Points:     o.Points,
		Hitboxes:   o.Hitboxes,
	}
	at.FramesPerDir = 1
	if o.Impostor > 0 {
		p := plans[0]
		at.Directions = len(octDirs)
		dirList := make([][3]float64, len(octDirs))
		for i, d := range octDirs {
			dirList[i] = [3]float64{round6(float64(d.X)), round6(float64(d.Y)), round6(float64(d.Z))}
		}
		at.Impostor = &ImpostorInfo{
			Grid:           o.Impostor,
			Mode:           impostorMode,
			BoundingRadius: round6(float64(p.sphereRadius)),
			Center: [3]float64{
				round6(float64(p.sphereCenter.X)),
				round6(float64(p.sphereCenter.Y)),
				round6(float64(p.sphereCenter.Z)),
			},
			Directions: dirList,
		}
		for row := range o.Impostor {
			for col := range o.Impostor {
				idx := row*o.Impostor + col
				name := fmt.Sprintf("oct_%02d_%02d", row, col)
				f := Frame{
					Name:      name,
					Subject:   p.subj.ID,
					Direction: name,
					DirIndex:  idx,
					Frame:     1,
					W:         o.W,
					H:         o.H,
					PivotX:    0.5,
					PivotY:    0.5,
					source:    -1,
				}
				p.frames = append(p.frames, len(at.Frames))
				at.Frames = append(at.Frames, f)
			}
		}
	} else {
		if len(o.Clips) > 0 {
			at.FPS, at.Loop = o.FPS, true
			for ci, c := range o.Clips {
				frames := cur.clips[ci].Frames
				at.Clips = append(at.Clips, ClipInfo{Name: c.Name, Frames: frames, Loop: c.Loop})
				at.FramesPerDir = max(at.FramesPerDir, frames)
				at.Loop = at.Loop && c.Loop
			}
			if len(o.Clips) == 1 && o.Clips[0].Name == "" {
				at.Clips = nil
			}
		}
		if o.Fit {
			at.Fit = &FitInfo{Margin: o.Margin}
			if shared > 0 {
				at.Fit.PixelsPerMetre = round4(shared)
			} else if len(plans) == 1 && plans[0].placed {
				at.Fit.PixelsPerMetre = round4(float64(float32(plans[0].place.pxPerMetre)))
			}
		}
		type clipRun struct {
			name   string
			frames int
			loop   bool
		}
		runs := []clipRun{{frames: 1}}
		if len(o.Clips) > 0 {
			runs = runs[:0]
			for ci, c := range o.Clips {
				runs = append(runs, clipRun{c.Name, cur.clips[ci].Frames, c.Loop})
			}
		}
		for _, p := range plans {
			if subjectsMode {
				info := SubjectInfo{ID: p.subj.ID}
				if p.placed {
					info.PixelsPerMetre = round4(float64(float32(p.place.pxPerMetre)))
				}
				at.Subjects = append(at.Subjects, info)
			}
			for _, run := range runs {
				first := len(at.Frames)
				for d := range o.Dirs {
					dir := DirectionName(d, o.Dirs)
					if subjectsMode && o.Dirs == 1 {
						dir = ""
					}
					px, py := projectAnchorPivot(p.cams[d], p.anchor, o.W, o.H)
					for n := 1; n <= run.frames; n++ {
						num := n
						if subjectsMode && len(o.Clips) == 0 {
							num = 0
						}
						f := Frame{
							Name:      frameName(num, p.subj.ID, run.name, dir),
							Subject:   p.subj.ID,
							Clip:      run.name,
							Direction: DirectionName(d, o.Dirs),
							DirIndex:  d,
							AngleDeg:  round4(float64(float32(azimuths[d]))),
							Frame:     n,
							W:         o.W,
							H:         o.H,
							PivotX:    px,
							PivotY:    py,
							source:    -1,
							loop:      run.loop,
						}
						if len(o.Clips) > 0 {
							f.tag = frameName(0, p.subj.ID, run.name, dir)
						}
						if m := mirror[d]; m != d {
							f.FlipX = true
							f.source = first + m*run.frames + n - 1
						}
						p.frames = append(p.frames, len(at.Frames))
						at.Frames = append(at.Frames, f)
					}
				}
				for i := first; i < len(at.Frames); i++ {
					if f := &at.Frames[i]; f.FlipX {
						src := at.Frames[f.source]
						f.PivotX, f.PivotY, f.Source = src.PivotX, src.PivotY, src.Name
					}
				}
			}
		}
	}

	// Rendered frames fill the grid's cells in order, row by row.
	rendered := 0
	for _, f := range at.Frames {
		if f.Rendered() {
			rendered++
		}
	}
	cols := at.FramesPerDir
	if o.Impostor > 0 {
		cols = o.Impostor
	} else if subjectsMode && len(o.Clips) == 0 {
		cols = int(math.Ceil(math.Sqrt(float64(rendered))))
	}
	cols = max(1, min(cols, rendered))
	k := 0
	for i := range at.Frames {
		if f := &at.Frames[i]; f.Rendered() {
			f.X, f.Y = k%cols*o.W, k/cols*o.H
			k++
		}
	}
	grid := image.NewRGBA(image.Rect(0, 0, cols*o.W, (rendered+cols-1)/cols*o.H))
	var normalGrid, depthGrid, emissionGrid, maskGrid, motionGrid *image.RGBA
	var motion *motionCells
	if o.Motion {
		motion = &motionCells{}
		if o.Image != "" {
			at.MotionAtlas = MotionAtlasPath(o.Image)
		} else {
			at.MotionAtlas = "motion.png"
		}
	}
	if o.NormalMap {
		normalGrid = image.NewRGBA(grid.Rect)
		if o.Image != "" {
			at.NormalAtlas = NormalAtlasPath(o.Image)
		} else {
			at.NormalAtlas = "normal.png"
		}
	}
	if o.DepthMap {
		depthGrid = image.NewRGBA(grid.Rect)
		if o.Image != "" {
			at.DepthAtlas = DepthAtlasPath(o.Image)
		} else {
			at.DepthAtlas = "depth.png"
		}
	}
	if o.EmissionMap {
		emissionGrid = image.NewRGBA(grid.Rect)
		if o.Image != "" {
			at.EmissionAtlas = EmissionAtlasPath(o.Image)
		} else {
			at.EmissionAtlas = "emission.png"
		}
	}
	if o.MaskMap {
		maskGrid = image.NewRGBA(grid.Rect)
		if o.Image != "" {
			at.MaskAtlas = MaskAtlasPath(o.Image)
		} else {
			at.MaskAtlas = "mask.png"
		}
		channels := MaskChannels
		at.MaskChannels = &channels
	}

	scale := 1
	if o.PixelArt != nil {
		scale = o.PixelArt.Oversample
	}
	rOpts := rendercore.Options{W: o.W * scale, H: o.H * scale, SS: o.SS, MSAA: o.MSAA, Transparent: o.Transparent, Shading: o.Shading, Device: o.Device}
	deviceSet := false
	var pool []*world // the scene's copies: cur and its replicas
	for _, p := range plans {
		w, ok, err := use(p.subj.Scene)
		if err != nil || !ok {
			return res, err
		}
		if len(pool) == 0 || pool[0] != w {
			pool = []*world{w}
		}
		restore, err := scenecore6.ApplyVisibility(w.sc.Built, p.isolate, o.Hide)
		if err != nil {
			return res, usagef("%v", err)
		}
		err = o.annotate(w, p, at)
		w.pose(-1, 0)
		if err != nil {
			restore()
			return res, err
		}
		var cells []int
		for _, i := range p.frames {
			if at.Frames[i].Rendered() {
				cells = append(cells, i)
			}
		}
		err = o.renderCells(p, cells, &pool, &rOpts, &deviceSet, res, at, grid, companionGrids{normalGrid, depthGrid, emissionGrid, maskGrid}, motion, scale)
		restore()
		if err != nil {
			return res, err
		}
	}
	for i := range at.Frames {
		if f := &at.Frames[i]; !f.Rendered() {
			src := at.Frames[f.source]
			f.Points, f.Boxes = src.Points, src.Boxes
		}
	}
	if o.PixelArt != nil {
		at.PixelArt = o.PixelArt.apply(grid, o.W, o.H)
	}
	at.Renderer = Renderer{Device: res.Device.Device, DeviceBackend: res.Device.Backend, DeviceAdapter: res.Device.Adapter, GOARCH: runtime.GOARCH}
	if motion != nil {
		at.MotionRange = o.MotionRange
		if at.MotionRange == 0 {
			at.MotionRange = motionvec.AutoRange(motion.most)
		}
		motionGrid = motion.draw(grid.Rect, at.MotionRange)
	}
	var packed []*image.RGBA
	res.Sheet, packed = layoutSheets(grid, at, o.Trim, o.POT, normalGrid, depthGrid, emissionGrid, maskGrid, motionGrid)
	res.NormalSheet, res.DepthSheet, res.EmissionSheet, res.MaskSheet, res.MotionSheet = packed[0], packed[1], packed[2], packed[3], packed[4]
	res.Atlas = at
	return res, nil
}

// annotate projects the -points and -hitboxes into each rendered frame of p, posing w for each.
func (o *Options) annotate(w *world, p *plan, at *Atlas) error {
	if len(o.Points) == 0 && len(o.Hitboxes) == 0 {
		return nil
	}
	var root *scene3d.Node
	if p.subj.Object != "" {
		root = w.sc.Built.Objects[p.subj.Object]
	}
	type point struct {
		id   string
		node *scene3d.Node
	}
	var points []point
	for _, id := range o.Points {
		n := findNode(w.sc, id)
		if n == nil {
			if len(o.Subjects) == 1 {
				return usagef("-points: %q names no object or bone of %s", id, p.subj.Scene)
			}
			continue
		}
		if root != nil && !descends(n, root) {
			continue
		}
		points = append(points, point{id, n})
	}
	var boxes []string
	for _, id := range o.Hitboxes {
		n := w.sc.Built.Objects[id]
		if n == nil {
			if len(o.Subjects) == 1 {
				return usagef("-hitboxes: %q names no object of %s", id, p.subj.Scene)
			}
			continue
		}
		if root != nil && !descends(n, root) {
			continue
		}
		boxes = append(boxes, id)
	}
	ci := map[string]int{}
	for i, c := range o.Clips {
		ci[c.Name] = i
	}
	for _, i := range p.frames {
		f := &at.Frames[i]
		if !f.Rendered() {
			continue
		}
		if len(o.Clips) > 0 {
			w.pose(ci[f.Clip], f.Frame)
		} else {
			w.pose(-1, 0)
		}
		cam := p.cams[f.DirIndex]
		if len(o.Clips) > 0 {
			cam = moved([]*scene3d.Camera{cam}, w.along(ci[f.Clip], f.Frame))[0]
		}
		for _, pt := range points {
			wm := pt.node.WorldMatrix()
			wp := wm.MulVec4(math3d.Vec4{W: 1})
			if x, y, ok := project(cam, math3d.Vec3{X: wp.X, Y: wp.Y, Z: wp.Z}, o.W, o.H); ok {
				if f.Points == nil {
					f.Points = map[string][2]float64{}
				}
				f.Points[pt.id] = [2]float64{round4(x), round4(y)}
			}
		}
		for _, id := range boxes {
			x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
			if err := scenecore7.VisitPositions(w.sc.Built, id, func(v math3d.Vec3) {
				if x, y, ok := project(cam, v, o.W, o.H); ok {
					x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
				}
			}); err != nil {
				return usagef("-hitboxes: %v", err)
			}
			if x1 >= x0 && y1 >= y0 {
				if f.Boxes == nil {
					f.Boxes = map[string][4]float64{}
				}
				f.Boxes[id] = [4]float64{round4(x0), round4(y0), round4(x1 - x0), round4(y1 - y0)}
			}
		}
	}
	return nil
}

// findNode returns the node id names in sc: a scene object, a node of a model as "<object>/<name>", or a node, such as a bone, that only one model of the scene has a node named id.
func findNode(sc *sceneclothedit1.Scene, id string) *scene3d.Node {
	if n, _, ok := sc.ResolveNode(id); ok {
		return n
	}
	var found *scene3d.Node
	for _, mid := range sortedKeys(sc.Built.Models) {
		m := sc.Built.Models[mid]
		if ni, ok := m.NodeIndex(id); ok && ni < len(m.Nodes) && m.Nodes[ni] != nil {
			if found != nil {
				return nil
			}
			found = m.Nodes[ni]
		}
	}
	return found
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func descends(n, root *scene3d.Node) bool {
	for c := n; c != nil; c = c.Parent() {
		if c == root {
			return true
		}
	}
	return false
}

// project returns the pixel of a w x h cell, from its top left, that cam draws the world point p at.
func project(cam *scene3d.Camera, p math3d.Vec3, w, h int) (float64, float64, bool) {
	return projectVP(cam.ViewProj(), p, w, h)
}

// projectAnchorPivot returns where cam draws anchor in a w x h cell, as fractions of its width and height from its top left.
func projectAnchorPivot(cam *scene3d.Camera, anchor math3d.Vec3, w, h int) (float64, float64) {
	if cam == nil || w <= 0 || h <= 0 {
		return 0.5, 0.5
	}
	cp := cam.ViewProj().MulVec4(anchor.Vec4(1))
	if math.Abs(float64(cp.W)) < 1e-6 {
		return 0.5, 0.5
	}
	u := (float64(cp.X/cp.W) + 1.0) * 0.5
	v := (1.0 - float64(cp.Y/cp.W)) * 0.5
	return round4(float64(float32(u))), round4(float64(float32(v)))
}

// companionGrids are the companion grids renderCells blits each cell's companions into; nil ones are not baked.
type companionGrids struct {
	normal, depth, emission, mask *image.RGBA
}

// renderCells renders the cells of p, which pool's first world holds posed at rest with p's visibility, side by side on that world and replicas of it, and blits them into grid (and any companion grids). The first session fixes the device every later one opens on.
func (o *Options) renderCells(p *plan, cells []int, pool *[]*world, rOpts *rendercore.Options, deviceSet *bool, res *Result, at *Atlas, grid *image.RGBA, comp companionGrids, motion *motionCells, scale int) error {
	if len(cells) == 0 {
		return nil
	}
	type worker struct {
		w    *world
		sess *renderanime.Session
	}
	open := func(w *world) (*renderanime.Session, error) {
		ro := *rOpts
		ro.Particles3D = w.particles
		s, err := renderanime.NewSession(w.sc.Built, ro)
		if err != nil {
			return nil, err
		}
		if *deviceSet {
			if got := s.DeviceInfo(); got.Device != rOpts.Device {
				_ = s.Close()
				return nil, fmt.Errorf("a session opened on the %s, not the %s every cell of the sheet renders on: %s", got.Device, rOpts.Device, got.Fallback)
			}
		}
		return s, nil
	}
	main := (*pool)[0]
	sess, err := open(main)
	if err != nil {
		return err
	}
	if !*deviceSet {
		*deviceSet = true
		res.Device = sess.DeviceInfo()
		rOpts.Device = res.Device.Device
		if o.OnDevice != nil {
			o.OnDevice(res.Device)
		}
	}
	nw := 1
	// On the hardware GPU cells render on one replica unless -workers sets more, as kiln frames' do.
	if parallel.HistoryFree(main.sc.Built) && (o.Workers > 0 || res.Device.Device != rendercore.DeviceGPU) {
		nw = parallel.Workers(o.Workers, len(cells))
	}
	if missing := nw - len(*pool); missing > 0 {
		extra, err := parallel.Replicas[*world](nil, missing+1, func() (*world, error) {
			w, _, err := o.load(p.subj.Scene)
			if err == nil && w == nil {
				err = fmt.Errorf("sprite replica: %s did not load as it did the first time", p.subj.Scene)
			}
			return w, err
		}, func(*world) {})
		if err != nil {
			_ = sess.Close()
			return err
		}
		*pool = append(*pool, extra[1:]...)
	}
	ws := []worker{{main, sess}}
	for _, w := range (*pool)[1:nw] {
		restore, err := scenecore6.ApplyVisibility(w.sc.Built, p.isolate, o.Hide)
		if err == nil {
			defer restore()
			var s *renderanime.Session
			if s, err = open(w); err == nil {
				ws = append(ws, worker{w, s})
				continue
			}
		}
		for _, x := range ws {
			_ = x.sess.Close()
		}
		return err
	}
	defer func() {
		for _, x := range ws {
			_ = x.sess.Close()
			x.w.pose(-1, 0)
		}
	}()
	ci := map[string]int{}
	for i, c := range o.Clips {
		ci[c.Name] = i
	}
	type cell struct {
		img    *image.RGBA
		comp   companionCells
		motion *motionvec.Field
		err    error
	}
	if o.OnCell != nil {
		o.OnCell(0, len(cells))
	}
	var renderErr error
	parallel.Ordered(ws, len(cells), func(x worker, k int) cell {
		f := at.Frames[cells[k]]
		cam := *p.cams[f.DirIndex]
		var snap *renderpasses.VelocitySnapshot
		if o.Motion {
			c := ci[f.Clip]
			to, backward := motionStep(x.w.clips[c], o.Clips[c].Loop, f.Frame)
			x.w.pose(c, to)
			next := cam
			next.Pos = next.Pos.Add(x.w.along(c, to))
			snap = renderpasses.CaptureVelocitySnapshot(x.w.sc.Built, &next, backward)
		}
		middle := p.sphereCenter
		if len(o.Clips) > 0 {
			x.w.pose(ci[f.Clip], f.Frame)
			at := x.w.along(ci[f.Clip], f.Frame)
			cam.Pos, middle = cam.Pos.Add(at), middle.Add(at)
		}
		img, _, err := x.sess.Frame(&cam)
		if err != nil && !errors.Is(err, rendercore.ErrEmptyRender) {
			return cell{err: fmt.Errorf("%s: %w", f.Name, err)}
		}
		if o.PixelArt != nil {
			img = mediacore.Downsample(img, scale, o.PixelArt.Filter == "nearest")
			mediacore.HardAlpha(img, img.Rect)
		}
		cc := renderCompanionCells(x.w.sc.Built, &cam, img, middle, p.sphereRadius, o.W, o.H, o.Transparent, companionWant{normal: o.NormalMap, depth: o.DepthMap, emission: o.EmissionMap, mask: o.MaskMap})
		var mv *motionvec.Field
		if snap != nil {
			mv = motionCell(x.w.sc.Built, &cam, snap, img, o.W, o.H, o.Transparent)
		}
		return cell{img: img, comp: cc, motion: mv}
	}, func(k int, r cell) bool {
		if r.err != nil {
			renderErr = r.err
			return false
		}
		f := at.Frames[cells[k]]
		blit(grid, f.X, f.Y, r.img)
		for _, c := range [...]struct{ grid, cell *image.RGBA }{{comp.normal, r.comp.normal}, {comp.depth, r.comp.depth}, {comp.emission, r.comp.emission}, {comp.mask, r.comp.mask}} {
			if c.grid != nil {
				blit(c.grid, f.X, f.Y, c.cell)
			}
		}
		if motion != nil {
			motion.put(f.X, f.Y, r.motion)
		}
		if o.OnCell != nil {
			o.OnCell(k+1, len(cells))
		}
		return true
	})
	res.Workers = max(res.Workers, nw)
	return renderErr
}

func blit(dst *image.RGBA, dstX, dstY int, src *image.RGBA) {
	if src == nil {
		return
	}
	sb := src.Bounds()
	w, h := sb.Dx(), sb.Dy()
	for y := range h {
		row := src.Pix[y*src.Stride : y*src.Stride+w*4]
		off := dst.PixOffset(dstX, dstY+y)
		copy(dst.Pix[off:off+w*4], row)
	}
}
