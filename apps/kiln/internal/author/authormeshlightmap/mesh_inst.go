package authormeshlightmap

import (
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
)

const (
	minstGLBMagic    uint32  = 0x46546C67 // "glTF"
	minstGLBVersion  uint32  = 2
	minstChunkJSON   uint32  = 0x4E4F534A // "JSON"
	minstChunkBIN    uint32  = 0x004E4942 // "BIN\0"
	minstIdentityEps float64 = 1e-7
)

// MeshInstTransform specifies one instance's placement in glTF right-handed Y-up space.
type MeshInstTransform struct {
	// Name is the glTF node name for this instance (auto-generated when empty).
	Name string `json:"name,omitempty"`
	// Translate is the [x, y, z] translation in meters.
	Translate [3]float64 `json:"translate,omitempty"`
	// RotateDeg is the [rx, ry, rz] Euler XYZ rotation in degrees, converted to a glTF unit quaternion [x, y, z, w].
	RotateDeg [3]float64 `json:"rotate,omitempty"`
	// Scale is the [sx, sy, sz] non-uniform scale (defaults to [1, 1, 1] when all zero).
	Scale [3]float64 `json:"scale,omitempty"`
}

// MeshInstOptions configures InstanceMeshGLBBytes.
type MeshInstOptions struct {
	// Transforms are the instances. When empty, they are read from TransformsPath.
	Transforms []MeshInstTransform
	// TransformsPath is a JSON array of MeshInstTransform, or a CSV file with 3, 6, 9 or 10 columns: tx,ty,tz, then rx,ry,rz, then sx,sy,sz, then a name.
	TransformsPath string
	// Seed is the deterministic seed of the jitters.
	Seed int64
	// Jitter moves each instance by a random amount of up to Jitter metres on each axis.
	Jitter float64
	// RotJitter turns each instance by a random amount of up to these degrees [rx, ry, rz].
	RotJitter [3]float64
	// ScaleJitter multiplies each instance's scale by a random factor in [1-ScaleJitter, 1+ScaleJitter]; in [0, 1).
	ScaleJitter float64
}

// MeshInstReport summarizes an InstanceMeshGLBBytes run.
type MeshInstReport struct {
	Instances int `json:"instances"`
	Meshes    int `json:"meshes"`
	Nodes     int `json:"nodes"`
	// Lost is the clips of the input, which move the nodes the instances replace.
	Lost scenefbx.Rig `json:"-" yaml:"-" xml:"-"`
}

type minstChunk struct {
	ChunkType uint32 `json:"-" yaml:"-" xml:"-"`
	Data      []byte `json:"-" yaml:"-" xml:"-"`
}

type minstGLBContainer struct {
	doc         map[string]json.RawMessage
	extraChunks []minstChunk
}

