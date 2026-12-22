package authormeshcolorbake

import (
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// DynPaintWaveType is how a brush disturbs a waves canvas, after the brush Wave Type choices in the Blender manual.
type DynPaintWaveType string

const (
	// DynPaintWaveChange pushes the water down by how much deeper the brush reaches than at the step before, so only motion makes waves.
	DynPaintWaveChange DynPaintWaveType = "change"
	// DynPaintWaveDepth holds the water at the brush depth as an obstacle the waves flow around.
	DynPaintWaveDepth DynPaintWaveType = "depth"
	// DynPaintWaveForce sets the water's velocity from the brush depth.
	DynPaintWaveForce DynPaintWaveType = "force"
	// DynPaintWaveReflect makes the brushed points a wall that reflects waves without disturbing them.
	DynPaintWaveReflect DynPaintWaveType = "reflect"
)

const (
	DefaultDynPaintWaveSpeed      = 1.0
	DefaultDynPaintWaveDamping    = 0.04
	DefaultDynPaintWaveSpring     = 0.2
	DefaultDynPaintWaveSmoothness = 1.0
	DefaultDynPaintWaveTimescale  = 1.0
	DefaultDynPaintWaveFactor     = 1.0
	MaxDynPaintWaveSpeed          = 10
	MaxDynPaintWaveSmoothness     = 10
	MaxDynPaintWaveTimescale      = 3
	MaxDynPaintWaveFactor         = 2
	// MaxDynPaintWaveMorphs caps vertex-format waves frames, each of which becomes one morph target.
	MaxDynPaintWaveMorphs = 256

	// dpntWaveRelSize is the length the canvas's largest dimension is scaled to before distances are measured, so wave speed is relative to the canvas size as the manual describes. Blender's waves move one canvas-relative unit per second at speed 1 with this value, measured with bpy on 2 m and 4 m grids.
	dpntWaveRelSize = 5.0
	// dpntWaveFrame is the time, in seconds, over which damping and wave time scale are defined: one frame at Blender's 24 fps.
	dpntWaveFrame = 1.0 / 24
	// dpntWaveMaxSteps caps wave substeps per advance. Each advance takes enough steps for a wave to cross at most a third of the mean link per step, as Blender's waves do when observed with bpy; the cap only binds on very fine canvases or long advances.
	dpntWaveMaxSteps = 200
)

// Wave point states for the current brush step: positive ones take a point out of the wave equation and make its neighbours ignore it, so it acts as a wall that reflects waves.
const (
	dpntWaveIsectChanged int8 = -1
	dpntWaveNone         int8 = 0
	dpntWaveObstacle     int8 = 1
	dpntWaveReflectOnly  int8 = 2
)

// ParseDynPaintWaveType validates a brush wave type name.
func ParseDynPaintWaveType(s string) (DynPaintWaveType, error) {
	switch v := DynPaintWaveType(strings.ToLower(strings.TrimSpace(s))); v {
	case DynPaintWaveChange, DynPaintWaveDepth, DynPaintWaveForce, DynPaintWaveReflect:
		return v, nil
	}
	return "", fmt.Errorf("unknown wave type %q (want change, depth, force or reflect)", s)
}

// dpntWaveSim is a Dynamic Paint waves surface: a height field over the canvas samples, linked to their neighbours and integrated as the explicit finite-difference wave equation with damping and a restoring spring. Its step, matched against Blender's waves through bpy, reproduces Blender's vertex heights on grid canvases (see TestDynPaintWavesMatchBlender).
type dpntWaveSim struct {
	h, v, prev, isect []float64
	state             []int8
	touched           []bool
	// Links of sample i are nIdx[nStart[i]:nStart[i+1]], at scaled distances nDist.
	nStart  []int
	nIdx    []int32
	nDist   []float64
	avgDist float64
	// grid holds an image canvas's left, right, up and down texel neighbours (-1 for none) and gridD their world distances, for the normal maps.
	grid  [][4]int32
	gridD [][4]float64
}

// dpntNewWaveSim returns a resting simulation of n samples with no links yet.
func dpntNewWaveSim(n int) *dpntWaveSim {
	nStart := make([]int, 1, n+1)
	return &dpntWaveSim{
		h: make([]float64, n), v: make([]float64, n), prev: make([]float64, n), isect: make([]float64, n),
		state: make([]int8, n), touched: make([]bool, n), nStart: nStart,
	}
}

// dpntWaveScale scales world distances so the canvas's largest bounding-box dimension measures dpntWaveRelSize.
func dpntWaveScale(samples []dpntSample) float64 {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, s := range samples {
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], s.pos[k]), max(hi[k], s.pos[k])
		}
	}
	dim := max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
	if !(dim > 0) {
		return 1
	}
	return dpntWaveRelSize / dim
}

