package authormeshcolorbake

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"math"
	"runtime"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultDecalStampTexSize is the default square UV texture resolution in pixels.
	DefaultDecalStampTexSize = 1024
	// MinDecalStampTexSize is the minimum allowed UV texture resolution in pixels.
	MinDecalStampTexSize = 16
	// MaxDecalStampTexSize is the maximum allowed UV texture resolution in pixels.
	MaxDecalStampTexSize = 4096
	// DefaultDecalStampSize is the default projector width and height in world meters.
	DefaultDecalStampSize = 0.5
	// DefaultDecalStampDepth is the default projector depth thickness in world meters.
	DefaultDecalStampDepth = 1.0
	// DefaultDecalStampOpacity is the default decal opacity.
	DefaultDecalStampOpacity = 1.0
	// DefaultDecalStampBackfaceCutoffDeg is the default maximum surface normal angle from -dir in degrees.
	DefaultDecalStampBackfaceCutoffDeg = 75.0
	// DefaultDecalStampDilate is the default UV gutter edge dilation radius in pixels.
	DefaultDecalStampDilate = 2
	// MaxDecalStampDilate is the maximum allowed UV gutter edge dilation radius in pixels.
	MaxDecalStampDilate = 64
)

// DecalBlendMode controls how a projected decal composites onto the base UV texture.
type DecalBlendMode string

const (
	DecalBlendOver     DecalBlendMode = "over"
	DecalBlendMultiply DecalBlendMode = "multiply"
	DecalBlendAdd      DecalBlendMode = "add"
)

// ParseDecalBlendMode validates and normalizes a decal blend mode string.
func ParseDecalBlendMode(raw string) (DecalBlendMode, error) {
	s := DecalBlendMode(strings.ToLower(strings.TrimSpace(raw)))
	if s == "" {
		return DecalBlendOver, nil
	}
	switch s {
	case DecalBlendOver, DecalBlendMultiply, DecalBlendAdd:
		return s, nil
	default:
		return "", fmt.Errorf("unknown blend mode %q (want over, multiply, or add)", raw)
	}
}

// DecalStampSpec configures one 3D-to-UV projector box stamp.
type DecalStampSpec struct {
	// Albedo is the RGBA decal image to project (required).
	Albedo image.Image
	// Normal is an optional tangent-space normal map matching Albedo.
	Normal image.Image
	// ORM is an optional AO/Roughness/Metallic map matching Albedo.
	ORM image.Image
	// Origin is the 3D world-space projector box center.
	Origin [3]float64
	// HasOrigin indicates Origin was explicitly provided; otherwise it defaults to the mesh front surface center along -Dir.
	HasOrigin bool
	// Dir is the projection ray direction (defaults to 0,0,-1 when !HasDir).
	Dir [3]float64
	// HasDir indicates Dir was explicitly provided.
	HasDir bool
	// Up is the projector up hint vector (defaults to 0,1,0 when !HasUp).
	Up [3]float64
	// HasUp indicates Up was explicitly provided.
	HasUp bool
	// Size is the projector width and height in world meters (defaults to DefaultDecalStampSize when 0).
	Size float64
	// Depth is the projector depth thickness in world meters (defaults to DefaultDecalStampDepth when 0).
	Depth float64
	// RollDeg is the counter-clockwise in-plane rotation in degrees around the projector view axis.
	RollDeg float64
	// Opacity scales decal alpha in [0, 1] (defaults to DefaultDecalStampOpacity when !HasOpacity).
	Opacity float64
	// HasOpacity indicates Opacity was explicitly provided.
	HasOpacity bool
	// BackfaceCutoffDeg is the maximum angle in degrees between the surface normal and -Dir before culling (defaults to 75).
	BackfaceCutoffDeg float64
	// HasBackfaceCutoff indicates BackfaceCutoffDeg was explicitly provided.
	HasBackfaceCutoff bool
	// Blend selects the compositing mode: over, multiply, or add (defaults to over).
	Blend DecalBlendMode
}

// DecalStampOptions configures StampDecals.
type DecalStampOptions struct {
	// TexSize is the square output UV texture resolution in pixels (defaults to DefaultDecalStampTexSize when 0).
	TexSize int
	// Dilate is the number of UV gutter dilation passes in pixels (defaults to DefaultDecalStampDilate when !HasDilate).
	Dilate int
	// HasDilate indicates Dilate was explicitly provided (allowing 0 to disable dilation).
	HasDilate bool
	// BaseAlbedo optionally overrides the mesh's embedded baseColor texture or baseColorFactor.
	BaseAlbedo image.Image
	// WantNormal requests compositing and returning a tangent-space normal map in DecalStampResult.Normal.
	WantNormal bool
	// WantORM requests compositing and returning an ORM map in DecalStampResult.ORM.
	WantORM bool
	// Stamps is the ordered list of 3D projector stamps to apply.
	Stamps []DecalStampSpec
}

// DecalStampReport summarizes statistics from a StampDecals run.
type DecalStampReport struct {
	TexSize         int        `json:"texSize"`
	StampCount      int        `json:"stampCount"`
	TriangleCount   int        `json:"triangleCount"`
	CoveredTexels   int        `json:"coveredTexels"`
	StampedPixels   int        `json:"stampedPixels"`
	HitTriangles    int        `json:"hitTriangles"`
	CoveragePercent float64    `json:"coveragePercent"`
	DilatedPixels   int        `json:"dilatedPixels"`
	UVBounds        [4]float64 `json:"uvBounds"`
}

