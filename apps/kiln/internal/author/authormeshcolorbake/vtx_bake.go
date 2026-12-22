package authormeshcolorbake

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const vbakWeldTol = 1e-5

type vbakPartData struct {
	part      *scenemodel.Part
	wPos      [][3]float64
	wNorm     [][3]float64
	weldedIDs []int
	flip      bool
}

type vbakWeldKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type vbakTriangle struct {
	a, b, c [3]float64
	bMin    [3]float64
	bMax    [3]float64
	cent    [3]float64
}

func vbakLoadGLB(path string) (*scenemodel.Built, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(absPath); err != nil {
		return nil, err
	}
	dir := filepath.Dir(absPath)
	base := filepath.Base(absPath)
	wrapper := filepath.Join(dir, "_kiln_vtxbake_wrapper.scene.yaml")
	sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML("asset", "asset", base), scenecore2.LoadOptions{FS: os.DirFS(dir)})
	if err != nil {
		return nil, err
	}
	if diag.HasErrors(ds) {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return nil, errors.New(d.Message)
			}
		}
	}
	if sc == nil || sc.Built == nil {
		return nil, errors.New("empty built scene")
	}
	return sc.Built, nil
}

func vbakWriteAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kiln-vtxbake-*.tmp")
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

func vbakCollectParts(b *scenemodel.Built) ([]vbakPartData, [3]float64, [3]float64, int) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	var parts []vbakPartData
	totalVerts := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		wm := math3d.Mat4Identity()
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
		}
		nmat, flip := vbakNormalMatrix(wm)

		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			wPos := make([][3]float64, n)
			for i, v := range p.Mesh.Positions {
				wp := wm.TransformPoint(v)
				pt := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				wPos[i] = pt
				for k := range 3 {
					if pt[k] < bMin[k] {
						bMin[k] = pt[k]
					}
					if pt[k] > bMax[k] {
						bMax[k] = pt[k]
					}
				}
			}

			wNorm := make([][3]float64, n)
			hasNormals := len(p.Mesh.Normals) == n
			if hasNormals {
				for i, nm := range p.Mesh.Normals {
					tn := vbakMulMat3Vec(nmat, [3]float64{float64(nm.X), float64(nm.Y), float64(nm.Z)})
					if vbakVecLen(tn) > 1e-12 {
						wNorm[i] = vbakVecNorm(tn)
					}
				}
			}

			// Fallback to area-weighted face normals for any missing or zero-length vertex normal.
			needFallback := !hasNormals
			if !needFallback {
				for i := range n {
					if vbakVecLen(wNorm[i]) < 1e-12 {
						needFallback = true
						break
					}
				}
			}
			if needFallback {
				accum := make([][3]float64, n)
				tris := vbakPartTriangles(p, n)
				for _, t := range tris {
					a, bb, c := wPos[t[0]], wPos[t[1]], wPos[t[2]]
					if flip {
						bb, c = c, bb
					}
					fn := vbakVecCross(vbakVecSub(bb, a), vbakVecSub(c, a))
					accum[t[0]] = vbakVecAdd(accum[t[0]], fn)
					accum[t[1]] = vbakVecAdd(accum[t[1]], fn)
					accum[t[2]] = vbakVecAdd(accum[t[2]], fn)
				}
				for i := range n {
					if vbakVecLen(wNorm[i]) < 1e-12 {
						if vbakVecLen(accum[i]) > 1e-12 {
							wNorm[i] = vbakVecNorm(accum[i])
						} else {
							wNorm[i] = [3]float64{0, 1, 0}
						}
					}
				}
			}

			parts = append(parts, vbakPartData{
				part:  p,
				wPos:  wPos,
				wNorm: wNorm,
				flip:  flip,
			})
			totalVerts += n
		}
	}
	return parts, bMin, bMax, totalVerts
}

