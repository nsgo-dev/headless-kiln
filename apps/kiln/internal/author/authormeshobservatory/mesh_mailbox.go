package authormeshobservatory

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mmlbDefaultStyle  = "suburban"
	mmlbDefaultHeight = 1.25

	mmlbBodySuburban = "#2f353d"
	mmlbBodyPillar   = "#b81d24"
	mmlbBodyStreet   = "#1f4e8c"
	mmlbBodyJapanese = "#cc2229"
	mmlbBodyWall     = "#3b352f"

	mmlbPostWood  = "#7a5538"
	mmlbPostMetal = "#262a30"

	mmlbFlagRed    = "#d62828"
	mmlbFlagBrass  = "#d4af37"
	mmlbFlagSilver = "#c9d4e0"
	mmlbFlagWhite  = "#f0f2f5"
)

// MeshMailboxOptions configures BuildMeshMailbox and WriteMeshMailboxGLB.
type MeshMailboxOptions struct {
	Style     string
	Height    float64
	FlagUp    bool
	OpenAngle float64
	BodyColor string
	PostColor string
	FlagColor string
	Seed      int64
}

// DefaultMeshMailboxOptions returns the default procedural mailbox prop options.
func DefaultMeshMailboxOptions() MeshMailboxOptions {
	return MeshMailboxOptions{
		Style:     mmlbDefaultStyle,
		Height:    mmlbDefaultHeight,
		FlagUp:    false,
		OpenAngle: 0,
		BodyColor: "",
		PostColor: "",
		FlagColor: "",
		Seed:      0,
	}
}

