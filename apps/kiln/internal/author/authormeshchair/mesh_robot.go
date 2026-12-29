package authormeshchair

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultMeshRobotStyle is the default procedural robot archetype.
	DefaultMeshRobotStyle = "helper"
	// DefaultMeshRobotGlow enables emissive visor eyes, chest core and status LEDs by default.
	DefaultMeshRobotGlow = true
	// DefaultMeshRobotSeed is the default deterministic RNG seed.
	DefaultMeshRobotSeed int64 = 1

	mrbtMinHeight = 0.2
	mrbtMaxHeight = 20.0
)

var mrbtValidStyles = []string{"helper", "mech", "rover", "retro", "automaton"}

// MeshRobotStyles returns the supported procedural robot styles.
func MeshRobotStyles() []string {
	out := make([]string, len(mrbtValidStyles))
	copy(out, mrbtValidStyles)
	return out
}

// ParseMeshRobotStyle validates and normalizes a robot style name.
func ParseMeshRobotStyle(s string) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(s))
	if norm == "" {
		return DefaultMeshRobotStyle, nil
	}
	for _, valid := range mrbtValidStyles {
		if norm == valid {
			return valid, nil
		}
	}
	return "", fmt.Errorf("gen mesh robot: unknown style %q (want one of: %s)", s, strings.Join(mrbtValidStyles, ", "))
}

// DefaultMeshRobotHeight returns the default overall height in metres for a robot style.
func DefaultMeshRobotHeight(style string) float64 {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "mech":
		return 2.4
	case "rover":
		return 0.9
	case "automaton":
		return 1.8
	case "retro":
		return 1.2
	default:
		return 1.2
	}
}

// DefaultMeshRobotColors returns the default sRGB #RRGGBB body, joint and glow colours for a style.
func DefaultMeshRobotColors(style string) (body, joint, glow string) {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "mech":
		return "#4e5d52", "#262b30", "#ff6a24"
	case "rover":
		return "#d4c39c", "#2c3138", "#33e8ff"
	case "retro":
		return "#9fb3c4", "#4a525c", "#ff3b30"
	case "automaton":
		return "#b88440", "#3b2d22", "#ffb833"
	default:
		return "#e4ebf2", "#38414d", "#29d3ff"
	}
}

// ParseMeshRobotColor parses an sRGB #RRGGBB (or RRGGBB) hex string into linear RGB [0, 1].
func ParseMeshRobotColor(s string) ([3]float32, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) != 6 {
		return [3]float32{}, fmt.Errorf("gen mesh robot: color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("gen mesh robot: invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(mrbtSRGBToLinear(r)),
		float32(mrbtSRGBToLinear(g)),
		float32(mrbtSRGBToLinear(b)),
	}, nil
}

func mrbtSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// MeshRobotOptions configures BuildMeshRobotBuilt and BuildMeshRobotGLB.
type MeshRobotOptions struct {
	// Style selects the robot archetype: helper, mech, rover, retro, or automaton.
	Style string
	// Height is the overall robot height in metres (0 uses the style default).
	Height float64
	// Glow illuminates visor eyes, chest core and status LEDs with emissive PBR output.
	Glow bool
	// BodyColor is the sRGB #RRGGBB hex colour for chassis/armor plates (empty uses style default).
	BodyColor string
	// JointColor is the sRGB #RRGGBB hex colour for joints, limbs and mechanical hardware (empty uses style default).
	JointColor string
	// GlowColor is the sRGB #RRGGBB hex colour for emissive visors, optics and LEDs (empty uses style default).
	GlowColor string
	// Seed controls deterministic subtle pose and proportion variation.
	Seed int64
}

// DefaultMeshRobotOptions returns the default procedural robot settings.
func DefaultMeshRobotOptions() MeshRobotOptions {
	body, joint, glow := DefaultMeshRobotColors(DefaultMeshRobotStyle)
	return MeshRobotOptions{
		Style:      DefaultMeshRobotStyle,
		Height:     DefaultMeshRobotHeight(DefaultMeshRobotStyle),
		Glow:       DefaultMeshRobotGlow,
		BodyColor:  body,
		JointColor: joint,
		GlowColor:  glow,
		Seed:       DefaultMeshRobotSeed,
	}
}

// MeshRobotReport summarizes the generated robot mesh, materials and bounds.
type MeshRobotReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Height     float64    `json:"height"`
	Glow       bool       `json:"glow"`
	BodyColor  string     `json:"bodyColor"`
	JointColor string     `json:"jointColor"`
	GlowColor  string     `json:"glowColor"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	Bytes      int        `json:"bytes,omitempty"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

func mrbtNormalizeOptions(o *MeshRobotOptions) (bodyLin, jointLin, glowLin [3]float32, err error) {
	style, err := ParseMeshRobotStyle(o.Style)
	if err != nil {
		return [3]float32{}, [3]float32{}, [3]float32{}, err
	}
	o.Style = style

	if math.IsNaN(o.Height) || math.IsInf(o.Height, 0) || o.Height < 0 {
		return [3]float32{}, [3]float32{}, [3]float32{}, fmt.Errorf("gen mesh robot: height must be in [%.1f, %.1f], got %v", mrbtMinHeight, mrbtMaxHeight, o.Height)
	}
	if o.Height == 0 {
		o.Height = DefaultMeshRobotHeight(style)
	}
	if o.Height < mrbtMinHeight || o.Height > mrbtMaxHeight {
		return [3]float32{}, [3]float32{}, [3]float32{}, fmt.Errorf("gen mesh robot: height must be in [%.1f, %.1f], got %v", mrbtMinHeight, mrbtMaxHeight, o.Height)
	}

	defBody, defJoint, defGlow := DefaultMeshRobotColors(style)
	if strings.TrimSpace(o.BodyColor) == "" {
		o.BodyColor = defBody
	}
	if strings.TrimSpace(o.JointColor) == "" {
		o.JointColor = defJoint
	}
	if strings.TrimSpace(o.GlowColor) == "" {
		o.GlowColor = defGlow
	}

	bodyLin, err = ParseMeshRobotColor(o.BodyColor)
	if err != nil {
		return [3]float32{}, [3]float32{}, [3]float32{}, diag.Usagef("-body-color: %v", err)
	}
	jointLin, err = ParseMeshRobotColor(o.JointColor)
	if err != nil {
		return [3]float32{}, [3]float32{}, [3]float32{}, diag.Usagef("-joint-color: %v", err)
	}
	glowLin, err = ParseMeshRobotColor(o.GlowColor)
	if err != nil {
		return [3]float32{}, [3]float32{}, [3]float32{}, diag.Usagef("-glow-color: %v", err)
	}

	return bodyLin, jointLin, glowLin, nil
}

