package meshbu

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshbumpercarCommand = &clikit.Command{
	Name:    "meshbumpercar",
	Summary: "Generate procedural carnival bumper car and dodgem GLBs (retro, neon, vintage)",
	Define:  mbpcDefine,
}

const (
	mbpcStyleRetro   = "retro"
	mbpcStyleNeon    = "neon"
	mbpcStyleVintage = "vintage"

	mbpcDefaultStyle = mbpcStyleRetro
	mbpcDefaultPole  = true
	mbpcDefaultLit   = false
	mbpcDefaultSeed  = int64(1)

	mbpcRingSegs = 40
	mbpcTubeSegs = 12
)

type mbpcMatKind int

const (
	mbpcMatBody mbpcMatKind = iota
	mbpcMatAccent
	mbpcMatRubber
	mbpcMatChrome
	mbpcMatSeat
	mbpcMatPole
	mbpcMatHeadlight
	mbpcMatTaillight
	mbpcMatNeon
	mbpcMatCount
)

type mbpcOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Pole   bool
	Lit    bool
	Color  string
	Seed   int64
}

type mbpcReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Color     string     `json:"color"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Pole      bool       `json:"pole"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
	Size      [3]float64 `json:"size"`
	Bytes     int        `json:"bytes"`
}

type mbpcResult struct {
	clikit.Result
	mbpcReport
}

type mbpcPalette struct {
	bodyColor         [3]float32
	bodyRough         float32
	bodyMetal         float32
	accentColor       [3]float32
	accentRough       float32
	accentMetal       float32
	rubberColor       [3]float32
	chromeColor       [3]float32
	chromeRough       float32
	chromeMetal       float32
	seatColor         [3]float32
	seatRough         float32
	poleColor         [3]float32
	headlightColor    [3]float32
	headlightEmissive [3]float32
	taillightColor    [3]float32
	taillightEmissive [3]float32
	neonColor         [3]float32
	neonEmissive      [3]float32
}

type mbpcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mbpcBuilder struct {
	parts [mbpcMatCount]*mbpcSubmesh
	rng   mbpcRNG
}

type mbpcRNG struct {
	state uint64
}

func mbpcNewRNG(seed int64) mbpcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return mbpcRNG{state: s}
}

func (r *mbpcRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbpcRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mbpcRNG) signed(amp float64) float64 {
	return (r.float64()*2.0 - 1.0) * amp
}

func mbpcNewBuilder(seed int64) *mbpcBuilder {
	b := &mbpcBuilder{rng: mbpcNewRNG(seed)}
	for i := range b.parts {
		b.parts[i] = &mbpcSubmesh{}
	}
	return b
}

func mbpcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		pole    bool
		lit     bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbpcDefaultStyle, "bumper car `style`: retro, neon, or vintage")
	fs.Float64Var(&width, "width", 0, "overall car `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall car `depth` (length) in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "body `height` in meters excluding trolley pole (0 uses style default)")
	fs.BoolVar(&pole, "pole", mbpcDefaultPole, "include rear flexible steel ceiling-grid trolley power pole")
	fs.BoolVar(&lit, "lit", mbpcDefaultLit, "illuminate headlights, taillights, and neon LED strips")
	fs.StringVar(&color, "color", "", "body `color` theme override: red, turquoise, yellow, cyan, magenta, emerald, cream, or cobalt")
	fs.Int64Var(&seed, "seed", mbpcDefaultSeed, "deterministic PRNG `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bumpercar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bumpercar needs -o <output.glb>")
		}
		if strings.ToLower(filepath.Ext(outPath)) != ".glb" {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mbpcValidStyle(styleNorm) {
			return clikit.Usagef("-style must be retro, neon, or vintage, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be 0 or a positive finite number, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be 0 or a positive finite number, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be 0 or a positive finite number, got %v", height)
		}

		colorNorm := strings.ToLower(strings.TrimSpace(color))
		if colorNorm != "" && !mbpcValidColor(colorNorm) {
			return clikit.Usagef("-color must be red, turquoise, yellow, cyan, magenta, emerald, cream, or cobalt, got %q", color)
		}

		opts := mbpcOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Pole:   pole,
			Lit:    lit,
			Color:  colorNorm,
			Seed:   seed,
		}

		rep, err := mbpcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbpcResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbumpercar"},
			mbpcReport: rep,
		}
		if !asJSON {
			litLabel := "unlit"
			if rep.Lit {
				litLabel = "lit"
			}
			fmt.Fprintf(a.Stdout, "%s (style=%s, color=%s, %.2fx%.2fx%.2fm, %s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Color, rep.Size[0], rep.Size[1], rep.Size[2], litLabel,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbpcValidStyle(s string) bool {
	switch s {
	case mbpcStyleRetro, mbpcStyleNeon, mbpcStyleVintage:
		return true
	default:
		return false
	}
}

func mbpcValidColor(c string) bool {
	switch c {
	case "red", "turquoise", "yellow", "cyan", "magenta", "emerald", "cream", "cobalt":
		return true
	default:
		return false
	}
}

func mbpcStyleDefaultDims(style string) (w, d, h float64) {
	switch style {
	case mbpcStyleRetro:
		return 1.26, 1.96, 0.88
	case mbpcStyleNeon:
		return 1.30, 2.06, 0.84
	case mbpcStyleVintage:
		return 1.18, 1.88, 0.86
	default:
		return 1.26, 1.96, 0.88
	}
}

func mbpcStyleDefaultColor(style string) string {
	switch style {
	case mbpcStyleRetro:
		return "red"
	case mbpcStyleNeon:
		return "cyan"
	case mbpcStyleVintage:
		return "emerald"
	default:
		return "red"
	}
}

func mbpcResolvePalette(opts mbpcOptions) (mbpcPalette, string) {
	colorName := opts.Color
	if colorName == "" {
		colorName = mbpcStyleDefaultColor(opts.Style)
	}

	pal := mbpcPalette{
		bodyColor:      [3]float32{0.72, 0.07, 0.08},
		bodyRough:      0.16,
		bodyMetal:      0.22,
		accentColor:    [3]float32{0.93, 0.90, 0.82},
		accentRough:    0.22,
		accentMetal:    0.10,
		rubberColor:    [3]float32{0.07, 0.07, 0.08},
		chromeColor:    [3]float32{0.88, 0.90, 0.92},
		chromeRough:    0.12,
		chromeMetal:    0.96,
		seatColor:      [3]float32{0.86, 0.78, 0.62},
		seatRough:      0.56,
		poleColor:      [3]float32{0.62, 0.65, 0.68},
		headlightColor: [3]float32{0.90, 0.88, 0.78},
		taillightColor: [3]float32{0.58, 0.06, 0.06},
		neonColor:      [3]float32{0.10, 0.78, 0.90},
	}

	switch colorName {
	case "red":
		pal.bodyColor = [3]float32{0.74, 0.07, 0.08}
		pal.accentColor = [3]float32{0.94, 0.91, 0.84}
		pal.seatColor = [3]float32{0.86, 0.80, 0.66}
		pal.neonColor = [3]float32{0.96, 0.24, 0.18}
	case "turquoise":
		pal.bodyColor = [3]float32{0.08, 0.56, 0.58}
		pal.accentColor = [3]float32{0.94, 0.93, 0.88}
		pal.seatColor = [3]float32{0.90, 0.88, 0.82}
		pal.neonColor = [3]float32{0.12, 0.92, 0.88}
	case "yellow":
		pal.bodyColor = [3]float32{0.88, 0.66, 0.07}
		pal.accentColor = [3]float32{0.14, 0.14, 0.16}
		pal.seatColor = [3]float32{0.20, 0.17, 0.15}
		pal.neonColor = [3]float32{0.98, 0.80, 0.14}
	case "cyan":
		pal.bodyColor = [3]float32{0.11, 0.14, 0.20}
		pal.accentColor = [3]float32{0.16, 0.19, 0.24}
		pal.seatColor = [3]float32{0.14, 0.16, 0.22}
		pal.neonColor = [3]float32{0.08, 0.88, 0.98}
	case "magenta":
		pal.bodyColor = [3]float32{0.18, 0.09, 0.22}
		pal.accentColor = [3]float32{0.12, 0.12, 0.16}
		pal.seatColor = [3]float32{0.22, 0.12, 0.20}
		pal.neonColor = [3]float32{0.96, 0.14, 0.72}
	case "emerald":
		pal.bodyColor = [3]float32{0.06, 0.30, 0.18}
		pal.accentColor = [3]float32{0.36, 0.20, 0.09}
		pal.seatColor = [3]float32{0.40, 0.21, 0.10}
		pal.neonColor = [3]float32{0.18, 0.88, 0.48}
	case "cream":
		pal.bodyColor = [3]float32{0.88, 0.82, 0.68}
		pal.accentColor = [3]float32{0.38, 0.20, 0.09}
		pal.seatColor = [3]float32{0.44, 0.16, 0.10}
		pal.neonColor = [3]float32{0.96, 0.78, 0.42}
	case "cobalt":
		pal.bodyColor = [3]float32{0.08, 0.22, 0.62}
		pal.accentColor = [3]float32{0.92, 0.92, 0.94}
		pal.seatColor = [3]float32{0.84, 0.82, 0.78}
		pal.neonColor = [3]float32{0.24, 0.56, 1.00}
	}

	switch opts.Style {
	case mbpcStyleRetro:
		// Glossy candy-enamel fiberglass and polished chrome.
		pal.bodyRough = 0.14
		pal.bodyMetal = 0.28
		pal.accentRough = 0.20
		pal.accentMetal = 0.14
		pal.chromeColor = [3]float32{0.90, 0.92, 0.95}
		pal.chromeRough = 0.10
		pal.chromeMetal = 0.97
		pal.seatRough = 0.48
	case mbpcStyleNeon:
		// Angular anodized metallic alloy, dark carbon panels, and neon LEDs.
		pal.bodyRough = 0.24
		pal.bodyMetal = 0.74
		pal.accentColor = [3]float32{0.10, 0.11, 0.14}
		pal.accentRough = 0.42
		pal.accentMetal = 0.35
		pal.chromeColor = [3]float32{0.72, 0.78, 0.86}
		pal.chromeRough = 0.18
		pal.chromeMetal = 0.92
		pal.seatRough = 0.62
		pal.headlightColor = [3]float32{0.64, 0.94, 1.00}
	case mbpcStyleVintage:
		// 1930s Art-Deco lacquered steel, warm varnished wood panels, polished brass, and stitched leather.
		pal.bodyRough = 0.20
		pal.bodyMetal = 0.32
		pal.accentColor = [3]float32{0.34, 0.18, 0.08}
		pal.accentRough = 0.34
		pal.accentMetal = 0.04
		pal.chromeColor = [3]float32{0.82, 0.64, 0.24}
		pal.chromeRough = 0.22
		pal.chromeMetal = 0.92
		pal.seatColor = [3]float32{0.38, 0.19, 0.09}
		pal.seatRough = 0.58
		pal.poleColor = [3]float32{0.48, 0.44, 0.38}
	}

	if opts.Lit {
		if opts.Style == mbpcStyleNeon {
			pal.headlightColor = [3]float32{0.76, 0.98, 1.00}
			pal.headlightEmissive = [3]float32{1.20, 2.60, 3.00}
			pal.taillightColor = [3]float32{1.00, 0.14, 0.36}
			pal.taillightEmissive = [3]float32{2.60, 0.28, 0.80}
			pal.neonEmissive = [3]float32{
				pal.neonColor[0] * 2.8,
				pal.neonColor[1] * 2.8,
				pal.neonColor[2] * 2.8,
			}
		} else {
			pal.headlightColor = [3]float32{1.00, 0.95, 0.80}
			pal.headlightEmissive = [3]float32{2.80, 2.40, 1.50}
			pal.taillightColor = [3]float32{0.98, 0.12, 0.10}
			pal.taillightEmissive = [3]float32{2.20, 0.22, 0.16}
			pal.neonEmissive = [3]float32{
				pal.neonColor[0] * 1.9,
				pal.neonColor[1] * 1.9,
				pal.neonColor[2] * 1.9,
			}
		}
	}

	return pal, colorName
}

func mbpcBuildBuilt(opts mbpcOptions) (*scenemodel.Built, mbpcReport, error) {
	b := mbpcNewBuilder(opts.Seed)
	pal, colorName := mbpcResolvePalette(opts)

	baseW, baseD, baseH := mbpcStyleDefaultDims(opts.Style)
	targetW := baseW
	if opts.Width > 0 {
		targetW = opts.Width
	}
	targetD := baseD
	if opts.Depth > 0 {
		targetD = opts.Depth
	}
	targetH := baseH
	if opts.Height > 0 {
		targetH = opts.Height
	}

	switch opts.Style {
	case mbpcStyleRetro:
		mbpcBuildRetro(b, opts)
	case mbpcStyleNeon:
		mbpcBuildNeon(b, opts)
	case mbpcStyleVintage:
		mbpcBuildVintage(b, opts)
	default:
		return nil, mbpcReport{}, fmt.Errorf("gen mesh bumpercar: unknown style %q", opts.Style)
	}

	// Ground on Y = 0 and scale to requested dimensions.
	minY := math.Inf(1)
	for _, sm := range b.parts {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mbpcReport{}, errors.New("gen mesh bumpercar: generated empty mesh")
	}

	sx := targetW / baseW
	sy := targetH / baseH
	sz := targetD / baseD
	invSx := 1.0 / sx
	invSy := 1.0 / sy
	invSz := 1.0 / sz
	shiftY := -minY

	minB := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxB := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sm := range b.parts {
		for i := range sm.positions {
			p := sm.positions[i]
			px := float64(p.X) * sx
			py := (float64(p.Y) + shiftY) * sy
			pz := float64(p.Z) * sz
			sm.positions[i] = math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}

			n := sm.normals[i]
			rn := mbpcNormalize([3]float64{
				float64(n.X) * invSx,
				float64(n.Y) * invSy,
				float64(n.Z) * invSz,
			})
			sm.normals[i] = math3d.Vec3{X: float32(rn[0]), Y: float32(rn[1]), Z: float32(rn[2])}

			if px < minB[0] {
				minB[0] = px
			}
			if py < minB[1] {
				minB[1] = py
			}
			if pz < minB[2] {
				minB[2] = pz
			}
			if px > maxB[0] {
				maxB[0] = px
			}
			if py > maxB[1] {
				maxB[1] = py
			}
			if pz > maxB[2] {
				maxB[2] = pz
			}
		}
	}

	matDefs := [mbpcMatCount]scenemodel.Material{
		mbpcMatBody: {
			Name:      "bumpercar_body",
			BaseColor: math3d.Vec4{X: pal.bodyColor[0], Y: pal.bodyColor[1], Z: pal.bodyColor[2], W: 1},
			Roughness: pal.bodyRough,
			Metallic:  pal.bodyMetal,
		},
		mbpcMatAccent: {
			Name:      "bumpercar_accent",
			BaseColor: math3d.Vec4{X: pal.accentColor[0], Y: pal.accentColor[1], Z: pal.accentColor[2], W: 1},
			Roughness: pal.accentRough,
			Metallic:  pal.accentMetal,
		},
		mbpcMatRubber: {
			Name:      "bumpercar_rubber",
			BaseColor: math3d.Vec4{X: pal.rubberColor[0], Y: pal.rubberColor[1], Z: pal.rubberColor[2], W: 1},
			Roughness: 0.88,
			Metallic:  0.02,
		},
		mbpcMatChrome: {
			Name:      "bumpercar_chrome",
			BaseColor: math3d.Vec4{X: pal.chromeColor[0], Y: pal.chromeColor[1], Z: pal.chromeColor[2], W: 1},
			Roughness: pal.chromeRough,
			Metallic:  pal.chromeMetal,
		},
		mbpcMatSeat: {
			Name:      "bumpercar_seat",
			BaseColor: math3d.Vec4{X: pal.seatColor[0], Y: pal.seatColor[1], Z: pal.seatColor[2], W: 1},
			Roughness: pal.seatRough,
			Metallic:  0.04,
		},
		mbpcMatPole: {
			Name:      "bumpercar_pole",
			BaseColor: math3d.Vec4{X: pal.poleColor[0], Y: pal.poleColor[1], Z: pal.poleColor[2], W: 1},
			Roughness: 0.34,
			Metallic:  0.88,
		},
		mbpcMatHeadlight: {
			Name:      "bumpercar_headlight",
			BaseColor: math3d.Vec4{X: pal.headlightColor[0], Y: pal.headlightColor[1], Z: pal.headlightColor[2], W: 1},
			Emissive:  math3d.Vec3{X: pal.headlightEmissive[0], Y: pal.headlightEmissive[1], Z: pal.headlightEmissive[2]},
			Roughness: 0.12,
			Metallic:  0.06,
		},
		mbpcMatTaillight: {
			Name:      "bumpercar_taillight",
			BaseColor: math3d.Vec4{X: pal.taillightColor[0], Y: pal.taillightColor[1], Z: pal.taillightColor[2], W: 1},
			Emissive:  math3d.Vec3{X: pal.taillightEmissive[0], Y: pal.taillightEmissive[1], Z: pal.taillightEmissive[2]},
			Roughness: 0.16,
			Metallic:  0.06,
		},
		mbpcMatNeon: {
			Name:      "bumpercar_neon",
			BaseColor: math3d.Vec4{X: pal.neonColor[0], Y: pal.neonColor[1], Z: pal.neonColor[2], W: 1},
			Emissive:  math3d.Vec3{X: pal.neonEmissive[0], Y: pal.neonEmissive[1], Z: pal.neonEmissive[2]},
			Roughness: 0.14,
			Metallic:  0.05,
		},
	}

	root := scene3d.NewNode("main")
	objName := "bumpercar_" + opts.Style
	node := scene3d.NewNode(objName)
	if err := root.AddChild(node); err != nil {
		return nil, mbpcReport{}, fmt.Errorf("gen mesh bumpercar: build scene graph: %w", err)
	}

	var (
		parts      []scenemodel.Part
		matNames   []string
		totalVerts int
		totalTris  int
	)
	nextID := uint32(0)
	for i := mbpcMatKind(0); i < mbpcMatCount; i++ {
		sm := b.parts[i]
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.WithArea(sm.positions, sm.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   matDefs[i],
		})
		matNames = append(matNames, matDefs[i].Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	built := &scenemodel.Built{
		Layers: map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{
			objName: node,
		},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: objName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mbpcReport{
		Style:     opts.Style,
		Color:     colorName,
		Width:     mbpcCleanZero(targetW),
		Depth:     mbpcCleanZero(targetD),
		Height:    mbpcCleanZero(targetH),
		Pole:      opts.Pole,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: [3]float64{mbpcCleanZero(minB[0]), mbpcCleanZero(minB[1]), mbpcCleanZero(minB[2])},
		BoundsMax: [3]float64{mbpcCleanZero(maxB[0]), mbpcCleanZero(maxB[1]), mbpcCleanZero(maxB[2])},
		Size: [3]float64{
			mbpcCleanZero(maxB[0] - minB[0]),
			mbpcCleanZero(maxB[1] - minB[1]),
			mbpcCleanZero(maxB[2] - minB[2]),
		},
	}
	return built, rep, nil
}

func mbpcWriteGLB(outPath string, opts mbpcOptions) (mbpcReport, error) {
	built, rep, err := mbpcBuildBuilt(opts)
	if err != nil {
		return mbpcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbpcReport{}, fmt.Errorf("gen mesh bumpercar: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbpcReport{}, fmt.Errorf("gen mesh bumpercar: create output directory: %w", err)
	}
	if err := mbpcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbpcReport{}, fmt.Errorf("gen mesh bumpercar: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func mbpcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbumpercar-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	ok = true
	return nil
}

// ============================================================================
// Style 1: Retro 1950s Glossy Carnival Bumper Car
// ============================================================================

func mbpcBuildRetro(b *mbpcBuilder, opts mbpcOptions) {
	// Undercarriage chassis and caster wheels grounded at Y = 0.
	mbpcAddChassisAndWheels(b, 0.48, 0.78, 0.05, 0.14)

	// Thick ribbed matte-black pneumatic rubber bumper ring encircling the base.
	// Profile rings from bottom to top create realistic horizontal tread ribs.
	retroBumperProfile := []mbpcRingProfile{
		{y: 0.06, rx: 0.56, rz: 0.90, exp: 2.3},
		{y: 0.09, rx: 0.62, rz: 0.96, exp: 2.3},
		{y: 0.12, rx: 0.63, rz: 0.98, exp: 2.3},
		{y: 0.14, rx: 0.61, rz: 0.96, exp: 2.3}, // lower rib groove
		{y: 0.16, rx: 0.63, rz: 0.98, exp: 2.3},
		{y: 0.21, rx: 0.63, rz: 0.98, exp: 2.3},
		{y: 0.23, rx: 0.61, rz: 0.96, exp: 2.3}, // upper rib groove
		{y: 0.25, rx: 0.62, rz: 0.97, exp: 2.3},
		{y: 0.29, rx: 0.56, rz: 0.91, exp: 2.3},
		{y: 0.30, rx: 0.48, rz: 0.84, exp: 2.3},
	}
	mbpcAddSuperellipseLoft(b.parts[mbpcMatRubber], retroBumperProfile, mbpcRingSegs, true, true)

	// Recessed polished chrome trim strip inlaid along the mid-band of the rubber bumper.
	chromeBand := []mbpcRingProfile{
		{y: 0.165, rx: 0.638, rz: 0.988, exp: 2.3},
		{y: 0.172, rx: 0.644, rz: 0.994, exp: 2.3},
		{y: 0.198, rx: 0.644, rz: 0.994, exp: 2.3},
		{y: 0.205, rx: 0.638, rz: 0.988, exp: 2.3},
	}
	mbpcAddSuperellipseLoft(b.parts[mbpcMatChrome], chromeBand, mbpcRingSegs, false, false)

	// Main sculpted 1950s glossy fiberglass lower body tub.
	retroBodyProfile := []mbpcRingProfile{
		{y: 0.28, rx: 0.52, rz: 0.86, exp: 2.4},
		{y: 0.36, rx: 0.54, rz: 0.88, exp: 2.4},
		{y: 0.46, rx: 0.53, rz: 0.87, exp: 2.4},
		{y: 0.55, rx: 0.49, rz: 0.83, exp: 2.4},
		{y: 0.60, rx: 0.44, rz: 0.78, exp: 2.4},
	}
	mbpcAddSuperellipseLoft(b.parts[mbpcMatBody], retroBodyProfile, mbpcRingSegs, false, true)

	// Front bulging nose hood (rounded dome sweeping forward).
	mbpcAddEllipsoid(b.parts[mbpcMatBody], [3]float64{0, 0.52, 0.46}, [3]float64{0.44, 0.22, 0.42}, 24, 14)

	// Central chrome hood speed-ridge / ornament strip along the nose.
	for i := 0; i < 6; i++ {
		t0 := float64(i) / 6.0
		t1 := float64(i+1) / 6.0
		z0 := 0.28 + t0*0.56
		z1 := 0.28 + t1*0.56
		y0 := 0.64 + math.Sin(t0*math.Pi)*0.105
		y1 := 0.64 + math.Sin(t1*math.Pi)*0.105
		mbpcAddCylinder(b.parts[mbpcMatChrome], [3]float64{0, y0, z0}, [3]float64{0, y1, z1}, 0.016, 0.014, 10, i == 0, i == 5)
	}
	// Hood tip chrome rocket finial.
	mbpcAddEllipsoid(b.parts[mbpcMatChrome], [3]float64{0, 0.66, 0.82}, [3]float64{0.028, 0.024, 0.065}, 12, 8)

	// Contrasting two-tone side scallop panels and chrome spear moldings on both flanks.
	for _, side := range []float64{-1, 1} {
		mbpcAddRotatedBox(b.parts[mbpcMatAccent], [3]float64{side * 0.515, 0.44, 0.04}, [3]float64{0.04, 0.13, 1.18}, 0, 0, side*0.08)
		mbpcAddCylinder(b.parts[mbpcMatChrome], [3]float64{side * 0.542, 0.51, -0.58}, [3]float64{side * 0.538, 0.50, 0.66}, 0.014, 0.011, 10, true, true)
		mbpcAddCylinder(b.parts[mbpcMatChrome], [3]float64{side * 0.545, 0.37, -0.52}, [3]float64{side * 0.540, 0.38, 0.60}, 0.012, 0.010, 10, true, true)

		// Swept 1950s rear tailfin on each side.
		mbpcAddTailfin(b.parts[mbpcMatBody], side*0.39, 0.56, -0.56, 0.065, 0.22, 0.44)
		// Chrome fin top trim blade.
		mbpcAddCylinder(b.parts[mbpcMatChrome], [3]float64{side * 0.39, 0.77, -0.34}, [3]float64{side * 0.39, 0.80, -0.78}, 0.013, 0.015, 10, true, true)

		// Rear ruby taillight housing and glowing lens in each tailfin.
		mbpcAddCylinder(b.parts[mbpcMatChrome], [3]float64{side * 0.39, 0.64, -0.76}, [3]float64{side * 0.39, 0.64, -0.83}, 0.052, 0.046, 14, true, true)
		mbpcAddEllipsoid(b.parts[mbpcMatTaillight], [3]float64{side * 0.39, 0.64, -0.83}, [3]float64{0.038, 0.038, 0.025}, 12, 8)
	}

	// Rear deck cowl behind the seat.
	mbpcAddEllipsoid(b.parts[mbpcMatBody], [3]float64{0, 0.56, -0.56}, [3]float64{0.42, 0.16, 0.30}, 20, 10)
	// Rear chrome number badge plate.
	mbpcAddBox(b.parts[mbpcMatChrome], [3]float64{0, 0.47, -0.86}, [3]float64{0.24, 0.13, 0.025})
	mbpcAddBox(b.parts[mbpcMatAccent], [3]float64{0, 0.47, -0.872}, [3]float64{0.20, 0.095, 0.012})

	// Wide ribbed chrome front grille.
	mbpcAddBox(b.parts[mbpcMatRubber], [3]float64{0, 0.44, 0.855}, [3]float64{0.52, 0.14, 0.04})
	mbpcAddBox(b.parts[mbpcMatChrome], [3]float64{0, 0.515, 0.875}, [3]float64{0.56, 0.024, 0.045})
	mbpcAddBox(b.parts[mbpcMatChrome], [3]float64{0, 0.365, 0.875}, [3]float64{0.56, 0.024, 0.045})
	mbpcAddBox(b.parts[mbpcMatChrome], [3]float64{0, 0.44, 0.882}, [3]float64{0.54, 0.022, 0.032})
	for i := -3; i <= 3; i++ {
		x := float64(i) * 0.072
		mbpcAddCylinder(b.parts[mbpcMatChrome], [3]float64{x, 0.37, 0.882}, [3]float64{x, 0.51, 0.882}, 0.013, 0.013, 8, true, true)
	}

	// Twin round protruding chrome headlights with bezels and glowing glass lenses.
	for _, side := range []float64{-1, 1} {
		hx := side * 0.34
		hy := 0.56
		hz := 0.74
		mbpcAddCylinder(b.parts[mbpcMatBody], [3]float64{hx, hy, hz - 0.12}, [3]float64{hx, hy, hz + 0.07}, 0.078, 0.072, 16, true, true)
		mbpcAddTorus(b.parts[mbpcMatChrome], [3]float64{hx, hy, hz + 0.075}, [3]float64{0, 0, 1}, 0.074, 0.014, 18, 10)
		mbpcAddEllipsoid(b.parts[mbpcMatHeadlight], [3]float64{hx, hy, hz + 0.075}, [3]float64{0.066, 0.066, 0.032}, 14, 10)
	}

	// Open cockpit floorboard, rubber mat, and chrome accelerator pedal.
	mbpcAddBox(b.parts[mbpcMatRubber], [3]float64{0, 0.32, 0.02}, [3]float64{0.76, 0.04, 0.88})
	mbpcAddRotatedBox(b.parts[mbpcMatChrome], [3]float64{0.16, 0.37, 0.34}, [3]float64{0.08, 0.018, 0.14}, -0.45, 0, 0)

	// Curved dashboard cowl and speedometer bezel.
	mbpcAddBox(b.parts[mbpcMatBody], [3]float64{0, 0.58, 0.30}, [3]float64{0.78, 0.14, 0.14})
	mbpcAddCylinder(b.parts[mbpcMatChrome], [3]float64{0, 0.62, 0.24}, [3]float64{0, 0.62, 0.21}, 0.055, 0.055, 16, true, true)
	mbpcAddCylinder(b.parts[mbpcMatNeon], [3]float64{0, 0.62, 0.212}, [3]float64{0, 0.62, 0.205}, 0.042, 0.042, 14, true, true)

	// Upholstered pleated vinyl bench seat (cushion + curved wraparound backrest + armrests).
	for i := -3; i <= 3; i++ {
		x := float64(i) * 0.105
		mbpcAddEllipsoid(b.parts[mbpcMatSeat], [3]float64{x, 0.42, -0.18}, [3]float64{0.058, 0.075, 0.24}, 10, 8)
		mbpcAddEllipsoid(b.parts[mbpcMatSeat], [3]float64{x, 0.64, -0.41}, [3]float64{0.058, 0.20, 0.075}, 10, 8)
	}
	// Seat bolster top roll and side armrests.
	mbpcAddCylinder(b.parts[mbpcMatSeat], [3]float64{-0.37, 0.83, -0.42}, [3]float64{0.37, 0.83, -0.42}, 0.052, 0.052, 12, true, true)
	for _, side := range []float64{-1, 1} {
		mbpcAddCylinder(b.parts[mbpcMatSeat], [3]float64{side * 0.39, 0.61, -0.40}, [3]float64{side * 0.39, 0.59, 0.04}, 0.048, 0.044, 12, true, true)
	}

	// Chrome cockpit grab rail behind the backrest.
	grabPath := [][3]float64{
		{-0.34, 0.66, -0.52},
		{-0.32, 0.84, -0.52},
		{0.00, 0.86, -0.54},
		{0.32, 0.84, -0.52},
		{0.34, 0.66, -0.52},
	}
	mbpcAddTubePath(b.parts[mbpcMatChrome], grabPath, 0.015, 10, true)

	// Angled steering column and classic 3-spoke steering wheel.
	mbpcAddSteeringWheel(b, [3]float64{0, 0.36, 0.36}, [3]float64{0, 0.67, 0.10}, 0.145, 3, mbpcMatRubber, mbpcMatChrome)

	// Tall rear flexible steel ceiling-grid trolley power pole with spark-brush wheel.
	if opts.Pole {
		mbpcAddTrolleyPole(b, [3]float64{0, 0.64, -0.78}, 2.38, mbpcStyleRetro)
	}
}

// ============================================================================
// Style 2: Neon Cyberpunk Hover-Dodgem
// ============================================================================

func mbpcBuildNeon(b *mbpcBuilder, opts mbpcOptions) {
	// Low hover-repulsor chassis pad grounded cleanly at Y = 0.
	mbpcAddBox(b.parts[mbpcMatRubber], [3]float64{0, 0.04, 0.0}, [3]float64{0.84, 0.08, 1.44})
	for _, zPos := range []float64{-0.52, 0.54} {
		mbpcAddTorus(b.parts[mbpcMatChrome], [3]float64{0, 0.03, zPos}, [3]float64{0, 1, 0}, 0.22, 0.026, 18, 8)
		mbpcAddCylinder(b.parts[mbpcMatNeon], [3]float64{0, 0.025, zPos}, [3]float64{0, 0.05, zPos}, 0.17, 0.17, 16, true, true)
	}

	// Angular chamfered heavy-duty matte-black armored rubber bumper ring (low segment count = octagonal cyberpunk look).
	neonBumper := []mbpcRingProfile{
		{y: 0.06, rx: 0.58, rz: 0.94, exp: 3.6},
		{y: 0.10, rx: 0.65, rz: 1.03, exp: 3.6},
		{y: 0.15, rx: 0.65, rz: 1.03, exp: 3.6},
		{y: 0.17, rx: 0.62, rz: 1.00, exp: 3.6}, // LED channel recess
		{y: 0.20, rx: 0.62, rz: 1.00, exp: 3.6},
		{y: 0.22, rx: 0.65, rz: 1.03, exp: 3.6},
		{y: 0.27, rx: 0.61, rz: 0.99, exp: 3.6},
		{y: 0.30, rx: 0.54, rz: 0.92, exp: 3.6},
	}
	mbpcAddSuperellipseLoft(b.parts[mbpcMatRubber], neonBumper, 16, true, true)

	// Glowing cyan/magenta under-bumper LED light tube + recessed mid-bumper neon strip.
	underGlow := []mbpcRingProfile{
		{y: 0.055, rx: 0.59, rz: 0.96, exp: 3.6},
		{y: 0.082, rx: 0.61, rz: 0.98, exp: 3.6},
	}
	mbpcAddSuperellipseLoft(b.parts[mbpcMatNeon], underGlow, 16, false, false)

	midNeon := []mbpcRingProfile{
		{y: 0.174, rx: 0.635, rz: 1.015, exp: 3.6},
		{y: 0.196, rx: 0.635, rz: 1.015, exp: 3.6},
	}
	mbpcAddSuperellipseLoft(b.parts[mbpcMatNeon], midNeon, 16, false, false)

	// Angular faceted metallic body shell.
	neonBody := []mbpcRingProfile{
		{y: 0.28, rx: 0.55, rz: 0.92, exp: 3.8},
		{y: 0.39, rx: 0.57, rz: 0.94, exp: 3.8},
		{y: 0.52, rx: 0.52, rz: 0.88, exp: 3.8},
		{y: 0.58, rx: 0.46, rz: 0.80, exp: 3.8},
	}
	mbpcAddSuperellipseLoft(b.parts[mbpcMatBody], neonBody, 16, false, true)

	// Sloped angular wedge nose hood + dark carbon splitter and twin air intakes.
	mbpcAddRotatedBox(b.parts[mbpcMatBody], [3]float64{0, 0.56, 0.52}, [3]float64{0.84, 0.16, 0.68}, 0.18, 0, 0)
	mbpcAddRotatedBox(b.parts[mbpcMatAccent], [3]float64{0, 0.61, 0.48}, [3]float64{0.34, 0.08, 0.56}, 0.18, 0, 0)
	// Front glowing cybernetic dual-slit LED headlights & louver visor.
	mbpcAddBox(b.parts[mbpcMatAccent], [3]float64{0, 0.45, 0.91}, [3]float64{0.76, 0.12, 0.06})
	for _, side := range []float64{-1, 1} {
		mbpcAddRotatedBox(b.parts[mbpcMatHeadlight], [3]float64{side * 0.26, 0.49, 0.935}, [3]float64{0.24, 0.042, 0.032}, 0, side*0.18, side*-0.08)
		mbpcAddRotatedBox(b.parts[mbpcMatNeon], [3]float64{side * 0.26, 0.42, 0.94}, [3]float64{0.20, 0.022, 0.025}, 0, side*0.18, 0)
	}

	// Side angular cockpit bolsters + illuminated neon flank rails + twin rear aero-fins.
	for _, side := range []float64{-1, 1} {
		// Angled carbon side intake pods.
		mbpcAddRotatedBox(b.parts[mbpcMatAccent], [3]float64{side * 0.53, 0.46, 0.02}, [3]float64{0.09, 0.18, 1.08}, 0, 0, side*-0.16)
		// Glowing neon side blade strips.
		mbpcAddBox(b.parts[mbpcMatNeon], [3]float64{side * 0.575, 0.50, 0.02}, [3]float64{0.022, 0.026, 0.96})

		// Tall swept rear cyberpunk aero-fin with glowing neon top edge.
		mbpcAddTailfin(b.parts[mbpcMatBody], side*0.42, 0.56, -0.58, 0.055, 0.28, 0.54)
		mbpcAddCylinder(b.parts[mbpcMatNeon], [3]float64{side * 0.42, 0.82, -0.32}, [3]float64{side * 0.42, 0.85, -0.84}, 0.016, 0.016, 8, true, true)
	}

	// Illuminated rear spoiler bridge connecting the two aero-fins + wide neon tail-bar.
	mbpcAddRotatedBox(b.parts[mbpcMatAccent], [3]float64{0, 0.82, -0.78}, [3]float64{0.88, 0.035, 0.14}, -0.14, 0, 0)
	mbpcAddBox(b.parts[mbpcMatNeon], [3]float64{0, 0.825, -0.852}, [3]float64{0.82, 0.022, 0.018})
	// Wide rear wraparound crimson LED taillight bar.
	mbpcAddBox(b.parts[mbpcMatAccent], [3]float64{0, 0.46, -0.92}, [3]float64{0.78, 0.14, 0.05})
	mbpcAddBox(b.parts[mbpcMatTaillight], [3]float64{0, 0.48, -0.945}, [3]float64{0.70, 0.048, 0.024})

	// Cockpit floor, twin pedals, and futuristic holo-console dashboard.
	mbpcAddBox(b.parts[mbpcMatRubber], [3]float64{0, 0.31, 0.04}, [3]float64{0.80, 0.04, 0.94})
	for _, px := range []float64{-0.12, 0.14} {
		mbpcAddRotatedBox(b.parts[mbpcMatChrome], [3]float64{px, 0.36, 0.38}, [3]float64{0.075, 0.018, 0.13}, -0.45, 0, 0)
	}
	mbpcAddRotatedBox(b.parts[mbpcMatAccent], [3]float64{0, 0.60, 0.34}, [3]float64{0.80, 0.14, 0.18}, -0.22, 0, 0)
	// Illuminated holo-gauge visor screen.
	mbpcAddRotatedBox(b.parts[mbpcMatNeon], [3]float64{0, 0.66, 0.27}, [3]float64{0.34, 0.075, 0.02}, -0.28, 0, 0)

	// Twin contoured wraparound bucket seats with shoulder wings & headrests.
	for _, side := range []float64{-1, 1} {
		sx := side * 0.20
		// Seat base + side thigh bolsters.
		mbpcAddBox(b.parts[mbpcMatSeat], [3]float64{sx, 0.39, -0.16}, [3]float64{0.30, 0.09, 0.42})
		mbpcAddRotatedBox(b.parts[mbpcMatSeat], [3]float64{sx - 0.14, 0.43, -0.16}, [3]float64{0.06, 0.10, 0.40}, 0, 0, 0.22)
		mbpcAddRotatedBox(b.parts[mbpcMatSeat], [3]float64{sx + 0.14, 0.43, -0.16}, [3]float64{0.06, 0.10, 0.40}, 0, 0, -0.22)
		// Reclined backrest + lateral torso bolsters + headrest.
		mbpcAddRotatedBox(b.parts[mbpcMatSeat], [3]float64{sx, 0.60, -0.39}, [3]float64{0.28, 0.36, 0.09}, -0.18, 0, 0)
		mbpcAddRotatedBox(b.parts[mbpcMatSeat], [3]float64{sx - 0.14, 0.60, -0.35}, [3]float64{0.06, 0.34, 0.12}, -0.18, 0.22, 0)
		mbpcAddRotatedBox(b.parts[mbpcMatSeat], [3]float64{sx + 0.14, 0.60, -0.35}, [3]float64{0.06, 0.34, 0.12}, -0.18, -0.22, 0)
		mbpcAddRotatedBox(b.parts[mbpcMatSeat], [3]float64{sx, 0.80, -0.44}, [3]float64{0.18, 0.12, 0.08}, -0.12, 0, 0)
		// Subtle neon trim piping along the seat headrest.
		mbpcAddBox(b.parts[mbpcMatNeon], [3]float64{sx, 0.74, -0.39}, [3]float64{0.14, 0.018, 0.022})
	}

	// Cyberpunk steering column and yoke-style steering wheel.
	mbpcAddSteeringWheel(b, [3]float64{0, 0.36, 0.40}, [3]float64{0, 0.66, 0.14}, 0.135, 2, mbpcMatAccent, mbpcMatChrome)
	mbpcAddBox(b.parts[mbpcMatNeon], [3]float64{0, 0.66, 0.125}, [3]float64{0.055, 0.024, 0.018})

	// Armored rear power mast with neon energy rings.
	if opts.Pole {
		mbpcAddTrolleyPole(b, [3]float64{0, 0.62, -0.84}, 2.42, mbpcStyleNeon)
	}
}

// ============================================================================
// Style 3: Vintage 1930s Art-Deco Lacquered Metal-and-Wood Fairground Dodgem
// ============================================================================

func mbpcBuildVintage(b *mbpcBuilder, opts mbpcOptions) {
	// Cast-iron undercarriage & vintage caster wheels grounded at Y = 0.
	mbpcAddChassisAndWheels(b, 0.44, 0.72, 0.05, 0.14)

	// Thick rounded vintage pneumatic rubber bumper ring.
	vintageBumper := []mbpcRingProfile{
		{y: 0.06, rx: 0.51, rz: 0.85, exp: 2.0},
		{y: 0.10, rx: 0.58, rz: 0.93, exp: 2.0},
		{y: 0.16, rx: 0.59, rz: 0.94, exp: 2.0},
		{y: 0.22, rx: 0.58, rz: 0.93, exp: 2.0},
		{y: 0.27, rx: 0.52, rz: 0.86, exp: 2.0},
		{y: 0.29, rx: 0.45, rz: 0.79, exp: 2.0},
	}
	mbpcAddSuperellipseLoft(b.parts[mbpcMatRubber], vintageBumper, mbpcRingSegs, true, true)

	// Riveted polished brass rub-rail band around the bumper perimeter.
	brassBand := []mbpcRingProfile{
		{y: 0.155, rx: 0.596, rz: 0.946, exp: 2.0},
		{y: 0.185, rx: 0.596, rz: 0.946, exp: 2.0},
	}
	mbpcAddSuperellipseLoft(b.parts[mbpcMatChrome], brassBand, mbpcRingSegs, false, false)

	// Brass bumper rivet bosses around the band.
	for i := 0; i < 16; i++ {
		ang := 2.0 * math.Pi * float64(i) / 16.0
		rx := math.Cos(ang) * 0.60
		rz := math.Sin(ang) * 0.95
		mbpcAddSphere(b.parts[mbpcMatChrome], [3]float64{rx, 0.17, rz}, 0.015, 8, 6)
	}

	// Rounded Art-Deco lacquered steel body tub.
	vintageBody := []mbpcRingProfile{
		{y: 0.27, rx: 0.49, rz: 0.82, exp: 2.1},
		{y: 0.37, rx: 0.51, rz: 0.84, exp: 2.1},
		{y: 0.48, rx: 0.49, rz: 0.82, exp: 2.1},
		{y: 0.57, rx: 0.44, rz: 0.76, exp: 2.1},
		{y: 0.62, rx: 0.39, rz: 0.70, exp: 2.1},
	}
	mbpcAddSuperellipseLoft(b.parts[mbpcMatBody], vintageBody, mbpcRingSegs, false, true)

	// Varnished wooden side trim panels & cockpit gunwale moldings.
	for _, side := range []float64{-1, 1} {
		mbpcAddRotatedBox(b.parts[mbpcMatAccent], [3]float64{side * 0.485, 0.44, 0.00}, [3]float64{0.045, 0.16, 1.06}, 0, 0, side*0.06)
		// Brass pinstripe beading framing the wood panel.
		mbpcAddCylinder(b.parts[mbpcMatChrome], [3]float64{side * 0.51, 0.525, -0.52}, [3]float64{side * 0.51, 0.525, 0.52}, 0.010, 0.010, 8, true, true)
		mbpcAddCylinder(b.parts[mbpcMatChrome], [3]float64{side * 0.51, 0.355, -0.52}, [3]float64{side * 0.51, 0.355, 0.52}, 0.010, 0.010, 8, true, true)
		// Curved wooden cockpit gunwale rails.
		mbpcAddCylinder(b.parts[mbpcMatAccent], [3]float64{side * 0.39, 0.63, -0.44}, [3]float64{side * 0.39, 0.63, 0.28}, 0.030, 0.028, 10, true, true)
	}

	// Curved Art-Deco arched nose hood.
	mbpcAddEllipsoid(b.parts[mbpcMatBody], [3]float64{0, 0.54, 0.44}, [3]float64{0.40, 0.23, 0.39}, 22, 14)

	// Art-Deco waterfall brass nose grille louvers.
	for i := -3; i <= 3; i++ {
		x := float64(i) * 0.048
		drop := math.Abs(float64(i)) * 0.015
		mbpcAddCylinder(b.parts[mbpcMatChrome], [3]float64{x, 0.36 + drop, 0.815}, [3]float64{x, 0.58 - drop, 0.785}, 0.011, 0.009, 8, true, true)
	}

	// Iconic single central Art-Deco bullet brass headlamp on curved pedestal.
	mbpcAddCylinder(b.parts[mbpcMatChrome], [3]float64{0, 0.66, 0.68}, [3]float64{0, 0.76, 0.71}, 0.024, 0.018, 10, true, true)
	mbpcAddEllipsoid(b.parts[mbpcMatChrome], [3]float64{0, 0.80, 0.68}, [3]float64{0.088, 0.088, 0.135}, 18, 12)
	mbpcAddTorus(b.parts[mbpcMatChrome], [3]float64{0, 0.80, 0.785}, [3]float64{0, 0, 1}, 0.082, 0.015, 18, 10)
	mbpcAddEllipsoid(b.parts[mbpcMatHeadlight], [3]float64{0, 0.80, 0.79}, [3]float64{0.074, 0.074, 0.036}, 14, 10)

	// Small brass side fender marker lamps.
	for _, side := range []float64{-1, 1} {
		mbpcAddCylinder(b.parts[mbpcMatChrome], [3]float64{side * 0.36, 0.62, 0.54}, [3]float64{side * 0.36, 0.62, 0.61}, 0.028, 0.026, 12, true, true)
		mbpcAddEllipsoid(b.parts[mbpcMatHeadlight], [3]float64{side * 0.36, 0.62, 0.615}, [3]float64{0.022, 0.022, 0.014}, 10, 8)
	}

	// Boat-tail tapered Art-Deco rear deck with stepped brass speed-fin ribs & single central taillight.
	mbpcAddEllipsoid(b.parts[mbpcMatBody], [3]float64{0, 0.56, -0.54}, [3]float64{0.37, 0.18, 0.31}, 20, 12)
	for i := -1; i <= 1; i++ {
		x := float64(i) * 0.075
		hOff := 0.022 - math.Abs(float64(i))*0.012
		mbpcAddCylinder(b.parts[mbpcMatChrome], [3]float64{x, 0.71 + hOff, -0.44}, [3]float64{x, 0.58 + hOff, -0.82}, 0.012, 0.010, 8, true, true)
	}
	mbpcAddCylinder(b.parts[mbpcMatChrome], [3]float64{0, 0.49, -0.78}, [3]float64{0, 0.49, -0.85}, 0.044, 0.040, 14, true, true)
	mbpcAddEllipsoid(b.parts[mbpcMatTaillight], [3]float64{0, 0.49, -0.855}, [3]float64{0.034, 0.034, 0.022}, 12, 8)

	// Wooden cockpit dashboard with twin brass dials and brass accelerator pedal.
	mbpcAddBox(b.parts[mbpcMatRubber], [3]float64{0, 0.31, 0.00}, [3]float64{0.70, 0.04, 0.82})
	mbpcAddRotatedBox(b.parts[mbpcMatChrome], [3]float64{0.15, 0.36, 0.30}, [3]float64{0.07, 0.016, 0.12}, -0.45, 0, 0)
	mbpcAddBox(b.parts[mbpcMatAccent], [3]float64{0, 0.58, 0.27}, [3]float64{0.72, 0.13, 0.08})
	for _, gx := range []float64{-0.12, 0.12} {
		mbpcAddCylinder(b.parts[mbpcMatChrome], [3]float64{gx, 0.59, 0.23}, [3]float64{gx, 0.59, 0.21}, 0.038, 0.038, 14, true, true)
	}

	// Stitched cognac leather bench seat with tufted channel bolsters & rolled crest.
	for i := -2; i <= 2; i++ {
		x := float64(i) * 0.125
		mbpcAddEllipsoid(b.parts[mbpcMatSeat], [3]float64{x, 0.42, -0.17}, [3]float64{0.068, 0.082, 0.23}, 10, 8)
		mbpcAddEllipsoid(b.parts[mbpcMatSeat], [3]float64{x, 0.64, -0.39}, [3]float64{0.068, 0.19, 0.082}, 10, 8)
		// Brass upholstery button studs on backrest.
		mbpcAddSphere(b.parts[mbpcMatChrome], [3]float64{x, 0.65, -0.315}, 0.011, 8, 6)
	}
	mbpcAddCylinder(b.parts[mbpcMatSeat], [3]float64{-0.34, 0.82, -0.40}, [3]float64{0.34, 0.82, -0.40}, 0.056, 0.056, 12, true, true)

	// 4-spoke wood-and-brass steering wheel on angled brass column.
	mbpcAddSteeringWheel(b, [3]float64{0, 0.35, 0.33}, [3]float64{0, 0.66, 0.08}, 0.142, 4, mbpcMatAccent, mbpcMatChrome)

	// Vintage rear brass-socket trolley pole.
	if opts.Pole {
		mbpcAddTrolleyPole(b, [3]float64{0, 0.62, -0.75}, 2.34, mbpcStyleVintage)
	}
}

// ============================================================================
// Shared Bumper Car Sub-Assemblies
// ============================================================================

func mbpcAddChassisAndWheels(b *mbpcBuilder, halfW, halfD, wheelR, chassisY float64) {
	// Flat steel/rubber underpan.
	mbpcAddBox(b.parts[mbpcMatRubber], [3]float64{0, chassisY, 0}, [3]float64{halfW * 1.75, 0.08, halfD * 1.80})

	// 3-point bumper car drive wheel (front center) + 2 rear caster wheels, resting at Y = 0.
	wheelPos := [][3]float64{
		{0, wheelR, halfD * 0.65},
		{-halfW * 0.62, wheelR, -halfD * 0.58},
		{halfW * 0.62, wheelR, -halfD * 0.58},
	}
	for _, wp := range wheelPos {
		mbpcAddCylinder(b.parts[mbpcMatRubber],
			[3]float64{wp[0] - 0.032, wp[1], wp[2]},
			[3]float64{wp[0] + 0.032, wp[1], wp[2]},
			wheelR, wheelR, 14, true, true)
		mbpcAddCylinder(b.parts[mbpcMatChrome],
			[3]float64{wp[0] - 0.036, wp[1], wp[2]},
			[3]float64{wp[0] + 0.036, wp[1], wp[2]},
			wheelR*0.48, wheelR*0.48, 10, true, true)
	}
}

func mbpcAddSteeringWheel(b *mbpcBuilder, base, top [3]float64, rimR float64, spokes int, rimMat, hubMat mbpcMatKind) {
	// Angled steering column shaft + floor boot.
	mbpcAddCylinder(b.parts[hubMat], base, top, 0.022, 0.018, 12, true, true)
	mbpcAddCylinder(b.parts[mbpcMatRubber], base, [3]float64{
		base[0] + (top[0]-base[0])*0.22,
		base[1] + (top[1]-base[1])*0.22,
		base[2] + (top[2]-base[2])*0.22,
	}, 0.044, 0.028, 12, true, true)

	axis := mbpcNormalize([3]float64{top[0] - base[0], top[1] - base[1], top[2] - base[2]})
	uAxis, vAxis := mbpcOrthonormalBasis(axis)

	// Center boss & horn button.
	mbpcAddCylinder(b.parts[hubMat],
		[3]float64{top[0] - axis[0]*0.02, top[1] - axis[1]*0.02, top[2] - axis[2]*0.02},
		[3]float64{top[0] + axis[0]*0.025, top[1] + axis[1]*0.025, top[2] + axis[2]*0.025},
		0.038, 0.034, 14, true, true)

	// Steering wheel rim torus.
	mbpcAddTorus(b.parts[rimMat], top, axis, rimR, 0.016, 22, 10)

	// Spokes connecting hub to rim.
	for i := 0; i < spokes; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(spokes) + math.Pi/float64(spokes)
		ca, sa := math.Cos(ang), math.Sin(ang)
		end := [3]float64{
			top[0] + (uAxis[0]*ca+vAxis[0]*sa)*rimR,
			top[1] + (uAxis[1]*ca+vAxis[1]*sa)*rimR,
			top[2] + (uAxis[2]*ca+vAxis[2]*sa)*rimR,
		}
		mbpcAddCylinder(b.parts[hubMat], top, end, 0.010, 0.008, 8, true, true)
	}
}

func mbpcAddTrolleyPole(b *mbpcBuilder, base [3]float64, topY float64, style string) {
	// Heavy coiled spring mount or armored socket at the base.
	mbpcAddCylinder(b.parts[mbpcMatChrome],
		[3]float64{base[0], base[1] - 0.06, base[2]},
		[3]float64{base[0], base[1] + 0.04, base[2]},
		0.054, 0.042, 14, true, true)

	if style == mbpcStyleNeon {
		// Neon energy collar rings around the base pylon.
		for i := 0; i < 3; i++ {
			ry := base[1] + 0.07 + float64(i)*0.065
			mbpcAddTorus(b.parts[mbpcMatNeon], [3]float64{base[0], ry, base[2]}, [3]float64{0, 1, 0}, 0.038, 0.010, 14, 8)
		}
	} else {
		// Stacked steel coil spring rings.
		for i := 0; i < 4; i++ {
			ry := base[1] + 0.055 + float64(i)*0.032
			mbpcAddTorus(b.parts[mbpcMatPole], [3]float64{base[0], ry, base[2]}, [3]float64{0, 1, 0}, 0.034, 0.011, 14, 8)
		}
	}

	// Deterministic subtle whip bend from the PRNG seed.
	whipX := b.rng.signed(0.025)
	whipZ := -0.14 + b.rng.signed(0.02)

	steps := 10
	pts := make([][3]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		y := base[1] + 0.14 + t*(topY-(base[1]+0.14))
		// Gentle rearward whip bend that straightens slightly near the ceiling contact.
		curve := math.Sin(t * math.Pi * 0.72)
		x := base[0] + whipX*curve
		z := base[2] + whipZ*curve - 0.04*t*t
		pts[i] = [3]float64{x, y, z}
	}
	mbpcAddTubePath(b.parts[mbpcMatPole], pts, 0.012, 10, true)

	// Ceiling-grid spark-brush collector head at the top of the pole.
	tip := pts[len(pts)-1]
	// Pivoted harp fork bracket.
	mbpcAddCylinder(b.parts[mbpcMatChrome],
		[3]float64{tip[0], tip[1] - 0.03, tip[2]},
		[3]float64{tip[0], tip[1] + 0.05, tip[2] - 0.02},
		0.020, 0.014, 10, true, true)
	for _, side := range []float64{-1, 1} {
		mbpcAddCylinder(b.parts[mbpcMatChrome],
			[3]float64{tip[0], tip[1] + 0.03, tip[2] - 0.01},
			[3]float64{tip[0] + side*0.034, tip[1] + 0.09, tip[2] - 0.03},
			0.008, 0.007, 8, true, true)
	}
	// Grooved spark-brush contact wheel.
	mbpcAddCylinder(b.parts[mbpcMatChrome],
		[3]float64{tip[0] - 0.030, tip[1] + 0.09, tip[2] - 0.03},
		[3]float64{tip[0] + 0.030, tip[1] + 0.09, tip[2] - 0.03},
		0.038, 0.038, 14, true, true)
	// Contact axle pin.
	mbpcAddCylinder(b.parts[mbpcMatPole],
		[3]float64{tip[0] - 0.042, tip[1] + 0.09, tip[2] - 0.03},
		[3]float64{tip[0] + 0.042, tip[1] + 0.09, tip[2] - 0.03},
		0.009, 0.009, 8, true, true)
	if style == mbpcStyleNeon {
		mbpcAddTorus(b.parts[mbpcMatNeon], [3]float64{tip[0], tip[1] + 0.09, tip[2] - 0.03}, [3]float64{1, 0, 0}, 0.040, 0.007, 14, 8)
	}
}

func mbpcAddTailfin(sm *mbpcSubmesh, x, baseY, centerZ, width, height, length float64) {
	hw := width * 0.5
	zFront := centerZ + length*0.5
	zBack := centerZ - length*0.5
	yFrontTop := baseY + height*0.55
	yBackTop := baseY + height

	// 8 corners of tapered swept fin prism.
	blf := [3]float64{x - hw, baseY, zFront}
	brf := [3]float64{x + hw, baseY, zFront}
	blb := [3]float64{x - hw, baseY, zBack}
	brb := [3]float64{x + hw, baseY, zBack}

	tlf := [3]float64{x - hw*0.45, yFrontTop, zFront}
	trf := [3]float64{x + hw*0.45, yFrontTop, zFront}
	tlb := [3]float64{x - hw*0.40, yBackTop, zBack}
	trb := [3]float64{x + hw*0.40, yBackTop, zBack}

	// Left, right, top, front, back, bottom faces (outward CCW winding).
	mbpcAddQuad(sm, blb, blf, tlf, tlb)
	mbpcAddQuad(sm, brf, brb, trb, trf)
	mbpcAddQuad(sm, tlb, tlf, trf, trb)
	mbpcAddQuad(sm, blf, brf, trf, tlf)
	mbpcAddQuad(sm, brb, blb, tlb, trb)
	mbpcAddQuad(sm, blf, blb, brb, brf)
}

// ============================================================================
// Procedural Mesh Primitives (all prefixed with mbpc)
// ============================================================================

type mbpcRingProfile struct {
	y   float64
	rx  float64
	rz  float64
	exp float64 // superellipse exponent: 2.0 = ellipse, >2.0 = rounded rectangle
}

func mbpcSuperellipsePoint(ang, rx, rz, exp float64) (float64, float64) {
	c := math.Cos(ang)
	s := math.Sin(ang)
	p := 2.0 / exp
	x := math.Copysign(math.Pow(math.Abs(c), p), c) * rx
	z := math.Copysign(math.Pow(math.Abs(s), p), s) * rz
	return x, z
}

func mbpcAddSuperellipseLoft(sm *mbpcSubmesh, profile []mbpcRingProfile, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	pts := make([][][3]float64, rings)
	for r, pr := range profile {
		pts[r] = make([][3]float64, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			x, z := mbpcSuperellipsePoint(ang, pr.rx, pr.rz, pr.exp)
			pts[r][i] = [3]float64{x, pr.y, z}
		}
	}

	for r := 0; r < rings-1; r++ {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			// Winding so outward normal points away from Y axis.
			mbpcAddQuad(sm, pts[r][ni], pts[r][i], pts[r+1][i], pts[r+1][ni])
		}
	}

	if capBottom {
		center := [3]float64{0, profile[0].y, 0}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			mbpcAddTri(sm, center, pts[0][i], pts[0][ni])
		}
	}
	if capTop {
		last := rings - 1
		center := [3]float64{0, profile[last].y, 0}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			mbpcAddTri(sm, center, pts[last][ni], pts[last][i])
		}
	}
}

