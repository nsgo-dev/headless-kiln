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
	mrbtaDefaultStyle    = "welding"
	mrbtaDefaultMaterial = "auto"
	mrbtaDefaultPose     = 0.5
	mrbtaDefaultSeed     = int64(1)
	mrbtaRadialSegs      = 18
	mrbtaBoltSegs        = 6
	mrbtaHoseSegs        = 10
)

var MeshrobotarmCommand = &clikit.Command{
	Name:    "meshrobotarm",
	Summary: "Generate procedural 6-axis industrial robot arms (welding, cleanroom, cargo) with dress pack and end-effectors, each one mesh in the pose -pose and -yaw give it",
	Define:  mrbtaDefine,
}

type mrbtaOptions struct {
	style    string
	material string
	height   float64
	reach    float64
	yaw      float64
	pose     float64
	lit      bool
	seed     int64
}

type mrbtaReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	EndEffector string     `json:"endEffector"`
	Axes        int        `json:"axes"`
	Height      float64    `json:"height"`
	Reach       float64    `json:"reach"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Yaw         float64    `json:"yaw"`
	Pose        float64    `json:"pose"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mrbtaResult struct {
	clikit.Result
	mrbtaReport
}

func mrbtaDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		height   float64
		reach    float64
		yaw      float64
		pose     float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrbtaDefaultStyle, "robot arm `style`: welding, cleanroom, or cargo")
	fs.StringVar(&material, "material", mrbtaDefaultMaterial, "arm housing `material`: auto, orange, white, gunmetal, yellow, or titanium")
	fs.Float64Var(&height, "height", 0, "target overall `height` in meters (0 = style default)")
	fs.Float64Var(&reach, "reach", 0, "target nominal arm `reach` in meters (0 = style default)")
	fs.Float64Var(&yaw, "yaw", 0, "base turret `yaw` angle in degrees")
	fs.Float64Var(&pose, "pose", mrbtaDefaultPose, "shoulder/elbow articulation `pose` from 0 (retracted) to 1 (extended)")
	fs.BoolVar(&lit, "lit", false, "enable emissive status beacon LEDs and end-effector indicator lights")
	fs.Int64Var(&seed, "seed", mrbtaDefaultSeed, "deterministic PRNG `seed` for dress-pack and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh robotarm takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh robotarm needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "welding", "cleanroom", "cargo":
		default:
			return clikit.Usagef("-style must be welding, cleanroom, or cargo, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		switch material {
		case "auto", "orange", "white", "gunmetal", "yellow", "titanium":
		default:
			return clikit.Usagef("-material must be auto, orange, white, gunmetal, yellow, or titanium, got %q", material)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(reach) || math.IsInf(reach, 0) || reach < 0 {
			return clikit.Usagef("-reach must be finite and >= 0, got %v", reach)
		}
		if math.IsNaN(yaw) || math.IsInf(yaw, 0) {
			return clikit.Usagef("-yaw must be finite, got %v", yaw)
		}
		if math.IsNaN(pose) || math.IsInf(pose, 0) || pose < 0 || pose > 1 {
			return clikit.Usagef("-pose must be in [0, 1], got %v", pose)
		}

		opts := mrbtaOptions{
			style:    style,
			material: material,
			height:   height,
			reach:    reach,
			yaw:      yaw,
			pose:     pose,
			lit:      lit,
			seed:     seed,
		}

		rep, err := mrbtaWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrbtaResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshrobotarm"},
			mrbtaReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, endEffector=%s, yaw=%.1f, pose=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.EndEffector, rep.Yaw, rep.Pose, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Submesh & Local Coordinate Frame Helpers
// ---------------------------------------------------------------------------

type mrbtaSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mrbtaFrame struct {
	origin math3d.Vec3
	right  math3d.Vec3 // local +X
	up     math3d.Vec3 // local +Y
	fwd    math3d.Vec3 // local +Z
}

func mrbtaIdentityFrame() mrbtaFrame {
	return mrbtaFrame{
		origin: mrbtaV3(0, 0, 0),
		right:  mrbtaV3(1, 0, 0),
		up:     mrbtaV3(0, 1, 0),
		fwd:    mrbtaV3(0, 0, 1),
	}
}

func mrbtaYawFrame(origin math3d.Vec3, yawRad float64) mrbtaFrame {
	c, s := math.Cos(yawRad), math.Sin(yawRad)
	return mrbtaFrame{
		origin: origin,
		right:  mrbtaV3(c, 0, -s),
		up:     mrbtaV3(0, 1, 0),
		fwd:    mrbtaV3(s, 0, c),
	}
}

func (f mrbtaFrame) point(lx, ly, lz float64) math3d.Vec3 {
	return mrbtaAdd3(
		f.origin,
		mrbtaAdd3(
			mrbtaScale3(f.right, lx),
			mrbtaAdd3(mrbtaScale3(f.up, ly), mrbtaScale3(f.fwd, lz)),
		),
	)
}

func (f mrbtaFrame) dir(lx, ly, lz float64) math3d.Vec3 {
	return mrbtaNormalize3(mrbtaAdd3(
		mrbtaScale3(f.right, lx),
		mrbtaAdd3(mrbtaScale3(f.up, ly), mrbtaScale3(f.fwd, lz)),
	))
}

func (f mrbtaFrame) translate(lx, ly, lz float64) mrbtaFrame {
	return mrbtaFrame{
		origin: f.point(lx, ly, lz),
		right:  f.right,
		up:     f.up,
		fwd:    f.fwd,
	}
}

// pitchX rotates the frame around its local +X axis (positive angle pitches +Y toward +Z).
func (f mrbtaFrame) pitchX(rad float64) mrbtaFrame {
	c, s := math.Cos(rad), math.Sin(rad)
	newUp := mrbtaNormalize3(mrbtaAdd3(mrbtaScale3(f.up, c), mrbtaScale3(f.fwd, s)))
	newFwd := mrbtaNormalize3(mrbtaAdd3(mrbtaScale3(f.fwd, c), mrbtaScale3(f.up, -s)))
	return mrbtaFrame{
		origin: f.origin,
		right:  f.right,
		up:     newUp,
		fwd:    newFwd,
	}
}

// rollZ rotates the frame around its local +Z axis.
func (f mrbtaFrame) rollZ(rad float64) mrbtaFrame {
	c, s := math.Cos(rad), math.Sin(rad)
	newRight := mrbtaNormalize3(mrbtaAdd3(mrbtaScale3(f.right, c), mrbtaScale3(f.up, s)))
	newUp := mrbtaNormalize3(mrbtaAdd3(mrbtaScale3(f.up, c), mrbtaScale3(f.right, -s)))
	return mrbtaFrame{
		origin: f.origin,
		right:  newRight,
		up:     newUp,
		fwd:    f.fwd,
	}
}

// rollY rotates the frame around its local +Y axis.
func (f mrbtaFrame) rollY(rad float64) mrbtaFrame {
	c, s := math.Cos(rad), math.Sin(rad)
	newRight := mrbtaNormalize3(mrbtaAdd3(mrbtaScale3(f.right, c), mrbtaScale3(f.fwd, -s)))
	newFwd := mrbtaNormalize3(mrbtaAdd3(mrbtaScale3(f.right, s), mrbtaScale3(f.fwd, c)))
	return mrbtaFrame{
		origin: f.origin,
		right:  newRight,
		up:     f.up,
		fwd:    newFwd,
	}
}

func (s *mrbtaSubmesh) addVertex(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, mrbtaNormalize3(n))
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mrbtaSubmesh) addQuad(a, b, c, d math3d.Vec3) {
	n := mrbtaNormalize3(mrbtaCross3(mrbtaSub3(b, a), mrbtaSub3(c, a)))
	i0 := s.addVertex(a, n, math3d.Vec2{X: 0, Y: 0})
	i1 := s.addVertex(b, n, math3d.Vec2{X: 1, Y: 0})
	i2 := s.addVertex(c, n, math3d.Vec2{X: 1, Y: 1})
	i3 := s.addVertex(d, n, math3d.Vec2{X: 0, Y: 1})
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mrbtaSubmesh) addFrameBox(f mrbtaFrame, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	p000 := f.point(cx-hx, cy-hy, cz-hz)
	p100 := f.point(cx+hx, cy-hy, cz-hz)
	p110 := f.point(cx+hx, cy+hy, cz-hz)
	p010 := f.point(cx-hx, cy+hy, cz-hz)
	p001 := f.point(cx-hx, cy-hy, cz+hz)
	p101 := f.point(cx+hx, cy-hy, cz+hz)
	p111 := f.point(cx+hx, cy+hy, cz+hz)
	p011 := f.point(cx-hx, cy+hy, cz+hz)

	s.addQuad(p001, p101, p111, p011) // +Z
	s.addQuad(p100, p000, p010, p110) // -Z
	s.addQuad(p101, p100, p110, p111) // +X
	s.addQuad(p000, p001, p011, p010) // -X
	s.addQuad(p011, p111, p110, p010) // +Y
	s.addQuad(p000, p100, p101, p001) // -Y
}

// addTaperedBox adds a box along local Y from y0 to y1, tapering from (sx0, sz0) to (sx1, sz1).
func (s *mrbtaSubmesh) addTaperedBoxY(f mrbtaFrame, y0, y1, sx0, sz0, sx1, sz1 float64) {
	hx0, hz0 := sx0*0.5, sz0*0.5
	hx1, hz1 := sx1*0.5, sz1*0.5

	b00 := f.point(-hx0, y0, -hz0)
	b10 := f.point(hx0, y0, -hz0)
	b11 := f.point(hx0, y0, hz0)
	b01 := f.point(-hx0, y0, hz0)

	t00 := f.point(-hx1, y1, -hz1)
	t10 := f.point(hx1, y1, -hz1)
	t11 := f.point(hx1, y1, hz1)
	t01 := f.point(-hx1, y1, hz1)

	s.addQuad(b01, b11, t11, t01) // +Z
	s.addQuad(b10, b00, t00, t10) // -Z
	s.addQuad(b11, b10, t10, t11) // +X
	s.addQuad(b00, b01, t01, t00) // -X
	s.addQuad(t01, t11, t10, t00) // +Y
	s.addQuad(b00, b10, b11, b01) // -Y
}

// addTaperedBoxZ adds a box along local Z from z0 to z1, tapering from (sx0, sy0) to (sx1, sy1).
func (s *mrbtaSubmesh) addTaperedBoxZ(f mrbtaFrame, z0, z1, sx0, sy0, sx1, sy1 float64) {
	hx0, hy0 := sx0*0.5, sy0*0.5
	hx1, hy1 := sx1*0.5, sy1*0.5

	a00 := f.point(-hx0, -hy0, z0)
	a10 := f.point(hx0, -hy0, z0)
	a11 := f.point(hx0, hy0, z0)
	a01 := f.point(-hx0, hy0, z0)

	b00 := f.point(-hx1, -hy1, z1)
	b10 := f.point(hx1, -hy1, z1)
	b11 := f.point(hx1, hy1, z1)
	b01 := f.point(-hx1, hy1, z1)

	s.addQuad(b00, b10, b11, b01) // +Z
	s.addQuad(a10, a00, a01, a11) // -Z
	s.addQuad(b10, a10, a11, b11) // +X
	s.addQuad(a00, b00, b01, a01) // -X
	s.addQuad(b01, b11, a11, a01) // +Y
	s.addQuad(a00, a10, b10, b00) // -Y
}

// addFrustum adds a capped frustum (cylinder when r0==r1) from world point p0 to p1.
func (s *mrbtaSubmesh) addFrustum(p0, p1 math3d.Vec3, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	axis := mrbtaSub3(p1, p0)
	length := mrbtaLen3(axis)
	if length < 1e-7 {
		return
	}
	nAxis := mrbtaScale3(axis, 1.0/length)
	u, v := mrbtaBasisFromNormal(nAxis)

	ring0 := make([]math3d.Vec3, segs)
	ring1 := make([]math3d.Vec3, segs)
	radDirs := make([]math3d.Vec3, segs)
	slope := (r0 - r1) / length

	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mrbtaAdd3(mrbtaScale3(u, ca), mrbtaScale3(v, sa))
		radDirs[i] = mrbtaNormalize3(mrbtaAdd3(dir, mrbtaScale3(nAxis, slope)))
		ring0[i] = mrbtaAdd3(p0, mrbtaScale3(dir, r0))
		ring1[i] = mrbtaAdd3(p1, mrbtaScale3(dir, r1))
	}

	// Side surface.
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		i0 := s.addVertex(ring0[i], radDirs[i], math3d.Vec2{X: u0, Y: 0})
		i1 := s.addVertex(ring0[j], radDirs[j], math3d.Vec2{X: u1, Y: 0})
		i2 := s.addVertex(ring1[j], radDirs[j], math3d.Vec2{X: u1, Y: 1})
		i3 := s.addVertex(ring1[i], radDirs[i], math3d.Vec2{X: u0, Y: 1})
		s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
	}

	// Bottom cap at p0 (normal -nAxis).
	if r0 > 1e-6 {
		negN := mrbtaScale3(nAxis, -1)
		c0 := s.addVertex(p0, negN, math3d.Vec2{X: 0.5, Y: 0.5})
		cap0 := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			cap0[i] = s.addVertex(ring0[i], negN, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.indices = append(s.indices, c0, cap0[j], cap0[i])
		}
	}

	// Top cap at p1 (normal +nAxis).
	if r1 > 1e-6 {
		c1 := s.addVertex(p1, nAxis, math3d.Vec2{X: 0.5, Y: 0.5})
		cap1 := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			cap1[i] = s.addVertex(ring1[i], nAxis, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.indices = append(s.indices, c1, cap1[i], cap1[j])
		}
	}
}

