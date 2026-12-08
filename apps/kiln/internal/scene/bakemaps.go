package scene

import (
	"errors"
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// BakeMapSet selects which texture maps BakeMaps bakes onto the low-poly UV atlas.
type BakeMapSet struct {
	Normal       bool
	ObjectNormal bool
	AO           bool
	Curvature    bool
	Height       bool
	BaseColor    bool
	ORM          bool
}

// DefaultBakeMaps is the default map set baked by kiln bakemaps: tangent-space normal, AO, packed ORM, and base color.
var DefaultBakeMaps = BakeMapSet{
	Normal:    true,
	AO:        true,
	ORM:       true,
	BaseColor: true,
}

// AllBakeMaps enables every supported map type.
var AllBakeMaps = BakeMapSet{
	Normal:       true,
	ObjectNormal: true,
	AO:           true,
	Curvature:    true,
	Height:       true,
	BaseColor:    true,
	ORM:          true,
}

// ParseBakeMaps parses a comma-separated list of map names (normal, object-normal, ao, curvature, height, basecolor, orm, or all).
// An empty specification returns DefaultBakeMaps.
func ParseBakeMaps(spec string) (BakeMapSet, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return DefaultBakeMaps, nil
	}
	var set BakeMapSet
	anySet := false
	for _, raw := range strings.Split(spec, ",") {
		tok := strings.ToLower(strings.TrimSpace(raw))
		if tok == "" {
			continue
		}
		anySet = true
		switch tok {
		case "all":
			set = AllBakeMaps
		case "normal":
			set.Normal = true
		case "object-normal", "object_normal":
			set.ObjectNormal = true
		case "ao":
			set.AO = true
		case "curvature", "cavity":
			set.Curvature = true
		case "height", "displacement":
			set.Height = true
		case "basecolor", "base-color", "albedo", "color":
			set.BaseColor = true
		case "orm":
			set.ORM = true
		default:
			return BakeMapSet{}, fmt.Errorf("unknown bake map %q (valid: normal, object-normal, ao, curvature, height, basecolor, orm, all)", raw)
		}
	}
	if !anySet {
		return DefaultBakeMaps, nil
	}
	return set, nil
}

// Names returns the enabled map names in canonical deterministic order.
func (s BakeMapSet) Names() []string {
	var out []string
	if s.Normal {
		out = append(out, "normal")
	}
	if s.ObjectNormal {
		out = append(out, "object-normal")
	}
	if s.AO {
		out = append(out, "ao")
	}
	if s.Curvature {
		out = append(out, "curvature")
	}
	if s.Height {
		out = append(out, "height")
	}
	if s.BaseColor {
		out = append(out, "basecolor")
	}
	if s.ORM {
		out = append(out, "orm")
	}
	return out
}

// Any reports whether at least one map is enabled.
func (s BakeMapSet) Any() bool {
	return s.Normal || s.ObjectNormal || s.AO || s.Curvature || s.Height || s.BaseColor || s.ORM
}

// BakeMapsOptions configures BakeMaps.
type BakeMapsOptions struct {
	// Size is the texture width and height in texels (power of two in 64..2048; default 1024).
	Size int
	// Maps selects which PBR maps to bake (zero value uses DefaultBakeMaps).
	Maps BakeMapSet
	// AA is the anti-aliasing sample count per texel: 1, 2, or 4 (default 1).
	AA int
	// CageOffset is the outward ray origin offset along smoothed low-poly normals in metres (<= 0 auto-computes 2% of high-poly bounding-box diagonal).
	CageOffset float64
	// MaxRayDist is the maximum inward ray search distance beyond the low-poly surface in metres (<= 0 auto-computes max(2*CageOffset, 5% of diagonal)).
	MaxRayDist float64
	// AOSamples is the deterministic cosine-weighted hemisphere ray count per texel for AO (default 32).
	AOSamples int
	// AODistance is the maximum AO ray length in metres (<= 0 auto-computes 15% of diagonal).
	AODistance float64
	// AOStrength is the glTF occlusionTexture.strength in [0, 1] (<= 0 defaults to 1.0).
	AOStrength float64
	// Name is the base texture name prefix (default "baked").
	Name string
}

