package authornormal

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const fscaExtentEps = 1e-12

// FitScaleOptions configures FitScaleBuilt and FitScaleGLB.
type FitScaleOptions struct {
	// Height, when > 0, uniformly scales the mesh so its resulting Y span equals Height.
	Height float64
	// Width, when > 0, uniformly scales the mesh so its resulting X span equals Width.
	Width float64
	// Depth, when > 0, uniformly scales the mesh so its resulting Z span equals Depth.
	Depth float64
	// FitMax, when > 0, uniformly scales the mesh so max(spanX, spanY, spanZ) == FitMax.
	FitMax float64
	// FitBox, when non-zero (W, H, D > 0), scales the mesh to fit inside W x H x D
	// uniformly without distortion, or non-uniformly per axis when Stretch is true.
	FitBox [3]float64
	// Stretch, valid only with FitBox, enables non-uniform per-axis scaling.
	Stretch bool
	// Scale is an explicit uniform multiplier when no target dimension is set (0 defaults to 1.0).
	Scale float64
	// ZUpToYUp rotates -90 degrees around X to convert Blender/CAD Z-up to glTF Y-up before measuring/scaling.
	ZUpToYUp bool
	// YawDeg rotates around the Y axis in degrees before measuring/scaling.
	YawDeg float64
	// Ground translates Y so minY == 0 (default true in DefaultFitScaleOptions; mutually exclusive with CenterY).
	Ground bool
	// CenterXZ translates X and Z so centerX == 0 and centerZ == 0 (default true in DefaultFitScaleOptions).
	CenterXZ bool
	// CenterY translates Y so centerY == 0 (mutually exclusive with Ground).
	CenterY bool
}

// DefaultFitScaleOptions returns default game-asset calibration options (ground + center XZ).
func DefaultFitScaleOptions() FitScaleOptions {
	return FitScaleOptions{
		Ground:   true,
		CenterXZ: true,
	}
}

// FitScaleBounds records an axis-aligned bounding box in metres.
type FitScaleBounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// FitScaleReport summarizes the calibration transform, bounds and geometry counts.
type FitScaleReport struct {
	Input        string         `json:"input,omitempty"`
	Output       string         `json:"output,omitempty"`
	ScaleFactor  [3]float64     `json:"scaleFactor"`
	Translation  [3]float64     `json:"translation"`
	BoundsBefore FitScaleBounds `json:"boundsBefore"`
	BoundsAfter  FitScaleBounds `json:"boundsAfter"`
	Vertices     int            `json:"vertices"`
	Triangles    int            `json:"triangles"`
	// RigKept says the input's skins and clips were kept by transforming its nodes, keys and bind matrices instead of baking node transforms into vertices.
	RigKept bool `json:"rigKept,omitempty"`
}