func (s *mrbtaSubmesh) addCylinder(p0, p1 math3d.Vec3, r float64, segs int) {
	s.addFrustum(p0, p1, r, r, segs)
}

// addCorrugatedHose sweeps a corrugated bellows tube along a polyline of control points.
func (s *mrbtaSubmesh) addCorrugatedHose(pts []math3d.Vec3, baseR, amp float64, radialSegs int) {
	if len(pts) < 2 {
		return
	}
	if radialSegs < 6 {
		radialSegs = 6
	}
	rings := make([][]math3d.Vec3, len(pts))
	norms := make([][]math3d.Vec3, len(pts))

	var prevU math3d.Vec3
	for k, p := range pts {
		var tangent math3d.Vec3
		switch {
		case k == 0:
			tangent = mrbtaNormalize3(mrbtaSub3(pts[1], pts[0]))
		case k == len(pts)-1:
			tangent = mrbtaNormalize3(mrbtaSub3(pts[k], pts[k-1]))
		default:
			tangent = mrbtaNormalize3(mrbtaSub3(pts[k+1], pts[k-1]))
		}
		var u, v math3d.Vec3
		if k == 0 {
			u, v = mrbtaBasisFromNormal(tangent)
		} else {
			// Parallel transport to minimize twist along the hose.
			proj := mrbtaSub3(prevU, mrbtaScale3(tangent, mrbtaDot3(prevU, tangent)))
			if mrbtaLen3(proj) < 1e-5 {
				u, v = mrbtaBasisFromNormal(tangent)
			} else {
				u = mrbtaNormalize3(proj)
				v = mrbtaNormalize3(mrbtaCross3(tangent, u))
			}
		}
		prevU = u

		// Alternate bellows radius for corrugated cable dress-pack silhouette.
		r := baseR
		if k%2 == 1 {
			r += amp
		} else {
			r -= amp * 0.45
		}
		if r < 0.004 {
			r = 0.004
		}

		ring := make([]math3d.Vec3, radialSegs)
		nRing := make([]math3d.Vec3, radialSegs)
		for i := 0; i < radialSegs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(radialSegs)
			dir := mrbtaNormalize3(mrbtaAdd3(mrbtaScale3(u, math.Cos(ang)), mrbtaScale3(v, math.Sin(ang))))
			ring[i] = mrbtaAdd3(p, mrbtaScale3(dir, r))
			nRing[i] = dir
		}
		rings[k] = ring
		norms[k] = nRing
	}

	for k := 0; k < len(pts)-1; k++ {
		v0 := float32(k) / float32(len(pts)-1)
		v1 := float32(k+1) / float32(len(pts)-1)
		for i := 0; i < radialSegs; i++ {
			j := (i + 1) % radialSegs
			u0 := float32(i) / float32(radialSegs)
			u1 := float32(i+1) / float32(radialSegs)
			i0 := s.addVertex(rings[k][i], norms[k][i], math3d.Vec2{X: u0, Y: v0})
			i1 := s.addVertex(rings[k][j], norms[k][j], math3d.Vec2{X: u1, Y: v0})
			i2 := s.addVertex(rings[k+1][j], norms[k+1][j], math3d.Vec2{X: u1, Y: v1})
			i3 := s.addVertex(rings[k+1][i], norms[k+1][i], math3d.Vec2{X: u0, Y: v1})
			s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
		}
	}
}

