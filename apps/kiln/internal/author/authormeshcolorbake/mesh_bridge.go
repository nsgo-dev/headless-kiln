package authormeshcolorbake

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mbrgDefaultSegments = 1
	mbrgMinSegments     = 1
	mbrgMaxSegments     = 64
	mbrgDefaultSmooth   = 0.0
	mbrgMinSmooth       = -1.0
	mbrgMaxSmooth       = 1.0
	mbrgWeldScale       = 1e5
	mbrgEps             = 1e-12
)

// MeshBridgeOptions configures BridgeMeshBuilt and BridgeMeshGLB for connecting
// open boundary edge loops with bridge geometry.
type MeshBridgeOptions struct {
	// Segments is the number of longitudinal bridge rings between Loop A and Loop B
	// (default 1, range [1, 64]).
	Segments int
	// Smooth controls cubic Hermite / bulge profile interpolation in [-1, 1]
	// (default 0). Positive values curve outward into a smooth pipe/arch blend;
	// negative values pinch inward.
	Smooth float64
	// Twist shifts the vertex correspondence around Loop B by an integer offset
	// for intentional helical twist (default 0).
	Twist int
	// AllPairs greedily pairs and bridges all mutually closest open boundary loops
	// instead of only the single closest pair (default false).
	AllPairs bool
	// RecomputeNormals recomputes smooth area-weighted normals on the bridged
	// geometry (default true).
	RecomputeNormals bool
	// Merge welds each paired loop onto one shared ring instead of adding faces
	// (Blender Bridge Edge Loops "Merge"); both loops need the same vertex count.
	Merge bool
	// MergeFactor places the merged ring between Loop A (0) and Loop B (1).
	MergeFactor float64
}

// DefaultMeshBridgeOptions returns the default options for BridgeMeshBuilt and BridgeMeshGLB.
func DefaultMeshBridgeOptions() MeshBridgeOptions {
	return MeshBridgeOptions{
		Segments:         mbrgDefaultSegments,
		Smooth:           mbrgDefaultSmooth,
		Twist:            0,
		AllPairs:         false,
		RecomputeNormals: true,
		MergeFactor:      0.5,
	}
}

// MeshBridgeReport summarizes a BridgeMeshBuilt or BridgeMeshGLB run.
type MeshBridgeReport struct {
	// Warnings name the clips that lost their shape keys.
	Warnings        []diag.Diagnostic `json:"-" yaml:"-" xml:"-"`
	Input           string            `json:"input,omitempty"`
	Output          string            `json:"output,omitempty"`
	InputTriangles  int               `json:"inputTriangles"`
	OutputTriangles int               `json:"outputTriangles"`
	DetectedLoops   int               `json:"detectedLoops"`
	BridgedPairs    int               `json:"bridgedPairs"`
	AddedTriangles  int               `json:"addedTriangles"`
	Segments        int               `json:"segments"`
	Smooth          float64           `json:"smooth"`
	Twist           int               `json:"twist"`
	MergedVertices  int               `json:"mergedVertices,omitempty"`
}

func mbrgValidateOptions(o MeshBridgeOptions) error {
	if o.Segments < mbrgMinSegments || o.Segments > mbrgMaxSegments {
		return fmt.Errorf("meshbridge: segments must be in [%d, %d], got %d", mbrgMinSegments, mbrgMaxSegments, o.Segments)
	}
	if !mbrgIsFiniteFloat(o.Smooth) || o.Smooth < mbrgMinSmooth || o.Smooth > mbrgMaxSmooth {
		return fmt.Errorf("meshbridge: smooth must be finite and in [%v, %v], got %v", mbrgMinSmooth, mbrgMaxSmooth, o.Smooth)
	}
	if !mbrgIsFiniteFloat(o.MergeFactor) || o.MergeFactor < 0 || o.MergeFactor > 1 {
		return fmt.Errorf("meshbridge: merge factor must be finite and in [0, 1], got %v", o.MergeFactor)
	}
	return nil
}

type mbrgPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mbrgEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type mbrgBoundaryEdge struct {
	a, b   int // original vertex indices in the part
	sa, sb int // welded spatial IDs in the part
	triN   [3]float64
	contT  [3]float64 // unit tangent continuing outward from the adjacent triangle across edge a->b
}

type mbrgPartRef struct {
	drawableIdx int
	partIdx     int
	part        *scenemodel.Part
	wm          math3d.Mat4
	invWM       math3d.Mat4
	m3          math3d.Mat3
	isIdent     bool
}

type mbrgLoopVertex struct {
	origIdx int        // original vertex index in the owning part
	pos     [3]float64 // world-space position
	norm    [3]float64 // world-space outward surface normal
	contT   [3]float64 // world-space unit continuation tangent
}

type mbrgLoop struct {
	partRefIdx int
	minSpatial int
	verts      []mbrgLoopVertex // ordered closed ring (no duplicate closing vertex)
	centroid   [3]float64
	avgRadius  float64
}

type mbrgLoopPair struct {
	a, b int
	dist float64
}

type mbrgRingSample struct {
	pos   [3]float64
	norm  [3]float64
	u     float64
	v     float64
	origA int // >= 0 if derived from Loop A vertex
	origB int // >= 0 if derived from Loop B vertex
	t     float64
}

