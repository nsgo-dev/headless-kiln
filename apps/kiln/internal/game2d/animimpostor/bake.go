// Package animimpostor bakes animated impostors for crowds and distant characters: a skinned model's embedded glTF clips rendered frame by frame from a ring of yaw views or an octahedral view grid into flipbook atlases with normal and depth companions, framed once for every view and frame and pivoted at the feet, with the root's travel taken out and written to the metadata. Write adds the card mesh, an NSGo Game scene that plays the clips and the JSON a game shader reads to pick a view and a frame. kiln animimpostor calls Bake and Write.
package animimpostor

import (
	"errors"
	"fmt"
	"image"
	"math"
	"runtime"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipsel"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
)

// View layouts, root motion modes and loop modes Options accepts.
const (
	LayoutYaw  = "yaw"
	LayoutHemi = "hemi"
	LayoutOcta = "octa"

	RootInPlace = "in-place"
	RootKeep    = "keep"

	LoopAuto = "auto"
	LoopAll  = "all"
	LoopNone = "none"

	MaxYawViews  = 64
	MaxFrames    = 256
	MinAtlasEdge = 16
	MaxAtlasEdge = 16384
	MaxCellEdge  = 2048
)

// UsageError is an option that cannot work, named by its kiln animimpostor flag.
type UsageError struct{ Msg string }

func (e *UsageError) Error() string { return e.Msg }

func usagef(format string, args ...any) error {
	return &UsageError{Msg: fmt.Sprintf(format, args...)}
}

// Options are what Bake bakes, as kiln animimpostor's flags set them.
type Options struct {
	// Clips names the embedded glTF clips to bake, in atlas order; empty bakes every clip.
	Clips []string
	// Layout is LayoutYaw (Views views around +Y at Elevation degrees), LayoutHemi or LayoutOcta (a Views x Views octahedral grid).
	Layout    string
	Views     int
	Elevation float64
	// Frames is each clip's frame count, spread over the clip; FPS, when above 0, samples every clip at that rate instead.
	Frames int
	FPS    float64
	// Loop is LoopAuto (a clip loops when its last pose, root travel aside, matches its first), LoopAll, LoopNone, or "" with LoopClips naming the clips that loop. A looping clip's frames stop one step short of its end, which is its first frame again.
	Loop      string
	LoopClips []string
	// W and H are the cell size in pixels; Margin pixels stay clear around the character in every cell.
	W, H   int
	Margin int
	// MaxAtlas is the largest page edge in pixels; frames that do not fit spill onto more pages.
	MaxAtlas int
	// RootMotion is RootInPlace or RootKeep; RootNode names the root node, empty picking the highest node with a translation channel, root before hips.
	RootMotion string
	RootNode   string
	// Normal and Depth bake the companion atlases.
	Normal, Depth bool
	Shading       string
	SS, MSAA      int
	Device        string
	// OnDevice, when set, is called once with the device the session opened on.
	OnDevice func(rendercore.DeviceInfo)
}

// Result is a baked impostor: its atlas pages and their metadata. Depth's pages hold straight depth as mediatexdelight.ImpostorDepthStraight leaves it, not premultiplied colour.
type Result struct {
	Albedo, Normal, Depth []*image.RGBA
	Meta                  *Metadata
	Device                rendercore.DeviceInfo
}

