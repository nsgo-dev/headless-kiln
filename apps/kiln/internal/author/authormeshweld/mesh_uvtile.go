package authormeshweld

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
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
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	muvtlDefaultTextureSize = 1024
	muvtlMinTextureSize     = 16
	muvtlMinUDIM            = 1001
	muvtlMaxUDIM            = 1100
	muvtlAreaEps            = 1e-12
)

// MeshUVTileOptions configures TileMeshUVBuilt and TileMeshUVGLB.
type MeshUVTileOptions struct {
	// UVChannel selects the UV set to modify: 0 for TEXCOORD_0 (default) or 1 for TEXCOORD_1.
	UVChannel int
	// TargetTexelDensity calibrates area-weighted texel density in px/m (> 0 to enable, 0 disables).
	TargetTexelDensity float64
	// TextureSize is the reference square texture resolution in pixels (>= 16, default 1024).
	TextureSize int
	// RepeatU and RepeatV are non-zero UV tiling multipliers (default 1.0, 1.0).
	RepeatU float64
	RepeatV float64
	// UDIM offsets UVs into a standard UDIM tile in [1001, 1100] (0 disables).
	UDIM int
	// Match is an optional case-insensitive substring filter on material names.
	Match string
	// PerIsland scales each UV island around its own centroid during texel-density calibration.
	PerIsland bool
}

// DefaultMeshUVTileOptions returns the default UV tiling and texel-density calibration options.
func DefaultMeshUVTileOptions() MeshUVTileOptions {
	return MeshUVTileOptions{
		UVChannel:          0,
		TargetTexelDensity: 0,
		TextureSize:        muvtlDefaultTextureSize,
		RepeatU:            1.0,
		RepeatV:            1.0,
		UDIM:               0,
	}
}

// MeshUVTileReport summarizes a TileMeshUVBuilt or TileMeshUVGLB run.
type MeshUVTileReport struct {
	Input              string     `json:"input,omitempty"`
	Output             string     `json:"output,omitempty"`
	UVChannel          int        `json:"uvChannel"`
	Vertices           int        `json:"vertices"`
	Triangles          int        `json:"triangles"`
	TextureSize        int        `json:"textureSize"`
	TexelDensityBefore float64    `json:"texelDensityBefore"`
	TexelDensityAfter  float64    `json:"texelDensityAfter"`
	ScaleFactorApplied float64    `json:"scaleFactorApplied"`
	UDIM               int        `json:"udim"`
	UVMin              [2]float64 `json:"uvMin"`
	UVMax              [2]float64 `json:"uvMax"`
}

func muvtlValidateOptions(opts MeshUVTileOptions) error {
	if opts.UVChannel != 0 && opts.UVChannel != 1 {
		return fmt.Errorf("meshuvtile: uv-channel must be 0 or 1, got %d", opts.UVChannel)
	}
	if !muvtlIsFinite(opts.TargetTexelDensity) || opts.TargetTexelDensity < 0 {
		return fmt.Errorf("meshuvtile: texel-density must be finite and >= 0, got %v", opts.TargetTexelDensity)
	}
	if opts.TextureSize < muvtlMinTextureSize {
		return fmt.Errorf("meshuvtile: tex-size must be >= %d, got %d", muvtlMinTextureSize, opts.TextureSize)
	}
	if !muvtlIsFinite(opts.RepeatU) || opts.RepeatU == 0 {
		return fmt.Errorf("meshuvtile: repeat-u must be finite and non-zero, got %v", opts.RepeatU)
	}
	if !muvtlIsFinite(opts.RepeatV) || opts.RepeatV == 0 {
		return fmt.Errorf("meshuvtile: repeat-v must be finite and non-zero, got %v", opts.RepeatV)
	}
	if opts.UDIM != 0 && (opts.UDIM < muvtlMinUDIM || opts.UDIM > muvtlMaxUDIM) {
		return fmt.Errorf("meshuvtile: udim must be 0 or in [%d, %d], got %d", muvtlMinUDIM, muvtlMaxUDIM, opts.UDIM)
	}
	return nil
}

