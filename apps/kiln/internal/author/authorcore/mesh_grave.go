package authorcore

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultMeshGraveStyle is the default Gothic monument style.
	DefaultMeshGraveStyle = "headstone"
	// DefaultMeshGraveHeight is the default total monument height in metres.
	DefaultMeshGraveHeight = 1.2
	// DefaultMeshGraveWidth is the default monument width in metres.
	DefaultMeshGraveWidth = 0.65
	// DefaultMeshGraveTilt is the default weathered lean angle in degrees.
	DefaultMeshGraveTilt = 0.0
	// MinMeshGraveTilt is the minimum allowed weathered lean angle in degrees.
	MinMeshGraveTilt = -25.0
	// MaxMeshGraveTilt is the maximum allowed weathered lean angle in degrees.
	MaxMeshGraveTilt = 25.0
	// DefaultMeshGraveWear is the default corner chipping and weathering intensity (0..1).
	DefaultMeshGraveWear = 0.25
	// DefaultMeshGraveStoneColor is the default weathered granite sRGB hex colour.
	DefaultMeshGraveStoneColor = "#7a7d78"
	// DefaultMeshGraveMoundColor is the default earthy soil/moss sRGB hex colour.
	DefaultMeshGraveMoundColor = "#4b4335"
	// DefaultMeshGraveSeed is the default deterministic RNG seed.
	DefaultMeshGraveSeed int64 = 1

	mgrvMinDim = 0.1
	mgrvMaxDim = 20.0
)

var mgrvValidStyles = []string{"headstone", "cross", "obelisk", "sarcophagus", "pointed"}

// MeshGraveStyles returns the supported procedural grave monument styles.
func MeshGraveStyles() []string {
	out := make([]string, len(mgrvValidStyles))
	copy(out, mgrvValidStyles)
	return out
}

// ParseMeshGraveStyle validates and normalizes a grave monument style name.
func ParseMeshGraveStyle(s string) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(s))
	if norm == "" {
		return DefaultMeshGraveStyle, nil
	}
	for _, valid := range mgrvValidStyles {
		if norm == valid {
			return valid, nil
		}
	}
	return "", fmt.Errorf("gen mesh grave: unknown style %q (want one of: %s)", s, strings.Join(mgrvValidStyles, ", "))
}

// ParseMeshGraveColor parses an sRGB #RRGGBB (or RRGGBB) hex string into linear RGB [0, 1].
func ParseMeshGraveColor(s string) ([3]float32, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) != 6 {
		return [3]float32{}, fmt.Errorf("gen mesh grave: color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("gen mesh grave: invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(mgrvSRGBToLinear(r)),
		float32(mgrvSRGBToLinear(g)),
		float32(mgrvSRGBToLinear(b)),
	}, nil
}

func mgrvSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// MeshGraveOptions configures BuildMeshGraveBuilt and BuildMeshGraveGLB.
type MeshGraveOptions struct {
	// Style selects the monument geometry: headstone, cross, obelisk, sarcophagus, or pointed.
	Style string
	// Height is the total monument height in metres (default 1.2).
	Height float64
	// Width is the monument width in metres (default 0.65).
	Width float64
	// Tilt is the weathered lean angle in degrees (-25..25, default 0).
	Tilt float64
	// Wear controls deterministic corner chipping and surface irregularity (0..1, default 0.25).
	Wear float64
	// Mound adds an earthy burial mound and stone border curb in front of the monument.
	Mound bool
	// StoneColor is the sRGB #RRGGBB hex colour for the carved stone material.
	StoneColor string
	// MoundColor is the sRGB #RRGGBB hex colour for the burial mound material.
	MoundColor string
	// Seed controls deterministic chipping, wear and mound irregularity.
	Seed int64
}

// DefaultMeshGraveOptions returns the default procedural grave monument settings.
func DefaultMeshGraveOptions() MeshGraveOptions {
	return MeshGraveOptions{
		Style:      DefaultMeshGraveStyle,
		Height:     DefaultMeshGraveHeight,
		Width:      DefaultMeshGraveWidth,
		Tilt:       DefaultMeshGraveTilt,
		Wear:       DefaultMeshGraveWear,
		Mound:      false,
		StoneColor: DefaultMeshGraveStoneColor,
		MoundColor: DefaultMeshGraveMoundColor,
		Seed:       DefaultMeshGraveSeed,
	}
}

// MeshGraveReport summarizes the generated cemetery monument mesh, materials and bounds.
type MeshGraveReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Height     float64    `json:"height"`
	Width      float64    `json:"width"`
	Tilt       float64    `json:"tilt"`
	Wear       float64    `json:"wear"`
	Mound      bool       `json:"mound"`
	StoneColor string     `json:"stoneColor"`
	MoundColor string     `json:"moundColor,omitempty"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	Bytes      int        `json:"bytes,omitempty"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

func mgrvNormalizeOptions(o *MeshGraveOptions) (stoneLin, moundLin [3]float32, err error) {
	style, err := ParseMeshGraveStyle(o.Style)
	if err != nil {
		return [3]float32{}, [3]float32{}, err
	}
	o.Style = style

	if math.IsNaN(o.Height) || math.IsInf(o.Height, 0) || o.Height < 0 {
		return [3]float32{}, [3]float32{}, fmt.Errorf("gen mesh grave: height must be in [%.1f, %.1f], got %v", mgrvMinDim, mgrvMaxDim, o.Height)
	}
	if o.Height == 0 {
		o.Height = DefaultMeshGraveHeight
	}
	if o.Height < mgrvMinDim || o.Height > mgrvMaxDim {
		return [3]float32{}, [3]float32{}, fmt.Errorf("gen mesh grave: height must be in [%.1f, %.1f], got %v", mgrvMinDim, mgrvMaxDim, o.Height)
	}

	if math.IsNaN(o.Width) || math.IsInf(o.Width, 0) || o.Width < 0 {
		return [3]float32{}, [3]float32{}, fmt.Errorf("gen mesh grave: width must be in [%.1f, %.1f], got %v", mgrvMinDim, mgrvMaxDim, o.Width)
	}
	if o.Width == 0 {
		o.Width = DefaultMeshGraveWidth
	}
	if o.Width < mgrvMinDim || o.Width > mgrvMaxDim {
		return [3]float32{}, [3]float32{}, fmt.Errorf("gen mesh grave: width must be in [%.1f, %.1f], got %v", mgrvMinDim, mgrvMaxDim, o.Width)
	}

	if math.IsNaN(o.Tilt) || math.IsInf(o.Tilt, 0) || o.Tilt < MinMeshGraveTilt || o.Tilt > MaxMeshGraveTilt {
		return [3]float32{}, [3]float32{}, fmt.Errorf("gen mesh grave: tilt must be in [%.0f, %.0f] degrees, got %v", MinMeshGraveTilt, MaxMeshGraveTilt, o.Tilt)
	}
	if math.IsNaN(o.Wear) || math.IsInf(o.Wear, 0) || o.Wear < 0 || o.Wear > 1 {
		return [3]float32{}, [3]float32{}, fmt.Errorf("gen mesh grave: wear must be in [0, 1], got %v", o.Wear)
	}

	if strings.TrimSpace(o.StoneColor) == "" {
		o.StoneColor = DefaultMeshGraveStoneColor
	}
	stoneLin, err = ParseMeshGraveColor(o.StoneColor)
	if err != nil {
		return [3]float32{}, [3]float32{}, diag.Usagef("-stone-color: %v", err)
	}

	if strings.TrimSpace(o.MoundColor) == "" {
		o.MoundColor = DefaultMeshGraveMoundColor
	}
	moundLin, err = ParseMeshGraveColor(o.MoundColor)
	if err != nil {
		return [3]float32{}, [3]float32{}, diag.Usagef("-mound-color: %v", err)
	}

	return stoneLin, moundLin, nil
}

