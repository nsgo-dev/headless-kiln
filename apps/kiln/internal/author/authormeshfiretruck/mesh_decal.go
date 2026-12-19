package authormeshfiretruck

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mdclDefaultWidth        = 1.0
	mdclDefaultHeight       = 1.0
	mdclDefaultDepth        = 1.0
	mdclDefaultOffset       = 0.003
	mdclDefaultMaxAngle     = 80.0
	mdclDefaultMaterialName = "decal"
	mdclDefaultColor        = "#ffffff"

	mdclEps     = 1e-12
	mdclClipEps = 1e-9
	mdclVertEps = 1e-7
)

// MeshDecalOptions configures ProjectMeshDecalBuilt and ProjectMeshDecalGLB for
// projecting a surface-conforming decal mesh onto target geometry.
type MeshDecalOptions struct {
	// Origin is the world-space center of the decal projection box (default 0,0,0).
	Origin [3]float64
	// Direction is the world-space projection ray direction (default 0,-1,0;
	// normalized automatically).
	Direction [3]float64
	// Width, Height, Depth are the decal projection box extents in local
	// (right, up, forward) frame (defaults 1, 1, 1; all must be > 0).
	Width  float64
	Height float64
	Depth  float64
	// RollDeg rotates the decal in-plane around Direction in degrees (default 0).
	RollDeg float64
	// Offset pushes projected vertices outward along their clipped surface
	// normals in metres to prevent Z-fighting (default 0.003, must be >= 0).
	Offset float64
	// MaxAngle rejects surface triangles whose face normal angle against
	// -Direction exceeds MaxAngle degrees (default 80, in (0, 180]).
	MaxAngle float64
	// MaterialName is the material and submesh name assigned to the decal
	// (default "decal").
	MaterialName string
	// Color is the sRGB hex base color (#RRGGBB) for the decal material
	// (default "#ffffff").
	Color string
	// IncludeSurface retains the original surface mesh alongside the projected
	// decal submesh when true (default false).
	IncludeSurface bool
}

// DefaultMeshDecalOptions returns the default options for ProjectMeshDecalBuilt
// and ProjectMeshDecalGLB.
func DefaultMeshDecalOptions() MeshDecalOptions {
	return MeshDecalOptions{
		Origin:         [3]float64{0, 0, 0},
		Direction:      [3]float64{0, -1, 0},
		Width:          mdclDefaultWidth,
		Height:         mdclDefaultHeight,
		Depth:          mdclDefaultDepth,
		RollDeg:        0,
		Offset:         mdclDefaultOffset,
		MaxAngle:       mdclDefaultMaxAngle,
		MaterialName:   mdclDefaultMaterialName,
		Color:          mdclDefaultColor,
		IncludeSurface: false,
	}
}

// ParseMeshDecalVec3 parses a comma-separated "x,y,z" 3D vector string.
func ParseMeshDecalVec3(s string) ([3]float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 3 {
		return [3]float64{}, fmt.Errorf("meshdecal: vector must be \"x,y,z\", got %q", s)
	}
	var v [3]float64
	for i := range 3 {
		val, err := strconv.ParseFloat(strings.TrimSpace(parts[i]), 64)
		if err != nil || !mdclIsFinite(val) {
			return [3]float64{}, fmt.Errorf("meshdecal: invalid vector component %q in %q", parts[i], s)
		}
		v[i] = val
	}
	return v, nil
}

// ParseMeshDecalColor parses an sRGB "#RRGGBB" hex string into linear RGBA.
func ParseMeshDecalColor(s string) (math3d.Vec4, error) {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) != 7 || trimmed[0] != '#' {
		return math3d.Vec4{}, fmt.Errorf("meshdecal: color must be '#RRGGBB', got %q", s)
	}
	v, err := strconv.ParseUint(trimmed[1:], 16, 32)
	if err != nil {
		return math3d.Vec4{}, fmt.Errorf("meshdecal: color must be '#RRGGBB', got %q", s)
	}
	return math3d.Vec4{
		X: mdclSRGBToLinear(uint8(v >> 16)),
		Y: mdclSRGBToLinear(uint8(v >> 8)),
		Z: mdclSRGBToLinear(uint8(v)),
		W: 1,
	}, nil
}

