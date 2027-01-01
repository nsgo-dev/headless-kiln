package animclipedit

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

const (
	ashfDefaultRotateOrder = "pre"
)

// AnimShiftOptions configures ShiftAnimGLB, applying constant spatial keyframe
// offsets (translation, Euler rotation bias, and scale multiplier) to matching
// animation tracks in a GLB file.
type AnimShiftOptions struct {
	// Clip names a single animation clip to shift; empty shifts all clips in the GLB.
	Clip string
	// Mask is a comma-separated list of joint globs (animcore.MatchJoint) matched against target node names; empty matches all animated nodes.
	Mask string
	// Translate is the additive (dx, dy, dz) offset in meters applied to matching
	// translation tracks.
	Translate [3]float64
	// RotateDeg is the XYZ Euler rotation bias in degrees applied to matching
	// rotation quaternion tracks.
	RotateDeg [3]float64
	// RotateOrder controls quaternion multiplication order: "pre" (default, parent/world
	// frame: q_out = q_bias * q) or "post" (local bone frame: q_out = q * q_bias).
	// "world" and "local" are accepted as aliases for "pre" and "post".
	RotateOrder string
	// Scale is the multiplicative (sx, sy, sz) factor applied to matching scale tracks
	// (and translation tracks when ScaleTranslation is true). All components must be > 0;
	// when ScaleExplicit is false and Scale is [0, 0, 0], it defaults to [1, 1, 1].
	Scale         [3]float64
	ScaleExplicit bool
	// ScaleTranslation multiplies matching translation keyframes by Scale before adding
	// Translate (useful for cm-to-m unit conversion).
	ScaleTranslation bool
}

// DefaultAnimShiftOptions returns the default options for ShiftAnimGLB.
func DefaultAnimShiftOptions() AnimShiftOptions {
	return AnimShiftOptions{
		RotateOrder:   ashfDefaultRotateOrder,
		Scale:         [3]float64{1, 1, 1},
		ScaleExplicit: true,
	}
}

// AnimShiftReport summarizes the outcome of ShiftAnimGLB.
type AnimShiftReport struct {
	Input             string     `json:"input"`
	Output            string     `json:"output"`
	ClipsProcessed    int        `json:"clipsProcessed"`
	ChannelsModified  int        `json:"channelsModified"`
	KeyframesModified int        `json:"keyframesModified"`
	Translate         [3]float64 `json:"translate"`
	RotateDeg         [3]float64 `json:"rotateDeg"`
	Scale             [3]float64 `json:"scale"`
	RotateOrder       string     `json:"rotateOrder"`
	ScaleTranslation  bool       `json:"scaleTranslation"`
}

type ashfQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