// BuildMeshGraveGLB generates a procedural Gothic cemetery monument and writes a deterministic GLB atomically to outPath.
func BuildMeshGraveGLB(outPath string, opts MeshGraveOptions) (MeshGraveReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshGraveReport{}, errors.New("gen mesh grave: output path is required")
	}
	built, rep, err := BuildMeshGraveBuilt(opts)
	if err != nil {
		return MeshGraveReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshGraveReport{}, fmt.Errorf("gen mesh grave: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshGraveReport{}, fmt.Errorf("gen mesh grave: mkdir: %w", err)
	}
	if err := mgrvWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshGraveReport{}, fmt.Errorf("gen mesh grave: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

// BuildMeshGraveBuilt generates a procedural Gothic cemetery monument as an in-memory scenemodel.Built.
func BuildMeshGraveBuilt(opts MeshGraveOptions) (*scenemodel.Built, MeshGraveReport, error) {
	stoneLin, moundLin, err := mgrvNormalizeOptions(&opts)
	if err != nil {
		return nil, MeshGraveReport{}, err
	}

	baseStone := &mgrvBuilder{}
	upperStone := &mgrvBuilder{}
	moundBuf := &mgrvBuilder{}

	var (
		tiltPivotY float64
		moundStart float64
		moundWidth float64
		moundLen   float64
	)

	switch opts.Style {
	case "headstone":
		tiltPivotY, moundStart = mgrvBuildHeadstone(baseStone, upperStone, opts.Width, opts.Height)
		moundWidth = opts.Width * 1.15
		moundLen = math.Max(1.4, opts.Width*2.35)
	case "cross":
		tiltPivotY, moundStart = mgrvBuildCross(baseStone, upperStone, opts.Width, opts.Height)
		moundWidth = opts.Width * 1.15
		moundLen = math.Max(1.4, opts.Width*2.35)
	case "obelisk":
		tiltPivotY, moundStart = mgrvBuildObelisk(baseStone, upperStone, opts.Width, opts.Height)
		moundWidth = opts.Width * 1.20
		moundLen = math.Max(1.5, opts.Width*2.40)
	case "sarcophagus":
		tiltPivotY, moundStart = mgrvBuildSarcophagus(baseStone, upperStone, opts.Width, opts.Height)
		moundWidth = opts.Width * 1.48
		moundLen = moundStart * 2.15
	case "pointed":
		tiltPivotY, moundStart = mgrvBuildPointed(baseStone, upperStone, opts.Width, opts.Height)
		moundWidth = opts.Width * 1.18
		moundLen = math.Max(1.4, opts.Width*2.35)
	}

	// Apply weathered lean tilt to the upper monument around (0, tiltPivotY, 0),
	// sinking it slightly into the plinth so it never floats on the lifted side.
	if opts.Tilt != 0 {
		rad := opts.Tilt * math.Pi / 180.0
		sink := math.Abs(math.Sin(rad)) * opts.Width * 0.14
		if sink > tiltPivotY*0.65 {
			sink = tiltPivotY * 0.65
		}
		upperStone.RotateZ(0, tiltPivotY, rad)
		upperStone.Translate(0, -sink, 0)
	}

	// Combine stone submesh (base plinth + tilted upper monument).
	stoneBuf := &mgrvBuilder{}
	stoneBuf.InternalAppendBuilder(baseStone)
	stoneBuf.InternalAppendBuilder(upperStone)

	// Optional burial mound + stone border curb.
	if opts.Mound {
		moundH := math.Min(0.24, math.Max(0.10, opts.Height*0.16))
		if opts.Style == "sarcophagus" {
			mgrvAddSarcophagusCurbAndMound(stoneBuf, moundBuf, moundWidth, moundLen, moundH*0.75, opts.Wear, opts.Seed)
		} else {
			mgrvAddCurbAndMound(stoneBuf, moundBuf, moundStart, moundWidth, moundLen, moundH, opts.Wear, opts.Seed)
		}
	}

	// Apply deterministic stone chipping & organic surface irregularity while keeping Y = 0 base grounded.
	if opts.Wear > 0 {
		scale := math.Min(opts.Width, opts.Height)
		stoneBuf.applyStoneWear(opts.Wear, scale, opts.Seed)
	}

	// Enforce strict grounding at Y = 0 across all submeshes.
	minY := stoneBuf.minY()
	if opts.Mound && moundBuf.numVerts() > 0 {
		if my := moundBuf.minY(); my < minY {
			minY = my
		}
	}
	if math.IsInf(minY, 0) || math.IsNaN(minY) {
		minY = 0
	}
	if minY != 0 {
		stoneBuf.Translate(0, -minY, 0)
		if opts.Mound && moundBuf.numVerts() > 0 {
			moundBuf.Translate(0, -minY, 0)
		}
	}

	// Recompute outward unit normals and clean box-projected UVs after all deformations.
	stoneMesh := stoneBuf.ToRender3DMesh(false)
	mgrvRefreshTangents(&stoneMesh)

	stoneRough := float32(math.Min(0.98, 0.80+0.15*opts.Wear))
	stoneMat := scenemodel.Material{
		Name:      "grave_stone",
		BaseColor: math3d.Vec4{X: stoneLin[0], Y: stoneLin[1], Z: stoneLin[2], W: 1},
		Metallic:  0.0,
		Roughness: stoneRough,
	}

	parts := []scenemodel.Part{
		{
			Mesh:       stoneMesh,
			MeshID:     0,
			MaterialID: 0,
			Material:   stoneMat,
		},
	}
	matNames := []string{stoneMat.Name}
	totalVerts := len(stoneMesh.Positions)
	totalTris := len(stoneMesh.Indices) / 3

	if opts.Mound && moundBuf.numVerts() > 0 {
		moundMesh := moundBuf.ToRender3DMesh(true)
		mgrvRefreshTangents(&moundMesh)
		moundMat := scenemodel.Material{
			Name:      "grave_mound",
			BaseColor: math3d.Vec4{X: moundLin[0], Y: moundLin[1], Z: moundLin[2], W: 1},
			Metallic:  0.0,
			Roughness: 0.95,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       moundMesh,
			MeshID:     1,
			MaterialID: 1,
			Material:   moundMat,
		})
		matNames = append(matNames, moundMat.Name)
		totalVerts += len(moundMesh.Positions)
		totalTris += len(moundMesh.Indices) / 3
	}

	var bMin, bMax [3]float64
	hasBounds := false
	localBounds := math3d.AABBEmpty()
	for i := range parts {
		for _, p := range parts[i].Mesh.Positions {
			localBounds = localBounds.ExpandPoint(p)
			mgrvAccumBounds([3]float64{float64(p.X), float64(p.Y), float64(p.Z)}, &bMin, &bMax, &hasBounds)
		}
	}

	root := scene3d.NewNode("root")
	monumentNode := scene3d.NewNode("grave_" + opts.Style)
	monumentNode.SetLocalBounds(localBounds)
	root.AddChild(monumentNode)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{monumentNode.Name: monumentNode},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   monumentNode,
				Object: monumentNode.Name,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshGraveReport{
		Style:      opts.Style,
		Height:     opts.Height,
		Width:      opts.Width,
		Tilt:       opts.Tilt,
		Wear:       opts.Wear,
		Mound:      opts.Mound,
		StoneColor: opts.StoneColor,
		Seed:       opts.Seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  bMin,
		BoundsMax:  bMax,
	}
	if opts.Mound {
		rep.MoundColor = opts.MoundColor
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Style builders
// ---------------------------------------------------------------------------

// mgrvBuildHeadstone builds a classic arched/shouldered gothic tombstone slab on a stepped stone plinth
// with a recessed front epitaph panel and relief inscription bands.
func mgrvBuildHeadstone(base, upper *mgrvBuilder, width, height float64) (tiltPivotY, moundStartZ float64) {
	slabDepth := math.Max(0.10, width*0.24)
	plinth1H := height * 0.10
	plinth2H := height * 0.08
	plinthTop := plinth1H + plinth2H

	// Two-tier stepped stone plinth grounded at Y = 0.
	p1W, p1D := width*1.26, slabDepth*2.20
	p2W, p2D := width*1.10, slabDepth*1.65
	mgrvAddBox(base, 0, 0, 0, p1W, plinth1H, p1D, 4, 1, 2)
	mgrvAddFrustum(base, 0, 0, plinth1H, plinthTop, p2W, p2D, p2W*0.95, p2D*0.92, 1)

	// Arched/shouldered slab profile in XY (CCW).
	slabBottom := plinthTop - plinth2H*0.25
	slabH := height - slabBottom
	hw := width * 0.5
	shoulderY := slabBottom + slabH*0.60
	archBaseY := slabBottom + slabH*0.70
	archR := hw * 0.72
	// Ensure arch crown hits exact height.
	archCenterY := height - archR
	if archCenterY < archBaseY {
		archCenterY = archBaseY
		archR = height - archCenterY
	}

	profile := make([][2]float64, 0, 32)
	// Bottom edge (left to right)
	profile = append(profile, [2]float64{-hw, slabBottom})
	profile = append(profile, [2]float64{0, slabBottom})
	profile = append(profile, [2]float64{hw, slabBottom})
	// Right vertical edge
	for i := 1; i <= 4; i++ {
		t := float64(i) / 4.0
		profile = append(profile, [2]float64{hw, slabBottom + t*(shoulderY-slabBottom)})
	}
	// Right shoulder step inward
	profile = append(profile, [2]float64{hw * 0.88, shoulderY + (archBaseY-shoulderY)*0.55})
	profile = append(profile, [2]float64{archR, archCenterY})
	// Semicircular/gothic arched crown (right to left)
	const archSegs = 12
	for i := 1; i < archSegs; i++ {
		ang := math.Pi * float64(i) / float64(archSegs)
		x := archR * math.Cos(ang)
		y := archCenterY + archR*math.Sin(ang)
		profile = append(profile, [2]float64{x, y})
	}
	profile = append(profile, [2]float64{-archR, archCenterY})
	// Left shoulder step outward
	profile = append(profile, [2]float64{-hw * 0.88, shoulderY + (archBaseY-shoulderY)*0.55})
	profile = append(profile, [2]float64{-hw, shoulderY})
	// Left vertical edge down
	for i := 3; i >= 1; i-- {
		t := float64(i) / 4.0
		profile = append(profile, [2]float64{-hw, slabBottom + t*(shoulderY-slabBottom)})
	}

	mgrvAddExtrudedProfile(upper, profile, -slabDepth*0.5, slabDepth*0.5, 2)

	// Recessed front epitaph panel: proud stone border frame + subtle inscription lines.
	frameZ0 := slabDepth * 0.5
	frameThick := math.Min(0.028, slabDepth*0.18)
	panelW := width * 0.72
	panelBottom := plinthTop + slabH*0.14
	panelTop := shoulderY - slabH*0.03
	panelH := panelTop - panelBottom
	bar := math.Min(0.045, width*0.065)
	if panelH > bar*3 {
		// Left & right frame rails
		mgrvAddBox(upper, -panelW*0.5+bar*0.5, panelBottom, frameZ0+frameThick*0.5, bar, panelH, frameThick, 1, 3, 1)
		mgrvAddBox(upper, panelW*0.5-bar*0.5, panelBottom, frameZ0+frameThick*0.5, bar, panelH, frameThick, 1, 3, 1)
		// Top & bottom frame rails
		mgrvAddBox(upper, 0, panelBottom, frameZ0+frameThick*0.5, panelW-bar*2, bar, frameThick, 2, 1, 1)
		mgrvAddBox(upper, 0, panelTop-bar, frameZ0+frameThick*0.5, panelW-bar*2, bar, frameThick, 2, 1, 1)

		// Three subtle horizontal epitaph relief lines inside panel
		lineThick := frameThick * 0.45
		lineH := math.Min(0.016, panelH*0.045)
		for row := 0; row < 3; row++ {
			ly := panelTop - bar*1.8 - float64(row)*(panelH*0.18)
			if ly <= panelBottom+bar*1.4 {
				break
			}
			lw := (panelW - bar*3.0) * (1.0 - float64(row)*0.12)
			mgrvAddBox(upper, 0, ly, frameZ0+lineThick*0.5, lw, lineH, lineThick, 2, 1, 1)
		}
	}

	return plinthTop, p1D * 0.5
}

// mgrvBuildCross builds a carved stone Celtic/gothic cemetery cross with wheel-ring intersection and stepped base pedestal.
func mgrvBuildCross(base, upper *mgrvBuilder, width, height float64) (tiltPivotY, moundStartZ float64) {
	// 3-tier stepped base pedestal grounded at Y = 0.
	p1H := height * 0.08
	p2H := height * 0.07
	p3H := height * 0.07
	pedTop := p1H + p2H + p3H

	p1W, p1D := width*1.08, width*0.78
	p2W, p2D := width*0.86, width*0.62
	p3W, p3D := width*0.64, width*0.46
	mgrvAddBox(base, 0, 0, 0, p1W, p1H, p1D, 3, 1, 2)
	mgrvAddBox(base, 0, p1H, 0, p2W, p2H, p2D, 3, 1, 2)
	mgrvAddFrustum(base, 0, 0, p1H+p2H, pedTop, p3W, p3D, p3W*0.85, p3D*0.85, 1)

	// Vertical tapered cross shaft.
	shaftBotW := width * 0.25
	shaftTopW := width * 0.19
	shaftBotD := math.Max(0.11, width*0.22)
	shaftTopD := math.Max(0.09, width*0.17)
	shaftStart := pedTop - p3H*0.25
	mgrvAddFrustum(upper, 0, 0, shaftStart, height, shaftBotW, shaftBotD, shaftTopW, shaftTopD, 6)

	// Crossbar arms at ~70% of total height.
	armCenterY := height * 0.70
	armH := math.Min(height*0.14, width*0.24)
	armD := shaftTopD * 0.96
	mgrvAddBox(upper, 0, armCenterY-armH*0.5, 0, width, armH, armD, 5, 2, 2)

	// Flared patee end-caps on left, right, and top ends.
	capThick := width * 0.055
	capH := armH * 1.18
	mgrvAddBox(upper, -width*0.5+capThick*0.5, armCenterY-capH*0.5, 0, capThick, capH, armD*1.08, 1, 2, 1)
	mgrvAddBox(upper, width*0.5-capThick*0.5, armCenterY-capH*0.5, 0, capThick, capH, armD*1.08, 1, 2, 1)
	mgrvAddBox(upper, 0, height-capThick, 0, shaftTopW*1.18, capThick, shaftTopD*1.08, 2, 1, 1)

	// Celtic wheel-ring centered at shaft/arm intersection.
	ringROut := math.Min(width*0.36, (height-armCenterY)*0.82)
	ringRIn := ringROut * 0.66
	ringD := armD * 0.62
	mgrvAddAnnulusZ(upper, 0, armCenterY, -ringD*0.5, ringD*0.5, ringRIn, ringROut, 20)

	// Central carved boss medallion on front & back of intersection.
	bossR := armH * 0.38
	bossZ := armD*0.5 + math.Min(0.025, armD*0.16)
	mgrvAddAnnulusZ(upper, 0, armCenterY, -bossZ, bossZ, 0.001, bossR, 12)

	return pedTop, p1D * 0.5
}

// mgrvBuildObelisk builds a tall tapered 4-sided funerary monument obelisk with pyramidion cap and molded tiered plinth.
func mgrvBuildObelisk(base, upper *mgrvBuilder, width, height float64) (tiltPivotY, moundStartZ float64) {
	// Molded 3-tier plinth grounded at Y = 0.
	p1H := height * 0.09
	dadoH := height * 0.16
	corniceH := height * 0.05
	plinthTop := p1H + dadoH + corniceH

	p1W := width * 1.16
	dadoW := width * 0.88
	corniceW := width * 0.98

	mgrvAddBox(base, 0, 0, 0, p1W, p1H, p1W, 3, 1, 3)
	mgrvAddBox(base, 0, p1H, 0, dadoW, dadoH, dadoW, 3, 2, 3)
	mgrvAddFrustum(base, 0, 0, p1H+dadoH, plinthTop, dadoW, dadoW, corniceW, corniceW, 1)

	// Raised panel moldings on all 4 sides of the dado.
	mThick := math.Min(0.022, width*0.035)
	panelW := dadoW * 0.66
	panelH := dadoH * 0.62
	panelY := p1H + dadoH*0.19
	mgrvAddBox(base, 0, panelY, dadoW*0.5+mThick*0.5, panelW, panelH, mThick, 2, 1, 1)
	mgrvAddBox(base, 0, panelY, -dadoW*0.5-mThick*0.5, panelW, panelH, mThick, 2, 1, 1)
	mgrvAddBox(base, dadoW*0.5+mThick*0.5, panelY, 0, mThick, panelH, panelW, 1, 1, 2)
	mgrvAddBox(base, -dadoW*0.5-mThick*0.5, panelY, 0, mThick, panelH, panelW, 1, 1, 2)

	// Tapered 4-sided obelisk shaft.
	neckY := plinthTop + (height-plinthTop)*0.78
	shaftBotW := width * 0.62
	shaftTopW := width * 0.36
	shaftStart := plinthTop - corniceH*0.35
	mgrvAddFrustum(upper, 0, 0, shaftStart, neckY, shaftBotW, shaftBotW, shaftTopW, shaftTopW, 6)

	// Pyramidion cap rising to exact height.
	mgrvAddFrustum(upper, 0, 0, neckY, height, shaftTopW, shaftTopW, 0, 0, 1)

	return plinthTop, p1W * 0.5
}

// mgrvBuildSarcophagus builds a horizontal carved stone crypt tomb with chamfered base,
// recessed side panels, and sloped ridged lid slab.
func mgrvBuildSarcophagus(base, upper *mgrvBuilder, width, height float64) (tiltPivotY, moundStartZ float64) {
	length := math.Max(width*2.2, height*1.45)

	baseH := height * 0.16
	bodyH := height * 0.50
	corniceH := height * 0.08
	lidH := height - (baseH + bodyH + corniceH)

	// Chamfered stepped base plinth grounded at Y = 0.
	baseW := width * 1.22
	baseL := length * 1.12
	mgrvAddBox(base, 0, 0, 0, baseW, baseH*0.65, baseL, 3, 1, 5)
	mgrvAddFrustum(base, 0, 0, baseH*0.65, baseH, baseW, baseL, width*1.06, length*1.04, 1)

	// Main crypt chest body.
	bodyY := baseH - baseH*0.10
	bodyTop := baseH + bodyH
	mgrvAddBox(upper, 0, bodyY, 0, width, bodyTop-bodyY, length, 3, 3, 6)

	// Corner pilasters and side architectural moldings creating recessed panel bays.
	pilW := math.Min(0.08, width*0.14)
	pilOut := math.Min(0.03, width*0.045)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (width*0.5 + pilOut*0.35)
			pz := sz * (length*0.5 - pilW*0.5)
			mgrvAddBox(upper, px, baseH, pz, pilOut, bodyH, pilW, 1, 2, 1)
		}
		// Mid-bay vertical pilasters dividing each long side into 3 recessed panels
		for _, frac := range []float64{-0.17, 0.17} {
			px := sx * (width*0.5 + pilOut*0.35)
			pz := frac * length
			mgrvAddBox(upper, px, baseH, pz, pilOut, bodyH, pilW*0.8, 1, 2, 1)
		}
		// Horizontal top & bottom rail moldings along the long sides
		railH := bodyH * 0.12
		mgrvAddBox(upper, sx*(width*0.5+pilOut*0.35), baseH, 0, pilOut, railH, length, 1, 1, 4)
		mgrvAddBox(upper, sx*(width*0.5+pilOut*0.35), bodyTop-railH, 0, pilOut, railH, length, 1, 1, 4)
	}
	// End moldings on front (+Z) and back (-Z) faces
	for _, sz := range []float64{-1, 1} {
		railH := bodyH * 0.12
		pz := sz * (length*0.5 + pilOut*0.35)
		mgrvAddBox(upper, 0, baseH, pz, width, railH, pilOut, 2, 1, 1)
		mgrvAddBox(upper, 0, bodyTop-railH, pz, width, railH, pilOut, 2, 1, 1)
		mgrvAddBox(upper, -width*0.5+pilW*0.5, baseH, pz, pilW, bodyH, pilOut, 1, 2, 1)
		mgrvAddBox(upper, width*0.5-pilW*0.5, baseH, pz, pilW, bodyH, pilOut, 1, 2, 1)
	}

	// Overhanging cornice molding slab.
	lidW := width * 1.12
	lidL := length * 1.07
	corniceTop := bodyTop + corniceH
	mgrvAddFrustum(upper, 0, 0, bodyTop, corniceTop, width*1.02, length*1.01, lidW, lidL, 1)

	// Sloped ridged lid slab (hipped/gabled roof rising to central ridge at exact height).
	ridgeW := lidW * 0.14
	ridgeL := lidL * 0.88
	mgrvAddFrustum(upper, 0, 0, corniceTop, height-lidH*0.08, lidW, lidL, ridgeW, ridgeL, 2)
	// Carved raised ridge spine along top of lid reaching exact height.
	mgrvAddBox(upper, 0, height-lidH*0.08, 0, ridgeW*0.95, lidH*0.08, ridgeL*0.98, 1, 1, 4)

	return baseH, baseL * 0.5
}

// mgrvBuildPointed builds a tall Gothic pointed-arch lancet stele with carved side buttresses and trefoil/stepped crown.
func mgrvBuildPointed(base, upper *mgrvBuilder, width, height float64) (tiltPivotY, moundStartZ float64) {
	slabDepth := math.Max(0.11, width*0.24)
	p1H := height * 0.09
	p2H := height * 0.07
	plinthTop := p1H + p2H

	p1W, p1D := width*1.28, slabDepth*2.25
	p2W, p2D := width*1.12, slabDepth*1.70
	mgrvAddBox(base, 0, 0, 0, p1W, p1H, p1D, 4, 1, 2)
	mgrvAddFrustum(base, 0, 0, p1H, plinthTop, p2W, p2D, p2W*0.94, p2D*0.90, 1)

	// Gothic pointed-arch lancet stele profile (CCW in XY).
	slabBottom := plinthTop - p2H*0.25
	crownH := height * 0.11
	apexY := height - crownH*0.55
	springY := slabBottom + (apexY-slabBottom)*0.56
	hw := width * 0.44

	profile := make([][2]float64, 0, 32)
	profile = append(profile, [2]float64{-hw, slabBottom})
	profile = append(profile, [2]float64{0, slabBottom})
	profile = append(profile, [2]float64{hw, slabBottom})
	// Right vertical side up to spring line
	for i := 1; i <= 4; i++ {
		t := float64(i) / 4.0
		profile = append(profile, [2]float64{hw, slabBottom + t*(springY-slabBottom)})
	}
	// Right ogive pointed-arch curve up to apex
	const ogiveSegs = 7
	for i := 1; i <= ogiveSegs; i++ {
		t := float64(i) / float64(ogiveSegs)
		x := hw * (1.0 - math.Pow(t, 1.55))
		y := springY + (apexY-springY)*math.Sin(t*math.Pi*0.5)
		profile = append(profile, [2]float64{x, y})
	}
	// Left ogive pointed-arch curve down to spring line
	for i := ogiveSegs - 1; i >= 0; i-- {
		t := float64(i) / float64(ogiveSegs)
		x := -hw * (1.0 - math.Pow(t, 1.55))
		y := springY + (apexY-springY)*math.Sin(t*math.Pi*0.5)
		profile = append(profile, [2]float64{x, y})
	}
	// Left vertical side down
	for i := 3; i >= 1; i-- {
		t := float64(i) / 4.0
		profile = append(profile, [2]float64{-hw, slabBottom + t*(springY-slabBottom)})
	}

	mgrvAddExtrudedProfile(upper, profile, -slabDepth*0.5, slabDepth*0.5, 2)

	// Flanking stepped Gothic side buttresses with sloped pinnacle caps.
	butW := width * 0.14
	butD := slabDepth * 1.24
	butLowerH := (springY - slabBottom) * 0.58
	butUpperH := (springY - slabBottom) * 0.42
	pinH := height * 0.08
	for _, sx := range []float64{-1, 1} {
		bx := sx * (hw + butW*0.32)
		mgrvAddBox(upper, bx, slabBottom, 0, butW, butLowerH, butD, 1, 2, 1)
		mgrvAddFrustum(upper, bx, 0, slabBottom+butLowerH, slabBottom+butLowerH+butUpperH, butW, butD, butW*0.78, butD*0.80, 2)
		mgrvAddFrustum(upper, bx, 0, slabBottom+butLowerH+butUpperH, slabBottom+butLowerH+butUpperH+pinH, butW*0.78, butD*0.80, 0, 0, 1)
	}

	// Front recessed lancet niche frame.
	frameZ := slabDepth * 0.5
	fThick := math.Min(0.026, slabDepth*0.17)
	nicheW := hw * 1.32
	nicheBot := plinthTop + (springY-plinthTop)*0.16
	nicheTop := springY
	bar := math.Min(0.04, width*0.055)
	if nicheTop-nicheBot > bar*2.5 {
		mgrvAddBox(upper, -nicheW*0.5+bar*0.5, nicheBot, frameZ+fThick*0.5, bar, nicheTop-nicheBot, fThick, 1, 2, 1)
		mgrvAddBox(upper, nicheW*0.5-bar*0.5, nicheBot, frameZ+fThick*0.5, bar, nicheTop-nicheBot, fThick, 1, 2, 1)
		mgrvAddBox(upper, 0, nicheBot, frameZ+fThick*0.5, nicheW-bar*2, bar, fThick, 2, 1, 1)
	}

	// Trefoil / stepped Gothic crown finial reaching exact height.
	finW := width * 0.20
	finD := slabDepth * 0.85
	finBase := apexY - crownH*0.25
	mgrvAddBox(upper, 0, finBase, 0, finW, crownH*0.45, finD, 2, 1, 1)
	// Side trefoil lobes
	lobeW := finW * 0.52
	lobeH := crownH * 0.42
	mgrvAddBox(upper, -finW*0.58, finBase+crownH*0.18, 0, lobeW, lobeH, finD*0.85, 1, 1, 1)
	mgrvAddBox(upper, finW*0.58, finBase+crownH*0.18, 0, lobeW, lobeH, finD*0.85, 1, 1, 1)
	// Central pointed spire tip reaching exact height
	mgrvAddFrustum(upper, 0, 0, finBase+crownH*0.45, height, finW*0.72, finD*0.85, 0, 0, 1)

	return plinthTop, p1D * 0.5
}

// ---------------------------------------------------------------------------
// Burial mound & stone border curb
// ---------------------------------------------------------------------------

func mgrvAddCurbAndMound(stone, mound *mgrvBuilder, zStart, width, length, height, wear float64, seed int64) {
	curbThick := math.Min(0.085, width*0.11)
	curbH := math.Min(0.12, math.Max(0.06, height*0.55))

	// Stone border curb rails on left, right, and front of the grave plot.
	zCenter := zStart + length*0.5
	mgrvAddBox(stone, -width*0.5+curbThick*0.5, 0, zCenter, curbThick, curbH, length, 1, 1, 5)
	mgrvAddBox(stone, width*0.5-curbThick*0.5, 0, zCenter, curbThick, curbH, length, 1, 1, 5)
	mgrvAddBox(stone, 0, 0, zStart+length-curbThick*0.5, width-curbThick*2, curbH, curbThick, 3, 1, 1)

	// Corner curb cap stones.
	capH := curbH * 1.25
	mgrvAddBox(stone, -width*0.5+curbThick*0.5, 0, zStart+length-curbThick*0.5, curbThick*1.15, capH, curbThick*1.15, 1, 1, 1)
	mgrvAddBox(stone, width*0.5-curbThick*0.5, 0, zStart+length-curbThick*0.5, curbThick*1.15, capH, curbThick*1.15, 1, 1, 1)

	// Raised earthy burial mound inside the stone curb.
	innerW := width - curbThick*1.6
	innerL := length - curbThick*0.8
	mgrvAddDomedMound(mound, 0, zStart, innerW, innerL, height, wear, seed)
}

func mgrvAddSarcophagusCurbAndMound(stone, mound *mgrvBuilder, width, length, height, wear float64, seed int64) {
	curbThick := math.Min(0.09, width*0.09)
	curbH := math.Min(0.11, math.Max(0.055, height*0.65))

	// Full perimeter curb surrounding the sarcophagus plot.
	mgrvAddBox(stone, -width*0.5+curbThick*0.5, 0, 0, curbThick, curbH, length, 1, 1, 6)
	mgrvAddBox(stone, width*0.5-curbThick*0.5, 0, 0, curbThick, curbH, length, 1, 1, 6)
	mgrvAddBox(stone, 0, 0, length*0.5-curbThick*0.5, width-curbThick*2, curbH, curbThick, 3, 1, 1)
	mgrvAddBox(stone, 0, 0, -length*0.5+curbThick*0.5, width-curbThick*2, curbH, curbThick, 3, 1, 1)

	// Low earthen mound bed inside the perimeter curb.
	mgrvAddDomedMound(mound, 0, -length*0.48, width-curbThick*1.6, length*0.96, height, wear, seed)
}

func mgrvAddDomedMound(b *mgrvBuilder, cx, zStart, width, length, height, wear float64, seed int64) {
	const nu, nv = 10, 14
	grid := make([][3]float64, (nu+1)*(nv+1))
	for iv := 0; iv <= nv; iv++ {
		v := float64(iv) / float64(nv)
		z := zStart + v*length
		sv := math.Sin(math.Pi * v)
		for iu := 0; iu <= nu; iu++ {
			u := float64(iu) / float64(nu)
			x := cx + (u-0.5)*width
			su := math.Sin(math.Pi * u)
			y := 0.0
			if iu > 0 && iu < nu && iv > 0 && iv < nv {
				dome := math.Pow(su*sv, 0.85)
				bump := mgrvHashNoise3(x*3.7, 0.5, z*3.7, seed^0x5a17)
				y = height * dome * (1.0 + (0.12+0.18*wear)*bump)
				if y < 0.002 {
					y = 0.002
				}
			}
			grid[iv*(nu+1)+iu] = [3]float64{x, y, z}
		}
	}

	// Top domed surface (outward +Y).
	for iv := 0; iv < nv; iv++ {
		for iu := 0; iu < nu; iu++ {
			p00 := grid[iv*(nu+1)+iu]
			p10 := grid[iv*(nu+1)+(iu+1)]
			p11 := grid[(iv+1)*(nu+1)+(iu+1)]
			p01 := grid[(iv+1)*(nu+1)+iu]
			b.AddQuad(p01, p11, p10, p00)
		}
	}

	// Flat bottom cap at Y = 0 (outward -Y) so mound is closed.
	x0, x1 := cx-width*0.5, cx+width*0.5
	z0, z1 := zStart, zStart+length
	b.AddQuad(
		[3]float64{x0, 0, z0},
		[3]float64{x1, 0, z0},
		[3]float64{x1, 0, z1},
		[3]float64{x0, 0, z1},
	)
}

// ---------------------------------------------------------------------------
// Low-level mesh builder & primitives
// ---------------------------------------------------------------------------

type mgrvTri struct {
	v [3][3]float64
}

type mgrvBuilder struct {
	tris []mgrvTri
}

func (b *mgrvBuilder) numVerts() int {
	return len(b.tris) * 3
}

func (b *mgrvBuilder) AddTri(p0, p1, p2 [3]float64) {
	// Skip degenerate triangles.
	if mgrvTriArea(p0, p1, p2) <= 1e-12 {
		return
	}
	b.tris = append(b.tris, mgrvTri{v: [3][3]float64{p0, p1, p2}})
}

func (b *mgrvBuilder) AddQuad(p0, p1, p2, p3 [3]float64) {
	b.AddTri(p0, p1, p2)
	b.AddTri(p0, p2, p3)
}

func (b *mgrvBuilder) InternalAppendBuilder(other *mgrvBuilder) {
	b.tris = append(b.tris, other.tris...)
}

func (b *mgrvBuilder) Translate(dx, dy, dz float64) {
	for i := range b.tris {
		for k := 0; k < 3; k++ {
			b.tris[i].v[k][0] += dx
			b.tris[i].v[k][1] += dy
			b.tris[i].v[k][2] += dz
		}
	}
}

func (b *mgrvBuilder) RotateZ(px, py, rad float64) {
	c, s := math.Cos(rad), math.Sin(rad)
	for i := range b.tris {
		for k := 0; k < 3; k++ {
			dx := b.tris[i].v[k][0] - px
			dy := b.tris[i].v[k][1] - py
			b.tris[i].v[k][0] = px + dx*c - dy*s
			b.tris[i].v[k][1] = py + dx*s + dy*c
		}
	}
}

func (b *mgrvBuilder) minY() float64 {
	m := math.Inf(1)
	for i := range b.tris {
		for k := 0; k < 3; k++ {
			if b.tris[i].v[k][1] < m {
				m = b.tris[i].v[k][1]
			}
		}
	}
	return m
}

// applyStoneWear displaces vertices by a deterministic spatial function of quantized 3D position
// so shared edges stay watertight without cracks, while keeping the bottom contact plane (y <= 0.005) flat.
func (b *mgrvBuilder) applyStoneWear(wear, scale float64, seed int64) {
	amp := wear * scale * 0.028
	if amp <= 0 {
		return
	}
	freq := 5.5 / math.Max(0.25, scale)
	for i := range b.tris {
		for k := 0; k < 3; k++ {
			p := b.tris[i].v[k]
			if p[1] <= 0.005 {
				continue
			}
			// Ramp wear smoothly from 0 at ground plane to full above 4cm.
			mask := math.Min(1.0, (p[1]-0.005)/0.04)
			qx := math.Round(p[0]*1e4) * 1e-4
			qy := math.Round(p[1]*1e4) * 1e-4
			qz := math.Round(p[2]*1e4) * 1e-4

			nx := mgrvHashNoise3(qx*freq, qy*freq, qz*freq, seed^0x1111)
			ny := mgrvHashNoise3(qx*freq+13.7, qy*freq+5.3, qz*freq+9.1, seed^0x2222)
			nz := mgrvHashNoise3(qx*freq+27.1, qy*freq+19.9, qz*freq+3.7, seed^0x3333)

			// Stronger deterministic corner chipping at sporadic hash peaks.
			chip := mgrvHashNoise3(qx*freq*1.8, qy*freq*1.8, qz*freq*1.8, seed^0x7777)
			chipMul := 1.0
			if chip > 0.55 {
				chipMul = 1.0 + (chip-0.55)*2.2
			}
			m := amp * mask * chipMul
			b.tris[i].v[k][0] = p[0] + nx*m
			b.tris[i].v[k][1] = math.Max(0.001, p[1]+ny*m*0.65)
			b.tris[i].v[k][2] = p[2] + nz*m
		}
	}
}

func (b *mgrvBuilder) ToRender3DMesh(smooth bool) render3d.Mesh {
	nVerts := len(b.tris) * 3
	positions := make([]math3d.Vec3, 0, nVerts)
	normals := make([]math3d.Vec3, 0, nVerts)
	uvs := make([]math3d.Vec2, 0, nVerts)
	indices := make([]uint32, 0, nVerts)

	var smoothNorms map[[3]int64][3]float64
	if smooth {
		smoothNorms = make(map[[3]int64][3]float64, nVerts/2)
		for _, t := range b.tris {
			fn, area := mgrvTriNormalArea(t.v[0], t.v[1], t.v[2])
			if area <= 1e-12 {
				continue
			}
			for k := 0; k < 3; k++ {
				key := mgrvQuantKey(t.v[k])
				acc := smoothNorms[key]
				acc[0] += fn[0] * area
				acc[1] += fn[1] * area
				acc[2] += fn[2] * area
				smoothNorms[key] = acc
			}
		}
		for k, acc := range smoothNorms {
			smoothNorms[k] = mgrvNormalize64(acc)
		}
	}

	for _, t := range b.tris {
		fn, area := mgrvTriNormalArea(t.v[0], t.v[1], t.v[2])
		if area <= 1e-12 {
			continue
		}
		baseIdx := uint32(len(positions))
		for k := 0; k < 3; k++ {
			p := t.v[k]
			n := fn
			if smooth {
				if sn, ok := smoothNorms[mgrvQuantKey(p)]; ok {
					n = sn
				}
			}
			u, v := mgrvBoxUV(p, fn)
			positions = append(positions, math3d.Vec3{
				X: mgrvCleanZero(float32(p[0])),
				Y: mgrvCleanZero(float32(p[1])),
				Z: mgrvCleanZero(float32(p[2])),
			})
			normals = append(normals, math3d.Vec3{
				X: mgrvCleanZero(float32(n[0])),
				Y: mgrvCleanZero(float32(n[1])),
				Z: mgrvCleanZero(float32(n[2])),
			})
			uvs = append(uvs, math3d.Vec2{
				X: mgrvCleanZero(float32(u)),
				Y: mgrvCleanZero(float32(v)),
			})
		}
		indices = append(indices, baseIdx, baseIdx+1, baseIdx+2)
	}

	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	})
}