// BridgeMeshBuilt detects open boundary edge loops across all visible drawable
// parts in b and bridges the closest compatible pair (or all mutually closest
// pairs when opts.AllPairs is true) in place.
func BridgeMeshBuilt(b *scenemodel.Built, opts MeshBridgeOptions) (MeshBridgeReport, error) {
	if b == nil {
		return MeshBridgeReport{}, errors.New("meshbridge: nil built scene")
	}
	if err := mbrgValidateOptions(opts); err != nil {
		return MeshBridgeReport{}, err
	}

	ident := math3d.Mat4Identity()
	var parts []mbrgPartRef
	inputTris := 0

	for di, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mbrgNodeVisible(d.Node) {
			continue
		}
		wm := ident
		invWM := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
			if !isIdent {
				if inv, ok := wm.Inverse(); ok {
					invWM = inv
				}
			}
		}
		m3 := wm.Mat3()

		for pi := range d.Parts {
			p := &d.Parts[pi]
			tris := mbrgExtractTriangles(&p.Mesh)
			inputTris += len(tris)
			if len(p.Mesh.Positions) == 0 || len(tris) == 0 {
				continue
			}

			parts = append(parts, mbrgPartRef{
				drawableIdx: di,
				partIdx:     pi,
				part:        p,
				wm:          wm,
				invWM:       invWM,
				m3:          m3,
				isIdent:     isIdent,
			})
		}
	}
	loops := mbrgPartsLoops(b, parts)

	if len(loops) < 2 {
		return MeshBridgeReport{}, fmt.Errorf("meshbridge: need at least 2 open boundary loops, found %d", len(loops))
	}

	// Deterministic loop ordering.
	sort.Slice(loops, func(i, j int) bool {
		if loops[i].partRefIdx != loops[j].partRefIdx {
			return loops[i].partRefIdx < loops[j].partRefIdx
		}
		return loops[i].minSpatial < loops[j].minSpatial
	})

	pairs := mbrgSelectPairs(loops, opts.AllPairs)
	if len(pairs) == 0 {
		return MeshBridgeReport{}, fmt.Errorf("meshbridge: no compatible boundary loop pairs found among %d loops", len(loops))
	}

	addedTris := 0
	mergedVerts := 0
	for _, pair := range pairs {
		la := loops[pair.a]
		lb := loops[pair.b]
		if opts.Merge {
			n, err := mbrgMergePair(parts, la, lb, opts)
			if err != nil {
				return MeshBridgeReport{}, err
			}
			mergedVerts += n
			continue
		}
		targetRef := parts[la.partRefIdx]
		nAdded := mbrgBridgePairIntoPart(targetRef, la, lb, opts)
		addedTris += nAdded
	}

	return MeshBridgeReport{
		InputTriangles:  inputTris,
		OutputTriangles: inputTris + addedTris,
		DetectedLoops:   len(loops),
		BridgedPairs:    len(pairs),
		AddedTriangles:  addedTris,
		Segments:        opts.Segments,
		Smooth:          mbrgCleanZero64(opts.Smooth),
		Twist:           opts.Twist,
		MergedVertices:  mergedVerts,
	}, nil
}