func (o *Options) validate() error {
	switch o.Layout {
	case LayoutYaw:
		if o.Views < 1 || o.Views > MaxYawViews {
			return usagef("-views must be between 1 and %d yaw views, got %d", MaxYawViews, o.Views)
		}
		if !finite(o.Elevation) || o.Elevation < -85 || o.Elevation > 85 {
			return usagef("-elevation must be between -85 and 85 degrees, got %v", o.Elevation)
		}
	case LayoutHemi, LayoutOcta:
		if o.Views < mediatexdelight.ImpostorMinGrid || o.Views > mediatexdelight.ImpostorMaxGrid {
			return usagef("-views must be between %d and %d for a %s grid of N x N views, got %d", mediatexdelight.ImpostorMinGrid, mediatexdelight.ImpostorMaxGrid, o.Layout, o.Views)
		}
		if o.Elevation != 0 {
			return usagef("-elevation sets the yaw views' height; the %s grid covers every elevation", o.Layout)
		}
	default:
		return usagef("-layout must be yaw, hemi or octa, got %q", o.Layout)
	}
	if o.FPS != 0 && (!finite(o.FPS) || o.FPS <= 0 || o.FPS > 240) {
		return usagef("-fps must be above 0 and at most 240, got %v", o.FPS)
	}
	if o.FPS == 0 && (o.Frames < 1 || o.Frames > MaxFrames) {
		return usagef("-frames must be between 1 and %d, got %d", MaxFrames, o.Frames)
	}
	switch o.Loop {
	case LoopAuto, LoopAll, LoopNone:
		if len(o.LoopClips) > 0 {
			return errors.New("animimpostor: LoopClips needs an empty Loop")
		}
	case "":
		if len(o.LoopClips) == 0 {
			return usagef("-loop must be auto, all, none or clip names")
		}
	default:
		return usagef("-loop must be auto, all, none or clip names, got %q", o.Loop)
	}
	if o.W < 4 || o.H < 4 || o.W > MaxCellEdge || o.H > MaxCellEdge {
		return usagef("-size must be between 4x4 and %dx%d, got %dx%d", MaxCellEdge, MaxCellEdge, o.W, o.H)
	}
	if o.Margin < 0 || 2*o.Margin >= min(o.W, o.H)-1 {
		return usagef("-margin must be at least 0 and leave room in the %dx%d cell, got %d", o.W, o.H, o.Margin)
	}
	if o.MaxAtlas < MinAtlasEdge || o.MaxAtlas > MaxAtlasEdge {
		return usagef("-max-atlas must be between %d and %d, got %d", MinAtlasEdge, MaxAtlasEdge, o.MaxAtlas)
	}
	if o.RootMotion != RootInPlace && o.RootMotion != RootKeep {
		return usagef("-root-motion must be in-place or keep, got %q", o.RootMotion)
	}
	if _, err := rendercore.ParseShading(o.Shading); err != nil {
		return usagef("-shading: %v", err)
	}
	if o.SS < 1 || o.SS > rendercore.MaxSS {
		return usagef("-ss must be between 1 and %d, got %d", rendercore.MaxSS, o.SS)
	}
	if o.MSAA != 1 && o.MSAA != 4 {
		return usagef("-msaa must be 1 or 4, got %d", o.MSAA)
	}
	return nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// sample is one baked frame: clip ci posed at t, drawn with the camera moved by shift so the root stays put.
type sample struct {
	ci, n int
	t     float64
	shift math3d.Vec3
}

// view is one camera direction and its basis.
type view struct {
	meta      View
	dir       math3d.Vec3
	right, up math3d.Vec3
}

// Bake renders the impostor o describes of b, whose drawables it poses with b's embedded glTF clips and puts back at rest.
func Bake(b *scenemodel.Built, o Options) (*Result, error) {
	if err := o.validate(); err != nil {
		return nil, err
	}
	available := sceneclothproxy.ClipNames(b)
	if len(available) == 0 {
		return nil, usagef("the model has no embedded glTF clips to bake")
	}
	byName := func(selectors []string) []string {
		names := slices.Clone(selectors)
		for i, s := range names {
			if j := animclipsel.Find(available, s); j >= 0 {
				names[i] = available[j]
			}
		}
		return names
	}
	names := byName(o.Clips)
	if len(names) == 0 {
		names = available
	}
	o.LoopClips = byName(o.LoopClips)
	seen := map[string]bool{}
	for _, n := range names {
		if seen[n] {
			return nil, usagef("-clips names %q twice", n)
		}
		seen[n] = true
		if !slices.Contains(available, n) {
			return nil, usagef("-clips: the model has no clip %q (it has %s)", n, strings.Join(available, ", "))
		}
	}
	for _, n := range o.LoopClips {
		if !seen[n] {
			return nil, usagef("-loop: %q is not a baked clip", n)
		}
	}
	posers := make([]*sceneclothproxy.ClipPoser, len(names))
	for i, n := range names {
		p, err := sceneclothproxy.NewClipPoser(b, n)
		if err != nil {
			return nil, err
		}
		posers[i] = p
	}
	rest := func() { posers[0].Restore() }
	defer rest()

	// The root: the named node, else the first clip's root-motion node.
	var root *scene3d.Node
	rootName := ""
	for _, p := range posers {
		m := p.Model()
		idx, err := animslice.RootMotionNode(m.Doc, *p.Animation(), o.RootNode)
		if err != nil {
			if o.RootNode != "" {
				return nil, usagef("-root-node: %v", err)
			}
			continue
		}
		if idx < len(m.Nodes) && m.Nodes[idx] != nil {
			root, rootName = m.Nodes[idx], m.Doc.Nodes[idx].Name
			break
		}
	}
	rootAt := func() math3d.Vec3 {
		if root == nil {
			return math3d.Vec3{}
		}
		return root.WorldMatrix().TransformPoint(math3d.Vec3{})
	}
	rest()
	restRoot := rootAt()
	travel := func(r math3d.Vec3) math3d.Vec3 { return math3d.Vec3{X: r.X - restRoot.X, Z: r.Z - restRoot.Z} }
	shiftOf := func(r math3d.Vec3) math3d.Vec3 {
		if o.RootMotion != RootInPlace {
			return math3d.Vec3{}
		}
		return travel(r)
	}
	positions := func(shift math3d.Vec3) []math3d.Vec3 {
		var ps []math3d.Vec3
		_ = scenecore7.VisitPositions(b, "", func(p math3d.Vec3) { ps = append(ps, p.Sub(shift)) })
		return ps
	}

	// Each clip's frames and root travel.
	meta := &Metadata{Version: 1, Layout: o.Layout, Elevation: o.Elevation}
	meta.Root = RootMotion{Mode: o.RootMotion, Node: rootName}
	var samples []sample
	for ci, p := range posers {
		p.Pose(0)
		start := rootAt()
		startTravel := travel(start)
		p.Pose(p.Duration)
		end := rootAt()
		loop := o.Loop == LoopAll || slices.Contains(o.LoopClips, names[ci])
		if o.Loop == LoopAuto && p.Duration > 0 {
			endPos := positions(travel(end))
			p.Pose(0)
			loop = poseLoops(positions(startTravel), endPos)
		}
		times, fps := sampleTimes(p.Duration, o.Frames, o.FPS, loop)
		c := Clip{
			Name:        names[ci],
			FirstFrame:  len(samples),
			Frames:      len(times),
			FPS:         round6(fps),
			Duration:    round6(p.Duration),
			Loop:        loop,
			CycleMotion: [2]float64{round6(float64(end.X - start.X)), round6(float64(end.Z - start.Z))},
		}
		if p.Duration > 0 {
			c.Speed = round6(math.Hypot(float64(end.X-start.X), float64(end.Z-start.Z)) / p.Duration)
		}
		for n, t := range times {
			p.Pose(t)
			r := rootAt()
			c.RootMotion = append(c.RootMotion, [2]float64{round6(float64(r.X - start.X)), round6(float64(r.Z - start.Z))})
			samples = append(samples, sample{ci: ci, n: n, t: t, shift: shiftOf(r)})
		}
		meta.Clips = append(meta.Clips, c)
	}
	if len(samples) > MaxFrames*4 {
		return nil, usagef("%d frames over every clip is more than %d; lower -frames or -fps or bake fewer -clips", len(samples), MaxFrames*4)
	}

	views, err := makeViews(o)
	if err != nil {
		return nil, err
	}

	// One framing for every view and frame: the extent of every posed vertex along each view's axes, relative to the pivot.
	minR := make([]float64, len(views))
	maxR := make([]float64, len(views))
	minU := make([]float64, len(views))
	maxU := make([]float64, len(views))
	for i := range views {
		minR[i], minU[i] = math.Inf(1), math.Inf(1)
		maxR[i], maxU[i] = math.Inf(-1), math.Inf(-1)
	}
	var box math3d.AABB
	have := false
	for _, s := range samples {
		posers[s.ci].Pose(s.t)
		for _, p := range positions(s.shift) {
			if !have {
				box, have = math3d.AABB{Min: p, Max: p}, true
			} else {
				box = box.ExpandPoint(p)
			}
			for i, v := range views {
				r, u := float64(p.Dot(v.right)), float64(p.Dot(v.up))
				minR[i], maxR[i] = min(minR[i], r), max(maxR[i], r)
				minU[i], maxU[i] = min(minU[i], u), max(maxU[i], u)
			}
		}
	}
	if !have {
		return nil, usagef("the model draws nothing to bake")
	}
	anchor := math3d.Vec3{X: restRoot.X, Y: box.Min.Y, Z: restRoot.Z}
	if root == nil {
		c := box.Center()
		anchor.X, anchor.Z = c.X, c.Z
	}
	halfW, lo, hi := 0.0, math.Inf(1), math.Inf(-1)
	for i, v := range views {
		ar, au := float64(anchor.Dot(v.right)), float64(anchor.Dot(v.up))
		halfW = max(halfW, ar-minR[i], maxR[i]-ar)
		lo, hi = min(lo, minU[i]-au), max(hi, maxU[i]-au)
	}
	halfW = max(halfW, 1e-4)
	if hi-lo < 1e-4 {
		hi = lo + 1e-4
	}
	ppm := min(float64(o.W-2*o.Margin)/(2*halfW), float64(o.H-2*o.Margin)/(hi-lo))
	worldW, worldH := float64(o.W)/ppm, float64(o.H)/ppm
	pivotV := (float64(o.H-o.Margin) + lo*ppm) / float64(o.H)
	center := box.Center()
	radius := box.Size().Len() * 0.5

	pages, err := layoutPages(len(samples), len(views), o)
	if err != nil {
		return nil, err
	}
	meta.Atlas = pages.meta
	meta.Cell = Cell{
		Width:          o.W,
		Height:         o.H,
		WorldWidth:     round6(worldW),
		WorldHeight:    round6(worldH),
		PixelsPerMetre: round6(ppm),
		Margin:         o.Margin,
		Pivot:          [2]float64{0.5, round6(pivotV)},
		UVScale:        [2]float64{round6(float64(o.W) / float64(pages.meta.Width)), round6(float64(o.H) / float64(pages.meta.Height))},
	}
	if o.Layout != LayoutYaw {
		meta.Grid = o.Views
	}
	meta.Pivot = Pivot{World: round6v(anchor.X, anchor.Y, anchor.Z)}
	meta.Bounds = Bounds{Center: round6v(center.X, center.Y, center.Z), Radius: round6(float64(radius))}
	for i := range views {
		v := &views[i]
		v.meta.UVOffset = [2]float64{round6(float64(v.meta.Col*o.W) / float64(pages.meta.Width)), round6(float64(v.meta.Row*o.H) / float64(pages.meta.Height))}
		meta.Views = append(meta.Views, v.meta)
	}
	for g, s := range samples {
		page, x, y := pages.block(g)
		meta.Frames = append(meta.Frames, Frame{
			Index:    g,
			Clip:     names[s.ci],
			Frame:    s.n,
			Time:     round6(s.t),
			Page:     page,
			UVOffset: [2]float64{round6(float64(x) / float64(pages.meta.Width)), round6(float64(y) / float64(pages.meta.Height))},
		})
	}

	// Each view's camera, looking at the point that puts the pivot at the cell's pivot.
	aspect := float32(o.W) / float32(o.H)
	dist := radius*2.5 + 1
	cams := make([]*scene3d.Camera, len(views))
	for i, v := range views {
		target := anchor.Add(v.up.Scale(float32((pivotV - 0.5) * worldH)))
		cam := scene3d.NewOrthographicCamera(target.Add(v.dir.Scale(dist)), float32(worldH), aspect, 0.05, dist+4*radius+float32(worldH)+1)
		cam.LookAt(target, v.up)
		cams[i] = cam
	}

	sess, err := renderanime.NewSession(b, rendercore.Options{W: o.W, H: o.H, SS: o.SS, MSAA: o.MSAA, FXAA: rendercore.FXAAOff, Transparent: true, Shading: o.Shading, Device: o.Device})
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	res := &Result{Meta: meta, Device: sess.DeviceInfo()}
	if o.OnDevice != nil {
		o.OnDevice(res.Device)
	}
	perPage := pages.meta.ViewCols * pages.meta.BlockCols * pages.meta.ViewRows * pages.meta.BlockRows
	alloc := func() [][]*image.RGBA {
		out := make([][]*image.RGBA, pages.meta.Pages)
		for p := range out {
			out[p] = make([]*image.RGBA, perPage)
		}
		return out
	}
	albedo, normal, depth := alloc(), alloc(), alloc()
	cols := pages.meta.ViewCols * pages.meta.BlockCols
	for g, s := range samples {
		posers[s.ci].Pose(s.t)
		page, bx, by := pages.block(g)
		for vi, v := range views {
			cam := *cams[vi]
			cam.Pos = cam.Pos.Add(s.shift)
			img, _, err := sess.Frame(&cam)
			if err != nil && !errors.Is(err, rendercore.ErrEmptyRender) {
				return nil, fmt.Errorf("clip %s frame %d view %d: %w", names[s.ci], s.n, vi, err)
			}
			if img == nil {
				img = image.NewRGBA(image.Rect(0, 0, o.W, o.H))
			}
			k := (by/o.H+v.meta.Row)*cols + bx/o.W + v.meta.Col
			albedo[page][k] = img
			if o.Normal || o.Depth {
				n, d := spritesheet.CompanionCell(b, &cam, img, center.Add(s.shift), radius, o.W, o.H, true, o.Normal, o.Depth)
				if d != nil {
					mediatexdelight.ImpostorDepthStraight(d)
				}
				normal[page][k], depth[page][k] = n, d
			}
		}
	}
	pack := func(cells [][]*image.RGBA) ([]*image.RGBA, error) {
		var out []*image.RGBA
		for _, page := range cells {
			for k := range page {
				if page[k] == nil {
					page[k] = image.NewRGBA(image.Rect(0, 0, o.W, o.H))
				}
			}
			img, err := mediatexdelight.PackAtlasGrid(page, cols, pages.meta.ViewRows*pages.meta.BlockRows)
			if err != nil {
				return nil, err
			}
			out = append(out, img)
		}
		return out, nil
	}
	if res.Albedo, err = pack(albedo); err != nil {
		return nil, err
	}
	if o.Normal {
		if res.Normal, err = pack(normal); err != nil {
			return nil, err
		}
	}
	if o.Depth {
		if res.Depth, err = pack(depth); err != nil {
			return nil, err
		}
	}
	meta.Renderer = Renderer{Device: res.Device.Device, DeviceBackend: res.Device.Backend, DeviceAdapter: res.Device.Adapter, GOARCH: runtime.GOARCH}
	meta.PixelSHA256 = renderanime.PixelHash(res.Albedo[0])
	return res, nil
}

// poseLoops reports whether two poses of the same vertices match within half a percent of the pose's size.
func poseLoops(a, b []math3d.Vec3) bool {
	if len(a) != len(b) || len(a) == 0 {
		return false
	}
	box := math3d.AABB{Min: a[0], Max: a[0]}
	for _, p := range a {
		box = box.ExpandPoint(p)
	}
	tol := box.Size().Len() * 0.005
	for i := range a {
		if a[i].Sub(b[i]).Len() > tol {
			return false
		}
	}
	return true
}

// sampleTimes returns a clip's frame times and their rate: frames spread over the clip, ending a step before its end when it loops, or every 1/fps seconds when fps is set.
func sampleTimes(duration float64, frames int, fps float64, loop bool) ([]float64, float64) {
	if duration <= 0 {
		return []float64{0}, 0
	}
	if fps > 0 {
		n := scenecore2.FramesWithin(duration, fps) + 1
		if loop {
			n = max(1, int(math.Round(duration*fps)))
		}
		n = min(n, MaxFrames)
		times := make([]float64, n)
		for i := range times {
			times[i] = min(float64(i)/fps, duration)
		}
		return times, fps
	}
	times := make([]float64, frames)
	step := duration / float64(frames)
	if !loop && frames > 1 {
		step = duration / float64(frames-1)
	}
	for i := range times {
		times[i] = min(float64(i)*step, duration)
	}
	if frames == 1 {
		return times, 0
	}
	return times, 1 / step
}

// makeViews returns the bake's camera directions: yaw views counter-clockwise from the front, or the octahedral grid row by row.
func makeViews(o Options) ([]view, error) {
	var out []view
	add := func(dir math3d.Vec3, col, row int, m View) {
		basis := spritesheet.ImpostorCamera(math3d.Vec3{}, 1, dir, 1)
		m.Index, m.Col, m.Row = len(out), col, row
		r, u := basis.Right(), basis.Up()
		m.Direction, m.Right, m.Up = round6v(dir.X, dir.Y, dir.Z), round6v(r.X, r.Y, r.Z), round6v(u.X, u.Y, u.Z)
		out = append(out, view{meta: m, dir: dir, right: r, up: u})
	}
	if o.Layout == LayoutYaw {
		el := o.Elevation * math.Pi / 180
		for k := range o.Views {
			az := float64(k) * 360 / float64(o.Views)
			a := az * math.Pi / 180
			dir := math3d.Vec3{X: float32(math.Sin(a) * math.Cos(el)), Y: float32(math.Sin(el)), Z: float32(math.Cos(a) * math.Cos(el))}
			add(dir.Norm(), k, 0, View{Azimuth: round6(az)})
		}
		return out, nil
	}
	cells, err := mediatexdelight.OctahedralGrid(o.Views, o.Layout == LayoutHemi)
	if err != nil {
		return nil, usagef("-views: %v", err)
	}
	for _, c := range cells {
		d := mediatexdelight.OctahedralDecode(c.OctUV[0], c.OctUV[1], o.Layout == LayoutHemi)
		uv := c.OctUV
		add(math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])}.Norm(), c.Col, c.Row, View{OctUV: &uv})
	}
	return out, nil
}