// FitScaleGLB loads a GLB from inPath, calibrates orientation, scale, grounding and centering,
// and writes the resulting GLB atomically to outPath.
func FitScaleGLB(inPath, outPath string, opts FitScaleOptions) (FitScaleReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return FitScaleReport{}, errors.New("fitscale: empty input path")
	}
	if strings.TrimSpace(outPath) == "" {
		return FitScaleReport{}, errors.New("fitscale: empty output path")
	}
	if err := fscaValidateOptions(opts); err != nil {
		return FitScaleReport{}, err
	}

	absModel, err := filepath.Abs(inPath)
	if err != nil {
		return FitScaleReport{}, fmt.Errorf("fitscale: resolve input path: %w", err)
	}
	if _, err := os.Stat(absModel); err != nil {
		return FitScaleReport{}, fmt.Errorf("fitscale: stat input %s: %w", inPath, err)
	}

	mDir := filepath.Dir(absModel)
	mStem := fscaSanitizeSlug(strings.TrimSuffix(filepath.Base(absModel), filepath.Ext(absModel)))
	if mStem == "" {
		mStem = "model"
	}
	wrapper := filepath.Join(mDir, "_kiln_fitscale_wrapper.scene.yaml")
	sc, _, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(mStem, mStem, filepath.Base(absModel)), scenecore2.LoadOptions{FS: os.DirFS(mDir)})
	if err != nil || sc == nil || sc.Built == nil {
		if err != nil {
			return FitScaleReport{}, fmt.Errorf("fitscale: load %s: %w", inPath, err)
		}
		return FitScaleReport{}, fmt.Errorf("fitscale: failed to load %s", inPath)
	}

	rep, err := FitScaleBuilt(sc.Built, opts)
	if err != nil {
		return FitScaleReport{}, err
	}

	rig, err := LoadRigInput(absModel)
	if err != nil {
		return FitScaleReport{}, fmt.Errorf("fitscale: read %s: %w", inPath, err)
	}
	var glbBytes []byte
	if rig != nil {
		sf := rep.ScaleFactor
		if sf[0] != sf[1] || sf[1] != sf[2] || sf[0] <= 0 {
			return FitScaleReport{}, fmt.Errorf("fitscale: %s is %s, which a non-uniform scale would break; fit it uniformly or rescale it with kiln pose rescale", inPath, rig.Describe())
		}
		if glbBytes, err = rig.Transform(sf[0], opts.ZUpToYUp, opts.YawDeg, rep.Translation); err != nil {
			return FitScaleReport{}, fmt.Errorf("fitscale: %w", err)
		}
		rep.RigKept = true
	} else if glbBytes, _, err = sceneexportglb.ExportGLB(sc.Built, nil); err != nil {
		return FitScaleReport{}, fmt.Errorf("fitscale: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return FitScaleReport{}, fmt.Errorf("fitscale: create output dir: %w", err)
	}
	if err := fscaWriteFileAtomic(outPath, glbBytes); err != nil {
		return FitScaleReport{}, fmt.Errorf("fitscale: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// FitScaleBuilt bakes node transforms, applies optional Z-up-to-Y-up and yaw rotations,
// scales the mesh to the requested real-world bounds, grounds/centers it, and normalizes normals/tangents in place.
func FitScaleBuilt(b *scenemodel.Built, opts FitScaleOptions) (FitScaleReport, error) {
	if b == nil {
		return FitScaleReport{}, errors.New("fitscale: nil built scene")
	}
	if err := fscaValidateOptions(opts); err != nil {
		return FitScaleReport{}, err
	}

	rep := FitScaleReport{
		ScaleFactor: [3]float64{1, 1, 1},
	}
	if bb, ok := fscaMeasureBounds(b); ok {
		rep.BoundsBefore = bb
	}

	// Track parts that need glTF tangents regenerated after mutation.
	needTangents := make(map[*scenemodel.Part]bool)
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Tangents) > 0 || p.Material.NormalTexture != nil {
				needTangents[p] = true
			}
		}
	}

	// 1. Bake all node world transforms into mesh vertices and reset node chains to identity.
	fscaBakeNodeTransforms(b)

	// 2. Apply orientation adjustments before measuring/scaling.
	if opts.ZUpToYUp {
		fscaApplyZUpToYUp(b)
	}
	if opts.YawDeg != 0 {
		fscaApplyYaw(b, opts.YawDeg)
	}

	// 3. Measure oriented bounds and compute scale factor.
	curBounds, hasBounds := fscaMeasureBounds(b)
	sf, err := fscaComputeScaleFactor(opts, curBounds, hasBounds)
	if err != nil {
		return FitScaleReport{}, err
	}
	sf = fscaCleanVec3(sf)
	rep.ScaleFactor = sf

	if sf != ([3]float64{1, 1, 1}) {
		fscaApplyScale(b, sf)
	}

	// 4. Measure scaled bounds and compute grounding/centering translation.
	curBounds, hasBounds = fscaMeasureBounds(b)
	var trans [3]float64
	if hasBounds {
		if opts.CenterXZ {
			trans[0] = -0.5 * (curBounds.Min[0] + curBounds.Max[0])
			trans[2] = -0.5 * (curBounds.Min[2] + curBounds.Max[2])
		}
		if opts.Ground {
			trans[1] = -curBounds.Min[1]
		} else if opts.CenterY {
			trans[1] = -0.5 * (curBounds.Min[1] + curBounds.Max[1])
		}
	}
	trans = fscaCleanVec3(trans)
	rep.Translation = trans

	if trans != ([3]float64{}) {
		fscaApplyTranslation(b, trans)
	}

	// 5. Ensure unit normals and regenerate glTF tangents where needed.
	fscaNormalizeNormalsAndTangents(b, needTangents)

	// 6. Measure final bounds and geometry counts.
	if bb, ok := fscaMeasureBounds(b); ok {
		rep.BoundsAfter = bb
	}
	rep.Vertices, rep.Triangles = fscaCountGeometry(b)
	return rep, nil
}