// DecalStampResult holds the stamped UV textures and summary report returned by StampDecals.
type DecalStampResult struct {
	Albedo *image.NRGBA
	Normal *image.NRGBA
	ORM    *image.NRGBA
	Left   []sceneuvsets.Left // maps the model cannot keep beside the ones that were stamped
	Report DecalStampReport
}

type dsPartMat struct {
	baseColor [4]float64 // linear RGBA factor
	baseTex   *image.NRGBA
	normalTex *image.NRGBA
	ormTex    *image.NRGBA
	normal    *dsElsewhere // when the normal map is read elsewhere than the first UV set as it is
	orm       *dsElsewhere // when the metallic-roughness map is
}

// dsElsewhere holds, by triangle from first, the coordinates its corners read a map at, and how a normal map's directions turn into the first UV set's frame.
type dsElsewhere struct {
	first int32
	uvs   [][3][2]float64
	turns [][4]float64
}

// at returns the coordinates texel t reads the map at.
func (e *dsElsewhere) at(t *dsTexel) (u, v float64) {
	c := &e.uvs[t.triID-e.first]
	w := [3]float64{1 - t.w1 - t.w2, t.w1, t.w2}
	return w[0]*c[0][0] + w[1]*c[1][0] + w[2]*c[2][0], w[0]*c[0][1] + w[1]*c[1][1] + w[2]*c[2][1]
}

type dsTri struct {
	p0, p1, p2    [3]float64
	n0, n1, n2    [3]float64
	geoN          [3]float64
	uv0, uv1, uv2 [2]float64
	centroid      [3]float64
	id            int32
	partIdx       int32
}

type dsTexel struct {
	valid   bool
	triID   int32
	partIdx int32
	pos     [3]float64
	normal  [3]float64
	w1, w2  float64 // barycentric weights of the triangle's second and third corner
}

type compiledStamp struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	orm       *image.NRGBA
	origin    [3]float64
	right     [3]float64
	up        [3]float64
	fwd       [3]float64
	invSize   float64
	invDepth  float64
	opacity   float64
	minCos    float64
	fadeWidth float64
	blend     DecalBlendMode
}