// mgrvAddBox appends a subdivided axis-aligned box with outward CCW winding.
func mgrvAddBox(b *mgrvBuilder, cx, y0, cz, sx, sy, sz float64, nx, ny, nz int) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	if nx < 1 {
		nx = 1
	}
	if ny < 1 {
		ny = 1
	}
	if nz < 1 {
		nz = 1
	}
	x0, x1 := cx-sx*0.5, cx+sx*0.5
	y1 := y0 + sy
	z0, z1 := cz-sz*0.5, cz+sz*0.5

	// Front (+Z) and Back (-Z)
	for iy := 0; iy < ny; iy++ {
		ya := y0 + sy*float64(iy)/float64(ny)
		yb := y0 + sy*float64(iy+1)/float64(ny)
		for ix := 0; ix < nx; ix++ {
			xa := x0 + sx*float64(ix)/float64(nx)
			xb := x0 + sx*float64(ix+1)/float64(nx)
			b.AddQuad([3]float64{xa, ya, z1}, [3]float64{xb, ya, z1}, [3]float64{xb, yb, z1}, [3]float64{xa, yb, z1})
			b.AddQuad([3]float64{xb, ya, z0}, [3]float64{xa, ya, z0}, [3]float64{xa, yb, z0}, [3]float64{xb, yb, z0})
		}
	}
	// Right (+X) and Left (-X)
	for iy := 0; iy < ny; iy++ {
		ya := y0 + sy*float64(iy)/float64(ny)
		yb := y0 + sy*float64(iy+1)/float64(ny)
		for iz := 0; iz < nz; iz++ {
			za := z0 + sz*float64(iz)/float64(nz)
			zb := z0 + sz*float64(iz+1)/float64(nz)
			b.AddQuad([3]float64{x1, ya, zb}, [3]float64{x1, ya, za}, [3]float64{x1, yb, za}, [3]float64{x1, yb, zb})
			b.AddQuad([3]float64{x0, ya, za}, [3]float64{x0, ya, zb}, [3]float64{x0, yb, zb}, [3]float64{x0, yb, za})
		}
	}
	// Top (+Y) and Bottom (-Y)
	for iz := 0; iz < nz; iz++ {
		za := z0 + sz*float64(iz)/float64(nz)
		zb := z0 + sz*float64(iz+1)/float64(nz)
		for ix := 0; ix < nx; ix++ {
			xa := x0 + sx*float64(ix)/float64(nx)
			xb := x0 + sx*float64(ix+1)/float64(nx)
			b.AddQuad([3]float64{xa, y1, zb}, [3]float64{xb, y1, zb}, [3]float64{xb, y1, za}, [3]float64{xa, y1, za})
			b.AddQuad([3]float64{xa, y0, za}, [3]float64{xb, y0, za}, [3]float64{xb, y0, zb}, [3]float64{xa, y0, zb})
		}
	}
}