func fscaHasFitBox(box [3]float64) bool {
	return box[0] != 0 || box[1] != 0 || box[2] != 0
}

func fscaValidateOptions(o FitScaleOptions) error {
	if !fscaFinite(o.Height) || o.Height < 0 {
		return fmt.Errorf("fitscale: height must be finite and >= 0, got %v", o.Height)
	}
	if !fscaFinite(o.Width) || o.Width < 0 {
		return fmt.Errorf("fitscale: width must be finite and >= 0, got %v", o.Width)
	}
	if !fscaFinite(o.Depth) || o.Depth < 0 {
		return fmt.Errorf("fitscale: depth must be finite and >= 0, got %v", o.Depth)
	}
	if !fscaFinite(o.FitMax) || o.FitMax < 0 {
		return fmt.Errorf("fitscale: fit must be finite and >= 0, got %v", o.FitMax)
	}
	if !fscaFinite(o.Scale) || o.Scale < 0 {
		return fmt.Errorf("fitscale: scale must be finite and >= 0, got %v", o.Scale)
	}
	if !fscaFinite(o.YawDeg) {
		return fmt.Errorf("fitscale: yaw must be finite, got %v", o.YawDeg)
	}
	for i, c := range o.FitBox {
		if !fscaFinite(c) {
			return fmt.Errorf("fitscale: fit-box component %d must be finite, got %v", i+1, c)
		}
	}
	hasBox := fscaHasFitBox(o.FitBox)
	if hasBox {
		for i, c := range o.FitBox {
			if c <= 0 {
				return fmt.Errorf("fitscale: fit-box component %d must be > 0, got %v", i+1, c)
			}
		}
	}
	if o.Stretch && !hasBox {
		return errors.New("fitscale: stretch requires fit-box")
	}
	if o.Ground && o.CenterY {
		return errors.New("fitscale: ground and center-y are mutually exclusive")
	}

	targetCount := 0
	if o.Height > 0 {
		targetCount++
	}
	if o.Width > 0 {
		targetCount++
	}
	if o.Depth > 0 {
		targetCount++
	}
	if o.FitMax > 0 {
		targetCount++
	}
	if hasBox {
		targetCount++
	}
	if o.Scale > 0 {
		targetCount++
	}
	if targetCount > 1 {
		return errors.New("fitscale: specify at most one of height, width, depth, fit, fit-box, or scale")
	}
	return nil
}