// finishLinks closes the link list of the sample being built.
func (w *dpntWaveSim) finishLinks() { w.nStart = append(w.nStart, len(w.nIdx)) }

func (w *dpntWaveSim) addLink(j int, d float64) {
	w.nIdx = append(w.nIdx, int32(j))
	w.nDist = append(w.nDist, d)
}

func (w *dpntWaveSim) finishAvg() {
	var sum float64
	for _, d := range w.nDist {
		sum += d
	}
	if len(w.nDist) > 0 {
		w.avgDist = sum / float64(len(w.nDist))
	}
}

// dpntNewGridWaveSim links each texel sample of a size x size map to its four grid neighbours; wrap also links across opposite map edges, at the spacing of the texel's inward neighbour, so the maps tile.
func dpntNewGridWaveSim(samples []dpntSample, texIndex []int, size int, wrap bool) *dpntWaveSim {
	w := dpntNewWaveSim(len(samples))
	scale := dpntWaveScale(samples)
	at := make([]int32, size*size)
	for i := range at {
		at[i] = -1
	}
	for si, ti := range texIndex {
		at[ti] = int32(si)
	}
	lookup := func(x, y int) int32 {
		if x < 0 || y < 0 || x >= size || y >= size {
			return -1
		}
		return at[y*size+x]
	}
	dist := func(a, b int32) float64 { return vbakVecLen(vbakVecSub(samples[a].pos, samples[b].pos)) }
	dirs := [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}
	w.grid = make([][4]int32, len(samples))
	w.gridD = make([][4]float64, len(samples))
	for si, ti := range texIndex {
		x, y := ti%size, ti/size
		for di, dxy := range dirs {
			w.grid[si][di] = -1
			nx, ny := x+dxy[0], y+dxy[1]
			nj := lookup(nx, ny)
			var d float64
			switch {
			case nj >= 0:
				d = dist(int32(si), nj)
			case wrap:
				nj = lookup((nx+size)%size, (ny+size)%size)
				in := lookup(x-dxy[0], y-dxy[1])
				if nj < 0 || in < 0 {
					continue
				}
				d = dist(int32(si), in)
			default:
				continue
			}
			if d <= 0 {
				continue
			}
			w.grid[si][di], w.gridD[si][di] = nj, d
			w.addLink(int(nj), d*scale)
		}
		w.finishLinks()
	}
	w.finishAvg()
	return w
}

// dpntNewMeshWaveSim links welded canvas vertices along the mesh edges.
func dpntNewMeshWaveSim(samples []dpntSample, nbrs [][]int) *dpntWaveSim {
	w := dpntNewWaveSim(len(samples))
	scale := dpntWaveScale(samples)
	for i := range samples {
		for _, j := range nbrs[i] {
			if d := vbakVecLen(vbakVecSub(samples[i].pos, samples[j].pos)); d > 0 {
				w.addLink(j, d*scale)
			}
		}
		w.finishLinks()
	}
	w.finishAvg()
	return w
}

// mix applies one brush step's intersection depth (metres, before the wave factor) at sample i, by the brush wave type: change pushes the water down by how much deeper the brush reaches than at the last step it touched i, depth holds i at the brush depth as an obstacle, force sets i's velocity to the depth per second, and reflect makes i a wall. Wave clamp caps the depth first; a negative wave factor pulls up instead.
func (w *dpntWaveSim) mix(i int, depth float64, o *DynPaintOptions) {
	if o.WaveClamp > 0 {
		depth = min(depth, o.WaveClamp)
	}
	w.touched[i] = true
	switch o.WaveType {
	case DynPaintWaveDepth:
		w.h[i], w.v[i] = -depth*o.WaveFactor, 0
		w.state[i] = dpntWaveObstacle
	case DynPaintWaveForce:
		w.v[i] = -depth * o.WaveFactor
	case DynPaintWaveReflect:
		w.v[i] = 0
		w.state[i] = dpntWaveReflectOnly
	default:
		w.h[i] -= (depth - w.isect[i]) * o.WaveFactor
		w.state[i] = dpntWaveIsectChanged
	}
	w.isect[i] = depth
}