// BuildMeshRobotGLB generates a procedural robot and writes a deterministic GLB atomically to outPath.
func BuildMeshRobotGLB(outPath string, opts MeshRobotOptions) (MeshRobotReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshRobotReport{}, errors.New("gen mesh robot: output path is required")
	}
	built, rep, err := BuildMeshRobotBuilt(opts)
	if err != nil {
		return MeshRobotReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshRobotReport{}, fmt.Errorf("gen mesh robot: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshRobotReport{}, fmt.Errorf("gen mesh robot: mkdir: %w", err)
	}
	if err := mrbtWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshRobotReport{}, fmt.Errorf("gen mesh robot: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

// BuildMeshRobotBuilt generates a procedural robot as an in-memory scenemodel.Built.
func BuildMeshRobotBuilt(opts MeshRobotOptions) (*scenemodel.Built, MeshRobotReport, error) {
	bodyLin, jointLin, glowLin, err := mrbtNormalizeOptions(&opts)
	if err != nil {
		return nil, MeshRobotReport{}, err
	}

	bodyBuf := &mrbtBuilder{}
	jointBuf := &mrbtBuilder{}
	glowBuf := &mrbtBuilder{}
	rng := mrbtNewRNG(opts.Seed)

	switch opts.Style {
	case "helper":
		mrbtBuildHelper(bodyBuf, jointBuf, glowBuf, rng)
	case "mech":
		mrbtBuildMech(bodyBuf, jointBuf, glowBuf, rng)
	case "rover":
		mrbtBuildRover(bodyBuf, jointBuf, glowBuf, rng)
	case "retro":
		mrbtBuildRetro(bodyBuf, jointBuf, glowBuf, rng)
	case "automaton":
		mrbtBuildAutomaton(bodyBuf, jointBuf, glowBuf, rng)
	}

	// Ground strictly at Y = 0 and scale uniformly to exact requested height.
	minY, maxY := mrbtCombinedYRange(bodyBuf, jointBuf, glowBuf)
	if math.IsInf(minY, 0) || math.IsNaN(minY) || maxY <= minY {
		return nil, MeshRobotReport{}, errors.New("gen mesh robot: generated empty geometry")
	}
	scale := opts.Height / (maxY - minY)
	for _, b := range []*mrbtBuilder{bodyBuf, jointBuf, glowBuf} {
		b.Translate(0, -minY, 0)
		b.ScaleUniform(scale)
	}

	// Final grounding guard against floating-point drift.
	finalMinY, _ := mrbtCombinedYRange(bodyBuf, jointBuf, glowBuf)
	if finalMinY != 0 {
		for _, b := range []*mrbtBuilder{bodyBuf, jointBuf, glowBuf} {
			b.Translate(0, -finalMinY, 0)
		}
	}

	bodyMat, jointMat, glowMat := mrbtBuildMaterials(opts.Style, opts.Glow, bodyLin, jointLin, glowLin)

	type subSpec struct {
		buf *mrbtBuilder
		mat scenemodel.Material
	}
	specs := []subSpec{
		{buf: bodyBuf, mat: bodyMat},
		{buf: jointBuf, mat: jointMat},
		{buf: glowBuf, mat: glowMat},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	totalVerts := 0
	totalTris := 0
	for i, sp := range specs {
		mesh := sp.buf.ToRender3DMesh()
		mrbtRefreshTangents(&mesh)
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     uint32(i),
			MaterialID: uint32(i),
			Material:   sp.mat,
		})
		matNames = append(matNames, sp.mat.Name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	var bMin, bMax [3]float64
	hasBounds := false
	localBounds := math3d.AABBEmpty()
	for i := range parts {
		for _, p := range parts[i].Mesh.Positions {
			localBounds = localBounds.ExpandPoint(p)
			mrbtAccumBounds([3]float64{float64(p.X), float64(p.Y), float64(p.Z)}, &bMin, &bMax, &hasBounds)
		}
	}

	root := scene3d.NewNode("root")
	robotNode := scene3d.NewNode("robot_" + opts.Style)
	robotNode.SetLocalBounds(localBounds)
	root.AddChild(robotNode)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{robotNode.Name: robotNode},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   robotNode,
				Object: robotNode.Name,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshRobotReport{
		Style:      opts.Style,
		Height:     opts.Height,
		Glow:       opts.Glow,
		BodyColor:  opts.BodyColor,
		JointColor: opts.JointColor,
		GlowColor:  opts.GlowColor,
		Seed:       opts.Seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  bMin,
		BoundsMax:  bMax,
	}
	return built, rep, nil
}

func mrbtBuildMaterials(style string, glow bool, bodyLin, jointLin, glowLin [3]float32) (body, joint, emissive scenemodel.Material) {
	var bodyMetal, bodyRough float32
	var jointMetal, jointRough float32
	switch style {
	case "mech":
		bodyMetal, bodyRough = 0.55, 0.44
		jointMetal, jointRough = 0.78, 0.42
	case "rover":
		bodyMetal, bodyRough = 0.42, 0.46
		jointMetal, jointRough = 0.65, 0.54
	case "retro":
		bodyMetal, bodyRough = 0.78, 0.32
		jointMetal, jointRough = 0.74, 0.44
	case "automaton":
		bodyMetal, bodyRough = 0.88, 0.28
		jointMetal, jointRough = 0.80, 0.42
	default: // helper
		bodyMetal, bodyRough = 0.25, 0.30
		jointMetal, jointRough = 0.72, 0.46
	}

	body = scenemodel.Material{
		Name:      "robot_body",
		BaseColor: math3d.Vec4{X: bodyLin[0], Y: bodyLin[1], Z: bodyLin[2], W: 1},
		Metallic:  bodyMetal,
		Roughness: bodyRough,
	}
	joint = scenemodel.Material{
		Name:      "robot_joint",
		BaseColor: math3d.Vec4{X: jointLin[0], Y: jointLin[1], Z: jointLin[2], W: 1},
		Metallic:  jointMetal,
		Roughness: jointRough,
	}
	if glow {
		emissive = scenemodel.Material{
			Name:      "robot_glow",
			BaseColor: math3d.Vec4{X: glowLin[0], Y: glowLin[1], Z: glowLin[2], W: 1},
			Metallic:  0.0,
			Roughness: 0.14,
			Emissive: math3d.Vec3{
				X: glowLin[0] * 1.8,
				Y: glowLin[1] * 1.8,
				Z: glowLin[2] * 1.8,
			},
		}
	} else {
		emissive = scenemodel.Material{
			Name:      "robot_glow",
			BaseColor: math3d.Vec4{X: 0.025, Y: 0.030, Z: 0.038, W: 1},
			Metallic:  0.10,
			Roughness: 0.18,
		}
	}
	return body, joint, emissive
}

// ---------------------------------------------------------------------------
// Style 1: helper — Cute rounded sci-fi companion/service droid
// ---------------------------------------------------------------------------

func mrbtBuildHelper(body, joint, glow *mrbtBuilder, rng *mrbtRNG) {
	// Subtle deterministic pose variation.
	headYaw := rng.RangeF(-0.10, 0.10)
	armWaveL := rng.RangeF(-0.08, 0.14)
	armWaveR := rng.RangeF(-0.08, 0.14)
	chassisScale := 1.0 + rng.RangeF(-0.03, 0.03)

	// Twin rounded tread/wheel pods grounded at Y = 0.
	for _, side := range []float64{-1, 1} {
		tx := side * 0.21 * chassisScale
		mrbtAddTreadPod(joint, tx, 0.0, 0.0, 0.11, 0.18, 0.42)
		// Front & rear wheel hubs on outer face.
		mrbtAddWheel(body, tx+side*0.045, 0.09, 0.12, 0.055, 0.03, true)
		mrbtAddWheel(body, tx+side*0.045, 0.09, -0.12, 0.055, 0.03, true)
		// Suspension strut up to lower chassis.
		mrbtAddCylinderAxis(joint, mrbtVec3{tx, 0.15, 0}, mrbtVec3{side * 0.11, 0.25, 0}, 0.032, 0.036, 12)
	}
	// Central undercarriage axle & waist ring.
	mrbtAddCylinderAxis(joint, mrbtVec3{-0.20 * chassisScale, 0.11, 0}, mrbtVec3{0.20 * chassisScale, 0.11, 0}, 0.035, 0.035, 12)
	mrbtAddFrustumY(joint, 0, 0.17, 0.27, 0, 0.14*chassisScale, 0.13*chassisScale, 0.17*chassisScale, 0.15*chassisScale, 20)

	// Pill/cylindrical main torso chassis.
	mrbtAddFrustumY(body, 0, 0.26, 0.70, 0, 0.19*chassisScale, 0.17*chassisScale, 0.22*chassisScale, 0.19*chassisScale, 24)
	mrbtAddDome(body, 0, 0.70, 0, 0.22*chassisScale, 0.07, 0.19*chassisScale, 24, 8)
	// Lower torso collar trim.
	mrbtAddFrustumY(body, 0, 0.23, 0.27, 0, 0.16*chassisScale, 0.14*chassisScale, 0.19*chassisScale, 0.17*chassisScale, 20)

	// Front chest bay bezel + glowing status core.
	mrbtAddBeveledBox(joint, 0, 0.50, 0.175*chassisScale, 0.18, 0.16, 0.05, 0.015)
	mrbtAddCylinderAxis(glow, mrbtVec3{0, 0.50, 0.195 * chassisScale}, mrbtVec3{0, 0.50, 0.215 * chassisScale}, 0.048, 0.042, 16)
	// Small horizontal status LED bars under core.
	mrbtAddBox(glow, -0.045, 0.44, 0.202*chassisScale, 0.032, 0.012, 0.012)
	mrbtAddBox(glow, 0.0, 0.44, 0.202*chassisScale, 0.032, 0.012, 0.012)
	mrbtAddBox(glow, 0.045, 0.44, 0.202*chassisScale, 0.032, 0.012, 0.012)

	// Rear battery backpack with cooling vents.
	mrbtAddBeveledBox(body, 0, 0.51, -0.20*chassisScale, 0.22, 0.26, 0.10, 0.02)
	for i := 0; i < 3; i++ {
		vy := 0.44 + float64(i)*0.06
		mrbtAddBox(joint, 0, vy, -0.252*chassisScale, 0.14, 0.022, 0.018)
	}

	// Articulated neck.
	mrbtAddFrustumY(joint, 0, 0.74, 0.84, 0, 0.085, 0.085, 0.075, 0.075, 16)

	// Domed head built in local buffers so we can apply deterministic yaw.
	headBody := &mrbtBuilder{}
	headJoint := &mrbtBuilder{}
	headGlow := &mrbtBuilder{}

	// Lower jaw/chin ring + upper dome.
	mrbtAddFrustumY(headBody, 0, 0.82, 0.96, 0, 0.175, 0.165, 0.195, 0.185, 24)
	mrbtAddDome(headBody, 0, 0.96, 0, 0.195, 0.18, 0.185, 24, 12)
	// Recessed visor faceplate facing +Z.
	mrbtAddBeveledBox(headJoint, 0, 0.94, 0.155, 0.24, 0.125, 0.075, 0.02)
	// Twin glowing friendly visor eyes.
	mrbtAddSphere(headGlow, -0.058, 0.945, 0.194, 0.034, 0.030, 0.016, 14, 10)
	mrbtAddSphere(headGlow, 0.058, 0.945, 0.194, 0.034, 0.030, 0.016, 14, 10)
	// Side ear-pods.
	for _, side := range []float64{-1, 1} {
		mrbtAddCylinderAxis(headJoint, mrbtVec3{side * 0.17, 0.95, 0}, mrbtVec3{side * 0.22, 0.95, 0}, 0.055, 0.048, 16)
		mrbtAddCylinderAxis(headBody, mrbtVec3{side * 0.215, 0.95, 0}, mrbtVec3{side * 0.235, 0.95, 0}, 0.044, 0.036, 16)
	}
	// Top comms antenna with glowing tip.
	mrbtAddCylinderAxis(headJoint, mrbtVec3{0.06, 1.11, -0.02}, mrbtVec3{0.085, 1.21, -0.03}, 0.012, 0.007, 10)
	mrbtAddSphere(headGlow, 0.087, 1.22, -0.03, 0.018, 0.018, 0.018, 10, 8)

	if headYaw != 0 {
		headBody.RotateY(0, 0, headYaw)
		headJoint.RotateY(0, 0, headYaw)
		headGlow.RotateY(0, 0, headYaw)
	}
	body.InternalAppendBuilder(headBody)
	joint.InternalAppendBuilder(headJoint)
	glow.InternalAppendBuilder(headGlow)

	// Twin articulated arms with shoulder ball joints, rounded segments, and twin-prong grippers.
	for _, side := range []float64{-1, 1} {
		wave := armWaveL
		if side > 0 {
			wave = armWaveR
		}
		sh := mrbtVec3{side * 0.245 * chassisScale, 0.63, 0.0}
		el := mrbtVec3{side * (0.31 * chassisScale), 0.46 + wave*0.25, 0.05 + wave*0.18}
		wr := mrbtVec3{side * (0.28 * chassisScale), 0.36 + wave*0.55, 0.19 + wave*0.25}

		mrbtAddSphere(joint, sh.x, sh.y, sh.z, 0.052, 0.052, 0.052, 12, 8)
		mrbtAddCylinderAxis(body, sh, el, 0.046, 0.040, 14)
		mrbtAddSphere(joint, el.x, el.y, el.z, 0.042, 0.042, 0.042, 12, 8)
		mrbtAddCylinderAxis(body, el, wr, 0.040, 0.034, 14)
		mrbtAddSphere(joint, wr.x, wr.y, wr.z, 0.034, 0.034, 0.034, 10, 8)

		// Twin-prong claw fingers facing +Z.
		for _, fOff := range []float64{-0.022, 0.022} {
			p0 := mrbtVec3{wr.x + fOff, wr.y, wr.z + 0.01}
			p1 := mrbtVec3{wr.x + fOff*1.15, wr.y - 0.01, wr.z + 0.075}
			mrbtAddCylinderAxis(joint, p0, p1, 0.011, 0.008, 8)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 2: mech — Heavy armored bipedal sci-fi/FPS combat mech-drone
// ---------------------------------------------------------------------------

func mrbtBuildMech(body, joint, glow *mrbtBuilder, rng *mrbtRNG) {
	torsoYaw := rng.RangeF(-0.07, 0.07)
	stanceW := 0.36 + rng.RangeF(-0.02, 0.02)

	// Reverse-jointed bipedal hydraulic legs grounded at Y = 0.
	for _, side := range []float64{-1, 1} {
		fx := side * stanceW
		// Heavy splayed foot pad + twin front toes + rear stabilizer heel.
		mrbtAddBeveledBox(joint, fx, 0.045, 0.02, 0.24, 0.09, 0.30, 0.015)
		mrbtAddBeveledBox(body, fx-0.065, 0.055, 0.22, 0.095, 0.08, 0.16, 0.015)
		mrbtAddBeveledBox(body, fx+0.065, 0.055, 0.22, 0.095, 0.08, 0.16, 0.015)
		mrbtAddBeveledBox(body, fx, 0.055, -0.18, 0.14, 0.08, 0.14, 0.015)

		ankle := mrbtVec3{fx, 0.11, 0.0}
		revKnee := mrbtVec3{fx, 0.56, -0.17}
		upperKnee := mrbtVec3{fx * 0.96, 0.88, 0.12}
		hip := mrbtVec3{side * 0.28, 1.12, -0.02}

		// Lower shin strut + rear hydraulic piston + front armor shin guard.
		mrbtAddSphere(joint, ankle.x, ankle.y, ankle.z, 0.075, 0.075, 0.075, 12, 8)
		mrbtAddCylinderAxis(joint, ankle, revKnee, 0.068, 0.062, 14)
		mrbtAddCylinderAxis(joint, mrbtVec3{fx, 0.14, -0.09}, mrbtVec3{fx, 0.50, -0.24}, 0.028, 0.024, 10)
		mrbtAddCylinderAxis(body, mrbtVec3{fx, 0.16, 0.07}, mrbtVec3{fx, 0.54, -0.09}, 0.065, 0.058, 8)

		// Reverse knee drum.
		mrbtAddCylinderAxis(joint, mrbtVec3{revKnee.x - 0.085, revKnee.y, revKnee.z}, mrbtVec3{revKnee.x + 0.085, revKnee.y, revKnee.z}, 0.082, 0.082, 14)

		// Mid leg forward strut + armor plate.
		mrbtAddCylinderAxis(joint, revKnee, upperKnee, 0.064, 0.072, 14)
		mrbtAddCylinderAxis(body, mrbtVec3{revKnee.x, revKnee.y + 0.04, revKnee.z + 0.05}, mrbtVec3{upperKnee.x, upperKnee.y + 0.03, upperKnee.z + 0.05}, 0.075, 0.082, 8)
		mrbtAddSphere(joint, upperKnee.x, upperKnee.y, upperKnee.z, 0.085, 0.085, 0.085, 12, 8)

		// Upper thigh armor + piston to hip.
		mrbtAddCylinderAxis(body, upperKnee, hip, 0.095, 0.105, 10)
		mrbtAddCylinderAxis(joint, mrbtVec3{upperKnee.x, upperKnee.y - 0.05, upperKnee.z - 0.07}, mrbtVec3{hip.x, hip.y - 0.06, hip.z - 0.08}, 0.032, 0.028, 10)
		mrbtAddCylinderAxis(joint, mrbtVec3{hip.x - side*0.08, hip.y, hip.z}, mrbtVec3{hip.x + side*0.06, hip.y, hip.z}, 0.088, 0.088, 14)
	}

	// Pelvis block & waist turret ring.
	mrbtAddBeveledBox(body, 0, 1.14, 0.0, 0.42, 0.22, 0.34, 0.03)
	mrbtAddFrustumY(joint, 0, 1.24, 1.38, 0, 0.19, 0.19, 0.21, 0.21, 18)

	// Upper torso & weapons built in local buffers for subtle torso yaw.
	uBody := &mrbtBuilder{}
	uJoint := &mrbtBuilder{}
	uGlow := &mrbtBuilder{}

	// Armored main chassis hull (forward-canted cockpit nose).
	mrbtAddBeveledBox(uBody, 0, 1.66, 0.02, 0.68, 0.56, 0.62, 0.06)
	mrbtAddBeveledBox(uBody, 0, 1.68, 0.28, 0.50, 0.38, 0.28, 0.05)
	// Top sensor crest / hatch.
	mrbtAddBeveledBox(uBody, 0, 2.02, -0.02, 0.46, 0.18, 0.44, 0.04)
	mrbtAddCylinderAxis(uJoint, mrbtVec3{-0.16, 2.10, -0.10}, mrbtVec3{-0.20, 2.38, -0.14}, 0.015, 0.008, 8)
	mrbtAddCylinderAxis(uJoint, mrbtVec3{0.16, 2.10, -0.10}, mrbtVec3{0.18, 2.28, -0.12}, 0.012, 0.007, 8)

	// Panoramic cockpit sensor visor facing +Z.
	mrbtAddBeveledBox(uJoint, 0, 1.72, 0.39, 0.38, 0.17, 0.09, 0.02)
	mrbtAddBeveledBox(uGlow, 0, 1.72, 0.432, 0.31, 0.095, 0.028, 0.008)
	// Lower chest intake vents & reactor glow slit.
	mrbtAddBox(uJoint, 0, 1.48, 0.34, 0.28, 0.11, 0.06)
	mrbtAddBox(uGlow, 0, 1.48, 0.372, 0.18, 0.032, 0.016)

	// Rear reactor pack & twin exhaust stacks.
	mrbtAddBeveledBox(uBody, 0, 1.68, -0.36, 0.48, 0.46, 0.24, 0.04)
	for _, side := range []float64{-1, 1} {
		mrbtAddCylinderAxis(uJoint, mrbtVec3{side * 0.14, 1.88, -0.40}, mrbtVec3{side * 0.16, 2.20, -0.46}, 0.055, 0.048, 12)
		mrbtAddBox(uGlow, side*0.14, 1.66, -0.485, 0.06, 0.22, 0.016)
	}

	// Angled shoulder pauldrons & heavy forearm weapon pods.
	for _, side := range []float64{-1, 1} {
		sx := side * 0.46
		mrbtAddCylinderAxis(uJoint, mrbtVec3{side * 0.32, 1.80, 0}, mrbtVec3{side * 0.50, 1.80, 0}, 0.095, 0.095, 14)

		// Angled shoulder pauldron shield.
		pauldron := &mrbtBuilder{}
		mrbtAddBeveledBox(pauldron, 0, 0, 0, 0.26, 0.32, 0.42, 0.035)
		pauldron.RotateZ(0, 0, -side*0.26)
		pauldron.Translate(sx+side*0.05, 1.92, 0.0)
		uBody.InternalAppendBuilder(pauldron)

		// Shoulder-mounted missile/sensor pod on right shoulder.
		if side > 0 {
			mrbtAddBeveledBox(uBody, side*0.42, 2.16, -0.06, 0.22, 0.18, 0.26, 0.025)
			for _, mx := range []float64{-0.05, 0.05} {
				for _, my := range []float64{-0.035, 0.035} {
					mrbtAddCylinderAxis(uJoint, mrbtVec3{side*0.42 + mx, 2.16 + my, 0.04}, mrbtVec3{side*0.42 + mx, 2.16 + my, 0.095}, 0.024, 0.024, 10)
				}
			}
		}

		// Upper arm + elbow + heavy twin-barrel weapon pod.
		sh := mrbtVec3{side * 0.50, 1.76, 0.0}
		el := mrbtVec3{side * 0.54, 1.44, -0.04}
		mrbtAddCylinderAxis(uJoint, sh, el, 0.065, 0.058, 12)
		mrbtAddSphere(uJoint, el.x, el.y, el.z, 0.078, 0.078, 0.078, 12, 8)

		// Forearm weapon pod casing facing +Z.
		mrbtAddBeveledBox(uBody, side*0.54, 1.42, 0.20, 0.20, 0.22, 0.48, 0.03)
		// Twin weapon barrels.
		mrbtAddCylinderAxis(uJoint, mrbtVec3{side*0.54 - 0.042, 1.44, 0.42}, mrbtVec3{side*0.54 - 0.042, 1.44, 0.74}, 0.028, 0.024, 12)
		mrbtAddCylinderAxis(uJoint, mrbtVec3{side*0.54 + 0.042, 1.44, 0.42}, mrbtVec3{side*0.54 + 0.042, 1.44, 0.74}, 0.028, 0.024, 12)
		// Targeting laser optic on weapon pod.
		mrbtAddCylinderAxis(uGlow, mrbtVec3{side * 0.54, 1.36, 0.42}, mrbtVec3{side * 0.54, 1.36, 0.47}, 0.022, 0.020, 10)
	}

	if torsoYaw != 0 {
		uBody.RotateY(0, 0, torsoYaw)
		uJoint.RotateY(0, 0, torsoYaw)
		uGlow.RotateY(0, 0, torsoYaw)
	}
	body.InternalAppendBuilder(uBody)
	joint.InternalAppendBuilder(uJoint)
	glow.InternalAppendBuilder(uGlow)
}

// ---------------------------------------------------------------------------
// Style 3: rover — Planetary exploration / bomb-disposal 6-wheeled utility rover
// ---------------------------------------------------------------------------

func mrbtBuildRover(body, joint, glow *mrbtBuilder, rng *mrbtRNG) {
	mastYaw := rng.RangeF(-0.14, 0.14)
	armReach := rng.RangeF(-0.04, 0.05)

	// 6 rugged wheels (3 per side) grounded at Y = 0.
	wheelR := 0.135
	wheelW := 0.105
	wheelZ := []float64{0.34, 0.0, -0.34}
	for _, side := range []float64{-1, 1} {
		wx := side * 0.34
		for _, wz := range wheelZ {
			mrbtAddWheel(joint, wx, wheelR, wz, wheelR, wheelW, true)
			// Metallic wheel hubcap on outer side.
			mrbtAddWheel(body, wx+side*(wheelW*0.44), wheelR, wz, wheelR*0.48, 0.025, true)
			// Axle stub into bogie.
			mrbtAddCylinderAxis(joint, mrbtVec3{wx - side*0.04, wheelR, wz}, mrbtVec3{side * 0.25, wheelR + 0.03, wz}, 0.022, 0.022, 10)
		}
		// Rocker-bogie suspension struts.
		pivot := mrbtVec3{side * 0.24, 0.31, 0.04}
		frontHub := mrbtVec3{side * 0.25, wheelR + 0.03, wheelZ[0]}
		midHub := mrbtVec3{side * 0.25, wheelR + 0.03, wheelZ[1]}
		rearHub := mrbtVec3{side * 0.25, wheelR + 0.03, wheelZ[2]}
		bogieMid := mrbtVec3{side * 0.25, 0.24, -0.17}

		mrbtAddCylinderAxis(joint, pivot, frontHub, 0.024, 0.020, 10)
		mrbtAddCylinderAxis(joint, pivot, bogieMid, 0.024, 0.022, 10)
		mrbtAddCylinderAxis(joint, bogieMid, midHub, 0.020, 0.018, 10)
		mrbtAddCylinderAxis(joint, bogieMid, rearHub, 0.020, 0.018, 10)
		mrbtAddSphere(joint, pivot.x, pivot.y, pivot.z, 0.035, 0.035, 0.035, 10, 8)
		mrbtAddCylinderAxis(joint, pivot, mrbtVec3{side * 0.18, 0.31, 0.04}, 0.028, 0.028, 10)
	}

	// Main warm-electronics chassis deck.
	mrbtAddBeveledBox(body, 0, 0.34, -0.02, 0.44, 0.18, 0.72, 0.028)
	// Front bumper & glowing headlight / lidar bar facing +Z.
	mrbtAddBeveledBox(joint, 0, 0.30, 0.36, 0.42, 0.07, 0.06, 0.012)
	mrbtAddBox(glow, -0.12, 0.30, 0.392, 0.065, 0.026, 0.014)
	mrbtAddBox(glow, 0.12, 0.30, 0.392, 0.065, 0.026, 0.014)

	// Solar-backed wing panels flanking the rear deck.
	for _, side := range []float64{-1, 1} {
		panel := &mrbtBuilder{}
		mrbtAddBeveledBox(panel, 0, 0, 0, 0.24, 0.024, 0.44, 0.006)
		panel.RotateZ(0, 0, -side*0.18)
		panel.Translate(side*0.30, 0.44, -0.10)
		joint.InternalAppendBuilder(panel)

		// Bright solar frame trim underneath.
		trim := &mrbtBuilder{}
		mrbtAddBox(trim, 0, -0.016, 0, 0.20, 0.012, 0.38)
		trim.RotateZ(0, 0, -side*0.18)
		trim.Translate(side*0.30, 0.44, -0.10)
		body.InternalAppendBuilder(trim)
	}

	// Rear RTG radiator housing & high-gain dish antenna.
	mrbtAddCylinderAxis(joint, mrbtVec3{0, 0.38, -0.34}, mrbtVec3{0, 0.50, -0.48}, 0.065, 0.055, 14)
	mrbtAddCylinderAxis(joint, mrbtVec3{-0.12, 0.42, -0.22}, mrbtVec3{-0.12, 0.58, -0.24}, 0.018, 0.016, 10)
	dish := &mrbtBuilder{}
	mrbtAddFrustumY(dish, 0, 0, 0.045, 0, 0.025, 0.025, 0.11, 0.11, 18)
	dish.RotateX(0, 0, 0.55)
	dish.Translate(-0.12, 0.59, -0.24)
	body.InternalAppendBuilder(dish)

	// Articulated camera mast with glowing stereo eyes.
	mastBase := mrbtVec3{0.08, 0.42, 0.18}
	mastTop := mrbtVec3{0.08, 0.78, 0.20}
	mrbtAddCylinderAxis(joint, mastBase, mastTop, 0.032, 0.026, 12)
	mrbtAddSphere(joint, mastTop.x, mastTop.y, mastTop.z, 0.036, 0.036, 0.036, 10, 8)

	camBody := &mrbtBuilder{}
	camJoint := &mrbtBuilder{}
	camGlow := &mrbtBuilder{}
	mrbtAddBeveledBox(camBody, 0, 0.055, 0.02, 0.24, 0.11, 0.13, 0.018)
	// Stereo optical barrels + glowing cyan lenses facing +Z.
	for _, ex := range []float64{-0.062, 0.062} {
		mrbtAddCylinderAxis(camJoint, mrbtVec3{ex, 0.058, 0.07}, mrbtVec3{ex, 0.058, 0.105}, 0.032, 0.030, 14)
		mrbtAddCylinderAxis(camGlow, mrbtVec3{ex, 0.058, 0.100}, mrbtVec3{ex, 0.058, 0.112}, 0.022, 0.020, 14)
	}
	// Central laser spectrometer eye.
	mrbtAddCylinderAxis(camGlow, mrbtVec3{0, 0.042, 0.082}, mrbtVec3{0, 0.042, 0.098}, 0.014, 0.012, 10)
	if mastYaw != 0 {
		camBody.RotateY(0, 0, mastYaw)
		camJoint.RotateY(0, 0, mastYaw)
		camGlow.RotateY(0, 0, mastYaw)
	}
	camBody.Translate(mastTop.x, mastTop.y, mastTop.z)
	camJoint.Translate(mastTop.x, mastTop.y, mastTop.z)
	camGlow.Translate(mastTop.x, mastTop.y, mastTop.z)
	body.InternalAppendBuilder(camBody)
	joint.InternalAppendBuilder(camJoint)
	glow.InternalAppendBuilder(camGlow)

	// Robotic gripper arm extending forward (+Z) from front-left deck.
	a0 := mrbtVec3{-0.12, 0.41, 0.30}
	a1 := mrbtVec3{-0.14, 0.56, 0.44 + armReach}
	a2 := mrbtVec3{-0.10, 0.42, 0.62 + armReach}
	a3 := mrbtVec3{-0.08, 0.36, 0.72 + armReach}
	mrbtAddSphere(joint, a0.x, a0.y, a0.z, 0.042, 0.042, 0.042, 10, 8)
	mrbtAddCylinderAxis(body, a0, a1, 0.028, 0.024, 10)
	mrbtAddSphere(joint, a1.x, a1.y, a1.z, 0.034, 0.034, 0.034, 10, 8)
	mrbtAddCylinderAxis(body, a1, a2, 0.024, 0.020, 10)
	mrbtAddSphere(joint, a2.x, a2.y, a2.z, 0.030, 0.030, 0.030, 10, 8)
	mrbtAddCylinderAxis(joint, a2, a3, 0.018, 0.016, 10)
	// Twin gripper jaws.
	for _, jOff := range []float64{-0.026, 0.026} {
		mrbtAddCylinderAxis(joint, mrbtVec3{a3.x + jOff, a3.y, a3.z}, mrbtVec3{a3.x + jOff*0.65, a3.y - 0.01, a3.z + 0.085}, 0.010, 0.007, 8)
	}
}

// ---------------------------------------------------------------------------
// Style 4: retro — Classic 1950s boxy tin-plate toy/arcade robot
// ---------------------------------------------------------------------------

func mrbtBuildRetro(body, joint, glow *mrbtBuilder, rng *mrbtRNG) {
	headYaw := rng.RangeF(-0.09, 0.09)
	armLift := rng.RangeF(-0.06, 0.10)

	// Chunky boxy tin-plate boots & corrugated cylindrical legs grounded at Y = 0.
	for _, side := range []float64{-1, 1} {
		lx := side * 0.145
		// Dark rubber sole + boxy tin boot.
		mrbtAddBox(joint, lx, 0.018, 0.03, 0.145, 0.036, 0.25)
		mrbtAddBeveledBox(body, lx, 0.075, 0.03, 0.14, 0.09, 0.24, 0.016)
		// Corrugated leg rings (6 ribbed rings).
		mrbtAddCylinderAxis(joint, mrbtVec3{lx, 0.11, 0}, mrbtVec3{lx, 0.45, 0}, 0.044, 0.044, 14)
		for r := 0; r < 6; r++ {
			ry := 0.15 + float64(r)*0.05
			mrbtAddFrustumY(joint, lx, ry-0.014, ry+0.014, 0, 0.060, 0.060, 0.060, 0.060, 16)
		}
		// Upper thigh cuff.
		mrbtAddFrustumY(body, lx, 0.41, 0.46, 0, 0.066, 0.066, 0.066, 0.066, 16)
	}

	// Pelvis box & corrugated waist.
	mrbtAddBeveledBox(body, 0, 0.49, 0, 0.38, 0.09, 0.22, 0.015)
	mrbtAddFrustumY(joint, 0, 0.53, 0.59, 0, 0.13, 0.10, 0.14, 0.11, 16)

	// Classic 1950s boxy tin-plate chest.
	mrbtAddBeveledBox(body, 0, 0.77, 0, 0.44, 0.36, 0.26, 0.025)
	// Recessed chest gauge panel facing +Z.
	mrbtAddBeveledBox(joint, 0, 0.78, 0.125, 0.30, 0.22, 0.035, 0.01)
	// Glowing oscilloscope screen + twin gauge dials.
	mrbtAddBox(glow, 0, 0.82, 0.144, 0.19, 0.075, 0.012)
	mrbtAddCylinderAxis(glow, mrbtVec3{-0.075, 0.72, 0.138}, mrbtVec3{-0.075, 0.72, 0.152}, 0.028, 0.025, 14)
	mrbtAddCylinderAxis(glow, mrbtVec3{0.075, 0.72, 0.138}, mrbtVec3{0.075, 0.72, 0.152}, 0.028, 0.025, 14)
	// Center toggle knob.
	mrbtAddCylinderAxis(joint, mrbtVec3{0, 0.72, 0.138}, mrbtVec3{0, 0.72, 0.162}, 0.016, 0.014, 10)

	// Retro wind-up key on the back.
	mrbtAddCylinderAxis(joint, mrbtVec3{0, 0.77, -0.13}, mrbtVec3{0, 0.77, -0.22}, 0.018, 0.018, 10)
	mrbtAddBox(body, 0, 0.82, -0.225, 0.024, 0.08, 0.045)
	mrbtAddBox(body, 0, 0.72, -0.225, 0.024, 0.08, 0.045)

	// Corrugated neck.
	mrbtAddFrustumY(joint, 0, 0.94, 1.01, 0, 0.075, 0.075, 0.072, 0.072, 16)

	// Boxy retro head in local buffers for subtle yaw.
	hBody := &mrbtBuilder{}
	hJoint := &mrbtBuilder{}
	hGlow := &mrbtBuilder{}

	mrbtAddBeveledBox(hBody, 0, 1.11, 0, 0.28, 0.21, 0.23, 0.022)
	// Glowing eye bulbs in metal bezels facing +Z.
	for _, ex := range []float64{-0.065, 0.065} {
		mrbtAddCylinderAxis(hJoint, mrbtVec3{ex, 1.135, 0.105}, mrbtVec3{ex, 1.135, 0.130}, 0.036, 0.034, 14)
		mrbtAddSphere(hGlow, ex, 1.135, 0.136, 0.026, 0.026, 0.022, 12, 8)
	}
	// Classic slotted grille mouth.
	mrbtAddBox(hJoint, 0, 1.055, 0.118, 0.15, 0.040, 0.018)
	// Conical antennae ears on both sides.
	for _, side := range []float64{-1, 1} {
		mrbtAddCylinderAxis(hJoint, mrbtVec3{side * 0.135, 1.11, 0}, mrbtVec3{side * 0.195, 1.11, 0}, 0.042, 0.016, 14)
		mrbtAddSphere(hBody, side*0.20, 1.11, 0, 0.022, 0.022, 0.022, 10, 8)
	}
	// Top spire antenna with glowing finial bulb.
	mrbtAddFrustumY(hJoint, 0, 1.21, 1.31, 0, 0.026, 0.026, 0.008, 0.008, 12)
	mrbtAddSphere(hGlow, 0, 1.325, 0, 0.022, 0.022, 0.022, 10, 8)

	if headYaw != 0 {
		hBody.RotateY(0, 0, headYaw)
		hJoint.RotateY(0, 0, headYaw)
		hGlow.RotateY(0, 0, headYaw)
	}
	body.InternalAppendBuilder(hBody)
	joint.InternalAppendBuilder(hJoint)
	glow.InternalAppendBuilder(hGlow)

	// Corrugated cylindrical arms + C-shaped pincer claws.
	for _, side := range []float64{-1, 1} {
		sh := mrbtVec3{side * 0.25, 0.87, 0}
		el := mrbtVec3{side * 0.30, 0.68, 0.04}
		wr := mrbtVec3{side * 0.29, 0.56 + armLift*0.4, 0.18 + armLift*0.2}

		mrbtAddSphere(body, sh.x, sh.y, sh.z, 0.062, 0.062, 0.062, 12, 8)
		mrbtAddCylinderAxis(joint, sh, el, 0.036, 0.034, 12)
		mrbtAddSphere(joint, el.x, el.y, el.z, 0.044, 0.044, 0.044, 10, 8)
		mrbtAddCylinderAxis(joint, el, wr, 0.034, 0.032, 12)
		// Corrugated sleeve rings along upper and lower arms.
		for k := 1; k <= 3; k++ {
			t := float64(k) / 4.0
			p := mrbtLerpVec3(sh, el, t)
			mrbtAddSphere(joint, p.x, p.y, p.z, 0.046, 0.026, 0.046, 12, 6)
			q := mrbtLerpVec3(el, wr, t)
			mrbtAddSphere(joint, q.x, q.y, q.z, 0.044, 0.024, 0.044, 12, 6)
		}
		// Classic pincer claw cuff + twin curved jaws.
		mrbtAddSphere(body, wr.x, wr.y, wr.z, 0.042, 0.042, 0.042, 10, 8)
		for _, jOff := range []float64{-0.032, 0.032} {
			jMid := mrbtVec3{wr.x + jOff*1.2, wr.y, wr.z + 0.055}
			jTip := mrbtVec3{wr.x + jOff*0.55, wr.y, wr.z + 0.105}
			mrbtAddCylinderAxis(body, mrbtVec3{wr.x + jOff*0.7, wr.y, wr.z + 0.01}, jMid, 0.014, 0.012, 8)
			mrbtAddCylinderAxis(body, jMid, jTip, 0.012, 0.008, 8)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 5: automaton — Steampunk brass-and-copper clockwork humanoid guardian
// ---------------------------------------------------------------------------

func mrbtBuildAutomaton(body, joint, glow *mrbtBuilder, rng *mrbtRNG) {
	headYaw := rng.RangeF(-0.08, 0.08)
	gearSpin := rng.RangeF(0, math.Pi/3)

	// Riveted brass greaves, iron joints, and heavy sabaton boots grounded at Y = 0.
	for _, side := range []float64{-1, 1} {
		lx := side * 0.17
		// Iron sole + brass sabaton foot.
		mrbtAddBox(joint, lx, 0.022, 0.04, 0.15, 0.044, 0.28)
		mrbtAddBeveledBox(body, lx, 0.078, 0.045, 0.14, 0.088, 0.26, 0.02)
		mrbtAddSphere(joint, lx, 0.13, 0, 0.055, 0.055, 0.055, 12, 8)

		// Brass lower greave with knee cap.
		mrbtAddFrustumY(body, lx, 0.14, 0.48, 0, 0.068, 0.072, 0.082, 0.086, 16)
		mrbtAddSphere(joint, lx, 0.50, 0, 0.072, 0.072, 0.072, 12, 8)
		mrbtAddBeveledBox(body, lx, 0.50, 0.068, 0.10, 0.10, 0.045, 0.015)

		// Brass cuisse (thigh) + iron hip drum.
		mrbtAddFrustumY(body, lx, 0.53, 0.86, 0, 0.080, 0.082, 0.095, 0.096, 16)
		mrbtAddSphere(joint, lx, 0.88, 0, 0.078, 0.078, 0.078, 12, 8)
	}

	// Riveted waist belt & iron spine column.
	mrbtAddBeveledBox(body, 0, 0.91, 0, 0.44, 0.13, 0.28, 0.025)
	mrbtAddFrustumY(joint, 0, 0.96, 1.08, 0, 0.15, 0.13, 0.17, 0.15, 18)

	// Broad-shouldered steampunk brass cuirass.
	mrbtAddFrustumY(body, 0, 1.06, 1.48, 0, 0.22, 0.17, 0.29, 0.21, 20)
	mrbtAddBeveledBox(body, 0, 1.30, 0.06, 0.46, 0.34, 0.28, 0.045)

	// Rivet studs along chest trim.
	for _, rx := range []float64{-0.18, -0.10, 0.10, 0.18} {
		mrbtAddSphere(joint, rx, 1.42, 0.205, 0.015, 0.015, 0.015, 8, 6)
		mrbtAddSphere(joint, rx, 1.16, 0.200, 0.015, 0.015, 0.015, 8, 6)
	}

	// Recessed glowing furnace core + exposed interlocking clockwork chest gears.
	mrbtAddCylinderAxis(joint, mrbtVec3{0, 1.29, 0.18}, mrbtVec3{0, 1.29, 0.215}, 0.095, 0.092, 18)
	mrbtAddCylinderAxis(glow, mrbtVec3{0, 1.29, 0.205}, mrbtVec3{0, 1.29, 0.225}, 0.068, 0.064, 18)
	mrbtAddGear(joint, -0.075, 1.33, 0.228, 2, 0.052, 0.036, 0.016, 10, gearSpin)
	mrbtAddGear(body, 0.068, 1.24, 0.228, 2, 0.046, 0.030, 0.016, 8, -gearSpin)

	// Exposed back clockwork gears + twin vertical steam boiler pipes.
	mrbtAddBeveledBox(body, 0, 1.28, -0.22, 0.34, 0.32, 0.14, 0.025)
	mrbtAddGear(joint, -0.06, 1.33, -0.305, 2, 0.088, 0.066, 0.022, 12, gearSpin)
	mrbtAddGear(body, 0.075, 1.22, -0.305, 2, 0.068, 0.048, 0.022, 10, -gearSpin)
	for _, side := range []float64{-1, 1} {
		mrbtAddCylinderAxis(joint, mrbtVec3{side * 0.12, 1.42, -0.22}, mrbtVec3{side * 0.14, 1.66, -0.25}, 0.032, 0.028, 12)
		mrbtAddFrustumY(body, side*0.14, 1.65, 1.70, -0.25, 0.038, 0.038, 0.034, 0.034, 12)
	}

	// Bolted neck collar.
	mrbtAddFrustumY(joint, 0, 1.47, 1.54, 0, 0.135, 0.135, 0.120, 0.120, 18)

	// Domed diving-helm head in local buffers for subtle yaw.
	hBody := &mrbtBuilder{}
	hJoint := &mrbtBuilder{}
	hGlow := &mrbtBuilder{}

	mrbtAddFrustumY(hBody, 0, 1.52, 1.64, 0, 0.135, 0.135, 0.145, 0.145, 22)
	mrbtAddDome(hBody, 0, 1.64, 0, 0.145, 0.155, 0.145, 22, 12)
	// Top brass pressure crest.
	mrbtAddBeveledBox(hBody, 0, 1.78, 0, 0.04, 0.06, 0.16, 0.01)
	// Circular porthole viewport facing +Z with glowing furnace-amber glass and iron crossbars.
	mrbtAddCylinderAxis(hJoint, mrbtVec3{0, 1.63, 0.115}, mrbtVec3{0, 1.63, 0.160}, 0.078, 0.074, 18)
	mrbtAddCylinderAxis(hGlow, mrbtVec3{0, 1.63, 0.145}, mrbtVec3{0, 1.63, 0.165}, 0.058, 0.056, 18)
	mrbtAddBox(hJoint, 0, 1.63, 0.168, 0.125, 0.014, 0.014)
	mrbtAddBox(hJoint, 0, 1.63, 0.168, 0.014, 0.125, 0.014)
	// Side valve-wheel ears.
	for _, side := range []float64{-1, 1} {
		mrbtAddCylinderAxis(hJoint, mrbtVec3{side * 0.13, 1.63, 0}, mrbtVec3{side * 0.175, 1.63, 0}, 0.038, 0.034, 14)
		mrbtAddGear(hJoint, side*0.18, 1.63, 0, 0, 0.044, 0.030, 0.014, 8, gearSpin)
	}

	if headYaw != 0 {
		hBody.RotateY(0, 0, headYaw)
		hJoint.RotateY(0, 0, headYaw)
		hGlow.RotateY(0, 0, headYaw)
	}
	body.InternalAppendBuilder(hBody)
	joint.InternalAppendBuilder(hJoint)
	glow.InternalAppendBuilder(hGlow)

	// Layered brass pauldrons, iron linkages, and brass gauntlets.
	for _, side := range []float64{-1, 1} {
		sh := mrbtVec3{side * 0.34, 1.40, 0}
		el := mrbtVec3{side * 0.38, 1.12, 0.02}
		wr := mrbtVec3{side * 0.36, 0.88, 0.12}

		// Rounded brass pauldron dome.
		mrbtAddSphere(body, sh.x, sh.y+0.03, sh.z, 0.11, 0.095, 0.11, 14, 10)
		mrbtAddSphere(joint, sh.x, sh.y-0.02, sh.z, 0.068, 0.068, 0.068, 12, 8)
		// Iron upper arm linkage + brass arm band.
		mrbtAddCylinderAxis(joint, sh, el, 0.050, 0.046, 12)
		midArm := mrbtLerpVec3(sh, el, 0.5)
		mrbtAddSphere(body, midArm.x, midArm.y, midArm.z, 0.066, 0.045, 0.066, 12, 8)
		// Elbow gear joint.
		mrbtAddSphere(joint, el.x, el.y, el.z, 0.062, 0.062, 0.062, 12, 8)
		// Brass vambrace gauntlet.
		mrbtAddCylinderAxis(body, el, wr, 0.064, 0.056, 14)
		// Articulated mechanical fist.
		mrbtAddBeveledBox(joint, wr.x, wr.y-0.045, wr.z+0.02, 0.082, 0.10, 0.095, 0.015)
	}
}

// ---------------------------------------------------------------------------
// Deterministic RNG (SplitMix64)
// ---------------------------------------------------------------------------

type mrbtRNG struct {
	state uint64
}

func mrbtNewRNG(seed int64) *mrbtRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mrbtRNG{state: s}
}

func (r *mrbtRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrbtRNG) Float64() float64 {
	return float64(r.NextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mrbtRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Float64()*(hi-lo)
}

// ---------------------------------------------------------------------------
// Mesh builder & watertight hard-surface primitives
// ---------------------------------------------------------------------------

type mrbtVec3 struct {
	x, y, z float64
}

func mrbtLerpVec3(a, b mrbtVec3, t float64) mrbtVec3 {
	return mrbtVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

func mrbtSub(a, b mrbtVec3) mrbtVec3 {
	return mrbtVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mrbtAdd(a, b mrbtVec3) mrbtVec3 {
	return mrbtVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mrbtScale(v mrbtVec3, s float64) mrbtVec3 {
	return mrbtVec3{v.x * s, v.y * s, v.z * s}
}

func mrbtCross(a, b mrbtVec3) mrbtVec3 {
	return mrbtVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mrbtNorm(v mrbtVec3) mrbtVec3 {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l < 1e-12 {
		return mrbtVec3{0, 1, 0}
	}
	return mrbtVec3{v.x / l, v.y / l, v.z / l}
}

type mrbtBuilder struct {
	pos []mrbtVec3
	idx []uint32
}

func (b *mrbtBuilder) AddVert(x, y, z float64) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, mrbtVec3{x, y, z})
	return id
}

func (b *mrbtBuilder) AddTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mrbtBuilder) AddQuad(a, c, d, e uint32) {
	b.idx = append(b.idx, a, c, d, a, d, e)
}

func (b *mrbtBuilder) InternalAppendBuilder(other *mrbtBuilder) {
	if other == nil || len(other.pos) == 0 {
		return
	}
	base := uint32(len(b.pos))
	b.pos = append(b.pos, other.pos...)
	for _, id := range other.idx {
		b.idx = append(b.idx, base+id)
	}
}

func (b *mrbtBuilder) Translate(dx, dy, dz float64) {
	for i := range b.pos {
		b.pos[i].x += dx
		b.pos[i].y += dy
		b.pos[i].z += dz
	}
}

func (b *mrbtBuilder) ScaleUniform(s float64) {
	for i := range b.pos {
		b.pos[i].x *= s
		b.pos[i].y *= s
		b.pos[i].z *= s
	}
}

func (b *mrbtBuilder) RotateX(cy, cz, rad float64) {
	cs, sn := math.Cos(rad), math.Sin(rad)
	for i := range b.pos {
		dy := b.pos[i].y - cy
		dz := b.pos[i].z - cz
		b.pos[i].y = cy + dy*cs - dz*sn
		b.pos[i].z = cz + dy*sn + dz*cs
	}
}

func (b *mrbtBuilder) RotateY(cx, cz, rad float64) {
	cs, sn := math.Cos(rad), math.Sin(rad)
	for i := range b.pos {
		dx := b.pos[i].x - cx
		dz := b.pos[i].z - cz
		b.pos[i].x = cx + dx*cs + dz*sn
		b.pos[i].z = cz - dx*sn + dz*cs
	}
}

func (b *mrbtBuilder) RotateZ(cx, cy, rad float64) {
	cs, sn := math.Cos(rad), math.Sin(rad)
	for i := range b.pos {
		dx := b.pos[i].x - cx
		dy := b.pos[i].y - cy
		b.pos[i].x = cx + dx*cs - dy*sn
		b.pos[i].y = cy + dx*sn + dy*cs
	}
}

func mrbtCombinedYRange(builders ...*mrbtBuilder) (minY, maxY float64) {
	minY = math.Inf(1)
	maxY = math.Inf(-1)
	for _, b := range builders {
		if b == nil {
			continue
		}
		for _, p := range b.pos {
			if p.y < minY {
				minY = p.y
			}
			if p.y > maxY {
				maxY = p.y
			}
		}
	}
	return minY, maxY
}

// toRender3DMesh emits flat-shaded hard-surface triangles with guaranteed unit outward normals and box-projected UVs.
func (b *mrbtBuilder) ToRender3DMesh() render3d.Mesh {
	triCount := len(b.idx) / 3
	positions := make([]math3d.Vec3, 0, triCount*3)
	normals := make([]math3d.Vec3, 0, triCount*3)
	uvs := make([]math3d.Vec2, 0, triCount*3)
	indices := make([]uint32, 0, triCount*3)

	for i := 0; i < len(b.idx); i += 3 {
		p0 := b.pos[b.idx[i]]
		p1 := b.pos[b.idx[i+1]]
		p2 := b.pos[b.idx[i+2]]

		e1 := mrbtSub(p1, p0)
		e2 := mrbtSub(p2, p0)
		n := mrbtCross(e1, e2)
		nl := math.Sqrt(n.x*n.x + n.y*n.y + n.z*n.z)
		if nl < 1e-12 {
			continue
		}
		nx, ny, nz := n.x/nl, n.y/nl, n.z/nl
		nv := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}

		ax, ay, az := math.Abs(nx), math.Abs(ny), math.Abs(nz)
		base := uint32(len(positions))
		for _, p := range [3]mrbtVec3{p0, p1, p2} {
			positions = append(positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
			normals = append(normals, nv)
			var u, v float64
			if ay >= ax && ay >= az {
				u, v = p.x, p.z
			} else if ax >= az {
				u, v = p.z, p.y
			} else {
				u, v = p.x, p.y
			}
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
		indices = append(indices, base, base+1, base+2)
	}

	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	})
}

// mrbtAddBox adds an axis-aligned watertight box centered at (cx, cy, cz) with size (sx, sy, sz).
func mrbtAddBox(b *mrbtBuilder, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	v0 := b.AddVert(x0, y0, z0)
	v1 := b.AddVert(x1, y0, z0)
	v2 := b.AddVert(x1, y1, z0)
	v3 := b.AddVert(x0, y1, z0)
	v4 := b.AddVert(x0, y0, z1)
	v5 := b.AddVert(x1, y0, z1)
	v6 := b.AddVert(x1, y1, z1)
	v7 := b.AddVert(x0, y1, z1)

	// Outward CCW faces.
	b.AddQuad(v4, v5, v6, v7) // +Z
	b.AddQuad(v1, v0, v3, v2) // -Z
	b.AddQuad(v5, v1, v2, v6) // +X
	b.AddQuad(v0, v4, v7, v3) // -X
	b.AddQuad(v7, v6, v2, v3) // +Y
	b.AddQuad(v0, v1, v5, v4) // -Y
}

// mrbtAddBeveledBox adds a chamfered hard-surface box centered at (cx, cy, cz).
func mrbtAddBeveledBox(b *mrbtBuilder, cx, cy, cz, sx, sy, sz, bevel float64) {
	maxB := math.Min(sx, math.Min(sy, sz)) * 0.35
	if bevel <= 1e-6 || maxB <= 1e-6 {
		mrbtAddBox(b, cx, cy, cz, sx, sy, sz)
		return
	}
	if bevel > maxB {
		bevel = maxB
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ix, iy, iz := hx-bevel, hy-bevel, hz-bevel

	// 4 octagonal cross-section rings along Y: bottom cap, lower body, upper body, top cap.
	ys := [4]float64{cy - hy, cy - iy, cy + iy, cy + hy}
	type ringSpec struct {
		ox, oz float64
		rx, rz float64
	}
	// Outer ring is octagonal in XZ with corner chamfers.
	rings := make([][8]uint32, 4)
	for ri, y := range ys {
		var ox, oz, cxIn, czIn float64
		if ri == 0 || ri == 3 {
			ox, oz = ix, iz
			cxIn, czIn = math.Max(1e-5, ix-bevel*0.55), math.Max(1e-5, iz-bevel*0.55)
		} else {
			ox, oz = hx, hz
			cxIn, czIn = ix, iz
		}
		// 8 points in CCW order when viewed from +Y (so +X -> -Z -> -X -> +Z? Wait: right-handed +Y up:
		// from +Y looking down, +Z is down, +X is right; CCW is (+X, +Z) -> (+X, -Z) -> (-X, -Z) -> (-X, +Z)).
		pts := [8][2]float64{
			{cx + cxIn, cz + oz},
			{cx + ox, cz + czIn},
			{cx + ox, cz - czIn},
			{cx + cxIn, cz - oz},
			{cx - cxIn, cz - oz},
			{cx - ox, cz - czIn},
			{cx - ox, cz + czIn},
			{cx - cxIn, cz + oz},
		}
		for k := 0; k < 8; k++ {
			rings[ri][k] = b.AddVert(pts[k][0], y, pts[k][1])
		}
	}

	// Stitch side strips (outward CCW).
	for ri := 0; ri < 3; ri++ {
		for k := 0; k < 8; k++ {
			kn := (k + 1) % 8
			b.AddQuad(rings[ri][k], rings[ri][kn], rings[ri+1][kn], rings[ri+1][k])
		}
	}
	// Top cap (+Y outward CCW).
	topC := b.AddVert(cx, ys[3], cz)
	for k := 0; k < 8; k++ {
		kn := (k + 1) % 8
		b.AddTri(topC, rings[3][k], rings[3][kn])
	}
	// Bottom cap (-Y outward CCW).
	botC := b.AddVert(cx, ys[0], cz)
	for k := 0; k < 8; k++ {
		kn := (k + 1) % 8
		b.AddTri(botC, rings[0][kn], rings[0][k])
	}
}

// mrbtAddFrustumY adds a closed elliptical frustum along Y from y0 to y1.
func mrbtAddFrustumY(b *mrbtBuilder, cx, y0, y1, cz, rx0, rz0, rx1, rz1 float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	bot := make([]uint32, segs)
	top := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		// Angle decreases so order is CCW when viewed from +Y: (x=cos, z=-sin) goes (+X,0) -> (0,-Z) -> (-X,0) -> (0,+Z).
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), -math.Sin(ang)
		bot[i] = b.AddVert(cx+ca*rx0, y0, cz+sa*rz0)
		top[i] = b.AddVert(cx+ca*rx1, y1, cz+sa*rz1)
	}
	for i := 0; i < segs; i++ {
		in := (i + 1) % segs
		b.AddQuad(bot[i], bot[in], top[in], top[i])
	}
	botC := b.AddVert(cx, y0, cz)
	topC := b.AddVert(cx, y1, cz)
	for i := 0; i < segs; i++ {
		in := (i + 1) % segs
		b.AddTri(botC, bot[in], bot[i])
		b.AddTri(topC, top[i], top[in])
	}
}

// mrbtAddCylinderAxis adds a closed tapered cylinder between arbitrary 3D points p0 and p1.
func mrbtAddCylinderAxis(b *mrbtBuilder, p0, p1 mrbtVec3, r0, r1 float64, segs int) {
	axis := mrbtSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	up := mrbtVec3{axis.x / length, axis.y / length, axis.z / length}
	ref := mrbtVec3{0, 1, 0}
	if math.Abs(up.y) > 0.9 {
		ref = mrbtVec3{1, 0, 0}
	}
	u := mrbtNorm(mrbtCross(ref, up))
	v := mrbtNorm(mrbtCross(up, u))

	ring0 := make([]uint32, segs)
	ring1 := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		// In right-handed (u, up, v) frame where u x up = -v, so u x v = -up? Wait:
		// ref x up = u, up x u = v -> u x v = up! So (u, v, up) is right-handed.
		// CCW looking down -up (from p1 toward p0) is cos*u + sin*v.
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mrbtAdd(mrbtScale(u, ca), mrbtScale(v, sa))
		q0 := mrbtAdd(p0, mrbtScale(dir, r0))
		q1 := mrbtAdd(p1, mrbtScale(dir, r1))
		ring0[i] = b.AddVert(q0.x, q0.y, q0.z)
		ring1[i] = b.AddVert(q1.x, q1.y, q1.z)
	}
	for i := 0; i < segs; i++ {
		in := (i + 1) % segs
		// Outward normal points along dir: (ring0[in]-ring0[i]) x (ring1[i]-ring0[i]) = (-sin*u+cos*v) x up = cos*u + sin*v = +dir.
		b.AddQuad(ring0[i], ring0[in], ring1[in], ring1[i])
	}
	c0 := b.AddVert(p0.x, p0.y, p0.z)
	c1 := b.AddVert(p1.x, p1.y, p1.z)
	for i := 0; i < segs; i++ {
		in := (i + 1) % segs
		b.AddTri(c0, ring0[in], ring0[i])
		b.AddTri(c1, ring1[i], ring1[in])
	}
}

// mrbtAddSphere adds a closed ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func mrbtAddSphere(b *mrbtBuilder, cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 8 {
		segs = 8
	}
	if rings < 4 {
		rings = 4
	}
	botPole := b.AddVert(cx, cy-ry, cz)
	topPole := b.AddVert(cx, cy+ry, cz)

	latRings := make([][]uint32, rings-1)
	for r := 1; r < rings; r++ {
		phi := -math.Pi/2 + float64(r)*math.Pi/float64(rings)
		cp, sp := math.Cos(phi), math.Sin(phi)
		ring := make([]uint32, segs)
		for s := 0; s < segs; s++ {
			ang := float64(s) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), -math.Sin(ang)
			ring[s] = b.AddVert(cx+cp*ca*rx, cy+sp*ry, cz+cp*sa*rz)
		}
		latRings[r-1] = ring
	}

	// Bottom cap.
	first := latRings[0]
	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		b.AddTri(botPole, first[sn], first[s])
	}
	// Middle bands.
	for r := 0; r < len(latRings)-1; r++ {
		r0, r1 := latRings[r], latRings[r+1]
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			b.AddQuad(r0[s], r0[sn], r1[sn], r1[s])
		}
	}
	// Top cap.
	last := latRings[len(latRings)-1]
	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		b.AddTri(topPole, last[s], last[sn])
	}
}

// mrbtAddDome adds a closed upper hemisphere dome sitting on baseY with radii (rx, ry, rz).
func mrbtAddDome(b *mrbtBuilder, cx, baseY, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 8 {
		segs = 8
	}
	if rings < 3 {
		rings = 3
	}
	topPole := b.AddVert(cx, baseY+ry, cz)
	botCenter := b.AddVert(cx, baseY, cz)

	latRings := make([][]uint32, rings)
	for r := 0; r < rings; r++ {
		phi := float64(r) * (math.Pi * 0.5) / float64(rings)
		cp, sp := math.Cos(phi), math.Sin(phi)
		ring := make([]uint32, segs)
		for s := 0; s < segs; s++ {
			ang := float64(s) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), -math.Sin(ang)
			ring[s] = b.AddVert(cx+cp*ca*rx, baseY+sp*ry, cz+cp*sa*rz)
		}
		latRings[r] = ring
	}

	// Flat bottom cap (-Y outward).
	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		b.AddTri(botCenter, latRings[0][sn], latRings[0][s])
	}
	// Dome bands.
	for r := 0; r < rings-1; r++ {
		r0, r1 := latRings[r], latRings[r+1]
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			b.AddQuad(r0[s], r0[sn], r1[sn], r1[s])
		}
	}
	// Top cap.
	last := latRings[rings-1]
	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		b.AddTri(topPole, last[s], last[sn])
	}
}