func fscaComputeScaleFactor(o FitScaleOptions, bb FitScaleBounds, hasBounds bool) ([3]float64, error) {
	switch {
	case o.Height > 0:
		if !hasBounds || bb.Size[1] <= fscaExtentEps {
			return [3]float64{}, errors.New("fitscale: cannot fit height on zero-height mesh")
		}
		s := o.Height / bb.Size[1]
		return [3]float64{s, s, s}, nil

	case o.Width > 0:
		if !hasBounds || bb.Size[0] <= fscaExtentEps {
			return [3]float64{}, errors.New("fitscale: cannot fit width on zero-width mesh")
		}
		s := o.Width / bb.Size[0]
		return [3]float64{s, s, s}, nil

	case o.Depth > 0:
		if !hasBounds || bb.Size[2] <= fscaExtentEps {
			return [3]float64{}, errors.New("fitscale: cannot fit depth on zero-depth mesh")
		}
		s := o.Depth / bb.Size[2]
		return [3]float64{s, s, s}, nil

	case o.FitMax > 0:
		maxSpan := math.Max(bb.Size[0], math.Max(bb.Size[1], bb.Size[2]))
		if !hasBounds || maxSpan <= fscaExtentEps {
			return [3]float64{}, errors.New("fitscale: cannot fit max extent on zero-size mesh")
		}
		s := o.FitMax / maxSpan
		return [3]float64{s, s, s}, nil

	case fscaHasFitBox(o.FitBox):
		if !hasBounds {
			return [3]float64{}, errors.New("fitscale: cannot fit-box on empty mesh")
		}
		if o.Stretch {
			var sf [3]float64
			axisNames := [3]string{"X", "Y", "Z"}
			for k := range 3 {
				if bb.Size[k] <= fscaExtentEps {
					return [3]float64{}, fmt.Errorf("fitscale: cannot stretch zero-extent %s axis", axisNames[k])
				}
				sf[k] = o.FitBox[k] / bb.Size[k]
			}
			return sf, nil
		}
		s := math.Inf(1)
		for k := range 3 {
			if bb.Size[k] > fscaExtentEps {
				if r := o.FitBox[k] / bb.Size[k]; r < s {
					s = r
				}
			}
		}
		if math.IsInf(s, 0) {
			return [3]float64{}, errors.New("fitscale: cannot fit-box on zero-size mesh")
		}
		return [3]float64{s, s, s}, nil

	case o.Scale > 0:
		return [3]float64{o.Scale, o.Scale, o.Scale}, nil

	default:
		return [3]float64{1, 1, 1}, nil
	}
}

func fscaFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func fscaCleanZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func fscaCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func fscaCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{fscaCleanZero(v[0]), fscaCleanZero(v[1]), fscaCleanZero(v[2])}
}

func fscaNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func fscaMat3Det(m math3d.Mat4) float64 {
	return float64(m[0])*(float64(m[5])*float64(m[10])-float64(m[9])*float64(m[6])) -
		float64(m[4])*(float64(m[1])*float64(m[10])-float64(m[9])*float64(m[2])) +
		float64(m[8])*(float64(m[1])*float64(m[6])-float64(m[5])*float64(m[2]))
}

func fscaNormVec3(v math3d.Vec3) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= fscaExtentEps || math.IsNaN(l) || math.IsInf(l, 0) {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{
		X: fscaCleanZero32(float32(x / l)),
		Y: fscaCleanZero32(float32(y / l)),
		Z: fscaCleanZero32(float32(z / l)),
	}
}

func fscaMeasureBounds(b *scenemodel.Built) (FitScaleBounds, bool) {
	var minB, maxB [3]float64
	has := false
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !fscaNodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			pMin, pMax, ok := fscaMeasureMeshBounds(d.Parts[pi].Mesh.Positions, wm)
			if !ok {
				continue
			}
			if !has {
				minB, maxB = pMin, pMax
				has = true
			} else {
				for k := range 3 {
					if pMin[k] < minB[k] {
						minB[k] = pMin[k]
					}
					if pMax[k] > maxB[k] {
						maxB[k] = pMax[k]
					}
				}
			}
		}
	}
	if !has {
		return FitScaleBounds{}, false
	}
	minB = fscaCleanVec3(minB)
	maxB = fscaCleanVec3(maxB)
	size := fscaCleanVec3([3]float64{
		maxB[0] - minB[0],
		maxB[1] - minB[1],
		maxB[2] - minB[2],
	})
	return FitScaleBounds{Min: minB, Max: maxB, Size: size}, true
}

func fscaMeasureMeshBounds(positions []math3d.Vec3, wm math3d.Mat4) ([3]float64, [3]float64, bool) {
	if len(positions) == 0 {
		return [3]float64{}, [3]float64{}, false
	}
	ident := math3d.Mat4Identity()
	isIdent := wm == ident
	var minB, maxB [3]float64
	for i, pos := range positions {
		p := pos
		if !isIdent {
			p = wm.TransformPoint(pos)
		}
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		if i == 0 {
			minB = [3]float64{x, y, z}
			maxB = [3]float64{x, y, z}
		} else {
			if x < minB[0] {
				minB[0] = x
			}
			if y < minB[1] {
				minB[1] = y
			}
			if z < minB[2] {
				minB[2] = z
			}
			if x > maxB[0] {
				maxB[0] = x
			}
			if y > maxB[1] {
				maxB[1] = y
			}
			if z > maxB[2] {
				maxB[2] = z
			}
		}
	}
	return minB, maxB, true
}