func mbpcAddBox(sm *mbpcSubmesh, center, size [3]float64) {
	mbpcAddRotatedBox(sm, center, size, 0, 0, 0)
}

func mbpcAddRotatedBox(sm *mbpcSubmesh, center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	local := [8][3]float64{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	var c [8][3]float64
	for i, v := range local {
		rv := mbpcRotateXYZ(v, rx, ry, rz)
		c[i] = [3]float64{center[0] + rv[0], center[1] + rv[1], center[2] + rv[2]}
	}

	// Outward CCW faces.
	mbpcAddQuad(sm, c[4], c[5], c[6], c[7]) // +Z
	mbpcAddQuad(sm, c[1], c[0], c[3], c[2]) // -Z
	mbpcAddQuad(sm, c[5], c[1], c[2], c[6]) // +X
	mbpcAddQuad(sm, c[0], c[4], c[7], c[3]) // -X
	mbpcAddQuad(sm, c[7], c[6], c[2], c[3]) // +Y
	mbpcAddQuad(sm, c[0], c[1], c[5], c[4]) // -Y
}

func mbpcAddCylinder(sm *mbpcSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-9 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	uAxis, vAxis := mbpcOrthonormalBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := uAxis[0]*ca + vAxis[0]*sa
		ry := uAxis[1]*ca + vAxis[1]*sa
		rz := uAxis[2]*ca + vAxis[2]*sa
		ring0[i] = [3]float64{p0[0] + rx*r0, p0[1] + ry*r0, p0[2] + rz*r0}
		ring1[i] = [3]float64{p1[0] + rx*r1, p1[1] + ry*r1, p1[2] + rz*r1}
	}

	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		mbpcAddQuad(sm, ring0[i], ring0[ni], ring1[ni], ring1[i])
		if cap0 {
			mbpcAddTri(sm, p0, ring0[ni], ring0[i])
		}
		if cap1 {
			mbpcAddTri(sm, p1, ring1[i], ring1[ni])
		}
	}
}