// StampDecals rasterizes all visible mesh triangles of built in TEXCOORD_0 UV space,
// projects each stamp in opts.Stamps through its 3D world-space box [-0.5, 0.5]^3 onto
// matching front-facing texels with smooth grazing-angle attenuation, composites onto the
// base UV texture, and applies UV gutter dilation.
func StampDecals(built *scenemodel.Built, opts DecalStampOptions) (DecalStampResult, error) {
	if built == nil {
		return DecalStampResult{}, errors.New("decalstamp: nil built scene")
	}
	if len(opts.Stamps) == 0 {
		return DecalStampResult{}, errors.New("decalstamp: at least one stamp is required")
	}

	texSize := opts.TexSize
	if texSize == 0 {
		texSize = DefaultDecalStampTexSize
	}
	if texSize < MinDecalStampTexSize || texSize > MaxDecalStampTexSize {
		return DecalStampResult{}, fmt.Errorf("decalstamp: tex-size must be between %d and %d, got %d", MinDecalStampTexSize, MaxDecalStampTexSize, texSize)
	}

	dilate := DefaultDecalStampDilate
	if opts.HasDilate {
		dilate = opts.Dilate
	}
	if dilate < 0 || dilate > MaxDecalStampDilate {
		return DecalStampResult{}, fmt.Errorf("decalstamp: dilate must be between 0 and %d, got %d", MaxDecalStampDilate, dilate)
	}

	// The albedo is painted over Mesh.UVs, so the coordinates the base colour is read at go there first.
	left := sceneuvsets.ToFirst(built, nil)
	tris, mats, sceneMin, sceneMax, err := extractDecalStampTriangles(built)
	if err != nil {
		return DecalStampResult{}, err
	}
	if len(tris) == 0 {
		return DecalStampResult{}, errors.New("decalstamp: no visible mesh triangles to stamp")
	}

	stamps := make([]compiledStamp, len(opts.Stamps))
	for i, sp := range opts.Stamps {
		cs, err := compileDecalStamp(sp, sceneMin, sceneMax)
		if err != nil {
			return DecalStampResult{}, fmt.Errorf("decalstamp: stamp %d: %w", i+1, err)
		}
		stamps[i] = cs
	}

	texels := rasterizeDecalStampTexels(tris, texSize)
	totalPixels := texSize * texSize
	valid := make([]bool, totalPixels)

	// Prepare base albedo, optional normal and ORM buffers in [0, 1] sRGB/channel space.
	albedoBuf := make([][4]float64, totalPixels)
	var normalBuf [][3]float64
	var ormBuf [][3]float64
	if opts.WantNormal {
		normalBuf = make([][3]float64, totalPixels)
	}
	if opts.WantORM {
		ormBuf = make([][3]float64, totalPixels)
	}

	var overrideBase *image.NRGBA
	if opts.BaseAlbedo != nil {
		overrideBase = imageToNRGBA(opts.BaseAlbedo)
	}

	// Choose a default background fill color/texture for gutter pixels.
	defaultMat := mats[0]
	invTexSize := 1.0 / float64(texSize)
	for py := range texSize {
		v := (float64(py) + 0.5) * invTexSize
		rowOff := py * texSize
		for px := range texSize {
			u := (float64(px) + 0.5) * invTexSize
			idx := rowOff + px
			tex := &texels[idx]
			if tex.valid {
				valid[idx] = true
			}

			var m dsPartMat
			if tex.valid {
				m = mats[tex.partIdx]
			} else {
				m = defaultMat
			}

			if overrideBase != nil {
				albedoBuf[idx] = sampleBilinearNRGBA(overrideBase, u, v)
			} else {
				albedoBuf[idx] = evalBaseAlbedo(m, u, v)
			}

			if opts.WantNormal {
				if m.normalTex != nil {
					su, sv := u, v
					if m.normal != nil && tex.valid {
						su, sv = m.normal.at(tex)
					}
					s := sampleBilinearNRGBA(m.normalTex, su, sv)
					x, y := s[0]*2-1, s[1]*2-1
					if m.normal != nil && tex.valid {
						turn := m.normal.turns[tex.triID-m.normal.first]
						x, y = turn[0]*x+turn[1]*y, turn[2]*x+turn[3]*y
					}
					normalBuf[idx] = authormeshbook.LbNorm3([3]float64{x, y, s[2]*2 - 1})
				} else {
					normalBuf[idx] = [3]float64{0, 0, 1}
				}
			}
			if opts.WantORM {
				if m.ormTex != nil {
					su, sv := u, v
					if m.orm != nil && tex.valid {
						su, sv = m.orm.at(tex)
					}
					s := sampleBilinearNRGBA(m.ormTex, su, sv)
					ormBuf[idx] = [3]float64{s[0], s[1], s[2]}
				} else {
					ormBuf[idx] = [3]float64{1.0, 0.5, 0.0}
				}
			}
		}
	}

	// Project all stamps onto covered texels in parallel row bands (deterministic per pixel).
	hitTriFlags := make([]uint8, len(tris))
	type workerStats struct {
		covered int
		stamped int
		minX    int
		minY    int
		maxX    int
		maxY    int
		hitTris []int32
	}

	workers := runtime.GOMAXPROCS(0)
	if workers < 1 {
		workers = 1
	}
	if workers > texSize {
		workers = texSize
	}
	stats := make([]workerStats, workers)

	var wg sync.WaitGroup
	rowsPerWorker := (texSize + workers - 1) / workers
	for w := range workers {
		y0 := w * rowsPerWorker
		y1 := min(texSize, y0+rowsPerWorker)
		if y0 >= y1 {
			continue
		}
		wg.Add(1)
		go func(workerIdx, startY, endY int) {
			defer wg.Done()
			ws := workerStats{
				minX: texSize,
				minY: texSize,
				maxX: -1,
				maxY: -1,
			}
			localHit := make([]bool, len(tris))
			for py := startY; py < endY; py++ {
				rowOff := py * texSize
				for px := range texSize {
					idx := rowOff + px
					tex := &texels[idx]
					if !tex.valid {
						continue
					}
					ws.covered++

					pixelStamped := false
					for si := range stamps {
						st := &stamps[si]

						// Backface & grazing-angle attenuation: dot(N, -dir).
						facing := authormeshbook.LbDot3(tex.normal, authormeshbook.LbScale3(st.fwd, -1))
						if facing <= st.minCos {
							continue
						}
						angleWeight := 1.0
						if st.fadeWidth > 1e-6 {
							angleWeight = dsSmoothstep(st.minCos, st.minCos+st.fadeWidth, facing)
						}
						if angleWeight <= 1e-4 {
							continue
						}

						// Transform world position into projector local box [-0.5, 0.5]^3.
						rel := authormeshbook.LbSub3(tex.pos, st.origin)
						lx := authormeshbook.LbDot3(rel, st.right) * st.invSize
						if lx < -0.5 || lx > 0.5 {
							continue
						}
						ly := authormeshbook.LbDot3(rel, st.up) * st.invSize
						if ly < -0.5 || ly > 0.5 {
							continue
						}
						lz := authormeshbook.LbDot3(rel, st.fwd) * st.invDepth
						if lz < -0.5 || lz > 0.5 {
							continue
						}

						du := lx + 0.5
						dv := 0.5 - ly
						src := sampleBilinearNRGBA(st.albedo, du, dv)
						effA := src[3] * st.opacity * angleWeight
						if effA <= 1e-4 {
							continue
						}

						albedoBuf[idx] = compositeRGBA(albedoBuf[idx], src, effA, st.blend)

						if opts.WantNormal && st.normal != nil {
							ns := sampleBilinearNRGBA(st.normal, du, dv)
							sn := authormeshbook.LbNorm3([3]float64{ns[0]*2 - 1, ns[1]*2 - 1, ns[2]*2 - 1})
							normalBuf[idx] = authormeshbook.LbNorm3(authormeshbook.LbLerp3(normalBuf[idx], sn, effA))
						}
						if opts.WantORM && st.orm != nil {
							os := sampleBilinearNRGBA(st.orm, du, dv)
							ormBuf[idx] = authormeshbook.LbLerp3(ormBuf[idx], [3]float64{os[0], os[1], os[2]}, effA)
						}

						pixelStamped = true
					}

					if pixelStamped {
						ws.stamped++
						if px < ws.minX {
							ws.minX = px
						}
						if px > ws.maxX {
							ws.maxX = px
						}
						if py < ws.minY {
							ws.minY = py
						}
						if py > ws.maxY {
							ws.maxY = py
						}
						if !localHit[tex.triID] {
							localHit[tex.triID] = true
							ws.hitTris = append(ws.hitTris, tex.triID)
						}
					}
				}
			}
			stats[workerIdx] = ws
		}(w, y0, y1)
	}
	wg.Wait()

	coveredTexels := 0
	stampedPixels := 0
	minX, minY := texSize, texSize
	maxX, maxY := -1, -1
	for _, ws := range stats {
		coveredTexels += ws.covered
		stampedPixels += ws.stamped
		if ws.stamped > 0 {
			if ws.minX < minX {
				minX = ws.minX
			}
			if ws.maxX > maxX {
				maxX = ws.maxX
			}
			if ws.minY < minY {
				minY = ws.minY
			}
			if ws.maxY > maxY {
				maxY = ws.maxY
			}
		}
		for _, tid := range ws.hitTris {
			hitTriFlags[tid] = 1
		}
	}

	hitTriangles := 0
	for _, f := range hitTriFlags {
		if f != 0 {
			hitTriangles++
		}
	}

	var uvBounds [4]float64
	if stampedPixels > 0 {
		uvBounds = [4]float64{
			float64(minX) * invTexSize,
			float64(minY) * invTexSize,
			float64(maxX+1) * invTexSize,
			float64(maxY+1) * invTexSize,
		}
	}

	// UV gutter dilation to prevent seam bleeding under bilinear/mipmap filtering.
	dilatedPixels := dilateDecalBuffers(texSize, dilate, valid, albedoBuf, normalBuf, ormBuf)

	albedoImg := image.NewNRGBA(image.Rect(0, 0, texSize, texSize))
	var normalImg *image.NRGBA
	if opts.WantNormal {
		normalImg = image.NewNRGBA(image.Rect(0, 0, texSize, texSize))
	}
	var ormImg *image.NRGBA
	if opts.WantORM {
		ormImg = image.NewNRGBA(image.Rect(0, 0, texSize, texSize))
	}

	for py := range texSize {
		rowOff := py * texSize
		aRow := py * albedoImg.Stride
		for px := range texSize {
			idx := rowOff + px
			off := px * 4
			c := albedoBuf[idx]
			albedoImg.Pix[aRow+off+0] = dsQuantizeU8(c[0])
			albedoImg.Pix[aRow+off+1] = dsQuantizeU8(c[1])
			albedoImg.Pix[aRow+off+2] = dsQuantizeU8(c[2])
			albedoImg.Pix[aRow+off+3] = dsQuantizeU8(c[3])

			if normalImg != nil {
				n := authormeshbook.LbNorm3(normalBuf[idx])
				nRow := py * normalImg.Stride
				normalImg.Pix[nRow+off+0] = dsQuantizeU8(n[0]*0.5 + 0.5)
				normalImg.Pix[nRow+off+1] = dsQuantizeU8(n[1]*0.5 + 0.5)
				normalImg.Pix[nRow+off+2] = dsQuantizeU8(n[2]*0.5 + 0.5)
				normalImg.Pix[nRow+off+3] = 255
			}
			if ormImg != nil {
				o := ormBuf[idx]
				oRow := py * ormImg.Stride
				ormImg.Pix[oRow+off+0] = dsQuantizeU8(o[0])
				ormImg.Pix[oRow+off+1] = dsQuantizeU8(o[1])
				ormImg.Pix[oRow+off+2] = dsQuantizeU8(o[2])
				ormImg.Pix[oRow+off+3] = 255
			}
		}
	}

	covPct := 0.0
	if coveredTexels > 0 {
		covPct = 100.0 * float64(stampedPixels) / float64(coveredTexels)
	}

	return DecalStampResult{
		Albedo: albedoImg,
		Normal: normalImg,
		ORM:    ormImg,
		Left:   left,
		Report: DecalStampReport{
			TexSize:         texSize,
			StampCount:      len(stamps),
			TriangleCount:   len(tris),
			CoveredTexels:   coveredTexels,
			StampedPixels:   stampedPixels,
			HitTriangles:    hitTriangles,
			CoveragePercent: covPct,
			DilatedPixels:   dilatedPixels,
			UVBounds:        uvBounds,
		},
	}, nil
}