type muvtlPartRef struct {
	part  *scenemodel.Part
	wm    math3d.Mat4
	hasWM bool
}

// TileMeshUVBuilt calibrates texel density, applies UV repeat tiling, and offsets UVs into a
// UDIM tile on matching parts in b in place. All other attributes, materials, node hierarchy,
// and animations are preserved.
func TileMeshUVBuilt(b *scenemodel.Built, opts MeshUVTileOptions) (MeshUVTileReport, error) {
	if b == nil {
		return MeshUVTileReport{}, errors.New("meshuvtile: nil built scene")
	}
	if err := muvtlValidateOptions(opts); err != nil {
		return MeshUVTileReport{}, err
	}

	rep := MeshUVTileReport{
		UVChannel:          opts.UVChannel,
		TextureSize:        opts.TextureSize,
		ScaleFactorApplied: 1.0,
		UDIM:               opts.UDIM,
	}

	matchLower := strings.ToLower(strings.TrimSpace(opts.Match))
	var partMatNames map[*scenemodel.Part]string
	if matchLower != "" {
		partMatNames = muvtlResolvePartMaterialNames(b)
	}
	ident := math3d.Mat4Identity()

	var refs []muvtlPartRef
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var wm math3d.Mat4
		hasWM := false
		if d.Node != nil {
			m := d.Node.WorldMatrix()
			if m != ident {
				wm = m
				hasWM = true
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			if matchLower != "" {
				matName := p.Material.Name
				if matName == "" {
					matName = partMatNames[p]
				}
				if !strings.Contains(strings.ToLower(matName), matchLower) {
					continue
				}
			}
			uvs := muvtlChannelSlice(&p.Mesh, opts.UVChannel)
			if len(uvs) != n {
				continue
			}
			refs = append(refs, muvtlPartRef{part: p, wm: wm, hasWM: hasWM})
		}
	}

	if len(refs) == 0 {
		return rep, nil
	}

	// Pass 1: measure vertices, triangles, total world area and total UV area before transformation.
	var totalWorldArea, totalUVAreaBefore float64
	for _, ref := range refs {
		m := &ref.part.Mesh
		rep.Vertices += len(m.Positions)
		tris, wArea, uvArea := muvtlMeasureAreas(m, opts.UVChannel, ref.wm, ref.hasWM)
		rep.Triangles += tris
		totalWorldArea += wArea
		totalUVAreaBefore += uvArea
	}

	tdBefore := muvtlTexelDensity(opts.TextureSize, totalUVAreaBefore, totalWorldArea)
	rep.TexelDensityBefore = muvtlCleanZero64(tdBefore)

	scaleFactor := 1.0
	if opts.TargetTexelDensity > 0 && tdBefore > 0 {
		scaleFactor = opts.TargetTexelDensity / tdBefore
	}
	rep.ScaleFactorApplied = muvtlCleanZero64(scaleFactor)

	var tileU, tileV float64
	if opts.UDIM != 0 {
		idx := opts.UDIM - muvtlMinUDIM
		tileU = float64(idx % 10)
		tileV = float64(idx / 10)
	}

	// Pass 2: apply texel-density scale, repeat tiling, and UDIM offset.
	var uvMin, uvMax [2]float64
	hasBounds := false
	for _, ref := range refs {
		muvtlTransformMeshUVs(&ref.part.Mesh, opts.UVChannel, scaleFactor, opts.RepeatU, opts.RepeatV, tileU, tileV, opts.PerIsland, &uvMin, &uvMax, &hasBounds)
		for li := range ref.part.LODs {
			lodMesh := &ref.part.LODs[li].Mesh
			if len(muvtlChannelSlice(lodMesh, opts.UVChannel)) == len(lodMesh.Positions) && len(lodMesh.Positions) > 0 {
				muvtlTransformMeshUVs(lodMesh, opts.UVChannel, scaleFactor, opts.RepeatU, opts.RepeatV, tileU, tileV, opts.PerIsland, nil, nil, nil)
			}
		}
	}

	// Pass 3: measure texel density after transformation.
	var totalUVAreaAfter float64
	for _, ref := range refs {
		_, _, uvArea := muvtlMeasureAreas(&ref.part.Mesh, opts.UVChannel, ref.wm, ref.hasWM)
		totalUVAreaAfter += uvArea
	}
	rep.TexelDensityAfter = muvtlCleanZero64(muvtlTexelDensity(opts.TextureSize, totalUVAreaAfter, totalWorldArea))

	if hasBounds {
		rep.UVMin = [2]float64{muvtlCleanZero64(uvMin[0]), muvtlCleanZero64(uvMin[1])}
		rep.UVMax = [2]float64{muvtlCleanZero64(uvMax[0]), muvtlCleanZero64(uvMax[1])}
	}
	return rep, nil
}