// advance integrates dt seconds of wave time and returns the number of steps taken. Each step is a symplectic Euler update of the wave equation h” = c^2 * laplacian(h) - spring - damping on the link graph, the Laplacian summing (h_j - h_i) / d_ij^2 over links to samples in the equation: velocities from the old heights, then heights from the new velocities. Damping removes the share WaveDamping of velocity per 1/24 s, the spring pulls each height back to rest with WaveSpring * c^2 / (2 * meanLink^2), and with smoothness each new height is kept within meanLink / (2 * smoothness) of the mean height its neighbours had before the step. These are the update rules measured from Blender's waves with bpy; they match its heights to float precision on grid canvases.
func (w *dpntWaveSim) advance(dt float64, o *DynPaintOptions) int {
	if !(dt > 0) || w.avgDist <= 0 || len(w.h) == 0 {
		return 0
	}
	c := o.WaveSpeed
	steps := min(dpntWaveMaxSteps, max(1, int(math.Ceil(3*c*dt/w.avgDist-1e-9))))
	dts := dt / float64(steps)
	damp := math.Pow(1-o.WaveDamping, dts/dpntWaveFrame)
	spring := o.WaveSpring * c * c / (2 * w.avgDist * w.avgDist)
	c2 := c * c
	var band float64
	if o.WaveSmoothness > 0 {
		band = w.avgDist / (2 * o.WaveSmoothness)
	}
	n := len(w.h)
	for range steps {
		copy(w.prev, w.h)
		dpntParallel(n, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				if w.state[i] > dpntWaveNone {
					continue
				}
				hi0 := w.prev[i]
				var lap float64
				for k := w.nStart[i]; k < w.nStart[i+1]; k++ {
					if j := w.nIdx[k]; w.state[j] <= dpntWaveNone {
						d := w.nDist[k]
						lap += (w.prev[j] - hi0) / (d * d)
					}
				}
				w.v[i] = (w.v[i] + (c2*lap-spring*hi0)*dts) * damp
			}
		})
		dpntParallel(n, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				if w.state[i] > dpntWaveNone {
					continue
				}
				h := w.prev[i] + w.v[i]*dts
				if band > 0 {
					var sum float64
					var cnt int
					for k := w.nStart[i]; k < w.nStart[i+1]; k++ {
						if j := w.nIdx[k]; w.state[j] <= dpntWaveNone {
							sum += w.prev[j]
							cnt++
						}
					}
					if cnt > 0 {
						mean := sum / float64(cnt)
						h = min(max(h, mean-band), mean+band)
					}
				}
				w.h[i] = h
			}
		})
	}
	return steps
}

// Reset ends a brush step: points no brush reached forget their last intersection, so a brush that comes back pushes again.
func (w *dpntWaveSim) Reset() {
	for i := range w.state {
		if w.state[i] == dpntWaveNone {
			w.isect[i] = 0
		}
		w.state[i] = dpntWaveNone
	}
}

// encodeWaves draws heights h as a grey height map, 0.5 at rest and 0 or 1 at -max depth or +max depth, and their slopes as an OpenGL tangent-space normal map through the canvas UVs.
func (o *DynPaintOptions) encodeWaves(w *dpntWaveSim, valid []bool, texIndex []int, h []float64) (height, normal *image.NRGBA, err error) {
	height = image.NewNRGBA(image.Rect(0, 0, o.Size, o.Size))
	normal = image.NewNRGBA(height.Rect)
	for i := 0; i < len(height.Pix); i += 4 {
		copy(height.Pix[i:i+4], []uint8{128, 128, 128, 255})
		copy(normal.Pix[i:i+4], []uint8{128, 128, 255, 255})
	}
	slope := func(si int, lo, hi int) float64 {
		g, d := w.grid[si], w.gridD[si]
		switch {
		case g[lo] >= 0 && g[hi] >= 0:
			return (h[g[hi]] - h[g[lo]]) / (d[lo] + d[hi])
		case g[hi] >= 0:
			return (h[g[hi]] - h[si]) / d[hi]
		case g[lo] >= 0:
			return (h[si] - h[g[lo]]) / d[lo]
		}
		return 0
	}
	for si, ti := range texIndex {
		v := dsQuantizeU8(0.5 + h[si]/(2*o.MaxDepth))
		o4 := ti * 4
		height.Pix[o4], height.Pix[o4+1], height.Pix[o4+2] = v, v, v
		// Rows run down the map with v; the normal map's green points up it.
		gx, gy := slope(si, 0, 1), slope(si, 2, 3)
		n := vbakVecNorm([3]float64{-gx, gy, 1})
		normal.Pix[o4], normal.Pix[o4+1], normal.Pix[o4+2] = dsQuantizeU8(0.5+n[0]/2), dsQuantizeU8(0.5+n[1]/2), dsQuantizeU8(0.5+n[2]/2)
	}
	if height, err = o.dilateMap(height, valid); err != nil {
		return nil, nil, err
	}
	if normal, err = o.dilateMap(normal, valid); err != nil {
		return nil, nil, err
	}
	return height, normal, nil
}