// EmbedStampedTextures attaches the stamped albedo (and optional normal/ORM) textures to
// every visible mesh part of built so it can be exported directly via scene.ExportGLB.
func EmbedStampedTextures(built *scenemodel.Built, res DecalStampResult) {
	if built == nil || res.Albedo == nil {
		return
	}
	albedoTex := &scenemodel.Texture{
		Name:  "decalstamp_albedo",
		Image: res.Albedo,
	}
	var normalTex *scenemodel.Texture
	if res.Normal != nil {
		normalTex = &scenemodel.Texture{
			Name:  "decalstamp_normal",
			Image: res.Normal,
		}
	}
	var ormTex *scenemodel.Texture
	if res.ORM != nil {
		ormTex = &scenemodel.Texture{
			Name:  "decalstamp_orm",
			Image: res.ORM,
		}
	}
	for _, d := range built.Drawables {
		if d == nil || d.Node == nil || !authormeshbook.LbNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) < 3 {
				continue
			}
			p.Material.BaseColorTexture = albedoTex
			p.Material.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
			if normalTex != nil {
				p.Material.NormalTexture = normalTex
				sceneuvsets.UseFirst(&p.Material, sceneuvsets.Normal)
			}
			if ormTex != nil {
				p.Material.MetallicRoughnessTexture = ormTex
				sceneuvsets.UseFirst(&p.Material, sceneuvsets.MetallicRoughness)
			}
		}
	}
}

