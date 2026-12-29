package meshro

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mrrlrDefaultStyle  = "compactor"
	mrrlrDefaultWidth  = 0.0
	mrrlrDefaultDepth  = 0.0
	mrrlrDefaultHeight = 0.0
	mrrlrDefaultSteer  = 0.0
	mrrlrDefaultLit    = true
	mrrlrDefaultSeed   = int64(1)

	mrrlrMinDim   = 0.20
	mrrlrMaxDim   = 40.0
	mrrlrMinSteer = -30.0
	mrrlrMaxSteer = 30.0
)

var MeshroadrollerCommand = &clikit.Command{
	Name:    "meshroadroller",
	Summary: "Generate procedural vibratory compactor road roller, tandem double-drum roller, and Victorian steamroller GLBs",
	Define:  mrrlrDefine,
}

type mrrlrOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Steer  float64
	Lit    bool
	Seed   int64
}

type mrrlrReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Steer       float64    `json:"steer"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	HasEmissive bool       `json:"has_emissive"`
	BoundsMin   [3]float64 `json:"bounds_min"`
	BoundsMax   [3]float64 `json:"bounds_max"`
}

type mrrlrResult struct {
	clikit.Result
	mrrlrReport
}

func mrrlrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		steer   float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrrlrDefaultStyle, "road roller `style`: compactor, tandem, or steamroller")
	fs.Float64Var(&width, "width", mrrlrDefaultWidth, "target width in `meters` (0 uses style default)")
	fs.Float64Var(&depth, "depth", mrrlrDefaultDepth, "target length/depth in `meters` (0 uses style default)")
	fs.Float64Var(&height, "height", mrrlrDefaultHeight, "target height in `meters` (0 uses style default)")
	fs.Float64Var(&steer, "steer", mrrlrDefaultSteer, "articulated steering `angle` in degrees (-30 to 30)")
	fs.BoolVar(&lit, "lit", mrrlrDefaultLit, "enable glowing work floodlights and amber warning beacon")
	fs.Int64Var(&seed, "seed", mrrlrDefaultSeed, "deterministic PRNG `seed` for bolts, tread lugs, and trim variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh roadroller takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh roadroller needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "compactor", "tandem", "steamroller":
		default:
			return clikit.Usagef("-style must be compactor, tandem, or steamroller, got %q", style)
		}

		if err := mrrlrValidateDim("width", width); err != nil {
			return err
		}
		if err := mrrlrValidateDim("depth", depth); err != nil {
			return err
		}
		if err := mrrlrValidateDim("height", height); err != nil {
			return err
		}
		if math.IsNaN(steer) || math.IsInf(steer, 0) || steer < mrrlrMinSteer || steer > mrrlrMaxSteer {
			return clikit.Usagef("-steer must be finite and in [%.0f, %.0f], got %v", mrrlrMinSteer, mrrlrMaxSteer, steer)
		}

		opts := mrrlrOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Steer:  steer,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mrrlrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrrlrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshroadroller"},
			mrrlrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, steer=%.1fdeg, lit=%t, size=%.3fx%.3fx%.3fm, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Steer, rep.Lit, rep.Width, rep.Depth, rep.Height,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mrrlrValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return clikit.Usagef("-%s must be finite and >= 0, got %v", name, v)
	}
	if v > 0 && (v < mrrlrMinDim || v > mrrlrMaxDim) {
		return clikit.Usagef("-%s must be 0 or in [%.2f, %.1f], got %v", name, mrrlrMinDim, mrrlrMaxDim, v)
	}
	return nil
}

// ============================================================================
// Material Slots & Palettes
// ============================================================================

const (
	mrrlrMatBody = iota
	mrrlrMatDrumSteel
	mrrlrMatDarkSteel
	mrrlrMatRubber
	mrrlrMatChrome
	mrrlrMatAccent
	mrrlrMatHeadlight
	mrrlrMatBeacon
	mrrlrMatCount
)

func mrrlrBuildMaterials(style string, lit bool) [mrrlrMatCount]scenemodel.Material {
	bodyName := "caterpillar_yellow"
	bodyColor := math3d.Vec4{X: 0.93, Y: 0.68, Z: 0.08, W: 1}
	bodyRough := float32(0.42)

	drumName := "burnished_drum_steel"
	drumColor := math3d.Vec4{X: 0.62, Y: 0.65, Z: 0.69, W: 1}
	drumMetal := float32(0.88)
	drumRough := float32(0.30)

	darkName := "dark_structural_steel"
	darkColor := math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1}

	chromeName := "polished_chrome"
	chromeColor := math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.90, W: 1}
	chromeRough := float32(0.14)

	accentName := "console_trim_grey"
	accentColor := math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.27, W: 1}

	switch style {
	case "tandem":
		bodyName = "highway_orange"
		bodyColor = math3d.Vec4{X: 0.95, Y: 0.46, Z: 0.07, W: 1}
		bodyRough = 0.40
		accentName = "water_tank_slate"
		accentColor = math3d.Vec4{X: 0.19, Y: 0.23, Z: 0.28, W: 1}
	case "steamroller":
		bodyName = "victorian_enamel_green"
		bodyColor = math3d.Vec4{X: 0.10, Y: 0.23, Z: 0.15, W: 1}
		bodyRough = 0.44
		drumName = "forged_iron_drum"
		drumColor = math3d.Vec4{X: 0.34, Y: 0.36, Z: 0.39, W: 1}
		drumMetal = 0.82
		drumRough = 0.44
		darkName = "cast_iron_boiler"
		darkColor = math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.13, W: 1}
		chromeName = "polished_brass"
		chromeColor = math3d.Vec4{X: 0.88, Y: 0.68, Z: 0.24, W: 1}
		chromeRough = 0.20
		accentName = "crimson_coach_trim"
		accentColor = math3d.Vec4{X: 0.48, Y: 0.11, Z: 0.09, W: 1}
	}

	headlight := scenemodel.Material{
		Name:      "work_floodlight_off",
		BaseColor: math3d.Vec4{X: 0.28, Y: 0.30, Z: 0.34, W: 1},
		Metallic:  0.12,
		Roughness: 0.16,
	}
	beacon := scenemodel.Material{
		Name:      "amber_beacon_off",
		BaseColor: math3d.Vec4{X: 0.48, Y: 0.26, Z: 0.06, W: 1},
		Metallic:  0.06,
		Roughness: 0.22,
	}
	if lit {
		headlight.Name = "work_floodlight_lit"
		headlight.BaseColor = math3d.Vec4{X: 0.98, Y: 0.95, Z: 0.86, W: 1}
		headlight.Emissive = math3d.Vec3{X: 2.20, Y: 2.10, Z: 1.85}
		beacon.Name = "amber_beacon_lit"
		beacon.BaseColor = math3d.Vec4{X: 1.00, Y: 0.62, Z: 0.08, W: 1}
		beacon.Emissive = math3d.Vec3{X: 2.40, Y: 1.35, Z: 0.12}
	}

	return [mrrlrMatCount]scenemodel.Material{
		mrrlrMatBody: {
			Name:      bodyName,
			BaseColor: bodyColor,
			Metallic:  0.28,
			Roughness: bodyRough,
		},
		mrrlrMatDrumSteel: {
			Name:      drumName,
			BaseColor: drumColor,
			Metallic:  drumMetal,
			Roughness: drumRough,
		},
		mrrlrMatDarkSteel: {
			Name:      darkName,
			BaseColor: darkColor,
			Metallic:  0.72,
			Roughness: 0.48,
		},
		mrrlrMatRubber: {
			Name:      "matte_tire_rubber",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.085, Z: 0.09, W: 1},
			Metallic:  0.02,
			Roughness: 0.88,
		},
		mrrlrMatChrome: {
			Name:      chromeName,
			BaseColor: chromeColor,
			Metallic:  0.95,
			Roughness: chromeRough,
		},
		mrrlrMatAccent: {
			Name:      accentName,
			BaseColor: accentColor,
			Metallic:  0.35,
			Roughness: 0.50,
		},
		mrrlrMatHeadlight: headlight,
		mrrlrMatBeacon:    beacon,
	}
}

// ============================================================================
// Build & Export Pipeline
// ============================================================================

func mrrlrBuild(opts mrrlrOptions) (*scenemodel.Built, mrrlrReport, error) {
	var subs [mrrlrMatCount]mrrlrSubmesh
	rng := mrrlrNewRNG(opts.Seed)

	switch opts.Style {
	case "compactor":
		mrrlrBuildCompactor(&subs, opts, rng)
	case "tandem":
		mrrlrBuildTandem(&subs, opts, rng)
	case "steamroller":
		mrrlrBuildSteamroller(&subs, opts, rng)
	default:
		return nil, mrrlrReport{}, fmt.Errorf("gen mesh roadroller: unsupported style %q", opts.Style)
	}

	// Measure natural bounds.
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := range subs {
		for _, p := range subs[i].pos {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
	if math.IsInf(bMin[1], 1) {
		return nil, mrrlrReport{}, errors.New("gen mesh roadroller: generated empty geometry")
	}

	natW := math.Max(bMax[0]-bMin[0], 1e-6)
	natH := math.Max(bMax[1]-bMin[1], 1e-6)
	natD := math.Max(bMax[2]-bMin[2], 1e-6)

	sx, sy, sz := mrrlrResolveScales(natW, natH, natD, opts.Width, opts.Height, opts.Depth)
	cx := (bMin[0] + bMax[0]) * 0.5
	cz := (bMin[2] + bMax[2]) * 0.5
	yOff := bMin[1]

	// Center X/Z, ground cleanly on y=0, and apply target scale.
	for i := range subs {
		for j := range subs[i].pos {
			p := subs[i].pos[j]
			subs[i].pos[j] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - yOff) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			if math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6 {
				n := subs[i].norm[j]
				nx := float64(n.X) / sx
				ny := float64(n.Y) / sy
				nz := float64(n.Z) / sz
				nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if nl > 1e-12 {
					subs[i].norm[j] = math3d.Vec3{
						X: float32(nx / nl),
						Y: float32(ny / nl),
						Z: float32(nz / nl),
					}
				}
			}
		}
	}

	mats := mrrlrBuildMaterials(opts.Style, opts.Lit)
	var parts []scenemodel.Part
	var matNames []string
	totalVerts := 0
	totalTris := 0
	hasEmissive := false
	outMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	outMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for i := range subs {
		if len(subs[i].idx) == 0 {
			continue
		}
		m := subs[i].toMesh()
		slot := uint32(len(parts))
		mat := mats[i]
		if mat.Emissive.X > 0 || mat.Emissive.Y > 0 || mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       m,
			MeshID:     slot,
			MaterialID: slot,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
		totalVerts += len(m.Positions)
		totalTris += len(m.Indices) / 3
		for _, v := range m.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < outMin[0] {
				outMin[0] = x
			}
			if y < outMin[1] {
				outMin[1] = y
			}
			if z < outMin[2] {
				outMin[2] = z
			}
			if x > outMax[0] {
				outMax[0] = x
			}
			if y > outMax[1] {
				outMax[1] = y
			}
			if z > outMax[2] {
				outMax[2] = z
			}
		}
	}

	root := scene3d.NewNode("main")
	nodeName := "roadroller_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mrrlrReport{}, fmt.Errorf("gen mesh roadroller: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	cleanMin := mrrlrCleanVec3(outMin)
	cleanMax := mrrlrCleanVec3(outMax)
	rep := mrrlrReport{
		Style:       opts.Style,
		Width:       mrrlrRound4(cleanMax[0] - cleanMin[0]),
		Depth:       mrrlrRound4(cleanMax[2] - cleanMin[2]),
		Height:      mrrlrRound4(cleanMax[1] - cleanMin[1]),
		Steer:       mrrlrRound4(opts.Steer),
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		HasEmissive: hasEmissive,
		BoundsMin:   cleanMin,
		BoundsMax:   cleanMax,
	}
	return built, rep, nil
}

func mrrlrResolveScales(natW, natH, natD, wantW, wantH, wantD float64) (float64, float64, float64) {
	sx, sy, sz := 1.0, 1.0, 1.0
	prod := 1.0
	cnt := 0
	if wantW > 0 {
		sx = wantW / natW
		prod *= sx
		cnt++
	}
	if wantH > 0 {
		sy = wantH / natH
		prod *= sy
		cnt++
	}
	if wantD > 0 {
		sz = wantD / natD
		prod *= sz
		cnt++
	}
	if cnt == 0 || cnt == 3 {
		return sx, sy, sz
	}
	fallback := math.Pow(prod, 1.0/float64(cnt))
	if wantW <= 0 {
		sx = fallback
	}
	if wantH <= 0 {
		sy = fallback
	}
	if wantD <= 0 {
		sz = fallback
	}
	return sx, sy, sz
}

func mrrlrWriteGLB(outPath string, opts mrrlrOptions) (mrrlrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrrlrReport{}, errors.New("gen mesh roadroller: output path is required")
	}

	built, rep, err := mrrlrBuild(opts)
	if err != nil {
		return mrrlrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrrlrReport{}, fmt.Errorf("gen mesh roadroller: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrrlrReport{}, fmt.Errorf("gen mesh roadroller: mkdir: %w", err)
	}
	if err := mrrlrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrrlrReport{}, fmt.Errorf("gen mesh roadroller: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mrrlrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshroadroller-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// ============================================================================
// Deterministic RNG & Math Helpers
// ============================================================================

type mrrlrRNG struct {
	state uint64
}

func mrrlrNewRNG(seed int64) *mrrlrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrrlrRNG{state: s}
}

func (r *mrrlrRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mrrlrRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mrrlrRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float01()*(hi-lo)
}

func (r *mrrlrRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

type mrrlrVec3 struct {
	x, y, z float64
}

func (v mrrlrVec3) add(o mrrlrVec3) mrrlrVec3 { return mrrlrVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mrrlrVec3) sub(o mrrlrVec3) mrrlrVec3 { return mrrlrVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mrrlrVec3) scale(s float64) mrrlrVec3 {
	return mrrlrVec3{v.x * s, v.y * s, v.z * s}
}
func (v mrrlrVec3) dot(o mrrlrVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mrrlrVec3) cross(o mrrlrVec3) mrrlrVec3 {
	return mrrlrVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mrrlrVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mrrlrVec3) norm() mrrlrVec3 {
	l := v.len()
	if l < 1e-12 {
		return mrrlrVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mrrlrRotX(v mrrlrVec3, ang float64) mrrlrVec3 {
	c, s := math.Cos(ang), math.Sin(ang)
	return mrrlrVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func mrrlrRotY(v mrrlrVec3, ang float64) mrrlrVec3 {
	c, s := math.Cos(ang), math.Sin(ang)
	return mrrlrVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mrrlrRotZ(v mrrlrVec3, ang float64) mrrlrVec3 {
	c, s := math.Cos(ang), math.Sin(ang)
	return mrrlrVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

// mrrlrXform applies Euler XYZ rotation followed by translation.
type mrrlrXform struct {
	rx, ry, rz float64
	offset     mrrlrVec3
}

func (xf mrrlrXform) point(v mrrlrVec3) mrrlrVec3 {
	p := v
	if xf.rx != 0 {
		p = mrrlrRotX(p, xf.rx)
	}
	if xf.ry != 0 {
		p = mrrlrRotY(p, xf.ry)
	}
	if xf.rz != 0 {
		p = mrrlrRotZ(p, xf.rz)
	}
	return p.add(xf.offset)
}

func (xf mrrlrXform) dir(v mrrlrVec3) mrrlrVec3 {
	p := v
	if xf.rx != 0 {
		p = mrrlrRotX(p, xf.rx)
	}
	if xf.ry != 0 {
		p = mrrlrRotY(p, xf.ry)
	}
	if xf.rz != 0 {
		p = mrrlrRotZ(p, xf.rz)
	}
	return p.norm()
}

func mrrlrRound4(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}

func mrrlrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mrrlrRound4(v[0]), mrrlrRound4(v[1]), mrrlrRound4(v[2])}
}

// ============================================================================
// Submesh & Procedural Primitives
// ============================================================================

type mrrlrSubmesh struct {
	pos  []math3d.Vec3
	norm []math3d.Vec3
	uv   []math3d.Vec2
	idx  []uint32
}

func (s *mrrlrSubmesh) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: s.pos,
		Normals:   s.norm,
		UVs:       s.uv,
		Indices:   s.idx,
	})
}

func (s *mrrlrSubmesh) addVert(p, n mrrlrVec3, u, v float64) uint32 {
	nn := n.norm()
	id := uint32(len(s.pos))
	s.pos = append(s.pos, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.norm = append(s.norm, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uv = append(s.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (s *mrrlrSubmesh) addFlatTri(a, b, c mrrlrVec3, ua, va, ub, vb, uc, vc float64) {
	n := b.sub(a).cross(c.sub(a))
	if n.len() < 1e-12 {
		return
	}
	nn := n.norm()
	ia := s.addVert(a, nn, ua, va)
	ib := s.addVert(b, nn, ub, vb)
	ic := s.addVert(c, nn, uc, vc)
	s.idx = append(s.idx, ia, ib, ic)
}

func (s *mrrlrSubmesh) addQuad(a, b, c, d mrrlrVec3, u0, v0, u1, v1 float64) {
	n := b.sub(a).cross(c.sub(a))
	if n.len() < 1e-12 {
		n = c.sub(a).cross(d.sub(a))
	}
	if n.len() < 1e-12 {
		return
	}
	nn := n.norm()
	ia := s.addVert(a, nn, u0, v0)
	ib := s.addVert(b, nn, u1, v0)
	ic := s.addVert(c, nn, u1, v1)
	id := s.addVert(d, nn, u0, v1)
	s.idx = append(s.idx, ia, ib, ic, ia, ic, id)
}

func (s *mrrlrSubmesh) addBoxX(center, size mrrlrVec3, xf mrrlrXform) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	corners := [8]mrrlrVec3{
		xf.point(mrrlrVec3{center.x - hx, center.y - hy, center.z - hz}), // 0: ---
		xf.point(mrrlrVec3{center.x + hx, center.y - hy, center.z - hz}), // 1: +--
		xf.point(mrrlrVec3{center.x + hx, center.y + hy, center.z - hz}), // 2: ++-
		xf.point(mrrlrVec3{center.x - hx, center.y + hy, center.z - hz}), // 3: -+-
		xf.point(mrrlrVec3{center.x - hx, center.y - hy, center.z + hz}), // 4: --+
		xf.point(mrrlrVec3{center.x + hx, center.y - hy, center.z + hz}), // 5: +-+
		xf.point(mrrlrVec3{center.x + hx, center.y + hy, center.z + hz}), // 6: +++
		xf.point(mrrlrVec3{center.x - hx, center.y + hy, center.z + hz}), // 7: -++
	}
	// Front (+Z), Back (-Z), Right (+X), Left (-X), Top (+Y), Bottom (-Y)
	s.addQuad(corners[4], corners[5], corners[6], corners[7], 0, 0, 1, 1)
	s.addQuad(corners[1], corners[0], corners[3], corners[2], 0, 0, 1, 1)
	s.addQuad(corners[5], corners[1], corners[2], corners[6], 0, 0, 1, 1)
	s.addQuad(corners[0], corners[4], corners[7], corners[3], 0, 0, 1, 1)
	s.addQuad(corners[7], corners[6], corners[2], corners[3], 0, 0, 1, 1)
	s.addQuad(corners[0], corners[1], corners[5], corners[4], 0, 0, 1, 1)
}

func (s *mrrlrSubmesh) addBox(center, size mrrlrVec3) {
	s.addBoxX(center, size, mrrlrXform{})
}

// addCylinderYX builds a smooth-sided cylinder/frustum aligned along local Y.
func (s *mrrlrSubmesh) addCylinderYX(center mrrlrVec3, rBot, rTop, height float64, segs int, capBot, capTop bool, xf mrrlrXform) {
	if segs < 3 {
		segs = 3
	}
	hy := height * 0.5
	slope := (rBot - rTop) / math.Max(height, 1e-6)
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pB0 := xf.point(mrrlrVec3{center.x + c0*rBot, center.y - hy, center.z + s0*rBot})
		pB1 := xf.point(mrrlrVec3{center.x + c1*rBot, center.y - hy, center.z + s1*rBot})
		pT0 := xf.point(mrrlrVec3{center.x + c0*rTop, center.y + hy, center.z + s0*rTop})
		pT1 := xf.point(mrrlrVec3{center.x + c1*rTop, center.y + hy, center.z + s1*rTop})

		n0 := xf.dir(mrrlrVec3{c0, slope, s0})
		n1 := xf.dir(mrrlrVec3{c1, slope, s1})
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		iB0 := s.addVert(pB0, n0, u0, 0)
		iB1 := s.addVert(pB1, n1, u1, 0)
		iT1 := s.addVert(pT1, n1, u1, 1)
		iT0 := s.addVert(pT0, n0, u0, 1)
		s.idx = append(s.idx, iB1, iB0, iT0, iB1, iT0, iT1)
	}
	if capTop && rTop > 1e-6 {
		topC := xf.point(mrrlrVec3{center.x, center.y + hy, center.z})
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := xf.point(mrrlrVec3{center.x + math.Cos(a0)*rTop, center.y + hy, center.z + math.Sin(a0)*rTop})
			p1 := xf.point(mrrlrVec3{center.x + math.Cos(a1)*rTop, center.y + hy, center.z + math.Sin(a1)*rTop})
			s.addFlatTri(topC, p1, p0, 0.5, 0.5, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		}
	}
	if capBot && rBot > 1e-6 {
		botC := xf.point(mrrlrVec3{center.x, center.y - hy, center.z})
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := xf.point(mrrlrVec3{center.x + math.Cos(a0)*rBot, center.y - hy, center.z + math.Sin(a0)*rBot})
			p1 := xf.point(mrrlrVec3{center.x + math.Cos(a1)*rBot, center.y - hy, center.z + math.Sin(a1)*rBot})
			s.addFlatTri(botC, p0, p1, 0.5, 0.5, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		}
	}
}

// addCylinderXX builds a smooth-sided cylinder/frustum aligned along local X (drums, wheels, axles).
func (s *mrrlrSubmesh) addCylinderXX(center mrrlrVec3, rLeft, rRight, length float64, segs int, capLeft, capRight bool, xf mrrlrXform) {
	if segs < 3 {
		segs = 3
	}
	hx := length * 0.5
	slope := (rLeft - rRight) / math.Max(length, 1e-6)
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pL0 := xf.point(mrrlrVec3{center.x - hx, center.y + c0*rLeft, center.z + s0*rLeft})
		pL1 := xf.point(mrrlrVec3{center.x - hx, center.y + c1*rLeft, center.z + s1*rLeft})
		pR0 := xf.point(mrrlrVec3{center.x + hx, center.y + c0*rRight, center.z + s0*rRight})
		pR1 := xf.point(mrrlrVec3{center.x + hx, center.y + c1*rRight, center.z + s1*rRight})

		n0 := xf.dir(mrrlrVec3{slope, c0, s0})
		n1 := xf.dir(mrrlrVec3{slope, c1, s1})
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		iL0 := s.addVert(pL0, n0, u0, 0)
		iL1 := s.addVert(pL1, n1, u1, 0)
		iR1 := s.addVert(pR1, n1, u1, 1)
		iR0 := s.addVert(pR0, n0, u0, 1)
		// CCW outward: (L1-L0) x (R0-L0) = +radial
		s.idx = append(s.idx, iL0, iL1, iR1, iL0, iR1, iR0)
	}
	if capRight && rRight > 1e-6 {
		rightC := xf.point(mrrlrVec3{center.x + hx, center.y, center.z})
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := xf.point(mrrlrVec3{center.x + hx, center.y + math.Cos(a0)*rRight, center.z + math.Sin(a0)*rRight})
			p1 := xf.point(mrrlrVec3{center.x + hx, center.y + math.Cos(a1)*rRight, center.z + math.Sin(a1)*rRight})
			s.addFlatTri(rightC, p0, p1, 0.5, 0.5, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		}
	}
	if capLeft && rLeft > 1e-6 {
		leftC := xf.point(mrrlrVec3{center.x - hx, center.y, center.z})
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := xf.point(mrrlrVec3{center.x - hx, center.y + math.Cos(a0)*rLeft, center.z + math.Sin(a0)*rLeft})
			p1 := xf.point(mrrlrVec3{center.x - hx, center.y + math.Cos(a1)*rLeft, center.z + math.Sin(a1)*rLeft})
			s.addFlatTri(leftC, p1, p0, 0.5, 0.5, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		}
	}
}

// addCylinderZX builds a smooth-sided cylinder/frustum aligned along local Z (boiler, headlamps, rams).
func (s *mrrlrSubmesh) addCylinderZX(center mrrlrVec3, rBack, rFront, length float64, segs int, capBack, capFront bool, xf mrrlrXform) {
	if segs < 3 {
		segs = 3
	}
	hz := length * 0.5
	slope := (rBack - rFront) / math.Max(length, 1e-6)
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pB0 := xf.point(mrrlrVec3{center.x + c0*rBack, center.y + s0*rBack, center.z - hz})
		pB1 := xf.point(mrrlrVec3{center.x + c1*rBack, center.y + s1*rBack, center.z - hz})
		pF0 := xf.point(mrrlrVec3{center.x + c0*rFront, center.y + s0*rFront, center.z + hz})
		pF1 := xf.point(mrrlrVec3{center.x + c1*rFront, center.y + s1*rFront, center.z + hz})

		n0 := xf.dir(mrrlrVec3{c0, s0, slope})
		n1 := xf.dir(mrrlrVec3{c1, s1, slope})
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		iB0 := s.addVert(pB0, n0, u0, 0)
		iB1 := s.addVert(pB1, n1, u1, 0)
		iF1 := s.addVert(pF1, n1, u1, 1)
		iF0 := s.addVert(pF0, n0, u0, 1)
		s.idx = append(s.idx, iB0, iB1, iF1, iB0, iF1, iF0)
	}
	if capFront && rFront > 1e-6 {
		frontC := xf.point(mrrlrVec3{center.x, center.y, center.z + hz})
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := xf.point(mrrlrVec3{center.x + math.Cos(a0)*rFront, center.y + math.Sin(a0)*rFront, center.z + hz})
			p1 := xf.point(mrrlrVec3{center.x + math.Cos(a1)*rFront, center.y + math.Sin(a1)*rFront, center.z + hz})
			s.addFlatTri(frontC, p0, p1, 0.5, 0.5, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		}
	}
	if capBack && rBack > 1e-6 {
		backC := xf.point(mrrlrVec3{center.x, center.y, center.z - hz})
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := xf.point(mrrlrVec3{center.x + math.Cos(a0)*rBack, center.y + math.Sin(a0)*rBack, center.z - hz})
			p1 := xf.point(mrrlrVec3{center.x + math.Cos(a1)*rBack, center.y + math.Sin(a1)*rBack, center.z - hz})
			s.addFlatTri(backC, p1, p0, 0.5, 0.5, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		}
	}
}

// addRingXX builds a hollow cylindrical band aligned along local X (spoked wheel rims, flywheels).
func (s *mrrlrSubmesh) addRingXX(center mrrlrVec3, rIn, rOut, width float64, segs int, xf mrrlrXform) {
	if segs < 6 {
		segs = 6
	}
	hx := width * 0.5
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		oL0 := xf.point(mrrlrVec3{center.x - hx, center.y + c0*rOut, center.z + s0*rOut})
		oL1 := xf.point(mrrlrVec3{center.x - hx, center.y + c1*rOut, center.z + s1*rOut})
		oR0 := xf.point(mrrlrVec3{center.x + hx, center.y + c0*rOut, center.z + s0*rOut})
		oR1 := xf.point(mrrlrVec3{center.x + hx, center.y + c1*rOut, center.z + s1*rOut})

		iL0 := xf.point(mrrlrVec3{center.x - hx, center.y + c0*rIn, center.z + s0*rIn})
		iL1 := xf.point(mrrlrVec3{center.x - hx, center.y + c1*rIn, center.z + s1*rIn})
		iR0 := xf.point(mrrlrVec3{center.x + hx, center.y + c0*rIn, center.z + s0*rIn})
		iR1 := xf.point(mrrlrVec3{center.x + hx, center.y + c1*rIn, center.z + s1*rIn})

		// Outer curved face
		nO0 := xf.dir(mrrlrVec3{0, c0, s0})
		nO1 := xf.dir(mrrlrVec3{0, c1, s1})
		voL0 := s.addVert(oL0, nO0, u0, 0)
		voL1 := s.addVert(oL1, nO1, u1, 0)
		voR1 := s.addVert(oR1, nO1, u1, 1)
		voR0 := s.addVert(oR0, nO0, u0, 1)
		s.idx = append(s.idx, voL0, voL1, voR1, voL0, voR1, voR0)

		// Inner curved face (inward normal)
		nI0 := xf.dir(mrrlrVec3{0, -c0, -s0})
		nI1 := xf.dir(mrrlrVec3{0, -c1, -s1})
		viL0 := s.addVert(iL0, nI0, u0, 0)
		viL1 := s.addVert(iL1, nI1, u1, 0)
		viR1 := s.addVert(iR1, nI1, u1, 1)
		viR0 := s.addVert(iR0, nI0, u0, 1)
		s.idx = append(s.idx, viL0, viR1, viL1, viL0, viR0, viR1)

		// Right annular side (+X)
		s.addQuad(iR0, oR0, oR1, iR1, u0, 0, u1, 1)
		// Left annular side (-X)
		s.addQuad(oL0, iL0, iL1, oL1, u0, 0, u1, 1)
	}
}

// addTubeSegment builds a capped cylindrical strut connecting point a to point b in world space.
func (s *mrrlrSubmesh) addTubeSegment(a, b mrrlrVec3, radius float64, segs int) {
	axis := b.sub(a)
	length := axis.len()
	if length < 1e-6 || radius < 1e-6 {
		return
	}
	if segs < 5 {
		segs = 5
	}
	dir := axis.scale(1.0 / length)
	up := mrrlrVec3{0, 1, 0}
	if math.Abs(dir.dot(up)) > 0.95 {
		up = mrrlrVec3{1, 0, 0}
	}
	uAxis := up.cross(dir).norm()
	vAxis := dir.cross(uAxis).norm()

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		n0 := uAxis.scale(c0).add(vAxis.scale(s0)).norm()
		n1 := uAxis.scale(c1).add(vAxis.scale(s1)).norm()
		pA0 := a.add(n0.scale(radius))
		pA1 := a.add(n1.scale(radius))
		pB0 := b.add(n0.scale(radius))
		pB1 := b.add(n1.scale(radius))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		iA0 := s.addVert(pA0, n0, u0, 0)
		iA1 := s.addVert(pA1, n1, u1, 0)
		iB1 := s.addVert(pB1, n1, u1, 1)
		iB0 := s.addVert(pB0, n0, u0, 1)
		// (pA1-pA0) is along tangent, (pB0-pA0) is along dir; tangent x dir = +n0
		s.idx = append(s.idx, iA0, iA1, iB1, iA0, iB1, iB0)

		s.addFlatTri(b, pB0, pB1, 0.5, 0.5, 0.5+0.5*c0, 0.5+0.5*s0, 0.5+0.5*c1, 0.5+0.5*s1)
		s.addFlatTri(a, pA1, pA0, 0.5, 0.5, 0.5+0.5*c1, 0.5+0.5*s1, 0.5+0.5*c0, 0.5+0.5*s0)
	}
}

// ============================================================================
// Shared Mechanical Sub-Assemblies
// ============================================================================

// mrrlrAddCompactorDrum adds a solid steel vibratory compactor drum with beveled rims,
// recessed end-plates, central vibratory motor hub, and bolted drive ring.
func mrrlrAddCompactorDrum(subs *[mrrlrMatCount]mrrlrSubmesh, center mrrlrVec3, radius, width float64, bolts int, xf mrrlrXform) {
	drum := &subs[mrrlrMatDrumSteel]
	dark := &subs[mrrlrMatDarkSteel]
	body := &subs[mrrlrMatBody]
	chr := &subs[mrrlrMatChrome]

	// Main burnished steel cylinder with slight chamfered rim shoulders.
	bevel := math.Min(0.055, width*0.04)
	coreW := width - bevel*2
	drum.addCylinderXX(center, radius, radius, coreW, 32, false, false, xf)
	drum.addCylinderXX(mrrlrVec3{center.x - coreW*0.5 - bevel*0.5, center.y, center.z}, radius*0.955, radius, bevel, 32, true, false, xf)
	drum.addCylinderXX(mrrlrVec3{center.x + coreW*0.5 + bevel*0.5, center.y, center.z}, radius, radius*0.955, bevel, 32, false, true, xf)

	// Recessed inner dark-steel end-plates & painted eccentric vibratory hubs.
	for _, side := range []float64{-1, 1} {
		endX := center.x + side*(width*0.5+0.012)
		dark.addCylinderXX(mrrlrVec3{endX, center.y, center.z}, radius*0.72, radius*0.72, 0.032, 24, true, true, xf)
		body.addCylinderXX(mrrlrVec3{center.x + side*(width*0.5+0.045), center.y, center.z}, radius*0.34, radius*0.34, 0.075, 18, true, true, xf)
		dark.addCylinderXX(mrrlrVec3{center.x + side*(width*0.5+0.085), center.y, center.z}, radius*0.18, radius*0.18, 0.06, 14, true, true, xf)

		// Ring of chrome drive bolts on each drum end-plate.
		boltR := radius * 0.56
		for i := 0; i < bolts; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(bolts)
			by := center.y + math.Cos(a)*boltR
			bz := center.z + math.Sin(a)*boltR
			chr.addCylinderXX(mrrlrVec3{center.x + side*(width*0.5+0.030), by, bz}, 0.020, 0.020, 0.022, 6, true, true, xf)
		}
	}
}

// mrrlrAddLuggedTire adds a deep-tread matte black heavy equipment tire resting at y=0.
func mrrlrAddLuggedTire(subs *[mrrlrMatCount]mrrlrSubmesh, center mrrlrVec3, outerR, width float64, lugs int, xf mrrlrXform) {
	rub := &subs[mrrlrMatRubber]
	body := &subs[mrrlrMatBody]
	dark := &subs[mrrlrMatDarkSteel]
	chr := &subs[mrrlrMatChrome]

	lugH := 0.042
	carcassR := outerR - lugH
	sidewallW := width * 0.84

	// Tire carcass & beveled shoulders.
	rub.addCylinderXX(center, carcassR, carcassR, sidewallW, 28, false, false, xf)
	shoulderW := (width - sidewallW) * 0.5
	rub.addCylinderXX(mrrlrVec3{center.x - sidewallW*0.5 - shoulderW*0.5, center.y, center.z}, carcassR*0.84, carcassR, shoulderW, 28, true, false, xf)
	rub.addCylinderXX(mrrlrVec3{center.x + sidewallW*0.5 + shoulderW*0.5, center.y, center.z}, carcassR, carcassR*0.84, shoulderW, 28, false, true, xf)

	// Deep alternating chevron tread lugs around the circumference.
	for i := 0; i < lugs; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(lugs)
		// Radial position so outer surface of lug sits at outerR.
		rMid := carcassR + lugH*0.42

		for _, halfSide := range []float64{-1, 1} {
			// Offset each half-chevron slightly in phase for authentic traction tread.
			phase := a + halfSide*0.09
			ly := center.y + math.Cos(phase)*rMid
			lz := center.z + math.Sin(phase)*rMid
			lugXF := mrrlrXform{
				rx:     phase,
				ry:     xf.ry,
				offset: xf.point(mrrlrVec3{center.x + halfSide*width*0.21, ly, lz}),
			}
			rub.addBoxX(mrrlrVec3{}, mrrlrVec3{width * 0.40, lugH, 0.085}, lugXF)
		}
	}

	// Painted steel wheel rim, dark brake drum, and chrome lug nuts.
	rimR := carcassR * 0.56
	body.addCylinderXX(center, rimR, rimR, width*0.92, 20, true, true, xf)
	dark.addCylinderXX(center, rimR*0.52, rimR*0.52, width*0.98, 16, true, true, xf)
	for _, side := range []float64{-1, 1} {
		for i := 0; i < 8; i++ {
			a := 2.0 * math.Pi * float64(i) / 8.0
			chr.addCylinderXX(
				mrrlrVec3{center.x + side*(width*0.48), center.y + math.Cos(a)*rimR*0.72, center.z + math.Sin(a)*rimR*0.72},
				0.022, 0.022, 0.032, 6, true, true, xf,
			)
		}
	}
}

// mrrlrAddOperatorStation adds the raised operator seat, steering console, and control levers.
func mrrlrAddOperatorStation(subs *[mrrlrMatCount]mrrlrSubmesh, deckY, seatZ float64) {
	dark := &subs[mrrlrMatDarkSteel]
	rub := &subs[mrrlrMatRubber]
	acc := &subs[mrrlrMatAccent]
	chr := &subs[mrrlrMatChrome]

	// Suspension pedestal & cushioned high-back seat.
	dark.addBox(mrrlrVec3{0, deckY + 0.16, seatZ}, mrrlrVec3{0.34, 0.30, 0.36})
	rub.addBox(mrrlrVec3{0, deckY + 0.34, seatZ + 0.02}, mrrlrVec3{0.48, 0.10, 0.46})
	rub.addBoxX(mrrlrVec3{0, 0, 0}, mrrlrVec3{0.46, 0.54, 0.10}, mrrlrXform{
		rx:     -0.14,
		offset: mrrlrVec3{0, deckY + 0.62, seatZ - 0.18},
	})
	// Armrests.
	for _, side := range []float64{-1, 1} {
		rub.addBox(mrrlrVec3{side * 0.27, deckY + 0.52, seatZ + 0.02}, mrrlrVec3{0.07, 0.06, 0.36})
	}

	// Instrument console & tilted steering column in front of the seat.
	consZ := seatZ + 0.66
	acc.addBox(mrrlrVec3{0, deckY + 0.38, consZ}, mrrlrVec3{0.64, 0.72, 0.28})
	dark.addBoxX(mrrlrVec3{}, mrrlrVec3{0.58, 0.18, 0.22}, mrrlrXform{
		rx:     0.42,
		offset: mrrlrVec3{0, deckY + 0.76, consZ - 0.02},
	})
	// Tilted steering shaft & steering wheel.
	colBase := mrrlrVec3{0, deckY + 0.62, consZ - 0.04}
	colTop := mrrlrVec3{0, deckY + 0.96, consZ - 0.24}
	dark.addTubeSegment(colBase, colTop, 0.032, 10)
	wheelXF := mrrlrXform{rx: 0.54, offset: colTop}
	rub.addCylinderYX(mrrlrVec3{}, 0.19, 0.19, 0.036, 18, true, true, wheelXF)
	dark.addCylinderYX(mrrlrVec3{0, 0.008, 0}, 0.14, 0.14, 0.040, 14, true, true, wheelXF)
	chr.addCylinderYX(mrrlrVec3{0, 0.015, 0}, 0.045, 0.045, 0.042, 12, true, true, wheelXF)

	// Right-side propulsion throttle lever & chrome handle.
	acc.addBox(mrrlrVec3{0.38, deckY + 0.44, seatZ + 0.24}, mrrlrVec3{0.14, 0.22, 0.26})
	chr.addTubeSegment(mrrlrVec3{0.38, deckY + 0.54, seatZ + 0.24}, mrrlrVec3{0.38, deckY + 0.78, seatZ + 0.32}, 0.014, 8)
	rub.addCylinderYX(mrrlrVec3{0.38, deckY + 0.80, seatZ + 0.33}, 0.028, 0.026, 0.08, 10, true, true, mrrlrXform{rx: 0.3})
}

// mrrlrAddROPSCanopy builds a heavy 4-post steel ROPS canopy cage with work floodlights and amber roof beacon.
func mrrlrAddROPSCanopy(subs *[mrrlrMatCount]mrrlrSubmesh, deckY, roofY, halfW, zBack, zFront float64) {
	dark := &subs[mrrlrMatDarkSteel]
	body := &subs[mrrlrMatBody]
	light := &subs[mrrlrMatHeadlight]
	beacon := &subs[mrrlrMatBeacon]

	// 4 heavy tubular steel corner posts (slight inward taper at top for ROPS silhouette).
	topW := halfW * 0.90
	for _, sx := range []float64{-1, 1} {
		// Rear vertical posts
		dark.addTubeSegment(mrrlrVec3{sx * halfW, deckY, zBack}, mrrlrVec3{sx * topW, roofY, zBack + 0.08}, 0.052, 10)
		// Front slightly raked posts
		dark.addTubeSegment(mrrlrVec3{sx * halfW, deckY, zFront}, mrrlrVec3{sx * topW, roofY, zFront - 0.14}, 0.046, 10)
		// Upper side rails
		dark.addTubeSegment(mrrlrVec3{sx * topW, roofY, zBack + 0.08}, mrrlrVec3{sx * topW, roofY, zFront - 0.14}, 0.044, 10)
		// Mid waist safety bars
		dark.addTubeSegment(mrrlrVec3{sx * halfW, deckY + 0.62, zBack}, mrrlrVec3{sx * halfW, deckY + 0.62, zFront}, 0.028, 8)
	}
	// Rear cross brace behind operator.
	dark.addTubeSegment(mrrlrVec3{-topW, roofY - 0.12, zBack + 0.08}, mrrlrVec3{topW, roofY - 0.12, zBack + 0.08}, 0.040, 10)

	// Canopy roof deck & painted sun visor lip.
	roofZ := (zBack + zFront) * 0.5
	roofLen := (zFront - zBack) + 0.18
	roofW := topW*2 + 0.24
	body.addBox(mrrlrVec3{0, roofY + 0.05, roofZ}, mrrlrVec3{roofW, 0.09, roofLen})
	dark.addBox(mrrlrVec3{0, roofY + 0.01, roofZ}, mrrlrVec3{roofW * 0.96, 0.05, roofLen * 0.96})

	// Twin front and twin rear overhead work floodlights.
	for _, sx := range []float64{-1, 1} {
		// Front work floodlights
		lx := sx * (topW * 0.72)
		lzF := roofZ + roofLen*0.5 + 0.03
		dark.addBox(mrrlrVec3{lx, roofY + 0.04, lzF - 0.02}, mrrlrVec3{0.16, 0.11, 0.10})
		light.addBox(mrrlrVec3{lx, roofY + 0.04, lzF + 0.035}, mrrlrVec3{0.13, 0.08, 0.02})
		// Rear work floodlights
		lzB := roofZ - roofLen*0.5 - 0.03
		dark.addBox(mrrlrVec3{lx, roofY + 0.04, lzB + 0.02}, mrrlrVec3{0.15, 0.10, 0.09})
		light.addBox(mrrlrVec3{lx, roofY + 0.04, lzB - 0.030}, mrrlrVec3{0.12, 0.075, 0.02})
	}

	// Top-mounted amber strobe warning beacon on stalk.
	beaconZ := roofZ - roofLen*0.26
	dark.addCylinderYX(mrrlrVec3{0, roofY + 0.16, beaconZ}, 0.032, 0.024, 0.14, 12, true, true, mrrlrXform{})
	dark.addCylinderYX(mrrlrVec3{0, roofY + 0.24, beaconZ}, 0.072, 0.072, 0.04, 16, true, true, mrrlrXform{})
	beacon.addCylinderYX(mrrlrVec3{0, roofY + 0.34, beaconZ}, 0.064, 0.054, 0.16, 18, true, true, mrrlrXform{})
}

// ============================================================================
// Style 1: Modern Single-Drum Vibratory Compactor ("compactor")
// ============================================================================

func mrrlrBuildCompactor(subs *[mrrlrMatCount]mrrlrSubmesh, opts mrrlrOptions, rng *mrrlrRNG) {
	body := &subs[mrrlrMatBody]
	dark := &subs[mrrlrMatDarkSteel]
	chr := &subs[mrrlrMatChrome]
	acc := &subs[mrrlrMatAccent]
	light := &subs[mrrlrMatHeadlight]

	steerRad := opts.Steer * math.Pi / 180.0
	pivotZ := 0.38
	frontXF := mrrlrXform{ry: steerRad, offset: mrrlrVec3{0, 0, pivotZ}}

	drumR := 0.72
	drumW := 2.04
	drumLocalZ := 1.48 // world Z = 1.86 when steer=0
	bolts := 10 + rng.intN(5)

	// --- Articulated Front Drum & Yoke Assembly ---
	mrrlrAddCompactorDrum(subs, mrrlrVec3{0, drumR, drumLocalZ}, drumR, drumW, bolts, frontXF)

	// Heavy Caterpillar-yellow wrap-around drum yoke (side cheeks + front bumper + rear crossbar).
	cheekX := drumW*0.5 + 0.13
	for _, side := range []float64{-1, 1} {
		// Thick side yoke arm wrapping the drum axle.
		body.addBoxX(mrrlrVec3{side * cheekX, drumR + 0.08, drumLocalZ - 0.12}, mrrlrVec3{0.14, 0.44, 1.86}, frontXF)
		// Bolted axle pillow-block housing.
		dark.addBoxX(mrrlrVec3{side * (cheekX + 0.04), drumR, drumLocalZ}, mrrlrVec3{0.12, 0.34, 0.34}, frontXF)
		// Diagonal reinforcement gusset forward to front bumper.
		body.addBoxX(mrrlrVec3{side * (cheekX - 0.02), drumR + 0.22, drumLocalZ + 0.74}, mrrlrVec3{0.12, 0.26, 0.42}, frontXF)
	}
	// Front heavy steel cross-beam bumper & rear yoke cross-beam.
	body.addBoxX(mrrlrVec3{0, drumR + 0.24, drumLocalZ + 0.88}, mrrlrVec3{drumW + 0.38, 0.28, 0.22}, frontXF)
	body.addBoxX(mrrlrVec3{0, drumR + 0.22, drumLocalZ - 0.92}, mrrlrVec3{drumW + 0.34, 0.32, 0.24}, frontXF)

	// Full-width steel scraper blades (front & rear of drum) with mounting brackets.
	for _, sz := range []float64{-1, 1} {
		bladeZ := drumLocalZ + sz*(drumR+0.08)
		dark.addBoxX(mrrlrVec3{0, drumR + 0.06, bladeZ}, mrrlrVec3{drumW * 0.98, 0.10, 0.045}, frontXF)
		for _, bx := range []float64{-0.72, 0, 0.72} {
			dark.addBoxX(mrrlrVec3{bx, drumR + 0.15, bladeZ + sz*0.08}, mrrlrVec3{0.07, 0.16, 0.16}, frontXF)
		}
	}

	// Front articulated tongue reaching back to center kingpin pivot (local z=0).
	body.addBoxX(mrrlrVec3{0, drumR + 0.16, 0.34}, mrrlrVec3{0.78, 0.36, 0.68}, frontXF)
	dark.addCylinderYX(mrrlrVec3{0, drumR + 0.16, 0.0}, 0.15, 0.15, 0.56, 16, true, true, frontXF)

	// Front lower work lamps on yoke corners.
	for _, sx := range []float64{-1, 1} {
		dark.addBoxX(mrrlrVec3{sx * 0.92, drumR + 0.42, drumLocalZ + 0.86}, mrrlrVec3{0.18, 0.12, 0.12}, frontXF)
		light.addBoxX(mrrlrVec3{sx * 0.92, drumR + 0.42, drumLocalZ + 0.93}, mrrlrVec3{0.14, 0.09, 0.02}, frontXF)
	}

	// --- Twin Hydraulic Steering Cylinders bridging rear chassis to articulated yoke ---
	for _, sx := range []float64{-1, 1} {
		rearPin := mrrlrVec3{sx * 0.54, drumR + 0.14, pivotZ - 0.46}
		frontPin := frontXF.point(mrrlrVec3{sx * 0.58, drumR + 0.14, 0.48})
		midPt := rearPin.add(frontPin.sub(rearPin).scale(0.56))
		dark.addTubeSegment(rearPin, midPt, 0.058, 12)
		chr.addTubeSegment(midPt, frontPin, 0.036, 10)
	}

	// --- Rear Chassis, Twin Lugged Drive Tires & Engine Hood ---
	tireR := 0.72
	tireW := 0.52
	rearAxleZ := -1.36
	lugs := 18 + rng.intN(5)

	// Rear heavy differential axle & chassis frame rails.
	dark.addCylinderXX(mrrlrVec3{0, tireR, rearAxleZ}, 0.16, 0.16, 1.56, 16, true, true, mrrlrXform{})
	for _, sx := range []float64{-1, 1} {
		mrrlrAddLuggedTire(subs, mrrlrVec3{sx * 0.78, tireR, rearAxleZ}, tireR, tireW, lugs, mrrlrXform{})
		// Chassis longitudinal rails & wheel mudguards.
		dark.addBox(mrrlrVec3{sx * 0.38, 0.86, -0.78}, mrrlrVec3{0.18, 0.34, 2.36})
		body.addBox(mrrlrVec3{sx * 0.82, 1.52, rearAxleZ + 0.08}, mrrlrVec3{0.58, 0.08, 0.96})
	}
	// Articulation clevis ears on rear frame.
	dark.addBox(mrrlrVec3{0, drumR + 0.36, pivotZ - 0.10}, mrrlrVec3{0.62, 0.10, 0.46})
	dark.addBox(mrrlrVec3{0, drumR - 0.04, pivotZ - 0.10}, mrrlrVec3{0.62, 0.10, 0.46})

	// Raised operator platform deck & side access ladders.
	deckY := 1.48
	dark.addBox(mrrlrVec3{0, deckY - 0.06, -0.30}, mrrlrVec3{1.56, 0.12, 1.42})
	for _, sx := range []float64{-1, 1} {
		// 3-step access ladder + grab rails
		for step := 0; step < 3; step++ {
			sy := 0.52 + float64(step)*0.30
			dark.addBox(mrrlrVec3{sx * 0.84, sy, -0.32}, mrrlrVec3{0.16, 0.035, 0.34})
		}
		dark.addTubeSegment(mrrlrVec3{sx * 0.88, 0.46, -0.50}, mrrlrVec3{sx * 0.84, deckY + 0.48, -0.50}, 0.022, 8)
		dark.addTubeSegment(mrrlrVec3{sx * 0.88, 0.46, -0.14}, mrrlrVec3{sx * 0.84, deckY + 0.48, -0.14}, 0.022, 8)
	}

	// Operator station & 4-post ROPS canopy cage.
	mrrlrAddOperatorStation(subs, deckY, -0.54)
	mrrlrAddROPSCanopy(subs, deckY, 2.86, 0.72, -0.96, 0.36)

	// Sloped Caterpillar-yellow rear engine hood & counterweight bumper.
	body.addBox(mrrlrVec3{0, 1.46, -1.68}, mrrlrVec3{1.22, 0.92, 1.38})
	body.addBoxX(mrrlrVec3{}, mrrlrVec3{1.18, 0.34, 1.24}, mrrlrXform{
		rx:     0.18,
		offset: mrrlrVec3{0, 1.98, -1.72},
	})
	// Heavy cast counterweight rear bumper.
	dark.addBox(mrrlrVec3{0, 0.82, -2.38}, mrrlrVec3{1.68, 0.44, 0.28})
	// Louvered radiator rear grille & side engine vents.
	acc.addBox(mrrlrVec3{0, 1.50, -2.38}, mrrlrVec3{0.94, 0.70, 0.05})
	for i := 0; i < 6; i++ {
		dark.addBox(mrrlrVec3{0, 1.22 + float64(i)*0.11, -2.41}, mrrlrVec3{0.86, 0.032, 0.03})
	}
	for _, sx := range []float64{-1, 1} {
		for i := 0; i < 4; i++ {
			dark.addBox(mrrlrVec3{sx * 0.62, 1.36 + float64(i)*0.12, -1.68}, mrrlrVec3{0.03, 0.04, 0.74})
		}
	}

	// Tall vertical chrome exhaust stack with muffler canister & curved rain-cap tip.
	exX, exZ := 0.46, -1.32
	dark.addCylinderYX(mrrlrVec3{exX, 2.02, exZ}, 0.095, 0.095, 0.44, 14, true, true, mrrlrXform{})
	chr.addCylinderYX(mrrlrVec3{exX, 2.66, exZ}, 0.052, 0.052, 0.92, 14, true, true, mrrlrXform{})
	chr.addCylinderYX(mrrlrVec3{}, 0.052, 0.048, 0.16, 12, true, true, mrrlrXform{rx: -0.65, offset: mrrlrVec3{exX, 3.14, exZ - 0.03}})
}

// ============================================================================
// Style 2: Double-Drum Tandem Asphalt Finisher Roller ("tandem")
// ============================================================================

func mrrlrBuildTandem(subs *[mrrlrMatCount]mrrlrSubmesh, opts mrrlrOptions, rng *mrrlrRNG) {
	body := &subs[mrrlrMatBody]
	dark := &subs[mrrlrMatDarkSteel]
	chr := &subs[mrrlrMatChrome]
	acc := &subs[mrrlrMatAccent]
	light := &subs[mrrlrMatHeadlight]

	steerRad := opts.Steer * math.Pi / 180.0
	pivotZ := 0.0
	frontXF := mrrlrXform{ry: steerRad, offset: mrrlrVec3{0, 0, pivotZ}}
	rearXF := mrrlrXform{}

	drumR := 0.60
	drumW := 1.72
	drumOffsetZ := 1.38
	bolts := 8 + rng.intN(5)

	// Helper closure for symmetric front/rear articulated tandem drum modules.
	buildDrumModule := func(localZ float64, dirSign float64, xf mrrlrXform) {
		mrrlrAddCompactorDrum(subs, mrrlrVec3{0, drumR, localZ}, drumR, drumW, bolts, xf)

		cheekX := drumW*0.5 + 0.11
		for _, side := range []float64{-1, 1} {
			body.addBoxX(mrrlrVec3{side * cheekX, drumR + 0.14, localZ - dirSign*0.14}, mrrlrVec3{0.12, 0.42, 1.72}, xf)
			dark.addBoxX(mrrlrVec3{side * (cheekX + 0.03), drumR, localZ}, mrrlrVec3{0.10, 0.28, 0.28}, xf)
		}
		// Outer bumper & inner pivot cross-beam.
		body.addBoxX(mrrlrVec3{0, drumR + 0.26, localZ + dirSign*0.76}, mrrlrVec3{drumW + 0.34, 0.26, 0.20}, xf)
		body.addBoxX(mrrlrVec3{0, drumR + 0.22, localZ - dirSign*0.78}, mrrlrVec3{drumW + 0.30, 0.28, 0.22}, xf)

		// Dual scraper bars & pressurized water-spray tank + spray bar over drum.
		for _, sz := range []float64{-1, 1} {
			dark.addBoxX(mrrlrVec3{0, drumR + 0.05, localZ + sz*(drumR+0.07)}, mrrlrVec3{drumW * 0.96, 0.08, 0.04}, xf)
		}
		// Water-spray manifold tube + nozzle tips.
		chr.addCylinderXX(mrrlrVec3{0, drumR + 0.56, localZ + dirSign*0.42}, 0.024, 0.024, drumW*0.92, 10, true, true, xf)
		for k := -3; k <= 3; k++ {
			dark.addCylinderYX(mrrlrVec3{float64(k) * 0.22, drumR + 0.50, localZ + dirSign*0.42}, 0.014, 0.010, 0.08, 8, true, true, xf)
		}
		// Pressurized poly water tank saddle perched above the drum yoke.
		acc.addBoxX(mrrlrVec3{0, drumR + 0.68, localZ + dirSign*0.04}, mrrlrVec3{1.16, 0.42, 0.86}, xf)
		body.addBoxX(mrrlrVec3{0, drumR + 0.92, localZ + dirSign*0.04}, mrrlrVec3{1.22, 0.08, 0.90}, xf)
		dark.addCylinderYX(mrrlrVec3{0.34, drumR + 0.99, localZ + dirSign*0.16}, 0.07, 0.07, 0.08, 12, true, true, xf)

		// Outer work headlamps.
		for _, sx := range []float64{-1, 1} {
			dark.addBoxX(mrrlrVec3{sx * 0.74, drumR + 0.42, localZ + dirSign*0.74}, mrrlrVec3{0.16, 0.11, 0.10}, xf)
			light.addBoxX(mrrlrVec3{sx * 0.74, drumR + 0.42, localZ + dirSign*0.80}, mrrlrVec3{0.13, 0.08, 0.02}, xf)
		}
	}

	// Front & rear matching asphalt drums.
	buildDrumModule(+drumOffsetZ, +1, frontXF)
	buildDrumModule(-drumOffsetZ, -1, rearXF)

	// Center articulation joint, tongues & dual hydraulic steering rams.
	body.addBoxX(mrrlrVec3{0, drumR + 0.24, 0.34}, mrrlrVec3{0.76, 0.34, 0.66}, frontXF)
	body.addBoxX(mrrlrVec3{0, drumR + 0.24, -0.34}, mrrlrVec3{0.76, 0.34, 0.66}, rearXF)
	dark.addCylinderYX(mrrlrVec3{0, drumR + 0.24, 0.0}, 0.16, 0.16, 0.56, 16, true, true, rearXF)
	for _, sx := range []float64{-1, 1} {
		rearPin := mrrlrVec3{sx * 0.52, drumR + 0.20, -0.44}
		frontPin := frontXF.point(mrrlrVec3{sx * 0.52, drumR + 0.20, 0.44})
		midPt := rearPin.add(frontPin.sub(rearPin).scale(0.54))
		dark.addTubeSegment(rearPin, midPt, 0.052, 12)
		chr.addTubeSegment(midPt, frontPin, 0.032, 10)
	}

	// Elevated center-rear operator deck & side engine cowling.
	deckY := 1.46
	dark.addBox(mrrlrVec3{0, deckY - 0.06, -0.36}, mrrlrVec3{1.52, 0.12, 1.38})
	// Compact mid-chassis diesel engine bay beneath operator deck.
	body.addBox(mrrlrVec3{0, 1.12, -0.44}, mrrlrVec3{1.12, 0.56, 1.10})
	for _, sx := range []float64{-1, 1} {
		// Access steps on both sides.
		dark.addBox(mrrlrVec3{sx * 0.82, 0.72, -0.20}, mrrlrVec3{0.16, 0.035, 0.34})
		dark.addBox(mrrlrVec3{sx * 0.82, 1.08, -0.20}, mrrlrVec3{0.16, 0.035, 0.34})
		// Side engine grille louvers.
		for i := 0; i < 3; i++ {
			dark.addBox(mrrlrVec3{sx * 0.57, 1.00 + float64(i)*0.11, -0.44}, mrrlrVec3{0.03, 0.038, 0.64})
		}
	}

	// Operator station & 4-post ROPS canopy arch.
	mrrlrAddOperatorStation(subs, deckY, -0.58)
	mrrlrAddROPSCanopy(subs, deckY, 2.78, 0.68, -1.00, 0.28)

	// Side-mounted vertical chrome exhaust stack.
	exX, exZ := -0.58, -0.92
	dark.addCylinderYX(mrrlrVec3{exX, 1.62, exZ}, 0.075, 0.075, 0.36, 12, true, true, mrrlrXform{})
	chr.addCylinderYX(mrrlrVec3{exX, 2.34, exZ}, 0.044, 0.044, 1.10, 12, true, true, mrrlrXform{})
	chr.addCylinderYX(mrrlrVec3{}, 0.044, 0.040, 0.14, 10, true, true, mrrlrXform{rx: -0.60, offset: mrrlrVec3{exX, 2.91, exZ - 0.025}})
}

// ============================================================================
// Style 3: Vintage Victorian Coal-Fired Steamroller ("steamroller")
// ============================================================================

func mrrlrBuildSteamroller(subs *[mrrlrMatCount]mrrlrSubmesh, opts mrrlrOptions, rng *mrrlrRNG) {
	body := &subs[mrrlrMatBody]
	drum := &subs[mrrlrMatDrumSteel]
	dark := &subs[mrrlrMatDarkSteel]
	brass := &subs[mrrlrMatChrome]
	trim := &subs[mrrlrMatAccent]
	rub := &subs[mrrlrMatRubber]
	light := &subs[mrrlrMatHeadlight]
	glow := &subs[mrrlrMatBeacon]

	steerRad := opts.Steer * math.Pi / 180.0
	frontPivotZ := 1.56
	frontXF := mrrlrXform{ry: steerRad, offset: mrrlrVec3{0, 0, frontPivotZ}}

	// --- Steerable Wide Split Front Iron Roller & Gooseneck Fork ---
	frontR := 0.56
	halfRollW := 0.56
	// Split twin front rollers separated by a tiny center gap for easier steering.
	for _, side := range []float64{-1, 1} {
		cx := side * (halfRollW*0.5 + 0.025)
		drum.addCylinderXX(mrrlrVec3{cx, frontR, 0}, frontR, frontR, halfRollW, 30, true, true, frontXF)
		// Decorative recessed iron side web & brass hub boss.
		dark.addCylinderXX(mrrlrVec3{cx, frontR, 0}, frontR*0.66, frontR*0.66, halfRollW+0.02, 20, true, true, frontXF)
		brass.addCylinderXX(mrrlrVec3{side * (halfRollW + 0.04), frontR, 0}, 0.10, 0.10, 0.08, 12, true, true, frontXF)
	}
	// Heavy cast-iron axle through split front rolls.
	dark.addCylinderXX(mrrlrVec3{0, frontR, 0}, 0.075, 0.075, 1.38, 14, true, true, frontXF)

	// Arched cast-iron front roller fork straddling the drum.
	forkX := halfRollW + 0.11
	for _, side := range []float64{-1, 1} {
		dark.addBoxX(mrrlrVec3{side * forkX, frontR + 0.34, 0}, mrrlrVec3{0.09, 0.80, 0.18}, frontXF)
		dark.addBoxX(mrrlrVec3{side * forkX, frontR, 0}, mrrlrVec3{0.12, 0.24, 0.24}, frontXF)
	}
	// Heavy arched fork crown beam & vertical kingpin turret.
	dark.addBoxX(mrrlrVec3{0, frontR + 0.72, 0}, mrrlrVec3{forkX*2 + 0.14, 0.14, 0.22}, frontXF)
	dark.addCylinderYX(mrrlrVec3{0, frontR + 0.88, 0}, 0.16, 0.14, 0.26, 16, true, true, frontXF)
	// Front & rear iron scraper bars on the fork.
	for _, sz := range []float64{-1, 1} {
		dark.addBoxX(mrrlrVec3{0, frontR + 0.12, sz * (frontR + 0.06)}, mrrlrVec3{halfRollW*2 + 0.14, 0.07, 0.035}, frontXF)
	}
	// Steering chain quadrant lugs on fork sides.
	for _, side := range []float64{-1, 1} {
		brass.addCylinderYX(mrrlrVec3{side * (forkX + 0.05), frontR + 0.44, -0.14}, 0.035, 0.035, 0.10, 10, true, true, frontXF)
	}

	// --- Large Spoked Cast-Iron Rear Drive Wheels (resting at y=0) ---
	rearR := 0.84
	rearRimW := 0.40
	rearZ := -1.28
	rearX := 0.84
	spokes := 10 + rng.intN(3)*2 // 10, 12, or 14 spokes

	// Rear main drive axle.
	dark.addCylinderXX(mrrlrVec3{0, rearR, rearZ}, 0.11, 0.11, rearX*2+0.26, 16, true, true, mrrlrXform{})
	for _, side := range []float64{-1, 1} {
		wx := side * rearX
		// Heavy forged iron outer tire band & inner crimson-painted rim flange.
		drum.addRingXX(mrrlrVec3{wx, rearR, rearZ}, rearR-0.085, rearR, rearRimW, 32, mrrlrXform{})
		trim.addRingXX(mrrlrVec3{wx, rearR, rearZ}, rearR-0.13, rearR-0.085, rearRimW*0.72, 32, mrrlrXform{})
		// Central cast hub & polished brass end-cap.
		trim.addCylinderXX(mrrlrVec3{wx, rearR, rearZ}, 0.20, 0.20, rearRimW*0.86, 18, true, true, mrrlrXform{})
		brass.addCylinderXX(mrrlrVec3{wx + side*(rearRimW*0.48), rearR, rearZ}, 0.12, 0.10, 0.10, 16, true, true, mrrlrXform{})

		// Alternating staggered radial iron spokes (two rows for strength).
		for i := 0; i < spokes; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(spokes)
			rowOff := 0.075
			if i%2 == 1 {
				rowOff = -0.075
			}
			pIn := mrrlrVec3{wx + rowOff, rearR + math.Cos(a)*0.17, rearZ + math.Sin(a)*0.17}
			pOut := mrrlrVec3{wx + rowOff*0.5, rearR + math.Cos(a)*(rearR-0.095), rearZ + math.Sin(a)*(rearR-0.095)}
			trim.addTubeSegment(pIn, pOut, 0.024, 8)
		}
	}

	// --- Horizontal Cylindrical Cast-Iron Boiler, Smokebox & Tall Brass-Crowned Chimney ---
	boilerY := 1.48
	boilerR := 0.44
	// Main boiler barrel (Victorian green cladding) + dark cast-iron smokebox forward.
	body.addCylinderZX(mrrlrVec3{0, boilerY, 0.22}, boilerR, boilerR, 1.88, 28, true, true, mrrlrXform{})
	dark.addCylinderZX(mrrlrVec3{0, boilerY, 1.44}, boilerR*1.03, boilerR*1.03, 0.62, 28, true, true, mrrlrXform{})

	// Polished brass boiler cladding bands along the barrel.
	for _, bz := range []float64{-0.52, -0.02, 0.48, 0.96} {
		brass.addCylinderZX(mrrlrVec3{0, boilerY, bz}, boilerR+0.014, boilerR+0.014, 0.055, 28, false, false, mrrlrXform{})
	}
	// Front saddle casting linking smokebox bottom to the steerable front kingpin turret.
	dark.addBox(mrrlrVec3{0, 1.24, frontPivotZ}, mrrlrVec3{0.44, 0.34, 0.46})

	// Domed cast-iron smokebox door + brass locking star-wheel + vintage brass headlamp.
	dark.addCylinderZX(mrrlrVec3{0, boilerY, 1.78}, boilerR*0.78, boilerR*0.56, 0.12, 22, false, true, mrrlrXform{})
	brass.addCylinderZX(mrrlrVec3{0, boilerY, 1.86}, 0.06, 0.04, 0.08, 12, true, true, mrrlrXform{})
	brass.addBox(mrrlrVec3{0, boilerY, 1.88}, mrrlrVec3{0.26, 0.03, 0.025})
	// Front brass oil/electric headlamp above smokebox door.
	brass.addCylinderZX(mrrlrVec3{0, boilerY + 0.36, 1.78}, 0.11, 0.13, 0.18, 16, true, false, mrrlrXform{})
	light.addCylinderZX(mrrlrVec3{0, boilerY + 0.36, 1.88}, 0.11, 0.11, 0.03, 16, true, true, mrrlrXform{})

	// Tall Victorian flared funnel chimney with polished brass crown.
	chimZ := 1.48
	dark.addCylinderYX(mrrlrVec3{0, boilerY + boilerR + 0.08, chimZ}, 0.22, 0.16, 0.20, 18, true, true, mrrlrXform{})
	dark.addCylinderYX(mrrlrVec3{0, boilerY + boilerR + 0.72, chimZ}, 0.145, 0.135, 1.12, 18, false, false, mrrlrXform{})
	brass.addCylinderYX(mrrlrVec3{0, boilerY + boilerR + 1.32, chimZ}, 0.138, 0.195, 0.18, 20, false, true, mrrlrXform{})
	dark.addCylinderYX(mrrlrVec3{0, boilerY + boilerR + 1.36, chimZ}, 0.12, 0.12, 0.12, 16, true, true, mrrlrXform{})

	// Steam dome, brass whistle, and twin safety valves atop boiler.
	body.addCylinderYX(mrrlrVec3{0, boilerY + boilerR + 0.18, 0.38}, 0.22, 0.20, 0.34, 18, true, true, mrrlrXform{})
	brass.addCylinderYX(mrrlrVec3{0, boilerY + boilerR + 0.38, 0.38}, 0.20, 0.12, 0.10, 18, false, true, mrrlrXform{})
	for _, sx := range []float64{-0.08, 0.08} {
		brass.addCylinderYX(mrrlrVec3{sx, boilerY + boilerR + 0.22, -0.26}, 0.036, 0.032, 0.30, 12, true, true, mrrlrXform{})
	}

	// --- Side Steam Cylinder, Connecting Rod & Large Spoked Cast-Iron Flywheel ---
	// Steam cylinder block & brass valve chest mounted on top-right of boiler.
	dark.addBox(mrrlrVec3{0.26, boilerY + 0.34, 0.36}, mrrlrVec3{0.34, 0.30, 0.56})
	brass.addBox(mrrlrVec3{0.44, boilerY + 0.34, 0.36}, mrrlrVec3{0.06, 0.24, 0.44})
	// Connecting rod linking cylinder crosshead to flywheel crankshaft.
	brass.addTubeSegment(mrrlrVec3{0.38, boilerY + 0.34, 0.08}, mrrlrVec3{0.58, boilerY + 0.28, -0.78}, 0.028, 8)
	// Large spoked iron flywheel on starboard (+X) side.
	fwX, fwY, fwZ := 0.64, boilerY+0.28, -0.78
	fwR := 0.50
	dark.addRingXX(mrrlrVec3{fwX, fwY, fwZ}, fwR-0.07, fwR, 0.14, 28, mrrlrXform{})
	brass.addRingXX(mrrlrVec3{fwX, fwY, fwZ}, fwR-0.01, fwR+0.012, 0.10, 28, mrrlrXform{})
	dark.addCylinderXX(mrrlrVec3{fwX, fwY, fwZ}, 0.10, 0.10, 0.18, 14, true, true, mrrlrXform{})
	for i := 0; i < 6; i++ {
		a := 2.0 * math.Pi * float64(i) / 6.0
		pIn := mrrlrVec3{fwX, fwY + math.Cos(a)*0.09, fwZ + math.Sin(a)*0.09}
		pOut := mrrlrVec3{fwX, fwY + math.Cos(a)*(fwR-0.065), fwZ + math.Sin(a)*(fwR-0.065)}
		dark.addTubeSegment(pIn, pOut, 0.024, 8)
	}

	// --- Firebox, Rear Coal Tender Bunker & Open Operator Footplate ---
	// Square firebox casing bridging boiler to cab.
	dark.addBox(mrrlrVec3{0, 1.32, -0.96}, mrrlrVec3{0.92, 0.98, 0.68})
	// Glowing coal firebox grate door visible in the cab.
	glow.addBox(mrrlrVec3{0, 1.24, -1.31}, mrrlrVec3{0.34, 0.26, 0.03})
	// Rear coal bunker & water tank tender box.
	body.addBox(mrrlrVec3{0, 1.06, -1.96}, mrrlrVec3{1.16, 0.78, 0.88})
	trim.addBox(mrrlrVec3{0, 1.48, -1.96}, mrrlrVec3{1.22, 0.08, 0.92})
	// Dark coal pile heaped inside tender.
	rub.addBox(mrrlrVec3{0, 1.54, -2.02}, mrrlrVec3{0.96, 0.16, 0.64})
	// Operator footplate deck & steering handwheel.
	dark.addBox(mrrlrVec3{0, 0.66, -1.58}, mrrlrVec3{1.24, 0.08, 0.84})
	// Hand-crank steering wheel on left (-X) side of cab.
	dark.addTubeSegment(mrrlrVec3{-0.52, 0.70, -1.50}, mrrlrVec3{-0.52, 1.58, -1.36}, 0.026, 8)
	brass.addCylinderXX(mrrlrVec3{-0.58, 1.58, -1.36}, 0.20, 0.20, 0.032, 18, true, true, mrrlrXform{})
	dark.addCylinderXX(mrrlrVec3{-0.58, 1.58, -1.36}, 0.14, 0.14, 0.038, 14, true, true, mrrlrXform{})

	// --- Corrugated Arched Victorian Canopy Roof & Slender Stanchions ---
	roofY := 2.74
	zBack, zFront := -2.38, 0.78
	for _, sx := range []float64{-0.56, 0.56} {
		dark.addTubeSegment(mrrlrVec3{sx, 1.46, -2.30}, mrrlrVec3{sx, roofY - 0.04, -2.30}, 0.024, 8)
		dark.addTubeSegment(mrrlrVec3{sx, 1.48, -0.78}, mrrlrVec3{sx, roofY - 0.04, -0.78}, 0.024, 8)
		dark.addTubeSegment(mrrlrVec3{sx, 1.62, 0.62}, mrrlrVec3{sx, roofY - 0.04, 0.62}, 0.022, 8)
	}
	// Gently arched canopy roof constructed from 5 longitudinal roof planks.
	roofLen := zFront - zBack
	roofZ := (zBack + zFront) * 0.5
	for i := -2; i <= 2; i++ {
		fi := float64(i)
		rx := fi * 0.28
		ry := roofY + 0.09 - fi*fi*0.024
		tilt := -fi * 0.12
		body.addBoxX(mrrlrVec3{}, mrrlrVec3{0.30, 0.045, roofLen}, mrrlrXform{
			rz:     tilt,
			offset: mrrlrVec3{rx, ry, roofZ},
		})
	}
	// Crimson scalloped side valances along canopy edges.
	for _, sx := range []float64{-1, 1} {
		trim.addBox(mrrlrVec3{sx * 0.70, roofY - 0.05, roofZ}, mrrlrVec3{0.035, 0.12, roofLen})
	}
	// Vintage amber warning lantern perched on canopy front arch.
	brass.addCylinderYX(mrrlrVec3{0, roofY + 0.14, zFront - 0.14}, 0.06, 0.06, 0.06, 14, true, true, mrrlrXform{})
	glow.addCylinderYX(mrrlrVec3{0, roofY + 0.24, zFront - 0.14}, 0.055, 0.050, 0.14, 16, true, true, mrrlrXform{})
	brass.addCylinderYX(mrrlrVec3{0, roofY + 0.34, zFront - 0.14}, 0.075, 0.020, 0.07, 16, true, true, mrrlrXform{})
}