// InstanceMeshGLBBytes creates N zero-duplication glTF scene nodes from in, preserving the
// input BIN chunk, meshes, materials, and textures intact without duplicating vertex buffers.
func InstanceMeshGLBBytes(in []byte, opts MeshInstOptions) ([]byte, MeshInstReport, error) {
	transforms, err := minstResolveTransforms(opts)
	if err != nil {
		return nil, MeshInstReport{}, err
	}

	c, err := minstUnpackGLB(in)
	if err != nil {
		return nil, MeshInstReport{}, fmt.Errorf("%w", err)
	}

	meshCount, err := minstCountMeshes(c.doc)
	if err != nil {
		return nil, MeshInstReport{}, fmt.Errorf("%w", err)
	}
	if meshCount == 0 {
		return nil, MeshInstReport{}, errors.New("input GLB has no meshes")
	}

	oldNodes, err := minstParseNodes(c.doc)
	if err != nil {
		return nil, MeshInstReport{}, fmt.Errorf("%w", err)
	}
	scenes, activeScene, err := minstParseScenes(c.doc)
	if err != nil {
		return nil, MeshInstReport{}, fmt.Errorf("%w", err)
	}

	sourceRoots := minstExtractSourceRoots(oldNodes, scenes, activeScene, meshCount)
	if len(sourceRoots) == 0 {
		// Fallback: synthesize one node per mesh so every mesh is instanced.
		for m := range meshCount {
			rawMesh, _ := json.Marshal(m)
			oldNodes = append(oldNodes, map[string]json.RawMessage{"mesh": rawMesh})
			sourceRoots = append(sourceRoots, len(oldNodes)-1)
		}
	}

	var (
		newNodes   []map[string]json.RawMessage
		sceneRoots = make([]int, 0, len(transforms))
	)

	if len(sourceRoots) == 1 && minstIsSimpleMeshNode(oldNodes[sourceRoots[0]]) {
		srcNode := oldNodes[sourceRoots[0]]
		newNodes = make([]map[string]json.RawMessage, 0, len(transforms))
		for i, tr := range transforms {
			node := minstCloneNodeMap(srcNode)
			delete(node, "translation")
			delete(node, "rotation")
			delete(node, "scale")
			delete(node, "matrix")
			delete(node, "children")
			if err := minstApplyTransformToNode(node, tr, i); err != nil {
				return nil, MeshInstReport{}, fmt.Errorf("instance %d: %w", i, err)
			}
			idx := len(newNodes)
			newNodes = append(newNodes, node)
			sceneRoots = append(sceneRoots, idx)
		}
	} else {
		for i, tr := range transforms {
			childRoots := make([]int, 0, len(sourceRoots))
			for _, r := range sourceRoots {
				clonedIdx, err := minstCloneSubtree(oldNodes, r, &newNodes, map[int]bool{})
				if err != nil {
					return nil, MeshInstReport{}, fmt.Errorf("clone hierarchy: %w", err)
				}
				childRoots = append(childRoots, clonedIdx)
			}
			instNode := map[string]json.RawMessage{}
			if err := minstApplyTransformToNode(instNode, tr, i); err != nil {
				return nil, MeshInstReport{}, fmt.Errorf("instance %d: %w", i, err)
			}
			rawChildren, err := json.Marshal(childRoots)
			if err != nil {
				return nil, MeshInstReport{}, fmt.Errorf("marshal children: %w", err)
			}
			instNode["children"] = rawChildren
			idx := len(newNodes)
			newNodes = append(newNodes, instNode)
			sceneRoots = append(sceneRoots, idx)
		}
	}

	rawNodes, err := json.Marshal(newNodes)
	if err != nil {
		return nil, MeshInstReport{}, fmt.Errorf("marshal nodes: %w", err)
	}
	c.doc["nodes"] = rawNodes

	if len(scenes) == 0 {
		scenes = []map[string]json.RawMessage{{}}
		activeScene = 0
	}
	rawSceneRoots, err := json.Marshal(sceneRoots)
	if err != nil {
		return nil, MeshInstReport{}, fmt.Errorf("marshal scene nodes: %w", err)
	}
	scenes[activeScene]["nodes"] = rawSceneRoots
	rawScenes, err := json.Marshal(scenes)
	if err != nil {
		return nil, MeshInstReport{}, fmt.Errorf("marshal scenes: %w", err)
	}
	c.doc["scenes"] = rawScenes
	rawActiveScene, _ := json.Marshal(activeScene)
	c.doc["scene"] = rawActiveScene

	// Remove animations targeting old single-instance node indices to keep the glTF graph valid.
	var anims []struct{ Name string }
	if raw := c.doc["animations"]; raw != nil {
		if err := json.Unmarshal(raw, &anims); err != nil {
			return nil, MeshInstReport{}, fmt.Errorf("animations: %w", err)
		}
	}
	var lost scenefbx.Rig
	for i, an := range anims {
		if an.Name == "" {
			an.Name = fmt.Sprintf("animation%d", i)
		}
		lost.Clips = append(lost.Clips, an.Name)
	}
	delete(c.doc, "animations")

	outGLB, err := minstPackGLB(c)
	if err != nil {
		return nil, MeshInstReport{}, fmt.Errorf("%w", err)
	}

	rep := MeshInstReport{Instances: len(transforms), Meshes: meshCount, Nodes: len(newNodes), Lost: lost}
	return outGLB, rep, nil
}