func compileDecalStamp(sp DecalStampSpec, sceneMin, sceneMax [3]float64) (compiledStamp, error) {
	if sp.Albedo == nil {
		return compiledStamp{}, errors.New("missing decal albedo image")
	}
	b := sp.Albedo.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return compiledStamp{}, errors.New("decal albedo image is empty")
	}

	dir := [3]float64{0, 0, -1}
	if sp.HasDir {
		dir = sp.Dir
	}
	dirLen := authormeshbook.LbLen3(dir)
	if math.IsNaN(dirLen) || math.IsInf(dirLen, 0) || dirLen <= 1e-12 {
		return compiledStamp{}, errors.New("dir must be a non-zero vector")
	}
	fwd := authormeshbook.LbScale3(dir, 1.0/dirLen)

	upHint := [3]float64{0, 1, 0}
	if sp.HasUp {
		upHint = sp.Up
	}
	upLen := authormeshbook.LbLen3(upHint)
	if math.IsNaN(upLen) || math.IsInf(upLen, 0) || upLen <= 1e-12 {
		return compiledStamp{}, errors.New("up must be a non-zero vector")
	}
	upHint = authormeshbook.LbScale3(upHint, 1.0/upLen)

	// Right = normalize(fwd x upHint); fall back when fwd and upHint are nearly parallel.
	right0 := authormeshbook.LbCross3(fwd, upHint)
	if authormeshbook.LbLen3(right0) < 1e-6 {
		altUp := [3]float64{0, 0, -1}
		if math.Abs(authormeshbook.LbDot3(fwd, altUp)) > 0.99 {
			altUp = [3]float64{1, 0, 0}
		}
		right0 = authormeshbook.LbCross3(fwd, altUp)
	}
	right0 = authormeshbook.LbNorm3(right0)
	up0 := authormeshbook.LbNorm3(authormeshbook.LbCross3(right0, fwd))

	if math.IsNaN(sp.RollDeg) || math.IsInf(sp.RollDeg, 0) {
		return compiledStamp{}, fmt.Errorf("roll must be finite, got %v", sp.RollDeg)
	}
	rad := sp.RollDeg * math.Pi / 180.0
	cosR, sinR := math.Cos(rad), math.Sin(rad)
	right := authormeshbook.LbAdd3(authormeshbook.LbScale3(right0, cosR), authormeshbook.LbScale3(up0, sinR))
	up := authormeshbook.LbAdd3(authormeshbook.LbScale3(right0, -sinR), authormeshbook.LbScale3(up0, cosR))

	size := sp.Size
	if size == 0 {
		size = DefaultDecalStampSize
	}
	if math.IsNaN(size) || math.IsInf(size, 0) || size <= 0 {
		return compiledStamp{}, fmt.Errorf("size must be > 0, got %v", size)
	}

	depth := sp.Depth
	if depth == 0 {
		depth = DefaultDecalStampDepth
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
		return compiledStamp{}, fmt.Errorf("depth must be > 0, got %v", depth)
	}

	opacity := DefaultDecalStampOpacity
	if sp.HasOpacity {
		opacity = sp.Opacity
	}
	if math.IsNaN(opacity) || math.IsInf(opacity, 0) || opacity < 0 || opacity > 1 {
		return compiledStamp{}, fmt.Errorf("opacity must be in [0, 1], got %v", opacity)
	}

	cutoff := DefaultDecalStampBackfaceCutoffDeg
	if sp.HasBackfaceCutoff {
		cutoff = sp.BackfaceCutoffDeg
	}
	if math.IsNaN(cutoff) || math.IsInf(cutoff, 0) || cutoff < 0 || cutoff > 180 {
		return compiledStamp{}, fmt.Errorf("backface-cutoff must be in [0, 180], got %v", cutoff)
	}
	minCos := math.Cos(cutoff * math.Pi / 180.0)
	fadeWidth := min(0.2, max(0.0, 1.0-minCos))

	blend, err := ParseDecalBlendMode(string(sp.Blend))
	if err != nil {
		return compiledStamp{}, err
	}

	origin := sp.Origin
	if !sp.HasOrigin {
		center := authormeshbook.LbScale3(authormeshbook.LbAdd3(sceneMin, sceneMax), 0.5)
		halfExt := authormeshbook.LbScale3(authormeshbook.LbSub3(sceneMax, sceneMin), 0.5)
		// Front surface center of the mesh AABB facing the projector (-fwd).
		projHalf := math.Abs(fwd[0])*halfExt[0] + math.Abs(fwd[1])*halfExt[1] + math.Abs(fwd[2])*halfExt[2]
		origin = authormeshbook.LbAdd3(center, authormeshbook.LbScale3(fwd, -projHalf))
	}

	var normImg, ormImg *image.NRGBA
	if sp.Normal != nil {
		normImg = imageToNRGBA(sp.Normal)
	}
	if sp.ORM != nil {
		ormImg = imageToNRGBA(sp.ORM)
	}

	return compiledStamp{
		albedo:    imageToNRGBA(sp.Albedo),
		normal:    normImg,
		orm:       ormImg,
		origin:    origin,
		right:     right,
		up:        up,
		fwd:       fwd,
		invSize:   1.0 / size,
		invDepth:  1.0 / depth,
		opacity:   opacity,
		minCos:    minCos,
		fadeWidth: fadeWidth,
		blend:     blend,
	}, nil
}