// ---------------------------------------------------------------------------
// Scene Builder & Material Palette
// ---------------------------------------------------------------------------

type mrbtaMatSlot struct {
	mat scenemodel.Material
	sub *mrbtaSubmesh
}

type mrbtaSceneBuilder struct {
	slots []*mrbtaMatSlot
}

func (b *mrbtaSceneBuilder) addSlot(mat scenemodel.Material) *mrbtaSubmesh {
	sub := &mrbtaSubmesh{}
	b.slots = append(b.slots, &mrbtaMatSlot{mat: mat, sub: sub})
	return sub
}

func (b *mrbtaSceneBuilder) allSubmeshes() []*mrbtaSubmesh {
	out := make([]*mrbtaSubmesh, len(b.slots))
	for i, sl := range b.slots {
		out[i] = sl.sub
	}
	return out
}

type mrbtaPalette struct {
	housing      *mrbtaSubmesh // primary painted / anodized robot arm body
	accent       *mrbtaSubmesh // warning stripe, trim, or cleanroom accent
	castDark     *mrbtaSubmesh // cast-iron pedestal, servo motor bodies, dark joints
	steel        *mrbtaSubmesh // machined shafts, bearing rings, hydraulic pistons, bolts
	dressPack    *mrbtaSubmesh // corrugated flexible cable dress pack & rubber boots
	toolMetal    *mrbtaSubmesh // copper electrodes, stainless vacuum manifold, or claw jaws
	beaconGreen  *mrbtaSubmesh // green / cyan status LED
	beaconAmber  *mrbtaSubmesh // amber warning beacon LED
	beaconActive *mrbtaSubmesh // end-effector active / torch arc / optical sensor LED
}

func mrbtaResolveMaterial(style, material string) string {
	if material != "auto" {
		return material
	}
	switch style {
	case "cleanroom":
		return "white"
	case "cargo":
		return "gunmetal"
	default:
		return "orange"
	}
}

func mrbtaNewPalette(b *mrbtaSceneBuilder, style, resolvedMat string, lit bool, rng *mrbtaRNG) *mrbtaPalette {
	jitter := rng.rangeF(-0.015, 0.015)
	clamp := func(v float64) float64 {
		if v < 0.02 {
			return 0.02
		}
		if v > 0.98 {
			return 0.98
		}
		return v
	}

	var bodyColor math3d.Vec4
	bodyRough := float32(0.32)
	bodyMetal := float32(0.22)
	switch resolvedMat {
	case "white":
		bodyColor = mrbtaSRGBVec4(clamp(0.92+jitter*0.4), clamp(0.93+jitter*0.4), clamp(0.95+jitter*0.4))
		bodyRough = 0.22
		bodyMetal = 0.08
	case "gunmetal":
		bodyColor = mrbtaSRGBVec4(clamp(0.24+jitter), clamp(0.28+jitter), clamp(0.31+jitter))
		bodyRough = 0.44
		bodyMetal = 0.58
	case "yellow":
		bodyColor = mrbtaSRGBVec4(clamp(0.90+jitter), clamp(0.68+jitter), clamp(0.08+jitter*0.5))
		bodyRough = 0.34
		bodyMetal = 0.18
	case "titanium":
		bodyColor = mrbtaSRGBVec4(clamp(0.62+jitter), clamp(0.64+jitter), clamp(0.67+jitter))
		bodyRough = 0.28
		bodyMetal = 0.78
	default: // "orange"
		bodyColor = mrbtaSRGBVec4(clamp(0.91+jitter), clamp(0.35+jitter), clamp(0.08+jitter*0.5))
		bodyRough = 0.30
		bodyMetal = 0.18
	}

	var accentColor math3d.Vec4
	var toolColor math3d.Vec4
	toolRough := float32(0.26)
	toolMetal := float32(0.84)
	dressColor := mrbtaSRGBVec4(0.10, 0.10, 0.11)
	switch style {
	case "cleanroom":
		accentColor = mrbtaSRGBVec4(0.18, 0.56, 0.86)
		toolColor = mrbtaSRGBVec4(0.76, 0.79, 0.82)
		toolRough = 0.20
		toolMetal = 0.88
		dressColor = mrbtaSRGBVec4(0.78, 0.81, 0.84)
	case "cargo":
		accentColor = mrbtaSRGBVec4(0.88, 0.64, 0.07)
		toolColor = mrbtaSRGBVec4(0.34, 0.36, 0.39)
		toolRough = 0.38
		toolMetal = 0.76
		dressColor = mrbtaSRGBVec4(0.11, 0.11, 0.12)
	default: // "welding"
		accentColor = mrbtaSRGBVec4(0.92, 0.74, 0.10)
		toolColor = mrbtaSRGBVec4(0.78, 0.42, 0.22) // copper spot-welding shanks & electrodes
		toolRough = 0.24
		toolMetal = 0.90
	}

	var greenEm, amberEm, activeEm math3d.Vec3
	if lit {
		if style == "cleanroom" {
			greenEm = math3d.Vec3{X: 0.15, Y: 1.50, Z: 1.85}
			amberEm = math3d.Vec3{X: 1.40, Y: 0.85, Z: 0.10}
			activeEm = math3d.Vec3{X: 0.20, Y: 1.75, Z: 2.20}
		} else if style == "cargo" {
			greenEm = math3d.Vec3{X: 0.25, Y: 1.45, Z: 0.45}
			amberEm = math3d.Vec3{X: 2.10, Y: 1.15, Z: 0.10}
			activeEm = math3d.Vec3{X: 1.90, Y: 1.85, Z: 1.50}
		} else {
			greenEm = math3d.Vec3{X: 0.20, Y: 1.65, Z: 0.40}
			amberEm = math3d.Vec3{X: 2.00, Y: 1.05, Z: 0.08}
			activeEm = math3d.Vec3{X: 1.60, Y: 2.10, Z: 2.80} // blue-white welding arc indicator
		}
	}

	return &mrbtaPalette{
		housing: b.addSlot(scenemodel.Material{
			Name:      "arm_housing",
			BaseColor: bodyColor,
			Roughness: bodyRough,
			Metallic:  bodyMetal,
		}),
		accent: b.addSlot(scenemodel.Material{
			Name:      "arm_accent",
			BaseColor: accentColor,
			Roughness: 0.34,
			Metallic:  0.16,
		}),
		castDark: b.addSlot(scenemodel.Material{
			Name:      "cast_iron_dark",
			BaseColor: mrbtaSRGBVec4(0.14, 0.15, 0.17),
			Roughness: 0.54,
			Metallic:  0.55,
		}),
		steel: b.addSlot(scenemodel.Material{
			Name:      "machined_steel",
			BaseColor: mrbtaSRGBVec4(0.74, 0.76, 0.79),
			Roughness: 0.22,
			Metallic:  0.90,
		}),
		dressPack: b.addSlot(scenemodel.Material{
			Name:      "cable_dress_pack",
			BaseColor: dressColor,
			Roughness: 0.78,
			Metallic:  0.04,
		}),
		toolMetal: b.addSlot(scenemodel.Material{
			Name:      "effector_metal",
			BaseColor: toolColor,
			Roughness: toolRough,
			Metallic:  toolMetal,
		}),
		beaconGreen: b.addSlot(scenemodel.Material{
			Name:      "status_beacon_green",
			BaseColor: mrbtaSRGBVec4(0.15, 0.78, 0.32),
			Roughness: 0.16,
			Metallic:  0.05,
			Emissive:  greenEm,
		}),
		beaconAmber: b.addSlot(scenemodel.Material{
			Name:      "status_beacon_amber",
			BaseColor: mrbtaSRGBVec4(0.92, 0.56, 0.08),
			Roughness: 0.16,
			Metallic:  0.05,
			Emissive:  amberEm,
		}),
		beaconActive: b.addSlot(scenemodel.Material{
			Name:      "effector_beacon_led",
			BaseColor: mrbtaSRGBVec4(0.45, 0.85, 0.98),
			Roughness: 0.14,
			Metallic:  0.05,
			Emissive:  activeEm,
		}),
	}
}

