package meshcy

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mcdkDefaultStyle  = "hacker"
	mcdkDefaultWidth  = 1.80
	mcdkDefaultDepth  = 0.85
	mcdkDefaultHeight = 0.76
	mcdkDefaultSeed   = int64(1)

	mcdkMinWidth    = 1.0
	mcdkMaxWidth    = 4.0
	mcdkMinDepth    = 0.5
	mcdkMaxDepth    = 2.0
	mcdkMinHeight   = 0.60
	mcdkMaxHeight   = 1.20
	mcdkMaxMonitors = 8
)

var MeshcyberdeskCommand = &clikit.Command{
	Name:    "meshcyberdesk",
	Summary: "Generate procedural cyberpunk hacker desk, security surveillance console, and netrunner holo-workstation GLBs",
	Define:  mcdkDefine,
}

type mcdkOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Monitors int
	Glow     bool
	Cables   bool
	Accent   string
	Seed     int64
}

type mcdkReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Monitors  int        `json:"monitors"`
	Glow      bool       `json:"glow"`
	Cables    bool       `json:"cables"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcdkResult struct {
	clikit.Result
	mcdkReport
}

func mcdkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		monitors int
		glow     bool
		cables   bool
		accent   string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcdkDefaultStyle, "workstation `style`: hacker, security, or netrunner")
	fs.Float64Var(&width, "width", mcdkDefaultWidth, "overall desk `width` in meters (1.0..4.0)")
	fs.Float64Var(&depth, "depth", mcdkDefaultDepth, "overall desk `depth` in meters (0.5..2.0)")
	fs.Float64Var(&height, "height", mcdkDefaultHeight, "desktop surface `height` in meters (0.60..1.20)")
	fs.IntVar(&monitors, "monitors", 0, "number of display `monitors` or holo-panes (0 uses style default, max 8)")
	fs.BoolVar(&glow, "lit", true, "include RGB underglow strips and emissive accents")
	fs.BoolVar(&cables, "cables", true, "include braided power/data cables and conduit bundles")
	fs.StringVar(&accent, "accent", "", "primary emissive accent `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", mcdkDefaultSeed, "deterministic PRNG `seed` for screen tilt, cable routing, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cyberdesk takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cyberdesk needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mcdkValidStyle(styleNorm) {
			return clikit.Usagef("-style must be hacker, security, or netrunner, got %q", style)
		}

		if !mcdkIsFinite(width) || width < mcdkMinWidth || width > mcdkMaxWidth {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", mcdkMinWidth, mcdkMaxWidth, width)
		}
		if !mcdkIsFinite(depth) || depth < mcdkMinDepth || depth > mcdkMaxDepth {
			return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", mcdkMinDepth, mcdkMaxDepth, depth)
		}
		if !mcdkIsFinite(height) || height < mcdkMinHeight || height > mcdkMaxHeight {
			return clikit.Usagef("-height must be in [%.2f, %.2f], got %v", mcdkMinHeight, mcdkMaxHeight, height)
		}
		if monitors < 0 || monitors > mcdkMaxMonitors {
			return clikit.Usagef("-monitors must be in [0, %d], got %d", mcdkMaxMonitors, monitors)
		}

		opts := mcdkOptions{
			Style:    styleNorm,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Monitors: monitors,
			Glow:     glow,
			Cables:   cables,
			Accent:   strings.TrimSpace(accent),
			Seed:     seed,
		}

		rep, err := mcdkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcdkResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcyberdesk"},
			mcdkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, monitors=%d, glow=%t, cables=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Monitors, rep.Glow, rep.Cables, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcdkValidStyle(s string) bool {
	switch s {
	case "hacker", "security", "netrunner":
		return true
	default:
		return false
	}
}

func mcdkDefaultMonitorCount(style string) int {
	switch style {
	case "hacker":
		return 4
	case "security":
		return 6
	case "netrunner":
		return 3
	default:
		return 3
	}
}

// -----------------------------------------------------------------------------
// Vector math & submesh builder
// -----------------------------------------------------------------------------

type mcdkVec3 struct {
	x, y, z float64
}