// mgrvAddFrustum appends a tapered 4-sided frustum (or pyramid when sx1==0 && sz1==0) with outward CCW winding.
func mgrvAddFrustum(b *mgrvBuilder, cx, cz, y0, y1, sx0, sz0, sx1, sz1 float64, nySegs int) {
	if y1 <= y0 {
		return
	}
	if nySegs < 1 {
		nySegs = 1
	}
	isPyramid := sx1 <= 1e-9 && sz1 <= 1e-9

	// Bottom cap (-Y)
	if sx0 > 1e-9 && sz0 > 1e-9 {
		hx, hz := sx0*0.5, sz0*0.5
		b.AddQuad(
			[3]float64{cx - hx, y0, cz - hz},
			[3]float64{cx + hx, y0, cz - hz},
			[3]float64{cx + hx, y0, cz + hz},
			[3]float64{cx - hx, y0, cz + hz},
		)
	}

	if isPyramid {
		apex := [3]float64{cx, y1, cz}
		hx, hz := sx0*0.5, sz0*0.5
		fl := [3]float64{cx - hx, y0, cz + hz}
		fr := [3]float64{cx + hx, y0, cz + hz}
		br := [3]float64{cx + hx, y0, cz - hz}
		bl := [3]float64{cx - hx, y0, cz - hz}
		b.AddTri(fl, fr, apex)
		b.AddTri(fr, br, apex)
		b.AddTri(br, bl, apex)
		b.AddTri(bl, fl, apex)
		return
	}

	for iy := 0; iy < nySegs; iy++ {
		t0 := float64(iy) / float64(nySegs)
		t1 := float64(iy+1) / float64(nySegs)
		ya := y0 + (y1-y0)*t0
		yb := y0 + (y1-y0)*t1
		hxa := (sx0 + (sx1-sx0)*t0) * 0.5
		hza := (sz0 + (sz1-sz0)*t0) * 0.5
		hxb := (sx0 + (sx1-sx0)*t1) * 0.5
		hzb := (sz0 + (sz1-sz0)*t1) * 0.5

		// Front (+Z)
		b.AddQuad([3]float64{cx - hxa, ya, cz + hza}, [3]float64{cx + hxa, ya, cz + hza}, [3]float64{cx + hxb, yb, cz + hzb}, [3]float64{cx - hxb, yb, cz + hzb})
		// Right (+X)
		b.AddQuad([3]float64{cx + hxa, ya, cz + hza}, [3]float64{cx + hxa, ya, cz - hza}, [3]float64{cx + hxb, yb, cz - hzb}, [3]float64{cx + hxb, yb, cz + hzb})
		// Back (-Z)
		b.AddQuad([3]float64{cx + hxa, ya, cz - hza}, [3]float64{cx - hxa, ya, cz - hza}, [3]float64{cx - hxb, yb, cz - hzb}, [3]float64{cx + hxb, yb, cz - hzb})
		// Left (-X)
		b.AddQuad([3]float64{cx - hxa, ya, cz - hza}, [3]float64{cx - hxa, ya, cz + hza}, [3]float64{cx - hxb, yb, cz + hzb}, [3]float64{cx - hxb, yb, cz - hzb})
	}

	// Top cap (+Y)
	hx, hz := sx1*0.5, sz1*0.5
	b.AddQuad(
		[3]float64{cx - hx, y1, cz + hz},
		[3]float64{cx + hx, y1, cz + hz},
		[3]float64{cx + hx, y1, cz - hz},
		[3]float64{cx - hx, y1, cz - hz},
	)
}