// MeshMailboxReport summarizes a BuildMeshMailbox or WriteMeshMailboxGLB run.
type MeshMailboxReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Height    float64    `json:"height"`
	FlagUp    bool       `json:"flagUp"`
	OpenAngle float64    `json:"openAngle"`
	BodyColor string     `json:"bodyColor"`
	PostColor string     `json:"postColor"`
	FlagColor string     `json:"flagColor"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmlbNormalizedOpts struct {
	style        string
	height       float64
	flagUp       bool
	openAngle    float64
	bodyColorHex string
	bodyColor    [3]float64
	postColorHex string
	postColor    [3]float64
	flagColorHex string
	flagColor    [3]float64
	seed         int64
}

func mmlbDefaultColorsForStyle(style string) (body, post, flag string) {
	switch style {
	case "pillar":
		return mmlbBodyPillar, mmlbPostMetal, mmlbFlagBrass
	case "street":
		return mmlbBodyStreet, mmlbPostMetal, mmlbFlagSilver
	case "japanese":
		return mmlbBodyJapanese, mmlbPostMetal, mmlbFlagWhite
	case "wall":
		return mmlbBodyWall, mmlbPostMetal, mmlbFlagBrass
	default:
		return mmlbBodySuburban, mmlbPostWood, mmlbFlagRed
	}
}

func mmlbNormalizeOptions(opts MeshMailboxOptions) (mmlbNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mmlbDefaultStyle
	}
	switch style {
	case "suburban", "pillar", "street", "japanese", "wall":
	default:
		return mmlbNormalizedOpts{}, fmt.Errorf("gen mesh mailbox: unsupported style %q (want suburban, pillar, street, japanese, or wall)", opts.Style)
	}

	height := opts.Height
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return mmlbNormalizedOpts{}, fmt.Errorf("gen mesh mailbox: height must be finite and > 0, got %v", opts.Height)
	}
	if height == 0 {
		height = mmlbDefaultHeight
	}

	openAngle := opts.OpenAngle
	if math.IsNaN(openAngle) || math.IsInf(openAngle, 0) || openAngle < 0 || openAngle > 110 {
		return mmlbNormalizedOpts{}, fmt.Errorf("gen mesh mailbox: open-angle must be in [0, 110], got %v", opts.OpenAngle)
	}

	defBody, defPost, defFlag := mmlbDefaultColorsForStyle(style)

	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = defBody
	}
	bodyColor, bodyCanon, err := mmlbParseHexColor(bodyHex)
	if err != nil {
		return mmlbNormalizedOpts{}, diag.Usagef("-body-color: %v", err)
	}

	postHex := strings.TrimSpace(opts.PostColor)
	if postHex == "" {
		postHex = defPost
	}
	postColor, postCanon, err := mmlbParseHexColor(postHex)
	if err != nil {
		return mmlbNormalizedOpts{}, diag.Usagef("-post-color: %v", err)
	}

	flagHex := strings.TrimSpace(opts.FlagColor)
	if flagHex == "" {
		flagHex = defFlag
	}
	flagColor, flagCanon, err := mmlbParseHexColor(flagHex)
	if err != nil {
		return mmlbNormalizedOpts{}, diag.Usagef("-flag-color: %v", err)
	}

	return mmlbNormalizedOpts{
		style:        style,
		height:       height,
		flagUp:       opts.FlagUp,
		openAngle:    openAngle,
		bodyColorHex: bodyCanon,
		bodyColor:    bodyColor,
		postColorHex: postCanon,
		postColor:    postColor,
		flagColorHex: flagCanon,
		flagColor:    flagColor,
		seed:         opts.Seed,
	}, nil
}

// BuildMeshMailbox builds a grounded multi-material procedural mailbox prop.
func BuildMeshMailbox(opts MeshMailboxOptions) (*scenemodel.Built, MeshMailboxReport, error) {
	cfg, err := mmlbNormalizeOptions(opts)
	if err != nil {
		return nil, MeshMailboxReport{}, err
	}

	body := &mmlbBuilder{}
	post := &mmlbBuilder{}
	flag := &mmlbBuilder{}
	rng := mmlbNewRNG(cfg.seed)

	switch cfg.style {
	case "suburban":
		mmlbBuildSuburban(body, post, flag, cfg.flagUp, cfg.openAngle, rng)
	case "pillar":
		mmlbBuildPillar(body, post, flag, cfg.openAngle, rng)
	case "street":
		mmlbBuildStreet(body, post, flag, cfg.openAngle, rng)
	case "japanese":
		mmlbBuildJapanese(body, post, flag, cfg.openAngle, rng)
	case "wall":
		mmlbBuildWall(body, post, flag, cfg.openAngle, rng)
	}

	if len(body.pos) == 0 || len(post.pos) == 0 || len(flag.pos) == 0 {
		return nil, MeshMailboxReport{}, fmt.Errorf("gen mesh mailbox: style %q produced incomplete geometry", cfg.style)
	}

	// Ground at Y = 0 and scale uniformly to target height.
	bMin, bMax := mmlbCombinedBounds(body, post, flag)
	rawHeight := bMax[1] - bMin[1]
	if rawHeight <= 1e-9 {
		return nil, MeshMailboxReport{}, fmt.Errorf("gen mesh mailbox: degenerate height for style %q", cfg.style)
	}
	scale := cfg.height / rawHeight
	shiftY := -bMin[1]
	body.GroundAndScale(shiftY, scale)
	post.GroundAndScale(shiftY, scale)
	flag.GroundAndScale(shiftY, scale)

	bMin, bMax = mmlbCombinedBounds(body, post, flag)
	if math.Abs(bMin[1]) < 1e-6 {
		bMin[1] = 0
	}

	bodyMat, postMat, flagMat := mmlbBuildMaterials(cfg)

	parts := []scenemodel.Part{
		{
			Mesh:       body.ToMesh(),
			MeshID:     1,
			MaterialID: 1,
			Material:   bodyMat,
		},
		{
			Mesh:       post.ToMesh(),
			MeshID:     2,
			MaterialID: 2,
			Material:   postMat,
		},
		{
			Mesh:       flag.ToMesh(),
			MeshID:     3,
			MaterialID: 3,
			Material:   flagMat,
		},
	}

	nodeName := "mailbox_" + cfg.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshMailboxReport{}, fmt.Errorf("gen mesh mailbox: attach node: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshMailboxReport{
		Style:     cfg.style,
		Height:    cfg.height,
		FlagUp:    cfg.flagUp,
		OpenAngle: cfg.openAngle,
		BodyColor: cfg.bodyColorHex,
		PostColor: cfg.postColorHex,
		FlagColor: cfg.flagColorHex,
		Seed:      cfg.seed,
		Vertices:  len(body.pos) + len(post.pos) + len(flag.pos),
		Triangles: (len(body.idx) + len(post.idx) + len(flag.idx)) / 3,
		Submeshes: len(parts),
		BoundsMin: mmlbCleanVec3(bMin),
		BoundsMax: mmlbCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshMailboxGLB generates a procedural mailbox prop and writes it atomically to outPath.
func WriteMeshMailboxGLB(outPath string, opts MeshMailboxOptions) (MeshMailboxReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshMailboxReport{}, errors.New("gen mesh mailbox: output path is required")
	}

	built, rep, err := BuildMeshMailbox(opts)
	if err != nil {
		return MeshMailboxReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshMailboxReport{}, fmt.Errorf("gen mesh mailbox: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshMailboxReport{}, fmt.Errorf("gen mesh mailbox: mkdir: %w", err)
	}
	if err := mmlbWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshMailboxReport{}, fmt.Errorf("gen mesh mailbox: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mmlbBuildMaterials(cfg mmlbNormalizedOpts) (scenemodel.Material, scenemodel.Material, scenemodel.Material) {
	bodyMetallic, bodyRoughness := float32(0.55), float32(0.36)
	postMetallic, postRoughness := float32(0.65), float32(0.45)
	flagMetallic, flagRoughness := float32(0.35), float32(0.32)

	switch cfg.style {
	case "suburban":
		postMetallic, postRoughness = 0.04, 0.78
	case "pillar":
		bodyMetallic, bodyRoughness = 0.40, 0.30
		flagMetallic, flagRoughness = 0.78, 0.28
	case "street":
		bodyMetallic, bodyRoughness = 0.48, 0.38
		flagMetallic, flagRoughness = 0.68, 0.30
	case "japanese":
		bodyMetallic, bodyRoughness = 0.35, 0.25
		flagMetallic, flagRoughness = 0.45, 0.32
	case "wall":
		bodyMetallic, bodyRoughness = 0.72, 0.32
		flagMetallic, flagRoughness = 0.78, 0.26
	}

	bodyMat := scenemodel.Material{
		Name: "mailbox_body",
		BaseColor: math3d.Vec4{
			X: float32(cfg.bodyColor[0]),
			Y: float32(cfg.bodyColor[1]),
			Z: float32(cfg.bodyColor[2]),
			W: 1,
		},
		Metallic:  bodyMetallic,
		Roughness: bodyRoughness,
	}
	postMat := scenemodel.Material{
		Name: "mailbox_post",
		BaseColor: math3d.Vec4{
			X: float32(cfg.postColor[0]),
			Y: float32(cfg.postColor[1]),
			Z: float32(cfg.postColor[2]),
			W: 1,
		},
		Metallic:  postMetallic,
		Roughness: postRoughness,
	}
	flagMat := scenemodel.Material{
		Name: "mailbox_flag",
		BaseColor: math3d.Vec4{
			X: float32(cfg.flagColor[0]),
			Y: float32(cfg.flagColor[1]),
			Z: float32(cfg.flagColor[2]),
			W: 1,
		},
		Metallic:  flagMetallic,
		Roughness: flagRoughness,
	}
	return bodyMat, postMat, flagMat
}

// -----------------------------------------------------------------------------
// Style builders (canonical meters; grounded and scaled to opts.Height afterwards)
// -----------------------------------------------------------------------------

// mmlbBuildSuburban builds a classic arched-tunnel American roadside mailbox on a braced wooden post.
func mmlbBuildSuburban(body, post, flag *mmlbBuilder, flagUp bool, openAngle float64, rng *mmlbRNG) {
	wScale := 1.0 + rng.Signed(0.03)
	lenScale := 1.0 + rng.Signed(0.03)
	postHalf := 0.045 * (1.0 + rng.Signed(0.04))

	// Ground footing collar and main vertical timber post.
	post.AddBox(-postHalf*1.45, 0.00, -postHalf*1.45, postHalf*1.45, 0.075, postHalf*1.45)
	post.AddBox(-postHalf, 0.075, -postHalf, postHalf, 0.96, postHalf)

	// Horizontal cantilevered wooden support arm and 45-degree diagonal brace.
	armLen := 0.24 * lenScale
	post.AddBox(-postHalf*0.92, 0.885, -0.09, postHalf*0.92, 0.96, armLen)
	braceP0 := [3]float64{0, 0.62, postHalf * 0.6}
	braceP1 := [3]float64{0, 0.895, armLen * 0.78}
	braceDelta := mmlbVecSub(braceP1, braceP0)
	braceLen := mmlbVecLen(braceDelta)
	braceAxis := mmlbVecScale(braceDelta, 1.0/braceLen)
	braceSide := [3]float64{1, 0, 0}
	braceUp := mmlbVecNorm(mmlbVecCross(braceAxis, braceSide))
	braceCenter := mmlbVecScale(mmlbVecAdd(braceP0, braceP1), 0.5)
	post.AddOrientedBox(braceCenter, braceSide, braceUp, braceAxis, postHalf*0.72, 0.026, braceLen*0.5)

	// Wooden mounting cradle board directly beneath the sheet-metal tunnel.
	boxW := 0.215 * wScale
	boxHalfW := boxW * 0.5
	boxZ0 := -0.22 * lenScale
	boxZ1 := 0.26 * lenScale
	baseY := 0.985
	post.AddBox(-boxHalfW*1.04, 0.96, boxZ0+0.02, boxHalfW*1.04, baseY, boxZ1-0.02)

	// Sheet-metal arched-tunnel housing with recessed front opening so opening the door reveals interior.
	wallT := 0.012
	straightH := 0.115
	archR := boxHalfW
	archCenterY := baseY + straightH

	// Bottom floor plate & rear solid wall.
	body.AddBox(-boxHalfW, baseY, boxZ0, boxHalfW, baseY+wallT, boxZ1)
	body.AddBox(-boxHalfW, baseY, boxZ0, boxHalfW, archCenterY, boxZ0+wallT)
	body.addArchedCap(0, archCenterY, boxZ0, boxZ0+wallT, archR, 14)

	// Left and right straight side walls.
	body.AddBox(-boxHalfW, baseY+wallT, boxZ0+wallT, -boxHalfW+wallT, archCenterY, boxZ1)
	body.AddBox(boxHalfW-wallT, baseY+wallT, boxZ0+wallT, boxHalfW, archCenterY, boxZ1)

	// Arched sheet-metal tunnel roof shell (outer + inner surface + front/back rim).
	body.addArchShell(0, archCenterY, boxZ0+wallT, boxZ1, archR-wallT, archR, 14)

	// Rolled front drip flange along the arch perimeter.
	body.addArchShell(0, archCenterY, boxZ1-0.010, boxZ1+0.008, archR-0.002, archR+0.008, 14)

	// Front hinged mail door pivoting around bottom front edge (0, baseY+wallT, boxZ1).
	doorPivot := [3]float64{0, baseY + wallT*0.5, boxZ1}
	doorRad := openAngle * math.Pi / 180.0
	doorT := 0.014
	body.AddRotatedBox(doorPivot, doorRad, -boxHalfW*0.97, 0, 0, boxHalfW*0.97, straightH-wallT*0.5, doorT)
	body.addRotatedArchedCap(doorPivot, doorRad, 0, straightH-wallT*0.5, 0, doorT, archR*0.97, 14)

	// Door latch handle on the top lip of the front door (rotates with the door).
	handleY := straightH - wallT*0.5 + archR*0.92
	flag.AddRotatedBox(doorPivot, doorRad, -0.028, handleY-0.010, doorT, 0.028, handleY+0.010, doorT+0.026)

	// Side outgoing-mail signal flag on +X side.
	flagPivot := [3]float64{boxHalfW + 0.008, baseY + straightH*0.68, boxZ1 - 0.11}
	// Pivot rivet stud.
	flag.AddTube([3]float64{boxHalfW - 0.002, flagPivot[1], flagPivot[2]}, [3]float64{boxHalfW + 0.018, flagPivot[1], flagPivot[2]}, 0.009, 0.009, 8, true, true)
	// When flagUp is false, arm extends backward along -Z; when flagUp is true, arm rotates +90 deg upward (+Y).
	flagRad := 0.0
	if flagUp {
		flagRad = math.Pi * 0.5
	}
	// Flag arm bar and pennant tab in local coordinates extending along -Z.
	flag.AddRotatedBox(flagPivot, flagRad, 0.000, -0.009, -0.175, 0.008, 0.009, 0.012)
	flag.AddRotatedBox(flagPivot, flagRad, 0.000, -0.009, -0.175, 0.008, 0.068, -0.115)
}

// mmlbBuildPillar builds an iconic British red cast-iron cylindrical pillar postbox.
func mmlbBuildPillar(body, post, flag *mmlbBuilder, openAngle float64, rng *mmlbRNG) {
	rScale := 1.0 + rng.Signed(0.025)
	baseR := 0.235 * rScale
	bodyR := 0.188 * rScale

	// Molded cast-iron base plinth.
	post.AddPrism(0, 0, 0.00, 0.06, baseR, baseR*0.96, 20, 0, true, true)
	post.AddPrism(0, 0, 0.06, 0.13, baseR*0.94, bodyR*1.08, 20, 0, true, true)
	post.AddPrism(0, 0, 0.13, 0.18, bodyR*1.08, bodyR*1.03, 20, 0, true, true)

	// Main cylindrical red cast-iron pillar column.
	body.AddPrism(0, 0, 0.18, 1.01, bodyR, bodyR, 24, 0, true, true)

	// Molded upper collar ring beneath the overhanging rain cap.
	body.AddPrism(0, 0, 1.00, 1.045, bodyR*1.04, bodyR*1.16, 24, 0, true, true)
	body.AddPrism(0, 0, 1.045, 1.08, bodyR*1.16, bodyR*1.32, 24, 0, true, true)

	// Overhanging domed rain cap with central finial knob.
	capR := bodyR * 1.33
	body.AddPrism(0, 0, 1.08, 1.105, capR, capR*0.98, 24, 0, true, true)
	body.AddDome(0, 1.105, 0, capR*0.97, 0.115, capR*0.97, 24, 8)
	body.AddPrism(0, 0, 1.21, 1.25, 0.026, 0.012, 12, 0, true, true)

	// Front recessed letter aperture slot & rain visor hood (+Z).
	slotY0 := 0.855
	slotY1 := 0.915
	slotHalfW := 0.092 * rScale
	frontZ := bodyR - 0.008

	// Overhanging curved rain hood above the aperture.
	body.AddBox(-slotHalfW-0.018, slotY1+0.004, frontZ-0.015, slotHalfW+0.018, slotY1+0.026, frontZ+0.042)
	// Brass/gold aperture frame bezel around the slot.
	flag.AddBox(-slotHalfW-0.014, slotY0-0.012, frontZ-0.004, slotHalfW+0.014, slotY0, frontZ+0.020)
	flag.AddBox(-slotHalfW-0.014, slotY1, frontZ-0.004, slotHalfW+0.014, slotY1+0.010, frontZ+0.020)
	flag.AddBox(-slotHalfW-0.014, slotY0, frontZ-0.004, -slotHalfW, slotY1, frontZ+0.020)
	flag.AddBox(slotHalfW, slotY0, frontZ-0.004, slotHalfW+0.014, slotY1, frontZ+0.020)

	// Hinged letter slot flap pivoting around top edge of aperture with openAngle.
	flapPivot := [3]float64{0, slotY1, frontZ + 0.014}
	flapRad := -openAngle * math.Pi / 180.0
	body.AddRotatedBox(flapPivot, flapRad, -slotHalfW*0.96, -(slotY1 - slotY0), -0.008, slotHalfW*0.96, 0, 0.004)

	// Royal cipher medallion emblem & collection schedule plate on front face.
	flag.AddBox(-0.048, 0.74, frontZ-0.004, 0.048, 0.805, frontZ+0.016)
	flag.AddBox(-0.068, 0.54, frontZ-0.004, 0.068, 0.695, frontZ+0.016)
	// Vertical front access door seam trim strip & keyhole boss.
	post.AddBox(-0.006, 0.20, frontZ+0.006, 0.006, 0.51, frontZ+0.014)
	flag.AddPrism(0.055, frontZ+0.010, 0.42, 0.46, 0.014, 0.014, 8, 0, true, true)
}

// mmlbBuildStreet builds a heavy blue US sidewalk 4-legged steel collection mailbox.
func mmlbBuildStreet(body, post, flag *mmlbBuilder, openAngle float64, rng *mmlbRNG) {
	wScale := 1.0 + rng.Signed(0.025)
	halfW := 0.225 * wScale
	halfD := 0.220 * wScale
	legTopY := 0.31

	// Four sturdy corner steel legs with flared foot pads and underside apron frame.
	legInsetX := halfW - 0.042
	legInsetZ := halfD - 0.042
	legHalf := 0.026
	corners := [4][2]float64{
		{-legInsetX, -legInsetZ},
		{legInsetX, -legInsetZ},
		{-legInsetX, legInsetZ},
		{legInsetX, legInsetZ},
	}
	for _, c := range corners {
		post.AddBox(c[0]-legHalf*1.45, 0.00, c[1]-legHalf*1.45, c[0]+legHalf*1.45, 0.026, c[1]+legHalf*1.45)
		post.AddBox(c[0]-legHalf, 0.026, c[1]-legHalf, c[0]+legHalf, legTopY, c[1]+legHalf)
	}
	post.AddBox(-halfW*0.95, legTopY-0.03, -halfD*0.95, halfW*0.95, legTopY+0.01, halfD*0.95)

	// Main steel collection cabinet body.
	bodyTopY := 0.96
	body.AddBox(-halfW, legTopY, -halfD, halfW, bodyTopY, halfD)

	// Reinforced vertical corner ribs.
	ribW := 0.018
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (halfW - 0.004)
			cz := sz * (halfD - 0.004)
			body.AddBox(cx-ribW, legTopY, cz-ribW, cx+ribW, bodyTopY+0.01, cz+ribW)
		}
	}

	// Vaulted arched hooded top curving along X with overhanging front rain eaves.
	archR := halfW * 1.03
	body.addArchShell(0, bodyTopY, -halfD-0.015, halfD+0.045, archR-0.028, archR, 14)
	body.addArchedCap(0, bodyTopY, -halfD-0.015, -halfD+0.015, archR, 14)
	body.addArchedCap(0, bodyTopY, halfD-0.015, halfD+0.015, archR, 14)

	// Recessed dark chute throat on the upper front face.
	chuteW := halfW * 0.72
	chuteY0 := 0.855
	chuteY1 := 1.02
	post.AddBox(-chuteW, chuteY0, halfD-0.02, chuteW, chuteY1, halfD+0.016)

	// Angled pull-down mail chute door hinged at bottom edge (0, chuteY0, halfD+0.015).
	chutePivot := [3]float64{0, chuteY0, halfD + 0.015}
	chuteRad := (10.0 + openAngle*0.75) * math.Pi / 180.0
	chuteH := chuteY1 - chuteY0
	body.AddRotatedBox(chutePivot, chuteRad, -chuteW*1.04, 0, 0, chuteW*1.04, chuteH, 0.022)
	// Side cheek plates of the pull-down chute.
	body.AddRotatedBox(chutePivot, chuteRad, -chuteW*1.04, 0, -0.055, -chuteW*0.92, chuteH*0.88, 0)
	body.AddRotatedBox(chutePivot, chuteRad, chuteW*0.92, 0, -0.055, chuteW*1.04, chuteH*0.88, 0)

	// Wide brushed steel pull handle bar across the top of the chute door (rotates with chute).
	flag.AddRotatedBox(chutePivot, chuteRad, -chuteW*0.76, chuteH-0.026, 0.022, chuteW*0.76, chuteH-0.008, 0.046)
	flag.AddRotatedBox(chutePivot, chuteRad, -chuteW*0.68, chuteH-0.026, 0.016, -chuteW*0.58, chuteH-0.008, 0.036)
	flag.AddRotatedBox(chutePivot, chuteRad, chuteW*0.58, chuteH-0.026, 0.016, chuteW*0.68, chuteH-0.008, 0.036)

	// Front postal emblem plate, schedule plaque & lower service door lock bezel.
	flag.AddBox(-0.125, 0.60, halfD, 0.125, 0.77, halfD+0.012)
	flag.AddBox(-0.085, 0.44, halfD, 0.085, 0.54, halfD+0.010)
	post.AddBox(-0.16, 0.36, halfD+0.002, 0.16, 0.372, halfD+0.009)
}

// mmlbBuildJapanese builds a classic rectangular red Japanese street postbox (yubin-posuto) on a central pedestal post.
func mmlbBuildJapanese(body, post, flag *mmlbBuilder, openAngle float64, rng *mmlbRNG) {
	wScale := 1.0 + rng.Signed(0.025)
	halfW := 0.215 * wScale
	halfD := 0.165 * wScale

	// Bolted base flange and cylindrical central pedestal post.
	post.AddPrism(0, 0, 0.00, 0.038, 0.175, 0.165, 16, 0, true, true)
	post.AddPrism(0, 0, 0.038, 0.625, 0.068, 0.064, 16, 0, true, true)
	post.AddBox(-0.14, 0.61, -0.13, 0.14, 0.65, 0.13)

	// Rectangular enameled red steel cabinet body.
	boxY0 := 0.65
	boxY1 := 1.21
	body.AddBox(-halfW, boxY0, -halfD, halfW, boxY1, halfD)

	// Overhanging flat stepped rain cap roof.
	body.AddBox(-halfW-0.018, boxY1, -halfD-0.018, halfW+0.018, boxY1+0.024, halfD+0.024)
	body.AddBox(-halfW-0.006, boxY1+0.024, -halfD-0.006, halfW+0.006, 1.25, halfD+0.008)

	// Twin side-by-side recessed mail slots on the upper front (+Z).
	slotY0 := 1.055
	slotY1 := 1.115
	slotOffsets := [2][2]float64{
		{-halfW + 0.032, -0.020},
		{0.020, halfW - 0.032},
	}
	flapRad := -openAngle * math.Pi / 180.0
	for _, s := range slotOffsets {
		x0, x1 := s[0], s[1]
		// Rain visor hood above each slot.
		body.AddBox(x0-0.010, slotY1+0.006, halfD-0.004, x1+0.010, slotY1+0.024, halfD+0.034)
		// Contrasting rectangular bezel framing the slot.
		flag.AddBox(x0-0.008, slotY0-0.008, halfD, x1+0.008, slotY0, halfD+0.014)
		flag.AddBox(x0-0.008, slotY1, halfD, x1+0.008, slotY1+0.008, halfD+0.014)
		flag.AddBox(x0-0.008, slotY0, halfD, x0, slotY1, halfD+0.014)
		flag.AddBox(x1, slotY0, halfD, x1+0.008, slotY1, halfD+0.014)
		// Label strip above each slot.
		flag.AddBox(x0, slotY1+0.030, halfD, x1, slotY1+0.062, halfD+0.008)
		// Hinged slot flap pivoting with openAngle.
		pivot := [3]float64{0.5 * (x0 + x1), slotY1, halfD + 0.010}
		halfSlotW := 0.5*(x1-x0) - 0.003
		body.AddRotatedBox(pivot, flapRad, -halfSlotW, -(slotY1 - slotY0), -0.006, halfSlotW, 0, 0.004)
	}

	// Stylized Japanese postal emblem (〒) relief on the front face.
	emblemZ0 := halfD
	emblemZ1 := halfD + 0.012
	flag.AddBox(-0.058, 0.945, emblemZ0, 0.058, 0.965, emblemZ1)
	flag.AddBox(-0.058, 0.905, emblemZ0, 0.058, 0.925, emblemZ1)
	flag.AddBox(-0.011, 0.825, emblemZ0, 0.011, 0.915, emblemZ1)

	// Collection timetable plate on the lower front face.
	flag.AddBox(-0.085, 0.695, halfD, 0.085, 0.785, halfD+0.009)
}

// mmlbBuildWall builds a compact residential porch wall-mounted mailbox with sloped hinged top lid and lower newspaper hooks.
func mmlbBuildWall(body, post, flag *mmlbBuilder, openAngle float64, rng *mmlbRNG) {
	wScale := 1.0 + rng.Signed(0.03)
	halfW := 0.165 * wScale
	boxZ0 := -0.055
	boxZ1 := 0.070

	// Wall-mount rear steel backplate with 4 corner mounting bosses.
	post.AddBox(-halfW-0.020, 0.09, boxZ0-0.022, halfW+0.020, 0.435, boxZ0)
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{0.115, 0.410} {
			cx := sx * (halfW + 0.006)
			post.AddTube([3]float64{cx, sy, boxZ0 - 0.024}, [3]float64{cx, sy, boxZ0 + 0.004}, 0.009, 0.009, 8, true, true)
		}
	}

	// Main residential steel/brass mail compartment box (open top throat under the lid).
	boxY0 := 0.115
	boxY1 := 0.375
	wallT := 0.012
	body.AddBox(-halfW, boxY0, boxZ0, halfW, boxY0+wallT, boxZ1)
	body.AddBox(-halfW, boxY0, boxZ0, halfW, boxY1+0.022, boxZ0+wallT)
	body.AddBox(-halfW, boxY0+wallT, boxZ0+wallT, -halfW+wallT, boxY1, boxZ1)
	body.AddBox(halfW-wallT, boxY0+wallT, boxZ0+wallT, halfW, boxY1, boxZ1)
	body.AddBox(-halfW, boxY0+wallT, boxZ1-wallT, halfW, boxY1-0.012, boxZ1)

	// Recessed decorative brass nameplate and trim bar on front face.
	flag.AddBox(-halfW*0.58, 0.255, boxZ1, halfW*0.58, 0.305, boxZ1+0.010)
	flag.AddBox(-halfW*0.78, 0.165, boxZ1, halfW*0.78, 0.178, boxZ1+0.008)

	// Sloped hinged top lid pivoting upward around rear top edge (0, boxY1+0.022, boxZ0).
	lidPivot := [3]float64{0, boxY1 + 0.022, boxZ0}
	// Base downward slope of 12 degrees toward front, minus openAngle to lift upward.
	lidRad := (12.0 - openAngle) * math.Pi / 180.0
	lidDepth := (boxZ1 - boxZ0) + 0.032
	body.AddRotatedBox(lidPivot, lidRad, -halfW-0.012, -0.008, 0, halfW+0.012, 0.008, lidDepth)
	// Front overhanging lip & brass lift tab (rotates with the lid).
	body.AddRotatedBox(lidPivot, lidRad, -halfW-0.012, -0.024, lidDepth-0.010, halfW+0.012, 0.008, lidDepth)
	flag.AddRotatedBox(lidPivot, lidRad, -0.035, -0.020, lidDepth, 0.035, -0.004, lidDepth+0.022)

	// Twin curved lower newspaper hooks hanging below the box (Y = 0.00..0.115).
	hookXs := [2]float64{-halfW * 0.56, halfW * 0.56}
	for _, hx := range hookXs {
		pts := [][3]float64{
			{hx, boxY0, -0.012},
			{hx, 0.055, -0.012},
			{hx, 0.014, 0.008},
			{hx, 0.010, 0.048},
			{hx, 0.038, 0.072},
			{hx, 0.074, 0.068},
		}
		for i := 0; i < len(pts)-1; i++ {
			flag.AddTube(pts[i], pts[i+1], 0.009, 0.009, 8, i == 0, i == len(pts)-2)
		}
	}
}

// -----------------------------------------------------------------------------
// Geometry builder, deterministic RNG & math helpers
// -----------------------------------------------------------------------------

type mmlbRNG struct {
	state uint64
	zero  bool
}

func mmlbNewRNG(seed int64) *mmlbRNG {
	if seed == 0 {
		return &mmlbRNG{zero: true}
	}
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mmlbRNG{state: s}
}

func (r *mmlbRNG) nextUnit() float64 {
	if r.zero {
		return 0.5
	}
	// SplitMix64 step for high-quality deterministic variation.
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z = z ^ (z >> 31)
	return float64(z>>11) / float64(uint64(1)<<53)
}

func (r *mmlbRNG) Signed(amp float64) float64 {
	return (r.nextUnit()*2.0 - 1.0) * amp
}

type mmlbBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mmlbBuilder) ToMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   b.idx,
	})
}

func (b *mmlbBuilder) GroundAndScale(shiftY, scale float64) {
	for i, p := range b.pos {
		b.pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * scale),
			Y: float32((float64(p.Y) + shiftY) * scale),
			Z: float32(float64(p.Z) * scale),
		}
	}
}

func (b *mmlbBuilder) AddVert(p, n [3]float64, u, v float64) uint32 {
	n = mmlbVecNorm(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mmlbBuilder) AddTri(i0, i1, i2 uint32) {
	p0 := [3]float64{float64(b.pos[i0].X), float64(b.pos[i0].Y), float64(b.pos[i0].Z)}
	p1 := [3]float64{float64(b.pos[i1].X), float64(b.pos[i1].Y), float64(b.pos[i1].Z)}
	p2 := [3]float64{float64(b.pos[i2].X), float64(b.pos[i2].Y), float64(b.pos[i2].Z)}
	face := mmlbVecCross(mmlbVecSub(p1, p0), mmlbVecSub(p2, p0))
	avgN := [3]float64{
		float64(b.nrm[i0].X + b.nrm[i1].X + b.nrm[i2].X),
		float64(b.nrm[i0].Y + b.nrm[i1].Y + b.nrm[i2].Y),
		float64(b.nrm[i0].Z + b.nrm[i1].Z + b.nrm[i2].Z),
	}
	if mmlbVecDot(face, avgN) < 0 {
		i1, i2 = i2, i1
	}
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mmlbBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	v0 := b.AddVert(p0, n, 0, 0)
	v1 := b.AddVert(p1, n, 1, 0)
	v2 := b.AddVert(p2, n, 1, 1)
	v3 := b.AddVert(p3, n, 0, 1)
	b.AddTri(v0, v1, v2)
	b.AddTri(v0, v2, v3)
}

func (b *mmlbBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	cx := 0.5 * (x0 + x1)
	cy := 0.5 * (y0 + y1)
	cz := 0.5 * (z0 + z1)
	hx := 0.5 * math.Abs(x1-x0)
	hy := 0.5 * math.Abs(y1-y0)
	hz := 0.5 * math.Abs(z1-z0)
	b.AddOrientedBox([3]float64{cx, cy, cz}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, hx, hy, hz)
}

func (b *mmlbBuilder) AddRotatedBox(pivot [3]float64, angleX float64, x0, y0, z0, x1, y1, z1 float64) {
	c, s := math.Cos(angleX), math.Sin(angleX)
	axX := [3]float64{1, 0, 0}
	axY := [3]float64{0, c, s}
	axZ := [3]float64{0, -s, c}

	lx := 0.5 * (x0 + x1)
	ly := 0.5 * (y0 + y1)
	lz := 0.5 * (z0 + z1)
	hx := 0.5 * math.Abs(x1-x0)
	hy := 0.5 * math.Abs(y1-y0)
	hz := 0.5 * math.Abs(z1-z0)

	center := mmlbVecAdd(pivot, mmlbVecScale(axX, lx))
	center = mmlbVecAdd(center, mmlbVecScale(axY, ly))
	center = mmlbVecAdd(center, mmlbVecScale(axZ, lz))
	b.AddOrientedBox(center, axX, axY, axZ, hx, hy, hz)
}

func (b *mmlbBuilder) AddOrientedBox(center, axX, axY, axZ [3]float64, hx, hy, hz float64) {
	axX = mmlbVecNorm(axX)
	axY = mmlbVecNorm(axY)
	axZ = mmlbVecNorm(axZ)

	pt := func(sx, sy, sz float64) [3]float64 {
		p := mmlbVecAdd(center, mmlbVecScale(axX, sx*hx))
		p = mmlbVecAdd(p, mmlbVecScale(axY, sy*hy))
		p = mmlbVecAdd(p, mmlbVecScale(axZ, sz*hz))
		return p
	}

	b.AddQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), axX)
	b.AddQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mmlbVecScale(axX, -1))
	b.AddQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), axY)
	b.AddQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mmlbVecScale(axY, -1))
	b.AddQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), axZ)
	b.AddQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mmlbVecScale(axZ, -1))
}

// addArchShell extrudes a thick semicircular arch (0..pi) along Z from z0 to z1 with inner/outer radii.
func (b *mmlbBuilder) addArchShell(cx, cy, z0, z1, rInner, rOuter float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := u0 * math.Pi
		a1 := u1 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Outer curved face.
		nOut0 := [3]float64{c0, s0, 0}
		nOut1 := [3]float64{c1, s1, 0}
		vo00 := b.AddVert([3]float64{cx + rOuter*c0, cy + rOuter*s0, z0}, nOut0, u0, 0)
		vo10 := b.AddVert([3]float64{cx + rOuter*c1, cy + rOuter*s1, z0}, nOut1, u1, 0)
		vo11 := b.AddVert([3]float64{cx + rOuter*c1, cy + rOuter*s1, z1}, nOut1, u1, 1)
		vo01 := b.AddVert([3]float64{cx + rOuter*c0, cy + rOuter*s0, z1}, nOut0, u0, 1)
		b.AddTri(vo00, vo11, vo10)
		b.AddTri(vo00, vo01, vo11)

		// Inner curved face.
		nIn0 := [3]float64{-c0, -s0, 0}
		nIn1 := [3]float64{-c1, -s1, 0}
		vi00 := b.AddVert([3]float64{cx + rInner*c0, cy + rInner*s0, z0}, nIn0, u0, 0)
		vi10 := b.AddVert([3]float64{cx + rInner*c1, cy + rInner*s1, z0}, nIn1, u1, 0)
		vi11 := b.AddVert([3]float64{cx + rInner*c1, cy + rInner*s1, z1}, nIn1, u1, 1)
		vi01 := b.AddVert([3]float64{cx + rInner*c0, cy + rInner*s0, z1}, nIn0, u0, 1)
		b.AddTri(vi00, vi10, vi11)
		b.AddTri(vi00, vi11, vi01)

		// Front rim (+Z) and back rim (-Z).
		b.AddQuad(
			[3]float64{cx + rInner*c0, cy + rInner*s0, z1},
			[3]float64{cx + rOuter*c0, cy + rOuter*s0, z1},
			[3]float64{cx + rOuter*c1, cy + rOuter*s1, z1},
			[3]float64{cx + rInner*c1, cy + rInner*s1, z1},
			[3]float64{0, 0, 1},
		)
		b.AddQuad(
			[3]float64{cx + rOuter*c0, cy + rOuter*s0, z0},
			[3]float64{cx + rInner*c0, cy + rInner*s0, z0},
			[3]float64{cx + rInner*c1, cy + rInner*s1, z0},
			[3]float64{cx + rOuter*c1, cy + rOuter*s1, z0},
			[3]float64{0, 0, -1},
		)
	}
	// Bottom edge caps at angle 0 (+X) and angle pi (-X).
	b.AddQuad(
		[3]float64{cx + rInner, cy, z0},
		[3]float64{cx + rOuter, cy, z0},
		[3]float64{cx + rOuter, cy, z1},
		[3]float64{cx + rInner, cy, z1},
		[3]float64{0, -1, 0},
	)
	b.AddQuad(
		[3]float64{cx - rOuter, cy, z0},
		[3]float64{cx - rInner, cy, z0},
		[3]float64{cx - rInner, cy, z1},
		[3]float64{cx - rOuter, cy, z1},
		[3]float64{0, -1, 0},
	)
}

// addArchedCap extrudes a solid semicircular cap plate along Z from z0 to z1.
func (b *mmlbBuilder) addArchedCap(cx, cy, z0, z1, r float64, segs int) {
	b.addRotatedArchedCap([3]float64{0, 0, 0}, 0, cx, cy, z0, z1, r, segs)
}

// addRotatedArchedCap extrudes a solid semicircular cap plate rotated around pivot along X.
func (b *mmlbBuilder) addRotatedArchedCap(pivot [3]float64, angleX, cx, cy, z0, z1, r float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	cA, sA := math.Cos(angleX), math.Sin(angleX)
	axX := [3]float64{1, 0, 0}
	axY := [3]float64{0, cA, sA}
	axZ := [3]float64{0, -sA, cA}

	toWorld := func(x, y, z float64) [3]float64 {
		p := mmlbVecAdd(pivot, mmlbVecScale(axX, x))
		p = mmlbVecAdd(p, mmlbVecScale(axY, y))
		p = mmlbVecAdd(p, mmlbVecScale(axZ, z))
		return p
	}
	dirWorld := func(x, y, z float64) [3]float64 {
		p := mmlbVecScale(axX, x)
		p = mmlbVecAdd(p, mmlbVecScale(axY, y))
		p = mmlbVecAdd(p, mmlbVecScale(axZ, z))
		return p
	}

	nFront := axZ
	nBack := mmlbVecScale(axZ, -1)
	cFront := b.AddVert(toWorld(cx, cy, z1), nFront, 0.5, 0)
	cBack := b.AddVert(toWorld(cx, cy, z0), nBack, 0.5, 0)

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := u0 * math.Pi
		a1 := u1 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0F := toWorld(cx+r*c0, cy+r*s0, z1)
		p1F := toWorld(cx+r*c1, cy+r*s1, z1)
		p0B := toWorld(cx+r*c0, cy+r*s0, z0)
		p1B := toWorld(cx+r*c1, cy+r*s1, z0)

		vf0 := b.AddVert(p0F, nFront, 0.5+0.5*c0, s0)
		vf1 := b.AddVert(p1F, nFront, 0.5+0.5*c1, s1)
		b.AddTri(cFront, vf0, vf1)

		vb0 := b.AddVert(p0B, nBack, 0.5+0.5*c0, s0)
		vb1 := b.AddVert(p1B, nBack, 0.5+0.5*c1, s1)
		b.AddTri(cBack, vb1, vb0)

		// Curved outer edge strip.
		n0 := dirWorld(c0, s0, 0)
		n1 := dirWorld(c1, s1, 0)
		ve00 := b.AddVert(p0B, n0, u0, 0)
		ve10 := b.AddVert(p1B, n1, u1, 0)
		ve11 := b.AddVert(p1F, n1, u1, 1)
		ve01 := b.AddVert(p0F, n0, u0, 1)
		b.AddTri(ve00, ve11, ve10)
		b.AddTri(ve00, ve01, ve11)
	}

	// Bottom flat edge of the semicircle.
	b.AddQuad(
		toWorld(cx-r, cy, z0),
		toWorld(cx+r, cy, z0),
		toWorld(cx+r, cy, z1),
		toWorld(cx-r, cy, z1),
		mmlbVecScale(axY, -1),
	)
}

func (b *mmlbBuilder) AddPrism(cx, cz, y0, y1, r0, r1 float64, sides int, angleOffset float64, capBottom, capTop bool) {
	if sides < 3 {
		sides = 3
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Hypot(dy, dr)
	ny := 0.0
	nr := 1.0
	if slopeLen > 1e-9 {
		ny = dr / slopeLen
		nr = dy / slopeLen
	}

	for i := 0; i < sides; i++ {
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		a0 := angleOffset + u0*2.0*math.Pi
		a1 := angleOffset + u1*2.0*math.Pi

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
		p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
		p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
		p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

		n0 := [3]float64{nr * c0, ny, nr * s0}
		n1 := [3]float64{nr * c1, ny, nr * s1}

		v00 := b.AddVert(p00, n0, u0, 0)
		v10 := b.AddVert(p10, n1, u1, 0)
		v11 := b.AddVert(p11, n1, u1, 1)
		v01 := b.AddVert(p01, n0, u0, 1)
		b.AddTri(v00, v11, v10)
		b.AddTri(v00, v01, v11)
	}

	if capBottom && r0 > 1e-6 {
		n := [3]float64{0, -1, 0}
		center := b.AddVert([3]float64{cx, y0, cz}, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := angleOffset + float64(i)/float64(sides)*2.0*math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.AddVert([3]float64{cx + r0*c, y0, cz + r0*s}, n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(center, ring[i], ring[(i+1)%sides])
		}
	}

	if capTop && r1 > 1e-6 {
		n := [3]float64{0, 1, 0}
		center := b.AddVert([3]float64{cx, y1, cz}, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := angleOffset + float64(i)/float64(sides)*2.0*math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.AddVert([3]float64{cx + r1*c, y1, cz + r1*s}, n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(center, ring[(i+1)%sides], ring[i])
		}
	}
}

func (b *mmlbBuilder) AddDome(cx, cy, cz, rx, ry, rz float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 3 {
		stacks = 3
	}
	grid := make([][]uint32, stacks+1)
	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := v * (math.Pi * 0.5) // 0 (apex) -> pi/2 (equator)
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, slices+1)
		for sl := 0; sl <= slices; sl++ {
			u := float64(sl) / float64(slices)
			theta := u * 2.0 * math.Pi
			ct, stt := math.Cos(theta), math.Sin(theta)
			dx := sp * ct
			dy := cp
			dz := sp * stt
			p := [3]float64{cx + rx*dx, cy + ry*dy, cz + rz*dz}
			n := [3]float64{dx / rx, dy / ry, dz / rz}
			row[sl] = b.AddVert(p, n, u, 1.0-v)
		}
		grid[st] = row
	}
	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			v00 := grid[st][sl]
			v10 := grid[st][sl+1]
			v01 := grid[st+1][sl]
			v11 := grid[st+1][sl+1]
			if st > 0 {
				b.AddTri(v00, v01, v10)
			}
			b.AddTri(v10, v01, v11)
		}
	}
}

func (b *mmlbBuilder) AddTube(p0, p1 [3]float64, r0, r1 float64, sides int, capStart, capEnd bool) {
	if sides < 3 {
		sides = 3
	}
	delta := mmlbVecSub(p1, p0)
	length := mmlbVecLen(delta)
	if length < 1e-9 {
		return
	}
	axis := mmlbVecScale(delta, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mmlbVecDot(axis, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mmlbVecNorm(mmlbVecCross(ref, axis))
	vAxis := mmlbVecNorm(mmlbVecCross(axis, uAxis))

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	for i := 0; i < sides; i++ {
		f0 := float64(i) / float64(sides)
		f1 := float64(i+1) / float64(sides)
		a0 := f0 * 2.0 * math.Pi
		a1 := f1 * 2.0 * math.Pi

		dir0 := mmlbVecAdd(mmlbVecScale(uAxis, math.Cos(a0)), mmlbVecScale(vAxis, math.Sin(a0)))
		dir1 := mmlbVecAdd(mmlbVecScale(uAxis, math.Cos(a1)), mmlbVecScale(vAxis, math.Sin(a1)))

		q00 := mmlbVecAdd(p0, mmlbVecScale(dir0, r0))
		q10 := mmlbVecAdd(p0, mmlbVecScale(dir1, r0))
		q11 := mmlbVecAdd(p1, mmlbVecScale(dir1, r1))
		q01 := mmlbVecAdd(p1, mmlbVecScale(dir0, r1))

		n0 := mmlbVecAdd(mmlbVecScale(dir0, nRadial), mmlbVecScale(axis, nAxial))
		n1 := mmlbVecAdd(mmlbVecScale(dir1, nRadial), mmlbVecScale(axis, nAxial))

		v00 := b.AddVert(q00, n0, f0, 0)
		v10 := b.AddVert(q10, n1, f1, 0)
		v11 := b.AddVert(q11, n1, f1, 1)
		v01 := b.AddVert(q01, n0, f0, 1)
		b.AddTri(v00, v10, v11)
		b.AddTri(v00, v11, v01)
	}

	if capStart && r0 > 1e-6 {
		n := mmlbVecScale(axis, -1)
		center := b.AddVert(p0, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := float64(i) / float64(sides) * 2.0 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			dir := mmlbVecAdd(mmlbVecScale(uAxis, c), mmlbVecScale(vAxis, s))
			ring[i] = b.AddVert(mmlbVecAdd(p0, mmlbVecScale(dir, r0)), n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(center, ring[(i+1)%sides], ring[i])
		}
	}

	if capEnd && r1 > 1e-6 {
		n := axis
		center := b.AddVert(p1, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := float64(i) / float64(sides) * 2.0 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			dir := mmlbVecAdd(mmlbVecScale(uAxis, c), mmlbVecScale(vAxis, s))
			ring[i] = b.AddVert(mmlbVecAdd(p1, mmlbVecScale(dir, r1)), n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(center, ring[i], ring[(i+1)%sides])
		}
	}
}

func mmlbCombinedBounds(builders ...*mmlbBuilder) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, b := range builders {
		for _, p := range b.pos {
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
	return bMin, bMax
}

func mmlbParseHexColor(raw string) ([3]float64, string, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	r := mmlbSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mmlbSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mmlbSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, strings.ToLower(s), nil
}

func mmlbSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mmlbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mmlbVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mmlbVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mmlbVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mmlbVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mmlbVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mmlbVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mmlbVecNorm(a [3]float64) [3]float64 {
	l := mmlbVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mmlbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshmailbox-*.tmp")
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