func extractDecalStampTriangles(built *scenemodel.Built) ([]dsTri, []dsPartMat, [3]float64, [3]float64, error) {
	sceneMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	sceneMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	var tris []dsTri
	var mats []dsPartMat
	var nextID int32

	for _, d := range built.Drawables {
		if d == nil || d.Node == nil || !authormeshbook.LbNodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		m3 := wm.Mat3()
		normalMat := m3
		if inv, ok := m3.Inverse(); ok {
			normalMat = inv.Transpose()
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			positions := p.Mesh.Positions
			nVerts := len(positions)
			if nVerts < 3 {
				continue
			}
			if len(p.Mesh.UVs) != nVerts {
				return nil, nil, [3]float64{}, [3]float64{}, errors.New("decalstamp: mesh is missing TEXCOORD_0 UV coordinates")
			}

			partIdx := int32(len(mats))
			bc := p.Material.BaseColor
			baseFactor := [4]float64{float64(bc.X), float64(bc.Y), float64(bc.Z), float64(bc.W)}
			if baseFactor[0] == 0 && baseFactor[1] == 0 && baseFactor[2] == 0 && baseFactor[3] == 0 {
				baseFactor = [4]float64{1, 1, 1, 1}
			} else if baseFactor[3] <= 0 {
				baseFactor[3] = 1
			}
			pm := dsPartMat{baseColor: baseFactor}
			if p.Material.BaseColorTexture != nil && p.Material.BaseColorTexture.Image != nil {
				pm.baseTex = imageToNRGBA(p.Material.BaseColorTexture.Image)
			}
			if p.Material.NormalTexture != nil && p.Material.NormalTexture.Image != nil {
				pm.normalTex = imageToNRGBA(p.Material.NormalTexture.Image)
			}
			if p.Material.MetallicRoughnessTexture != nil && p.Material.MetallicRoughnessTexture.Image != nil {
				pm.ormTex = imageToNRGBA(p.Material.MetallicRoughnessTexture.Image)
			}
			elsewhere := func(s sceneuvsets.Map) *dsElsewhere {
				if at := sceneuvsets.Resolve(&p.Material, s); at.UVSet == 0 && at.Transform.IsIdentity() {
					return nil
				}
				return &dsElsewhere{first: nextID}
			}
			var others []*dsElsewhere
			var otherUVs [][]math3d.Vec2
			if pm.normalTex != nil {
				if pm.normal = elsewhere(sceneuvsets.Normal); pm.normal != nil {
					others, otherUVs = append(others, pm.normal), append(otherUVs, sceneuvsets.Of(&p.Mesh, &p.Material, sceneuvsets.Normal))
				}
			}
			if pm.ormTex != nil {
				if pm.orm = elsewhere(sceneuvsets.MetallicRoughness); pm.orm != nil {
					others, otherUVs = append(others, pm.orm), append(otherUVs, sceneuvsets.Of(&p.Mesh, &p.Material, sceneuvsets.MetallicRoughness))
				}
			}
			mats = append(mats, pm)

			uvs := p.Mesh.UVs
			hasNormals := len(p.Mesh.Normals) == nVerts

			wPos := make([][3]float64, nVerts)
			wNorm := make([][3]float64, nVerts)
			for i, pos := range positions {
				wp := wm.TransformPoint(pos)
				v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				wPos[i] = v
				for a := range 3 {
					if v[a] < sceneMin[a] {
						sceneMin[a] = v[a]
					}
					if v[a] > sceneMax[a] {
						sceneMax[a] = v[a]
					}
				}
				if hasNormals {
					wn := normalMat.MulVec3(p.Mesh.Normals[i])
					wNorm[i] = authormeshbook.LbNorm3([3]float64{float64(wn.X), float64(wn.Y), float64(wn.Z)})
				}
			}

			addTri := func(i0, i1, i2 int) {
				if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= nVerts || i1 >= nVerts || i2 >= nVerts {
					return
				}
				p0, p1, p2 := wPos[i0], wPos[i1], wPos[i2]
				cross := authormeshbook.LbCross3(authormeshbook.LbSub3(p1, p0), authormeshbook.LbSub3(p2, p0))
				cLen := authormeshbook.LbLen3(cross)
				if cLen <= 1e-12 {
					return
				}
				geoN := authormeshbook.LbScale3(cross, 1.0/cLen)
				n0, n1, n2 := geoN, geoN, geoN
				if hasNormals {
					if authormeshbook.LbLen3(wNorm[i0]) > 1e-6 {
						n0 = wNorm[i0]
					}
					if authormeshbook.LbLen3(wNorm[i1]) > 1e-6 {
						n1 = wNorm[i1]
					}
					if authormeshbook.LbLen3(wNorm[i2]) > 1e-6 {
						n2 = wNorm[i2]
					}
				}
				tris = append(tris, dsTri{
					p0:       p0,
					p1:       p1,
					p2:       p2,
					n0:       n0,
					n1:       n1,
					n2:       n2,
					geoN:     geoN,
					uv0:      [2]float64{float64(uvs[i0].X), float64(uvs[i0].Y)},
					uv1:      [2]float64{float64(uvs[i1].X), float64(uvs[i1].Y)},
					uv2:      [2]float64{float64(uvs[i2].X), float64(uvs[i2].Y)},
					centroid: authormeshbook.LbScale3(authormeshbook.LbAdd3(authormeshbook.LbAdd3(p0, p1), p2), 1.0/3.0),
					id:       nextID,
					partIdx:  partIdx,
				})
				for i, e := range others {
					var c [3][2]float64
					for k, vi := range [3]int{i0, i1, i2} {
						c[k] = [2]float64{float64(otherUVs[i][vi].X), float64(otherUVs[i][vi].Y)}
					}
					e.uvs = append(e.uvs, c)
					if e == pm.normal {
						e.turns = append(e.turns, sceneuvsets.NormalTurn(&p.Mesh, &p.Material, [3]int{i0, i1, i2}))
					}
				}
				nextID++
			}

			indices := p.Mesh.Indices
			if len(indices) >= 3 {
				for k := 0; k+2 < len(indices); k += 3 {
					addTri(int(indices[k]), int(indices[k+1]), int(indices[k+2]))
				}
			} else {
				for k := 0; k+2 < nVerts; k += 3 {
					addTri(k, k+1, k+2)
				}
			}
		}
	}

	if len(mats) == 0 {
		return nil, nil, [3]float64{}, [3]float64{}, errors.New("decalstamp: no visible mesh geometry")
	}
	return tris, mats, sceneMin, sceneMax, nil
}