func minstResolveTransforms(opts MeshInstOptions) ([]MeshInstTransform, error) {
	if !minstIsFinite(opts.ScaleJitter) || opts.ScaleJitter < 0 || opts.ScaleJitter >= 1 {
		return nil, fmt.Errorf("scale-jitter must be in [0, 1), got %v", opts.ScaleJitter)
	}
	if !minstIsFinite(opts.Jitter) || opts.Jitter < 0 {
		return nil, fmt.Errorf("jitter must be >= 0, got %v", opts.Jitter)
	}
	if r := opts.RotJitter; !minstVec3Finite(r) || r[0] < 0 || r[1] < 0 || r[2] < 0 {
		return nil, fmt.Errorf("rot-jitter must be >= 0, got %v", r)
	}
	transforms := slices.Clone(opts.Transforms)
	if len(transforms) == 0 {
		var err error
		if transforms, err = minstLoadTransformsFile(strings.TrimSpace(opts.TransformsPath)); err != nil {
			return nil, err
		}
	}

	rng := rand.New(rand.NewPCG(uint64(opts.Seed), uint64(opts.Seed)^0x9e3779b97f4a7c15))
	for i := range transforms {
		t := &transforms[i]
		if !minstVec3Finite(t.Translate) {
			return nil, fmt.Errorf("instance %d has non-finite translation", i)
		}
		if !minstVec3Finite(t.RotateDeg) {
			return nil, fmt.Errorf("instance %d has non-finite rotation", i)
		}
		if !minstVec3Finite(t.Scale) {
			return nil, fmt.Errorf("instance %d has non-finite scale", i)
		}
		if t.Scale == [3]float64{0, 0, 0} {
			t.Scale = [3]float64{1, 1, 1}
		}
		for k := range 3 {
			if opts.Jitter > 0 {
				t.Translate[k] += (rng.Float64()*2 - 1) * opts.Jitter
			}
		}
		for k, a := range opts.RotJitter {
			if a > 0 {
				t.RotateDeg[k] += (rng.Float64()*2 - 1) * a
			}
		}
		if opts.ScaleJitter > 0 {
			factor := 1.0 + (rng.Float64()*2.0-1.0)*opts.ScaleJitter
			t.Scale[0] *= factor
			t.Scale[1] *= factor
			t.Scale[2] *= factor
		}
		if strings.TrimSpace(t.Name) == "" {
			t.Name = fmt.Sprintf("inst_%d", i)
		}
	}

	return transforms, nil
}

func minstLoadTransformsFile(path string) ([]MeshInstTransform, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read transforms %s: %w", path, err)
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("transforms file %s is empty", path)
	}
	if trimmed[0] == '[' || strings.EqualFold(filepath.Ext(path), ".json") {
		return minstParseJSONTransforms(trimmed, path)
	}
	return minstParseCSVTransforms(trimmed, path)
}

func minstParseJSONTransforms(data []byte, path string) ([]MeshInstTransform, error) {
	var list []MeshInstTransform
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("decode JSON transforms %s: %w", path, err)
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("JSON transforms %s has no entries", path)
	}
	return list, nil
}