// ---------------------------------------------------------------------------
// Style Specifications & Kinematic Pose
// ---------------------------------------------------------------------------

type mrbtaSpec struct {
	endEffector  string
	baseR        float64
	pedestalH    float64
	turretH      float64
	shoulderOffZ float64
	upperLen     float64
	forearmLen   float64
	wristLen     float64
	armWidth     float64
	servoR       float64
	hoseR        float64
	boltCount    int
}

func mrbtaSpecForStyle(style string) mrbtaSpec {
	switch style {
	case "cleanroom":
		return mrbtaSpec{
			endEffector:  "vacuum_gripper",
			baseR:        0.24,
			pedestalH:    0.22,
			turretH:      0.20,
			shoulderOffZ: 0.07,
			upperLen:     0.54,
			forearmLen:   0.46,
			wristLen:     0.14,
			armWidth:     0.13,
			servoR:       0.085,
			hoseR:        0.020,
			boltCount:    6,
		}
	case "cargo":
		return mrbtaSpec{
			endEffector:  "hydraulic_claw",
			baseR:        0.58,
			pedestalH:    0.46,
			turretH:      0.42,
			shoulderOffZ: 0.22,
			upperLen:     1.32,
			forearmLen:   1.12,
			wristLen:     0.28,
			armWidth:     0.32,
			servoR:       0.20,
			hoseR:        0.048,
			boltCount:    12,
		}
	default: // "welding"
		return mrbtaSpec{
			endEffector:  "welding_torch",
			baseR:        0.38,
			pedestalH:    0.34,
			turretH:      0.30,
			shoulderOffZ: 0.14,
			upperLen:     0.86,
			forearmLen:   0.74,
			wristLen:     0.20,
			armWidth:     0.21,
			servoR:       0.135,
			hoseR:        0.032,
			boltCount:    8,
		}
	}
}

// ---------------------------------------------------------------------------
// Mechanical Assembly Builders
// ---------------------------------------------------------------------------

func mrbtaAddBoltRing(sub *mrbtaSubmesh, f mrbtaFrame, y0, y1, ringR, boltR float64, count int) {
	for i := 0; i < count; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(count)
		bx := math.Cos(ang) * ringR
		bz := math.Sin(ang) * ringR
		sub.addCylinder(f.point(bx, y0, bz), f.point(bx, y1, bz), boltR, mrbtaBoltSegs)
	}
}

func mrbtaAddServoDrumX(pal *mrbtaPalette, f mrbtaFrame, halfSpan, drumR, motorLen float64, cleanroom bool) {
	// Main cast-iron rotary joint axle housing spanning -halfSpan..+halfSpan along local X.
	pal.castDark.addCylinder(f.point(-halfSpan, 0, 0), f.point(halfSpan, 0, 0), drumR, mrbtaRadialSegs)
	// Machined steel bearing collars on both sides of the drum.
	collarW := drumR * 0.18
	pal.steel.addCylinder(f.point(-halfSpan-collarW*0.5, 0, 0), f.point(-halfSpan+collarW*0.5, 0, 0), drumR*1.06, mrbtaRadialSegs)
	pal.steel.addCylinder(f.point(halfSpan-collarW*0.5, 0, 0), f.point(halfSpan+collarW*0.5, 0, 0), drumR*1.06, mrbtaRadialSegs)

	// Protruding rotary servo motor canister on -X side.
	motorR := drumR * 0.74
	m0 := f.point(-halfSpan, 0, 0)
	m1 := f.point(-halfSpan-motorLen, 0, 0)
	if cleanroom {
		pal.housing.addCylinder(m0, m1, motorR, mrbtaRadialSegs)
		pal.accent.addCylinder(f.point(-halfSpan-motorLen*0.22, 0, 0), f.point(-halfSpan-motorLen*0.34, 0, 0), motorR*1.03, mrbtaRadialSegs)
		pal.steel.addFrustum(m1, f.point(-halfSpan-motorLen-motorR*0.22, 0, 0), motorR*0.92, motorR*0.72, mrbtaRadialSegs)
	} else {
		pal.castDark.addCylinder(m0, m1, motorR, mrbtaRadialSegs)
		// Cooling fins along the servo canister.
		for k := 0; k < 4; k++ {
			fx := -halfSpan - motorLen*(0.20+0.18*float64(k))
			pal.castDark.addCylinder(f.point(fx-0.008, 0, 0), f.point(fx+0.008, 0, 0), motorR*1.12, mrbtaRadialSegs)
		}
		// Rear encoder cap & connector block.
		pal.steel.addCylinder(m1, f.point(-halfSpan-motorLen-motorR*0.24, 0, 0), motorR*0.76, mrbtaRadialSegs)
		pal.castDark.addFrameBox(f, -halfSpan-motorLen*0.5, motorR*0.95, 0, motorLen*0.42, motorR*0.34, motorR*0.44)
	}

	// Opposite-side (+X) planetary gearbox cap & bolt circle.
	capX := halfSpan + drumR*0.18
	pal.housing.addFrustum(f.point(halfSpan, 0, 0), f.point(capX, 0, 0), drumR*0.92, drumR*0.74, mrbtaRadialSegs)
	pal.steel.addCylinder(f.point(capX, 0, 0), f.point(capX+drumR*0.08, 0, 0), drumR*0.42, mrbtaRadialSegs)
}