func rasterizeDecalStampTexels(tris []dsTri, size int) []dsTexel {
	texels := make([]dsTexel, size*size)
	fSize := float64(size)

	for i := range tris {
		tri := &tris[i]
		x0, y0 := tri.uv0[0]*fSize, tri.uv0[1]*fSize
		x1, y1 := tri.uv1[0]*fSize, tri.uv1[1]*fSize
		x2, y2 := tri.uv2[0]*fSize, tri.uv2[1]*fSize

		area := (x1-x0)*(y2-y0) - (x2-x0)*(y1-y0)
		if math.Abs(area) < 1e-12 {
			continue
		}
		invArea := 1.0 / area

		minX := max(0, int(math.Floor(min(x0, min(x1, x2)))))
		maxX := min(size-1, int(math.Ceil(max(x0, max(x1, x2)))))
		minY := max(0, int(math.Floor(min(y0, min(y1, y2)))))
		maxY := min(size-1, int(math.Ceil(max(y0, max(y1, y2)))))

		wroteAny := false
		for py := minY; py <= maxY; py++ {
			cy := float64(py) + 0.5
			rowOff := py * size
			for px := minX; px <= maxX; px++ {
				cx := float64(px) + 0.5
				w0 := ((x1-cx)*(y2-cy) - (x2-cx)*(y1-cy)) * invArea
				w1 := ((x2-cx)*(y0-cy) - (x0-cx)*(y2-cy)) * invArea
				w2 := 1.0 - w0 - w1
				if w0 < -1e-5 || w1 < -1e-5 || w2 < -1e-5 {
					continue
				}
				w0 = max(0.0, w0)
				w1 = max(0.0, w1)
				w2 = max(0.0, w2)
				wSum := w0 + w1 + w2
				if wSum <= 0 {
					continue
				}
				invSum := 1.0 / wSum
				w0 *= invSum
				w1 *= invSum
				w2 *= invSum

				pos := authormeshbook.LbAdd3(authormeshbook.LbAdd3(authormeshbook.LbScale3(tri.p0, w0), authormeshbook.LbScale3(tri.p1, w1)), authormeshbook.LbScale3(tri.p2, w2))
				nrm := authormeshbook.LbAdd3(authormeshbook.LbAdd3(authormeshbook.LbScale3(tri.n0, w0), authormeshbook.LbScale3(tri.n1, w1)), authormeshbook.LbScale3(tri.n2, w2))
				if authormeshbook.LbLen3(nrm) > 1e-8 {
					nrm = authormeshbook.LbNorm3(nrm)
				} else {
					nrm = tri.geoN
				}
				texels[rowOff+px] = dsTexel{
					valid:   true,
					triID:   tri.id,
					partIdx: tri.partIdx,
					pos:     pos,
					normal:  nrm,
					w1:      w1,
					w2:      w2,
				}
				wroteAny = true
			}
		}

		if !wroteAny {
			cx := int(math.Floor((x0 + x1 + x2) / 3.0))
			cy := int(math.Floor((y0 + y1 + y2) / 3.0))
			if cx >= 0 && cx < size && cy >= 0 && cy < size {
				idx := cy*size + cx
				if !texels[idx].valid {
					nrm := authormeshbook.LbAdd3(authormeshbook.LbAdd3(tri.n0, tri.n1), tri.n2)
					if authormeshbook.LbLen3(nrm) > 1e-8 {
						nrm = authormeshbook.LbNorm3(nrm)
					} else {
						nrm = tri.geoN
					}
					texels[idx] = dsTexel{
						valid:   true,
						triID:   tri.id,
						partIdx: tri.partIdx,
						pos:     tri.centroid,
						normal:  nrm,
						w1:      1.0 / 3.0,
						w2:      1.0 / 3.0,
					}
				}
			}
		}
	}

	return texels
}

func evalBaseAlbedo(m dsPartMat, u, v float64) [4]float64 {
	if m.baseTex != nil {
		s := sampleBilinearNRGBA(m.baseTex, u, v)
		// Apply linear BaseColor factor in linear space if it differs from white.
		if m.baseColor[0] != 1 || m.baseColor[1] != 1 || m.baseColor[2] != 1 || m.baseColor[3] != 1 {
			s[0] = authormeshbook.LinearToSRGBChannel(authormeshbook.SrgbToLinearChannel(s[0]) * m.baseColor[0])
			s[1] = authormeshbook.LinearToSRGBChannel(authormeshbook.SrgbToLinearChannel(s[1]) * m.baseColor[1])
			s[2] = authormeshbook.LinearToSRGBChannel(authormeshbook.SrgbToLinearChannel(s[2]) * m.baseColor[2])
			s[3] = authormeshbook.LbClamp01(s[3] * m.baseColor[3])
		}
		return s
	}
	return [4]float64{
		authormeshbook.LinearToSRGBChannel(m.baseColor[0]),
		authormeshbook.LinearToSRGBChannel(m.baseColor[1]),
		authormeshbook.LinearToSRGBChannel(m.baseColor[2]),
		authormeshbook.LbClamp01(m.baseColor[3]),
	}
}