func minstParseCSVTransforms(data []byte, path string) ([]MeshInstTransform, error) {
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.Comment = '#'
	r.TrimLeadingSpace = true

	var out []MeshInstTransform
	rowNum := 0
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("parse CSV transforms %s: %w", path, err)
		}
		rowNum++
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		if len(out) == 0 && rowNum == 1 && minstIsCSVHeader(rec) {
			continue
		}
		if len(rec) != 3 && len(rec) != 6 && len(rec) != 9 && len(rec) != 10 {
			return nil, fmt.Errorf("CSV transforms %s row %d: expected 3, 6, 9, or 10 columns, got %d", path, rowNum, len(rec))
		}

		var tr MeshInstTransform
		tr.Scale = [3]float64{1, 1, 1}
		for i := range 3 {
			v, err := minstParseFiniteFloat(rec[i])
			if err != nil {
				return nil, fmt.Errorf("CSV transforms %s row %d col %d: %w", path, rowNum, i+1, err)
			}
			tr.Translate[i] = v
		}
		if len(rec) >= 6 {
			for i := range 3 {
				v, err := minstParseFiniteFloat(rec[3+i])
				if err != nil {
					return nil, fmt.Errorf("CSV transforms %s row %d col %d: %w", path, rowNum, 4+i, err)
				}
				tr.RotateDeg[i] = v
			}
		}
		if len(rec) >= 9 {
			for i := range 3 {
				v, err := minstParseFiniteFloat(rec[6+i])
				if err != nil {
					return nil, fmt.Errorf("CSV transforms %s row %d col %d: %w", path, rowNum, 7+i, err)
				}
				tr.Scale[i] = v
			}
		}
		if len(rec) == 10 {
			tr.Name = strings.TrimSpace(rec[9])
		}
		out = append(out, tr)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("CSV transforms %s has no entries", path)
	}
	return out, nil
}

func minstIsCSVHeader(rec []string) bool {
	if len(rec) == 0 {
		return false
	}
	first := strings.ToLower(strings.TrimSpace(rec[0]))
	return first == "tx" || first == "x" || first == "translate_x"
}

func minstParseFiniteFloat(raw string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || !minstIsFinite(v) {
		return 0, fmt.Errorf("invalid finite number %q", raw)
	}
	return v, nil
}

// minstEulerXYZDegToQuat converts Euler XYZ angles in degrees (R = Rz * Ry * Rx)
// to a unit glTF quaternion [x, y, z, w].
func minstEulerXYZDegToQuat(deg [3]float64) [4]float64 {
	const toRad = math.Pi / 180.0
	hx := deg[0] * toRad * 0.5
	hy := deg[1] * toRad * 0.5
	hz := deg[2] * toRad * 0.5

	cx, sx := math.Cos(hx), math.Sin(hx)
	cy, sy := math.Cos(hy), math.Sin(hy)
	cz, sz := math.Cos(hz), math.Sin(hz)

	x := sx*cy*cz - cx*sy*sz
	y := cx*sy*cz + sx*cy*sz
	z := cx*cy*sz - sx*sy*cz
	w := cx*cy*cz + sx*sy*sz

	norm := math.Sqrt(x*x + y*y + z*z + w*w)
	if norm > 0 {
		inv := 1.0 / norm
		x *= inv
		y *= inv
		z *= inv
		w *= inv
	} else {
		return [4]float64{0, 0, 0, 1}
	}
	return [4]float64{minstCleanZero64(x), minstCleanZero64(y), minstCleanZero64(z), minstCleanZero64(w)}
}

func minstApplyTransformToNode(node map[string]json.RawMessage, tr MeshInstTransform, idx int) error {
	name := strings.TrimSpace(tr.Name)
	if name == "" {
		name = fmt.Sprintf("inst_%d", idx)
	}
	rawName, err := json.Marshal(name)
	if err != nil {
		return fmt.Errorf("marshal name: %w", err)
	}
	node["name"] = rawName

	if !minstNearZero3(tr.Translate) {
		t32 := [3]float32{
			minstCleanZero32(float32(tr.Translate[0])),
			minstCleanZero32(float32(tr.Translate[1])),
			minstCleanZero32(float32(tr.Translate[2])),
		}
		rawT, err := json.Marshal(t32)
		if err != nil {
			return fmt.Errorf("marshal translation: %w", err)
		}
		node["translation"] = rawT
	}

	q := minstEulerXYZDegToQuat(tr.RotateDeg)
	if !minstNearIdentityQuat(q) {
		q32 := [4]float32{
			minstCleanZero32(float32(q[0])),
			minstCleanZero32(float32(q[1])),
			minstCleanZero32(float32(q[2])),
			minstCleanZero32(float32(q[3])),
		}
		rawR, err := json.Marshal(q32)
		if err != nil {
			return fmt.Errorf("marshal rotation: %w", err)
		}
		node["rotation"] = rawR
	}

	if !minstNearOne3(tr.Scale) {
		s32 := [3]float32{
			minstCleanZero32(float32(tr.Scale[0])),
			minstCleanZero32(float32(tr.Scale[1])),
			minstCleanZero32(float32(tr.Scale[2])),
		}
		rawS, err := json.Marshal(s32)
		if err != nil {
			return fmt.Errorf("marshal scale: %w", err)
		}
		node["scale"] = rawS
	}
	return nil
}