// MeshDecalReport summarizes a ProjectMeshDecalBuilt or ProjectMeshDecalGLB run.
type MeshDecalReport struct {
	Input            string `json:"input,omitempty"`
	Output           string `json:"output,omitempty"`
	SurfaceTriangles int    `json:"surfaceTriangles"`
	DecalTriangles   int    `json:"decalTriangles"`
	DecalVertices    int    `json:"decalVertices"`
	// ClippedTriangles is the number of surface triangles that survived angle
	// filtering and box clipping to contribute to the projected decal.
	ClippedTriangles int        `json:"clippedTriangles"`
	RejectedAngle    int        `json:"rejectedAngle"`
	Width            float64    `json:"width"`
	Height           float64    `json:"height"`
	Depth            float64    `json:"depth"`
	Offset           float64    `json:"offset"`
	IncludeSurface   bool       `json:"includeSurface"`
	BoundsMin        [3]float64 `json:"boundsMin,omitempty"`
	BoundsMax        [3]float64 `json:"boundsMax,omitempty"`
}

type mdclBasis struct {
	origin [3]float64
	right  [3]float64
	up     [3]float64
	fwd    [3]float64
}

type mdclPolyVert struct {
	local [3]float64
	norm  [3]float64
}

func mdclNormalizeOptions(o *MeshDecalOptions) (mdclBasis, math3d.Vec4, error) {
	for i, c := range o.Origin {
		if !mdclIsFinite(c) {
			return mdclBasis{}, math3d.Vec4{}, fmt.Errorf("meshdecal: origin[%d] must be finite, got %v", i, c)
		}
	}
	for i, c := range o.Direction {
		if !mdclIsFinite(c) {
			return mdclBasis{}, math3d.Vec4{}, fmt.Errorf("meshdecal: direction[%d] must be finite, got %v", i, c)
		}
	}
	dirLen := mdclVecLen(o.Direction)
	if dirLen <= mdclEps {
		return mdclBasis{}, math3d.Vec4{}, errors.New("meshdecal: direction must be non-zero")
	}
	fwd := mdclCleanVec3([3]float64{
		o.Direction[0] / dirLen,
		o.Direction[1] / dirLen,
		o.Direction[2] / dirLen,
	})
	o.Direction = fwd

	if !mdclIsFinite(o.Width) || o.Width <= 0 {
		return mdclBasis{}, math3d.Vec4{}, fmt.Errorf("meshdecal: width must be finite and > 0, got %v", o.Width)
	}
	if !mdclIsFinite(o.Height) || o.Height <= 0 {
		return mdclBasis{}, math3d.Vec4{}, fmt.Errorf("meshdecal: height must be finite and > 0, got %v", o.Height)
	}
	if !mdclIsFinite(o.Depth) || o.Depth <= 0 {
		return mdclBasis{}, math3d.Vec4{}, fmt.Errorf("meshdecal: depth must be finite and > 0, got %v", o.Depth)
	}
	if !mdclIsFinite(o.RollDeg) {
		return mdclBasis{}, math3d.Vec4{}, fmt.Errorf("meshdecal: roll must be finite, got %v", o.RollDeg)
	}
	if !mdclIsFinite(o.Offset) || o.Offset < 0 {
		return mdclBasis{}, math3d.Vec4{}, fmt.Errorf("meshdecal: offset must be finite and >= 0, got %v", o.Offset)
	}
	if !mdclIsFinite(o.MaxAngle) || o.MaxAngle <= 0 || o.MaxAngle > 180 {
		return mdclBasis{}, math3d.Vec4{}, fmt.Errorf("meshdecal: max-angle must be in (0, 180], got %v", o.MaxAngle)
	}

	o.MaterialName = strings.TrimSpace(o.MaterialName)
	if o.MaterialName == "" {
		o.MaterialName = mdclDefaultMaterialName
	}

	o.Color = strings.TrimSpace(o.Color)
	if o.Color == "" {
		o.Color = mdclDefaultColor
	}
	col, err := ParseMeshDecalColor(o.Color)
	if err != nil {
		return mdclBasis{}, math3d.Vec4{}, err
	}

	basis := mdclBuildBasis(o.Origin, fwd, o.RollDeg)
	return basis, col, nil
}