// writeWaveMorphs adds one morph target per waves frame to the canvas meshes, each moving the vertices along their welded normals by that frame's heights, and returns the clip that plays them in turn.
func (o *DynPaintOptions) writeWaveMorphs(vparts []dpntVertexPart, weldOf [][]int, welded []dpntSample, frames [][]float32) (*scenemodel.GLBAnimation, error) {
	names := make([]string, len(frames))
	times := make([]float32, len(frames))
	for f := range frames {
		names[f] = fmt.Sprintf("waves-%04d", f+1)
		times[f] = float32(f) / float32(o.FPS)
	}
	type partVerts struct {
		vp     *dpntVertexPart
		weldOf []int
	}
	var order []*scenemodel.Drawable
	byDrawable := map[*scenemodel.Drawable]map[int]partVerts{}
	for k := range vparts {
		vp := &vparts[k]
		if byDrawable[vp.d] == nil {
			byDrawable[vp.d] = map[int]partVerts{}
			order = append(order, vp.d)
		}
		byDrawable[vp.d][vp.pi] = partVerts{vp, weldOf[k]}
	}
	anim := &scenemodel.GLBAnimation{Name: "dynpaint-waves", Times: times}
	for _, d := range order {
		if d.Node == nil {
			return nil, fmt.Errorf("dynpaint: canvas object %q has no node to animate", d.Object)
		}
		existing := d.MorphTargetNames()
		for _, name := range names {
			if slices.Contains(existing, name) {
				return nil, fmt.Errorf("dynpaint: canvas object %q already has a morph target named %q", d.Object, name)
			}
		}
		weights := append(d.MorphWeights(), make([]float32, len(names))...)
		all := make([][]scenemodel.MorphTarget, len(d.Parts))
		for pi := range d.Parts {
			n := len(d.Parts[pi].Mesh.Positions)
			ts := d.MorphTargets(pi)
			if len(ts) != len(existing) {
				ts = make([]scenemodel.MorphTarget, len(existing))
				for ti := range ts {
					ts[ti] = scenemodel.MorphTarget{Name: existing[ti], Positions: make([]math3d.Vec3, n)}
				}
			}
			pv, ok := byDrawable[d][pi]
			var inv math3d.Mat4
			if ok {
				if inv, ok = pv.vp.wm.Inverse(); !ok {
					return nil, fmt.Errorf("dynpaint: canvas object %q has a singular transform", d.Object)
				}
			}
			for f, name := range names {
				mt := scenemodel.MorphTarget{Name: name, Positions: make([]math3d.Vec3, n)}
				if ok {
					for i := range min(n, pv.vp.n) {
						wi := pv.weldOf[i]
						s := welded[wi]
						base := inv.TransformPoint(math3d.Vec3{X: float32(s.pos[0]), Y: float32(s.pos[1]), Z: float32(s.pos[2])})
						p := vbakVecAdd(s.pos, vbakVecScale(s.normal, float64(frames[f][wi])))
						moved := inv.TransformPoint(math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
						mt.Positions[i] = moved.Sub(base)
					}
				}
				ts = append(ts, mt)
			}
			all[pi] = ts
		}
		// Clear every part first: SetMorphTargets checks a part's names against the others'.
		for pi := range d.Parts {
			if err := d.SetMorphTargets(pi, nil); err != nil {
				return nil, err
			}
		}
		for pi := range d.Parts {
			if err := d.SetMorphTargets(pi, all[pi]); err != nil {
				return nil, err
			}
		}
		if err := d.SetMorphWeights(weights); err != nil {
			return nil, err
		}
		start := len(weights) - len(names)
		ch := scenemodel.GLBChannel{Node: d.Node, NodeName: d.Node.Name, Path: scenemodel.GLBPathWeights, Weights: make([][]float32, len(names))}
		for f := range names {
			wf := slices.Clone(weights)
			wf[start+f] = 1
			ch.Weights[f] = wf
		}
		anim.Channels = append(anim.Channels, ch)
	}
	return anim, nil
}

func (o *DynPaintOptions) dpntNormalizeWaves() error {
	if o.WaveSpeed == 0 {
		o.WaveSpeed = DefaultDynPaintWaveSpeed
	}
	if o.WaveTimescale == 0 {
		o.WaveTimescale = DefaultDynPaintWaveTimescale
	}
	if o.WaveType == "" {
		o.WaveType = DynPaintWaveChange
	}
	var err error
	if o.WaveType, err = ParseDynPaintWaveType(string(o.WaveType)); err != nil {
		return fmt.Errorf("dynpaint: %w", err)
	}
	in := func(v, lo, hi float64) bool { return !math.IsNaN(v) && v >= lo && v <= hi }
	switch {
	case !in(o.WaveSpeed, 0, MaxDynPaintWaveSpeed) || o.WaveSpeed == 0:
		return fmt.Errorf("dynpaint: wave speed must be in (0, %d], got %v", MaxDynPaintWaveSpeed, o.WaveSpeed)
	case !in(o.WaveDamping, 0, 1):
		return fmt.Errorf("dynpaint: wave damping must be in [0, 1], got %v", o.WaveDamping)
	case !in(o.WaveSpring, 0, 1):
		return fmt.Errorf("dynpaint: wave spring must be in [0, 1], got %v", o.WaveSpring)
	case !in(o.WaveSmoothness, 0, MaxDynPaintWaveSmoothness):
		return fmt.Errorf("dynpaint: wave smoothness must be in [0, %d], got %v", MaxDynPaintWaveSmoothness, o.WaveSmoothness)
	case !in(o.WaveTimescale, 0, MaxDynPaintWaveTimescale) || o.WaveTimescale == 0:
		return fmt.Errorf("dynpaint: wave timescale must be in (0, %d], got %v", MaxDynPaintWaveTimescale, o.WaveTimescale)
	case !in(o.WaveFactor, -MaxDynPaintWaveFactor, MaxDynPaintWaveFactor):
		return fmt.Errorf("dynpaint: wave factor must be in [-%d, %d], got %v", MaxDynPaintWaveFactor, MaxDynPaintWaveFactor, o.WaveFactor)
	case math.IsNaN(o.WaveClamp) || math.IsInf(o.WaveClamp, 0) || o.WaveClamp < 0:
		return fmt.Errorf("dynpaint: wave clamp must be >= 0, got %v", o.WaveClamp)
	case o.Dissolve > 0:
		return errors.New("dynpaint: dissolve does not apply to the waves surface; use wave damping")
	case o.Loop < 0:
		return fmt.Errorf("dynpaint: loop must be >= 0 frames, got %d", o.Loop)
	case o.Loop > 0 && o.Final:
		return errors.New("dynpaint: final and loop do not combine")
	case o.Wrap && o.Format != DynPaintImage:
		return errors.New("dynpaint: wrap applies to the image format")
	}
	return nil
}

// dpntWeldWaveSamples merges the canvas part vertices that share a position, so waves cross UV and normal seams, and returns the welded samples with their smooth normals, each part vertex's welded index and the edge-linked simulation.
func dpntWeldWaveSamples(vparts []dpntVertexPart, samples []dpntSample) ([]dpntSample, [][]int, *dpntWaveSim) {
	pds := make([]vbakPartData, len(vparts))
	for k, vp := range vparts {
		pd := vbakPartData{part: vp.part, flip: vp.flip, wPos: make([][3]float64, vp.n), wNorm: make([][3]float64, vp.n)}
		for i := range vp.n {
			pd.wPos[i], pd.wNorm[i] = samples[vp.start+i].pos, samples[vp.start+i].normal
		}
		pds[k] = pd
	}
	pos, nrm, nbrs, _, _, _ := vbakBuildTopology(pds)
	welded := make([]dpntSample, len(pos))
	for i := range pos {
		welded[i] = dpntSample{pos: pos[i], normal: nrm[i]}
	}
	weldOf := make([][]int, len(pds))
	for k := range pds {
		weldOf[k] = pds[k].weldedIDs
	}
	return welded, weldOf, dpntNewMeshWaveSim(welded, nbrs)
}