// mrbtAddWheel adds a cylinder wheel along the X axis (axisX=true) or Z axis (axisX=false).
func mrbtAddWheel(b *mrbtBuilder, cx, cy, cz, radius, width float64, axisX bool) {
	hw := width * 0.5
	if axisX {
		mrbtAddCylinderAxis(b, mrbtVec3{cx - hw, cy, cz}, mrbtVec3{cx + hw, cy, cz}, radius, radius, 18)
	} else {
		mrbtAddCylinderAxis(b, mrbtVec3{cx, cy, cz - hw}, mrbtVec3{cx, cy, cz + hw}, radius, radius, 18)
	}
}

// mrbtAddTreadPod adds a rounded caterpillar track pod grounded at baseY, oriented along Z.
func mrbtAddTreadPod(b *mrbtBuilder, cx, baseY, cz, width, height, length float64) {
	r := height * 0.5
	midLen := math.Max(0.02, length-height)
	cy := baseY + r
	mrbtAddBox(b, cx, cy, cz, width, height, midLen)
	mrbtAddWheel(b, cx, cy, cz+midLen*0.5, r, width, true)
	mrbtAddWheel(b, cx, cy, cz-midLen*0.5, r, width, true)
}

// mrbtAddGear adds a cogwheel centered at (cx, cy, cz) with normal along axis (0=X, 1=Y, 2=Z).
func mrbtAddGear(b *mrbtBuilder, cx, cy, cz float64, axis int, outerR, innerR, thickness float64, teeth int, phase float64) {
	if teeth < 6 {
		teeth = 6
	}
	g := &mrbtBuilder{}
	ht := thickness * 0.5
	// Build gear in local XY plane (extruded along Z from -ht to +ht).
	ptsCount := teeth * 4
	back := make([]uint32, ptsCount)
	front := make([]uint32, ptsCount)
	for i := 0; i < ptsCount; i++ {
		ang := phase + float64(i)*2.0*math.Pi/float64(ptsCount)
		rad := innerR
		if i%4 == 0 || i%4 == 1 {
			rad = outerR
		}
		x := math.Cos(ang) * rad
		y := math.Sin(ang) * rad
		back[i] = g.AddVert(x, y, -ht)
		front[i] = g.AddVert(x, y, ht)
	}
	// Side walls (CCW outward in XY -> +Z is front, so front ring is CCW from +Z).
	for i := 0; i < ptsCount; i++ {
		in := (i + 1) % ptsCount
		g.AddQuad(back[i], back[in], front[in], front[i])
	}
	cBack := g.AddVert(0, 0, -ht)
	cFront := g.AddVert(0, 0, ht)
	for i := 0; i < ptsCount; i++ {
		in := (i + 1) % ptsCount
		g.AddTri(cBack, back[in], back[i])
		g.AddTri(cFront, front[i], front[in])
	}

	switch axis {
	case 0: // align Z normal to +X
		g.RotateY(0, 0, math.Pi*0.5)
	case 1: // align Z normal to +Y
		g.RotateX(0, 0, -math.Pi*0.5)
	}
	g.Translate(cx, cy, cz)
	b.InternalAppendBuilder(g)
}