func mrbtaBuildPedestal(pal *mrbtaPalette, spec mrbtaSpec, style string) {
	wf := mrbtaIdentityFrame()
	baseThick := spec.pedestalH * 0.16
	if baseThick < 0.03 {
		baseThick = 0.03
	}

	// 1. Bolted Floor Base Plate.
	switch style {
	case "cleanroom":
		pal.steel.addCylinder(wf.point(0, 0, 0), wf.point(0, baseThick, 0), spec.baseR, mrbtaRadialSegs+6)
		pal.housing.addFrustum(wf.point(0, baseThick, 0), wf.point(0, spec.pedestalH*0.86, 0), spec.baseR*0.76, spec.baseR*0.64, mrbtaRadialSegs+6)
		mrbtaAddBoltRing(pal.steel, wf, baseThick, baseThick+0.016, spec.baseR*0.86, spec.baseR*0.055, spec.boltCount)
	case "cargo":
		// Heavy chamfered square deck anchor plate with 4 corner gussets.
		plateS := spec.baseR * 1.95
		pal.castDark.addFrameBox(wf, 0, baseThick*0.5, 0, plateS, baseThick, plateS)
		pal.accent.addFrameBox(wf, 0, baseThick+0.012, 0, plateS*0.96, 0.024, plateS*0.96)
		// Central heavy cylindrical pedestal core.
		pal.castDark.addFrustum(wf.point(0, baseThick, 0), wf.point(0, spec.pedestalH*0.86, 0), spec.baseR*0.74, spec.baseR*0.64, mrbtaRadialSegs)
		// 4 heavy diagonal corner buttress gussets & twin amber floor hazard beacons.
		for i := 0; i < 4; i++ {
			ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
			gf := mrbtaYawFrame(mrbtaV3(0, 0, 0), ang)
			pal.housing.addFrameBox(gf, 0, baseThick+spec.pedestalH*0.32, spec.baseR*0.74, spec.baseR*0.18, spec.pedestalH*0.62, spec.baseR*0.42)
			if i%2 == 0 {
				bx := math.Sin(ang) * spec.baseR * 0.92
				bz := math.Cos(ang) * spec.baseR * 0.92
				pal.castDark.addCylinder(wf.point(bx, baseThick, bz), wf.point(bx, baseThick+0.05, bz), 0.055, 12)
				pal.beaconAmber.addCylinder(wf.point(bx, baseThick+0.05, bz), wf.point(bx, baseThick+0.13, bz), 0.045, 12)
			}
		}
		mrbtaAddBoltRing(pal.steel, wf, baseThick, baseThick+0.045, spec.baseR*0.88, spec.baseR*0.042, spec.boltCount)
	default: // "welding"
		// Octagonal cast-iron floor flange + ribbed riser drum.
		pal.castDark.addCylinder(wf.point(0, 0, 0), wf.point(0, baseThick, 0), spec.baseR, 8)
		pal.castDark.addFrustum(wf.point(0, baseThick, 0), wf.point(0, spec.pedestalH*0.86, 0), spec.baseR*0.74, spec.baseR*0.64, mrbtaRadialSegs)
		for i := 0; i < 4; i++ {
			ang := float64(i) * math.Pi * 0.5
			gf := mrbtaYawFrame(mrbtaV3(0, 0, 0), ang)
			pal.castDark.addFrameBox(gf, 0, baseThick+spec.pedestalH*0.28, spec.baseR*0.68, spec.baseR*0.14, spec.pedestalH*0.52, spec.baseR*0.30)
		}
		mrbtaAddBoltRing(pal.steel, wf, baseThick, baseThick+0.028, spec.baseR*0.84, spec.baseR*0.048, spec.boltCount)
	}

	// Floor power / pneumatic bulkhead junction box at pedestal rear (-Z).
	jbW := spec.baseR * 0.55
	jbH := spec.pedestalH * 0.42
	jbD := spec.baseR * 0.34
	pal.castDark.addFrameBox(wf, 0, baseThick+jbH*0.5, -spec.baseR*0.76, jbW, jbH, jbD)
	pal.steel.addCylinder(wf.point(-jbW*0.22, baseThick+jbH*0.5, -spec.baseR*0.92), wf.point(-jbW*0.22, baseThick+jbH*0.5, -spec.baseR*1.04), jbH*0.16, 10)
	pal.steel.addCylinder(wf.point(jbW*0.22, baseThick+jbH*0.5, -spec.baseR*0.92), wf.point(jbW*0.22, baseThick+jbH*0.5, -spec.baseR*1.04), jbH*0.16, 10)

	// Machined steel J1 slewing ring bearing collar at top of pedestal.
	pal.steel.addCylinder(wf.point(0, spec.pedestalH*0.86, 0), wf.point(0, spec.pedestalH, 0), spec.baseR*0.67, mrbtaRadialSegs+4)
	if style == "cleanroom" {
		// Cleanroom 360-degree illuminated status collar ring.
		pal.beaconGreen.addCylinder(wf.point(0, spec.pedestalH*0.82, 0), wf.point(0, spec.pedestalH*0.88, 0), spec.baseR*0.69, mrbtaRadialSegs+4)
	}
}

func mrbtaBuildTurret(pal *mrbtaPalette, tf mrbtaFrame, spec mrbtaSpec, style string) mrbtaFrame {
	// Rotating turret carousel body above J1 bearing.
	turretR := spec.baseR * 0.64
	pal.housing.addCylinder(tf.point(0, 0, 0), tf.point(0, spec.turretH*0.42, 0), turretR, mrbtaRadialSegs)
	pal.accent.addCylinder(tf.point(0, spec.turretH*0.08, 0), tf.point(0, spec.turretH*0.18, 0), turretR*1.02, mrbtaRadialSegs)

	// Twin vertical shoulder yoke cheeks rising to the J2 shoulder axle.
	cheekSpread := spec.armWidth * 0.72
	cheekThick := spec.armWidth * 0.28
	cheekH := spec.turretH * 0.92
	for _, sgn := range []float64{-1, 1} {
		pal.housing.addFrameBox(tf, sgn*cheekSpread, spec.turretH*0.56, spec.shoulderOffZ*0.55, cheekThick, cheekH, spec.baseR*0.86)
	}

	// Rear counterbalance housing / turret motor pack on -Z.
	rearW := spec.armWidth * 1.45
	rearH := spec.turretH * 0.72
	rearD := spec.baseR * 0.72
	pal.housing.addFrameBox(tf, 0, spec.turretH*0.54, -spec.baseR*0.52, rearW, rearH, rearD)
	pal.castDark.addFrameBox(tf, 0, spec.turretH*0.54, -spec.baseR*0.88, rearW*0.76, rearH*0.68, rearD*0.26)

	if style == "cargo" {
		// Dual rear hydraulic accumulator cylinders on cargo manipulator turret.
		for _, sgn := range []float64{-1, 1} {
			pal.steel.addCylinder(
				tf.point(sgn*rearW*0.36, spec.turretH*0.26, -spec.baseR*0.92),
				tf.point(sgn*rearW*0.36, spec.turretH*1.02, -spec.baseR*0.92),
				spec.baseR*0.13, 14,
			)
			pal.castDark.addCylinder(
				tf.point(sgn*rearW*0.36, spec.turretH*0.96, -spec.baseR*0.92),
				tf.point(sgn*rearW*0.36, spec.turretH*1.08, -spec.baseR*0.92),
				spec.baseR*0.145, 14,
			)
		}
	}

	// Vertical status beacon stack tower mounted on turret rear-right shoulder.
	if style != "cleanroom" {
		bx := rearW * 0.44
		bz := -spec.baseR * 0.68
		by := spec.turretH * 0.90
		poleH := spec.turretH * 0.46
		lampR := spec.armWidth * 0.14
		pal.steel.addCylinder(tf.point(bx, by, bz), tf.point(bx, by+poleH, bz), lampR*0.42, 10)
		pal.castDark.addCylinder(tf.point(bx, by+poleH, bz), tf.point(bx, by+poleH+lampR*0.6, bz), lampR*1.05, 12)
		pal.beaconGreen.addCylinder(tf.point(bx, by+poleH+lampR*0.6, bz), tf.point(bx, by+poleH+lampR*2.1, bz), lampR, 12)
		pal.beaconAmber.addCylinder(tf.point(bx, by+poleH+lampR*2.1, bz), tf.point(bx, by+poleH+lampR*3.6, bz), lampR, 12)
		pal.castDark.addCylinder(tf.point(bx, by+poleH+lampR*3.6, bz), tf.point(bx, by+poleH+lampR*4.1, bz), lampR*1.05, 12)
	}

	// J2 shoulder pivot frame at top-front of turret.
	shoulderFrame := tf.translate(0, spec.turretH, spec.shoulderOffZ)
	mrbtaAddServoDrumX(pal, shoulderFrame, cheekSpread+cheekThick*0.45, spec.servoR, spec.armWidth*0.92, style == "cleanroom")
	return shoulderFrame
}