// mgrvAddExtrudedProfile extrudes a star-convex CCW 2D XY polygon along Z from z0 to z1 with outward winding.
func mgrvAddExtrudedProfile(b *mgrvBuilder, pts [][2]float64, z0, z1 float64, zSegs int) {
	n := len(pts)
	if n < 3 || z1 <= z0 {
		return
	}
	if zSegs < 1 {
		zSegs = 1
	}

	// Centroid for star-convex front/back cap fans.
	var cx, cy float64
	for _, p := range pts {
		cx += p[0]
		cy += p[1]
	}
	cx /= float64(n)
	cy /= float64(n)
	frontCenter := [3]float64{cx, cy, z1}
	backCenter := [3]float64{cx, cy, z0}

	for i := 0; i < n; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%n]
		// Front cap (+Z)
		b.AddTri(frontCenter, [3]float64{p0[0], p0[1], z1}, [3]float64{p1[0], p1[1], z1})
		// Back cap (-Z)
		b.AddTri(backCenter, [3]float64{p1[0], p1[1], z0}, [3]float64{p0[0], p0[1], z0})

		// Side walls
		for iz := 0; iz < zSegs; iz++ {
			za := z0 + (z1-z0)*float64(iz)/float64(zSegs)
			zb := z0 + (z1-z0)*float64(iz+1)/float64(zSegs)
			b.AddQuad(
				[3]float64{p0[0], p0[1], zb},
				[3]float64{p0[0], p0[1], za},
				[3]float64{p1[0], p1[1], za},
				[3]float64{p1[0], p1[1], zb},
			)
		}
	}
}