func fscaBakeNodeTransforms(b *scenemodel.Built) {
	ident := math3d.Mat4Identity()
	wms := make([]math3d.Mat4, len(b.Drawables))
	for i, d := range b.Drawables {
		if d == nil || d.Node == nil || !fscaNodeVisible(d.Node) {
			wms[i] = ident
			continue
		}
		wms[i] = d.Node.WorldMatrix()
	}

	for i, d := range b.Drawables {
		if d == nil || d.Node == nil || !fscaNodeVisible(d.Node) {
			continue
		}
		wm := wms[i]
		if wm == ident {
			continue
		}
		for pi := range d.Parts {
			fscaTransformPart(&d.Parts[pi], d, pi, wm)
		}
	}

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !fscaNodeVisible(d.Node) {
			continue
		}
		fscaResetNodeChain(d.Node)
	}
}

func fscaResetNodeChain(n *scene3d.Node) {
	id := math3d.TransformIdentity()
	for cur := n; cur != nil; cur = cur.Parent() {
		cur.SetLocal(id)
	}
}

func fscaTransformPart(p *scenemodel.Part, d *scenemodel.Drawable, pi int, wm math3d.Mat4) {
	fscaTransformMesh(&p.Mesh, p.VertexColors, p.Skin, wm)
	for li := range p.LODs {
		fscaTransformMesh(&p.LODs[li].Mesh, p.LODs[li].VertexColors, p.LODs[li].Skin, wm)
	}
	m3 := wm.Mat3()
	normalMat := m3
	if inv3, ok := m3.Inverse(); ok {
		normalMat = inv3.Transpose()
	}
	fscaTransformMorphTargets(d, pi,
		func(v math3d.Vec3) math3d.Vec3 { return m3.MulVec3(v) },
		func(v math3d.Vec3) math3d.Vec3 { return normalMat.MulVec3(v) },
	)
}

func fscaTransformMesh(m *render3d.Mesh, vcols []math3d.Vec4, skin *scenemodel.PartSkin, wm math3d.Mat4) {
	if len(m.Positions) == 0 {
		return
	}
	m3 := wm.Mat3()
	normalMat := m3
	if inv3, ok := m3.Inverse(); ok {
		normalMat = inv3.Transpose()
	}
	flip := fscaMat3Det(wm) < 0

	for i, pos := range m.Positions {
		p := wm.TransformPoint(pos)
		m.Positions[i] = math3d.Vec3{
			X: fscaCleanZero32(p.X),
			Y: fscaCleanZero32(p.Y),
			Z: fscaCleanZero32(p.Z),
		}
	}
	for i, nrm := range m.Normals {
		m.Normals[i] = fscaNormVec3(normalMat.MulVec3(nrm))
	}
	for i, tan := range m.Tangents {
		wt := fscaNormVec3(m3.MulVec3(math3d.Vec3{X: tan.X, Y: tan.Y, Z: tan.Z}))
		w := tan.W
		if flip {
			w = -w
		}
		m.Tangents[i] = math3d.Vec4{X: wt.X, Y: wt.Y, Z: wt.Z, W: w}
	}
	if flip {
		fscaFlipWinding(m, vcols, skin)
	}
}