// ShiftAnimGLB applies constant spatial transform offsets (translation, XYZ Euler rotation
// bias, and scale multiplier) across all keyframes of matching nodes/bones in inPath,
// updates output accessor min/max bounds, and writes the deterministic GLB atomically to
// outPath while preserving all meshes, materials, skins, nodes, and untouched clips.
func ShiftAnimGLB(inPath, outPath string, opts AnimShiftOptions) (AnimShiftReport, error) {
	var rep AnimShiftReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animshift: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animshift: output path is required")
	}
	if !ashfIsFinite3(opts.Translate) {
		return rep, fmt.Errorf("animshift: translate must be finite, got %v", opts.Translate)
	}
	if !ashfIsFinite3(opts.RotateDeg) {
		return rep, fmt.Errorf("animshift: rotate-deg must be finite, got %v", opts.RotateDeg)
	}

	scale := opts.Scale
	if !opts.ScaleExplicit && scale == ([3]float64{0, 0, 0}) {
		scale = [3]float64{1, 1, 1}
	}
	if !ashfIsFinite3(scale) || scale[0] <= 0 || scale[1] <= 0 || scale[2] <= 0 {
		return rep, fmt.Errorf("animshift: scale components must be finite and > 0, got %v", opts.Scale)
	}

	rotOrder, err := ashfParseRotateOrder(opts.RotateOrder)
	if err != nil {
		return rep, err
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animshift: read %q: %w", inPath, err)
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animshift: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animshift: input GLB contains no animations")
	}

	targetIdx := -1
	if clipName := strings.TrimSpace(opts.Clip); clipName != "" {
		targetIdx = animcore.FindClipIndex(doc, clipName)
		if targetIdx < 0 {
			return rep, diag.Usagef("animshift: clip %q not found (available: %v)", opts.Clip, animcore.AvailableClipNames(doc))
		}
	}

	maskTokens := ashfParseMask(opts.Mask)
	hasTranslate := opts.Translate[0] != 0 || opts.Translate[1] != 0 || opts.Translate[2] != 0
	hasRotate := opts.RotateDeg[0] != 0 || opts.RotateDeg[1] != 0 || opts.RotateDeg[2] != 0
	hasScale := scale[0] != 1 || scale[1] != 1 || scale[2] != 1
	qBias := ashfEulerXYZToQuat(opts.RotateDeg[0], opts.RotateDeg[1], opts.RotateDeg[2])

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))
	processedAnims := make(map[int]bool, len(doc.Animations))

	var (
		clipsProcessed    int
		channelsModified  int
		keyframesModified int
	)

	for ai, srcAnim := range doc.Animations {
		if targetIdx >= 0 && ai != targetIdx {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		extracted := animslice.AsliceExtractClip(srcAnim)
		clipsProcessed++
		processedAnims[ai] = true

		outChannels := make([]animcore.AsliceChannel, 0, len(extracted.Channels))
		for _, ch := range extracted.Channels {
			nodeName := ""
			if ch.Node >= 0 && ch.Node < len(doc.Nodes) {
				nodeName = doc.Nodes[ch.Node].Name
			}

			vals := slices.Clone(ch.Values)
			modified := false

			if ashfNodeMatchesMask(nodeName, maskTokens) {
				nKeys := len(ch.Times)
				switch ch.Path {
				case string(gltf.PathTranslation):
					if (hasTranslate || (opts.ScaleTranslation && hasScale)) && ch.Stride == 3 && len(vals) >= nKeys*3 {
						for k := range nKeys {
							x := float64(vals[k*3])
							y := float64(vals[k*3+1])
							z := float64(vals[k*3+2])
							if opts.ScaleTranslation && hasScale {
								x *= scale[0]
								y *= scale[1]
								z *= scale[2]
							}
							if hasTranslate {
								x += opts.Translate[0]
								y += opts.Translate[1]
								z += opts.Translate[2]
							}
							vals[k*3] = ashfCleanZero(float32(x))
							vals[k*3+1] = ashfCleanZero(float32(y))
							vals[k*3+2] = ashfCleanZero(float32(z))
						}
						modified = true
					}
				case string(gltf.PathRotation):
					if hasRotate && ch.Stride == 4 && len(vals) >= nKeys*4 {
						for k := range nKeys {
							q := ashfQuatNormalize(ashfQuat{
								X: float64(vals[k*4]),
								Y: float64(vals[k*4+1]),
								Z: float64(vals[k*4+2]),
								W: float64(vals[k*4+3]),
							})
							var qOut ashfQuat
							if rotOrder == "post" {
								qOut = ashfQuatMul(q, qBias)
							} else {
								qOut = ashfQuatMul(qBias, q)
							}
							qOut = ashfQuatNormalize(qOut)
							vals[k*4] = ashfCleanZero(float32(qOut.X))
							vals[k*4+1] = ashfCleanZero(float32(qOut.Y))
							vals[k*4+2] = ashfCleanZero(float32(qOut.Z))
							vals[k*4+3] = ashfCleanZero(float32(qOut.W))
						}
						ashfUnwrapQuats(vals)
						modified = true
					}
				case string(gltf.PathScale):
					if hasScale && ch.Stride == 3 && len(vals) >= nKeys*3 {
						for k := range nKeys {
							vals[k*3] = ashfCleanZero(float32(float64(vals[k*3]) * scale[0]))
							vals[k*3+1] = ashfCleanZero(float32(float64(vals[k*3+1]) * scale[1]))
							vals[k*3+2] = ashfCleanZero(float32(float64(vals[k*3+2]) * scale[2]))
						}
						modified = true
					}
				}
			}

			if modified {
				channelsModified++
				keyframesModified += len(ch.Times)
			}

			outChannels = append(outChannels, animcore.AsliceChannel{
				Node:          ch.Node,
				Path:          ch.Path,
				Interpolation: ch.Interpolation,
				Times:         slices.Clone(ch.Times),
				Values:        vals,
				Stride:        ch.Stride,
			})
		}

		c := animcore.AsliceClip{
			Name:     extracted.Name,
			Channels: outChannels,
		}
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c})
	}

	outGLB, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animshift: repack glb: %w", err)
	}
	outGLB, err = ashfSetOutputAccessorMinMax(outGLB, processedAnims)
	if err != nil {
		return rep, fmt.Errorf("animshift: update accessor min/max: %w", err)
	}
	if _, err := modelfile.Load(outGLB, nil); err != nil {
		return rep, fmt.Errorf("animshift: verify output glb: %w", err)
	}
	if err := ashfWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animshift: write %q: %w", outPath, err)
	}

	rep = AnimShiftReport{
		Input:             inPath,
		Output:            outPath,
		ClipsProcessed:    clipsProcessed,
		ChannelsModified:  channelsModified,
		KeyframesModified: keyframesModified,
		Translate:         R6Vec3(opts.Translate),
		RotateDeg:         R6Vec3(opts.RotateDeg),
		Scale:             R6Vec3(scale),
		RotateOrder:       rotOrder,
		ScaleTranslation:  opts.ScaleTranslation,
	}
	return rep, nil
}

