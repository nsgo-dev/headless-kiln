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
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
)

const (
	minstGLBMagic           uint32  = 0x46546C67 // "glTF"
	minstGLBVersion         uint32  = 2
	minstChunkJSON          uint32  = 0x4E4F534A // "JSON"
	minstChunkBIN           uint32  = 0x004E4942 // "BIN\0"
	minstDefaultCols        int     = 3
	minstDefaultRows        int     = 3
	minstDefaultCircleCount int     = 8
	minstDefaultLineCount   int     = 5
	minstDefaultSpacing     float64 = 2.0
	minstDefaultRadius      float64 = 3.0
	minstDefaultSeed        int64   = 1
	minstMaxScaleJitter     float64 = 0.9
	minstIdentityEps        float64 = 1e-7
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

// MeshInstOptions configures InstanceMeshGLB and InstanceMeshGLBBytes.
type MeshInstOptions struct {
	// Transforms is an optional explicit slice of instance transforms.
	// When non-empty, it takes precedence over TransformsPath and Layout.
	Transforms []MeshInstTransform
	// TransformsPath is an optional path to a JSON array or CSV transform file.
	// When non-empty (and Transforms is empty), transforms are loaded from this file.
	TransformsPath string
	// Layout selects the procedural layout when neither Transforms nor TransformsPath is set:
	// "grid" (default), "circle", or "line".
	Layout string
	// Cols is the grid column count along +X (default 3).
	Cols int
	// Rows is the grid row count along +Z (default 3).
	Rows int
	// Count is the instance count for "circle" (default 8) or "line" (default 5).
	Count int
	// Spacing is the X spacing for "grid" and "line" (default 2.0).
	Spacing float64
	// SpacingZ is the optional Z spacing for "grid" (defaults to Spacing when 0).
	SpacingZ float64
	// Radius is the ring radius for "circle" (default 3.0).
	Radius float64
	// Seed controls deterministic random variation when RandomYaw or ScaleJitter is enabled (default 1).
	Seed int64
	// RandomYaw adds a deterministic random Y rotation in [0, 360) degrees to each instance.
	RandomYaw bool
	// ScaleJitter applies a deterministic uniform scale multiplier in [1-ScaleJitter, 1+ScaleJitter]
	// per instance; valid range is [0, 0.9] (default 0).
	ScaleJitter float64
}

// DefaultMeshInstOptions returns default options for InstanceMeshGLB.
func DefaultMeshInstOptions() MeshInstOptions {
	return MeshInstOptions{
		Layout:      "grid",
		Cols:        minstDefaultCols,
		Rows:        minstDefaultRows,
		Spacing:     minstDefaultSpacing,
		Radius:      minstDefaultRadius,
		Seed:        minstDefaultSeed,
		RandomYaw:   false,
		ScaleJitter: 0,
	}
}

// ParseMeshInstLayout validates and normalizes a procedural layout name.
// Empty input returns "grid".
func ParseMeshInstLayout(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "grid", nil
	}
	switch s {
	case "grid", "circle", "line":
		return s, nil
	default:
		return "", fmt.Errorf("meshinst: layout %q must be grid, circle or line", raw)
	}
}