func fscaFlipWinding(m *render3d.Mesh, vcols []math3d.Vec4, skin *scenemodel.PartSkin) {
	if len(m.Indices) >= 3 {
		for t := 0; t+2 < len(m.Indices); t += 3 {
			m.Indices[t+1], m.Indices[t+2] = m.Indices[t+2], m.Indices[t+1]
		}
		return
	}
	n := len(m.Positions)
	for t := 0; t+2 < n; t += 3 {
		i1, i2 := t+1, t+2
		m.Positions[i1], m.Positions[i2] = m.Positions[i2], m.Positions[i1]
		if i2 < len(m.Normals) {
			m.Normals[i1], m.Normals[i2] = m.Normals[i2], m.Normals[i1]
		}
		if i2 < len(m.UVs) {
			m.UVs[i1], m.UVs[i2] = m.UVs[i2], m.UVs[i1]
		}
		if i2 < len(m.UV2s) {
			m.UV2s[i1], m.UV2s[i2] = m.UV2s[i2], m.UV2s[i1]
		}
		if i2 < len(m.Tangents) {
			m.Tangents[i1], m.Tangents[i2] = m.Tangents[i2], m.Tangents[i1]
		}
		if i2 < len(m.Colors) {
			m.Colors[i1], m.Colors[i2] = m.Colors[i2], m.Colors[i1]
		}
		if i2 < len(m.LinearColors) {
			m.LinearColors[i1], m.LinearColors[i2] = m.LinearColors[i2], m.LinearColors[i1]
		}
		if i2 < len(vcols) {
			vcols[i1], vcols[i2] = vcols[i2], vcols[i1]
		}
		if skin != nil {
			if i2 < len(skin.Joints) {
				skin.Joints[i1], skin.Joints[i2] = skin.Joints[i2], skin.Joints[i1]
			}
			if i2 < len(skin.Weights) {
				skin.Weights[i1], skin.Weights[i2] = skin.Weights[i2], skin.Weights[i1]
			}
		}
	}
}

func fscaTransformMorphTargets(d *scenemodel.Drawable, pi int, posFn, normFn func(math3d.Vec3) math3d.Vec3) {
	morphs := d.MorphTargets(pi)
	if len(morphs) == 0 {
		return
	}
	out := make([]scenemodel.MorphTarget, len(morphs))
	for mi, mt := range morphs {
		cp := mt
		if len(mt.Positions) > 0 {
			cp.Positions = make([]math3d.Vec3, len(mt.Positions))
			for i, v := range mt.Positions {
				cp.Positions[i] = posFn(v)
			}
		}
		if len(mt.Normals) > 0 {
			cp.Normals = make([]math3d.Vec3, len(mt.Normals))
			for i, v := range mt.Normals {
				cp.Normals[i] = normFn(v)
			}
		}
		out[mi] = cp
	}
	_ = d.SetMorphTargets(pi, out)
}

func fscaZUpVec3(v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: fscaCleanZero32(v.X),
		Y: fscaCleanZero32(v.Z),
		Z: fscaCleanZero32(-v.Y),
	}
}

func fscaApplyZUpToYUp(b *scenemodel.Built) {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !fscaNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			fscaApplyZUpMesh(&p.Mesh)
			for li := range p.LODs {
				fscaApplyZUpMesh(&p.LODs[li].Mesh)
			}
			fscaTransformMorphTargets(d, pi, fscaZUpVec3, fscaZUpVec3)
		}
	}
}

func fscaApplyZUpMesh(m *render3d.Mesh) {
	for i, pos := range m.Positions {
		m.Positions[i] = fscaZUpVec3(pos)
	}
	for i, nrm := range m.Normals {
		m.Normals[i] = fscaNormVec3(fscaZUpVec3(nrm))
	}
	for i, tan := range m.Tangents {
		t := fscaNormVec3(fscaZUpVec3(math3d.Vec3{X: tan.X, Y: tan.Y, Z: tan.Z}))
		m.Tangents[i] = math3d.Vec4{X: t.X, Y: t.Y, Z: t.Z, W: tan.W}
	}
}

func fscaRotateYVec3(v math3d.Vec3, cosA, sinA float64) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	nx := x*cosA + z*sinA
	nz := -x*sinA + z*cosA
	return math3d.Vec3{
		X: fscaCleanZero32(float32(nx)),
		Y: fscaCleanZero32(float32(y)),
		Z: fscaCleanZero32(float32(nz)),
	}
}