// BakeMapsResult reports baking metrics and holds the baked 8-bit images.
type BakeMapsResult struct {
	HighTriangles int                     `json:"highTriangles"`
	LowTriangles  int                     `json:"lowTriangles"`
	Size          int                     `json:"size"`
	Maps          []string                `json:"maps"`
	UVCoverage    float64                 `json:"uvCoverage"`
	RayHitRate    float64                 `json:"rayHitRate"`
	Misses        int                     `json:"misses"`
	Covered       int                     `json:"-"`
	CageOffset    float64                 `json:"cageOffset"`
	MaxRayDist    float64                 `json:"maxRayDist"`
	MeanAO        float64                 `json:"meanAO,omitempty"`
	Images        map[string]*image.NRGBA `json:"-"`
}

// IsValidBakeSize reports whether size is a power of two between 64 and 2048 inclusive.
func IsValidBakeSize(size int) bool {
	return size >= 64 && size <= 2048 && (size&(size-1)) == 0
}

// CountVisibleTriangles counts triangles across all visible drawables in b.
func CountVisibleTriangles(b *scenemodel.Built) int {
	if b == nil {
		return 0
	}
	total := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			if len(m.Indices) >= 3 {
				total += len(m.Indices) / 3
			} else {
				total += len(m.Positions) / 3
			}
		}
	}
	return total
}

// BuildAutoLowPoly merges all visible triangles of high in world space into a single unified mesh,
// optionally runs QEM decimation (via targetTris or decimateRatio), and unwraps non-overlapping UV
// charts packed for atlasSize. The resulting scene has one drawable and one part sharing a single UV atlas.
func BuildAutoLowPoly(high *scenemodel.Built, name string, targetTris int, decimateRatio float32, atlasSize int) (*Scene, MeshProcessReport, error) {
	if high == nil {
		return nil, MeshProcessReport{}, errors.New("auto low-poly: nil high-poly scene")
	}
	if name == "" {
		name = "baked"
	}
	var merged render3d.Mesh
	for _, d := range high.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		world := d.Node.WorldMatrix()
		nMat, hasNMat := worldNormalMatrix(world)
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			nVerts := len(m.Positions)
			if nVerts == 0 {
				continue
			}
			base := uint32(len(merged.Positions))
			hasNorm := len(m.Normals) == nVerts
			for i, p := range m.Positions {
				merged.Positions = append(merged.Positions, world.TransformPoint(p))
				var n math3d.Vec3
				if hasNorm {
					nv := [3]float64{float64(m.Normals[i].X), float64(m.Normals[i].Y), float64(m.Normals[i].Z)}
					if hasNMat {
						nv = mulMat3Vec(nMat, nv)
					}
					u := unit3(nv)
					n = math3d.Vec3{X: float32(u[0]), Y: float32(u[1]), Z: float32(u[2])}
				} else {
					n = math3d.Vec3{Y: 1}
				}
				merged.Normals = append(merged.Normals, n)
			}
			if len(m.Indices) >= 3 {
				for _, idx := range m.Indices {
					merged.Indices = append(merged.Indices, base+idx)
				}
			} else {
				for i := range nVerts / 3 * 3 {
					merged.Indices = append(merged.Indices, base+uint32(i))
				}
			}
		}
	}
	if len(merged.Indices) < 3 {
		return nil, MeshProcessReport{}, errors.New("auto low-poly: high-poly scene has no visible triangles")
	}

	root := scene3d.NewNode("main")
	objNode := scene3d.NewNode(name)
	_ = root.AddChild(objNode)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: objNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   objNode,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh:   merged,
				MeshID: 0,
				Material: scenemodel.Material{
					BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
					Roughness: 0.5,
					Metallic:  0,
				},
				MaterialID: 0,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}

	if atlasSize <= 0 {
		atlasSize = 1024
	}
	curTris := len(merged.Indices) / 3
	procOpts := MeshProcessOptions{
		UnwrapUV:        true,
		UnwrapAtlasSize: atlasSize,
		UnwrapAtlasMax:  max(atlasSize, 2048),
	}
	if targetTris > 0 && targetTris < curTris {
		procOpts.TargetTriangles = targetTris
	} else if decimateRatio > 0 && decimateRatio < 1 {
		procOpts.DecimateRatio = decimateRatio
	}
	rep, err := ApplyMeshModifiers(b, procOpts)
	if err != nil {
		return nil, rep, fmt.Errorf("auto low-poly: %w", err)
	}
	// Keep MeshIDs 0-based (0..N-1) and b.Meshes in sync for render.NewSession.
	b.Drawables[0].Parts[0].MeshID = 0
	b.Meshes = 1
	return &Scene{Path: name + ".glb", Built: b}, rep, nil
}