// mdclBuildBasis builds an orthonormal frame (right, up, fwd) rotated in-plane
// around fwd by rollDeg. right x up = -fwd (standard OpenGL/glTF camera frame).
func mdclBuildBasis(origin, fwd [3]float64, rollDeg float64) mdclBasis {
	ref := [3]float64{0, 1, 0}
	if math.Abs(fwd[1]) >= 0.999 {
		ref = [3]float64{0, 0, -1}
	}
	right0 := mdclVecNorm(mdclVecCross(fwd, ref))
	up0 := mdclVecNorm(mdclVecCross(right0, fwd))

	rad := rollDeg * math.Pi / 180.0
	c := math.Cos(rad)
	s := math.Sin(rad)

	right := mdclCleanVec3([3]float64{
		c*right0[0] + s*up0[0],
		c*right0[1] + s*up0[1],
		c*right0[2] + s*up0[2],
	})
	up := mdclCleanVec3([3]float64{
		-s*right0[0] + c*up0[0],
		-s*right0[1] + c*up0[1],
		-s*right0[2] + c*up0[2],
	})

	return mdclBasis{
		origin: origin,
		right:  right,
		up:     up,
		fwd:    fwd,
	}
}

// ProjectMeshDecalBuilt projects a surface-conforming decal mesh onto all
// visible drawable geometry in b, replacing b's scene with the decal mesh or
// appending it as a submesh when opts.IncludeSurface is true.
func ProjectMeshDecalBuilt(b *scenemodel.Built, opts MeshDecalOptions) (MeshDecalReport, error) {
	if b == nil {
		return MeshDecalReport{}, errors.New("meshdecal: nil built scene")
	}
	basis, decalColor, err := mdclNormalizeOptions(&opts)
	if err != nil {
		return MeshDecalReport{}, err
	}

	halfW := opts.Width * 0.5
	halfH := opts.Height * 0.5
	halfD := opts.Depth * 0.5
	minCos := math.Cos(opts.MaxAngle * math.Pi / 180.0)
	negFwd := [3]float64{-basis.fwd[0], -basis.fwd[1], -basis.fwd[2]}

	rep := MeshDecalReport{
		Width:          mdclCleanZero(opts.Width),
		Height:         mdclCleanZero(opts.Height),
		Depth:          mdclCleanZero(opts.Depth),
		Offset:         mdclCleanZero(opts.Offset),
		IncludeSurface: opts.IncludeSurface,
	}

	var (
		outPositions []math3d.Vec3
		outNormals   []math3d.Vec3
		outUVs       []math3d.Vec2
		outIndices   []uint32
		boundsMin    [3]float64
		boundsMax    [3]float64
		hasBounds    bool
	)

	ident := math3d.Mat4Identity()
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mdclNodeVisible(d.Node) {
			continue
		}

		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		normMat := mdclNormalMatrix(wm, isIdent)

		for pi := range d.Parts {
			mesh := d.Parts[pi].Mesh
			nPos := len(mesh.Positions)
			if nPos < 3 {
				continue
			}
			hasNorms := len(mesh.Normals) == nPos

			triCount := len(mesh.Indices) / 3
			indexed := len(mesh.Indices) >= 3
			if !indexed {
				triCount = nPos / 3
			}

			for ti := range triCount {
				var i0, i1, i2 int
				if indexed {
					i0 = int(mesh.Indices[ti*3])
					i1 = int(mesh.Indices[ti*3+1])
					i2 = int(mesh.Indices[ti*3+2])
				} else {
					i0, i1, i2 = ti*3, ti*3+1, ti*3+2
				}
				if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= nPos || i1 >= nPos || i2 >= nPos {
					continue
				}

				wp0 := mdclTransformPoint(mesh.Positions[i0], wm, isIdent)
				wp1 := mdclTransformPoint(mesh.Positions[i1], wm, isIdent)
				wp2 := mdclTransformPoint(mesh.Positions[i2], wm, isIdent)

				e1 := mdclVecSub(wp1, wp0)
				e2 := mdclVecSub(wp2, wp0)
				cross := mdclVecCross(e1, e2)
				area2 := mdclVecLen(cross)
				if area2 <= mdclEps {
					continue
				}
				faceNormal := [3]float64{cross[0] / area2, cross[1] / area2, cross[2] / area2}
				rep.SurfaceTriangles++

				// Reject back-facing or steep triangles exceeding MaxAngle against -Direction.
				if mdclVecDot(faceNormal, negFwd) < minCos-1e-12 {
					rep.RejectedAngle++
					continue
				}

				wn0 := faceNormal
				wn1 := faceNormal
				wn2 := faceNormal
				if hasNorms {
					wn0 = mdclTransformNormal(mesh.Normals[i0], normMat, isIdent, faceNormal)
					wn1 = mdclTransformNormal(mesh.Normals[i1], normMat, isIdent, faceNormal)
					wn2 = mdclTransformNormal(mesh.Normals[i2], normMat, isIdent, faceNormal)
				}

				l0 := mdclWorldToLocal(wp0, basis)
				l1 := mdclWorldToLocal(wp1, basis)
				l2 := mdclWorldToLocal(wp2, basis)

				// Fast local-space AABB reject against [-halfW, halfW] x [-halfH, halfH] x [-halfD, halfD].
				if (l0[0] < -halfW-mdclClipEps && l1[0] < -halfW-mdclClipEps && l2[0] < -halfW-mdclClipEps) ||
					(l0[0] > halfW+mdclClipEps && l1[0] > halfW+mdclClipEps && l2[0] > halfW+mdclClipEps) ||
					(l0[1] < -halfH-mdclClipEps && l1[1] < -halfH-mdclClipEps && l2[1] < -halfH-mdclClipEps) ||
					(l0[1] > halfH+mdclClipEps && l1[1] > halfH+mdclClipEps && l2[1] > halfH+mdclClipEps) ||
					(l0[2] < -halfD-mdclClipEps && l1[2] < -halfD-mdclClipEps && l2[2] < -halfD-mdclClipEps) ||
					(l0[2] > halfD+mdclClipEps && l1[2] > halfD+mdclClipEps && l2[2] > halfD+mdclClipEps) {
					continue
				}

				poly := []mdclPolyVert{
					{local: l0, norm: wn0},
					{local: l1, norm: wn1},
					{local: l2, norm: wn2},
				}
				poly = mdclClipPolygonToBox(poly, halfW, halfH, halfD, faceNormal)
				poly = mdclDedupePolyVerts(poly)
				if len(poly) < 3 {
					continue
				}

				// Emit vertices for this clipped convex polygon and fan-triangulate.
				baseIdx := uint32(len(outPositions))
				polyWorld := make([][3]float64, len(poly))
				polyUV := make([][2]float64, len(poly))
				polyNorm := make([][3]float64, len(poly))

				for vi, pv := range poly {
					lx := mdclClamp(pv.local[0], -halfW, halfW)
					ly := mdclClamp(pv.local[1], -halfH, halfH)
					lz := mdclClamp(pv.local[2], -halfD, halfD)

					n := mdclVecNormFallback(pv.norm, faceNormal)
					wp := mdclLocalToWorld([3]float64{lx, ly, lz}, basis)
					wp = [3]float64{
						wp[0] + n[0]*opts.Offset,
						wp[1] + n[1]*opts.Offset,
						wp[2] + n[2]*opts.Offset,
					}
					u := mdclClamp(lx/opts.Width+0.5, 0, 1)
					v := mdclClamp(0.5-ly/opts.Height, 0, 1)

					polyWorld[vi] = wp
					polyUV[vi] = [2]float64{u, v}
					polyNorm[vi] = n
				}

				// Verify at least one non-degenerate fan triangle before committing vertices.
				var fanTris [][3]int
				for i := 1; i+1 < len(poly); i++ {
					a := polyWorld[0]
					bb := polyWorld[i]
					c := polyWorld[i+1]
					triArea2 := mdclVecLen(mdclVecCross(mdclVecSub(bb, a), mdclVecSub(c, a)))
					if triArea2 <= mdclEps {
						continue
					}
					fanTris = append(fanTris, [3]int{0, i, i + 1})
				}
				if len(fanTris) == 0 {
					continue
				}

				rep.ClippedTriangles++
				for vi := range poly {
					wp := polyWorld[vi]
					n := polyNorm[vi]
					uv := polyUV[vi]
					outPositions = append(outPositions, math3d.Vec3{
						X: float32(wp[0]),
						Y: float32(wp[1]),
						Z: float32(wp[2]),
					})
					outNormals = append(outNormals, math3d.Vec3{
						X: float32(n[0]),
						Y: float32(n[1]),
						Z: float32(n[2]),
					})
					outUVs = append(outUVs, math3d.Vec2{
						X: float32(uv[0]),
						Y: float32(uv[1]),
					})
					mdclIncludeBounds(wp, &boundsMin, &boundsMax, &hasBounds)
				}
				for _, ft := range fanTris {
					outIndices = append(outIndices,
						baseIdx+uint32(ft[0]),
						baseIdx+uint32(ft[1]),
						baseIdx+uint32(ft[2]),
					)
				}
			}
		}
	}

	rep.DecalVertices = len(outPositions)
	rep.DecalTriangles = len(outIndices) / 3
	if hasBounds {
		rep.BoundsMin = mdclCleanVec3(boundsMin)
		rep.BoundsMax = mdclCleanVec3(boundsMax)
	}

	decalMat := scenemodel.Material{
		Name:      opts.MaterialName,
		BaseColor: decalColor,
		Roughness: 0.7,
		Metallic:  0.0,
	}

	if !opts.IncludeSurface {
		root := scene3d.NewNode("main")
		b.Layers = map[string]*scene3d.Node{"main": root}
		b.Objects = map[string]*scene3d.Node{}
		b.Drawables = nil
		b.Meshes = 0
		b.Materials = 0

		if rep.DecalTriangles > 0 {
			node := scene3d.NewNode(opts.MaterialName)
			if err := root.AddChild(node); err != nil {
				return MeshDecalReport{}, fmt.Errorf("meshdecal: build scene graph: %w", err)
			}
			part := scenemodel.Part{
				Mesh: render3d.Mesh{
					Positions: outPositions,
					Normals:   outNormals,
					UVs:       outUVs,
					Indices:   outIndices,
				},
				MeshID:     0,
				MaterialID: 0,
				Material:   decalMat,
			}
			b.Objects[opts.MaterialName] = node
			b.Drawables = []*scenemodel.Drawable{{
				Node:   node,
				Object: opts.MaterialName,
				Parts:  []scenemodel.Part{part},
			}}
			b.Meshes = 1
			b.Materials = 1
		}
		return rep, nil
	}

	// IncludeSurface == true: preserve existing surface and append decal drawable.
	if rep.DecalTriangles > 0 {
		if b.Layers == nil {
			b.Layers = map[string]*scene3d.Node{}
		}
		if b.Objects == nil {
			b.Objects = map[string]*scene3d.Node{}
		}
		root := b.Layers["main"]
		if root == nil {
			for _, l := range b.Layers {
				if l != nil {
					root = l
					break
				}
			}
		}
		if root == nil {
			root = scene3d.NewNode("main")
			b.Layers["main"] = root
		}

		objName := mdclUniqueObjectName(opts.MaterialName, b.Objects)
		node := scene3d.NewNode(objName)
		if err := root.AddChild(node); err != nil {
			return MeshDecalReport{}, fmt.Errorf("meshdecal: attach decal node: %w", err)
		}
		part := scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: outPositions,
				Normals:   outNormals,
				UVs:       outUVs,
				Indices:   outIndices,
			},
			MeshID:     uint32(b.Meshes),
			MaterialID: uint32(b.Materials),
			Material:   decalMat,
		}
		b.Objects[objName] = node
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{
			Node:   node,
			Object: objName,
			Parts:  []scenemodel.Part{part},
		})
		b.Meshes++
		b.Materials++
	}

	return rep, nil
}

