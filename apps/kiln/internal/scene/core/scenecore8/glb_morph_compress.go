package scenecore8

import (
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

// CompressMorphTargetsGLB stores the POSITION, NORMAL and TANGENT deltas of every morph target of glb as glTF sparse accessors over a zero base: only the vertices whose delta is longer than the tolerance are written (all of them, densely, when that is smaller), and, when opts.Quantize allows it, as KHR_mesh_quantization normalized integers. glTF has no per-target scale for normalized deltas, which decode to [-1, 1], so each attribute takes the smallest allowed type whose rounding of the kept deltas stays within the tolerance, and float otherwise. A target that moves nothing keeps its place, with no data, so mesh weights and weights animation channels, which are not touched, still line up. KHR_mesh_quantization is added to extensionsUsed and extensionsRequired when an integer type is written.
func CompressMorphTargetsGLB(glb []byte, opts scenecore2.MorphCompressOptions) ([]byte, scenecore6.MorphCompressReport, error) {
	rep := scenecore6.MorphCompressReport{Targets: []scenecore4.MorphTargetCompression{}, BytesBefore: len(glb), BytesAfter: len(glb)}
	allowed := []int{scenecore2.QzFloat}
	switch opts.Quantize {
	case "", scenecore2.MorphDeltaFloat:
	case scenecore2.MorphDeltaInt16:
		allowed = []int{scenecore2.QzShort, scenecore2.QzFloat}
	case scenecore2.MorphDeltaInt8:
		allowed = []int{scenecore2.QzByte, scenecore2.QzShort, scenecore2.QzFloat}
	default:
		return nil, rep, fmt.Errorf("compress morph targets: quantize must be float, int16 or int8, got %q", opts.Quantize)
	}
	for _, tol := range []float64{opts.PositionTolerance, opts.NormalTolerance} {
		if math.IsNaN(tol) || math.IsInf(tol, 0) || tol < 0 {
			return nil, rep, fmt.Errorf("compress morph targets: tolerances must be finite and >= 0, got %v", tol)
		}
	}
	q, err := qzOpen(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("compress morph targets: %w", err)
	}
	if q == nil {
		return glb, rep, nil
	}
	uses := q.TargetUses()
	done := map[int]bool{}
	indexViews := map[string]int{}
	changed := false
	for mi, m := range q.Meshes {
		meshName := fmt.Sprint(m["name"])
		if m["name"] == nil {
			meshName = "mesh " + strconv.Itoa(mi)
		}
		var names []string
		if ex, _ := m["extras"].(map[string]any); ex != nil {
			names = scenecore4.QzStrings(ex["targetNames"])
		}
		prims := scenecore4.QzObjects(m["primitives"])
		nt := 0
		for _, p := range prims {
			nt = max(nt, len(scenecore2.QzSlice(p["targets"])))
		}
		for ti := range nt {
			tc := scenecore4.MorphTargetCompression{Mesh: meshName, Name: "target " + strconv.Itoa(ti), Attributes: []scenecore2.MorphAttributeCompression{}}
			if ti < len(names) {
				tc.Name = names[ti]
			}
			for _, p := range prims {
				targets := scenecore4.QzObjects(p["targets"])
				if ti >= len(targets) {
					continue
				}
				t := targets[ti]
				moved := map[int]bool{}
				primVerts := 0
				for _, sem := range []string{"POSITION", "NORMAL", "TANGENT"} {
					ai, ok := scenecore2.QzInt(t[sem])
					if !ok {
						continue
					}
					if ai < 0 || ai >= len(q.Accessors) {
						return nil, rep, fmt.Errorf("compress morph targets: %s/%s/%s: accessor %d out of range", meshName, tc.Name, sem, ai)
					}
					count, _ := scenecore2.QzInt(q.Accessors[ai]["count"])
					primVerts = max(primVerts, count)
					if done[ai] {
						continue
					}
					done[ai] = true
					if !slices.Equal(uses[ai], []string{sem}) {
						rep.Skipped = append(rep.Skipped, fmt.Sprintf("%s/%s/%s: another attribute or target slot reads its accessor", meshName, tc.Name, sem))
						continue
					}
					vals, ok := q.Vec3s(ai)
					if !ok {
						rep.Skipped = append(rep.Skipped, fmt.Sprintf("%s/%s/%s: its accessor is not VEC3 data in the binary chunk", meshName, tc.Name, sem))
						continue
					}
					tol := opts.PositionTolerance
					if sem != "POSITION" {
						tol = opts.NormalTolerance
					}
					before := q.AccessorBytes(ai)
					ac, after, kept := q.WriteSparseDeltas(ai, sem, vals, tol, allowed, indexViews)
					for _, v := range kept {
						moved[v] = true
					}
					tc.Attributes = append(tc.Attributes, ac)
					tc.BytesBefore += before
					tc.BytesAfter += after
					changed = true
				}
				tc.Vertices += primVerts
				tc.Moved += len(moved)
			}
			rep.Targets = append(rep.Targets, tc)
		}
	}
	if !changed {
		return glb, rep, nil
	}
	if q.NeedExt {
		for _, key := range []string{"extensionsUsed", "extensionsRequired"} {
			list := scenecore4.QzStrings(q.Doc[key])
			if !slices.Contains(list, scenecore2.ExtMeshQuantization) {
				list = append(list, scenecore2.ExtMeshQuantization)
			}
			q.Doc[key] = list
		}
	}
	out, err := q.Pack()
	if err != nil {
		return nil, rep, fmt.Errorf("compress morph targets: %w", err)
	}
	rep.BytesAfter = len(out)
	return out, rep, nil
}