// BakeMaps projects high-poly geometry, normals, materials, AO, curvature, and height onto low's UV atlas,
// binds the baked PBR maps onto low's visible parts, and returns the baking statistics and images.
func BakeMaps(high, low *scenemodel.Built, opts BakeMapsOptions) (BakeMapsResult, error) {
	if high == nil || low == nil {
		return BakeMapsResult{}, errors.New("bakemaps: both high-poly and low-poly scenes are required")
	}
	if !opts.Maps.Any() {
		opts.Maps = DefaultBakeMaps
	}
	if opts.Size == 0 {
		opts.Size = 1024
	}
	if !IsValidBakeSize(opts.Size) {
		return BakeMapsResult{}, fmt.Errorf("bakemaps: size %d must be a power of two between 64 and 2048", opts.Size)
	}
	if opts.AA == 0 {
		opts.AA = 1
	}
	if opts.AA != 1 && opts.AA != 2 && opts.AA != 4 {
		return BakeMapsResult{}, fmt.Errorf("bakemaps: aa must be 1, 2, or 4, got %d", opts.AA)
	}
	if opts.AOSamples <= 0 {
		opts.AOSamples = 32
	}
	if opts.AOStrength <= 0 {
		opts.AOStrength = 1.0
	}
	opts.AOStrength = clampF64(opts.AOStrength, 0, 1)
	if opts.Name == "" {
		opts.Name = "baked"
	}

	bvh := buildHighPolyBVH(high)
	if len(bvh.tris) == 0 {
		return BakeMapsResult{}, errors.New("bakemaps: high-poly scene has no visible triangles")
	}

	// Collect all visible low-poly parts and prepare normals + glTF tangents.
	type lowPartRef struct {
		part   *scenemodel.Part
		world  math3d.Mat4
		nMat   [9]float64
		hasNM  bool
		detNeg bool
	}
	var lowParts []lowPartRef
	var lowMeshes []render3d.Mesh
	var lowWorlds []math3d.Mat4
	lowTris := 0

	for _, d := range low.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		world := d.Node.WorldMatrix()
		nMat, hasNM := worldNormalMatrix(world)
		detNeg := mat4LinearDet(world) < 0
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			if len(p.Mesh.UVs) != n {
				return BakeMapsResult{}, fmt.Errorf("bakemaps: low-poly %s part %d has no UVs (%d UVs for %d vertices); pass -unwrap-uv or supply a UV-mapped low-poly mesh", d.Object, pi, len(p.Mesh.UVs), n)
			}
			if len(p.Mesh.Normals) != n {
				ensureFlatNormals(&p.Mesh)
			}
			if opts.Maps.Normal {
				if err := gltfTangents(&p.Mesh); err != nil {
					return BakeMapsResult{}, fmt.Errorf("bakemaps: low-poly %s part %d tangents: %w", d.Object, pi, err)
				}
			}
			lowParts = append(lowParts, lowPartRef{
				part:   p,
				world:  world,
				nMat:   nMat,
				hasNM:  hasNM,
				detNeg: detNeg,
			})
			lowMeshes = append(lowMeshes, p.Mesh)
			lowWorlds = append(lowWorlds, world)
			if len(p.Mesh.Indices) >= 3 {
				lowTris += len(p.Mesh.Indices) / 3
			} else {
				lowTris += n / 3
			}
		}
	}
	if len(lowParts) == 0 {
		return BakeMapsResult{}, errors.New("bakemaps: low-poly scene has no visible parts")
	}

	diag := max(bvh.diag, 1e-4)
	cageOffset := opts.CageOffset
	if cageOffset <= 0 {
		cageOffset = 0.02 * diag
	}
	maxRayDist := opts.MaxRayDist
	if maxRayDist <= 0 {
		maxRayDist = max(2.0*cageOffset, 0.05*diag)
	}
	aoDist := opts.AODistance
	if aoDist <= 0 {
		aoDist = 0.15 * diag
	}
	aoEps := max(1e-5*diag, 1e-6)
	heightRange := max(cageOffset, maxRayDist)

	cageNormals := computeSmoothedCageNormals(lowMeshes, lowWorlds, diag)
	size := opts.Size
	owner, tris := rasterizeAtlas(size, lowMeshes)

	needAO := opts.Maps.AO || opts.Maps.ORM
	needBaseColor := opts.Maps.BaseColor
	needORM := opts.Maps.ORM
	needNormal := opts.Maps.Normal
	needObjNormal := opts.Maps.ObjectNormal
	needCurv := opts.Maps.Curvature
	needHeight := opts.Maps.Height

	var normalBuf, objNormalBuf, aoBuf, curvBuf, heightBuf, baseBuf, ormBuf []float32
	if needNormal {
		normalBuf = make([]float32, size*size*3)
	}
	if needObjNormal {
		objNormalBuf = make([]float32, size*size*3)
	}
	if opts.Maps.AO {
		aoBuf = make([]float32, size*size*3)
	}
	if needCurv {
		curvBuf = make([]float32, size*size*3)
	}
	if needHeight {
		heightBuf = make([]float32, size*size*3)
	}
	if needBaseColor {
		baseBuf = make([]float32, size*size*3)
	}
	if needORM {
		ormBuf = make([]float32, size*size*3)
	}

	aaOffsets := bakeAAOffsets(opts.AA)
	rowMisses := make([]int, size)
	rowHits := make([]int, size)

	parallel(size, func(y int) {
		fs := float64(size)
		for x := range size {
			o := y*size + x
			own := owner[o]
			if own == atlasUncovered {
				continue
			}
			var t atlasTri
			centroidOnly := false
			if own < 0 {
				t = tris[-own-2]
				centroidOnly = true
			} else {
				t = tris[own]
			}
			lp := &lowParts[t.mesh]
			m := &lowMeshes[t.mesh]
			cn := cageNormals[t.mesh]

			var px, py [3]float64
			var area float64
			if !centroidOnly {
				px, py, area = atlasTriUV(fs, m, t)
			}

			var tsNrmSum, osNrmSum, baseSum [3]float64
			var aoSum, roughSum, metalSum, curvSum, heightSum float64
			sampleCount := 0
			texelMissed := true

			for si, off := range aaOffsets {
				var bw [3]float64
				if centroidOnly {
					if si > 0 {
						break
					}
					bw = [3]float64{1.0 / 3.0, 1.0 / 3.0, 1.0 / 3.0}
				} else {
					bw = atlasBaryClamped(px, py, area, float64(x)+off[0], float64(y)+off[1])
				}

				var posL, nrmL, tanL, cageDir [3]float64
				var tw float64
				for k := range 3 {
					vi := t.idx[k]
					w := bw[k]
					p := m.Positions[vi]
					n := m.Normals[vi]
					posL[0] += w * float64(p.X)
					posL[1] += w * float64(p.Y)
					posL[2] += w * float64(p.Z)
					nrmL[0] += w * float64(n.X)
					nrmL[1] += w * float64(n.Y)
					nrmL[2] += w * float64(n.Z)
					c := cn[vi]
					cageDir[0] += w * c[0]
					cageDir[1] += w * c[1]
					cageDir[2] += w * c[2]
					if needNormal && vi < len(m.Tangents) {
						tg := m.Tangents[vi]
						tanL[0] += w * float64(tg.X)
						tanL[1] += w * float64(tg.Y)
						tanL[2] += w * float64(tg.Z)
						tw += w * float64(tg.W)
					}
				}

				wpV := lp.world.TransformPoint(math3d.Vec3{X: float32(posL[0]), Y: float32(posL[1]), Z: float32(posL[2])})
				posW := [3]float64{float64(wpV.X), float64(wpV.Y), float64(wpV.Z)}

				nrmW := nrmL
				if lp.hasNM {
					nrmW = mulMat3Vec(lp.nMat, nrmL)
				}
				nrmW = unit3(nrmW)
				if dot3(cageDir, cageDir) > 1e-18 {
					cageDir = unit3(cageDir)
				} else {
					cageDir = nrmW
				}

				// Cage projection: start outside along smoothed cage normal and shoot inward.
				rayOrig := [3]float64{
					posW[0] + cageOffset*cageDir[0],
					posW[1] + cageOffset*cageDir[1],
					posW[2] + cageOffset*cageDir[2],
				}
				rayDir := scale3(cageDir, -1)
				tMax := cageOffset + maxRayDist

				hit, ok := bvh.intersectRay(rayOrig, rayDir, 0, tMax, true, cageDir)
				if !ok {
					hit, ok = bvh.intersectRay(rayOrig, rayDir, 0, tMax, false, cageDir)
				}
				var signedDist float64
				if ok {
					signedDist = cageOffset - hit.t
					texelMissed = false
				} else {
					hit, ok = bvh.closestPoint(posW)
					if !ok {
						continue
					}
					signedDist = dot3(sub3(hit.pos, posW), cageDir)
				}

				tri := &bvh.tris[hit.triIdx]
				w0 := 1.0 - hit.u - hit.v
				nh := unit3([3]float64{
					w0*tri.n0[0] + hit.u*tri.n1[0] + hit.v*tri.n2[0],
					w0*tri.n0[1] + hit.u*tri.n1[1] + hit.v*tri.n2[1],
					w0*tri.n0[2] + hit.u*tri.n1[2] + hit.v*tri.n2[2],
				})
				if dot3(nh, nh) < 1e-12 {
					nh = tri.fn
				}

				if needNormal {
					tanW := mulLinearMat4Vec(lp.world, tanL)
					tt := unit3(sub3(tanW, scale3(nrmW, dot3(nrmW, tanW))))
					bt := cross3(nrmW, tt)
					signW := tw
					if lp.detNeg {
						signW = -signW
					}
					if signW < 0 {
						bt = scale3(bt, -1)
					}
					tsNrmSum[0] += dot3(nh, tt)
					tsNrmSum[1] += dot3(nh, bt)
					tsNrmSum[2] += dot3(nh, nrmW)
				}
				if needObjNormal {
					osNrmSum[0] += nh[0]
					osNrmSum[1] += nh[1]
					osNrmSum[2] += nh[2]
				}
				if needAO {
					aoSum += traceHitAO(bvh, hit.pos, nh, tri.fn, aoDist, aoEps, opts.AOSamples, x, y, si)
				}
				if needCurv {
					c := w0*tri.curv[0] + hit.u*tri.curv[1] + hit.v*tri.curv[2]
					curvSum += clampF64(0.5+0.5*c, 0, 1)
				}
				if needHeight {
					h := clampF64(0.5+0.5*(signedDist/heightRange), 0, 1)
					heightSum += h
				}
				if needBaseColor || needORM {
					mat := &bvh.mats[tri.matIdx]
					var hu, hv float64
					if tri.hasUV {
						hu = w0*tri.uv0[0] + hit.u*tri.uv1[0] + hit.v*tri.uv2[0]
						hv = w0*tri.uv0[1] + hit.u*tri.uv1[1] + hit.v*tri.uv2[1]
						hu, hv = mat.transformUV(hu, hv)
					}
					if needBaseColor {
						col := mat.baseColor
						if mat.baseColorTex != nil && tri.hasUV {
							s := mat.baseColorTex.sampleBilinear(hu, hv, true)
							col[0] *= s[0]
							col[1] *= s[1]
							col[2] *= s[2]
						}
						if tri.hasColor {
							vc0 := w0*tri.c0[0] + hit.u*tri.c1[0] + hit.v*tri.c2[0]
							vc1 := w0*tri.c0[1] + hit.u*tri.c1[1] + hit.v*tri.c2[1]
							vc2 := w0*tri.c0[2] + hit.u*tri.c1[2] + hit.v*tri.c2[2]
							col[0] *= vc0
							col[1] *= vc1
							col[2] *= vc2
						}
						baseSum[0] += clampF64(col[0], 0, 1)
						baseSum[1] += clampF64(col[1], 0, 1)
						baseSum[2] += clampF64(col[2], 0, 1)
					}
					if needORM {
						rVal := mat.roughness
						mVal := mat.metallic
						if mat.metallicRoughnessTex != nil && tri.hasUV {
							s := mat.metallicRoughnessTex.sampleBilinear(hu, hv, false)
							rVal *= s[1] // G = roughness
							mVal *= s[2] // B = metallic
						} else if mat.roughnessTex != nil && tri.hasUV {
							s := mat.roughnessTex.sampleBilinear(hu, hv, false)
							rVal *= s[1]
						}
						roughSum += clampF64(rVal, 0, 1)
						metalSum += clampF64(mVal, 0, 1)
					}
				}
				sampleCount++
			}

			if texelMissed {
				rowMisses[y]++
			} else {
				rowHits[y]++
			}
			if sampleCount == 0 {
				continue
			}
			invS := 1.0 / float64(sampleCount)
			if needNormal {
				tn := unit3(tsNrmSum)
				if dot3(tn, tn) < 1e-12 {
					tn = [3]float64{0, 0, 1}
				}
				normalBuf[3*o], normalBuf[3*o+1], normalBuf[3*o+2] = float32(tn[0]), float32(tn[1]), float32(tn[2])
			}
			if needObjNormal {
				on := unit3(osNrmSum)
				if dot3(on, on) < 1e-12 {
					on = [3]float64{0, 0, 1}
				}
				objNormalBuf[3*o], objNormalBuf[3*o+1], objNormalBuf[3*o+2] = float32(on[0]), float32(on[1]), float32(on[2])
			}
			if opts.Maps.AO {
				a := float32(aoSum * invS)
				aoBuf[3*o], aoBuf[3*o+1], aoBuf[3*o+2] = a, a, a
			}
			if needCurv {
				c := float32(curvSum * invS)
				curvBuf[3*o], curvBuf[3*o+1], curvBuf[3*o+2] = c, c, c
			}
			if needHeight {
				h := float32(heightSum * invS)
				heightBuf[3*o], heightBuf[3*o+1], heightBuf[3*o+2] = h, h, h
			}
			if needBaseColor {
				baseBuf[3*o] = float32(baseSum[0] * invS)
				baseBuf[3*o+1] = float32(baseSum[1] * invS)
				baseBuf[3*o+2] = float32(baseSum[2] * invS)
			}
			if needORM {
				aoVal := float32(aoSum * invS)
				ormBuf[3*o] = aoVal
				ormBuf[3*o+1] = float32(roughSum * invS)
				ormBuf[3*o+2] = float32(metalSum * invS)
			}
		}
	})

	// Compute deterministic statistics over covered texels before dilation alters buffers.
	covered := 0
	sumAO := 0.0
	for o, own := range owner {
		if own == atlasUncovered {
			continue
		}
		covered++
		if needORM {
			sumAO += float64(ormBuf[3*o])
		} else if opts.Maps.AO {
			sumAO += float64(aoBuf[3*o])
		}
	}
	totalMisses, totalHits := 0, 0
	for y := range size {
		totalMisses += rowMisses[y]
		totalHits += rowHits[y]
	}
	hitRate := 1.0
	if covered > 0 {
		hitRate = float64(totalHits) / float64(covered)
	}

	images := make(map[string]*image.NRGBA)

	if needNormal {
		img := finishNormalAtlas(size, normalBuf, owner)
		images["normal"] = img
		tex := &scenemodel.Texture{
			Name:    opts.Name + "_normal",
			Image:   img,
			Sampler: render3d.SamplerLinearClamp(),
			Mipmaps: true,
		}
		for _, lp := range lowParts {
			lp.part.Material.NormalTexture = tex
			lp.part.Material.NormalScale = 1
		}
	}
	if needObjNormal {
		images["object-normal"] = finishNormalAtlas(size, objNormalBuf, owner)
	}
	if opts.Maps.AO {
		aoImg := finishLinearAtlas(size, aoBuf, owner, [3]float64{1, 1, 1})
		images["ao"] = aoImg
		if !needORM {
			aoTex := &scenemodel.Texture{
				Name:    opts.Name + "_ao",
				Image:   aoImg,
				Sampler: render3d.SamplerLinearClamp(),
				Mipmaps: true,
			}
			for _, lp := range lowParts {
				lp.part.Material.OcclusionTexture = aoTex
				lp.part.Material.OcclusionStrength = float32(opts.AOStrength)
			}
		}
	}
	if needCurv {
		images["curvature"] = finishLinearAtlas(size, curvBuf, owner, [3]float64{0.5, 0.5, 0.5})
	}
	if needHeight {
		images["height"] = finishLinearAtlas(size, heightBuf, owner, [3]float64{0.5, 0.5, 0.5})
	}
	if needBaseColor {
		baseImg, _ := finishAtlas(size, baseBuf, owner)
		images["basecolor"] = baseImg
		baseTex := &scenemodel.Texture{
			Name:    opts.Name + "_baseColor",
			Image:   baseImg,
			Sampler: render3d.SamplerLinearClamp(),
			Mipmaps: true,
		}
		for _, lp := range lowParts {
			lp.part.Material.BaseColorTexture = baseTex
			lp.part.Material.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
			lp.part.VertexColors = nil
			lp.part.Mesh.Colors = nil
		}
	}
	if needORM {
		ormImg := finishLinearAtlas(size, ormBuf, owner, [3]float64{1, 0.55, 0})
		images["orm"] = ormImg
		ormTex := &scenemodel.Texture{
			Name:    opts.Name + "_orm",
			Image:   ormImg,
			Sampler: render3d.SamplerLinearClamp(),
			Mipmaps: true,
		}
		for _, lp := range lowParts {
			lp.part.Material.MetallicRoughnessTexture = ormTex
			lp.part.Material.RoughnessTexture = nil
			lp.part.Material.Roughness = 1
			lp.part.Material.Metallic = 1
			lp.part.Material.OcclusionTexture = ormTex
			lp.part.Material.OcclusionStrength = float32(opts.AOStrength)
		}
	}

	res := BakeMapsResult{
		HighTriangles: len(bvh.tris),
		LowTriangles:  lowTris,
		Size:          size,
		Maps:          opts.Maps.Names(),
		UVCoverage:    math.Round(float64(covered)/float64(size*size)*1e4) / 1e4,
		RayHitRate:    math.Round(hitRate*1e4) / 1e4,
		Misses:        totalMisses,
		Covered:       covered,
		CageOffset:    math.Round(cageOffset*1e6) / 1e6,
		MaxRayDist:    math.Round(maxRayDist*1e6) / 1e6,
		Images:        images,
	}
	if needAO && covered > 0 {
		res.MeanAO = math.Round((sumAO/float64(covered))*1e4) / 1e4
	}
	return res, nil
}