func mrbtaBuildUpperArm(pal *mrbtaPalette, sf, tf mrbtaFrame, spec mrbtaSpec, style string) mrbtaFrame {
	// Ribbed cast-alloy upper boom running along local +Y of shoulder frame sf from 0 to spec.upperLen.
	w0 := spec.armWidth * 0.92
	d0 := spec.armWidth * 1.08
	w1 := spec.armWidth * 0.72
	d1 := spec.armWidth * 0.84

	if style == "cargo" {
		// Twin-spar heavy box-truss boom with transverse stiffening ribs.
		for _, sgn := range []float64{-1, 1} {
			sparF := sf.translate(sgn*w0*0.32, 0, 0)
			pal.housing.addTaperedBoxY(sparF, spec.servoR*0.4, spec.upperLen-spec.servoR*0.3, w0*0.34, d0*0.92, w1*0.36, d1*0.88)
		}
		// Central structural web & 5 external cast cross-ribs.
		pal.castDark.addTaperedBoxY(sf, spec.servoR*0.5, spec.upperLen-spec.servoR*0.4, w0*0.34, d0*0.48, w1*0.34, d1*0.46)
		for i := 1; i <= 5; i++ {
			ry := spec.upperLen * (0.16 + 0.14*float64(i-1))
			t := ry / spec.upperLen
			rw := w0 + (w1-w0)*t + 0.03
			rd := d0 + (d1-d0)*t + 0.03
			pal.accent.addFrameBox(sf, 0, ry, 0, rw, spec.armWidth*0.14, rd)
		}
	} else {
		// Cast-alloy tapered monocoque upper boom with recessed cast side ribs.
		pal.housing.addTaperedBoxY(sf, spec.servoR*0.35, spec.upperLen-spec.servoR*0.3, w0, d0, w1, d1)
		// External longitudinal stiffening flanges on front (+Z) and rear (-Z).
		pal.housing.addTaperedBoxY(sf.translate(0, 0, d0*0.44), spec.servoR*0.6, spec.upperLen-spec.servoR*0.6, w0*0.42, d0*0.22, w1*0.36, d1*0.18)
		pal.housing.addTaperedBoxY(sf.translate(0, 0, -d0*0.44), spec.servoR*0.6, spec.upperLen-spec.servoR*0.6, w0*0.42, d0*0.22, w1*0.36, d1*0.18)
		// Recessed dark cast pocket ribs on both +/-X cheeks.
		ribCount := 4
		if style == "cleanroom" {
			ribCount = 2
		}
		for i := 0; i < ribCount; i++ {
			ry := spec.upperLen * (0.24 + 0.52*float64(i)/float64(max(1, ribCount-1)))
			t := ry / spec.upperLen
			rw := w0 + (w1-w0)*t
			rd := d0 + (d1-d0)*t
			pal.castDark.addFrameBox(sf, 0, ry, 0, rw*1.04, spec.armWidth*0.10, rd*0.58)
		}
	}

	// Pneumatic / hydraulic counterbalance cylinder linking turret rear to upper arm lug.
	if style != "cleanroom" {
		cylBase := tf.point(spec.armWidth*0.52, spec.turretH*0.56, -spec.baseR*0.68)
		cylTip := sf.point(spec.armWidth*0.52, spec.upperLen*0.34, -d0*0.42)
		cylMid := mrbtaLerpV3(cylBase, cylTip, 0.58)
		pal.castDark.addCylinder(cylBase, cylMid, spec.armWidth*0.20, 12)
		pal.steel.addCylinder(cylMid, cylTip, spec.armWidth*0.11, 10)
	}

	// J3 Elbow joint frame at top of upper arm.
	elbowFrame := sf.translate(0, spec.upperLen, 0)
	mrbtaAddServoDrumX(pal, elbowFrame, w1*0.68, spec.servoR*0.86, spec.armWidth*0.78, style == "cleanroom")
	return elbowFrame
}

func mrbtaBuildForearm(pal *mrbtaPalette, ef mrbtaFrame, spec mrbtaSpec, style string) mrbtaFrame {
	// Forearm runs along local +Z of elbow frame ef from 0 to spec.forearmLen.
	// Rear elbow overhang motor housing (-Z) driving J4/J5/J6 wrist shafts.
	rearLen := spec.forearmLen * 0.30
	w0 := spec.armWidth * 0.78
	h0 := spec.armWidth * 0.82
	w1 := spec.armWidth * 0.48
	h1 := spec.armWidth * 0.50

	pal.housing.addTaperedBoxZ(ef, -rearLen, spec.servoR*0.55, w0*0.92, h0*0.94, w0, h0)
	// Rear J4/J5 inline servo canisters protruding from elbow back.
	pal.castDark.addCylinder(ef.point(-w0*0.24, 0, -rearLen), ef.point(-w0*0.24, 0, -rearLen*1.48), spec.servoR*0.38, 12)
	pal.castDark.addCylinder(ef.point(w0*0.24, 0, -rearLen), ef.point(w0*0.24, 0, -rearLen*1.38), spec.servoR*0.34, 12)
	pal.steel.addCylinder(ef.point(-w0*0.24, 0, -rearLen*1.48), ef.point(-w0*0.24, 0, -rearLen*1.58), spec.servoR*0.30, 10)

	// Main tapered cast-alloy forearm boom along +Z.
	if style == "cleanroom" {
		// Smooth sealed cylindrical-tapered cleanroom forearm tube with accent collar.
		pal.housing.addFrustum(ef.point(0, 0, spec.servoR*0.4), ef.point(0, 0, spec.forearmLen), spec.armWidth*0.44, spec.armWidth*0.30, mrbtaRadialSegs)
		pal.accent.addCylinder(ef.point(0, 0, spec.forearmLen*0.28), ef.point(0, 0, spec.forearmLen*0.35), spec.armWidth*0.41, mrbtaRadialSegs)
		pal.steel.addCylinder(ef.point(0, 0, spec.forearmLen*0.86), ef.point(0, 0, spec.forearmLen), spec.armWidth*0.32, mrbtaRadialSegs)
	} else {
		pal.housing.addTaperedBoxZ(ef, spec.servoR*0.4, spec.forearmLen*0.88, w0*0.82, h0*0.80, w1, h1)
		// Stiffening ribs along the forearm boom.
		for i := 0; i < 3; i++ {
			rz := spec.forearmLen * (0.28 + 0.22*float64(i))
			t := rz / spec.forearmLen
			rw := w0*0.82 + (w1-w0*0.82)*t
			rh := h0*0.80 + (h1-h0*0.80)*t
			pal.castDark.addFrameBox(ef, 0, 0, rz, rw*1.08, rh*1.08, spec.armWidth*0.10)
		}
		if style == "cargo" {
			// Side hazard stripe panels & top hydraulic actuator rod along the cargo forearm.
			pal.accent.addFrameBox(ef, 0, h0*0.42, spec.forearmLen*0.42, w0*0.58, h0*0.14, spec.forearmLen*0.46)
			pal.castDark.addCylinder(ef.point(0, h0*0.64, -rearLen*0.3), ef.point(0, h1*0.76, spec.forearmLen*0.48), spec.armWidth*0.12, 10)
			pal.steel.addCylinder(ef.point(0, h1*0.76, spec.forearmLen*0.48), ef.point(0, h1*0.68, spec.forearmLen*0.88), spec.armWidth*0.075, 10)
		}
		// J4 rotary wrist collar at forearm tip.
		pal.steel.addCylinder(ef.point(0, 0, spec.forearmLen*0.86), ef.point(0, 0, spec.forearmLen), w1*0.58, mrbtaRadialSegs)
	}

	return ef.translate(0, 0, spec.forearmLen)
}

func mrbtaBuildWristAndEffector(pal *mrbtaPalette, wf mrbtaFrame, spec mrbtaSpec, style string, pose float64) {
	// J4 rotary collar -> J5 pitch yoke -> J6 ISO tool flange.
	wristR := spec.armWidth * 0.34
	yokeLen := spec.wristLen * 0.56

	// J4 housing + bifurcated J5 pitch clevis.
	pal.castDark.addCylinder(wf.point(0, 0, 0), wf.point(0, 0, yokeLen*0.38), wristR*1.05, 14)
	for _, sgn := range []float64{-1, 1} {
		pal.housing.addFrameBox(wf, sgn*wristR*0.82, 0, yokeLen*0.68, wristR*0.44, wristR*0.92, yokeLen*0.88)
	}

	// J5 wrist pitch joint (subtle pitch adjustment with pose so tool faces work zone cleanly).
	wristPitchRad := (0.28 + 0.38*pose) // pitches end-effector slightly downward toward workpiece
	j5Frame := wf.translate(0, 0, yokeLen).pitchX(wristPitchRad)

	// J5 cross-axle drum + encoder caps.
	pal.castDark.addCylinder(j5Frame.point(-wristR*1.28, 0, 0), j5Frame.point(wristR*1.28, 0, 0), wristR*0.68, 14)
	pal.steel.addCylinder(j5Frame.point(-wristR*1.38, 0, 0), j5Frame.point(-wristR*1.26, 0, 0), wristR*0.50, 12)
	pal.steel.addCylinder(j5Frame.point(wristR*1.26, 0, 0), j5Frame.point(wristR*1.38, 0, 0), wristR*0.50, 12)

	// J6 rotary tool-changer stem & ISO flange with bolt circle.
	flangeZ := spec.wristLen * 0.44
	pal.housing.addCylinder(j5Frame.point(0, 0, 0), j5Frame.point(0, 0, flangeZ*0.78), wristR*0.66, 14)
	pal.steel.addCylinder(j5Frame.point(0, 0, flangeZ*0.78), j5Frame.point(0, 0, flangeZ), wristR*0.92, 16)

	toolFrame := j5Frame.translate(0, 0, flangeZ)
	switch style {
	case "cleanroom":
		mrbtaBuildVacuumGripper(pal, toolFrame, spec)
	case "cargo":
		mrbtaBuildHydraulicClaw(pal, toolFrame, spec)
	default:
		mrbtaBuildWeldingTorch(pal, toolFrame, spec)
	}
}