func minstIsSimpleMeshNode(node map[string]json.RawMessage) bool {
	if _, hasMesh := node["mesh"]; !hasMesh {
		return false
	}
	if raw, ok := node["children"]; ok && len(raw) > 0 && string(raw) != "null" && string(raw) != "[]" {
		return false
	}
	if raw, ok := node["matrix"]; ok && len(raw) > 0 && string(raw) != "null" {
		return false
	}
	if raw, ok := node["translation"]; ok && len(raw) > 0 && string(raw) != "null" {
		var t [3]float64
		if err := json.Unmarshal(raw, &t); err != nil || !minstNearZero3(t) {
			return false
		}
	}
	if raw, ok := node["rotation"]; ok && len(raw) > 0 && string(raw) != "null" {
		var q [4]float64
		if err := json.Unmarshal(raw, &q); err != nil || !minstNearIdentityQuat(q) {
			return false
		}
	}
	if raw, ok := node["scale"]; ok && len(raw) > 0 && string(raw) != "null" {
		var s [3]float64
		if err := json.Unmarshal(raw, &s); err != nil || !minstNearOne3(s) {
			return false
		}
	}
	return true
}

func minstCloneNodeMap(src map[string]json.RawMessage) map[string]json.RawMessage {
	dst := make(map[string]json.RawMessage, len(src))
	for k, v := range src {
		cp := make(json.RawMessage, len(v))
		copy(cp, v)
		dst[k] = cp
	}
	return dst
}

func minstCloneSubtree(oldNodes []map[string]json.RawMessage, srcIdx int, out *[]map[string]json.RawMessage, visiting map[int]bool) (int, error) {
	if srcIdx < 0 || srcIdx >= len(oldNodes) {
		return -1, fmt.Errorf("node index %d out of range [0, %d)", srcIdx, len(oldNodes))
	}
	if visiting[srcIdx] {
		return -1, fmt.Errorf("cycle detected at node %d", srcIdx)
	}
	visiting[srcIdx] = true
	defer delete(visiting, srcIdx)

	cloned := minstCloneNodeMap(oldNodes[srcIdx])
	if rawChildren, ok := cloned["children"]; ok && len(rawChildren) > 0 && string(rawChildren) != "null" {
		var oldChildren []int
		if err := json.Unmarshal(rawChildren, &oldChildren); err != nil {
			return -1, fmt.Errorf("decode node %d children: %w", srcIdx, err)
		}
		if len(oldChildren) > 0 {
			newChildren := make([]int, 0, len(oldChildren))
			for _, ch := range oldChildren {
				chIdx, err := minstCloneSubtree(oldNodes, ch, out, visiting)
				if err != nil {
					return -1, err
				}
				newChildren = append(newChildren, chIdx)
			}
			rawNewChildren, err := json.Marshal(newChildren)
			if err != nil {
				return -1, fmt.Errorf("marshal cloned children: %w", err)
			}
			cloned["children"] = rawNewChildren
		} else {
			delete(cloned, "children")
		}
	}

	idx := len(*out)
	*out = append(*out, cloned)
	return idx, nil
}