func ashfIsFinite3(v [3]float64) bool {
	for _, x := range v {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return false
		}
	}
	return true
}

func ashfParseRotateOrder(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "pre", "world":
		return "pre", nil
	case "post", "local":
		return "post", nil
	default:
		return "", fmt.Errorf("animshift: invalid rotate-order %q (want pre or post)", raw)
	}
}

func ashfParseMask(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	var out []string
	for _, tok := range strings.Split(trimmed, ",") {
		s := strings.ToLower(strings.TrimSpace(tok))
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func ashfNodeMatchesMask(nodeName string, tokens []string) bool {
	if len(tokens) == 0 {
		return true
	}
	return animcore.MatchAnyJoint(tokens, nodeName)
}

// ashfEulerXYZToQuat converts XYZ Euler angles in degrees to a unit quaternion
// applying X, then Y, then Z (q = qz * qy * qx).
func ashfEulerXYZToQuat(rxDeg, ryDeg, rzDeg float64) ashfQuat {
	const degToRad = math.Pi / 180.0
	hx := rxDeg * degToRad * 0.5
	hy := ryDeg * degToRad * 0.5
	hz := rzDeg * degToRad * 0.5

	qx := ashfQuat{X: math.Sin(hx), W: math.Cos(hx)}
	qy := ashfQuat{Y: math.Sin(hy), W: math.Cos(hy)}
	qz := ashfQuat{Z: math.Sin(hz), W: math.Cos(hz)}

	return ashfQuatNormalize(ashfQuatMul(qz, ashfQuatMul(qy, qx)))
}

func ashfQuatMul(a, b ashfQuat) ashfQuat {
	return ashfQuat{
		X: a.W*b.X + a.X*b.W + a.Y*b.Z - a.Z*b.Y,
		Y: a.W*b.Y - a.X*b.Z + a.Y*b.W + a.Z*b.X,
		Z: a.W*b.Z + a.X*b.Y - a.Y*b.X + a.Z*b.W,
		W: a.W*b.W - a.X*b.X - a.Y*b.Y - a.Z*b.Z,
	}
}

func ashfQuatNormalize(q ashfQuat) ashfQuat {
	n := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if n < 1e-12 {
		return ashfQuat{W: 1}
	}
	inv := 1.0 / n
	return ashfQuat{
		X: q.X * inv,
		Y: q.Y * inv,
		Z: q.Z * inv,
		W: q.W * inv,
	}
}

func ashfUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i] = ashfCleanZero(-vals[i])
			vals[i+1] = ashfCleanZero(-vals[i+1])
			vals[i+2] = ashfCleanZero(-vals[i+2])
			vals[i+3] = ashfCleanZero(-vals[i+3])
		}
	}
}

func ashfCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

// ashfSetOutputAccessorMinMax computes component-wise min/max bounds on every float32
// output accessor referenced by the processed animations in glb.
func ashfSetOutputAccessorMinMax(glb []byte, targetAnims map[int]bool) ([]byte, error) {
	if len(targetAnims) == 0 {
		return glb, nil
	}
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, errors.New("malformed BIN chunk")
		}
		bin = rest[8 : 8+bLen]
	}

	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, err
	}
	var (
		animations  []map[string]json.RawMessage
		accessors   []map[string]json.RawMessage
		bufferViews []map[string]json.RawMessage
	)
	if raw, ok := doc["animations"]; ok {
		if err := json.Unmarshal(raw, &animations); err != nil {
			return nil, err
		}
	}
	if raw, ok := doc["accessors"]; ok {
		if err := json.Unmarshal(raw, &accessors); err != nil {
			return nil, err
		}
	}
	if raw, ok := doc["bufferViews"]; ok {
		if err := json.Unmarshal(raw, &bufferViews); err != nil {
			return nil, err
		}
	}

	outputAccs := make(map[int]bool)
	for ai, animObj := range animations {
		if !targetAnims[ai] {
			continue
		}
		sRaw, ok := animObj["samplers"]
		if !ok {
			continue
		}
		var samplers []struct {
			Output int `json:"output"`
		}
		if err := json.Unmarshal(sRaw, &samplers); err != nil {
			continue
		}
		for _, s := range samplers {
			if s.Output >= 0 && s.Output < len(accessors) {
				outputAccs[s.Output] = true
			}
		}
	}

	for accIdx := range outputAccs {
		acc := accessors[accIdx]
		var (
			bvIdx    = -1
			accOff   = 0
			compType = 0
			count    = 0
			accType  = ""
		)
		if raw, ok := acc["bufferView"]; ok {
			_ = json.Unmarshal(raw, &bvIdx)
		}
		if raw, ok := acc["byteOffset"]; ok {
			_ = json.Unmarshal(raw, &accOff)
		}
		if raw, ok := acc["componentType"]; ok {
			_ = json.Unmarshal(raw, &compType)
		}
		if raw, ok := acc["count"]; ok {
			_ = json.Unmarshal(raw, &count)
		}
		if raw, ok := acc["type"]; ok {
			_ = json.Unmarshal(raw, &accType)
		}
		if bvIdx < 0 || bvIdx >= len(bufferViews) || compType != 5126 || count <= 0 {
			continue
		}
		comps := 0
		switch accType {
		case "SCALAR":
			comps = 1
		case "VEC2":
			comps = 2
		case "VEC3":
			comps = 3
		case "VEC4":
			comps = 4
		default:
			continue
		}

		bv := bufferViews[bvIdx]
		bvOff, bvStride := 0, comps*4
		if raw, ok := bv["byteOffset"]; ok {
			_ = json.Unmarshal(raw, &bvOff)
		}
		if raw, ok := bv["byteStride"]; ok {
			var s int
			if err := json.Unmarshal(raw, &s); err == nil && s > 0 {
				bvStride = s
			}
		}

		base := bvOff + accOff
		lastEnd := base + (count-1)*bvStride + comps*4
		if base < 0 || lastEnd > len(bin) {
			continue
		}

		minVals := make([]float32, comps)
		maxVals := make([]float32, comps)
		for i := range count {
			elemOff := base + i*bvStride
			for c := range comps {
				v := ashfCleanZero(math.Float32frombits(binary.LittleEndian.Uint32(bin[elemOff+c*4 : elemOff+c*4+4])))
				if i == 0 {
					minVals[c] = v
					maxVals[c] = v
				} else {
					if v < minVals[c] {
						minVals[c] = v
					}
					if v > maxVals[c] {
						maxVals[c] = v
					}
				}
			}
		}
		acc["min"], _ = json.Marshal(minVals)
		acc["max"], _ = json.Marshal(maxVals)
	}

	var err error
	if doc["accessors"], err = json.Marshal(accessors); err != nil {
		return nil, err
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return animcore.PackAnimGLB(jb, bin), nil
}

func ashfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-animshift-*.tmp")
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