func mrbtaBuildWeldingTorch(pal *mrbtaPalette, f mrbtaFrame, spec mrbtaSpec) {
	// Automotive C-frame / servo spot-welding gun mounted on J6 flange.
	u := spec.armWidth
	// Compact welding transformer block & mounting bracket.
	pal.castDark.addFrameBox(f, 0, 0, u*0.42, u*0.86, u*0.72, u*0.82)
	pal.accent.addFrameBox(f, 0, u*0.38, u*0.42, u*0.78, u*0.08, u*0.66)
	// Pneumatic / servo clamping actuator cylinder above the transformer.
	pal.steel.addCylinder(f.point(0, u*0.52, u*0.26), f.point(0, u*0.52, u*1.12), u*0.18, 12)
	pal.castDark.addCylinder(f.point(0, u*0.52, u*0.18), f.point(0, u*0.52, u*0.72), u*0.23, 12)

	// Upper & lower curved copper electrode shanks forming a spot-welding C-jaw.
	// Lower fixed copper C-arm.
	pal.toolMetal.addFrameBox(f, 0, -u*0.44, u*0.98, u*0.22, u*0.20, u*1.16)
	pal.toolMetal.addFrameBox(f, 0, -u*0.22, u*1.48, u*0.22, u*0.54, u*0.20)
	// Upper movable copper electrode shank + tapered welding tip.
	pal.toolMetal.addFrameBox(f, 0, u*0.48, u*1.18, u*0.20, u*0.20, u*0.78)
	pal.toolMetal.addFrustum(f.point(0, u*0.40, u*1.48), f.point(0, u*0.08, u*1.48), u*0.10, u*0.04, 12)
	pal.toolMetal.addFrustum(f.point(0, -u*0.02, u*1.48), f.point(0, u*0.04, u*1.48), u*0.10, u*0.04, 12)

	// Emissive welding arc / ready indicator LED ring at the torch tip & transformer side.
	pal.beaconActive.addCylinder(f.point(0, u*0.04, u*1.48), f.point(0, u*0.08, u*1.48), u*0.055, 10)
	pal.beaconGreen.addFrameBox(f, u*0.44, 0, u*0.42, u*0.05, u*0.26, u*0.14)
}

func mrbtaBuildVacuumGripper(pal *mrbtaPalette, f mrbtaFrame, spec mrbtaSpec) {
	// Precision cleanroom 4-cup H-frame vacuum pick-and-place manifold.
	u := spec.armWidth
	// Central anodized manifold block & optical alignment sensor.
	pal.toolMetal.addFrameBox(f, 0, 0, u*0.24, u*0.72, u*0.72, u*0.44)
	pal.accent.addFrameBox(f, 0, 0, u*0.48, u*0.52, u*0.52, u*0.08)
	pal.beaconActive.addCylinder(f.point(0, 0, u*0.50), f.point(0, 0, u*0.60), u*0.14, 12)

	// H-frame crossbars & 4 spring-loaded bellows suction cups.
	spanX := u * 0.92
	spanY := u * 0.88
	pal.toolMetal.addFrameBox(f, 0, 0, u*0.24, spanX*2.05, u*0.18, u*0.16)
	for _, sx := range []float64{-1, 1} {
		pal.toolMetal.addFrameBox(f, sx*spanX, 0, u*0.24, u*0.18, spanY*2.05, u*0.16)
		for _, sy := range []float64{-1, 1} {
			cx, cy := sx*spanX, sy*spanY
			// Spring plunger shaft.
			pal.steel.addCylinder(f.point(cx, cy, u*0.30), f.point(cx, cy, u*0.74), u*0.08, 10)
			// Flexible vacuum bellows suction cup.
			pal.dressPack.addFrustum(f.point(cx, cy, u*0.72), f.point(cx, cy, u*0.92), u*0.13, u*0.24, 14)
		}
	}
}

func mrbtaBuildHydraulicClaw(pal *mrbtaPalette, f mrbtaFrame, spec mrbtaSpec) {
	// Heavy-duty 3-jaw radial hydraulic cargo manipulator claw.
	u := spec.armWidth
	// Heavy circular actuator hub & central magnetic lock / worklight emitter.
	pal.castDark.addCylinder(f.point(0, 0, 0), f.point(0, 0, u*0.54), u*0.68, 16)
	pal.accent.addCylinder(f.point(0, 0, u*0.16), f.point(0, 0, u*0.28), u*0.71, 16)
	pal.beaconActive.addCylinder(f.point(0, 0, u*0.52), f.point(0, 0, u*0.62), u*0.26, 14)

	// 3 radial articulated armored hydraulic fingers spaced 120 degrees apart.
	for i := 0; i < 3; i++ {
		ang := float64(i) * (2.0 * math.Pi / 3.0)
		cf := f.rollZ(ang)
		// Finger root clevis & hydraulic push rod.
		pal.steel.addCylinder(cf.point(0, u*0.48, u*0.18), cf.point(0, u*0.78, u*0.62), u*0.075, 8)
		// Proximal finger knuckle angled outward.
		prox := cf.translate(0, u*0.56, u*0.44).pitchX(-0.34)
		pal.toolMetal.addFrameBox(prox, 0, 0, u*0.38, u*0.24, u*0.22, u*0.76)
		// Distal gripping claw angled inward with rubberized grip pad.
		dist := prox.translate(0, 0, u*0.74).pitchX(0.64)
		pal.toolMetal.addTaperedBoxZ(dist, 0, u*0.66, u*0.22, u*0.20, u*0.14, u*0.12)
		pal.dressPack.addFrameBox(dist, 0, -u*0.11, u*0.34, u*0.18, u*0.06, u*0.50)
	}
}

func mrbtaBuildCableDressPack(pal *mrbtaPalette, tf, sf, ef, wf mrbtaFrame, spec mrbtaSpec, rng *mrbtaRNG) {
	// Route a corrugated flexible cable dress pack from the turret rear through
	// shoulder and elbow guide brackets to the wrist dress-pack clamp.
	sideOff := spec.armWidth * 0.62
	slack := rng.rangeF(0.02, 0.06) * spec.armWidth

	// Control points in world space for two smooth cubic Bezier segments:
	// Segment 1: turret rear -> upper arm midpoint -> elbow side bracket.
	p0 := tf.point(sideOff*0.82, spec.turretH*0.48, -spec.baseR*0.62)
	p1 := sf.point(sideOff*1.12, spec.upperLen*0.18, -spec.armWidth*0.68-slack)
	p2 := sf.point(sideOff*1.08, spec.upperLen*0.72, -spec.armWidth*0.56-slack)
	p3 := ef.point(sideOff*0.86, spec.armWidth*0.48, -spec.armWidth*0.18)

	// Segment 2: elbow top/side bracket -> looping dress pack -> wrist clamp.
	q0 := p3
	q1 := ef.point(sideOff*0.72, spec.armWidth*0.92+slack, spec.forearmLen*0.28)
	q2 := ef.point(sideOff*0.42, spec.armWidth*0.76+slack, spec.forearmLen*0.68)
	q3 := wf.point(spec.armWidth*0.22, spec.armWidth*0.36, spec.wristLen*0.18)

	var pts []math3d.Vec3
	const segSteps = 16
	for i := 0; i <= segSteps; i++ {
		t := float64(i) / float64(segSteps)
		pts = append(pts, mrbtaCubicBezier(p0, p1, p2, p3, t))
	}
	for i := 1; i <= segSteps; i++ {
		t := float64(i) / float64(segSteps)
		pts = append(pts, mrbtaCubicBezier(q0, q1, q2, q3, t))
	}

	pal.dressPack.addCorrugatedHose(pts, spec.hoseR, spec.hoseR*0.24, mrbtaHoseSegs)

	// Metallic dress-pack retaining clamp rings at shoulder, elbow, and forearm.
	clampPts := []int{segSteps / 2, segSteps, segSteps + segSteps/2}
	for _, idx := range clampPts {
		if idx > 0 && idx < len(pts)-1 {
			a := mrbtaLerpV3(pts[idx-1], pts[idx], 0.65)
			b := mrbtaLerpV3(pts[idx], pts[idx+1], 0.35)
			pal.steel.addCylinder(a, b, spec.hoseR*1.48, 10)
		}
	}
}