func vbakPartTriangles(p *scenemodel.Part, n int) [][3]int {
	if len(p.Mesh.Indices) >= 3 {
		out := make([][3]int, 0, len(p.Mesh.Indices)/3)
		for i := 0; i+2 < len(p.Mesh.Indices); i += 3 {
			i0 := int(p.Mesh.Indices[i])
			i1 := int(p.Mesh.Indices[i+1])
			i2 := int(p.Mesh.Indices[i+2])
			if i0 >= 0 && i0 < n && i1 >= 0 && i1 < n && i2 >= 0 && i2 < n {
				out = append(out, [3]int{i0, i1, i2})
			}
		}
		return out
	}
	out := make([][3]int, 0, n/3)
	for i := 0; i+2 < n; i += 3 {
		out = append(out, [3]int{i, i + 1, i + 2})
	}
	return out
}

func vbakBuildTopology(parts []vbakPartData) ([][3]float64, [][3]float64, [][]int, []int, int, []vbakTriangle) {
	weldMap := make(map[vbakWeldKey]int)
	var weldedPos [][3]float64
	var weldedNormAccum [][3]float64

	for pi := range parts {
		pd := &parts[pi]
		n := len(pd.wPos)
		pd.weldedIDs = make([]int, n)
		for i := range n {
			pos := pd.wPos[i]
			key := vbakWeldKey{
				X: int64(math.Round(pos[0] / vbakWeldTol)),
				Y: int64(math.Round(pos[1] / vbakWeldTol)),
				Z: int64(math.Round(pos[2] / vbakWeldTol)),
			}
			id, ok := weldMap[key]
			if !ok {
				id = len(weldedPos)
				weldMap[key] = id
				weldedPos = append(weldedPos, pos)
				weldedNormAccum = append(weldedNormAccum, [3]float64{})
			}
			pd.weldedIDs[i] = id
			weldedNormAccum[id] = vbakVecAdd(weldedNormAccum[id], pd.wNorm[i])
		}
	}

	numW := len(weldedPos)
	adjSets := make([]map[int]struct{}, numW)
	var allTris []vbakTriangle

	addEdge := func(u, v int) {
		if u == v {
			return
		}
		if adjSets[u] == nil {
			adjSets[u] = make(map[int]struct{})
		}
		if adjSets[v] == nil {
			adjSets[v] = make(map[int]struct{})
		}
		adjSets[u][v] = struct{}{}
		adjSets[v][u] = struct{}{}
	}

	faceNormAccum := make([][3]float64, numW)
	for pi := range parts {
		pd := &parts[pi]
		tris := vbakPartTriangles(pd.part, len(pd.wPos))
		for _, t := range tris {
			i0, i1, i2 := t[0], t[1], t[2]
			if pd.flip {
				i1, i2 = i2, i1
			}
			a, bb, c := pd.wPos[i0], pd.wPos[i1], pd.wPos[i2]
			w0, w1, w2 := pd.weldedIDs[i0], pd.weldedIDs[i1], pd.weldedIDs[i2]
			addEdge(w0, w1)
			addEdge(w1, w2)
			addEdge(w2, w0)

			fn := vbakVecCross(vbakVecSub(bb, a), vbakVecSub(c, a))
			if vbakVecLen(fn) > 1e-14 {
				faceNormAccum[w0] = vbakVecAdd(faceNormAccum[w0], fn)
				faceNormAccum[w1] = vbakVecAdd(faceNormAccum[w1], fn)
				faceNormAccum[w2] = vbakVecAdd(faceNormAccum[w2], fn)

				bMin := [3]float64{
					math.Min(a[0], math.Min(bb[0], c[0])),
					math.Min(a[1], math.Min(bb[1], c[1])),
					math.Min(a[2], math.Min(bb[2], c[2])),
				}
				bMax := [3]float64{
					math.Max(a[0], math.Max(bb[0], c[0])),
					math.Max(a[1], math.Max(bb[1], c[1])),
					math.Max(a[2], math.Max(bb[2], c[2])),
				}
				cent := [3]float64{
					(a[0] + bb[0] + c[0]) / 3.0,
					(a[1] + bb[1] + c[1]) / 3.0,
					(a[2] + bb[2] + c[2]) / 3.0,
				}
				allTris = append(allTris, vbakTriangle{a: a, b: bb, c: c, bMin: bMin, bMax: bMax, cent: cent})
			}
		}
	}

	weldedSmoothNorm := make([][3]float64, numW)
	weldedNeighbors := make([][]int, numW)
	for i := range numW {
		if vbakVecLen(faceNormAccum[i]) > 1e-12 {
			weldedSmoothNorm[i] = vbakVecNorm(faceNormAccum[i])
		} else if vbakVecLen(weldedNormAccum[i]) > 1e-12 {
			weldedSmoothNorm[i] = vbakVecNorm(weldedNormAccum[i])
		} else {
			weldedSmoothNorm[i] = [3]float64{0, 1, 0}
		}
		if len(adjSets[i]) > 0 {
			nbrs := make([]int, 0, len(adjSets[i]))
			for nb := range adjSets[i] {
				nbrs = append(nbrs, nb)
			}
			sort.Ints(nbrs)
			weldedNeighbors[i] = nbrs
		}
	}

	// Connected components via deterministic BFS over welded vertex indices.
	islandOfWelded := make([]int, numW)
	for i := range numW {
		islandOfWelded[i] = -1
	}
	islandCount := 0
	queue := make([]int, 0, numW)
	for start := range numW {
		if islandOfWelded[start] >= 0 {
			continue
		}
		islandOfWelded[start] = islandCount
		queue = append(queue[:0], start)
		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			for _, nb := range weldedNeighbors[cur] {
				if islandOfWelded[nb] < 0 {
					islandOfWelded[nb] = islandCount
					queue = append(queue, nb)
				}
			}
		}
		islandCount++
	}

	return weldedPos, weldedSmoothNorm, weldedNeighbors, islandOfWelded, islandCount, allTris
}

func vbakClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func vbakPackColor(c math3d.Vec4) core.Color {
	toByte := func(v float32) core.Color {
		return core.Color(math.Round(vbakClamp01(float64(v)) * 255.0))
	}
	return (toByte(c.X) << 24) | (toByte(c.Y) << 16) | (toByte(c.Z) << 8) | toByte(c.W)
}

func vbakNormalMatrix(m math3d.Mat4) ([9]float64, bool) {
	a00, a01, a02 := float64(m[0]), float64(m[4]), float64(m[8])
	a10, a11, a12 := float64(m[1]), float64(m[5]), float64(m[9])
	a20, a21, a22 := float64(m[2]), float64(m[6]), float64(m[10])

	c00 := a11*a22 - a12*a21
	c01 := -(a10*a22 - a12*a20)
	c02 := a10*a21 - a11*a20
	c10 := -(a01*a22 - a02*a21)
	c11 := a00*a22 - a02*a20
	c12 := -(a00*a21 - a01*a20)
	c20 := a01*a12 - a02*a11
	c21 := -(a00*a12 - a02*a10)
	c22 := a00*a11 - a01*a10

	det := a00*c00 + a01*c01 + a02*c02
	if math.Abs(det) < 1e-12 {
		return [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}, false
	}
	invDet := 1.0 / det
	return [9]float64{
		c00 * invDet, c01 * invDet, c02 * invDet,
		c10 * invDet, c11 * invDet, c12 * invDet,
		c20 * invDet, c21 * invDet, c22 * invDet,
	}, det < 0
}

func vbakMulMat3Vec(m [9]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0]*v[0] + m[1]*v[1] + m[2]*v[2],
		m[3]*v[0] + m[4]*v[1] + m[5]*v[2],
		m[6]*v[0] + m[7]*v[1] + m[8]*v[2],
	}
}

func vbakVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func vbakVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func vbakVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func vbakVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func vbakVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func vbakVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func vbakVecNorm(a [3]float64) [3]float64 {
	l := vbakVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}