func compositeRGBA(dst, src [4]float64, alpha float64, mode DecalBlendMode) [4]float64 {
	a := authormeshbook.LbClamp01(alpha)
	invA := 1.0 - a
	switch mode {
	case DecalBlendMultiply:
		return [4]float64{
			authormeshbook.LbClamp01(dst[0]*invA + (dst[0]*src[0])*a),
			authormeshbook.LbClamp01(dst[1]*invA + (dst[1]*src[1])*a),
			authormeshbook.LbClamp01(dst[2]*invA + (dst[2]*src[2])*a),
			authormeshbook.LbClamp01(max(dst[3], a)),
		}
	case DecalBlendAdd:
		return [4]float64{
			authormeshbook.LbClamp01(dst[0] + src[0]*a),
			authormeshbook.LbClamp01(dst[1] + src[1]*a),
			authormeshbook.LbClamp01(dst[2] + src[2]*a),
			authormeshbook.LbClamp01(dst[3] + a*(1.0-dst[3])),
		}
	default: // over
		return [4]float64{
			authormeshbook.LbClamp01(src[0]*a + dst[0]*invA),
			authormeshbook.LbClamp01(src[1]*a + dst[1]*invA),
			authormeshbook.LbClamp01(src[2]*a + dst[2]*invA),
			authormeshbook.LbClamp01(a + dst[3]*invA),
		}
	}
}

func dilateDecalBuffers(size, passes int, valid []bool, albedoBuf [][4]float64, normalBuf, ormBuf [][3]float64) int {
	if passes <= 0 {
		return 0
	}
	n := size * size
	nextValid := make([]bool, n)
	copy(nextValid, valid)
	nextAlbedo := make([][4]float64, n)
	copy(nextAlbedo, albedoBuf)

	var nextNormal, nextORM [][3]float64
	if normalBuf != nil {
		nextNormal = make([][3]float64, n)
		copy(nextNormal, normalBuf)
	}
	if ormBuf != nil {
		nextORM = make([][3]float64, n)
		copy(nextORM, ormBuf)
	}

	totalDilated := 0
	for range passes {
		filled := 0
		for py := range size {
			rowOff := py * size
			for px := range size {
				idx := rowOff + px
				if valid[idx] {
					continue
				}
				var sumA [4]float64
				var sumN, sumO [3]float64
				count := 0
				for dy := -1; dy <= 1; dy++ {
					ny := py + dy
					if ny < 0 || ny >= size {
						continue
					}
					nRow := ny * size
					for dx := -1; dx <= 1; dx++ {
						if dx == 0 && dy == 0 {
							continue
						}
						nx := px + dx
						if nx < 0 || nx >= size {
							continue
						}
						nIdx := nRow + nx
						if !valid[nIdx] {
							continue
						}
						a := albedoBuf[nIdx]
						sumA[0] += a[0]
						sumA[1] += a[1]
						sumA[2] += a[2]
						sumA[3] += a[3]
						if normalBuf != nil {
							sumN = authormeshbook.LbAdd3(sumN, normalBuf[nIdx])
						}
						if ormBuf != nil {
							sumO = authormeshbook.LbAdd3(sumO, ormBuf[nIdx])
						}
						count++
					}
				}
				if count > 0 {
					inv := 1.0 / float64(count)
					nextAlbedo[idx] = [4]float64{sumA[0] * inv, sumA[1] * inv, sumA[2] * inv, sumA[3] * inv}
					if normalBuf != nil {
						nextNormal[idx] = authormeshbook.LbNorm3(sumN)
					}
					if ormBuf != nil {
						nextORM[idx] = authormeshbook.LbScale3(sumO, inv)
					}
					nextValid[idx] = true
					filled++
				}
			}
		}
		if filled == 0 {
			break
		}
		totalDilated += filled
		copy(valid, nextValid)
		copy(albedoBuf, nextAlbedo)
		if normalBuf != nil {
			copy(normalBuf, nextNormal)
		}
		if ormBuf != nil {
			copy(ormBuf, nextORM)
		}
	}
	return totalDilated
}

func imageToNRGBA(img image.Image) *image.NRGBA {
	if nrgba, ok := img.(*image.NRGBA); ok && nrgba.Rect.Min.X == 0 && nrgba.Rect.Min.Y == 0 {
		return nrgba
	}
	b := img.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return dst
}

func sampleBilinearNRGBA(img *image.NRGBA, u, v float64) [4]float64 {
	w := img.Rect.Dx()
	h := img.Rect.Dy()
	if w <= 0 || h <= 0 {
		return [4]float64{}
	}
	fx := authormeshbook.LbClamp01(u)*float64(w) - 0.5
	fy := authormeshbook.LbClamp01(v)*float64(h) - 0.5
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)
	x1 := x0 + 1
	y1 := y0 + 1
	x0 = max(0, min(w-1, x0))
	x1 = max(0, min(w-1, x1))
	y0 = max(0, min(h-1, y0))
	y1 = max(0, min(h-1, y1))

	p00 := readNRGBAPixel(img, x0, y0)
	p10 := readNRGBAPixel(img, x1, y0)
	p01 := readNRGBAPixel(img, x0, y1)
	p11 := readNRGBAPixel(img, x1, y1)

	w00 := (1 - tx) * (1 - ty)
	w10 := tx * (1 - ty)
	w01 := (1 - tx) * ty
	w11 := tx * ty

	var out [4]float64
	for c := range 4 {
		out[c] = p00[c]*w00 + p10[c]*w10 + p01[c]*w01 + p11[c]*w11
	}
	return out
}

func readNRGBAPixel(img *image.NRGBA, x, y int) [4]float64 {
	off := y*img.Stride + x*4
	const inv255 = 1.0 / 255.0
	return [4]float64{
		float64(img.Pix[off+0]) * inv255,
		float64(img.Pix[off+1]) * inv255,
		float64(img.Pix[off+2]) * inv255,
		float64(img.Pix[off+3]) * inv255,
	}
}

func dsSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := authormeshbook.LbClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func dsQuantizeU8(v float64) uint8 {
	return uint8(math.Round(authormeshbook.LbClamp01(v) * 255.0))
}