// finishNormalAtlas dilates lin (3-component unit vectors in [-1, 1]) by 4 texels and encodes to NRGBA with neutral (128, 128, 255) fill.
func finishNormalAtlas(size int, lin []float32, owner []int32) *image.NRGBA {
	cov := dilateAtlas(size, lin, owner)
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	enc := func(v float32) uint8 { return uint8(math.Round(clampF64(float64(v)*0.5+0.5, 0, 1) * 255)) }
	for o := range cov {
		p := img.Pix[4*o : 4*o+4 : 4*o+4]
		if cov[o] {
			p[0], p[1], p[2] = enc(lin[3*o]), enc(lin[3*o+1]), enc(lin[3*o+2])
		} else {
			p[0], p[1], p[2] = 128, 128, 255
		}
		p[3] = 255
	}
	return img
}

// bakeAAOffsets returns deterministic sub-texel offsets in [0, 1]^2 for AA levels 1, 2, or 4.
func bakeAAOffsets(aa int) [][2]float64 {
	switch aa {
	case 2:
		return [][2]float64{{0.25, 0.75}, {0.75, 0.25}}
	case 4:
		// 2x2 rotated grid supersampling (RGSS).
		return [][2]float64{{0.375, 0.125}, {0.875, 0.375}, {0.125, 0.625}, {0.625, 0.875}}
	default:
		return [][2]float64{{0.5, 0.5}}
	}
}