func mbpcAddSphere(sm *mbpcSubmesh, center [3]float64, r float64, slices, stacks int) {
	mbpcAddEllipsoid(sm, center, [3]float64{r, r, r}, slices, stacks)
}

func mbpcAddEllipsoid(sm *mbpcSubmesh, center, radii [3]float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	base := uint32(len(sm.positions))
	for j := 0; j <= stacks; j++ {
		v := float64(j) / float64(stacks)
		phi := v * math.Pi
		sinPhi := math.Sin(phi)
		cosPhi := math.Cos(phi)
		for i := 0; i <= slices; i++ {
			u := float64(i) / float64(slices)
			theta := u * 2.0 * math.Pi
			nx := sinPhi * math.Cos(theta)
			ny := cosPhi
			nz := sinPhi * math.Sin(theta)

			px := center[0] + nx*radii[0]
			py := center[1] + ny*radii[1]
			pz := center[2] + nz*radii[2]

			// Outward normal for ellipsoid: divide unit sphere normal by radii and renormalize.
			n := mbpcNormalize([3]float64{
				nx / math.Max(radii[0], 1e-6),
				ny / math.Max(radii[1], 1e-6),
				nz / math.Max(radii[2], 1e-6),
			})
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}

	stride := uint32(slices + 1)
	for j := uint32(0); j < uint32(stacks); j++ {
		for i := uint32(0); i < uint32(slices); i++ {
			a := base + j*stride + i
			b := a + stride
			c := b + 1
			d := a + 1
			sm.indices = append(sm.indices, a, d, b, d, c, b)
		}
	}
}

func mbpcAddTorus(sm *mbpcSubmesh, center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 5 {
		minorSegs = 5
	}
	nAxis := mbpcNormalize(axis)
	uAxis, vAxis := mbpcOrthonormalBasis(nAxis)

	base := uint32(len(sm.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := [3]float64{
			uAxis[0]*ct + vAxis[0]*st,
			uAxis[1]*ct + vAxis[1]*st,
			uAxis[2]*ct + vAxis[2]*st,
		}
		ringCenter := [3]float64{
			center[0] + radDir[0]*majorR,
			center[1] + radDir[1]*majorR,
			center[2] + radDir[2]*majorR,
		}
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := [3]float64{
				radDir[0]*cp + nAxis[0]*sp,
				radDir[1]*cp + nAxis[1]*sp,
				radDir[2]*cp + nAxis[2]*sp,
			}
			p := [3]float64{
				ringCenter[0] + n[0]*minorR,
				ringCenter[1] + n[1]*minorR,
				ringCenter[2] + n[2]*minorR,
			}
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}

	stride := uint32(minorSegs + 1)
	for i := uint32(0); i < uint32(majorSegs); i++ {
		for j := uint32(0); j < uint32(minorSegs); j++ {
			a := base + i*stride + j
			b := a + stride
			c := b + 1
			d := a + 1
			sm.indices = append(sm.indices, a, b, c, a, c, d)
		}
	}
}

func mbpcAddTubePath(sm *mbpcSubmesh, pts [][3]float64, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		mbpcAddCylinder(sm, pts[i], pts[i+1], radius, radius, segs, capEnds && i == 0, capEnds && i == len(pts)-2)
		if i > 0 {
			mbpcAddSphere(sm, pts[i], radius*1.02, segs, 6)
		}
	}
}

func mbpcAddQuad(sm *mbpcSubmesh, a, b, c, d [3]float64) {
	ab := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	ad := [3]float64{d[0] - a[0], d[1] - a[1], d[2] - a[2]}
	n := mbpcNormalize(mbpcCross(ab, ad))
	uLen := math.Sqrt(ab[0]*ab[0] + ab[1]*ab[1] + ab[2]*ab[2])
	vLen := math.Sqrt(ad[0]*ad[0] + ad[1]*ad[1] + ad[2]*ad[2])
	if uLen < 1e-6 {
		uLen = 1
	}
	if vLen < 1e-6 {
		vLen = 1
	}

	base := uint32(len(sm.positions))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
		math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])},
	)
	sm.normals = append(sm.normals, nv, nv, nv, nv)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen), Y: float32(vLen)},
		math3d.Vec2{X: 0, Y: float32(vLen)},
	)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func mbpcAddTri(sm *mbpcSubmesh, a, b, c [3]float64) {
	ab := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	ac := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
	n := mbpcNormalize(mbpcCross(ab, ac))
	base := uint32(len(sm.positions))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
	)
	sm.normals = append(sm.normals, nv, nv, nv)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

func mbpcOrthonormalBasis(axis [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(axis[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := mbpcNormalize(mbpcCross(up, axis))
	v := mbpcNormalize(mbpcCross(axis, u))
	return u, v
}

func mbpcRotateXYZ(v [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := v[0], v[1], v[2]
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

func mbpcCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mbpcNormalize(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mbpcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}