func fscaApplyYaw(b *scenemodel.Built, deg float64) {
	rad := deg * math.Pi / 180.0
	cosA := math.Cos(rad)
	sinA := math.Sin(rad)
	if math.Abs(cosA) < 1e-15 {
		cosA = 0
	}
	if math.Abs(sinA) < 1e-15 {
		sinA = 0
	}
	rotFn := func(v math3d.Vec3) math3d.Vec3 { return fscaRotateYVec3(v, cosA, sinA) }
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !fscaNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			fscaApplyYawMesh(&p.Mesh, cosA, sinA)
			for li := range p.LODs {
				fscaApplyYawMesh(&p.LODs[li].Mesh, cosA, sinA)
			}
			fscaTransformMorphTargets(d, pi, rotFn, rotFn)
		}
	}
}

func fscaApplyYawMesh(m *render3d.Mesh, cosA, sinA float64) {
	for i, pos := range m.Positions {
		m.Positions[i] = fscaRotateYVec3(pos, cosA, sinA)
	}
	for i, nrm := range m.Normals {
		m.Normals[i] = fscaNormVec3(fscaRotateYVec3(nrm, cosA, sinA))
	}
	for i, tan := range m.Tangents {
		t := fscaNormVec3(fscaRotateYVec3(math3d.Vec3{X: tan.X, Y: tan.Y, Z: tan.Z}, cosA, sinA))
		m.Tangents[i] = math3d.Vec4{X: t.X, Y: t.Y, Z: t.Z, W: tan.W}
	}
}

func fscaApplyScale(b *scenemodel.Built, sf [3]float64) {
	inv := [3]float64{1.0 / sf[0], 1.0 / sf[1], 1.0 / sf[2]}
	posFn := func(v math3d.Vec3) math3d.Vec3 {
		return math3d.Vec3{
			X: fscaCleanZero32(float32(float64(v.X) * sf[0])),
			Y: fscaCleanZero32(float32(float64(v.Y) * sf[1])),
			Z: fscaCleanZero32(float32(float64(v.Z) * sf[2])),
		}
	}
	normFn := func(v math3d.Vec3) math3d.Vec3 {
		return math3d.Vec3{
			X: fscaCleanZero32(float32(float64(v.X) * inv[0])),
			Y: fscaCleanZero32(float32(float64(v.Y) * inv[1])),
			Z: fscaCleanZero32(float32(float64(v.Z) * inv[2])),
		}
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !fscaNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			fscaApplyScaleMesh(&p.Mesh, sf, inv)
			for li := range p.LODs {
				fscaApplyScaleMesh(&p.LODs[li].Mesh, sf, inv)
			}
			fscaTransformMorphTargets(d, pi, posFn, normFn)
		}
	}
}

func fscaApplyScaleMesh(m *render3d.Mesh, sf, inv [3]float64) {
	for i, pos := range m.Positions {
		m.Positions[i] = math3d.Vec3{
			X: fscaCleanZero32(float32(float64(pos.X) * sf[0])),
			Y: fscaCleanZero32(float32(float64(pos.Y) * sf[1])),
			Z: fscaCleanZero32(float32(float64(pos.Z) * sf[2])),
		}
	}
	for i, nrm := range m.Normals {
		m.Normals[i] = fscaNormVec3(math3d.Vec3{
			X: float32(float64(nrm.X) * inv[0]),
			Y: float32(float64(nrm.Y) * inv[1]),
			Z: float32(float64(nrm.Z) * inv[2]),
		})
	}
	for i, tan := range m.Tangents {
		t := fscaNormVec3(math3d.Vec3{
			X: float32(float64(tan.X) * sf[0]),
			Y: float32(float64(tan.Y) * sf[1]),
			Z: float32(float64(tan.Z) * sf[2]),
		})
		m.Tangents[i] = math3d.Vec4{X: t.X, Y: t.Y, Z: t.Z, W: tan.W}
	}
}