// ---------------------------------------------------------------------------
// Tangents, bounds & atomic file I/O
// ---------------------------------------------------------------------------

func mrbtRefreshTangents(m *render3d.Mesh) {
	if n := len(m.Positions); n > 0 && len(m.Normals) == n && len(m.UVs) == n && authorcore.GenerateGLTFAwareTangents(m) == nil {
		return
	}
	n := len(m.Positions)
	if n == 0 || len(m.Normals) != n || len(m.UVs) != n {
		return
	}
	tan1 := make([]math3d.Vec3, n)
	tan2 := make([]math3d.Vec3, n)
	for i := 0; i+2 < len(m.Indices); i += 3 {
		i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		w0, w1, w2 := m.UVs[i0], m.UVs[i1], m.UVs[i2]

		x1, y1, z1 := p1.X-p0.X, p1.Y-p0.Y, p1.Z-p0.Z
		x2, y2, z2 := p2.X-p0.X, p2.Y-p0.Y, p2.Z-p0.Z
		s1, t1 := w1.X-w0.X, w1.Y-w0.Y
		s2, t2 := w2.X-w0.X, w2.Y-w0.Y

		denom := s1*t2 - s2*t1
		if math.Abs(float64(denom)) < 1e-8 {
			continue
		}
		r := 1.0 / denom
		sdir := math3d.Vec3{X: (t2*x1 - t1*x2) * r, Y: (t2*y1 - t1*y2) * r, Z: (t2*z1 - t1*z2) * r}
		tdir := math3d.Vec3{X: (s1*x2 - s2*x1) * r, Y: (s1*y2 - s2*y1) * r, Z: (s1*z2 - s2*z1) * r}
		for _, idx := range [3]uint32{i0, i1, i2} {
			tan1[idx] = math3d.Vec3{X: tan1[idx].X + sdir.X, Y: tan1[idx].Y + sdir.Y, Z: tan1[idx].Z + sdir.Z}
			tan2[idx] = math3d.Vec3{X: tan2[idx].X + tdir.X, Y: tan2[idx].Y + tdir.Y, Z: tan2[idx].Z + tdir.Z}
		}
	}

	tangents := make([]math3d.Vec4, n)
	for i := 0; i < n; i++ {
		nv := m.Normals[i]
		t := tan1[i]
		dot := nv.X*t.X + nv.Y*t.Y + nv.Z*t.Z
		tx, ty, tz := t.X-nv.X*dot, t.Y-nv.Y*dot, t.Z-nv.Z*dot
		tl := math.Sqrt(float64(tx*tx + ty*ty + tz*tz))
		if tl < 1e-6 {
			// Fallback orthonormal tangent.
			if math.Abs(float64(nv.Y)) < 0.9 {
				tx, ty, tz = -nv.Z, 0, nv.X
			} else {
				tx, ty, tz = 1, 0, 0
			}
			tl = math.Sqrt(float64(tx*tx + ty*ty + tz*tz))
			if tl < 1e-6 {
				tx, ty, tz, tl = 1, 0, 0, 1
			}
		}
		tx /= float32(tl)
		ty /= float32(tl)
		tz /= float32(tl)
		cx := nv.Y*t.Z - nv.Z*t.Y
		cy := nv.Z*t.X - nv.X*t.Z
		cz := nv.X*t.Y - nv.Y*t.X
		w := float32(1.0)
		if cx*tan2[i].X+cy*tan2[i].Y+cz*tan2[i].Z < 0 {
			w = -1.0
		}
		tangents[i] = math3d.Vec4{X: tx, Y: ty, Z: tz, W: w}
	}
	m.Tangents = tangents
}

func mrbtAccumBounds(p [3]float64, bMin, bMax *[3]float64, has *bool) {
	if !*has {
		*bMin = p
		*bMax = p
		*has = true
		return
	}
	for k := 0; k < 3; k++ {
		if p[k] < bMin[k] {
			bMin[k] = p[k]
		}
		if p[k] > bMax[k] {
			bMax[k] = p[k]
		}
	}
}

func mrbtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshrobot-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