// TileMeshUVGLB loads inPath, applies texel-density calibration, repeat tiling, and/or UDIM
// offset according to opts, and writes the resulting deterministic GLB atomically to outPath.
func TileMeshUVGLB(inPath, outPath string, opts MeshUVTileOptions) (MeshUVTileReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshUVTileReport{}, errors.New("meshuvtile: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshUVTileReport{}, errors.New("meshuvtile: output path is required")
	}
	if err := muvtlValidateOptions(opts); err != nil {
		return MeshUVTileReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshUVTileReport{}, fmt.Errorf("meshuvtile: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshUVTileReport{}, fmt.Errorf("meshuvtile: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshUVTileReport{}, fmt.Errorf("meshuvtile: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshUVTileReport{}, fmt.Errorf("meshuvtile: load %s: %s", inPath, d.Message)
			}
		}
		return MeshUVTileReport{}, fmt.Errorf("meshuvtile: load %s: empty scene", inPath)
	}

	if sc.MaterialNames != nil {
		for _, d := range sc.Built.Drawables {
			if d == nil {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				if p.Material.Name == "" {
					if name := sc.MaterialNames[p.MaterialID]; name != "" {
						p.Material.Name = name
					}
				}
			}
		}
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := TileMeshUVBuilt(sc.Built, opts)
	if err != nil {
		return MeshUVTileReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshUVTileReport{}, fmt.Errorf("meshuvtile: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshUVTileReport{}, fmt.Errorf("meshuvtile: mkdir: %w", err)
	}
	if err := muvtlWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshUVTileReport{}, fmt.Errorf("meshuvtile: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func muvtlResolvePartMaterialNames(b *scenemodel.Built) map[*scenemodel.Part]string {
	out := map[*scenemodel.Part]string{}
	if b == nil || len(b.Models) == 0 {
		return out
	}
	byNode := make(map[*scene3d.Node]*scenemodel.Drawable, len(b.Drawables))
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil {
			byNode[d.Node] = d
		}
	}
	keys := make([]string, 0, len(b.Models))
	for k := range b.Models {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, mk := range keys {
		m := b.Models[mk]
		if m == nil || m.Doc == nil {
			continue
		}
		for ni, n := range m.Nodes {
			if n == nil || ni >= len(m.Doc.Nodes) {
				continue
			}
			d := byNode[n]
			if d == nil {
				continue
			}
			meshIdx := m.Doc.Nodes[ni].Mesh
			if meshIdx < 0 || meshIdx >= len(m.Doc.Meshes) {
				continue
			}
			var mats []int
			for _, prim := range m.Doc.Meshes[meshIdx].Primitives {
				if prim.Mode == gltf.ModeTriangles || prim.Mode == gltf.ModeTriangleStrip || prim.Mode == gltf.ModeTriangleFan {
					mats = append(mats, prim.Material)
				}
			}
			if len(mats) != len(d.Parts) {
				continue
			}
			for pi, mi := range mats {
				if mi < 0 || mi >= len(m.Doc.Materials) {
					continue
				}
				name := m.Doc.Materials[mi].Name
				if name == "" {
					name = fmt.Sprintf("material_%d", mi)
				}
				out[&d.Parts[pi]] = name
			}
		}
	}
	return out
}

func muvtlChannelSlice(m *render3d.Mesh, channel int) []math3d.Vec2 {
	if channel == 1 {
		return m.UV2s
	}
	return m.UVs
}

func muvtlMeasureAreas(m *render3d.Mesh, channel int, wm math3d.Mat4, hasWM bool) (triCount int, worldArea float64, uvArea float64) {
	n := len(m.Positions)
	uvs := muvtlChannelSlice(m, channel)
	if n < 3 || len(uvs) != n {
		return 0, 0, 0
	}

	worldPos := make([][3]float64, n)
	validPos := make([]bool, n)
	for i, pos := range m.Positions {
		wp := pos
		if hasWM {
			wp = wm.TransformPoint(pos)
		}
		if muvtlIsFiniteVec3(wp) {
			worldPos[i] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
			validPos[i] = true
		}
	}

	indices := m.Indices
	indexed := len(indices) >= 3
	nTris := 0
	if indexed {
		nTris = len(indices) / 3
	} else if len(indices) == 0 {
		nTris = n / 3
	}

	for t := 0; t < nTris; t++ {
		var i0, i1, i2 int
		if indexed {
			i0 = int(indices[t*3])
			i1 = int(indices[t*3+1])
			i2 = int(indices[t*3+2])
		} else {
			i0 = t * 3
			i1 = t*3 + 1
			i2 = t*3 + 2
		}
		if i0 < 0 || i0 >= n || i1 < 0 || i1 >= n || i2 < 0 || i2 >= n {
			continue
		}
		triCount++
		if !validPos[i0] || !validPos[i1] || !validPos[i2] {
			continue
		}
		if !muvtlIsFiniteVec2(uvs[i0]) || !muvtlIsFiniteVec2(uvs[i1]) || !muvtlIsFiniteVec2(uvs[i2]) {
			continue
		}
		wA := muvtlTriArea3D(worldPos[i0], worldPos[i1], worldPos[i2])
		uA := muvtlTriArea2D(uvs[i0], uvs[i1], uvs[i2])
		if muvtlIsFinite(wA) && wA > muvtlAreaEps {
			worldArea += wA
			if muvtlIsFinite(uA) && uA > 0 {
				uvArea += uA
			}
		}
	}
	return triCount, worldArea, uvArea
}

func muvtlTransformMeshUVs(
	m *render3d.Mesh,
	channel int,
	scaleFactor, repeatU, repeatV, tileU, tileV float64,
	perIsland bool,
	bMin, bMax *[2]float64,
	hasBounds *bool,
) {
	uvs := muvtlChannelSlice(m, channel)
	if len(uvs) == 0 {
		return
	}

	var centroids [][2]float64
	if perIsland && scaleFactor != 1.0 {
		centroids = muvtlIslandCentroids(m, uvs)
	}

	for i, uv := range uvs {
		if !muvtlIsFiniteVec2(uv) {
			continue
		}
		u := float64(uv.X)
		v := float64(uv.Y)
		if centroids != nil {
			cu, cv := centroids[i][0], centroids[i][1]
			u = cu + (u-cu)*scaleFactor
			v = cv + (v-cv)*scaleFactor
		} else {
			u *= scaleFactor
			v *= scaleFactor
		}
		u = u*repeatU + tileU
		v = v*repeatV + tileV

		out := math3d.Vec2{
			X: muvtlCleanZero32(float32(u)),
			Y: muvtlCleanZero32(float32(v)),
		}
		uvs[i] = out
		if bMin != nil && bMax != nil && hasBounds != nil {
			muvtlIncludeBounds([2]float64{float64(out.X), float64(out.Y)}, bMin, bMax, hasBounds)
		}
	}
}

// muvtlIslandCentroids groups vertices connected by triangle indices into UV islands and
// returns each vertex's island centroid.
func muvtlIslandCentroids(m *render3d.Mesh, uvs []math3d.Vec2) [][2]float64 {
	n := len(uvs)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			if ra < rb {
				parent[rb] = ra
			} else {
				parent[ra] = rb
			}
		}
	}

	indices := m.Indices
	indexed := len(indices) >= 3
	nTris := 0
	if indexed {
		nTris = len(indices) / 3
	} else if len(indices) == 0 {
		nTris = n / 3
	}
	for t := 0; t < nTris; t++ {
		var i0, i1, i2 int
		if indexed {
			i0 = int(indices[t*3])
			i1 = int(indices[t*3+1])
			i2 = int(indices[t*3+2])
		} else {
			i0 = t * 3
			i1 = t*3 + 1
			i2 = t*3 + 2
		}
		if i0 < 0 || i0 >= n || i1 < 0 || i1 >= n || i2 < 0 || i2 >= n {
			continue
		}
		union(i0, i1)
		union(i1, i2)
	}

	sumU := make([]float64, n)
	sumV := make([]float64, n)
	cnt := make([]int, n)
	for i, uv := range uvs {
		if !muvtlIsFiniteVec2(uv) {
			continue
		}
		r := find(i)
		sumU[r] += float64(uv.X)
		sumV[r] += float64(uv.Y)
		cnt[r]++
	}

	out := make([][2]float64, n)
	for i := 0; i < n; i++ {
		r := find(i)
		if cnt[r] > 0 {
			out[i] = [2]float64{sumU[r] / float64(cnt[r]), sumV[r] / float64(cnt[r])}
		}
	}
	return out
}

func muvtlTexelDensity(texSize int, totalUVArea, totalWorldArea float64) float64 {
	if totalWorldArea <= muvtlAreaEps || totalUVArea <= 0 {
		return 0
	}
	td := float64(texSize) * math.Sqrt(totalUVArea/totalWorldArea)
	if !muvtlIsFinite(td) {
		return 0
	}
	return td
}

func muvtlTriArea3D(a, b, c [3]float64) float64 {
	e1x := b[0] - a[0]
	e1y := b[1] - a[1]
	e1z := b[2] - a[2]
	e2x := c[0] - a[0]
	e2y := c[1] - a[1]
	e2z := c[2] - a[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	return 0.5 * math.Sqrt(cx*cx+cy*cy+cz*cz)
}

func muvtlTriArea2D(a, b, c math3d.Vec2) float64 {
	return 0.5 * math.Abs((float64(b.X)-float64(a.X))*(float64(c.Y)-float64(a.Y))-(float64(b.Y)-float64(a.Y))*(float64(c.X)-float64(a.X)))
}

func muvtlIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func muvtlIsFiniteVec2(v math3d.Vec2) bool {
	return muvtlIsFinite(float64(v.X)) && muvtlIsFinite(float64(v.Y))
}

func muvtlIsFiniteVec3(v math3d.Vec3) bool {
	return muvtlIsFinite(float64(v.X)) && muvtlIsFinite(float64(v.Y)) && muvtlIsFinite(float64(v.Z))
}

func muvtlCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func muvtlCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func muvtlIncludeBounds(p [2]float64, bMin, bMax *[2]float64, hasBounds *bool) {
	if !*hasBounds {
		*bMin = p
		*bMax = p
		*hasBounds = true
		return
	}
	bMin[0] = min(bMin[0], p[0])
	bMin[1] = min(bMin[1], p[1])
	bMax[0] = max(bMax[0], p[0])
	bMax[1] = max(bMax[1], p[1])
}

func muvtlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshuvtile-*.tmp")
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