// atlasBaryClamped returns barycentric coordinates of (cx, cy) in triangle (px, py), clamped to the triangle
// so AA subsamples near UV chart edges stay cleanly on the owning triangle.
func atlasBaryClamped(px, py [3]float64, area, cx, cy float64) [3]float64 {
	w0 := ((px[1]-cx)*(py[2]-cy) - (py[1]-cy)*(px[2]-cx)) / area
	w1 := ((px[2]-cx)*(py[0]-cy) - (py[2]-cy)*(px[0]-cx)) / area
	w2 := 1.0 - w0 - w1
	if w0 >= 0 && w1 >= 0 && w2 >= 0 {
		return [3]float64{w0, w1, w2}
	}
	w0 = max(w0, 0)
	w1 = max(w1, 0)
	w2 = max(w2, 0)
	s := w0 + w1 + w2
	if s > 1e-12 {
		return [3]float64{w0 / s, w1 / s, w2 / s}
	}
	return [3]float64{1.0 / 3.0, 1.0 / 3.0, 1.0 / 3.0}
}

// traceHitAO traces deterministic cosine-weighted hemisphere rays against bvh from hitPos along normal nh.
func traceHitAO(bvh *bakeBVH, hitPos, nh, geomN [3]float64, aoDist, eps float64, samples, x, y, sub int) float64 {
	if samples <= 0 {
		return 1.0
	}
	// Offset origin slightly along the geometric normal to prevent self-intersection on curved/faceted meshes.
	orig := [3]float64{
		hitPos[0] + eps*geomN[0],
		hitPos[1] + eps*geomN[1],
		hitPos[2] + eps*geomN[2],
	}
	uAxis, vAxis := orthoBasis(nh)
	rotAngle := hashTexelAngle(x, y, sub)
	invN := 1.0 / float64(samples)

	occluded := 0
	for i := range samples {
		u1 := (float64(i) + 0.5) * invN
		u2 := radicalInverseBase2(uint32(i))
		// Cosine-weighted hemisphere sampling (Malley's method).
		r := math.Sqrt(u1)
		phi := 2.0*math.Pi*u2 + rotAngle
		lx := r * math.Cos(phi)
		ly := r * math.Sin(phi)
		lz := math.Sqrt(max(0.0, 1.0-u1))
		dir := [3]float64{
			lx*uAxis[0] + ly*vAxis[0] + lz*nh[0],
			lx*uAxis[1] + ly*vAxis[1] + lz*nh[1],
			lx*uAxis[2] + ly*vAxis[2] + lz*nh[2],
		}
		if dot3(dir, geomN) <= 1e-4 {
			// Grazing ray dips below geometric plane; lift slightly toward geometric normal instead of false self-hit.
			dir = unit3([3]float64{dir[0] + 0.1*geomN[0], dir[1] + 0.1*geomN[1], dir[2] + 0.1*geomN[2]})
		}
		if bvh.anyHit(orig, dir, eps, aoDist) {
			occluded++
		}
	}
	return clampF64(1.0-float64(occluded)*invN, 0, 1)
}