// pageLayout places frame blocks on pages.
type pageLayout struct {
	meta           Atlas
	blockW, blockH int
}

// block returns frame g's page and the pixel of its block's top left.
func (p pageLayout) block(g int) (page, x, y int) {
	per := p.meta.BlockCols * p.meta.BlockRows
	page, k := g/per, g%per
	return page, k % p.meta.BlockCols * p.blockW, k / p.meta.BlockCols * p.blockH
}

// layoutPages packs frames blocks of the views' cells onto pages at most o.MaxAtlas on a side, each as close to square as the frames allow, as few as hold them all.
func layoutPages(frames, nViews int, o Options) (pageLayout, error) {
	vc, vr := nViews, 1
	if o.Layout != LayoutYaw {
		vc, vr = o.Views, o.Views
	}
	bw, bh := vc*o.W, vr*o.H
	maxX, maxY := o.MaxAtlas/bw, o.MaxAtlas/bh
	if maxX < 1 || maxY < 1 {
		return pageLayout{}, usagef("one frame's %d views of %dx%d cells take %dx%d pixels, more than -max-atlas %d; lower -size or -views or raise -max-atlas", nViews, o.W, o.H, bw, bh, o.MaxAtlas)
	}
	f := min(frames, maxX*maxY)
	cols := int(math.Ceil(math.Sqrt(float64(f) * float64(bh) / float64(bw))))
	cols = max(1, min(cols, maxX, f))
	for cols < maxX && (f+cols-1)/cols > maxY {
		cols++
	}
	rows := (f + cols - 1) / cols
	n := (frames + cols*rows - 1) / (cols * rows)
	return pageLayout{
		meta:   Atlas{Width: cols * bw, Height: rows * bh, Pages: n, ViewCols: vc, ViewRows: vr, BlockCols: cols, BlockRows: rows},
		blockW: bw,
		blockH: bh,
	}, nil
}