// BridgeMeshGLB loads inPath, bridges open boundary edge loops according to opts,
// and writes the resulting GLB atomically to outPath.
func BridgeMeshGLB(inPath, outPath string, opts MeshBridgeOptions) (MeshBridgeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshBridgeReport{}, errors.New("meshbridge: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshBridgeReport{}, errors.New("meshbridge: output path is required")
	}
	if err := mbrgValidateOptions(opts); err != nil {
		return MeshBridgeReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshBridgeReport{}, fmt.Errorf("meshbridge: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshBridgeReport{}, fmt.Errorf("meshbridge: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshBridgeReport{}, fmt.Errorf("meshbridge: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshBridgeReport{}, fmt.Errorf("meshbridge: load %s: %s", inPath, d.Message)
			}
		}
		return MeshBridgeReport{}, fmt.Errorf("meshbridge: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := BridgeMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshBridgeReport{}, err
	}

	rep.Warnings = scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "meshbridge")
	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshBridgeReport{}, fmt.Errorf("meshbridge: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBridgeReport{}, fmt.Errorf("meshbridge: mkdir: %w", err)
	}
	if err := mbrgWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBridgeReport{}, fmt.Errorf("meshbridge: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// --- Boundary Loop Detection ---

// mbrgPartsLoops finds the open loops of each of parts, leaving out the edges where another part of the same LOD level goes on: the border between two materials is no hole.
func mbrgPartsLoops(b *scenemodel.Built, parts []mbrgPartRef) []mbrgLoop {
	borders := map[int]map[[2]mbrgPosKey]int{}
	levels := make([]int, len(parts))
	for i, ref := range parts {
		levels[i] = b.Drawables[ref.drawableIdx].LODLevel()
		held := borders[levels[i]]
		if held == nil {
			held = map[[2]mbrgPosKey]int{}
			borders[levels[i]] = held
		}
		keys := make([]mbrgPosKey, len(ref.part.Mesh.Positions))
		for v, p := range ref.part.Mesh.Positions {
			if !ref.isIdent {
				p = ref.wm.TransformPoint(p)
			}
			keys[v] = mbrgQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
		}
		uses := map[[2]mbrgPosKey]int{}
		for _, t := range mbrgExtractTriangles(&ref.part.Mesh) {
			a, b, c := keys[t[0]], keys[t[1]], keys[t[2]]
			if a == b || b == c || c == a {
				continue
			}
			uses[mbrgBorderKey(a, b)]++
			uses[mbrgBorderKey(b, c)]++
			uses[mbrgBorderKey(c, a)]++
		}
		for e, n := range uses {
			if n == 1 {
				held[e]++
			}
		}
	}
	var loops []mbrgLoop
	for i, ref := range parts {
		held := borders[levels[i]]
		loops = append(loops, mbrgDetectLoops(&ref.part.Mesh, mbrgExtractTriangles(&ref.part.Mesh), ref.wm, ref.m3, ref.isIdent, i, func(a, b mbrgPosKey) bool { return held[mbrgBorderKey(a, b)] > 1 })...)
	}
	return loops
}

// mbrgBorderKey names the edge between the places a and b whichever way it runs.
func mbrgBorderKey(a, b mbrgPosKey) [2]mbrgPosKey {
	if cmp.Or(cmp.Compare(a.X, b.X), cmp.Compare(a.Y, b.Y), cmp.Compare(a.Z, b.Z)) > 0 {
		a, b = b, a
	}
	return [2]mbrgPosKey{a, b}
}

// mbrgDetectLoops finds the open loops of one part, of the edges border does not report as going on in another part.
func mbrgDetectLoops(
	m *render3d.Mesh,
	tris [][3]int,
	wm math3d.Mat4,
	m3 math3d.Mat3,
	isIdent bool,
	partRefIdx int,
	border func(a, b mbrgPosKey) bool,
) []mbrgLoop {
	n := len(m.Positions)
	worldPos := make([][3]float64, n)
	spatialIDs := make([]int, n)
	keys := make([]mbrgPosKey, n)
	keyToSpatial := make(map[mbrgPosKey]int, n)
	numSpatial := 0

	for i, pos := range m.Positions {
		wp := pos
		if !isIdent {
			wp = wm.TransformPoint(pos)
		}
		wx, wy, wz := float64(wp.X), float64(wp.Y), float64(wp.Z)
		worldPos[i] = [3]float64{wx, wy, wz}
		key := mbrgQuantizePos(wx, wy, wz)
		keys[i] = key
		sid, ok := keyToSpatial[key]
		if !ok {
			sid = numSpatial
			keyToSpatial[key] = sid
			numSpatial++
		}
		spatialIDs[i] = sid
	}

	// Count directed half-edges on welded spatial vertices.
	directedCounts := make(map[mbrgEdgeKey]int, len(tris)*3)
	for _, tri := range tris {
		s0, s1, s2 := spatialIDs[tri[0]], spatialIDs[tri[1]], spatialIDs[tri[2]]
		if s0 == s1 || s1 == s2 || s2 == s0 {
			continue
		}
		directedCounts[mbrgEdgeKey{s0, s1}]++
		directedCounts[mbrgEdgeKey{s1, s2}]++
		directedCounts[mbrgEdgeKey{s2, s0}]++
	}

	// Extract boundary half-edges with exactly 1 incident triangle.
	seenEdge := make(map[mbrgEdgeKey]struct{})
	outgoing := make(map[int][]mbrgBoundaryEdge)
	var allEdges []mbrgBoundaryEdge

	for _, tri := range tris {
		p0, p1, p2 := worldPos[tri[0]], worldPos[tri[1]], worldPos[tri[2]]
		triN := mbrgNormalize3(mbrgCross3(mbrgSub3(p1, p0), mbrgSub3(p2, p0)))

		edges := [3][3]int{
			{tri[0], tri[1], tri[2]},
			{tri[1], tri[2], tri[0]},
			{tri[2], tri[0], tri[1]},
		}
		for _, e := range edges {
			a, b, opp := e[0], e[1], e[2]
			sa, sb := spatialIDs[a], spatialIDs[b]
			if sa == sb {
				continue
			}
			if directedCounts[mbrgEdgeKey{sa, sb}] == 1 && directedCounts[mbrgEdgeKey{sb, sa}] == 0 && !border(keys[a], keys[b]) {
				ek := mbrgEdgeKey{sa, sb}
				if _, dup := seenEdge[ek]; dup {
					continue
				}
				seenEdge[ek] = struct{}{}

				// Surface continuation tangent: in triangle plane, perpendicular to edge a->b,
				// pointing away from opposite vertex opp.
				edgeDir := mbrgNormalize3(mbrgSub3(worldPos[b], worldPos[a]))
				contT := mbrgNormalize3(mbrgCross3(edgeDir, triN))
				// Verify it points away from opp.
				toOpp := mbrgSub3(worldPos[opp], worldPos[a])
				if mbrgDot3(contT, toOpp) > 0 {
					contT = mbrgScale3(contT, -1)
				}

				be := mbrgBoundaryEdge{
					a:     a,
					b:     b,
					sa:    sa,
					sb:    sb,
					triN:  triN,
					contT: contT,
				}
				allEdges = append(allEdges, be)
				outgoing[sa] = append(outgoing[sa], be)
			}
		}
	}

	if len(allEdges) < 3 {
		return nil
	}

	// Sort outgoing lists deterministically by sb.
	for sid := range outgoing {
		list := outgoing[sid]
		sort.Slice(list, func(i, j int) bool {
			return list[i].sb < list[j].sb
		})
		outgoing[sid] = list
	}

	// Sort start vertices deterministically.
	startIDs := make([]int, 0, len(outgoing))
	for sid := range outgoing {
		startIDs = append(startIDs, sid)
	}
	sort.Ints(startIDs)

	hasNormals := len(m.Normals) == n
	usedEdge := make(map[mbrgEdgeKey]bool, len(allEdges))
	var loops []mbrgLoop

	for _, startSID := range startIDs {
		for _, firstEdge := range outgoing[startSID] {
			fk := mbrgEdgeKey{firstEdge.sa, firstEdge.sb}
			if usedEdge[fk] {
				continue
			}

			// Trace a closed ring starting at firstEdge.
			var chain []mbrgBoundaryEdge
			cur := firstEdge
			closed := false
			for {
				ck := mbrgEdgeKey{cur.sa, cur.sb}
				if usedEdge[ck] {
					break
				}
				usedEdge[ck] = true
				chain = append(chain, cur)

				if cur.sb == startSID {
					closed = true
					break
				}

				nextList := outgoing[cur.sb]
				found := false
				for _, cand := range nextList {
					if !usedEdge[mbrgEdgeKey{cand.sa, cand.sb}] {
						cur = cand
						found = true
						break
					}
				}
				if !found {
					break
				}
			}

			if !closed || len(chain) < 3 {
				continue
			}

			// Build ordered loop vertices with averaged normals & continuation tangents.
			L := len(chain)
			verts := make([]mbrgLoopVertex, L)
			minSID := chain[0].sa
			var centroid [3]float64

			for i := 0; i < L; i++ {
				prevEdge := chain[(i+L-1)%L]
				currEdge := chain[i]
				if currEdge.sa < minSID {
					minSID = currEdge.sa
				}

				pos := worldPos[currEdge.a]
				centroid = mbrgAdd3(centroid, pos)

				var norm [3]float64
				if hasNormals {
					ln := m.Normals[currEdge.a]
					wn := mbrgLocalNormalToWorld(ln, m3, isIdent)
					if mbrgLen3(wn) > mbrgEps {
						norm = wn
					}
				}
				if mbrgLen3(norm) <= mbrgEps {
					norm = mbrgNormalize3(mbrgAdd3(prevEdge.triN, currEdge.triN))
				}

				contT := mbrgNormalize3(mbrgAdd3(prevEdge.contT, currEdge.contT))
				verts[i] = mbrgLoopVertex{
					origIdx: currEdge.a,
					pos:     pos,
					norm:    norm,
					contT:   contT,
				}
			}

			centroid = mbrgScale3(centroid, 1.0/float64(L))
			avgR := 0.0
			for i := range verts {
				d := mbrgSub3(verts[i].pos, centroid)
				avgR += mbrgLen3(d)
				if mbrgLen3(verts[i].norm) <= mbrgEps {
					verts[i].norm = mbrgNormalize3(d)
				}
			}
			avgR /= float64(L)

			loops = append(loops, mbrgLoop{
				partRefIdx: partRefIdx,
				minSpatial: minSID,
				verts:      verts,
				centroid:   centroid,
				avgRadius:  avgR,
			})
		}
	}

	return loops
}

// --- Loop Pairing ---

func mbrgSelectPairs(loops []mbrgLoop, allPairs bool) []mbrgLoopPair {
	n := len(loops)
	if n < 2 {
		return nil
	}

	candidates := make([]mbrgLoopPair, 0, n*(n-1)/2)
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			d := mbrgLen3(mbrgSub3(loops[i].centroid, loops[j].centroid))
			candidates = append(candidates, mbrgLoopPair{a: i, b: j, dist: d})
		}
	}

	sort.Slice(candidates, func(i, j int) bool {
		if math.Abs(candidates[i].dist-candidates[j].dist) > 1e-9 {
			return candidates[i].dist < candidates[j].dist
		}
		if candidates[i].a != candidates[j].a {
			return candidates[i].a < candidates[j].a
		}
		return candidates[i].b < candidates[j].b
	})

	if !allPairs {
		return candidates[:1]
	}

	used := make([]bool, n)
	var chosen []mbrgLoopPair
	for _, c := range candidates {
		if used[c.a] || used[c.b] {
			continue
		}
		used[c.a] = true
		used[c.b] = true
		chosen = append(chosen, c)
	}
	return chosen
}