// mgrvAddAnnulusZ appends an extruded circular ring (or disc when rIn <= 0.002) centered at (cx, cy) along Z.
func mgrvAddAnnulusZ(b *mgrvBuilder, cx, cy, z0, z1, rIn, rOut float64, segs int) {
	if rOut <= rIn || z1 <= z0 || segs < 3 {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0F := [3]float64{cx + rIn*c0, cy + rIn*s0, z1}
		out0F := [3]float64{cx + rOut*c0, cy + rOut*s0, z1}
		out1F := [3]float64{cx + rOut*c1, cy + rOut*s1, z1}
		in1F := [3]float64{cx + rIn*c1, cy + rIn*s1, z1}

		in0B := [3]float64{cx + rIn*c0, cy + rIn*s0, z0}
		out0B := [3]float64{cx + rOut*c0, cy + rOut*s0, z0}
		out1B := [3]float64{cx + rOut*c1, cy + rOut*s1, z0}
		in1B := [3]float64{cx + rIn*c1, cy + rIn*s1, z0}

		// Front (+Z) and Back (-Z)
		b.AddQuad(in0F, out0F, out1F, in1F)
		b.AddQuad(in0B, in1B, out1B, out0B)
		// Outer rim
		b.AddQuad(out0F, out0B, out1B, out1F)
		// Inner rim
		if rIn > 0.002 {
			b.AddQuad(in1F, in1B, in0B, in0F)
		}
	}
}