func fscaApplyTranslation(b *scenemodel.Built, trans [3]float64) {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !fscaNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			fscaApplyTranslationMesh(&p.Mesh, trans)
			for li := range p.LODs {
				fscaApplyTranslationMesh(&p.LODs[li].Mesh, trans)
			}
		}
	}
}

func fscaApplyTranslationMesh(m *render3d.Mesh, trans [3]float64) {
	for i, pos := range m.Positions {
		m.Positions[i] = math3d.Vec3{
			X: fscaCleanZero32(float32(float64(pos.X) + trans[0])),
			Y: fscaCleanZero32(float32(float64(pos.Y) + trans[1])),
			Z: fscaCleanZero32(float32(float64(pos.Z) + trans[2])),
		}
	}
}

func fscaNormalizeNormalsAndTangents(b *scenemodel.Built, needTangents map[*scenemodel.Part]bool) {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !fscaNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			n := len(m.Positions)
			if n == 0 {
				continue
			}
			for i, nrm := range m.Normals {
				m.Normals[i] = fscaNormVec3(nrm)
			}
			if needTangents[p] && len(m.UVs) == n {
				hadNormals := len(m.Normals) == n
				if !hadNormals {
					fscaRecomputeNormals(m)
				}
				_ = authorcore.GenerateGLTFAwareTangents(m)
				if !hadNormals {
					m.Normals = nil
				}
			}
		}
	}
}

func fscaRecomputeNormals(m *render3d.Mesh) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	out := make([]math3d.Vec3, n)
	if len(m.Indices) >= 3 {
		acc := make([][3]float64, n)
		for t := 0; t+2 < len(m.Indices); t += 3 {
			i0, i1, i2 := int(m.Indices[t]), int(m.Indices[t+1]), int(m.Indices[t+2])
			if i0 >= n || i1 >= n || i2 >= n {
				continue
			}
			p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
			e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
			e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
			nx := e1y*e2z - e1z*e2y
			ny := e1z*e2x - e1x*e2z
			nz := e1x*e2y - e1y*e2x
			acc[i0][0] += nx
			acc[i0][1] += ny
			acc[i0][2] += nz
			acc[i1][0] += nx
			acc[i1][1] += ny
			acc[i1][2] += nz
			acc[i2][0] += nx
			acc[i2][1] += ny
			acc[i2][2] += nz
		}
		for v := range n {
			a := acc[v]
			l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
			if l > fscaExtentEps {
				out[v] = math3d.Vec3{
					X: fscaCleanZero32(float32(a[0] / l)),
					Y: fscaCleanZero32(float32(a[1] / l)),
					Z: fscaCleanZero32(float32(a[2] / l)),
				}
			} else {
				out[v] = math3d.Vec3{Y: 1}
			}
		}
		m.Normals = out
		return
	}
	for i := 0; i+2 < n; i += 3 {
		p0, p1, p2 := m.Positions[i], m.Positions[i+1], m.Positions[i+2]
		e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
		e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
		nx := e1y*e2z - e1z*e2y
		ny := e1z*e2x - e1x*e2z
		nz := e1x*e2y - e1y*e2x
		l := math.Sqrt(nx*nx + ny*ny + nz*nz)
		fn := math3d.Vec3{Y: 1}
		if l > fscaExtentEps {
			fn = math3d.Vec3{
				X: fscaCleanZero32(float32(nx / l)),
				Y: fscaCleanZero32(float32(ny / l)),
				Z: fscaCleanZero32(float32(nz / l)),
			}
		}
		out[i], out[i+1], out[i+2] = fn, fn, fn
	}
	for i := (n / 3) * 3; i < n; i++ {
		out[i] = math3d.Vec3{Y: 1}
	}
	m.Normals = out
}

func fscaTriCount(m render3d.Mesh) int {
	if len(m.Indices) >= 3 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func fscaCountGeometry(b *scenemodel.Built) (int, int) {
	verts, tris := 0, 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !fscaNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			verts += len(m.Positions)
			tris += fscaTriCount(m)
		}
	}
	return verts, tris
}

func fscaSanitizeSlug(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return strings.Trim(b.String(), "_-")
}

func fscaWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-fitscale-*.tmp")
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