// --- Loop Alignment & Arc-Length Parameterization ---

func mbrgArcLengths(verts []mbrgLoopVertex) ([]float64, float64) {
	n := len(verts)
	cum := make([]float64, n+1)
	total := 0.0
	for i := 0; i < n; i++ {
		next := (i + 1) % n
		total += mbrgLen3(mbrgSub3(verts[next].pos, verts[i].pos))
		cum[i+1] = total
	}
	if total <= mbrgEps {
		for i := 0; i <= n; i++ {
			cum[i] = float64(i) / float64(n)
		}
		return cum, 0
	}
	for i := 0; i <= n; i++ {
		cum[i] /= total
	}
	cum[n] = 1.0
	return cum, total
}

func mbrgReverseVerts(verts []mbrgLoopVertex) []mbrgLoopVertex {
	n := len(verts)
	out := make([]mbrgLoopVertex, n)
	for i := 0; i < n; i++ {
		out[i] = verts[(n-i)%n]
	}
	return out
}

func mbrgRotateVerts(verts []mbrgLoopVertex, shift int) []mbrgLoopVertex {
	n := len(verts)
	s := ((shift % n) + n) % n
	if s == 0 {
		out := make([]mbrgLoopVertex, n)
		copy(out, verts)
		return out
	}
	out := make([]mbrgLoopVertex, n)
	for i := 0; i < n; i++ {
		out[i] = verts[(i+s)%n]
	}
	return out
}