func minstCountMeshes(doc map[string]json.RawMessage) (int, error) {
	raw, ok := doc["meshes"]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return 0, nil
	}
	var meshes []json.RawMessage
	if err := json.Unmarshal(raw, &meshes); err != nil {
		return 0, fmt.Errorf("decode meshes: %w", err)
	}
	return len(meshes), nil
}

func minstParseNodes(doc map[string]json.RawMessage) ([]map[string]json.RawMessage, error) {
	raw, ok := doc["nodes"]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var nodes []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &nodes); err != nil {
		return nil, fmt.Errorf("decode nodes: %w", err)
	}
	for i := range nodes {
		if nodes[i] == nil {
			nodes[i] = map[string]json.RawMessage{}
		}
	}
	return nodes, nil
}

func minstParseScenes(doc map[string]json.RawMessage) ([]map[string]json.RawMessage, int, error) {
	raw, ok := doc["scenes"]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return nil, 0, nil
	}
	var scenes []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &scenes); err != nil {
		return nil, 0, fmt.Errorf("decode scenes: %w", err)
	}
	for i := range scenes {
		if scenes[i] == nil {
			scenes[i] = map[string]json.RawMessage{}
		}
	}
	active := 0
	if rawScene, ok := doc["scene"]; ok && len(rawScene) > 0 && string(rawScene) != "null" {
		if err := json.Unmarshal(rawScene, &active); err != nil {
			return nil, 0, fmt.Errorf("decode scene index: %w", err)
		}
	}
	if active < 0 || active >= len(scenes) {
		active = 0
	}
	return scenes, active, nil
}

func minstExtractSourceRoots(oldNodes []map[string]json.RawMessage, scenes []map[string]json.RawMessage, activeScene int, meshCount int) []int {
	if len(scenes) > 0 && activeScene >= 0 && activeScene < len(scenes) {
		if raw, ok := scenes[activeScene]["nodes"]; ok && len(raw) > 0 && string(raw) != "null" {
			var roots []int
			if err := json.Unmarshal(raw, &roots); err == nil {
				valid := make([]int, 0, len(roots))
				for _, r := range roots {
					if r >= 0 && r < len(oldNodes) {
						valid = append(valid, r)
					}
				}
				if len(valid) > 0 {
					return valid
				}
			}
		}
	}
	if len(oldNodes) == 0 {
		return nil
	}
	isChild := make([]bool, len(oldNodes))
	for _, n := range oldNodes {
		if raw, ok := n["children"]; ok && len(raw) > 0 && string(raw) != "null" {
			var ch []int
			if err := json.Unmarshal(raw, &ch); err == nil {
				for _, c := range ch {
					if c >= 0 && c < len(oldNodes) {
						isChild[c] = true
					}
				}
			}
		}
	}
	roots := make([]int, 0, len(oldNodes))
	for i := range oldNodes {
		if !isChild[i] {
			roots = append(roots, i)
		}
	}
	if len(roots) == 0 && meshCount > 0 {
		return []int{0}
	}
	return roots
}

func minstUnpackGLB(glb []byte) (*minstGLBContainer, error) {
	if len(glb) < 20 {
		return nil, diag.ErrNotGLB
	}
	magic := binary.LittleEndian.Uint32(glb[0:4])
	version := binary.LittleEndian.Uint32(glb[4:8])
	totalLen := binary.LittleEndian.Uint32(glb[8:12])
	if magic != minstGLBMagic {
		return nil, fmt.Errorf("invalid GLB magic 0x%08x", magic)
	}
	if version != minstGLBVersion {
		return nil, fmt.Errorf("unsupported GLB version %d (want 2)", version)
	}
	if int(totalLen) > len(glb) || totalLen < 20 {
		return nil, fmt.Errorf("truncated GLB (header length %d, file bytes %d)", totalLen, len(glb))
	}

	c := &minstGLBContainer{}
	offset := 12
	foundJSON := false
	for offset+8 <= int(totalLen) {
		chunkLen := int(binary.LittleEndian.Uint32(glb[offset : offset+4]))
		chunkType := binary.LittleEndian.Uint32(glb[offset+4 : offset+8])
		offset += 8
		if chunkLen < 0 || offset+chunkLen > int(totalLen) {
			return nil, fmt.Errorf("truncated GLB chunk (type 0x%08x, len %d)", chunkType, chunkLen)
		}
		chunkData := glb[offset : offset+chunkLen]
		offset += chunkLen

		if chunkType == minstChunkJSON && !foundJSON {
			var doc map[string]json.RawMessage
			if err := json.Unmarshal(chunkData, &doc); err != nil {
				return nil, fmt.Errorf("decode glTF JSON chunk: %w", err)
			}
			c.doc = doc
			foundJSON = true
			continue
		}
		copied := make([]byte, len(chunkData))
		copy(copied, chunkData)
		c.extraChunks = append(c.extraChunks, minstChunk{
			ChunkType: chunkType,
			Data:      copied,
		})
	}
	if !foundJSON {
		return nil, errors.New("GLB is missing a JSON chunk")
	}
	return c, nil
}