func radicalInverseBase2(bits uint32) float64 {
	bits = (bits << 16) | (bits >> 16)
	bits = ((bits & 0x55555555) << 1) | ((bits & 0xAAAAAAAA) >> 1)
	bits = ((bits & 0x33333333) << 2) | ((bits & 0xCCCCCCCC) >> 2)
	bits = ((bits & 0x0F0F0F0F) << 4) | ((bits & 0xF0F0F0F0) >> 4)
	bits = ((bits & 0x00FF00FF) << 8) | ((bits & 0xFF00FF00) >> 8)
	return float64(bits) * 2.3283064365386963e-10 // / 2^32
}

// hashTexelAngle returns a deterministic Cranley-Patterson rotation angle in [0, 2*pi) for texel (x, y, sub).
func hashTexelAngle(x, y, sub int) float64 {
	h := uint32(x)*0x27d4eb2d ^ uint32(y)*0x165667b1 ^ uint32(sub)*0x9e3779b9
	h ^= h >> 15
	h *= 0x85ebca6b
	h ^= h >> 13
	h *= 0xc2b2ae35
	h ^= h >> 16
	return float64(h) * (2.0 * math.Pi / 4294967296.0)
}

func ensureFlatNormals(m *render3d.Mesh) {
	n := len(m.Positions)
	m.Normals = make([]math3d.Vec3, n)
	indexed := len(m.Indices) >= 3
	nTris := n / 3
	if indexed {
		nTris = len(m.Indices) / 3
	}
	for t := range nTris {
		var i0, i1, i2 int
		if indexed {
			i0, i1, i2 = int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])
		} else {
			i0, i1, i2 = 3*t, 3*t+1, 3*t+2
		}
		if i0 >= n || i1 >= n || i2 >= n {
			continue
		}
		fn := m.Positions[i1].Sub(m.Positions[i0]).Cross(m.Positions[i2].Sub(m.Positions[i0]))
		if fn.LenSq() > 1e-12 {
			fn = fn.Norm()
		} else {
			fn = math3d.Vec3{Y: 1}
		}
		m.Normals[i0] = m.Normals[i0].Add(fn)
		m.Normals[i1] = m.Normals[i1].Add(fn)
		m.Normals[i2] = m.Normals[i2].Add(fn)
	}
	for i := range m.Normals {
		if m.Normals[i].LenSq() > 1e-12 {
			m.Normals[i] = m.Normals[i].Norm()
		} else {
			m.Normals[i] = math3d.Vec3{Y: 1}
		}
	}
}