func mbrgSampleLoopAtT(verts []mbrgLoopVertex, cumT []float64, t float64) mbrgLoopVertex {
	n := len(verts)
	if n == 0 {
		return mbrgLoopVertex{}
	}
	t = t - math.Floor(t)
	if t < 0 {
		t += 1.0
	}
	if t >= 1.0 {
		t = 0
	}

	// Binary search for segment containing t.
	lo, hi := 0, n-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if cumT[mid] <= t {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	i0 := lo
	i1 := (i0 + 1) % n
	t0 := cumT[i0]
	t1 := cumT[i0+1]
	frac := 0.0
	if t1-t0 > mbrgEps {
		frac = (t - t0) / (t1 - t0)
		if frac < 0 {
			frac = 0
		} else if frac > 1 {
			frac = 1
		}
	}

	v0, v1 := verts[i0], verts[i1]
	pos := mbrgLerp3(v0.pos, v1.pos, frac)
	norm := mbrgNormalize3(mbrgLerp3(v0.norm, v1.norm, frac))
	if mbrgLen3(norm) <= mbrgEps {
		norm = v0.norm
	}
	contT := mbrgNormalize3(mbrgLerp3(v0.contT, v1.contT, frac))
	if mbrgLen3(contT) <= mbrgEps {
		contT = v0.contT
	}
	orig := v0.origIdx
	if frac > 0.5 {
		orig = v1.origIdx
	}
	return mbrgLoopVertex{
		origIdx: orig,
		pos:     pos,
		norm:    norm,
		contT:   contT,
	}
}

// mbrgAlignLoopB finds the orientation (forward vs reversed) and starting vertex
// of Loop B that minimizes total squared bridge edge length against Loop A, then
// applies the user-requested integer Twist offset.
func mbrgAlignLoopB(loopA, loopB []mbrgLoopVertex, twist int) []mbrgLoopVertex {
	nA := len(loopA)
	nB := len(loopB)
	cumA, _ := mbrgArcLengths(loopA)

	bestCost := math.Inf(1)
	bestRev := false
	bestShift := 0

	// For very large loops, subsample Loop A during alignment search for speed.
	sampleStep := 1
	if nA > 128 {
		sampleStep = nA / 64
	}

	for _, rev := range []bool{false, true} {
		candB := loopB
		if rev {
			candB = mbrgReverseVerts(loopB)
		}
		cumB, _ := mbrgArcLengths(candB)

		if nA == nB {
			for shift := 0; shift < nB; shift++ {
				cost := 0.0
				for i := 0; i < nA; i += sampleStep {
					d := mbrgSub3(loopA[i].pos, candB[(i+shift)%nB].pos)
					cost += mbrgDot3(d, d)
				}
				if cost < bestCost-1e-12 {
					bestCost = cost
					bestRev = rev
					bestShift = shift
				}
			}
		} else {
			for shift := 0; shift < nB; shift++ {
				tOffset := cumB[shift]
				cost := 0.0
				for i := 0; i < nA; i += sampleStep {
					tb := cumA[i] + tOffset
					if tb >= 1.0 {
						tb -= 1.0
					}
					sb := mbrgSampleLoopAtT(candB, cumB, tb)
					d := mbrgSub3(loopA[i].pos, sb.pos)
					cost += mbrgDot3(d, d)
				}
				if cost < bestCost-1e-12 {
					bestCost = cost
					bestRev = rev
					bestShift = shift
				}
			}
		}
	}

	orientedB := loopB
	if bestRev {
		orientedB = mbrgReverseVerts(loopB)
	}
	return mbrgRotateVerts(orientedB, bestShift+twist)
}

// --- Bridge Geometry Generation ---

func mbrgInterpolateBridgePoint(
	va, vb mbrgLoopVertex,
	v float64,
	smooth float64,
	avgRadius float64,
) (pos [3]float64, norm [3]float64) {
	if v <= 0 {
		return va.pos, va.norm
	}
	if v >= 1 {
		return vb.pos, vb.norm
	}

	diff := mbrgSub3(vb.pos, va.pos)
	spanLen := mbrgLen3(diff)

	// Base position: linear when smooth <= 0, cubic Hermite when smooth > 0.
	if smooth > 0 && spanLen > mbrgEps {
		mA := diff
		if mbrgLen3(va.contT) > mbrgEps && mbrgDot3(va.contT, diff) >= -0.25*spanLen {
			mA = mbrgLerp3(diff, mbrgScale3(va.contT, spanLen), smooth)
		}
		mB := diff
		negTB := mbrgScale3(vb.contT, -1)
		if mbrgLen3(negTB) > mbrgEps && mbrgDot3(negTB, diff) >= -0.25*spanLen {
			mB = mbrgLerp3(diff, mbrgScale3(negTB, spanLen), smooth)
		}

		v2 := v * v
		v3 := v2 * v
		h00 := 2*v3 - 3*v2 + 1
		h10 := v3 - 2*v2 + v
		h01 := -2*v3 + 3*v2
		h11 := v3 - v2

		pos = [3]float64{
			h00*va.pos[0] + h10*mA[0] + h01*vb.pos[0] + h11*mB[0],
			h00*va.pos[1] + h10*mA[1] + h01*vb.pos[1] + h11*mB[1],
			h00*va.pos[2] + h10*mA[2] + h01*vb.pos[2] + h11*mB[2],
		}
	} else {
		pos = mbrgLerp3(va.pos, vb.pos, v)
	}

	// Interpolate outward radial normal.
	norm = mbrgNormalize3(mbrgLerp3(va.norm, vb.norm, v))
	if mbrgLen3(norm) <= mbrgEps {
		norm = va.norm
	}

	// Smooth radial bulge (> 0 bows outward, < 0 pinches inward).
	if smooth != 0 && spanLen > mbrgEps && mbrgLen3(norm) > mbrgEps {
		bulgeScale := 0.25 * spanLen
		if avgRadius > mbrgEps && 0.45*avgRadius < bulgeScale {
			bulgeScale = 0.45 * avgRadius
		}
		profile := 4.0 * v * (1.0 - v)
		pos = mbrgAdd3(pos, mbrgScale3(norm, smooth*bulgeScale*profile))
	}

	return pos, norm
}

func mbrgBridgePairIntoPart(
	ref mbrgPartRef,
	loopA, loopB mbrgLoop,
	opts MeshBridgeOptions,
) int {
	m := &ref.part.Mesh
	origN := len(m.Positions)
	origTris := mbrgExtractTriangles(m)

	alignedB := mbrgAlignLoopB(loopA.verts, loopB.verts, opts.Twist)
	nA := len(loopA.verts)
	nB := len(alignedB)
	cumA, _ := mbrgArcLengths(loopA.verts)
	cumB, _ := mbrgArcLengths(alignedB)

	avgRadius := 0.5 * (loopA.avgRadius + loopB.avgRadius)
	segs := opts.Segments

	// Build rings: ring 0 has exact Loop A vertices (+ seam copy at u=1),
	// ring segs has exact Loop B vertices (+ seam copy at u=1),
	// intermediate rings 1..segs-1 have M = max(nA, nB) vertices (+ seam copy at u=1).
	M := nA
	if nB > M {
		M = nB
	}

	rings := make([][]mbrgRingSample, segs+1)

	// Ring 0: exact Loop A.
	rings[0] = make([]mbrgRingSample, nA+1)
	for i := 0; i <= nA; i++ {
		idx := i % nA
		u := cumA[i]
		rings[0][i] = mbrgRingSample{
			pos:   loopA.verts[idx].pos,
			norm:  loopA.verts[idx].norm,
			u:     u,
			v:     0,
			origA: loopA.verts[idx].origIdx,
			origB: -1,
			t:     u,
		}
	}

	// Ring segs: exact Loop B.
	rings[segs] = make([]mbrgRingSample, nB+1)
	for i := 0; i <= nB; i++ {
		idx := i % nB
		u := cumB[i]
		rings[segs][i] = mbrgRingSample{
			pos:   alignedB[idx].pos,
			norm:  alignedB[idx].norm,
			u:     u,
			v:     1,
			origA: -1,
			origB: alignedB[idx].origIdx,
			t:     u,
		}
	}

	// Intermediate rings 1..segs-1.
	for r := 1; r < segs; r++ {
		v := float64(r) / float64(segs)
		ring := make([]mbrgRingSample, M+1)
		for k := 0; k <= M; k++ {
			var va, vb mbrgLoopVertex
			var u float64
			if nA == nB {
				idx := k % M
				va = loopA.verts[idx]
				vb = alignedB[idx]
				u = 0.5 * (cumA[k] + cumB[k])
				if k == M {
					u = 1.0
				}
			} else {
				u = float64(k) / float64(M)
				if k == M {
					va = loopA.verts[0]
					vb = alignedB[0]
				} else {
					va = mbrgSampleLoopAtT(loopA.verts, cumA, u)
					vb = mbrgSampleLoopAtT(alignedB, cumB, u)
				}
			}
			pos, norm := mbrgInterpolateBridgePoint(va, vb, v, opts.Smooth, avgRadius)
			ring[k] = mbrgRingSample{
				pos:   pos,
				norm:  norm,
				u:     u,
				v:     v,
				origA: va.origIdx,
				origB: vb.origIdx,
				t:     u,
			}
		}
		rings[r] = ring
	}

	// Materialize existing attributes so lengths match before appending.
	hasUV2s := len(m.UV2s) == origN
	hasColors := len(m.Colors) == origN
	hasLinearColors := len(m.LinearColors) == origN
	hasTangents := len(m.Tangents) == origN
	hasPartVColors := len(ref.part.VertexColors) == origN
	hasSkin := ref.part.Skin != nil && len(ref.part.Skin.Joints) == origN && len(ref.part.Skin.Weights) == origN

	if len(m.Normals) != origN {
		m.Normals = mbrgComputeFallbackNormals(m.Positions, origTris)
	}
	if len(m.UVs) != origN {
		uvs := make([]math3d.Vec2, origN)
		copy(uvs, m.UVs)
		m.UVs = uvs
	}

	// Flatten ring samples into vertex indices.
	ringVertBase := make([]uint32, segs+1)
	addedStart := len(m.Positions)
	var addedWorldPos [][3]float64

	for r := 0; r <= segs; r++ {
		ringVertBase[r] = uint32(len(m.Positions))
		for _, s := range rings[r] {
			localPos := mbrgWorldPointToLocal(s.pos, ref.invWM, ref.isIdent)
			localNorm := mbrgWorldNormalToLocal(s.norm, ref.m3, ref.isIdent)

			m.Positions = append(m.Positions, localPos)
			m.Normals = append(m.Normals, localNorm)
			m.UVs = append(m.UVs, math3d.Vec2{
				X: mbrgCleanZero32(float32(s.u)),
				Y: mbrgCleanZero32(float32(s.v)),
			})
			addedWorldPos = append(addedWorldPos, s.pos)

			// Copy auxiliary per-vertex attributes from Loop A's owning vertex when available.
			srcIdx := s.origA
			if srcIdx < 0 || srcIdx >= origN {
				srcIdx = 0
			}
			if hasUV2s {
				m.UV2s = append(m.UV2s, math3d.Vec2{
					X: mbrgCleanZero32(float32(s.u)),
					Y: mbrgCleanZero32(float32(s.v)),
				})
			}
			if hasColors {
				m.Colors = append(m.Colors, m.Colors[srcIdx])
			}
			if hasLinearColors {
				m.LinearColors = append(m.LinearColors, m.LinearColors[srcIdx])
			}
			if hasTangents {
				m.Tangents = append(m.Tangents, m.Tangents[srcIdx])
			}
			if hasPartVColors {
				ref.part.VertexColors = append(ref.part.VertexColors, ref.part.VertexColors[srcIdx])
			}
			if hasSkin {
				ref.part.Skin.Joints = append(ref.part.Skin.Joints, ref.part.Skin.Joints[srcIdx])
				ref.part.Skin.Weights = append(ref.part.Skin.Weights, ref.part.Skin.Weights[srcIdx])
			}
		}
	}

	// Build bridge triangle indices between consecutive rings.
	var newTris [][3]uint32
	var newFaces []uint32
	for r := 0; r < segs; r++ {
		ring0 := rings[r]
		ring1 := rings[r+1]
		base0 := ringVertBase[r]
		base1 := ringVertBase[r+1]
		len0 := len(ring0) - 1
		len1 := len(ring1) - 1

		if len0 == len1 {
			for i := 0; i < len0; i++ {
				a0 := base0 + uint32(i)
				a1 := base0 + uint32(i+1)
				b0 := base1 + uint32(i)
				b1 := base1 + uint32(i+1)
				newTris = append(newTris,
					[3]uint32{a0, b0, b1},
					[3]uint32{a0, b1, a1},
				)
				newFaces = append(newFaces, 4)
			}
		} else {
			// Advance along normalized arc-length parameter t to stitch mismatched ring counts cleanly.
			i0, i1 := 0, 0
			for i0 < len0 || i1 < len1 {
				newFaces = append(newFaces, 3)
				a0 := base0 + uint32(i0)
				b0 := base1 + uint32(i1)
				if i0 == len0 {
					b1 := base1 + uint32(i1+1)
					newTris = append(newTris, [3]uint32{a0, b0, b1})
					i1++
				} else if i1 == len1 {
					a1 := base0 + uint32(i0+1)
					newTris = append(newTris, [3]uint32{a0, b0, a1})
					i0++
				} else {
					tNext0 := ring0[i0+1].t
					tNext1 := ring1[i1+1].t
					if tNext0 <= tNext1 {
						a1 := base0 + uint32(i0+1)
						newTris = append(newTris, [3]uint32{a0, b0, a1})
						i0++
					} else {
						b1 := base1 + uint32(i1+1)
						newTris = append(newTris, [3]uint32{a0, b0, b1})
						i1++
					}
				}
			}
		}
	}

	// Recompute smooth area-weighted normals on the bridged geometry if requested.
	if opts.RecomputeNormals && len(newTris) > 0 {
		accumByKey := make(map[mbrgPosKey][3]float64, len(addedWorldPos))
		for _, tri := range newTris {
			p0 := addedWorldPos[int(tri[0])-addedStart]
			p1 := addedWorldPos[int(tri[1])-addedStart]
			p2 := addedWorldPos[int(tri[2])-addedStart]
			// Area-weighted face normal (unnormalized cross product).
			fn := mbrgCross3(mbrgSub3(p1, p0), mbrgSub3(p2, p0))
			for _, vi := range tri {
				wp := addedWorldPos[int(vi)-addedStart]
				k := mbrgQuantizePos(wp[0], wp[1], wp[2])
				accumByKey[k] = mbrgAdd3(accumByKey[k], fn)
			}
		}
		for i, wp := range addedWorldPos {
			k := mbrgQuantizePos(wp[0], wp[1], wp[2])
			wn := mbrgNormalize3(accumByKey[k])
			if mbrgLen3(wn) > mbrgEps {
				m.Normals[addedStart+i] = mbrgWorldNormalToLocal(wn, ref.m3, ref.isIdent)
			}
		}
	}

	// Append original indices + new bridge indices.
	outIndices := make([]uint32, 0, len(origTris)*3+len(newTris)*3)
	for _, tri := range origTris {
		outIndices = append(outIndices, uint32(tri[0]), uint32(tri[1]), uint32(tri[2]))
	}
	for _, tri := range newTris {
		outIndices = append(outIndices, tri[0], tri[1], tri[2])
	}
	if len(origTris) == meshfaces.Triangles(m) {
		m.Faces = meshfaces.Extend(m.Faces, len(origTris), newFaces...)
	}
	m.Indices = outIndices
	return len(newTris)
}

// mbrgMergePair collapses two aligned loops of equal size onto one shared ring
// at MergeFactor between them. Every vertex coincident with a loop vertex moves
// with it, so split normals and UV seams on either side stay welded.
func mbrgMergePair(parts []mbrgPartRef, loopA, loopB mbrgLoop, opts MeshBridgeOptions) (int, error) {
	nA, nB := len(loopA.verts), len(loopB.verts)
	if nA != nB {
		return 0, fmt.Errorf("meshbridge: merge needs loops with the same vertex count, got %d and %d", nA, nB)
	}
	alignedB := mbrgAlignLoopB(loopA.verts, loopB.verts, opts.Twist)

	// Targets per part, keyed by the welded world position of the moving vertex.
	targets := map[int]map[mbrgPosKey][3]float64{}
	add := func(ref int, from, to [3]float64) {
		if targets[ref] == nil {
			targets[ref] = map[mbrgPosKey][3]float64{}
		}
		targets[ref][mbrgQuantizePos(from[0], from[1], from[2])] = to
	}
	for i := 0; i < nA; i++ {
		to := mbrgLerp3(loopA.verts[i].pos, alignedB[i].pos, opts.MergeFactor)
		add(loopA.partRefIdx, loopA.verts[i].pos, to)
		add(loopB.partRefIdx, alignedB[i].pos, to)
	}

	refs := make([]int, 0, len(targets))
	for ref := range targets {
		refs = append(refs, ref)
	}
	sort.Ints(refs)
	moved := 0
	for _, ref := range refs {
		pr := parts[ref]
		m := &pr.part.Mesh
		for vi, p := range m.Positions {
			wp := p
			if !pr.isIdent {
				wp = pr.wm.TransformPoint(p)
			}
			to, ok := targets[ref][mbrgQuantizePos(float64(wp.X), float64(wp.Y), float64(wp.Z))]
			if !ok {
				continue
			}
			m.Positions[vi] = mbrgWorldPointToLocal(to, pr.invWM, pr.isIdent)
			moved++
		}
	}
	return moved, nil
}

// --- Helpers ---

func mbrgExtractTriangles(m *render3d.Mesh) [][3]int {
	if m == nil || len(m.Positions) == 0 {
		return nil
	}
	n := len(m.Positions)
	if len(m.Indices) > 0 {
		tris := make([][3]int, 0, len(m.Indices)/3)
		for i := 0; i+2 < len(m.Indices); i += 3 {
			i0, i1, i2 := int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2])
			if i0 >= n || i1 >= n || i2 >= n {
				continue
			}
			tris = append(tris, [3]int{i0, i1, i2})
		}
		return tris
	}
	tris := make([][3]int, 0, n/3)
	for i := 0; i+2 < n; i += 3 {
		tris = append(tris, [3]int{i, i + 1, i + 2})
	}
	return tris
}