func minstPackGLB(c *minstGLBContainer) ([]byte, error) {
	jsonBytes, err := json.Marshal(c.doc)
	if err != nil {
		return nil, fmt.Errorf("marshal glTF JSON: %w", err)
	}
	jPad := (4 - len(jsonBytes)%4) % 4
	jLen := len(jsonBytes) + jPad

	total := 12 + 8 + jLen
	for _, ch := range c.extraChunks {
		pad := (4 - len(ch.Data)%4) % 4
		total += 8 + len(ch.Data) + pad
	}

	out := make([]byte, 0, total)
	var hdr [12]byte
	binary.LittleEndian.PutUint32(hdr[0:4], minstGLBMagic)
	binary.LittleEndian.PutUint32(hdr[4:8], minstGLBVersion)
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(total))
	out = append(out, hdr[:]...)

	var chHdr [8]byte
	binary.LittleEndian.PutUint32(chHdr[0:4], uint32(jLen))
	binary.LittleEndian.PutUint32(chHdr[4:8], minstChunkJSON)
	out = append(out, chHdr[:]...)
	out = append(out, jsonBytes...)
	for range jPad {
		out = append(out, 0x20)
	}

	for _, ch := range c.extraChunks {
		pad := (4 - len(ch.Data)%4) % 4
		cLen := len(ch.Data) + pad
		binary.LittleEndian.PutUint32(chHdr[0:4], uint32(cLen))
		binary.LittleEndian.PutUint32(chHdr[4:8], ch.ChunkType)
		out = append(out, chHdr[:]...)
		out = append(out, ch.Data...)
		padByte := byte(0x00)
		if ch.ChunkType == minstChunkJSON {
			padByte = 0x20
		}
		for range pad {
			out = append(out, padByte)
		}
	}
	return out, nil
}

func minstIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func minstVec3Finite(v [3]float64) bool {
	return minstIsFinite(v[0]) && minstIsFinite(v[1]) && minstIsFinite(v[2])
}

func minstNearZero3(v [3]float64) bool {
	return math.Abs(v[0]) <= minstIdentityEps &&
		math.Abs(v[1]) <= minstIdentityEps &&
		math.Abs(v[2]) <= minstIdentityEps
}

func minstNearOne3(v [3]float64) bool {
	return math.Abs(v[0]-1) <= minstIdentityEps &&
		math.Abs(v[1]-1) <= minstIdentityEps &&
		math.Abs(v[2]-1) <= minstIdentityEps
}

func minstNearIdentityQuat(q [4]float64) bool {
	if math.Abs(q[0]) <= minstIdentityEps &&
		math.Abs(q[1]) <= minstIdentityEps &&
		math.Abs(q[2]) <= minstIdentityEps &&
		math.Abs(math.Abs(q[3])-1) <= minstIdentityEps {
		return true
	}
	return false
}

func minstCleanZero64(v float64) float64 {
	if math.Abs(v) <= 1e-12 {
		return 0
	}
	return v
}

func minstCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}