// ProjectMeshDecalGLB loads surfacePath, projects a surface-conforming decal
// mesh using opts, and writes the resulting GLB atomically to outPath.
func ProjectMeshDecalGLB(surfacePath, outPath string, opts MeshDecalOptions) (MeshDecalReport, error) {
	if strings.TrimSpace(surfacePath) == "" {
		return MeshDecalReport{}, errors.New("meshdecal: input surface path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshDecalReport{}, errors.New("meshdecal: output path is required")
	}
	if _, _, err := mdclNormalizeOptions(&opts); err != nil {
		return MeshDecalReport{}, err
	}

	absIn, err := filepath.Abs(surfacePath)
	if err != nil {
		return MeshDecalReport{}, fmt.Errorf("meshdecal: resolve %s: %w", surfacePath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshDecalReport{}, fmt.Errorf("meshdecal: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshDecalReport{}, fmt.Errorf("meshdecal: load %s: %w", surfacePath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshDecalReport{}, fmt.Errorf("meshdecal: load %s: %s", surfacePath, d.Message)
			}
		}
		return MeshDecalReport{}, fmt.Errorf("meshdecal: load %s: empty scene", surfacePath)
	}

	var modelAnims []scenemodel.GLBAnimation
	if opts.IncludeSurface {
		clips, _ := scenefbx.ModelClips(sc.Built, 30)
		for _, mc := range clips {
			modelAnims = append(modelAnims, mc.Animation)
		}
	}

	rep, err := ProjectMeshDecalBuilt(sc.Built, opts)
	if err != nil {
		return MeshDecalReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshDecalReport{}, fmt.Errorf("meshdecal: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshDecalReport{}, fmt.Errorf("meshdecal: mkdir: %w", err)
	}
	if err := mdclWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshDecalReport{}, fmt.Errorf("meshdecal: write %s: %w", outPath, err)
	}

	rep.Input = surfacePath
	rep.Output = outPath
	return rep, nil
}

// --- 6-plane Sutherland-Hodgman box clipper ---

func mdclClipPolygonToBox(poly []mdclPolyVert, halfW, halfH, halfD float64, fallbackNorm [3]float64) []mdclPolyVert {
	type clipPlane struct {
		axis int
		sign float64 // +1 for coord >= -limit, -1 for coord <= +limit
		lim  float64
	}
	planes := [6]clipPlane{
		{axis: 0, sign: +1, lim: halfW}, // x + halfW >= 0
		{axis: 0, sign: -1, lim: halfW}, // halfW - x >= 0
		{axis: 1, sign: +1, lim: halfH}, // y + halfH >= 0
		{axis: 1, sign: -1, lim: halfH}, // halfH - y >= 0
		{axis: 2, sign: +1, lim: halfD}, // z + halfD >= 0
		{axis: 2, sign: -1, lim: halfD}, // halfD - z >= 0
	}

	cur := poly
	for _, pl := range planes {
		if len(cur) < 3 {
			return nil
		}
		cur = mdclClipPolygonAgainstPlane(cur, pl.axis, pl.sign, pl.lim, fallbackNorm)
	}
	return cur
}

func mdclClipPolygonAgainstPlane(poly []mdclPolyVert, axis int, sign, lim float64, fallbackNorm [3]float64) []mdclPolyVert {
	n := len(poly)
	if n < 3 {
		return nil
	}
	out := make([]mdclPolyVert, 0, n+2)

	dist := func(v mdclPolyVert) float64 {
		return sign*v.local[axis] + lim
	}

	prev := poly[n-1]
	dPrev := dist(prev)
	prevIn := dPrev >= -mdclClipEps

	for i := range n {
		cur := poly[i]
		dCur := dist(cur)
		curIn := dCur >= -mdclClipEps

		if curIn {
			if !prevIn {
				out = append(out, mdclIntersectEdge(prev, cur, dPrev, dCur, axis, sign, lim, fallbackNorm))
			}
			out = append(out, cur)
		} else if prevIn {
			out = append(out, mdclIntersectEdge(prev, cur, dPrev, dCur, axis, sign, lim, fallbackNorm))
		}

		prev = cur
		dPrev = dCur
		prevIn = curIn
	}
	return out
}

func mdclIntersectEdge(a, b mdclPolyVert, dA, dB float64, axis int, sign, lim float64, fallbackNorm [3]float64) mdclPolyVert {
	denom := dA - dB
	t := 0.5
	if math.Abs(denom) > mdclEps {
		t = mdclClamp(dA/denom, 0, 1)
	}
	loc := [3]float64{
		a.local[0] + t*(b.local[0]-a.local[0]),
		a.local[1] + t*(b.local[1]-a.local[1]),
		a.local[2] + t*(b.local[2]-a.local[2]),
	}
	// Snap the clipped axis coordinate exactly onto the box plane.
	loc[axis] = -sign * lim

	nrm := [3]float64{
		a.norm[0] + t*(b.norm[0]-a.norm[0]),
		a.norm[1] + t*(b.norm[1]-a.norm[1]),
		a.norm[2] + t*(b.norm[2]-a.norm[2]),
	}
	return mdclPolyVert{
		local: loc,
		norm:  mdclVecNormFallback(nrm, fallbackNorm),
	}
}

func mdclDedupePolyVerts(poly []mdclPolyVert) []mdclPolyVert {
	if len(poly) == 0 {
		return nil
	}
	out := make([]mdclPolyVert, 0, len(poly))
	for _, v := range poly {
		if len(out) > 0 && mdclVecLen(mdclVecSub(v.local, out[len(out)-1].local)) <= mdclVertEps {
			continue
		}
		out = append(out, v)
	}
	for len(out) > 1 && mdclVecLen(mdclVecSub(out[len(out)-1].local, out[0].local)) <= mdclVertEps {
		out = out[:len(out)-1]
	}
	return out
}

// --- Coordinate & math helpers ---

func mdclWorldToLocal(p [3]float64, b mdclBasis) [3]float64 {
	rel := mdclVecSub(p, b.origin)
	return [3]float64{
		mdclVecDot(rel, b.right),
		mdclVecDot(rel, b.up),
		mdclVecDot(rel, b.fwd),
	}
}

func mdclLocalToWorld(l [3]float64, b mdclBasis) [3]float64 {
	return [3]float64{
		b.origin[0] + b.right[0]*l[0] + b.up[0]*l[1] + b.fwd[0]*l[2],
		b.origin[1] + b.right[1]*l[0] + b.up[1]*l[1] + b.fwd[1]*l[2],
		b.origin[2] + b.right[2]*l[0] + b.up[2]*l[1] + b.fwd[2]*l[2],
	}
}

func mdclTransformPoint(p math3d.Vec3, wm math3d.Mat4, isIdent bool) [3]float64 {
	if !isIdent {
		p = wm.TransformPoint(p)
	}
	return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
}

// mdclNormalMatrix computes the inverse-transpose of the upper 3x3 of wm for
// transforming normals under non-uniform scales.
func mdclNormalMatrix(wm math3d.Mat4, isIdent bool) [9]float64 {
	if isIdent {
		return [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}
	}
	m3 := wm.Mat3()
	// Mat3 is column-major: columns are (0,1,2), (3,4,5), (6,7,8).
	a00, a10, a20 := float64(m3[0]), float64(m3[1]), float64(m3[2])
	a01, a11, a21 := float64(m3[3]), float64(m3[4]), float64(m3[5])
	a02, a12, a22 := float64(m3[6]), float64(m3[7]), float64(m3[8])

	// Cofactors of M (which equal det(M) * (M^-1)^T in column-major layout).
	c00 := a11*a22 - a12*a21
	c10 := -(a01*a22 - a02*a21)
	c20 := a01*a12 - a02*a11

	c01 := -(a10*a22 - a12*a20)
	c11 := a00*a22 - a02*a20
	c21 := -(a00*a12 - a02*a10)

	c02 := a10*a21 - a11*a20
	c12 := -(a00*a21 - a01*a20)
	c22 := a00*a11 - a01*a10

	det := a00*c00 + a01*c01 + a02*c02
	if math.Abs(det) <= mdclEps {
		return [9]float64{a00, a10, a20, a01, a11, a21, a02, a12, a22}
	}
	invDet := 1.0 / det
	return [9]float64{
		c00 * invDet, c10 * invDet, c20 * invDet,
		c01 * invDet, c11 * invDet, c21 * invDet,
		c02 * invDet, c12 * invDet, c22 * invDet,
	}
}

func mdclTransformNormal(n math3d.Vec3, nm [9]float64, isIdent bool, fallback [3]float64) [3]float64 {
	nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
	if !isIdent {
		tx := nm[0]*nx + nm[3]*ny + nm[6]*nz
		ty := nm[1]*nx + nm[4]*ny + nm[7]*nz
		tz := nm[2]*nx + nm[5]*ny + nm[8]*nz
		nx, ny, nz = tx, ty, tz
	}
	return mdclVecNormFallback([3]float64{nx, ny, nz}, fallback)
}

func mdclNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mdclUniqueObjectName(base string, existing map[string]*scene3d.Node) string {
	if _, taken := existing[base]; !taken {
		return base
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s_%d", base, i)
		if _, taken := existing[cand]; !taken {
			return cand
		}
	}
}

func mdclSRGBToLinear(c uint8) float32 {
	s := float64(c) / 255.0
	if s <= 0.04045 {
		return float32(s / 12.92)
	}
	return float32(math.Pow((s+0.055)/1.055, 2.4))
}

func mdclIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mdclClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mdclCleanZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mdclCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mdclCleanZero(v[0]), mdclCleanZero(v[1]), mdclCleanZero(v[2])}
}

func mdclVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mdclVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mdclVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mdclVecLen(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mdclVecNorm(v [3]float64) [3]float64 {
	l := mdclVecLen(v)
	if l <= mdclEps {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mdclVecNormFallback(v, fallback [3]float64) [3]float64 {
	l := mdclVecLen(v)
	if l <= mdclEps {
		return fallback
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mdclIncludeBounds(p [3]float64, minB, maxB *[3]float64, has *bool) {
	if !*has {
		*minB = p
		*maxB = p
		*has = true
		return
	}
	for i := range 3 {
		if p[i] < minB[i] {
			minB[i] = p[i]
		}
		if p[i] > maxB[i] {
			maxB[i] = p[i]
		}
	}
}

func mdclWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshdecal-*.tmp")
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