func mbrgComputeFallbackNormals(positions []math3d.Vec3, tris [][3]int) []math3d.Vec3 {
	acc := make([][3]float64, len(positions))
	for _, tri := range tris {
		p0, p1, p2 := positions[tri[0]], positions[tri[1]], positions[tri[2]]
		a := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
		b := [3]float64{float64(p1.X), float64(p1.Y), float64(p1.Z)}
		c := [3]float64{float64(p2.X), float64(p2.Y), float64(p2.Z)}
		fn := mbrgCross3(mbrgSub3(b, a), mbrgSub3(c, a))
		acc[tri[0]] = mbrgAdd3(acc[tri[0]], fn)
		acc[tri[1]] = mbrgAdd3(acc[tri[1]], fn)
		acc[tri[2]] = mbrgAdd3(acc[tri[2]], fn)
	}
	out := make([]math3d.Vec3, len(positions))
	for i, v := range acc {
		nv := mbrgNormalize3(v)
		if mbrgLen3(nv) <= mbrgEps {
			out[i] = math3d.Vec3{X: 0, Y: 1, Z: 0}
		} else {
			out[i] = math3d.Vec3{
				X: mbrgCleanZero32(float32(nv[0])),
				Y: mbrgCleanZero32(float32(nv[1])),
				Z: mbrgCleanZero32(float32(nv[2])),
			}
		}
	}
	return out
}

func mbrgNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mbrgQuantizePos(x, y, z float64) mbrgPosKey {
	return mbrgPosKey{
		X: int64(math.Round(x * mbrgWeldScale)),
		Y: int64(math.Round(y * mbrgWeldScale)),
		Z: int64(math.Round(z * mbrgWeldScale)),
	}
}

func mbrgWorldPointToLocal(wp [3]float64, invWM math3d.Mat4, isIdent bool) math3d.Vec3 {
	v := math3d.Vec3{X: float32(wp[0]), Y: float32(wp[1]), Z: float32(wp[2])}
	if !isIdent {
		v = invWM.TransformPoint(v)
	}
	return math3d.Vec3{
		X: mbrgCleanZero32(v.X),
		Y: mbrgCleanZero32(v.Y),
		Z: mbrgCleanZero32(v.Z),
	}
}

func mbrgWorldNormalToLocal(wn [3]float64, m3 math3d.Mat3, isIdent bool) math3d.Vec3 {
	v := math3d.Vec3{X: float32(wn[0]), Y: float32(wn[1]), Z: float32(wn[2])}
	if !isIdent {
		v = m3.Transpose().MulVec3(v)
	}
	n := mbrgNormalize3([3]float64{float64(v.X), float64(v.Y), float64(v.Z)})
	if mbrgLen3(n) <= mbrgEps {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{
		X: mbrgCleanZero32(float32(n[0])),
		Y: mbrgCleanZero32(float32(n[1])),
		Z: mbrgCleanZero32(float32(n[2])),
	}
}

func mbrgLocalNormalToWorld(ln math3d.Vec3, m3 math3d.Mat3, isIdent bool) [3]float64 {
	v := ln
	if !isIdent {
		if inv, ok := m3.Inverse(); ok {
			v = inv.Transpose().MulVec3(ln)
		} else {
			v = m3.MulVec3(ln)
		}
	}
	return mbrgNormalize3([3]float64{float64(v.X), float64(v.Y), float64(v.Z)})
}

func mbrgAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mbrgSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mbrgScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mbrgLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mbrgDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mbrgCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mbrgLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mbrgNormalize3(a [3]float64) [3]float64 {
	l := mbrgLen3(a)
	if l <= mbrgEps {
		return [3]float64{}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mbrgIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbrgCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mbrgCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mbrgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbridge-*.tmp")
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
