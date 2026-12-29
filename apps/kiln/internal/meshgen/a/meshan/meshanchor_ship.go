package meshan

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

const (
	mshpaStyleAdmiralty = "admiralty"
	mshpaStyleStockless = "stockless"
	mshpaStyleGrapnel   = "grapnel"

	mshpaMatPresetIron       = "iron"
	mshpaMatPresetNavalSteel = "naval_steel"
	mshpaMatPresetBronze     = "bronze"
	mshpaMatPresetRusted     = "rusted"
	mshpaMatPresetGalvanized = "galvanized"

	mshpaDefaultStyle    = mshpaStyleAdmiralty
	mshpaDefaultWidth    = 0.0
	mshpaDefaultDepth    = 0.0
	mshpaDefaultHeight   = 0.0
	mshpaDefaultChain    = true
	mshpaDefaultWear     = 0.25
	mshpaDefaultMaterial = ""
	mshpaDefaultSeed     = int64(1)

	mshpaMinDim = 0.20
	mshpaMaxDim = 25.0
)

type mshpaOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Chain    bool
	Wear     float64
	Material string
	Seed     int64
}

type mshpaReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Chain     bool       `json:"chain"`
	Wear      float64    `json:"wear"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mshpaResult struct {
	clikit.Result
	mshpaReport
}

func mshpaValidStyle(s string) bool {
	switch s {
	case mshpaStyleAdmiralty, mshpaStyleStockless, mshpaStyleGrapnel:
		return true
	default:
		return false
	}
}

func mshpaValidMaterial(m string) bool {
	switch m {
	case mshpaMatPresetIron, mshpaMatPresetNavalSteel, mshpaMatPresetBronze, mshpaMatPresetRusted, mshpaMatPresetGalvanized:
		return true
	default:
		return false
	}
}

func mshpaResolveMaterial(style, mat string) string {
	if mat != "" {
		return mat
	}
	switch style {
	case mshpaStyleStockless:
		return mshpaMatPresetNavalSteel
	default:
		return mshpaMatPresetIron
	}
}

func mshpaValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return clikit.Usagef("-%s must be finite and >= 0, got %v", name, v)
	}
	if v > 0 && (v < mshpaMinDim || v > mshpaMaxDim) {
		return clikit.Usagef("-%s must be 0 or in [%.2f, %.1f], got %v", name, mshpaMinDim, mshpaMaxDim, v)
	}
	return nil
}

// mshpaPresets are the -style values of gen mesh anchor that build the anchors kiln gen mesh shipanchor built before it was merged into anchor, each naming the shipanchor style it builds.
var mshpaPresets = map[string]string{
	"oak-stock-admiralty": mshpaStyleAdmiralty,
	"naval-stockless":     mshpaStyleStockless,
	"four-fluke-grapnel":  mshpaStyleGrapnel,
}

// mshpaPresetNames lists mshpaPresets in help order.
var mshpaPresetNames = []string{"oak-stock-admiralty", "naval-stockless", "four-fluke-grapnel"}

// mshpaOnly are the flags that only the shipanchor presets read.
var mshpaOnly = []string{"height", "width", "depth", "wear"}

// mshpaFlags are the shipanchor presets' own flags.
type mshpaFlags struct {
	height, width, depth, wear float64
}

func (f *mshpaFlags) define(fs *flag.FlagSet) {
	names := strings.Join(mshpaPresetNames, ", ")
	fs.Float64Var(&f.height, "height", mshpaDefaultHeight, "with "+names+", target height in `meters` (0 uses style default)")
	fs.Float64Var(&f.width, "width", mshpaDefaultWidth, "with "+names+", target width in `meters` (0 uses style default)")
	fs.Float64Var(&f.depth, "depth", mshpaDefaultDepth, "with "+names+", target depth in `meters` (0 uses style default)")
	fs.Float64Var(&f.wear, "wear", mshpaDefaultWear, "with "+names+", corroded barnacle and patina `wear` intensity in [0.0, 1.0]")
}

// mshpaArgs are the anchor flags the shipanchor presets read.
type mshpaArgs struct {
	preset string
	chain  bool
	finish string
	seed   int64
	out    string
	asJSON bool
	own    mshpaFlags
}

// mshpaRun builds a shipanchor preset with its own builder: -finish is its -material, taking iron, naval_steel, bronze, rusted or galvanized, and -chain, -seed, -height, -width, -depth and -wear keep their names and shipanchor's defaults.
func mshpaRun(a *clikit.IO, set map[string]bool, v mshpaArgs) error {
	for _, name := range []string{"scale", "stock"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	styleNorm := mshpaPresets[v.preset]
	matNorm := strings.ToLower(strings.TrimSpace(v.finish))
	if matNorm != "" && !mshpaValidMaterial(matNorm) {
		return clikit.Usagef("-finish must be iron, naval_steel, bronze, rusted, or galvanized with -style %s, got %q", v.preset, v.finish)
	}
	height, width, depth, wear := v.own.height, v.own.width, v.own.depth, v.own.wear
	if err := mshpaValidateDim("height", height); err != nil {
		return err
	}
	if err := mshpaValidateDim("width", width); err != nil {
		return err
	}
	if err := mshpaValidateDim("depth", depth); err != nil {
		return err
	}
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0.0 || wear > 1.0 {
		return clikit.Usagef("-wear must be finite and in [0.0, 1.0], got %v", wear)
	}
	chain := mshpaDefaultChain
	if set["chain"] {
		chain = v.chain
	}
	seed := mshpaDefaultSeed
	if set["seed"] {
		seed = v.seed
	}

	opts := mshpaOptions{
		Style:    styleNorm,
		Width:    width,
		Depth:    depth,
		Height:   height,
		Chain:    chain,
		Wear:     wear,
		Material: mshpaResolveMaterial(styleNorm, matNorm),
		Seed:     seed,
	}

	rep, err := mshpaWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mshpaResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshanchor"},
		mshpaReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (preset=%s, material=%s, chain=%t, wear=%.2f, size=%.3fx%.3fx%.3fm, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, v.preset, rep.Material, rep.Chain, rep.Wear, rep.Width, rep.Depth, rep.Height,
			rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// ============================================================================
// Material Slots & Palettes
// ============================================================================

const (
	mshpaMatForgedMetal = iota
	mshpaMatHardware
	mshpaMatOakTimber
	mshpaMatChainIron
	mshpaMatPatina
	mshpaMatBarnacle
	mshpaMatCount
)

func mshpaLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func mshpaClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mshpaLerpColor(a, b math3d.Vec4, t float64) math3d.Vec4 {
	ft := float32(mshpaClamp(t, 0, 1))
	return math3d.Vec4{
		X: a.X + (b.X-a.X)*ft,
		Y: a.Y + (b.Y-a.Y)*ft,
		Z: a.Z + (b.Z-a.Z)*ft,
		W: 1,
	}
}

func mshpaBuildMaterials(preset string, wear float64) [mshpaMatCount]scenemodel.Material {
	w := mshpaClamp(wear, 0, 1)

	forgedName := "forged_wrought_iron"
	forgedColor := math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.16, W: 1}
	forgedMetal := 0.86
	forgedRough := 0.50

	hwName := "forged_iron_hardware"
	hwColor := math3d.Vec4{X: 0.10, Y: 0.105, Z: 0.115, W: 1}
	hwMetal := 0.88
	hwRough := 0.44

	chainName := "stud_link_chain_iron"
	chainColor := math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.20, W: 1}
	chainMetal := 0.85
	chainRough := 0.48

	patinaName := "iron_oxide_rust"
	patinaColor := math3d.Vec4{X: 0.36, Y: 0.15, Z: 0.07, W: 1}
	patinaMetal := 0.16
	patinaRough := 0.88

	switch preset {
	case mshpaMatPresetNavalSteel:
		forgedName = "naval_cruiser_steel"
		forgedColor = math3d.Vec4{X: 0.29, Y: 0.32, Z: 0.36, W: 1}
		forgedMetal = 0.72
		forgedRough = 0.42
		hwName = "naval_bolt_steel"
		hwColor = math3d.Vec4{X: 0.19, Y: 0.21, Z: 0.24, W: 1}
		hwMetal = 0.84
		hwRough = 0.38
		chainName = "naval_chain_steel"
		chainColor = math3d.Vec4{X: 0.24, Y: 0.26, Z: 0.29, W: 1}
		chainMetal = 0.82
		chainRough = 0.44
	case mshpaMatPresetBronze:
		forgedName = "cast_marine_bronze"
		forgedColor = math3d.Vec4{X: 0.62, Y: 0.45, Z: 0.20, W: 1}
		forgedMetal = 0.90
		forgedRough = 0.34
		hwName = "aged_bronze_hardware"
		hwColor = math3d.Vec4{X: 0.48, Y: 0.34, Z: 0.15, W: 1}
		hwMetal = 0.88
		hwRough = 0.38
		chainName = "bronze_anchor_chain"
		chainColor = math3d.Vec4{X: 0.56, Y: 0.40, Z: 0.18, W: 1}
		chainMetal = 0.88
		chainRough = 0.36
		patinaName = "verdigris_patina"
		patinaColor = math3d.Vec4{X: 0.22, Y: 0.46, Z: 0.38, W: 1}
		patinaMetal = 0.18
		patinaRough = 0.82
	case mshpaMatPresetRusted:
		forgedName = "corroded_sea_iron"
		forgedColor = math3d.Vec4{X: 0.32, Y: 0.16, Z: 0.09, W: 1}
		forgedMetal = 0.42
		forgedRough = 0.78
		hwName = "rusted_iron_bands"
		hwColor = math3d.Vec4{X: 0.26, Y: 0.12, Z: 0.07, W: 1}
		hwMetal = 0.38
		hwRough = 0.82
		chainName = "rusted_anchor_chain"
		chainColor = math3d.Vec4{X: 0.34, Y: 0.17, Z: 0.10, W: 1}
		chainMetal = 0.40
		chainRough = 0.80
	case mshpaMatPresetGalvanized:
		forgedName = "galvanized_marine_steel"
		forgedColor = math3d.Vec4{X: 0.62, Y: 0.65, Z: 0.68, W: 1}
		forgedMetal = 0.90
		forgedRough = 0.32
		hwName = "galvanized_hardware"
		hwColor = math3d.Vec4{X: 0.52, Y: 0.55, Z: 0.58, W: 1}
		hwMetal = 0.92
		hwRough = 0.28
		chainName = "galvanized_stud_chain"
		chainColor = math3d.Vec4{X: 0.58, Y: 0.61, Z: 0.64, W: 1}
		chainMetal = 0.90
		chainRough = 0.34
	}

	// Blend corrosion patina and roughness increase based on wear.
	forgedColor = mshpaLerpColor(forgedColor, patinaColor, w*0.32)
	forgedRough = mshpaClamp(forgedRough+w*0.32, 0.15, 0.95)
	forgedMetal = mshpaClamp(forgedMetal-w*0.28, 0.18, 0.95)

	hwColor = mshpaLerpColor(hwColor, patinaColor, w*0.28)
	hwRough = mshpaClamp(hwRough+w*0.30, 0.15, 0.95)
	hwMetal = mshpaClamp(hwMetal-w*0.25, 0.18, 0.95)

	chainColor = mshpaLerpColor(chainColor, patinaColor, w*0.36)
	chainRough = mshpaClamp(chainRough+w*0.30, 0.18, 0.95)
	chainMetal = mshpaClamp(chainMetal-w*0.26, 0.18, 0.95)

	oakClean := math3d.Vec4{X: 0.34, Y: 0.22, Z: 0.12, W: 1}
	oakSalt := math3d.Vec4{X: 0.26, Y: 0.25, Z: 0.20, W: 1}
	oakColor := mshpaLerpColor(oakClean, oakSalt, w*0.65)
	oakRough := mshpaClamp(0.76+w*0.16, 0.65, 0.96)

	return [mshpaMatCount]scenemodel.Material{
		mshpaMatForgedMetal: {
			Name:      forgedName,
			BaseColor: forgedColor,
			Metallic:  float32(forgedMetal),
			Roughness: float32(forgedRough),
		},
		mshpaMatHardware: {
			Name:      hwName,
			BaseColor: hwColor,
			Metallic:  float32(hwMetal),
			Roughness: float32(hwRough),
		},
		mshpaMatOakTimber: {
			Name:      "weathered_oak_stock",
			BaseColor: oakColor,
			Metallic:  0.02,
			Roughness: float32(oakRough),
		},
		mshpaMatChainIron: {
			Name:      chainName,
			BaseColor: chainColor,
			Metallic:  float32(chainMetal),
			Roughness: float32(chainRough),
		},
		mshpaMatPatina: {
			Name:      patinaName,
			BaseColor: patinaColor,
			Metallic:  float32(patinaMetal),
			Roughness: float32(patinaRough),
		},
		mshpaMatBarnacle: {
			Name:      "calcareous_barnacles",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.70, Z: 0.62, W: 1},
			Metallic:  0.02,
			Roughness: 0.88,
		},
	}
}

// ============================================================================
// Build & Export Pipeline
// ============================================================================

func mshpaBuild(opts mshpaOptions) (*scenemodel.Built, mshpaReport, error) {
	var subs [mshpaMatCount]mshpaSubmesh
	rng := mshpaNewRNG(opts.Seed)

	var shackleAttach mshpaVec3
	var baseRadius float64
	var barnacleSites []mshpaSurfaceSite

	switch opts.Style {
	case mshpaStyleAdmiralty:
		shackleAttach, baseRadius, barnacleSites = mshpaBuildAdmiralty(&subs, opts, rng)
	case mshpaStyleStockless:
		shackleAttach, baseRadius, barnacleSites = mshpaBuildStockless(&subs, opts, rng)
	case mshpaStyleGrapnel:
		shackleAttach, baseRadius, barnacleSites = mshpaBuildGrapnel(&subs, opts, rng)
	default:
		return nil, mshpaReport{}, fmt.Errorf("gen mesh shipanchor: unsupported style %q", opts.Style)
	}

	if opts.Chain {
		chainSites := mshpaBuildCoiledChain(&subs[mshpaMatChainIron], shackleAttach, baseRadius, rng)
		barnacleSites = append(barnacleSites, chainSites...)
	}

	if opts.Wear > 0.05 {
		mshpaAddCorrosionAndBarnacles(&subs, barnacleSites, opts.Wear, rng)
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
		return nil, mshpaReport{}, errors.New("gen mesh shipanchor: generated empty geometry")
	}

	natW := math.Max(bMax[0]-bMin[0], 1e-6)
	natH := math.Max(bMax[1]-bMin[1], 1e-6)
	natD := math.Max(bMax[2]-bMin[2], 1e-6)

	sx, sy, sz := mshpaResolveScales(natW, natH, natD, opts.Width, opts.Height, opts.Depth)
	cx := (bMin[0] + bMax[0]) * 0.5
	cz := (bMin[2] + bMax[2]) * 0.5
	yOff := bMin[1]

	// Center X/Z, ground cleanly on y=0, and apply target scaling.
	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6
	for i := range subs {
		for j := range subs[i].pos {
			p := subs[i].pos[j]
			subs[i].pos[j] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - yOff) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			if nonUniform {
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

	matPreset := mshpaResolveMaterial(opts.Style, opts.Material)
	mats := mshpaBuildMaterials(matPreset, opts.Wear)

	var parts []scenemodel.Part
	var matNames []string
	totalVerts := 0
	totalTris := 0
	outMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	outMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for i := range subs {
		if len(subs[i].idx) == 0 {
			continue
		}
		m := subs[i].toMesh()
		slot := uint32(len(parts))
		mat := mats[i]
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
	nodeName := "shipanchor_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mshpaReport{}, fmt.Errorf("gen mesh shipanchor: build scene graph: %w", err)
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

	cleanMin := mshpaCleanVec3(outMin)
	cleanMax := mshpaCleanVec3(outMax)
	rep := mshpaReport{
		Style:     opts.Style,
		Material:  matPreset,
		Width:     mshpaRound4(cleanMax[0] - cleanMin[0]),
		Depth:     mshpaRound4(cleanMax[2] - cleanMin[2]),
		Height:    mshpaRound4(cleanMax[1] - cleanMin[1]),
		Chain:     opts.Chain,
		Wear:      mshpaRound4(opts.Wear),
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: cleanMin,
		BoundsMax: cleanMax,
	}
	return built, rep, nil
}

func mshpaResolveScales(natW, natH, natD, wantW, wantH, wantD float64) (float64, float64, float64) {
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

func mshpaWriteGLB(outPath string, opts mshpaOptions) (mshpaReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mshpaReport{}, errors.New("gen mesh shipanchor: output path is required")
	}

	built, rep, err := mshpaBuild(opts)
	if err != nil {
		return mshpaReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mshpaReport{}, fmt.Errorf("gen mesh shipanchor: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mshpaReport{}, fmt.Errorf("gen mesh shipanchor: mkdir: %w", err)
	}
	if err := mshpaWriteFileAtomic(outPath, glbBytes); err != nil {
		return mshpaReport{}, fmt.Errorf("gen mesh shipanchor: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mshpaWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshshipanchor-*.tmp")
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

func mshpaRound4(v float64) float64 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return r
}

func mshpaCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mshpaRound4(v[0]), mshpaRound4(v[1]), mshpaRound4(v[2])}
}

// ============================================================================
// Deterministic PRNG & 3D Math Helpers
// ============================================================================

type mshpaRNG struct {
	state uint64
}

func mshpaNewRNG(seed int64) *mshpaRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mshpaRNG{state: s}
}

func (r *mshpaRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mshpaRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mshpaRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float01()*(hi-lo)
}

type mshpaVec3 struct {
	x, y, z float64
}

func (v mshpaVec3) add(o mshpaVec3) mshpaVec3 { return mshpaVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mshpaVec3) sub(o mshpaVec3) mshpaVec3 { return mshpaVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mshpaVec3) scale(s float64) mshpaVec3 { return mshpaVec3{v.x * s, v.y * s, v.z * s} }
func (v mshpaVec3) dot(o mshpaVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mshpaVec3) cross(o mshpaVec3) mshpaVec3 {
	return mshpaVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mshpaVec3) length() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mshpaVec3) norm() mshpaVec3 {
	l := v.length()
	if l < 1e-12 {
		return mshpaVec3{0, 1, 0}
	}
	return mshpaVec3{v.x / l, v.y / l, v.z / l}
}

type mshpaTransform struct {
	pos   mshpaVec3
	right mshpaVec3
	up    mshpaVec3
	fwd   mshpaVec3
}

func mshpaIdentity() mshpaTransform {
	return mshpaTransform{
		right: mshpaVec3{1, 0, 0},
		up:    mshpaVec3{0, 1, 0},
		fwd:   mshpaVec3{0, 0, 1},
	}
}

func mshpaTranslate(x, y, z float64) mshpaTransform {
	t := mshpaIdentity()
	t.pos = mshpaVec3{x, y, z}
	return t
}

func mshpaRotX(rad float64) mshpaTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mshpaTransform{
		right: mshpaVec3{1, 0, 0},
		up:    mshpaVec3{0, c, s},
		fwd:   mshpaVec3{0, -s, c},
	}
}

func mshpaRotY(rad float64) mshpaTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mshpaTransform{
		right: mshpaVec3{c, 0, -s},
		up:    mshpaVec3{0, 1, 0},
		fwd:   mshpaVec3{s, 0, c},
	}
}

func mshpaRotZ(rad float64) mshpaTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mshpaTransform{
		right: mshpaVec3{c, s, 0},
		up:    mshpaVec3{-s, c, 0},
		fwd:   mshpaVec3{0, 0, 1},
	}
}

func (t mshpaTransform) vec(v mshpaVec3) mshpaVec3 {
	return mshpaVec3{
		t.right.x*v.x + t.up.x*v.y + t.fwd.x*v.z,
		t.right.y*v.x + t.up.y*v.y + t.fwd.y*v.z,
		t.right.z*v.x + t.up.z*v.y + t.fwd.z*v.z,
	}
}

func (t mshpaTransform) point(v mshpaVec3) mshpaVec3 {
	return t.pos.add(t.vec(v))
}

func (t mshpaTransform) mul(o mshpaTransform) mshpaTransform {
	return mshpaTransform{
		pos:   t.point(o.pos),
		right: t.vec(o.right),
		up:    t.vec(o.up),
		fwd:   t.vec(o.fwd),
	}
}

func mshpaBasisFromUp(pos, up mshpaVec3) mshpaTransform {
	u := up.norm()
	ref := mshpaVec3{0, 0, 1}
	if math.Abs(u.dot(ref)) > 0.92 {
		ref = mshpaVec3{1, 0, 0}
	}
	r := u.cross(ref).norm()
	f := r.cross(u).norm()
	return mshpaTransform{pos: pos, right: r, up: u, fwd: f}
}

// ============================================================================
// Submesh Builder & Procedural Primitives
// ============================================================================

type mshpaSubmesh struct {
	pos  []math3d.Vec3
	norm []math3d.Vec3
	uv   []math3d.Vec2
	idx  []uint32
}

func (s *mshpaSubmesh) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: s.pos,
		Normals:   s.norm,
		UVs:       s.uv,
		Indices:   authorwinding.FaceOutward(s.pos, s.norm, s.idx),
	})
}

func (s *mshpaSubmesh) addVert(p, n mshpaVec3, u, v float64) uint32 {
	nn := n.norm()
	id := uint32(len(s.pos))
	s.pos = append(s.pos, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.norm = append(s.norm, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uv = append(s.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (s *mshpaSubmesh) addTriFlat(p0, p1, p2 mshpaVec3, uv0, uv1, uv2 [2]float64) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	n := e1.cross(e2)
	if n.length() < 1e-12 {
		return
	}
	n = n.norm()
	i0 := s.addVert(p0, n, uv0[0], uv0[1])
	i1 := s.addVert(p1, n, uv1[0], uv1[1])
	i2 := s.addVert(p2, n, uv2[0], uv2[1])
	s.idx = append(s.idx, i0, i1, i2)
}

func (s *mshpaSubmesh) addQuadFlat(p0, p1, p2, p3 mshpaVec3, uScale, vScale float64) {
	e1 := p1.sub(p0)
	e2 := p3.sub(p0)
	n := e1.cross(e2)
	if n.length() < 1e-12 {
		n = p2.sub(p1).cross(p0.sub(p1))
		if n.length() < 1e-12 {
			return
		}
	}
	n = n.norm()
	i0 := s.addVert(p0, n, 0, 0)
	i1 := s.addVert(p1, n, uScale, 0)
	i2 := s.addVert(p2, n, uScale, vScale)
	i3 := s.addVert(p3, n, 0, vScale)
	s.idx = append(s.idx, i0, i1, i2, i0, i2, i3)
}

// addTaperedBox adds a 4-sided frustum centered in X/Z from y=0 to y=h.
func (s *mshpaSubmesh) addTaperedBox(t mshpaTransform, bx, bz, tx, tz, h float64) {
	hbx, hbz := bx*0.5, bz*0.5
	htx, htz := tx*0.5, tz*0.5
	b0 := t.point(mshpaVec3{-hbx, 0, hbz})
	b1 := t.point(mshpaVec3{hbx, 0, hbz})
	b2 := t.point(mshpaVec3{hbx, 0, -hbz})
	b3 := t.point(mshpaVec3{-hbx, 0, -hbz})
	t0 := t.point(mshpaVec3{-htx, h, htz})
	t1 := t.point(mshpaVec3{htx, h, htz})
	t2 := t.point(mshpaVec3{htx, h, -htz})
	t3 := t.point(mshpaVec3{-htx, h, -htz})

	s.addQuadFlat(b0, b1, t1, t0, bx, h) // +Z
	s.addQuadFlat(b1, b2, t2, t1, bz, h) // +X
	s.addQuadFlat(b2, b3, t3, t2, bx, h) // -Z
	s.addQuadFlat(b3, b0, t0, t3, bz, h) // -X
	s.addQuadFlat(t0, t1, t2, t3, tx, tz)
	s.addQuadFlat(b3, b2, b1, b0, bx, bz)
}

// addBox adds a centered box of size (sx, sy, sz) around local origin.
func (s *mshpaSubmesh) addBox(t mshpaTransform, sx, sy, sz float64) {
	s.addTaperedBox(t.mul(mshpaTranslate(0, -sy*0.5, 0)), sx, sz, sx, sz, sy)
}

// addCylinder adds a cylinder or frustum along local +Y from y=0 to y=h.
func (s *mshpaSubmesh) addCylinder(t mshpaTransform, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if segs < 3 || h <= 1e-6 {
		return
	}
	slope := (rBot - rTop) / h
	base := uint32(len(s.pos))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		c, sn := math.Cos(ang), math.Sin(ang)
		ln := mshpaVec3{c, slope, sn}.norm()
		wn := t.vec(ln).norm()
		pb := t.point(mshpaVec3{rBot * c, 0, rBot * sn})
		pt := t.point(mshpaVec3{rTop * c, h, rTop * sn})
		s.addVert(pb, wn, u, 0)
		s.addVert(pt, wn, u, h)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.idx = append(s.idx, i0, i2, i3, i0, i3, i1)
	}
	if capBot && rBot > 1e-6 {
		wn := t.vec(mshpaVec3{0, -1, 0}).norm()
		cIdx := s.addVert(t.point(mshpaVec3{0, 0, 0}), wn, 0.5, 0.5)
		ringStart := uint32(len(s.pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			c, sn := math.Cos(ang), math.Sin(ang)
			s.addVert(t.point(mshpaVec3{rBot * c, 0, rBot * sn}), wn, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for i := 0; i < segs; i++ {
			s.idx = append(s.idx, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
	if capTop && rTop > 1e-6 {
		wn := t.vec(mshpaVec3{0, 1, 0}).norm()
		cIdx := s.addVert(t.point(mshpaVec3{0, h, 0}), wn, 0.5, 0.5)
		ringStart := uint32(len(s.pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			c, sn := math.Cos(ang), math.Sin(ang)
			s.addVert(t.point(mshpaVec3{rTop * c, h, rTop * sn}), wn, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for i := 0; i < segs; i++ {
			s.idx = append(s.idx, cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

// addTorus adds a torus in the local XY plane (ring centered at origin, hole along Z).
func (s *mshpaSubmesh) addTorus(t mshpaTransform, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 {
		return
	}
	base := uint32(len(s.pos))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		ringCenter := mshpaVec3{majorR * ct, majorR * st, 0}
		radDir := mshpaVec3{ct, st, 0}
		zDir := mshpaVec3{0, 0, 1}
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			ln := radDir.scale(cp).add(zDir.scale(sp))
			lp := ringCenter.add(ln.scale(minorR))
			s.addVert(t.point(lp), t.vec(ln), u*4, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + stride
			i2 := i1 + 1
			i3 := i0 + 1
			s.idx = append(s.idx, i0, i1, i2, i0, i2, i3)
		}
	}
}

// addTube sweeps a circular or octagonal cross-section along pts using parallel transport frames.
func (s *mshpaSubmesh) addTube(pts []mshpaVec3, radii []float64, radialSegs int, closed, capEnds bool) {
	n := len(pts)
	if n < 2 || len(radii) != n || radialSegs < 3 {
		return
	}

	tangents := make([]mshpaVec3, n)
	for i := 0; i < n; i++ {
		if closed {
			prev := pts[(i-1+n)%n]
			next := pts[(i+1)%n]
			tangents[i] = next.sub(prev).norm()
		} else if i == 0 {
			tangents[i] = pts[1].sub(pts[0]).norm()
		} else if i == n-1 {
			tangents[i] = pts[n-1].sub(pts[n-2]).norm()
		} else {
			tangents[i] = pts[i+1].sub(pts[i-1]).norm()
		}
	}

	normals := make([]mshpaVec3, n)
	binorms := make([]mshpaVec3, n)
	ref := mshpaVec3{0, 0, 1}
	if math.Abs(tangents[0].dot(ref)) > 0.9 {
		ref = mshpaVec3{1, 0, 0}
	}
	normals[0] = ref.sub(tangents[0].scale(ref.dot(tangents[0]))).norm()
	binorms[0] = tangents[0].cross(normals[0]).norm()

	for i := 1; i < n; i++ {
		prevN := normals[i-1]
		proj := prevN.sub(tangents[i].scale(prevN.dot(tangents[i])))
		if proj.length() < 1e-8 {
			proj = binorms[i-1].cross(tangents[i])
		}
		normals[i] = proj.norm()
		binorms[i] = tangents[i].cross(normals[i]).norm()
	}

	ringCount := n
	if closed {
		ringCount = n + 1
	}
	base := uint32(len(s.pos))
	stride := uint32(radialSegs + 1)
	arcLen := 0.0

	for r := 0; r < ringCount; r++ {
		idx := r % n
		if r > 0 {
			prevIdx := (r - 1) % n
			arcLen += pts[idx].sub(pts[prevIdx]).length()
		}
		rad := radii[idx]
		for j := 0; j <= radialSegs; j++ {
			v := float64(j) / float64(radialSegs)
			ang := v * 2 * math.Pi
			c, sn := math.Cos(ang), math.Sin(ang)
			dir := normals[idx].scale(c).add(binorms[idx].scale(sn)).norm()
			p := pts[idx].add(dir.scale(rad))
			s.addVert(p, dir, arcLen*2.0, v)
		}
	}

	for r := 0; r < ringCount-1; r++ {
		for j := 0; j < radialSegs; j++ {
			i0 := base + uint32(r)*stride + uint32(j)
			i1 := i0 + stride
			i2 := i1 + 1
			i3 := i0 + 1
			s.idx = append(s.idx, i0, i2, i1, i0, i3, i2)
		}
	}

	if !closed && capEnds {
		// Start cap
		nStart := tangents[0].scale(-1)
		c0 := s.addVert(pts[0], nStart, 0.5, 0.5)
		r0 := uint32(len(s.pos))
		for j := 0; j <= radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * 2 * math.Pi
			c, sn := math.Cos(ang), math.Sin(ang)
			p := pts[0].add(normals[0].scale(c * radii[0])).add(binorms[0].scale(sn * radii[0]))
			s.addVert(p, nStart, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for j := 0; j < radialSegs; j++ {
			s.idx = append(s.idx, c0, r0+uint32(j+1), r0+uint32(j))
		}

		// End cap
		last := n - 1
		nEnd := tangents[last]
		c1 := s.addVert(pts[last], nEnd, 0.5, 0.5)
		r1 := uint32(len(s.pos))
		for j := 0; j <= radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * 2 * math.Pi
			c, sn := math.Cos(ang), math.Sin(ang)
			p := pts[last].add(normals[last].scale(c * radii[last])).add(binorms[last].scale(sn * radii[last]))
			s.addVert(p, nEnd, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for j := 0; j < radialSegs; j++ {
			s.idx = append(s.idx, c1, r1+uint32(j), r1+uint32(j+1))
		}
	}
}

// addFlukePalm builds a forged arrow/spade-shaped anchor fluke palm in local space:
// base at y=0, tip at y=length, width along X, thickness along Z with a central ridge.
func (s *mshpaSubmesh) addFlukePalm(t mshpaTransform, length, width, thickness float64) {
	hw := width * 0.5
	ht := thickness * 0.5

	// Key profile vertices: base rear corners, shoulder widest points, pointed bill tip, raised central spine.
	baseL := t.point(mshpaVec3{-hw * 0.42, 0, 0})
	baseR := t.point(mshpaVec3{hw * 0.42, 0, 0})
	shldL := t.point(mshpaVec3{-hw, length * 0.34, ht * 0.15})
	shldR := t.point(mshpaVec3{hw, length * 0.34, ht * 0.15})
	tip := t.point(mshpaVec3{0, length, ht * 0.45})

	spineBaseF := t.point(mshpaVec3{0, 0.02 * length, ht * 1.15})
	spineMidF := t.point(mshpaVec3{0, length * 0.42, ht * 1.25})
	spineBaseB := t.point(mshpaVec3{0, 0.02 * length, -ht * 0.90})
	spineMidB := t.point(mshpaVec3{0, length * 0.42, -ht * 0.70})

	// Front (+Z) faceted palm faces.
	s.addTriFlat(baseL, shldL, spineBaseF, [2]float64{0, 0}, [2]float64{0, 0.4}, [2]float64{0.5, 0})
	s.addTriFlat(shldL, spineMidF, spineBaseF, [2]float64{0, 0.4}, [2]float64{0.5, 0.5}, [2]float64{0.5, 0})
	s.addTriFlat(shldL, tip, spineMidF, [2]float64{0, 0.4}, [2]float64{0.5, 1}, [2]float64{0.5, 0.5})

	s.addTriFlat(spineBaseF, shldR, baseR, [2]float64{0.5, 0}, [2]float64{1, 0.4}, [2]float64{1, 0})
	s.addTriFlat(spineBaseF, spineMidF, shldR, [2]float64{0.5, 0}, [2]float64{0.5, 0.5}, [2]float64{1, 0.4})
	s.addTriFlat(spineMidF, tip, shldR, [2]float64{0.5, 0.5}, [2]float64{0.5, 1}, [2]float64{1, 0.4})

	// Back (-Z) faceted palm faces.
	s.addTriFlat(spineBaseB, shldL, baseL, [2]float64{0.5, 0}, [2]float64{0, 0.4}, [2]float64{0, 0})
	s.addTriFlat(spineBaseB, spineMidB, shldL, [2]float64{0.5, 0}, [2]float64{0.5, 0.5}, [2]float64{0, 0.4})
	s.addTriFlat(spineMidB, tip, shldL, [2]float64{0.5, 0.5}, [2]float64{0.5, 1}, [2]float64{0, 0.4})

	s.addTriFlat(baseR, shldR, spineBaseB, [2]float64{1, 0}, [2]float64{1, 0.4}, [2]float64{0.5, 0})
	s.addTriFlat(shldR, spineMidB, spineBaseB, [2]float64{1, 0.4}, [2]float64{0.5, 0.5}, [2]float64{0.5, 0})
	s.addTriFlat(shldR, tip, spineMidB, [2]float64{1, 0.4}, [2]float64{0.5, 1}, [2]float64{0.5, 0.5})

	// Base closure cap.
	s.addTriFlat(baseL, spineBaseB, spineBaseF, [2]float64{0, 0}, [2]float64{0.5, 0}, [2]float64{0.5, 1})
	s.addTriFlat(baseR, spineBaseF, spineBaseB, [2]float64{1, 0}, [2]float64{0.5, 1}, [2]float64{0.5, 0})
}

// addShackle builds a heavy forged D-shackle with clevis pin and bolt heads.
// Local origin is at the pin axis; bow arches upward along +Y in the XY plane.
func (s *mshpaSubmesh) addShackle(metal, hw *mshpaSubmesh, t mshpaTransform, bowWidth, bowHeight, wireR float64) {
	const steps = 18
	pts := make([]mshpaVec3, steps)
	rads := make([]float64, steps)
	halfW := bowWidth * 0.5
	straightH := bowHeight * 0.42
	archR := halfW

	for i := 0; i < steps; i++ {
		u := float64(i) / float64(steps-1)
		var lp mshpaVec3
		if u <= 0.22 {
			k := u / 0.22
			lp = mshpaVec3{-halfW, k * straightH, 0}
		} else if u >= 0.78 {
			k := (1.0 - u) / 0.22
			lp = mshpaVec3{halfW, k * straightH, 0}
		} else {
			k := (u - 0.22) / 0.56
			ang := math.Pi * (1.0 - k)
			lp = mshpaVec3{archR * math.Cos(ang), straightH + archR*math.Sin(ang), 0}
		}
		pts[i] = t.point(lp)
		// Slightly thicken the top crown of the shackle bow.
		rads[i] = wireR * (1.0 + 0.16*math.Sin(u*math.Pi))
	}
	metal.addTube(pts, rads, 10, false, true)

	// Eye bosses at both shackle legs.
	for _, sign := range []float64{-1, 1} {
		eyeT := t.mul(mshpaTranslate(sign*halfW, 0, 0)).mul(mshpaRotZ(math.Pi * 0.5))
		metal.addCylinder(eyeT.mul(mshpaTranslate(0, -wireR*1.15, 0)), wireR*1.65, wireR*1.65, wireR*2.3, 12, true, true)
	}

	// Transverse shackle clevis pin + collared bolt heads.
	pinLen := bowWidth + wireR*4.4
	pinT := t.mul(mshpaRotZ(math.Pi * 0.5)).mul(mshpaTranslate(0, -pinLen*0.5, 0))
	hw.addCylinder(pinT, wireR*0.92, wireR*0.92, pinLen, 10, true, true)
	// Hex/collar nut on +X end and forged eye head on -X end.
	hw.addCylinder(t.mul(mshpaTranslate(halfW+wireR*1.4, 0, 0)).mul(mshpaRotZ(-math.Pi*0.5)), wireR*1.35, wireR*1.35, wireR*1.2, 6, true, true)
	hw.addCylinder(t.mul(mshpaTranslate(-halfW-wireR*1.4, 0, 0)).mul(mshpaRotZ(math.Pi*0.5)), wireR*1.45, wireR*1.25, wireR*1.0, 8, true, true)
}

// addStudLink builds one authentic maritime stud-link anchor chain link centered at local origin:
// elongated along local X (total length = length, total width = width in Y, wire radius = wireR).
func (s *mshpaSubmesh) addStudLink(t mshpaTransform, length, width, wireR float64) {
	halfStraight := math.Max((length-width)*0.5, wireR*0.6)
	arcR := math.Max(width*0.5-wireR, wireR*1.2)

	const segPerArc = 6
	pts := make([]mshpaVec3, 0, segPerArc*2+2)
	rads := make([]float64, 0, segPerArc*2+2)

	// Right semicircle (+X)
	for i := 0; i <= segPerArc; i++ {
		ang := -math.Pi*0.5 + math.Pi*float64(i)/float64(segPerArc)
		lp := mshpaVec3{halfStraight + arcR*math.Cos(ang), arcR * math.Sin(ang), 0}
		pts = append(pts, t.point(lp))
		rads = append(rads, wireR)
	}
	// Left semicircle (-X)
	for i := 0; i <= segPerArc; i++ {
		ang := math.Pi*0.5 + math.Pi*float64(i)/float64(segPerArc)
		lp := mshpaVec3{-halfStraight + arcR*math.Cos(ang), arcR * math.Sin(ang), 0}
		pts = append(pts, t.point(lp))
		rads = append(rads, wireR)
	}

	s.addTube(pts, rads, 8, true, false)

	// Central transverse stud bar welded across the waist of the link (along local Y).
	studH := arcR * 1.92
	studR := wireR * 0.72
	s.addCylinder(t.mul(mshpaTranslate(0, -studH*0.5, 0)), studR*1.12, studR*0.85, studH*0.5, 8, true, false)
	s.addCylinder(t.mul(mshpaTranslate(0, 0, 0)), studR*0.85, studR*1.12, studH*0.5, 8, false, true)
}

type mshpaSurfaceSite struct {
	pos    mshpaVec3
	normal mshpaVec3
	scale  float64
}

// ============================================================================
// Style 1: Classic Admiralty Stocked Iron & Oak Anchor
// ============================================================================

func mshpaBuildAdmiralty(subs *[mshpaMatCount]mshpaSubmesh, opts mshpaOptions, rng *mshpaRNG) (mshpaVec3, float64, []mshpaSurfaceSite) {
	metal := &subs[mshpaMatForgedMetal]
	hw := &subs[mshpaMatHardware]
	oak := &subs[mshpaMatOakTimber]
	chainSub := &subs[mshpaMatChainIron]

	var sites []mshpaSurfaceSite

	// Crown forged boss at bottom of shank.
	crownY := 0.28
	metal.addCylinder(mshpaTranslate(0, 0.04, 0), 0.12, 0.17, 0.26, 8, true, true)
	metal.addCylinder(mshpaTranslate(0, 0.0, 0), 0.06, 0.11, 0.06, 8, true, false)

	// Tapered octagonal forged shank rising from crown to stock head.
	shankBotY := crownY
	shankTopY := 2.38
	shankH := shankTopY - shankBotY
	metal.addCylinder(mshpaTranslate(0, shankBotY, 0), 0.135, 0.088, shankH, 8, false, true)

	// Forged reinforcement collar rings along the shank.
	hw.addCylinder(mshpaTranslate(0, 0.44, 0), 0.155, 0.145, 0.08, 8, true, true)
	hw.addCylinder(mshpaTranslate(0, 1.90, 0), 0.118, 0.118, 0.07, 8, true, true)

	// Forged square head block at top of shank for stock and shackle eye.
	metal.addBox(mshpaTranslate(0, 2.20, 0), 0.21, 0.34, 0.21)
	// Top eye lug above head block.
	metal.addTaperedBox(mshpaTranslate(0, 2.36, 0), 0.19, 0.19, 0.13, 0.13, 0.18)

	// Twin curved forged arms + palm-tipped flukes in the XY plane (±X).
	for _, sign := range []float64{-1, 1} {
		const armSteps = 14
		armPts := make([]mshpaVec3, armSteps)
		armRads := make([]float64, armSteps)
		for i := 0; i < armSteps; i++ {
			u := float64(i) / float64(armSteps-1)
			// Graceful upward sweeping Admiralty arm arc.
			ang := -math.Pi*0.5 + u*math.Pi*0.64
			rx := 0.72
			ry := 0.64
			x := sign * (rx * math.Cos(ang) * math.Pow(u, 0.72))
			if i == 0 {
				x = sign * 0.04
			}
			y := crownY + 0.56 + ry*math.Sin(ang)
			if i == 0 {
				y = crownY - 0.04
			}
			armPts[i] = mshpaVec3{x, y, 0}
			armRads[i] = mshpaLerp(0.115, 0.056, u)
		}
		metal.addTube(armPts, armRads, 8, false, true)

		// Throat reinforcing gusset plate between crown and lower arm.
		gusT := mshpaTranslate(sign*0.20, crownY+0.12, 0).mul(mshpaRotZ(sign * -0.45))
		metal.addBox(gusT, 0.24, 0.14, 0.11)

		// Spade-shaped fluke palm at the tip of the arm.
		tipPos := armPts[armSteps-1]
		prevPos := armPts[armSteps-2]
		armDir := tipPos.sub(prevPos).norm()
		// Cant palm slightly inward toward the shank so it bites the seabed.
		inwardDir := armDir.add(mshpaVec3{-sign * 0.28, 0.10, 0}).norm()
		palmRight := mshpaVec3{0, 0, 1}
		palmFwd := inwardDir.cross(palmRight).norm()
		palmRight = palmFwd.cross(inwardDir).norm()
		palmT := mshpaTransform{
			pos:   tipPos.sub(inwardDir.scale(0.10)),
			right: palmRight,
			up:    inwardDir,
			fwd:   palmFwd,
		}
		metal.addFlukePalm(palmT, 0.56, 0.44, 0.11)

		// Barnacle attachment sites along lower arm & fluke palm.
		sites = append(sites,
			mshpaSurfaceSite{pos: armPts[3], normal: mshpaVec3{0, -0.4, 0.9}.norm(), scale: 1.0},
			mshpaSurfaceSite{pos: armPts[5], normal: mshpaVec3{sign * 0.5, -0.3, -0.8}.norm(), scale: 0.9},
			mshpaSurfaceSite{pos: armPts[9], normal: mshpaVec3{sign * 0.6, 0.2, 0.8}.norm(), scale: 0.85},
			mshpaSurfaceSite{pos: tipPos, normal: palmFwd, scale: 0.8},
		)
	}

	// Heavy Iron-Banded Oak Timber Stock perpendicular to fluke plane (along Z axis).
	stockY := 2.18
	stockHalfLen := 0.94
	// Two tapered timber halves (left/right of Z center) bolted together around the shank.
	for _, zSign := range []float64{-1, 1} {
		// Taper from thick center (0.24x0.24) to outer tip (0.14x0.15) with slight natural droop.
		beamT := mshpaTranslate(0, stockY, zSign*0.08).
			mul(mshpaRotX(zSign * (math.Pi*0.5 + 0.03)))
		oak.addTaperedBox(beamT, 0.24, 0.24, 0.14, 0.15, stockHalfLen-0.08)

		// Iron binding hoops clasping the oak stock halves.
		for _, dist := range []float64{0.20, 0.52, 0.82} {
			frac := dist / stockHalfLen
			wHoop := mshpaLerp(0.255, 0.158, frac)
			hHoop := mshpaLerp(0.258, 0.168, frac)
			hoopT := mshpaTranslate(0, stockY-dist*0.03, zSign*dist)
			hw.addBox(hoopT, wHoop, hHoop, 0.045)
		}

		// Forged iron end-cap plate on each stock tip.
		capT := mshpaTranslate(0, stockY-stockHalfLen*0.03, zSign*(stockHalfLen+0.012))
		hw.addBox(capT, 0.155, 0.165, 0.024)

		// Protruding forged bolt heads / treenails along the timber stock.
		for _, dist := range []float64{0.34, 0.66} {
			for _, xSign := range []float64{-1, 1} {
				frac := dist / stockHalfLen
				hx := mshpaLerp(0.125, 0.075, frac)
				boltT := mshpaTranslate(xSign*hx, stockY-dist*0.03, zSign*dist).
					mul(mshpaRotZ(-xSign * math.Pi * 0.5))
				hw.addCylinder(boltT, 0.022, 0.022, 0.022, 6, true, true)
			}
		}
	}

	// Heavy D-shackle + forged anchor ring at the top of the shank.
	shackleT := mshpaTranslate(0, 2.48, 0)
	chainSub.addShackle(chainSub, hw, shackleT, 0.22, 0.26, 0.036)

	ringCenter := mshpaVec3{0, 2.86, 0}
	ringT := mshpaTranslate(ringCenter.x, ringCenter.y, ringCenter.z).mul(mshpaRotY(math.Pi * 0.22))
	chainSub.addTorus(ringT, 0.21, 0.038, 24, 10)

	// Lower shank & crown barnacle sites.
	sites = append(sites,
		mshpaSurfaceSite{pos: mshpaVec3{0, 0.18, 0.14}, normal: mshpaVec3{0, -0.2, 1}.norm(), scale: 1.1},
		mshpaSurfaceSite{pos: mshpaVec3{0, 0.22, -0.14}, normal: mshpaVec3{0, -0.1, -1}.norm(), scale: 1.0},
		mshpaSurfaceSite{pos: mshpaVec3{0.12, 0.65, 0.04}, normal: mshpaVec3{1, 0, 0.3}.norm(), scale: 0.9},
		mshpaSurfaceSite{pos: mshpaVec3{-0.11, 0.92, -0.05}, normal: mshpaVec3{-1, 0, -0.4}.norm(), scale: 0.8},
	)

	// Attach chain to the side of the anchor ring.
	attachPt := mshpaVec3{0.18 + rng.rangeF(-0.02, 0.02), 2.84, 0.08}
	return attachPt, 0.85, sites
}

// ============================================================================
// Style 2: Modern Stockless Naval Cruiser Anchor
// ============================================================================

func mshpaBuildStockless(subs *[mshpaMatCount]mshpaSubmesh, opts mshpaOptions, rng *mshpaRNG) (mshpaVec3, float64, []mshpaSurfaceSite) {
	metal := &subs[mshpaMatForgedMetal]
	hw := &subs[mshpaMatHardware]
	chainSub := &subs[mshpaMatChainIron]

	var sites []mshpaSurfaceSite

	// Massive cast-steel pivoting twin-fluke crown box (Hall / Baldt naval cruiser pattern).
	// Crown rests cleanly at y=0..0.52.
	crownPivotY := 0.32
	flukeTilt := 0.22 + rng.rangeF(-0.05, 0.05) // Subtle realistic pivot angle of the twin flukes
	crownT := mshpaTranslate(0, crownPivotY, 0).mul(mshpaRotX(flukeTilt))

	// Central crown housing block with chamfered shoulders.
	metal.addTaperedBox(crownT.mul(mshpaTranslate(0, -0.26, 0)), 1.06, 0.50, 1.24, 0.42, 0.46)
	// Lower curved crown belly shoe.
	metal.addTaperedBox(crownT.mul(mshpaTranslate(0, -0.34, 0)), 0.78, 0.36, 1.06, 0.50, 0.10)

	// Front and rear stabilizer tripping palms (force flukes to bite into seabed).
	for _, zSign := range []float64{-1, 1} {
		tripT := crownT.mul(mshpaTranslate(0, -0.06, zSign*0.26)).mul(mshpaRotX(zSign * 0.28))
		metal.addTaperedBox(tripT, 0.92, 0.16, 0.74, 0.10, 0.22)
		// Reinforced central tripping rib.
		ribT := crownT.mul(mshpaTranslate(0, -0.10, zSign*0.30))
		metal.addBox(ribT, 0.14, 0.30, 0.10)
	}

	// Horizontal forged hinge trunnion pin passing through the crown box + bolted end caps.
	pinT := crownT.mul(mshpaRotZ(math.Pi * 0.5)).mul(mshpaTranslate(0, -0.64, 0))
	hw.addCylinder(pinT, 0.095, 0.095, 1.28, 12, true, true)
	for _, xSign := range []float64{-1, 1} {
		capT := crownT.mul(mshpaTranslate(xSign*0.60, 0, 0)).mul(mshpaRotZ(-xSign * math.Pi * 0.5))
		hw.addCylinder(capT, 0.135, 0.120, 0.065, 8, true, true)
	}

	// Twin broad naval cruiser flukes rising from the crown shoulders.
	for _, xSign := range []float64{-1, 1} {
		flukeBaseT := crownT.
			mul(mshpaTranslate(xSign*0.48, 0.14, 0)).
			mul(mshpaRotZ(-xSign * 0.16))

		// Thick armored lower fluke blade.
		metal.addTaperedBox(flukeBaseT, 0.42, 0.24, 0.34, 0.16, 0.68)
		// Tapered pointed fluke tip.
		metal.addTaperedBox(flukeBaseT.mul(mshpaTranslate(0, 0.68, 0)), 0.34, 0.16, 0.06, 0.04, 0.44)

		// Central longitudinal stiffening spine ridge on both faces of the fluke.
		for _, zSign := range []float64{-1, 1} {
			ridgeT := flukeBaseT.mul(mshpaTranslate(0, 0.04, zSign*0.11))
			metal.addTaperedBox(ridgeT, 0.11, 0.07, 0.05, 0.03, 0.92)
		}

		// Heavy side shoulder cheek gusset.
		cheekT := crownT.mul(mshpaTranslate(xSign*0.56, 0.08, 0)).mul(mshpaRotZ(-xSign * 0.25))
		metal.addBox(cheekT, 0.16, 0.34, 0.32)

		// Barnacle sites on crown & flukes.
		pCrown := crownT.point(mshpaVec3{xSign * 0.45, -0.05, 0.25})
		pFluke := flukeBaseT.point(mshpaVec3{0, 0.42, 0.12})
		sites = append(sites,
			mshpaSurfaceSite{pos: pCrown, normal: mshpaVec3{xSign * 0.3, -0.2, 0.9}.norm(), scale: 1.15},
			mshpaSurfaceSite{pos: pFluke, normal: mshpaVec3{xSign * 0.2, 0.1, 0.95}.norm(), scale: 0.95},
		)
	}

	// Massive tapered forged rectangular naval shank rising from crown pivot to shackle head.
	metal.addTaperedBox(mshpaTranslate(0, crownPivotY, 0), 0.28, 0.26, 0.18, 0.17, 1.96)
	// Reinforced collar flange near base of shank.
	hw.addBox(mshpaTranslate(0, crownPivotY+0.26, 0), 0.32, 0.09, 0.30)
	// Forged inspection pad & raised naval weight boss on front of shank.
	hw.addBox(mshpaTranslate(0, 1.28, 0.115), 0.15, 0.24, 0.025)
	// Heavy forged top shackle eye lug.
	metal.addTaperedBox(mshpaTranslate(0, 2.26, 0), 0.22, 0.20, 0.16, 0.15, 0.22)

	// Heavy naval bow shackle + forged swivel link at top.
	chainSub.addShackle(chainSub, hw, mshpaTranslate(0, 2.42, 0), 0.26, 0.32, 0.044)
	// Top swivel oval link.
	swivelT := mshpaTranslate(0, 2.86, 0).mul(mshpaRotZ(math.Pi * 0.5)).mul(mshpaRotY(0.18))
	chainSub.addStudLink(swivelT, 0.34, 0.21, 0.038)

	sites = append(sites,
		mshpaSurfaceSite{pos: mshpaVec3{0, 0.68, 0.14}, normal: mshpaVec3{0, 0, 1}, scale: 1.0},
		mshpaSurfaceSite{pos: mshpaVec3{0, 0.92, -0.13}, normal: mshpaVec3{0, 0, -1}, scale: 0.9},
		mshpaSurfaceSite{pos: crownT.point(mshpaVec3{0, -0.12, -0.26}), normal: mshpaVec3{0, -0.2, -1}.norm(), scale: 1.1},
	)

	attachPt := mshpaVec3{0.10 + rng.rangeF(-0.02, 0.02), 2.94, 0.04}
	return attachPt, 0.88, sites
}

// ============================================================================
// Style 3: Heavy 4-Fluke Maritime Grapnel Anchor
// ============================================================================

func mshpaBuildGrapnel(subs *[mshpaMatCount]mshpaSubmesh, opts mshpaOptions, rng *mshpaRNG) (mshpaVec3, float64, []mshpaSurfaceSite) {
	metal := &subs[mshpaMatForgedMetal]
	hw := &subs[mshpaMatHardware]
	chainSub := &subs[mshpaMatChainIron]

	var sites []mshpaSurfaceSite

	// Bottom crown finial spike and forged hub.
	metal.addCylinder(mshpaTranslate(0, 0.0, 0), 0.018, 0.095, 0.14, 8, true, false)
	metal.addCylinder(mshpaTranslate(0, 0.14, 0), 0.135, 0.155, 0.24, 8, true, true)

	// Tapered octagonal forged central shank.
	metal.addCylinder(mshpaTranslate(0, 0.36, 0), 0.105, 0.068, 1.66, 8, false, true)

	// Decorative & structural forged collar bands along shank.
	for _, cy := range []float64{0.44, 1.12, 1.78} {
		frac := (cy - 0.36) / 1.66
		r := mshpaLerp(0.118, 0.082, frac)
		hw.addCylinder(mshpaTranslate(0, cy, 0), r, r, 0.06, 8, true, true)
	}

	// Four radially symmetric curved forged arms & barbed palm flukes at 90° intervals.
	for k := 0; k < 4; k++ {
		yaw := float64(k)*math.Pi*0.5 + math.Pi*0.25
		rot := mshpaRotY(yaw)

		const armSteps = 14
		armPts := make([]mshpaVec3, armSteps)
		armRads := make([]float64, armSteps)
		for i := 0; i < armSteps; i++ {
			u := float64(i) / float64(armSteps-1)
			// Sweep outward along local +X then curve sharply upward into grapnel hook.
			ang := -math.Pi*0.52 + u*math.Pi*0.72
			rx := 0.56
			ry := 0.52
			lx := rx * math.Cos(ang) * math.Pow(u, 0.68)
			if i == 0 {
				lx = 0.04
			}
			ly := 0.24 + 0.44 + ry*math.Sin(ang)
			if i == 0 {
				ly = 0.24
			}
			armPts[i] = rot.point(mshpaVec3{lx, ly, 0})
			armRads[i] = mshpaLerp(0.082, 0.042, u)
		}
		metal.addTube(armPts, armRads, 8, false, true)

		// Barbed triangular fluke palm at each arm tip.
		tipPos := armPts[armSteps-1]
		prevPos := armPts[armSteps-2]
		armDir := tipPos.sub(prevPos).norm()
		radialOut := rot.vec(mshpaVec3{1, 0, 0}).norm()
		inwardDir := armDir.sub(radialOut.scale(0.32)).norm()
		palmRight := rot.vec(mshpaVec3{0, 0, 1}).norm()
		palmFwd := inwardDir.cross(palmRight).norm()
		palmRight = palmFwd.cross(inwardDir).norm()
		palmT := mshpaTransform{
			pos:   tipPos.sub(inwardDir.scale(0.08)),
			right: palmRight,
			up:    inwardDir,
			fwd:   palmFwd,
		}
		metal.addFlukePalm(palmT, 0.40, 0.30, 0.085)

		sites = append(sites,
			mshpaSurfaceSite{pos: armPts[4], normal: radialOut.add(mshpaVec3{0, -0.35, 0}).norm(), scale: 0.85},
			mshpaSurfaceSite{pos: armPts[9], normal: palmFwd, scale: 0.75},
		)
	}

	// Forged welded top eye loop + heavy D-shackle + anchor ring.
	eyeT := mshpaTranslate(0, 2.08, 0)
	metal.addTorus(eyeT, 0.095, 0.036, 16, 8)
	chainSub.addShackle(chainSub, hw, mshpaTranslate(0, 2.15, 0), 0.18, 0.22, 0.032)
	ringT := mshpaTranslate(0, 2.48, 0).mul(mshpaRotY(0.35))
	chainSub.addTorus(ringT, 0.16, 0.032, 22, 10)

	sites = append(sites,
		mshpaSurfaceSite{pos: mshpaVec3{0.10, 0.26, 0.06}, normal: mshpaVec3{1, 0, 0.5}.norm(), scale: 0.9},
		mshpaSurfaceSite{pos: mshpaVec3{-0.08, 0.62, -0.05}, normal: mshpaVec3{-1, 0, -0.6}.norm(), scale: 0.8},
	)

	attachPt := mshpaVec3{0.14 + rng.rangeF(-0.015, 0.015), 2.47, 0.05}
	return attachPt, 0.72, sites
}

// ============================================================================
// Coiled Stud-Link Anchor Chain
// ============================================================================

func mshpaBuildCoiledChain(chainSub *mshpaSubmesh, attachPt mshpaVec3, baseRadius float64, rng *mshpaRNG) []mshpaSurfaceSite {
	linkLen := 0.24
	linkW := 0.145
	wireR := 0.025
	// Pitch between successive interlocking links along the path.
	pitch := linkLen - wireR*3.4

	// Build a smooth 3D polyline: catenary drop from shackle ring to ground, then spiral coil on the deck.
	pathPts := make([]mshpaVec3, 0, 96)

	// Phase 1: Hanging catenary drop from attachPt down to deck contact point.
	dropEnd := mshpaVec3{baseRadius * 0.78, 0.065, baseRadius * 0.24}
	const dropSteps = 22
	for i := 0; i <= dropSteps; i++ {
		u := float64(i) / float64(dropSteps)
		// Smooth outward belly curve dropping cleanly to the ground.
		x := mshpaLerp(attachPt.x, dropEnd.x, math.Pow(u, 0.82)) + 0.12*math.Sin(u*math.Pi)
		z := mshpaLerp(attachPt.z, dropEnd.z, u) + 0.08*math.Sin(u*math.Pi)
		y := mshpaLerp(attachPt.y, dropEnd.y, math.Pow(u, 1.35))
		pathPts = append(pathPts, mshpaVec3{x, y, z})
	}

	// Phase 2: Heavy spiral coil resting on the ground around the base of the anchor.
	startAngle := math.Atan2(dropEnd.z, dropEnd.x)
	startRad := math.Hypot(dropEnd.x, dropEnd.z)
	const coilSteps = 64
	coilTurns := 1.45 + rng.rangeF(-0.10, 0.12)
	for i := 1; i <= coilSteps; i++ {
		u := float64(i) / float64(coilSteps)
		ang := startAngle + u*coilTurns*2*math.Pi
		rad := startRad + u*0.34 + 0.03*math.Sin(u*5.0*math.Pi+rng.rangeF(0, 0.15))
		// Keep chain links resting cleanly near the ground with slight overlap lift on outer turn.
		y := 0.062 + 0.012*math.Max(0, u-0.65)
		pathPts = append(pathPts, mshpaVec3{rad * math.Cos(ang), y, rad * math.Sin(ang)})
	}

	// Resample pathPts at uniform arc-length intervals equal to link pitch.
	sampled := mshpaResamplePolyline(pathPts, pitch)
	var sites []mshpaSurfaceSite

	for i := 0; i < len(sampled)-1; i++ {
		p0 := sampled[i]
		p1 := sampled[i+1]
		mid := p0.add(p1).scale(0.5)
		tangent := p1.sub(p0).norm()

		// Choose link roll: alternate 90° so consecutive stud-links interlock cleanly.
		refUp := mshpaVec3{0, 1, 0}
		if math.Abs(tangent.dot(refUp)) > 0.92 {
			refUp = mshpaVec3{0, 0, 1}
		}
		side := tangent.cross(refUp).norm()
		up := side.cross(tangent).norm()

		if i%2 == 1 {
			side, up = up, side.scale(-1)
		}
		// Subtle deterministic link twist jitter on deck-resting links.
		if mid.y < 0.18 {
			jitter := rng.rangeF(-0.14, 0.14)
			c, sn := math.Cos(jitter), math.Sin(jitter)
			newSide := side.scale(c).add(up.scale(sn))
			newUp := up.scale(c).sub(side.scale(sn))
			side, up = newSide, newUp
		}

		linkT := mshpaTransform{
			pos:   mid,
			right: tangent,
			up:    side,
			fwd:   up,
		}
		chainSub.addStudLink(linkT, linkLen, linkW, wireR)

		// Collect barnacle sites on ground-resting chain links.
		if mid.y < 0.16 && i%5 == 0 {
			sites = append(sites, mshpaSurfaceSite{
				pos:    mid.add(mshpaVec3{0, wireR * 1.1, 0}),
				normal: mshpaVec3{0, 1, 0},
				scale:  0.65,
			})
		}
	}

	return sites
}

func mshpaResamplePolyline(pts []mshpaVec3, step float64) []mshpaVec3 {
	if len(pts) < 2 || step <= 1e-6 {
		return pts
	}
	out := []mshpaVec3{pts[0]}
	accum := 0.0
	prev := pts[0]
	for i := 1; i < len(pts); i++ {
		cur := pts[i]
		seg := cur.sub(prev)
		segLen := seg.length()
		if segLen < 1e-9 {
			continue
		}
		dir := seg.scale(1.0 / segLen)
		rem := segLen
		p := prev
		for accum+rem >= step {
			need := step - accum
			p = p.add(dir.scale(need))
			out = append(out, p)
			rem -= need
			accum = 0
		}
		accum += rem
		prev = cur
	}
	return out
}

// ============================================================================
// Corrosion Patina & Calcareous Barnacle Encrustation
// ============================================================================

func mshpaAddCorrosionAndBarnacles(subs *[mshpaMatCount]mshpaSubmesh, sites []mshpaSurfaceSite, wear float64, rng *mshpaRNG) {
	patina := &subs[mshpaMatPatina]
	barnacle := &subs[mshpaMatBarnacle]

	w := mshpaClamp(wear, 0, 1)
	for _, site := range sites {
		if rng.float01() > 0.25+0.75*w {
			continue
		}
		basis := mshpaBasisFromUp(site.pos, site.normal)

		// Flaking corrosion / patina crust patch beneath the barnacle cluster.
		patchR := (0.045 + 0.055*w) * site.scale * rng.rangeF(0.8, 1.25)
		patchH := 0.010 + 0.012*w
		patina.addCylinder(basis, patchR, patchR*0.72, patchH, 7, false, true)

		// Cluster of ribbed calcareous conical barnacle shells.
		count := 2 + int(math.Round(w*5.0))
		for b := 0; b < count; b++ {
			ang := rng.rangeF(0, 2*math.Pi)
			dist := rng.rangeF(0, patchR*0.78)
			lx := dist * math.Cos(ang)
			lz := dist * math.Sin(ang)
			bRad := (0.016 + 0.018*w) * site.scale * rng.rangeF(0.65, 1.35)
			bH := bRad * rng.rangeF(0.75, 1.25)
			tiltX := rng.rangeF(-0.22, 0.22)
			tiltZ := rng.rangeF(-0.22, 0.22)

			bt := basis.mul(mshpaTranslate(lx, patchH*0.5, lz)).mul(mshpaRotX(tiltX)).mul(mshpaRotZ(tiltZ))
			// Truncated volcanic cone shell (wider base, narrow crater rim).
			barnacle.addCylinder(bt, bRad, bRad*0.42, bH, 6, false, true)
		}
	}
}