// ---------------------------------------------------------------------------
// Deterministic noise, math & export helpers
// ---------------------------------------------------------------------------

// mgrvHashNoise3 returns a deterministic value in [-1, 1] via smooth 3D lattice value noise.
func mgrvHashNoise3(x, y, z float64, seed int64) float64 {
	ix := int64(math.Floor(x))
	iy := int64(math.Floor(y))
	iz := int64(math.Floor(z))
	fx := x - float64(ix)
	fy := y - float64(iy)
	fz := z - float64(iz)
	ux := fx * fx * (3 - 2*fx)
	uy := fy * fy * (3 - 2*fy)
	uz := fz * fz * (3 - 2*fz)

	c000 := mgrvLattice(ix, iy, iz, seed)
	c100 := mgrvLattice(ix+1, iy, iz, seed)
	c010 := mgrvLattice(ix, iy+1, iz, seed)
	c110 := mgrvLattice(ix+1, iy+1, iz, seed)
	c001 := mgrvLattice(ix, iy, iz+1, seed)
	c101 := mgrvLattice(ix+1, iy, iz+1, seed)
	c011 := mgrvLattice(ix, iy+1, iz+1, seed)
	c111 := mgrvLattice(ix+1, iy+1, iz+1, seed)

	x00 := c000 + (c100-c000)*ux
	x10 := c010 + (c110-c010)*ux
	x01 := c001 + (c101-c001)*ux
	x11 := c011 + (c111-c011)*ux

	y0 := x00 + (x10-x00)*uy
	y1 := x01 + (x11-x01)*uy
	return y0 + (y1-y0)*uz
}