// MeshInstReport summarizes an InstanceMeshGLB or InstanceMeshGLBBytes run.
type MeshInstReport struct {
	Input            string  `json:"input,omitempty"`
	Output           string  `json:"output,omitempty"`
	InstanceCount    int     `json:"instanceCount"`
	MeshCount        int     `json:"meshCount"`
	NodeCount        int     `json:"nodeCount"`
	InputBytes       int     `json:"inputBytes"`
	OutputBytes      int     `json:"outputBytes"`
	BytesPerInstance float64 `json:"bytesPerInstance"`
	Layout           string  `json:"layout"`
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

// InstanceMeshGLB reads inPath, creates N zero-duplication glTF scene nodes sharing the
// input meshes and binary buffers, and writes the deterministic GLB atomically to outPath.
func InstanceMeshGLB(inPath, outPath string, opts MeshInstOptions) (MeshInstReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshInstReport{}, errors.New("meshinst: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshInstReport{}, errors.New("meshinst: output path is required")
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshInstReport{}, fmt.Errorf("meshinst: resolve %s: %w", inPath, err)
	}
	inBytes, err := os.ReadFile(absIn)
	if err != nil {
		return MeshInstReport{}, fmt.Errorf("meshinst: read %s: %w", inPath, err)
	}

	outBytes, rep, err := InstanceMeshGLBBytes(inBytes, opts)
	if err != nil {
		return MeshInstReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshInstReport{}, fmt.Errorf("meshinst: mkdir: %w", err)
	}
	if err := minstWriteFileAtomic(outPath, outBytes); err != nil {
		return MeshInstReport{}, fmt.Errorf("meshinst: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// InstanceMeshGLBBytes creates N zero-duplication glTF scene nodes from in, preserving the
// input BIN chunk, meshes, materials, and textures intact without duplicating vertex buffers.
func InstanceMeshGLBBytes(in []byte, opts MeshInstOptions) ([]byte, MeshInstReport, error) {
	transforms, layoutName, err := minstResolveTransforms(opts)
	if err != nil {
		return nil, MeshInstReport{}, err
	}

	c, err := minstUnpackGLB(in)
	if err != nil {
		return nil, MeshInstReport{}, fmt.Errorf("meshinst: %w", err)
	}

	meshCount, err := minstCountMeshes(c.doc)
	if err != nil {
		return nil, MeshInstReport{}, fmt.Errorf("meshinst: %w", err)
	}
	if meshCount == 0 {
		return nil, MeshInstReport{}, errors.New("meshinst: input GLB has no meshes")
	}

	oldNodes, err := minstParseNodes(c.doc)
	if err != nil {
		return nil, MeshInstReport{}, fmt.Errorf("meshinst: %w", err)
	}
	scenes, activeScene, err := minstParseScenes(c.doc)
	if err != nil {
		return nil, MeshInstReport{}, fmt.Errorf("meshinst: %w", err)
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
				return nil, MeshInstReport{}, fmt.Errorf("meshinst: instance %d: %w", i, err)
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
					return nil, MeshInstReport{}, fmt.Errorf("meshinst: clone hierarchy: %w", err)
				}
				childRoots = append(childRoots, clonedIdx)
			}
			instNode := map[string]json.RawMessage{}
			if err := minstApplyTransformToNode(instNode, tr, i); err != nil {
				return nil, MeshInstReport{}, fmt.Errorf("meshinst: instance %d: %w", i, err)
			}
			rawChildren, err := json.Marshal(childRoots)
			if err != nil {
				return nil, MeshInstReport{}, fmt.Errorf("meshinst: marshal children: %w", err)
			}
			instNode["children"] = rawChildren
			idx := len(newNodes)
			newNodes = append(newNodes, instNode)
			sceneRoots = append(sceneRoots, idx)
		}
	}

	rawNodes, err := json.Marshal(newNodes)
	if err != nil {
		return nil, MeshInstReport{}, fmt.Errorf("meshinst: marshal nodes: %w", err)
	}
	c.doc["nodes"] = rawNodes

	if len(scenes) == 0 {
		scenes = []map[string]json.RawMessage{{}}
		activeScene = 0
	}
	rawSceneRoots, err := json.Marshal(sceneRoots)
	if err != nil {
		return nil, MeshInstReport{}, fmt.Errorf("meshinst: marshal scene nodes: %w", err)
	}
	scenes[activeScene]["nodes"] = rawSceneRoots
	rawScenes, err := json.Marshal(scenes)
	if err != nil {
		return nil, MeshInstReport{}, fmt.Errorf("meshinst: marshal scenes: %w", err)
	}
	c.doc["scenes"] = rawScenes
	rawActiveScene, _ := json.Marshal(activeScene)
	c.doc["scene"] = rawActiveScene

	// Remove animations targeting old single-instance node indices to keep the glTF graph valid.
	var anims []struct{ Name string }
	if raw := c.doc["animations"]; raw != nil {
		if err := json.Unmarshal(raw, &anims); err != nil {
			return nil, MeshInstReport{}, fmt.Errorf("meshinst: animations: %w", err)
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
		return nil, MeshInstReport{}, fmt.Errorf("meshinst: %w", err)
	}

	bpi := math.Round((float64(len(outGLB))/float64(len(transforms)))*100) / 100
	rep := MeshInstReport{
		InstanceCount:    len(transforms),
		MeshCount:        meshCount,
		NodeCount:        len(newNodes),
		InputBytes:       len(in),
		OutputBytes:      len(outGLB),
		BytesPerInstance: bpi,
		Layout:           layoutName,
		Lost:             lost,
	}
	return outGLB, rep, nil
}

func minstResolveTransforms(opts MeshInstOptions) ([]MeshInstTransform, string, error) {
	if !minstIsFinite(opts.ScaleJitter) || opts.ScaleJitter < 0 || opts.ScaleJitter > minstMaxScaleJitter {
		return nil, "", fmt.Errorf("meshinst: scale-jitter must be in [0, %.1f], got %v", minstMaxScaleJitter, opts.ScaleJitter)
	}

	var (
		transforms []MeshInstTransform
		layoutName string
		err        error
	)

	switch {
	case len(opts.Transforms) > 0:
		transforms = make([]MeshInstTransform, len(opts.Transforms))
		copy(transforms, opts.Transforms)
		layoutName = "transforms"
	case strings.TrimSpace(opts.TransformsPath) != "":
		transforms, err = minstLoadTransformsFile(strings.TrimSpace(opts.TransformsPath))
		if err != nil {
			return nil, "", err
		}
		layoutName = "transforms"
	default:
		layoutName, err = ParseMeshInstLayout(opts.Layout)
		if err != nil {
			return nil, "", err
		}
		transforms, err = minstGenerateLayout(layoutName, opts)
		if err != nil {
			return nil, "", err
		}
	}

	if len(transforms) == 0 {
		return nil, "", errors.New("meshinst: at least one instance transform is required")
	}

	var rng *rand.Rand
	if opts.RandomYaw || opts.ScaleJitter > 0 {
		rng = rand.New(rand.NewPCG(uint64(opts.Seed), uint64(opts.Seed)^0x9e3779b97f4a7c15))
	}

	for i := range transforms {
		t := &transforms[i]
		if !minstVec3Finite(t.Translate) {
			return nil, "", fmt.Errorf("meshinst: instance %d has non-finite translation", i)
		}
		if !minstVec3Finite(t.RotateDeg) {
			return nil, "", fmt.Errorf("meshinst: instance %d has non-finite rotation", i)
		}
		if !minstVec3Finite(t.Scale) {
			return nil, "", fmt.Errorf("meshinst: instance %d has non-finite scale", i)
		}
		if t.Scale == [3]float64{0, 0, 0} {
			t.Scale = [3]float64{1, 1, 1}
		}
		if opts.RandomYaw {
			t.RotateDeg[1] += rng.Float64() * 360.0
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

	return transforms, layoutName, nil
}

func minstGenerateLayout(layout string, opts MeshInstOptions) ([]MeshInstTransform, error) {
	switch layout {
	case "grid":
		cols := opts.Cols
		if cols == 0 {
			cols = minstDefaultCols
		}
		if cols < 0 {
			return nil, fmt.Errorf("meshinst: cols must be > 0, got %d", cols)
		}
		rows := opts.Rows
		if rows == 0 {
			rows = minstDefaultRows
		}
		if rows < 0 {
			return nil, fmt.Errorf("meshinst: rows must be > 0, got %d", rows)
		}
		spacingX := opts.Spacing
		if spacingX == 0 {
			spacingX = minstDefaultSpacing
		}
		if !minstIsFinite(spacingX) || spacingX < 0 {
			return nil, fmt.Errorf("meshinst: spacing must be >= 0 and finite, got %v", opts.Spacing)
		}
		spacingZ := opts.SpacingZ
		if spacingZ == 0 {
			spacingZ = spacingX
		}
		if !minstIsFinite(spacingZ) || spacingZ < 0 {
			return nil, fmt.Errorf("meshinst: spacing-z must be >= 0 and finite, got %v", opts.SpacingZ)
		}

		out := make([]MeshInstTransform, 0, cols*rows)
		halfX := float64(cols-1) * 0.5
		halfZ := float64(rows-1) * 0.5
		idx := 0
		for r := range rows {
			for c := range cols {
				x := (float64(c) - halfX) * spacingX
				z := (float64(r) - halfZ) * spacingZ
				out = append(out, MeshInstTransform{
					Name:      fmt.Sprintf("inst_%d", idx),
					Translate: [3]float64{minstCleanZero64(x), 0, minstCleanZero64(z)},
					Scale:     [3]float64{1, 1, 1},
				})
				idx++
			}
		}
		return out, nil

	case "circle":
		count := opts.Count
		if count == 0 {
			count = minstDefaultCircleCount
		}
		if count < 0 {
			return nil, fmt.Errorf("meshinst: count must be > 0, got %d", count)
		}
		radius := opts.Radius
		if radius == 0 {
			radius = minstDefaultRadius
		}
		if !minstIsFinite(radius) || radius < 0 {
			return nil, fmt.Errorf("meshinst: radius must be >= 0 and finite, got %v", opts.Radius)
		}

		out := make([]MeshInstTransform, 0, count)
		for i := range count {
			theta := 2.0 * math.Pi * float64(i) / float64(count)
			x := radius * math.Cos(theta)
			z := radius * math.Sin(theta)
			// Face inward toward the origin in right-handed Y-up (+Z forward) space.
			yawDeg := math.Atan2(-x, -z) * 180.0 / math.Pi
			out = append(out, MeshInstTransform{
				Name:      fmt.Sprintf("inst_%d", i),
				Translate: [3]float64{minstCleanZero64(x), 0, minstCleanZero64(z)},
				RotateDeg: [3]float64{0, minstCleanZero64(yawDeg), 0},
				Scale:     [3]float64{1, 1, 1},
			})
		}
		return out, nil

	case "line":
		count := opts.Count
		if count == 0 {
			count = minstDefaultLineCount
		}
		if count < 0 {
			return nil, fmt.Errorf("meshinst: count must be > 0, got %d", count)
		}
		spacing := opts.Spacing
		if spacing == 0 {
			spacing = minstDefaultSpacing
		}
		if !minstIsFinite(spacing) || spacing < 0 {
			return nil, fmt.Errorf("meshinst: spacing must be >= 0 and finite, got %v", opts.Spacing)
		}

		out := make([]MeshInstTransform, 0, count)
		for i := range count {
			x := float64(i) * spacing
			out = append(out, MeshInstTransform{
				Name:      fmt.Sprintf("inst_%d", i),
				Translate: [3]float64{minstCleanZero64(x), 0, 0},
				Scale:     [3]float64{1, 1, 1},
			})
		}
		return out, nil

	default:
		return nil, fmt.Errorf("meshinst: unsupported layout %q", layout)
	}
}

func minstLoadTransformsFile(path string) ([]MeshInstTransform, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("meshinst: read transforms %s: %w", path, err)
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("meshinst: transforms file %s is empty", path)
	}
	if trimmed[0] == '[' || strings.EqualFold(filepath.Ext(path), ".json") {
		return minstParseJSONTransforms(trimmed, path)
	}
	return minstParseCSVTransforms(trimmed, path)
}

func minstParseJSONTransforms(data []byte, path string) ([]MeshInstTransform, error) {
	var list []MeshInstTransform
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("meshinst: decode JSON transforms %s: %w", path, err)
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("meshinst: JSON transforms %s has no entries", path)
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
			return nil, fmt.Errorf("meshinst: parse CSV transforms %s: %w", path, err)
		}
		rowNum++
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		if len(out) == 0 && rowNum == 1 && minstIsCSVHeader(rec) {
			continue
		}
		if len(rec) != 3 && len(rec) != 6 && len(rec) != 9 && len(rec) != 10 {
			return nil, fmt.Errorf("meshinst: CSV transforms %s row %d: expected 3, 6, 9, or 10 columns, got %d", path, rowNum, len(rec))
		}

		var tr MeshInstTransform
		tr.Scale = [3]float64{1, 1, 1}
		for i := range 3 {
			v, err := minstParseFiniteFloat(rec[i])
			if err != nil {
				return nil, fmt.Errorf("meshinst: CSV transforms %s row %d col %d: %w", path, rowNum, i+1, err)
			}
			tr.Translate[i] = v
		}
		if len(rec) >= 6 {
			for i := range 3 {
				v, err := minstParseFiniteFloat(rec[3+i])
				if err != nil {
					return nil, fmt.Errorf("meshinst: CSV transforms %s row %d col %d: %w", path, rowNum, 4+i, err)
				}
				tr.RotateDeg[i] = v
			}
		}
		if len(rec) >= 9 {
			for i := range 3 {
				v, err := minstParseFiniteFloat(rec[6+i])
				if err != nil {
					return nil, fmt.Errorf("meshinst: CSV transforms %s row %d col %d: %w", path, rowNum, 7+i, err)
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
		return nil, fmt.Errorf("meshinst: CSV transforms %s has no entries", path)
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

func minstWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshinst-*.tmp")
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