func mcdkV(x, y, z float64) mcdkVec3 { return mcdkVec3{x, y, z} }
func mcdkAdd(a, b mcdkVec3) mcdkVec3 { return mcdkVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mcdkSub(a, b mcdkVec3) mcdkVec3 { return mcdkVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mcdkMul(a mcdkVec3, s float64) mcdkVec3 {
	return mcdkVec3{a.x * s, a.y * s, a.z * s}
}
func mcdkCross(a, b mcdkVec3) mcdkVec3 {
	return mcdkVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mcdkDot(a, b mcdkVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mcdkLen(a mcdkVec3) float64    { return math.Sqrt(mcdkDot(a, a)) }
func mcdkNorm(a mcdkVec3) mcdkVec3 {
	l := mcdkLen(a)
	if l <= 1e-12 {
		return mcdkVec3{0, 1, 0}
	}
	return mcdkMul(a, 1.0/l)
}

func mcdkRotateXYZ(v mcdkVec3, rx, ry, rz float64) mcdkVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mcdkV(v.x, v.y*c-v.z*s, v.y*s+v.z*c)
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mcdkV(v.x*c+v.z*s, v.y, -v.x*s+v.z*c)
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mcdkV(v.x*c-v.y*s, v.x*s+v.y*c, v.z)
	}
	return v
}

type mcdkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mcdkSubmesh) addVertex(p, n mcdkVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mcdkSubmesh) addTri(a, b, c mcdkVec3, ua, va, ub, vb, uc, vc float64) {
	n := mcdkNorm(mcdkCross(mcdkSub(b, a), mcdkSub(c, a)))
	ia := s.addVertex(a, n, ua, va)
	ib := s.addVertex(b, n, ub, vb)
	ic := s.addVertex(c, n, uc, vc)
	s.indices = append(s.indices, ia, ib, ic)
}

func (s *mcdkSubmesh) addQuad(a, b, c, d mcdkVec3, u0, v0, u1, v1 float64) {
	n := mcdkNorm(mcdkCross(mcdkSub(b, a), mcdkSub(c, a)))
	ia := s.addVertex(a, n, u0, v0)
	ib := s.addVertex(b, n, u1, v0)
	ic := s.addVertex(c, n, u1, v1)
	id := s.addVertex(d, n, u0, v1)
	s.indices = append(s.indices, ia, ib, ic, ia, ic, id)
}

type mcdkBuckets struct {
	frame           *mcdkSubmesh
	desktop         *mcdkSubmesh
	aluminum        *mcdkSubmesh
	hardware        *mcdkSubmesh
	cables          *mcdkSubmesh
	screenPrimary   *mcdkSubmesh
	screenSecondary *mcdkSubmesh
	rgbStrip        *mcdkSubmesh
	holoGlass       *mcdkSubmesh
}

func mcdkNewBuckets() *mcdkBuckets {
	return &mcdkBuckets{
		frame:           &mcdkSubmesh{},
		desktop:         &mcdkSubmesh{},
		aluminum:        &mcdkSubmesh{},
		hardware:        &mcdkSubmesh{},
		cables:          &mcdkSubmesh{},
		screenPrimary:   &mcdkSubmesh{},
		screenSecondary: &mcdkSubmesh{},
		rgbStrip:        &mcdkSubmesh{},
		holoGlass:       &mcdkSubmesh{},
	}
}

func (b *mcdkBuckets) all() []*mcdkSubmesh {
	return []*mcdkSubmesh{
		b.frame,
		b.desktop,
		b.aluminum,
		b.hardware,
		b.cables,
		b.screenPrimary,
		b.screenSecondary,
		b.rgbStrip,
		b.holoGlass,
	}
}

// -----------------------------------------------------------------------------
// PBR Material Palette
// -----------------------------------------------------------------------------

type mcdkPalette struct {
	frameColor      [3]float64
	frameRough      float32
	frameMetal      float32
	desktopColor    [3]float64
	desktopRough    float32
	desktopMetal    float32
	aluminumColor   [3]float64
	aluminumRough   float32
	aluminumMetal   float32
	hardwareColor   [3]float64
	hardwareRough   float32
	hardwareMetal   float32
	cablesColor     [3]float64
	screenPrimColor [3]float64
	screenSecColor  [3]float64
	rgbColor        [3]float64
	holoColor       [3]float64
	screenGain      float32
	rgbGain         float32
	holoGain        float32
}

func mcdkBuildPalette(style, accentHex string) (mcdkPalette, error) {
	p := mcdkPalette{
		frameColor:      mcdkRGB(0.13, 0.15, 0.19),
		frameRough:      0.44,
		frameMetal:      0.82,
		desktopColor:    mcdkRGB(0.10, 0.12, 0.15),
		desktopRough:    0.34,
		desktopMetal:    0.26,
		aluminumColor:   mcdkRGB(0.62, 0.67, 0.73),
		aluminumRough:   0.28,
		aluminumMetal:   0.90,
		hardwareColor:   mcdkRGB(0.09, 0.10, 0.13),
		hardwareRough:   0.56,
		hardwareMetal:   0.18,
		cablesColor:     mcdkRGB(0.06, 0.07, 0.08),
		screenPrimColor: mcdkRGB(0.10, 0.88, 1.00),
		screenSecColor:  mcdkRGB(1.00, 0.18, 0.62),
		rgbColor:        mcdkRGB(0.08, 0.94, 0.82),
		holoColor:       mcdkRGB(0.16, 0.90, 1.00),
		screenGain:      1.55,
		rgbGain:         2.10,
		holoGain:        1.85,
	}

	switch style {
	case "security":
		p.frameColor = mcdkRGB(0.16, 0.18, 0.21)
		p.frameRough = 0.48
		p.frameMetal = 0.78
		p.desktopColor = mcdkRGB(0.13, 0.15, 0.17)
		p.desktopRough = 0.42
		p.desktopMetal = 0.22
		p.aluminumColor = mcdkRGB(0.56, 0.60, 0.65)
		p.aluminumRough = 0.32
		p.screenPrimColor = mcdkRGB(0.20, 0.92, 0.48)
		p.screenSecColor = mcdkRGB(1.00, 0.68, 0.14)
		p.rgbColor = mcdkRGB(1.00, 0.34, 0.16)
		p.holoColor = mcdkRGB(0.24, 0.90, 0.56)
	case "netrunner":
		p.frameColor = mcdkRGB(0.11, 0.13, 0.18)
		p.frameRough = 0.32
		p.frameMetal = 0.88
		p.desktopColor = mcdkRGB(0.08, 0.10, 0.14)
		p.desktopRough = 0.24
		p.desktopMetal = 0.36
		p.aluminumColor = mcdkRGB(0.74, 0.78, 0.84)
		p.aluminumRough = 0.22
		p.aluminumMetal = 0.94
		p.screenPrimColor = mcdkRGB(0.14, 0.94, 1.00)
		p.screenSecColor = mcdkRGB(0.52, 0.36, 1.00)
		p.rgbColor = mcdkRGB(0.18, 0.86, 1.00)
		p.holoColor = mcdkRGB(0.18, 0.92, 1.00)
		p.holoGain = 2.05
	}

	if accentHex != "" {
		col, err := mcdkParseHexColor(accentHex)
		if err != nil {
			return mcdkPalette{}, clikit.Usagef("-accent: %v", err)
		}
		p.screenPrimColor = col
		p.rgbColor = col
		p.holoColor = col
	}

	return p, nil
}

// -----------------------------------------------------------------------------
// Build & Export Pipeline
// -----------------------------------------------------------------------------

func mcdkBuild(opts mcdkOptions) (*scenemodel.Built, mcdkReport, error) {
	if !mcdkValidStyle(opts.Style) {
		return nil, mcdkReport{}, fmt.Errorf("gen mesh cyberdesk: unsupported style %q", opts.Style)
	}
	if !mcdkIsFinite(opts.Width) || opts.Width < mcdkMinWidth || opts.Width > mcdkMaxWidth {
		return nil, mcdkReport{}, fmt.Errorf("gen mesh cyberdesk: width out of range: %v", opts.Width)
	}
	if !mcdkIsFinite(opts.Depth) || opts.Depth < mcdkMinDepth || opts.Depth > mcdkMaxDepth {
		return nil, mcdkReport{}, fmt.Errorf("gen mesh cyberdesk: depth out of range: %v", opts.Depth)
	}
	if !mcdkIsFinite(opts.Height) || opts.Height < mcdkMinHeight || opts.Height > mcdkMaxHeight {
		return nil, mcdkReport{}, fmt.Errorf("gen mesh cyberdesk: height out of range: %v", opts.Height)
	}
	if opts.Monitors < 0 || opts.Monitors > mcdkMaxMonitors {
		return nil, mcdkReport{}, fmt.Errorf("gen mesh cyberdesk: monitors out of range: %d", opts.Monitors)
	}

	pal, err := mcdkBuildPalette(opts.Style, opts.Accent)
	if err != nil {
		return nil, mcdkReport{}, err
	}

	monCount := opts.Monitors
	if monCount == 0 {
		monCount = mcdkDefaultMonitorCount(opts.Style)
	}

	b := mcdkNewBuckets()
	rng := mcdkNewRNG(opts.Seed)

	switch opts.Style {
	case "hacker":
		mcdkBuildHackerDesk(b, rng, opts.Width, opts.Depth, opts.Height, monCount, opts.Glow, opts.Cables)
	case "security":
		mcdkBuildSecurityConsole(b, rng, opts.Width, opts.Depth, opts.Height, monCount, opts.Glow, opts.Cables)
	case "netrunner":
		mcdkBuildNetrunnerConsole(b, rng, opts.Width, opts.Depth, opts.Height, monCount, opts.Glow, opts.Cables)
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-12 {
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= float32(minY)
			}
		}
	}

	type mcdkPartSpec struct {
		sub *mcdkSubmesh
		mat scenemodel.Material
	}
	specs := []mcdkPartSpec{
		{
			sub: b.frame,
			mat: scenemodel.Material{
				Name:      "cyberdesk_frame",
				BaseColor: math3d.Vec4{X: float32(pal.frameColor[0]), Y: float32(pal.frameColor[1]), Z: float32(pal.frameColor[2]), W: 1},
				Roughness: pal.frameRough,
				Metallic:  pal.frameMetal,
			},
		},
		{
			sub: b.desktop,
			mat: scenemodel.Material{
				Name:      "cyberdesk_desktop",
				BaseColor: math3d.Vec4{X: float32(pal.desktopColor[0]), Y: float32(pal.desktopColor[1]), Z: float32(pal.desktopColor[2]), W: 1},
				Roughness: pal.desktopRough,
				Metallic:  pal.desktopMetal,
			},
		},
		{
			sub: b.aluminum,
			mat: scenemodel.Material{
				Name:      "cyberdesk_aluminum",
				BaseColor: math3d.Vec4{X: float32(pal.aluminumColor[0]), Y: float32(pal.aluminumColor[1]), Z: float32(pal.aluminumColor[2]), W: 1},
				Roughness: pal.aluminumRough,
				Metallic:  pal.aluminumMetal,
			},
		},
		{
			sub: b.hardware,
			mat: scenemodel.Material{
				Name:      "cyberdesk_hardware",
				BaseColor: math3d.Vec4{X: float32(pal.hardwareColor[0]), Y: float32(pal.hardwareColor[1]), Z: float32(pal.hardwareColor[2]), W: 1},
				Roughness: pal.hardwareRough,
				Metallic:  pal.hardwareMetal,
			},
		},
		{
			sub: b.cables,
			mat: scenemodel.Material{
				Name:      "cyberdesk_cables",
				BaseColor: math3d.Vec4{X: float32(pal.cablesColor[0]), Y: float32(pal.cablesColor[1]), Z: float32(pal.cablesColor[2]), W: 1},
				Roughness: 0.78,
				Metallic:  0.05,
			},
		},
		{
			sub: b.screenPrimary,
			mat: scenemodel.Material{
				Name:      "cyberdesk_screen_primary",
				BaseColor: math3d.Vec4{X: float32(pal.screenPrimColor[0]), Y: float32(pal.screenPrimColor[1]), Z: float32(pal.screenPrimColor[2]), W: 1},
				Emissive: math3d.Vec3{
					X: float32(pal.screenPrimColor[0]) * pal.screenGain,
					Y: float32(pal.screenPrimColor[1]) * pal.screenGain,
					Z: float32(pal.screenPrimColor[2]) * pal.screenGain,
				},
				Roughness: 0.12,
				Metallic:  0.05,
			},
		},
		{
			sub: b.screenSecondary,
			mat: scenemodel.Material{
				Name:      "cyberdesk_screen_secondary",
				BaseColor: math3d.Vec4{X: float32(pal.screenSecColor[0]), Y: float32(pal.screenSecColor[1]), Z: float32(pal.screenSecColor[2]), W: 1},
				Emissive: math3d.Vec3{
					X: float32(pal.screenSecColor[0]) * (pal.screenGain * 0.9),
					Y: float32(pal.screenSecColor[1]) * (pal.screenGain * 0.9),
					Z: float32(pal.screenSecColor[2]) * (pal.screenGain * 0.9),
				},
				Roughness: 0.12,
				Metallic:  0.05,
			},
		},
		{
			sub: b.rgbStrip,
			mat: scenemodel.Material{
				Name:      "cyberdesk_rgb_strip",
				BaseColor: math3d.Vec4{X: float32(pal.rgbColor[0]), Y: float32(pal.rgbColor[1]), Z: float32(pal.rgbColor[2]), W: 1},
				Emissive: math3d.Vec3{
					X: float32(pal.rgbColor[0]) * pal.rgbGain,
					Y: float32(pal.rgbColor[1]) * pal.rgbGain,
					Z: float32(pal.rgbColor[2]) * pal.rgbGain,
				},
				Roughness: 0.16,
				Metallic:  0.10,
			},
		},
		{
			sub: b.holoGlass,
			mat: scenemodel.Material{
				Name:      "cyberdesk_holo_glass",
				BaseColor: math3d.Vec4{X: float32(pal.holoColor[0]), Y: float32(pal.holoColor[1]), Z: float32(pal.holoColor[2]), W: 0.52},
				Emissive: math3d.Vec3{
					X: float32(pal.holoColor[0]) * pal.holoGain,
					Y: float32(pal.holoColor[1]) * pal.holoGain,
					Z: float32(pal.holoColor[2]) * pal.holoGain,
				},
				Roughness:   0.08,
				Metallic:    0.05,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 || len(sp.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   sp.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
		matNames = append(matNames, sp.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cyberdesk")
	if err := root.AddChild(node); err != nil {
		return nil, mcdkReport{}, fmt.Errorf("gen mesh cyberdesk: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cyberdesk": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cyberdesk",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < bMin[0] {
				bMin[0] = x
			}
			if y < bMin[1] {
				bMin[1] = y
			}
			if z < bMin[2] {
				bMin[2] = z
			}
			if x > bMax[0] {
				bMax[0] = x
			}
			if y > bMax[1] {
				bMax[1] = y
			}
			if z > bMax[2] {
				bMax[2] = z
			}
		}
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := mcdkReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Monitors:  monCount,
		Glow:      opts.Glow,
		Cables:    opts.Cables,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mcdkCleanVec3(bMin),
		BoundsMax: mcdkCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcdkWriteGLB(outPath string, opts mcdkOptions) (mcdkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcdkReport{}, errors.New("gen mesh cyberdesk: output path is required")
	}
	built, rep, err := mcdkBuild(opts)
	if err != nil {
		return mcdkReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcdkReport{}, fmt.Errorf("gen mesh cyberdesk: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcdkReport{}, fmt.Errorf("gen mesh cyberdesk: mkdir: %w", err)
	}
	if err := mcdkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcdkReport{}, fmt.Errorf("gen mesh cyberdesk: write glb: %w", err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Hacker — Gritty Multi-Monitor Netrunner Battlestation Desk
// -----------------------------------------------------------------------------

func mcdkBuildHackerDesk(b *mcdkBuckets, rng *mcdkRNG, w, d, h float64, monitors int, glow, cables bool) {
	topThick := 0.042
	legInsetX := 0.09
	legW := 0.055
	legD := d * 0.86
	footH := 0.018

	// Heavy steel Z-frame legs (left and right).
	for _, side := range []float64{-1, 1} {
		lx := side * (w*0.5 - legInsetX)
		// Bottom steel floor skid.
		mcdkAddBeveledBox(b.frame, mcdkV(lx, footH+0.022, 0), mcdkV(legW, 0.044, legD), 0.005)
		// Rubber leveling feet.
		for _, fz := range []float64{-legD*0.5 + 0.05, legD*0.5 - 0.05} {
			mcdkAddCylinder(b.cables, mcdkV(lx, 0, fz), mcdkV(lx, footH, fz), 0.026, 0.022, 10, true, true)
		}
		// Top support beam under desktop.
		mcdkAddBox(b.frame, mcdkV(lx, h-topThick-0.025, 0), mcdkV(legW, 0.05, legD*0.92))
		// Diagonal steel Z-strut from rear bottom to front top, plus vertical rear column.
		mcdkAddOrientedBox(b.frame, mcdkV(lx, h*0.50, 0), mcdkV(legW*0.86, h-topThick-0.08, 0.058), 0.34, 0, 0)
		mcdkAddBox(b.frame, mcdkV(lx, h*0.50, -legD*0.38), mcdkV(legW*0.9, h-topThick-0.06, 0.055))
		// Corner gusset plates.
		mcdkAddBox(b.aluminum, mcdkV(lx, h-topThick-0.08, -legD*0.30), mcdkV(legW*1.08, 0.08, 0.09))
	}

	// Rear structural crossbar and under-desk cable tray trough.
	rearZ := -d*0.5 + 0.14
	mcdkAddBox(b.frame, mcdkV(0, h*0.38, rearZ), mcdkV(w-2*legInsetX, 0.05, 0.045))
	// Cable management trough below desktop.
	trayY := h - topThick - 0.11
	trayW := w * 0.72
	mcdkAddBox(b.frame, mcdkV(0, trayY, rearZ), mcdkV(trayW, 0.012, 0.12))
	mcdkAddBox(b.frame, mcdkV(0, trayY+0.032, rearZ-0.055), mcdkV(trayW, 0.065, 0.010))
	mcdkAddBox(b.frame, mcdkV(0, trayY+0.024, rearZ+0.055), mcdkV(trayW, 0.048, 0.010))

	// Carbon-fiber composite desktop slab with beveled edges and brushed aluminum side rails.
	mcdkAddBeveledBox(b.desktop, mcdkV(0, h-topThick*0.5, 0), mcdkV(w, topThick, d), 0.008)
	for _, side := range []float64{-1, 1} {
		mcdkAddBox(b.aluminum, mcdkV(side*(w*0.5-0.006), h-topThick*0.5, 0), mcdkV(0.014, topThick*0.72, d*0.92))
	}
	// Cable grommet bezels near rear corners.
	for _, gx := range []float64{-w * 0.32, w * 0.32} {
		mcdkAddCylinder(b.aluminum, mcdkV(gx, h-0.002, -d*0.34), mcdkV(gx, h+0.004, -d*0.34), 0.032, 0.032, 12, true, true)
		mcdkAddCylinder(b.cables, mcdkV(gx, h-0.001, -d*0.34), mcdkV(gx, h+0.005, -d*0.34), 0.024, 0.024, 12, true, true)
	}

	// RGB underglow rail along rear and front lower lip.
	if glow {
		mcdkAddBox(b.rgbStrip, mcdkV(0, h-topThick-0.008, -d*0.5+0.016), mcdkV(w*0.90, 0.012, 0.014))
		mcdkAddBox(b.rgbStrip, mcdkV(0, h-topThick-0.008, d*0.5-0.016), mcdkV(w*0.64, 0.010, 0.012))
	}

	// Articulated monitor rig & staggered glowing monitors.
	if monitors > 0 {
		mcdkBuildHackerMonitors(b, rng, w, d, h, monitors, glow)
	}

	// Oversized desk mat, glowing mechanical cyberdeck keyboard, and ergonomic mouse.
	matW := math.Min(w*0.52, 0.88)
	matD := math.Min(d*0.42, 0.36)
	matZ := d*0.5 - matD*0.5 - 0.06
	mcdkAddBox(b.cables, mcdkV(-0.04, h+0.002, matZ), mcdkV(matW, 0.004, matD))
	mcdkBuildCyberKeyboard(b, mcdkV(-0.09, h+0.004, matZ+0.01), glow)
	mcdkBuildCyberMouse(b, mcdkV(0.24, h+0.004, matZ+0.02), glow)

	// Tower PC with glowing RGB cooling fans on right side (sitting on floor next to right leg or on desktop corner if wide).
	pcW, pcH, pcD := 0.23, 0.48, 0.46
	var pcPos mcdkVec3
	if w >= 1.65 {
		pcPos = mcdkV(w*0.5-pcW*0.5-0.05, h+pcH*0.5, -0.04)
	} else {
		pcPos = mcdkV(w*0.5+pcW*0.5+0.04, pcH*0.5, -0.02)
	}
	mcdkBuildPCTower(b, pcPos, mcdkV(pcW, pcH, pcD), glow)

	// Power strip & tangled braided cables.
	if cables {
		stripPos := mcdkV(-w*0.14, trayY+0.022, rearZ)
		mcdkBuildPowerStrip(b, stripPos, 0.34, glow)
		mcdkBuildHackerCables(b, rng, w, d, h, trayY, rearZ, pcPos, pcH)
	}
}

func mcdkBuildHackerMonitors(b *mcdkBuckets, rng *mcdkRNG, w, d, h float64, count int, glow bool) {
	clampZ := -d*0.5 + 0.055
	poleH := 0.56
	if count >= 4 {
		poleH = 0.74
	}
	// Heavy desk clamp + vertical brushed aluminum riser mast.
	mcdkAddBox(b.frame, mcdkV(0, h-0.01, clampZ), mcdkV(0.09, 0.11, 0.08))
	mcdkAddCylinder(b.aluminum, mcdkV(0, h, clampZ), mcdkV(0, h+poleH, clampZ), 0.020, 0.020, 12, true, true)
	mcdkAddCylinder(b.frame, mcdkV(0, h+poleH, clampZ), mcdkV(0, h+poleH+0.014, clampZ), 0.023, 0.023, 12, true, true)

	// Primary center curved ultrawide monitor.
	centerW := math.Min(w*0.44, 0.76)
	centerH := 0.34
	centerY := h + 0.31
	centerZ := -d*0.5 + 0.21
	mcdkAddMonitorArm(b, mcdkV(0, h+0.28, clampZ), mcdkV(0, centerY, centerZ-0.03))
	mcdkAddCurvedMonitor(b, mcdkV(0, centerY, centerZ), centerW, centerH, 0.028, 0.24, 0, -0.04+rng.rangeFloat(-0.02, 0.02), b.screenPrimary, glow)

	if count == 1 {
		return
	}

	// Build remaining staggered monitors: left vertical coding display, right angled display, top angled telemetry display, and extras.
	type mcdkMonLayout struct {
		pos      mcdkVec3
		mw, mh   float64
		yaw      float64
		pitch    float64
		curved   bool
		usePrim  bool
		armStart mcdkVec3
	}

	sideOffsetX := centerW*0.5 + 0.21
	if sideOffsetX > w*0.46 {
		sideOffsetX = w * 0.44
	}

	layouts := []mcdkMonLayout{
		// 2: Left vertical portrait terminal screen
		{
			pos:      mcdkV(-sideOffsetX, h+0.34, centerZ+0.09),
			mw:       0.27,
			mh:       0.44,
			yaw:      0.42 + rng.rangeFloat(-0.04, 0.04),
			pitch:    -0.03,
			usePrim:  false,
			armStart: mcdkV(0, h+0.32, clampZ),
		},
		// 3: Right angled landscape monitor
		{
			pos:      mcdkV(sideOffsetX, h+0.31, centerZ+0.08),
			mw:       0.42,
			mh:       0.27,
			yaw:      -0.40 + rng.rangeFloat(-0.04, 0.04),
			pitch:    -0.04,
			usePrim:  true,
			armStart: mcdkV(0, h+0.30, clampZ),
		},
		// 4: Overhead angled telemetry monitor
		{
			pos:      mcdkV(0, centerY+centerH*0.5+0.15, centerZ-0.03),
			mw:       math.Min(centerW*0.82, 0.56),
			mh:       0.24,
			yaw:      rng.rangeFloat(-0.03, 0.03),
			pitch:    0.20,
			usePrim:  false,
			armStart: mcdkV(0, h+poleH-0.06, clampZ),
		},
		// 5: Upper-left auxiliary screen
		{
			pos:      mcdkV(-sideOffsetX*0.72, centerY+centerH*0.5+0.18, centerZ+0.04),
			mw:       0.32,
			mh:       0.20,
			yaw:      0.32,
			pitch:    0.18,
			usePrim:  true,
			armStart: mcdkV(0, h+poleH-0.08, clampZ),
		},
		// 6: Upper-right auxiliary screen
		{
			pos:      mcdkV(sideOffsetX*0.72, centerY+centerH*0.5+0.18, centerZ+0.04),
			mw:       0.32,
			mh:       0.20,
			yaw:      -0.32,
			pitch:    0.18,
			usePrim:  false,
			armStart: mcdkV(0, h+poleH-0.08, clampZ),
		},
		// 7: Lower-left mini status panel
		{
			pos:      mcdkV(-centerW*0.36, h+0.10, centerZ+0.08),
			mw:       0.24,
			mh:       0.12,
			yaw:      0.16,
			pitch:    -0.35,
			usePrim:  false,
			armStart: mcdkV(0, h+0.12, clampZ),
		},
		// 8: Lower-right mini status panel
		{
			pos:      mcdkV(centerW*0.36, h+0.10, centerZ+0.08),
			mw:       0.24,
			mh:       0.12,
			yaw:      -0.16,
			pitch:    -0.35,
			usePrim:  true,
			armStart: mcdkV(0, h+0.12, clampZ),
		},
	}

	extra := count - 1
	if extra > len(layouts) {
		extra = len(layouts)
	}
	for i := 0; i < extra; i++ {
		l := layouts[i]
		screenSub := b.screenSecondary
		if l.usePrim {
			screenSub = b.screenPrimary
		}
		mcdkAddMonitorArm(b, l.armStart, mcdkAdd(l.pos, mcdkV(0, 0, -0.025)))
		mcdkAddFlatMonitor(b, l.pos, l.mw, l.mh, 0.026, l.yaw, l.pitch, screenSub, glow)
	}
}

func mcdkAddMonitorArm(b *mcdkBuckets, start, end mcdkVec3) {
	// Collar around mast.
	mcdkAddCylinder(b.frame, mcdkAdd(start, mcdkV(0, -0.022, 0)), mcdkAdd(start, mcdkV(0, 0.022, 0)), 0.028, 0.028, 10, true, true)
	// Articulated two-segment elbow arm.
	mid := mcdkV((start.x+end.x)*0.55, (start.y+end.y)*0.50+0.02, math.Min(start.z, end.z)-0.04)
	mcdkAddCylinder(b.aluminum, start, mid, 0.013, 0.013, 8, true, true)
	mcdkAddCylinder(b.frame, mcdkAdd(mid, mcdkV(0, -0.018, 0)), mcdkAdd(mid, mcdkV(0, 0.018, 0)), 0.018, 0.018, 10, true, true)
	mcdkAddCylinder(b.aluminum, mid, end, 0.012, 0.011, 8, true, true)
	// VESA plate.
	mcdkAddBox(b.frame, end, mcdkV(0.08, 0.08, 0.014))
}

func mcdkAddFlatMonitor(b *mcdkBuckets, center mcdkVec3, mw, mh, thick, yawY, pitchX float64, screen *mcdkSubmesh, glow bool) {
	// Outer dark housing.
	mcdkAddOrientedBox(b.hardware, center, mcdkV(mw, mh, thick), pitchX, yawY, 0)
	// Glowing screen inset slightly forward (+Z in local monitor space).
	bezel := 0.014
	scrOffset := mcdkRotateXYZ(mcdkV(0, 0, thick*0.5+0.002), pitchX, yawY, 0)
	mcdkAddOrientedBox(screen, mcdkAdd(center, scrOffset), mcdkV(mw-2*bezel, mh-2*bezel, 0.004), pitchX, yawY, 0)
	// Bottom chin metallic badge bar.
	chinOffset := mcdkRotateXYZ(mcdkV(0, -mh*0.5+0.008, thick*0.5+0.003), pitchX, yawY, 0)
	mcdkAddOrientedBox(b.aluminum, mcdkAdd(center, chinOffset), mcdkV(mw*0.26, 0.006, 0.004), pitchX, yawY, 0)
	// Rear accent LED bar.
	if glow {
		rearOffset := mcdkRotateXYZ(mcdkV(0, mh*0.18, -thick*0.5-0.003), pitchX, yawY, 0)
		mcdkAddOrientedBox(b.rgbStrip, mcdkAdd(center, rearOffset), mcdkV(mw*0.52, 0.012, 0.006), pitchX, yawY, 0)
	}
}

func mcdkAddCurvedMonitor(b *mcdkBuckets, center mcdkVec3, arcW, mh, thick, curveAngle, yawY, pitchX float64, screen *mcdkSubmesh, glow bool) {
	segs := 7
	radius := arcW / curveAngle
	bezel := 0.016
	segW := (arcW / float64(segs)) * 1.03

	for i := 0; i < segs; i++ {
		t := (float64(i)+0.5)/float64(segs) - 0.5
		ang := t * curveAngle
		// Local point on cylinder arc concave toward +Z.
		lx := radius * math.Sin(ang)
		lz := radius * (1.0 - math.Cos(ang))
		localYaw := -ang

		segPos := mcdkAdd(center, mcdkRotateXYZ(mcdkV(lx, 0, lz), pitchX, yawY, 0))
		mcdkAddOrientedBox(b.hardware, segPos, mcdkV(segW, mh, thick), pitchX, yawY+localYaw, 0)

		scrOff := mcdkRotateXYZ(mcdkV(0, 0, thick*0.5+0.002), pitchX, yawY+localYaw, 0)
		mcdkAddOrientedBox(screen, mcdkAdd(segPos, scrOff), mcdkV(segW*0.97, mh-2*bezel, 0.004), pitchX, yawY+localYaw, 0)

		if glow && i >= 1 && i <= segs-2 {
			rearOff := mcdkRotateXYZ(mcdkV(0, 0, -thick*0.5-0.003), pitchX, yawY+localYaw, 0)
			mcdkAddOrientedBox(b.rgbStrip, mcdkAdd(segPos, rearOff), mcdkV(segW*0.90, 0.012, 0.005), pitchX, yawY+localYaw, 0)
		}
	}
}

func mcdkBuildCyberKeyboard(b *mcdkBuckets, pos mcdkVec3, glow bool) {
	kw, kh, kd := 0.44, 0.022, 0.155
	// Angled mechanical keyboard base.
	mcdkAddOrientedBox(b.hardware, mcdkAdd(pos, mcdkV(0, kh*0.5, 0)), mcdkV(kw, kh, kd), 0.08, 0, 0)
	// Aluminum top switch plate.
	mcdkAddOrientedBox(b.aluminum, mcdkAdd(pos, mcdkV(0, kh+0.001, -0.002)), mcdkV(kw-0.016, 0.004, kd-0.016), 0.08, 0, 0)
	// RGB underglow rim around keyboard.
	if glow {
		mcdkAddOrientedBox(b.rgbStrip, mcdkAdd(pos, mcdkV(0, 0.005, 0)), mcdkV(kw+0.006, 0.005, kd+0.006), 0.08, 0, 0)
	}
	// Sculpted keycap rows (5 rows).
	for r := 0; r < 5; r++ {
		rz := -kd*0.36 + float64(r)*(kd*0.18)
		ry := kh + 0.008 - rz*0.08
		if r == 4 {
			// Bottom row with wide spacebar.
			mcdkAddOrientedBox(b.hardware, mcdkAdd(pos, mcdkV(-0.145, ry, rz)), mcdkV(0.11, 0.010, 0.018), 0.08, 0, 0)
			mcdkAddOrientedBox(b.hardware, mcdkAdd(pos, mcdkV(-0.01, ry, rz)), mcdkV(0.13, 0.010, 0.018), 0.08, 0, 0)
			mcdkAddOrientedBox(b.hardware, mcdkAdd(pos, mcdkV(0.135, ry, rz)), mcdkV(0.12, 0.010, 0.018), 0.08, 0, 0)
		} else {
			mcdkAddOrientedBox(b.hardware, mcdkAdd(pos, mcdkV(-0.035, ry, rz)), mcdkV(0.32, 0.010, 0.018), 0.08, 0, 0)
			mcdkAddOrientedBox(b.hardware, mcdkAdd(pos, mcdkV(0.175, ry, rz)), mcdkV(0.058, 0.010, 0.018), 0.08, 0, 0)
		}
	}
	// Ergonomic wrist rest.
	mcdkAddOrientedBox(b.frame, mcdkAdd(pos, mcdkV(0, 0.008, kd*0.5+0.042)), mcdkV(kw, 0.014, 0.072), 0.12, 0, 0)
}

func mcdkBuildCyberMouse(b *mcdkBuckets, pos mcdkVec3, glow bool) {
	mcdkAddBeveledBox(b.hardware, mcdkAdd(pos, mcdkV(0, 0.016, 0)), mcdkV(0.064, 0.032, 0.116), 0.010)
	// Scroll wheel.
	mcdkAddCylinder(b.aluminum, mcdkAdd(pos, mcdkV(-0.005, 0.031, -0.026)), mcdkAdd(pos, mcdkV(0.005, 0.031, -0.026)), 0.007, 0.007, 10, true, true)
	if glow {
		mcdkAddBox(b.rgbStrip, mcdkAdd(pos, mcdkV(0, 0.005, 0.046)), mcdkV(0.042, 0.004, 0.014))
	}
}

func mcdkBuildPCTower(b *mcdkBuckets, center, size mcdkVec3, glow bool) {
	// Main dark steel chassis.
	mcdkAddBeveledBox(b.frame, center, size, 0.010)
	// Rubber feet.
	for _, fx := range []float64{-size.x * 0.36, size.x * 0.36} {
		for _, fz := range []float64{-size.z * 0.38, size.z * 0.38} {
			mcdkAddBox(b.cables, mcdkV(center.x+fx, center.y-size.y*0.5-0.006, center.z+fz), mcdkV(0.032, 0.012, 0.036))
		}
	}
	// Front mesh bezel frame.
	frontZ := center.z + size.z*0.5
	mcdkAddBox(b.hardware, mcdkV(center.x, center.y, frontZ+0.006), mcdkV(size.x*0.88, size.y*0.92, 0.012))

	// Three stacked front intake cooling fans with glowing RGB rings.
	fanR := math.Min(size.x*0.36, size.y*0.13)
	for i := -1; i <= 1; i++ {
		fy := center.y + float64(i)*(fanR*2.25)
		// Fan hub.
		mcdkAddCylinder(b.hardware, mcdkV(center.x, fy, frontZ+0.008), mcdkV(center.x, fy, frontZ+0.018), fanR*0.30, fanR*0.30, 10, true, true)
		// Fan shroud ring.
		ringSub := b.aluminum
		if glow {
			ringSub = b.rgbStrip
		}
		mcdkAddRingZ(ringSub, mcdkV(center.x, fy, frontZ+0.014), fanR, 0.007, 16, 6)
	}

	// Side window trim facing -X (toward operator).
	sideX := center.x - size.x*0.5 - 0.003
	mcdkAddBox(b.aluminum, mcdkV(sideX, center.y, center.z), mcdkV(0.006, size.y*0.76, size.z*0.72))
	mcdkAddBox(b.hardware, mcdkV(sideX-0.002, center.y, center.z), mcdkV(0.004, size.y*0.70, size.z*0.66))
	if glow {
		// Internal GPU / RAM glow bars visible on side panel.
		mcdkAddBox(b.screenSecondary, mcdkV(sideX-0.004, center.y-0.04, center.z+0.02), mcdkV(0.004, 0.014, size.z*0.44))
		mcdkAddBox(b.rgbStrip, mcdkV(sideX-0.004, center.y+0.08, center.z-0.02), mcdkV(0.004, 0.08, 0.014))
	}
}

func mcdkBuildPowerStrip(b *mcdkBuckets, pos mcdkVec3, length float64, glow bool) {
	mcdkAddBeveledBox(b.hardware, pos, mcdkV(length, 0.032, 0.065), 0.004)
	// Outlet sockets.
	outlets := 5
	for i := 0; i < outlets; i++ {
		ox := -length*0.36 + float64(i)*(length*0.68/float64(outlets-1))
		mcdkAddBox(b.cables, mcdkAdd(pos, mcdkV(ox, 0.017, 0)), mcdkV(0.030, 0.005, 0.032))
	}
	// Illuminated power rocker switch.
	swSub := b.aluminum
	if glow {
		swSub = b.rgbStrip
	}
	mcdkAddBox(swSub, mcdkAdd(pos, mcdkV(length*0.42, 0.018, 0)), mcdkV(0.024, 0.008, 0.018))
}

func mcdkBuildHackerCables(b *mcdkBuckets, rng *mcdkRNG, w, d, h, trayY, rearZ float64, pcPos mcdkVec3, pcH float64) {
	// 1. Monitor bundle dropping from rear center down into cable tray.
	mcdkAddCableCurve(b.cables,
		mcdkV(0.02, h+0.26, -d*0.5+0.14),
		mcdkV(0.04+rng.rangeFloat(-0.02, 0.02), h+0.04, -d*0.5-0.03),
		mcdkV(-0.06, trayY+0.02, rearZ),
		0.009, 12,
	)
	// 2. Second monitor data cable swooping left into power strip.
	mcdkAddCableCurve(b.cables,
		mcdkV(-0.18, h+0.24, -d*0.5+0.18),
		mcdkV(-0.22+rng.rangeFloat(-0.02, 0.02), h-0.05, -d*0.5-0.02),
		mcdkV(-w*0.14, trayY+0.03, rearZ),
		0.007, 12,
	)
	// 3. PC tower umbilical looping into rear cable tray.
	mcdkAddCableCurve(b.cables,
		mcdkV(pcPos.x, pcPos.y-pcH*0.20, pcPos.z-0.23),
		mcdkV(pcPos.x*0.75, trayY-0.06+rng.rangeFloat(-0.02, 0.02), rearZ-0.06),
		mcdkV(w*0.12, trayY+0.02, rearZ),
		0.011, 14,
	)
	// 4. Main heavy power trunk dropping from power strip to floor.
	mcdkAddCableCurve(b.cables,
		mcdkV(-w*0.26, trayY+0.01, rearZ),
		mcdkV(-w*0.34, h*0.32, rearZ-0.04),
		mcdkV(-w*0.38, 0.012, rearZ+0.02),
		0.012, 12,
	)
}

// -----------------------------------------------------------------------------
// Style 2: Security — Wraparound Corporate Surveillance Console
// -----------------------------------------------------------------------------

func mcdkBuildSecurityConsole(b *mcdkBuckets, rng *mcdkRNG, w, d, h float64, monitors int, glow, cables bool) {
	topThick := 0.046
	wingYaw := 0.40 // ~23 deg inward wraparound
	centerW := w * 0.48
	wingW := w * 0.30
	wingD := d * 0.86

	// Center desktop bay.
	mcdkAddBeveledBox(b.desktop, mcdkV(0, h-topThick*0.5, -d*0.08), mcdkV(centerW, topThick, d*0.84), 0.008)
	// Sloped operator wrist bolster along center front.
	mcdkAddOrientedBox(b.hardware, mcdkV(0, h-0.006, d*0.35), mcdkV(centerW*0.96, 0.034, 0.08), 0.25, 0, 0)

	// Left and right wraparound wings + enclosed steel equipment pedestals.
	for _, side := range []float64{-1, 1} {
		wx := side * (centerW*0.5 + wingW*0.44*math.Cos(wingYaw))
		wz := -d*0.08 + wingW*0.44*math.Sin(wingYaw)
		yaw := -side * wingYaw

		// Wing desktop slab.
		mcdkAddOrientedBox(b.desktop, mcdkV(wx, h-topThick*0.5, wz), mcdkV(wingW, topThick, wingD), 0, yaw, 0)
		// Aluminum front edge trim on wing.
		edgeOff := mcdkRotateXYZ(mcdkV(0, 0, wingD*0.5+0.006), 0, yaw, 0)
		mcdkAddOrientedBox(b.aluminum, mcdkAdd(mcdkV(wx, h-topThick*0.5, wz), edgeOff), mcdkV(wingW*0.96, topThick*0.6, 0.014), 0, yaw, 0)

		// Enclosed steel pedestal cabinet under each wing.
		pedH := h - topThick - 0.02
		pedW := wingW * 0.80
		pedD := wingD * 0.82
		mcdkAddOrientedBox(b.frame, mcdkV(wx, pedH*0.5+0.02, wz), mcdkV(pedW, pedH, pedD), 0, yaw, 0)
		// Brushed aluminum kickplate at base.
		mcdkAddOrientedBox(b.aluminum, mcdkV(wx, 0.022, wz), mcdkV(pedW*0.96, 0.044, pedD*0.96), 0, yaw, 0)
		// Louvered ventilation slats on front face of pedestal.
		for slat := 0; slat < 4; slat++ {
			sy := 0.14 + float64(slat)*0.055
			slatOff := mcdkRotateXYZ(mcdkV(0, 0, pedD*0.5+0.006), 0, yaw, 0)
			mcdkAddOrientedBox(b.hardware, mcdkAdd(mcdkV(wx, sy, wz), slatOff), mcdkV(pedW*0.70, 0.016, 0.010), 0, yaw, 0)
		}
	}

	// Rear structural modesty panel & under-console status glow bar.
	mcdkAddBox(b.frame, mcdkV(0, (h-topThick)*0.5+0.04, -d*0.44), mcdkV(centerW*1.12, h-topThick-0.08, 0.045))
	if glow {
		mcdkAddBox(b.rgbStrip, mcdkV(0, h-topThick-0.012, d*0.30), mcdkV(centerW*0.86, 0.012, 0.014))
	}

	// Tiered CCTV surveillance monitor wall on heavy aluminum gantry.
	if monitors > 0 {
		mcdkBuildSecurityMonitorWall(b, rng, w, d, h, monitors, glow)
	}

	// PTZ Camera Joystick Controller on right-center deck.
	mcdkBuildPTZJoystick(b, mcdkV(0.18, h, 0.14), glow)

	// Intercom Gooseneck Microphone on left-center deck.
	mcdkBuildIntercomMic(b, mcdkV(-0.22, h, 0.16), glow)

	// Keycard Access Dock & Status Annunciator Panel on wings.
	rightWingX := centerW*0.5 + wingW*0.36*math.Cos(wingYaw)
	rightWingZ := -d*0.04 + wingW*0.36*math.Sin(wingYaw)
	mcdkBuildKeycardDock(b, mcdkV(rightWingX, h, rightWingZ), -wingYaw, glow)

	leftWingX := -(centerW*0.5 + wingW*0.36*math.Cos(wingYaw))
	leftWingZ := -d*0.04 + wingW*0.36*math.Sin(wingYaw)
	mcdkBuildAnnunciatorPanel(b, mcdkV(leftWingX, h, leftWingZ), wingYaw, glow)

	// Heavy ribbed conduit bundles at rear.
	if cables {
		for _, side := range []float64{-1, 1} {
			mcdkAddCableCurve(b.cables,
				mcdkV(side*centerW*0.34, h+0.36, -d*0.42),
				mcdkV(side*centerW*0.40+rng.rangeFloat(-0.02, 0.02), h-0.10, -d*0.54),
				mcdkV(side*centerW*0.46, 0.18, -d*0.42),
				0.018, 14,
			)
		}
	}
}

func mcdkBuildSecurityMonitorWall(b *mcdkBuckets, rng *mcdkRNG, w, d, h float64, count int, glow bool) {
	gantryZ := -d * 0.42
	rows := 1
	if count >= 4 {
		rows = 2
	}
	gantryH := 0.42
	if rows == 2 {
		gantryH = 0.72
	}

	// Dual vertical steel gantry posts + horizontal crossbars.
	spanW := math.Min(w*0.78, 1.56)
	for _, side := range []float64{-1, 1} {
		mcdkAddBox(b.frame, mcdkV(side*spanW*0.44, h+gantryH*0.5, gantryZ), mcdkV(0.045, gantryH, 0.045))
	}
	mcdkAddBox(b.aluminum, mcdkV(0, h+0.26, gantryZ+0.018), mcdkV(spanW*0.94, 0.030, 0.028))
	if rows == 2 {
		mcdkAddBox(b.aluminum, mcdkV(0, h+0.56, gantryZ+0.018), mcdkV(spanW*0.94, 0.030, 0.028))
	}

	// Distribute monitors across 1 or 2 tiers in a slight wraparound arc.
	bottomCount := count
	topCount := 0
	if rows == 2 {
		bottomCount = (count + 1) / 2
		topCount = count - bottomCount
	}

	placeRow := func(n int, rowY, pitchX float64, rowIdx int) {
		if n <= 0 {
			return
		}
		mw := math.Min((spanW*0.94)/float64(n)-0.026, 0.44)
		mh := 0.25
		for i := 0; i < n; i++ {
			t := 0.0
			if n > 1 {
				t = float64(i)/float64(n-1) - 0.5
			}
			mx := t * (spanW*0.90 - mw)
			mz := gantryZ + 0.07 + math.Abs(t)*0.11
			yaw := -t * 0.44
			screenSub := b.screenPrimary
			if (i+rowIdx)%2 == 1 {
				screenSub = b.screenSecondary
			}
			mcdkAddFlatMonitor(b, mcdkV(mx, rowY, mz), mw, mh, 0.036, yaw, pitchX+rng.rangeFloat(-0.015, 0.015), screenSub, false)
			// Tally indicator LED on top edge of each CCTV monitor.
			if glow {
				ledOff := mcdkRotateXYZ(mcdkV(0, mh*0.5+0.007, 0.01), pitchX, yaw, 0)
				mcdkAddOrientedBox(b.rgbStrip, mcdkAdd(mcdkV(mx, rowY, mz), ledOff), mcdkV(0.032, 0.010, 0.010), pitchX, yaw, 0)
			}
		}
	}

	placeRow(bottomCount, h+0.26, -0.04, 0)
	placeRow(topCount, h+0.56, 0.14, 1)
}

func mcdkBuildPTZJoystick(b *mcdkBuckets, pos mcdkVec3, glow bool) {
	// Sloped console box.
	mcdkAddBeveledBox(b.hardware, mcdkAdd(pos, mcdkV(0, 0.026, 0)), mcdkV(0.28, 0.052, 0.20), 0.007)
	// Dome boot and joystick shaft on right half of box.
	joyBase := mcdkAdd(pos, mcdkV(0.065, 0.052, 0))
	mcdkAddCylinder(b.cables, joyBase, mcdkAdd(joyBase, mcdkV(0, 0.026, 0)), 0.032, 0.014, 12, true, true)
	mcdkAddCylinder(b.aluminum, mcdkAdd(joyBase, mcdkV(0, 0.024, 0)), mcdkAdd(joyBase, mcdkV(0, 0.072, 0)), 0.008, 0.008, 10, true, true)
	// Contoured grip head.
	mcdkAddCylinder(b.hardware, mcdkAdd(joyBase, mcdkV(0, 0.068, 0)), mcdkAdd(joyBase, mcdkV(0, 0.132, 0)), 0.016, 0.021, 12, true, true)
	if glow {
		mcdkAddCylinder(b.rgbStrip, mcdkAdd(joyBase, mcdkV(0, 0.132, 0)), mcdkAdd(joyBase, mcdkV(0, 0.140, 0)), 0.014, 0.010, 10, true, true)
	}
	// Camera-select button matrix on left half of box.
	for r := 0; r < 3; r++ {
		for c := 0; c < 4; c++ {
			bx := -0.10 + float64(c)*0.026
			bz := -0.05 + float64(r)*0.036
			btnSub := b.aluminum
			if glow && (r == 0 || c == 0) {
				btnSub = b.screenSecondary
			}
			mcdkAddBox(btnSub, mcdkAdd(pos, mcdkV(bx, 0.055, bz)), mcdkV(0.018, 0.008, 0.020))
		}
	}
	// Jog-shuttle dial ring.
	mcdkAddCylinder(b.aluminum, mcdkAdd(pos, mcdkV(-0.05, 0.052, 0.062)), mcdkAdd(pos, mcdkV(-0.05, 0.068, 0.062)), 0.024, 0.024, 14, true, true)
}

func mcdkBuildIntercomMic(b *mcdkBuckets, pos mcdkVec3, glow bool) {
	// Weighted desk base.
	mcdkAddBeveledBox(b.hardware, mcdkAdd(pos, mcdkV(0, 0.016, 0)), mcdkV(0.11, 0.032, 0.13), 0.006)
	// Push-to-talk bar.
	pttSub := b.aluminum
	if glow {
		pttSub = b.rgbStrip
	}
	mcdkAddBox(pttSub, mcdkAdd(pos, mcdkV(0, 0.035, 0.035)), mcdkV(0.064, 0.008, 0.024))
	// Curved gooseneck stalk.
	pts := []mcdkVec3{
		mcdkAdd(pos, mcdkV(0, 0.030, -0.020)),
		mcdkAdd(pos, mcdkV(0, 0.110, -0.032)),
		mcdkAdd(pos, mcdkV(0, 0.185, -0.008)),
		mcdkAdd(pos, mcdkV(0, 0.225, 0.042)),
	}
	rads := []float64{0.007, 0.006, 0.006, 0.006}
	mcdkAddTube(b.cables, pts, rads, 8, true)
	// Mic capsule windscreen.
	capStart := pts[3]
	capEnd := mcdkAdd(capStart, mcdkV(0, 0.012, 0.042))
	mcdkAddCylinder(b.hardware, capStart, capEnd, 0.013, 0.012, 10, true, true)
	if glow {
		mcdkAddCylinder(b.rgbStrip, capStart, mcdkAdd(capStart, mcdkV(0, 0.003, 0.009)), 0.014, 0.014, 10, true, true)
	}
}

func mcdkBuildKeycardDock(b *mcdkBuckets, pos mcdkVec3, yaw float64, glow bool) {
	// Sloped card reader housing.
	mcdkAddOrientedBox(b.frame, mcdkAdd(pos, mcdkV(0, 0.022, 0)), mcdkV(0.14, 0.044, 0.16), 0.18, yaw, 0)
	// Brushed aluminum card slot bezel.
	slotOff := mcdkRotateXYZ(mcdkV(0, 0.046, -0.01), 0.18, yaw, 0)
	mcdkAddOrientedBox(b.aluminum, mcdkAdd(pos, slotOff), mcdkV(0.088, 0.008, 0.022), 0.18, yaw, 0)
	// Inserted keycard protruding slightly.
	cardOff := mcdkRotateXYZ(mcdkV(0, 0.068, -0.01), 0.18, yaw, 0)
	mcdkAddOrientedBox(b.screenPrimary, mcdkAdd(pos, cardOff), mcdkV(0.056, 0.042, 0.004), 0.18, yaw, 0)
	// Status indicator bar.
	if glow {
		ledOff := mcdkRotateXYZ(mcdkV(0, 0.045, 0.042), 0.18, yaw, 0)
		mcdkAddOrientedBox(b.rgbStrip, mcdkAdd(pos, ledOff), mcdkV(0.084, 0.006, 0.012), 0.18, yaw, 0)
	}
}

func mcdkBuildAnnunciatorPanel(b *mcdkBuckets, pos mcdkVec3, yaw float64, glow bool) {
	// Angled status panel housing.
	mcdkAddOrientedBox(b.hardware, mcdkAdd(pos, mcdkV(0, 0.048, 0)), mcdkV(0.24, 0.096, 0.15), -0.35, yaw, 0)
	// 2x4 grid of illuminated zone tiles.
	for r := 0; r < 2; r++ {
		for c := 0; c < 4; c++ {
			lx := -0.075 + float64(c)*0.050
			ly := 0.016 - float64(r)*0.032
			tileOff := mcdkRotateXYZ(mcdkV(lx, ly, 0.076), -0.35, yaw, 0)
			tileSub := b.aluminum
			if glow {
				if (r+c)%3 == 0 {
					tileSub = b.rgbStrip
				} else {
					tileSub = b.screenSecondary
				}
			}
			mcdkAddOrientedBox(tileSub, mcdkAdd(mcdkAdd(pos, mcdkV(0, 0.048, 0)), tileOff), mcdkV(0.040, 0.022, 0.006), -0.35, yaw, 0)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Netrunner — Sleek Futuristic Holographic Workstation Console
// -----------------------------------------------------------------------------

func mcdkBuildNetrunnerConsole(b *mcdkBuckets, rng *mcdkRNG, w, d, h float64, monitors int, glow, cables bool) {
	topThick := 0.032
	legX := w*0.5 - 0.16

	// Cantilevered brushed aluminum C-frame legs sweeping from rear plinth up to floating desktop.
	for _, side := range []float64{-1, 1} {
		x := side * legX
		// Weighted floor plinth.
		mcdkAddBeveledBox(b.aluminum, mcdkV(x, 0.022, -d*0.04), mcdkV(0.085, 0.044, d*0.84), 0.008)
		// Swept rear upright blade.
		mcdkAddOrientedBox(b.aluminum, mcdkV(x, h*0.48, -d*0.30), mcdkV(0.068, h*0.92, 0.12), -0.18, 0, 0)
		// Upper cantilevered support arm extending forward beneath desktop.
		mcdkAddOrientedBox(b.aluminum, mcdkV(x, h-topThick-0.032, -0.02), mcdkV(0.064, 0.052, d*0.78), 0.04, 0, 0)
		// Dark anodized inner rib.
		mcdkAddOrientedBox(b.frame, mcdkV(x-side*0.022, h*0.48, -d*0.26), mcdkV(0.024, h*0.80, 0.06), -0.18, 0, 0)
		if glow {
			mcdkAddOrientedBox(b.rgbStrip, mcdkV(x, h*0.48, -d*0.23), mcdkV(0.012, h*0.74, 0.012), -0.18, 0, 0)
		}
	}

	// Central floating spine beam connecting the two cantilevered legs.
	mcdkAddBeveledBox(b.frame, mcdkV(0, h-topThick-0.042, -d*0.18), mcdkV(w*0.76, 0.064, 0.16), 0.010)

	// Sleek airfoil-profile dark composite desktop slab.
	mcdkAddBeveledBox(b.desktop, mcdkV(0, h-topThick*0.5, 0), mcdkV(w, topThick, d), 0.010)
	// Leading edge brushed aluminum trim & recessed holo-glow channel.
	mcdkAddBox(b.aluminum, mcdkV(0, h-topThick*0.5, d*0.5-0.006), mcdkV(w*0.92, topThick*0.42, 0.014))
	if glow {
		mcdkAddBox(b.rgbStrip, mcdkV(0, h+0.001, d*0.5-0.048), mcdkV(w*0.72, 0.004, 0.008))
		mcdkAddBox(b.rgbStrip, mcdkV(0, h-topThick-0.004, -d*0.5+0.024), mcdkV(w*0.82, 0.008, 0.012))
	}

	// Holographic emitter bar + floating translucent holo-pane displays.
	if monitors > 0 {
		mcdkBuildNetrunnerHoloPanes(b, rng, w, d, h, monitors, glow)
	}

	// Ultra-slim holographic touch-capacitive cyberdeck slab in center.
	mcdkAddBeveledBox(b.frame, mcdkV(0, h+0.009, d*0.20), mcdkV(0.46, 0.016, 0.20), 0.004)
	if glow {
		mcdkAddBox(b.screenPrimary, mcdkV(-0.07, h+0.018, d*0.20), mcdkV(0.24, 0.003, 0.12))
		mcdkAddBox(b.screenSecondary, mcdkV(0.14, h+0.018, d*0.20), mcdkV(0.11, 0.003, 0.12))
	} else {
		mcdkAddBox(b.aluminum, mcdkV(0, h+0.018, d*0.20), mcdkV(0.38, 0.003, 0.12))
	}

	// Neural interface jack cradle on left-front deck.
	mcdkBuildNeuralCradle(b, mcdkV(-w*0.30, h, d*0.16), glow, cables)

	// Liquid-cooled server monolith beside right side of desk.
	monoW, monoH, monoD := 0.28, h+0.42, 0.44
	monoPos := mcdkV(w*0.5+monoW*0.5+0.08, monoH*0.5, -d*0.08)
	mcdkBuildServerMonolith(b, monoPos, mcdkV(monoW, monoH, monoD), glow)

	// Braided optic & liquid-cooling umbilical loops from monolith into desk spine.
	if cables {
		for idx, dy := range []float64{-0.10, 0.06} {
			mcdkAddCableCurve(b.cables,
				mcdkV(monoPos.x-monoW*0.5, h*0.65+dy, monoPos.z-0.08),
				mcdkV(w*0.44, h*0.48+dy+rng.rangeFloat(-0.02, 0.02), -d*0.36),
				mcdkV(w*0.26, h-topThick-0.04, -d*0.20),
				0.014, 14,
			)
			if glow && idx == 0 {
				mcdkAddCableCurve(b.holoGlass,
					mcdkV(monoPos.x-monoW*0.5, h*0.78, monoPos.z+0.02),
					mcdkV(w*0.44, h*0.72, -d*0.24),
					mcdkV(w*0.28, h-topThick-0.03, -d*0.16),
					0.010, 12,
				)
			}
		}
	}
}

func mcdkBuildNetrunnerHoloPanes(b *mcdkBuckets, rng *mcdkRNG, w, d, h float64, count int, glow bool) {
	emitZ := -d * 0.30
	// Low-profile brushed aluminum projector bar embedded along rear desktop.
	barW := math.Min(w*0.76, 1.38)
	mcdkAddBeveledBox(b.aluminum, mcdkV(0, h+0.014, emitZ), mcdkV(barW, 0.028, 0.078), 0.006)
	if glow {
		mcdkAddBox(b.rgbStrip, mcdkV(0, h+0.029, emitZ), mcdkV(barW*0.90, 0.005, 0.022))
	}

	// Arrange floating translucent holo-panes in a curved holographic arc above the emitter bar.
	arcSpan := math.Min(w*0.78, 1.48)
	for i := 0; i < count; i++ {
		t := 0.0
		if count > 1 {
			t = float64(i)/float64(count-1) - 0.5
		}
		px := t * arcSpan * 0.78
		pz := emitZ + 0.03 + math.Abs(t)*0.16
		py := h + 0.34 + (0.04 - math.Abs(t)*0.06) + rng.rangeFloat(-0.012, 0.012)
		yaw := -t * 0.52
		pitch := -0.05

		paneW := 0.42
		paneH := 0.28
		if count == 1 || (count >= 3 && math.Abs(t) < 0.01) {
			paneW = math.Min(w*0.38, 0.64)
			paneH = 0.34
		} else if count > 4 {
			paneW = 0.30
			paneH = 0.22
		}

		// Projector pod lens directly underneath each pane.
		mcdkAddCylinder(b.hardware, mcdkV(px*0.86, h+0.026, emitZ), mcdkV(px*0.86, h+0.042, emitZ), 0.020, 0.016, 10, true, true)

		// Translucent floating holo-glass pane.
		mcdkAddOrientedBox(b.holoGlass, mcdkV(px, py, pz), mcdkV(paneW, paneH, 0.006), pitch, yaw, 0)

		// Ultra-thin luminous top/bottom framing rails.
		edgeSub := b.screenPrimary
		if i%2 == 1 {
			edgeSub = b.screenSecondary
		}
		topOff := mcdkRotateXYZ(mcdkV(0, paneH*0.5+0.004, 0), pitch, yaw, 0)
		botOff := mcdkRotateXYZ(mcdkV(0, -paneH*0.5-0.004, 0), pitch, yaw, 0)
		mcdkAddOrientedBox(edgeSub, mcdkAdd(mcdkV(px, py, pz), topOff), mcdkV(paneW*1.02, 0.007, 0.009), pitch, yaw, 0)
		mcdkAddOrientedBox(edgeSub, mcdkAdd(mcdkV(px, py, pz), botOff), mcdkV(paneW*1.02, 0.007, 0.009), pitch, yaw, 0)

		// Floating holographic telemetry accent bar offset slightly in front of pane.
		hudOff := mcdkRotateXYZ(mcdkV(-paneW*0.18, paneH*0.22, 0.016), pitch, yaw, 0)
		mcdkAddOrientedBox(edgeSub, mcdkAdd(mcdkV(px, py, pz), hudOff), mcdkV(paneW*0.42, 0.014, 0.004), pitch, yaw, 0)
	}
}

func mcdkBuildNeuralCradle(b *mcdkBuckets, pos mcdkVec3, glow, cables bool) {
	// Sleek angled cradle base.
	mcdkAddBeveledBox(b.frame, mcdkAdd(pos, mcdkV(0, 0.020, 0)), mcdkV(0.14, 0.040, 0.18), 0.008)
	// Dual brushed aluminum contact rails.
	for _, side := range []float64{-1, 1} {
		mcdkAddBox(b.aluminum, mcdkAdd(pos, mcdkV(side*0.042, 0.048, -0.01)), mcdkV(0.014, 0.024, 0.12))
	}
	// Bio-port jack cylinder.
	mcdkAddCylinder(b.aluminum, mcdkAdd(pos, mcdkV(0, 0.036, -0.02)), mcdkAdd(pos, mcdkV(0, 0.068, -0.02)), 0.018, 0.015, 12, true, true)
	if glow {
		mcdkAddCylinder(b.rgbStrip, mcdkAdd(pos, mcdkV(0, 0.068, -0.02)), mcdkAdd(pos, mcdkV(0, 0.074, -0.02)), 0.014, 0.014, 12, true, true)
	}
	// Coiled neural interface cable resting beside cradle.
	if cables {
		pts := make([]mcdkVec3, 17)
		rads := make([]float64, 17)
		for i := 0; i <= 16; i++ {
			ang := float64(i) * (2.0 * math.Pi / 8.0)
			r := 0.038 + float64(i)*0.0012
			pts[i] = mcdkAdd(pos, mcdkV(0.06+r*math.Cos(ang), 0.008+float64(i)*0.0005, 0.05+r*math.Sin(ang)))
			rads[i] = 0.0055
		}
		mcdkAddTube(b.cables, pts, rads, 6, true)
	}
}

func mcdkBuildServerMonolith(b *mcdkBuckets, center, size mcdkVec3, glow bool) {
	// Main obsidian chassis monolith.
	mcdkAddBeveledBox(b.frame, center, size, 0.012)
	// Weighted brushed aluminum plinth.
	mcdkAddBeveledBox(b.aluminum, mcdkV(center.x, 0.022, center.z), mcdkV(size.x*1.08, 0.044, size.z*1.06), 0.008)
	// Top radiator shroud cap.
	mcdkAddBeveledBox(b.aluminum, mcdkV(center.x, center.y+size.y*0.5+0.014, center.z), mcdkV(size.x*0.92, 0.028, size.z*0.92), 0.006)

	// Vertical brushed aluminum cooling fins along outer (+X) face.
	finX := center.x + size.x*0.5 + 0.006
	for i := 0; i < 6; i++ {
		fz := center.z - size.z*0.36 + float64(i)*(size.z*0.72/5.0)
		mcdkAddBox(b.aluminum, mcdkV(finX, center.y, fz), mcdkV(0.014, size.y*0.84, 0.012))
	}

	// Front liquid-cooling glass reservoir cylinder & telemetry bars.
	frontZ := center.z + size.z*0.5 + 0.008
	resSub := b.holoGlass
	if !glow {
		resSub = b.aluminum
	}
	mcdkAddCylinder(resSub, mcdkV(center.x-size.x*0.18, center.y-size.y*0.34, frontZ), mcdkV(center.x-size.x*0.18, center.y+size.y*0.34, frontZ), 0.026, 0.026, 12, true, true)
	// Top and bottom reservoir endcaps.
	mcdkAddCylinder(b.aluminum, mcdkV(center.x-size.x*0.18, center.y+size.y*0.34, frontZ), mcdkV(center.x-size.x*0.18, center.y+size.y*0.37, frontZ), 0.032, 0.032, 12, true, true)
	mcdkAddCylinder(b.aluminum, mcdkV(center.x-size.x*0.18, center.y-size.y*0.37, frontZ), mcdkV(center.x-size.x*0.18, center.y-size.y*0.34, frontZ), 0.032, 0.032, 12, true, true)

	if glow {
		// Vertical LED telemetry strip on right front face.
		mcdkAddBox(b.screenPrimary, mcdkV(center.x+size.x*0.24, center.y+size.y*0.04, frontZ-0.004), mcdkV(0.012, size.y*0.66, 0.006))
		mcdkAddBox(b.screenSecondary, mcdkV(center.x+size.x*0.34, center.y-size.y*0.06, frontZ-0.004), mcdkV(0.008, size.y*0.42, 0.006))
	}
}

// -----------------------------------------------------------------------------
// Geometry Primitives
// -----------------------------------------------------------------------------

func mcdkAddBox(s *mcdkSubmesh, c, sz mcdkVec3) {
	mcdkAddOrientedBox(s, c, sz, 0, 0, 0)
}

func mcdkAddOrientedBox(s *mcdkSubmesh, c, sz mcdkVec3, rx, ry, rz float64) {
	hx, hy, hz := sz.x*0.5, sz.y*0.5, sz.z*0.5
	corners := [8]mcdkVec3{
		mcdkV(-hx, -hy, -hz), // 0
		mcdkV(hx, -hy, -hz),  // 1
		mcdkV(hx, hy, -hz),   // 2
		mcdkV(-hx, hy, -hz),  // 3
		mcdkV(-hx, -hy, hz),  // 4
		mcdkV(hx, -hy, hz),   // 5
		mcdkV(hx, hy, hz),    // 6
		mcdkV(-hx, hy, hz),   // 7
	}
	for i := range corners {
		corners[i] = mcdkAdd(c, mcdkRotateXYZ(corners[i], rx, ry, rz))
	}
	// Outward CCW quads.
	s.addQuad(corners[4], corners[5], corners[6], corners[7], 0, 0, 1, 1) // +Z
	s.addQuad(corners[1], corners[0], corners[3], corners[2], 0, 0, 1, 1) // -Z
	s.addQuad(corners[5], corners[1], corners[2], corners[6], 0, 0, 1, 1) // +X
	s.addQuad(corners[0], corners[4], corners[7], corners[3], 0, 0, 1, 1) // -X
	s.addQuad(corners[7], corners[6], corners[2], corners[3], 0, 0, 1, 1) // +Y
	s.addQuad(corners[0], corners[1], corners[5], corners[4], 0, 0, 1, 1) // -Y
}

func mcdkAddBeveledBox(s *mcdkSubmesh, c, sz mcdkVec3, bevel float64) {
	maxB := math.Min(sz.x, math.Min(sz.y, sz.z)) * 0.25
	if bevel <= 1e-5 || bevel > maxB {
		bevel = maxB
	}
	if bevel <= 1e-5 {
		mcdkAddBox(s, c, sz)
		return
	}
	hx, hy, hz := sz.x*0.5, sz.y*0.5, sz.z*0.5
	ix, iy, iz := hx-bevel, hy-bevel, hz-bevel

	// Clean beveled slab: top/bottom inset quads + chamfered skirts.
	top := [4]mcdkVec3{
		mcdkV(c.x-ix, c.y+hy, c.z+iz),
		mcdkV(c.x+ix, c.y+hy, c.z+iz),
		mcdkV(c.x+ix, c.y+hy, c.z-iz),
		mcdkV(c.x-ix, c.y+hy, c.z-iz),
	}
	midTop := [4]mcdkVec3{
		mcdkV(c.x-hx, c.y+iy, c.z+hz),
		mcdkV(c.x+hx, c.y+iy, c.z+hz),
		mcdkV(c.x+hx, c.y+iy, c.z-hz),
		mcdkV(c.x-hx, c.y+iy, c.z-hz),
	}
	midBot := [4]mcdkVec3{
		mcdkV(c.x-hx, c.y-iy, c.z+hz),
		mcdkV(c.x+hx, c.y-iy, c.z+hz),
		mcdkV(c.x+hx, c.y-iy, c.z-hz),
		mcdkV(c.x-hx, c.y-iy, c.z-hz),
	}
	bot := [4]mcdkVec3{
		mcdkV(c.x-ix, c.y-hy, c.z+iz),
		mcdkV(c.x+ix, c.y-hy, c.z+iz),
		mcdkV(c.x+ix, c.y-hy, c.z-iz),
		mcdkV(c.x-ix, c.y-hy, c.z-iz),
	}

	// Top and bottom caps.
	s.addQuad(top[0], top[1], top[2], top[3], 0, 0, 1, 1)
	s.addQuad(bot[3], bot[2], bot[1], bot[0], 0, 0, 1, 1)

	// Side walls & top/bottom bevels.
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		s.addQuad(midTop[i], midTop[j], top[j], top[i], 0, 0, 1, 0.2)
		s.addQuad(midBot[i], midBot[j], midTop[j], midTop[i], 0, 0.2, 1, 0.8)
		s.addQuad(bot[i], bot[j], midBot[j], midBot[i], 0, 0.8, 1, 1)
	}
}

func mcdkAddCylinder(s *mcdkSubmesh, p0, p1 mcdkVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mcdkSub(p1, p0)
	if mcdkLen(axis) <= 1e-9 || segs < 3 {
		return
	}
	t := mcdkNorm(axis)
	ref := mcdkV(0, 1, 0)
	if math.Abs(mcdkDot(t, ref)) > 0.92 {
		ref = mcdkV(1, 0, 0)
	}
	uAxis := mcdkNorm(mcdkCross(ref, t))
	vAxis := mcdkNorm(mcdkCross(t, uAxis))

	ring0 := make([]mcdkVec3, segs)
	ring1 := make([]mcdkVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mcdkAdd(mcdkMul(uAxis, ca), mcdkMul(vAxis, sa))
		ring0[i] = mcdkAdd(p0, mcdkMul(dir, r0))
		ring1[i] = mcdkAdd(p1, mcdkMul(dir, r1))
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		s.addQuad(ring0[i], ring0[j], ring1[j], ring1[i], u0, 0, u1, 1)
	}
	if cap0 && r0 > 1e-9 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.addTri(p0, ring0[j], ring0[i], 0.5, 0.5, 1, 0, 0, 0)
		}
	}
	if cap1 && r1 > 1e-9 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.addTri(p1, ring1[i], ring1[j], 0.5, 0.5, 1, 0, 0, 0)
		}
	}
}

func mcdkAddTube(s *mcdkSubmesh, pts []mcdkVec3, rads []float64, segs int, capEnds bool) {
	n := len(pts)
	if n < 2 || len(rads) != n || segs < 3 {
		return
	}

	t0 := mcdkNorm(mcdkSub(pts[1], pts[0]))
	ref := mcdkV(0, 1, 0)
	if math.Abs(mcdkDot(t0, ref)) > 0.92 {
		ref = mcdkV(1, 0, 0)
	}
	uAxis := mcdkNorm(mcdkCross(ref, t0))
	vAxis := mcdkNorm(mcdkCross(t0, uAxis))

	rings := make([][]mcdkVec3, n)
	for i := 0; i < n; i++ {
		var tangent mcdkVec3
		if i == 0 {
			tangent = mcdkNorm(mcdkSub(pts[1], pts[0]))
		} else if i == n-1 {
			tangent = mcdkNorm(mcdkSub(pts[n-1], pts[n-2]))
		} else {
			tangent = mcdkNorm(mcdkSub(pts[i+1], pts[i-1]))
		}
		// Parallel transport frame.
		proj := mcdkSub(uAxis, mcdkMul(tangent, mcdkDot(uAxis, tangent)))
		if mcdkLen(proj) > 1e-6 {
			uAxis = mcdkNorm(proj)
		}
		vAxis = mcdkNorm(mcdkCross(tangent, uAxis))

		ring := make([]mcdkVec3, segs)
		r := rads[i]
		for k := 0; k < segs; k++ {
			ang := 2.0 * math.Pi * float64(k) / float64(segs)
			dir := mcdkAdd(mcdkMul(uAxis, math.Cos(ang)), mcdkMul(vAxis, math.Sin(ang)))
			ring[k] = mcdkAdd(pts[i], mcdkMul(dir, r))
		}
		rings[i] = ring
	}

	for i := 0; i < n-1; i++ {
		v0 := float64(i) / float64(n-1)
		v1 := float64(i+1) / float64(n-1)
		for k := 0; k < segs; k++ {
			kn := (k + 1) % segs
			u0 := float64(k) / float64(segs)
			u1 := float64(k+1) / float64(segs)
			s.addQuad(rings[i][k], rings[i][kn], rings[i+1][kn], rings[i+1][k], u0, v0, u1, v1)
		}
	}

	if capEnds {
		for k := 0; k < segs; k++ {
			kn := (k + 1) % segs
			s.addTri(pts[0], rings[0][kn], rings[0][k], 0.5, 0.5, 1, 0, 0, 0)
			s.addTri(pts[n-1], rings[n-1][k], rings[n-1][kn], 0.5, 0.5, 1, 0, 0, 0)
		}
	}
}

func mcdkAddCableCurve(s *mcdkSubmesh, p0, p1, p2 mcdkVec3, radius float64, steps int) {
	if steps < 2 {
		steps = 2
	}
	pts := make([]mcdkVec3, steps+1)
	rads := make([]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		mt := 1.0 - t
		// Quadratic Bezier curve.
		pts[i] = mcdkAdd(
			mcdkAdd(mcdkMul(p0, mt*mt), mcdkMul(p1, 2*mt*t)),
			mcdkMul(p2, t*t),
		)
		rads[i] = radius
	}
	mcdkAddTube(s, pts, rads, 6, true)
}

func mcdkAddRingZ(s *mcdkSubmesh, c mcdkVec3, majorR, minorR float64, majSegs, minSegs int) {
	pts := make([]mcdkVec3, majSegs+1)
	rads := make([]float64, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(majSegs)
		pts[i] = mcdkV(c.x+majorR*math.Cos(ang), c.y+majorR*math.Sin(ang), c.z)
		rads[i] = minorR
	}
	mcdkAddTube(s, pts, rads, minSegs, false)
}

// -----------------------------------------------------------------------------
// Utilities
// -----------------------------------------------------------------------------

type mcdkRNG struct {
	state uint64
}

func mcdkNewRNG(seed int64) *mcdkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcdkRNG{state: s}
}

func (r *mcdkRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcdkRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func (r *mcdkRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func mcdkRGB(r, g, b float64) [3]float64 {
	return [3]float64{mcdkSRGBToLinear(r), mcdkSRGBToLinear(g), mcdkSRGBToLinear(b)}
}

func mcdkSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mcdkParseHexColor(raw string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (expected #RRGGBB)", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return mcdkRGB(r, g, b), nil
}

func mcdkIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcdkCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcdkCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcdkCleanZero(v[0]), mcdkCleanZero(v[1]), mcdkCleanZero(v[2])}
}

func mcdkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcyberdesk-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