func mgrvLattice(x, y, z, seed int64) float64 {
	h := uint64(x)*0x9e3779b185ebca87 ^
		uint64(y)*0xc2b2ae3d27d4eb4f ^
		uint64(z)*0x165667b19e3779f9 ^
		uint64(seed)*0x27d4eb2f165667c5
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return (float64(h&0xffffffff)/float64(0xffffffff))*2.0 - 1.0
}

func mgrvQuantKey(p [3]float64) [3]int64 {
	return [3]int64{
		int64(math.Round(p[0] * 1e4)),
		int64(math.Round(p[1] * 1e4)),
		int64(math.Round(p[2] * 1e4)),
	}
}

func mgrvTriArea(p0, p1, p2 [3]float64) float64 {
	_, area := mgrvTriNormalArea(p0, p1, p2)
	return area
}

func mgrvTriNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := uy*vz - uz*vy
	cy := uz*vx - ux*vz
	cz := ux*vy - uy*vx
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= 1e-18 {
		return [3]float64{0, 1, 0}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mgrvNormalize64(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-18 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mgrvBoxUV(p, n [3]float64) (float64, float64) {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	switch {
	case ay >= ax && ay >= az:
		return p[0], p[2]
	case ax >= az:
		return p[2], p[1]
	default:
		return p[0], p[1]
	}
}

func mgrvCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mgrvRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
	if len(m.Tangents) > 0 {
		m.Tangents = nil
	}
}

func mgrvAccumBounds(p [3]float64, bMin, bMax *[3]float64, has *bool) {
	if !*has {
		*bMin = p
		*bMax = p
		*has = true
		return
	}
	bMin[0] = min(bMin[0], p[0])
	bMin[1] = min(bMin[1], p[1])
	bMin[2] = min(bMin[2], p[2])
	bMax[0] = max(bMax[0], p[0])
	bMax[1] = max(bMax[1], p[1])
	bMax[2] = max(bMax[2], p[2])
}

func mgrvWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgrave-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