// ---------------------------------------------------------------------------
// Top-Level Model Builder & GLB Writer
// ---------------------------------------------------------------------------

func mrbtaBuildModel(opts mrbtaOptions) (*scenemodel.Built, mrbtaReport, error) {
	b := &mrbtaSceneBuilder{}
	rng := mrbtaNewRNG(opts.seed)
	resolvedMat := mrbtaResolveMaterial(opts.style, opts.material)
	pal := mrbtaNewPalette(b, opts.style, resolvedMat, opts.lit, rng)
	spec := mrbtaSpecForStyle(opts.style)

	// Optional target reach overrides the nominal horizontal link reach while keeping joint proportions intact.
	nominalReach := spec.upperLen + spec.forearmLen + spec.wristLen
	if opts.reach > 0 && nominalReach > 1e-6 {
		reachScale := opts.reach / nominalReach
		spec.upperLen *= reachScale
		spec.forearmLen *= reachScale
		spec.wristLen *= reachScale
		nominalReach = opts.reach
	}

	// 1. Static bolted floor pedestal & J1 slewing bearing.
	mrbtaBuildPedestal(pal, spec, opts.style)

	// 2. J1 rotating turret carousel (yaw around Y).
	yawRad := opts.yaw * math.Pi / 180.0
	turretFrame := mrbtaYawFrame(mrbtaV3(0, spec.pedestalH, 0), yawRad)
	shoulderPivot := mrbtaBuildTurret(pal, turretFrame, spec, opts.style)

	// 3. J2 Shoulder pitch (pose=0 retracted slightly back, pose=1 extended forward).
	// Pitch angle around local +X: positive tilts +Y forward toward +Z.
	shoulderPitchRad := (-0.28 + 1.24*opts.pose) // -16 deg .. +55 deg
	shoulderFrame := shoulderPivot.pitchX(shoulderPitchRad)
	elbowPivot := mrbtaBuildUpperArm(pal, shoulderFrame, turretFrame, spec, opts.style)

	// 4. J3 Elbow pitch relative to upper arm.
	// Local +Z of elbowPivot points forward perpendicular to upper arm when elbowPitch=0.
	// At pose=0 (retracted), pitch forearm upward/inward; at pose=1 (extended), level/forward.
	elbowPitchRad := (0.62 - 0.88*opts.pose) // +35 deg .. -15 deg relative to upper arm
	forearmFrame := elbowPivot.pitchX(elbowPitchRad)
	wristFrame := mrbtaBuildForearm(pal, forearmFrame, spec, opts.style)

	// 5. J4/J5/J6 3-axis wrist & style-specific end-effector.
	mrbtaBuildWristAndEffector(pal, wristFrame, spec, opts.style, opts.pose)

	// 6. Corrugated flexible cable dress pack routed along turret -> shoulder -> elbow -> wrist.
	mrbtaBuildCableDressPack(pal, turretFrame, shoulderFrame, forearmFrame, wristFrame, spec, rng)

	// Uniformly scale to target height (if requested) and ground base strictly at y = 0.
	scaleApplied := mrbtaFitHeightAndGround(b.allSubmeshes(), opts.height)
	nominalReach *= scaleApplied

	parts := make([]scenemodel.Part, 0, len(b.slots))
	matNames := make([]string, 0, len(b.slots))
	for _, sl := range b.slots {
		if len(sl.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "robotarm_" + opts.style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mrbtaReport{}, fmt.Errorf("gen mesh robotarm: build scene graph: %w", err)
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
	bMin = mrbtaCleanVec3(bMin)
	bMax = mrbtaCleanVec3(bMax)

	rep := mrbtaReport{
		Style:       opts.style,
		Material:    resolvedMat,
		EndEffector: spec.endEffector,
		Axes:        6,
		Height:      bMax[1] - bMin[1],
		Reach:       nominalReach,
		Width:       bMax[0] - bMin[0],
		Depth:       bMax[2] - bMin[2],
		Yaw:         opts.yaw,
		Pose:        opts.pose,
		Lit:         opts.lit,
		Seed:        opts.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func mrbtaWriteGLB(outPath string, opts mrbtaOptions) (mrbtaReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrbtaReport{}, errors.New("gen mesh robotarm: output path is required")
	}
	built, rep, err := mrbtaBuildModel(opts)
	if err != nil {
		return mrbtaReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrbtaReport{}, fmt.Errorf("gen mesh robotarm: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrbtaReport{}, fmt.Errorf("gen mesh robotarm: mkdir: %w", err)
	}
	if err := mrbtaWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrbtaReport{}, fmt.Errorf("gen mesh robotarm: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Scaling, Grounding, PRNG, Math & Atomic File Helpers
// ---------------------------------------------------------------------------

func mrbtaFitHeightAndGround(subs []*mrbtaSubmesh, targetH float64) float64 {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, sub := range subs {
		for _, p := range sub.positions {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	if math.IsInf(minY, 1) {
		return 1.0
	}

	curH := maxY - minY
	s := 1.0
	if targetH > 0 && curH > 1e-8 {
		s = targetH / curH
	}

	for _, sub := range subs {
		for i, p := range sub.positions {
			sub.positions[i] = math3d.Vec3{
				X: float32(float64(p.X) * s),
				Y: float32((float64(p.Y) - minY) * s),
				Z: float32(float64(p.Z) * s),
			}
		}
	}
	return s
}

func mrbtaCubicBezier(p0, p1, p2, p3 math3d.Vec3, t float64) math3d.Vec3 {
	u := 1.0 - t
	b0 := u * u * u
	b1 := 3.0 * u * u * t
	b2 := 3.0 * u * t * t
	b3 := t * t * t
	return math3d.Vec3{
		X: float32(b0*float64(p0.X) + b1*float64(p1.X) + b2*float64(p2.X) + b3*float64(p3.X)),
		Y: float32(b0*float64(p0.Y) + b1*float64(p1.Y) + b2*float64(p2.Y) + b3*float64(p3.Y)),
		Z: float32(b0*float64(p0.Z) + b1*float64(p1.Z) + b2*float64(p2.Z) + b3*float64(p3.Z)),
	}
}

type mrbtaRNG struct {
	state uint64
}

func mrbtaNewRNG(seed int64) *mrbtaRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mrbtaRNG{state: s}
}

func (r *mrbtaRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrbtaRNG) nextFloat() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mrbtaRNG) rangeF(lo, hi float64) float64 {
	return lo + r.nextFloat()*(hi-lo)
}

func mrbtaV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mrbtaAdd3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mrbtaSub3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mrbtaScale3(a math3d.Vec3, s float64) math3d.Vec3 {
	sf := float32(s)
	return math3d.Vec3{X: a.X * sf, Y: a.Y * sf, Z: a.Z * sf}
}

func mrbtaLerpV3(a, b math3d.Vec3, t float64) math3d.Vec3 {
	tf := float32(t)
	return math3d.Vec3{
		X: a.X + (b.X-a.X)*tf,
		Y: a.Y + (b.Y-a.Y)*tf,
		Z: a.Z + (b.Z-a.Z)*tf,
	}
}

func mrbtaDot3(a, b math3d.Vec3) float64 {
	return float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)
}

func mrbtaCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mrbtaLen3(v math3d.Vec3) float64 {
	return math.Sqrt(mrbtaDot3(v, v))
}

func mrbtaNormalize3(v math3d.Vec3) math3d.Vec3 {
	l := mrbtaLen3(v)
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mrbtaBasisFromNormal(n math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	up := mrbtaV3(0, 1, 0)
	if math.Abs(mrbtaDot3(n, up)) > 0.92 {
		up = mrbtaV3(1, 0, 0)
	}
	u := mrbtaNormalize3(mrbtaCross3(up, n))
	v := mrbtaNormalize3(mrbtaCross3(n, u))
	return u, v
}

func mrbtaSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mrbtaSRGBVec4(r, g, b float64) math3d.Vec4 {
	return math3d.Vec4{
		X: mrbtaSRGBToLinear(r),
		Y: mrbtaSRGBToLinear(g),
		Z: mrbtaSRGBToLinear(b),
		W: 1.0,
	}
}

func mrbtaCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mrbtaWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshrobotarm-*.tmp")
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
