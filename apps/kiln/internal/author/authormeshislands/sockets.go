package authormeshislands

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// AutoSocketPreset names a built-in game-engine hardpoint auto-placement preset.
type AutoSocketPreset string

const (
	// SocketPresetCharacter places humanoid attachment hardpoints (hands, head, back, hips, feet, chest VFX).
	SocketPresetCharacter AutoSocketPreset = "character"
	// SocketPresetWeapon places weapon hardpoints (grip, muzzle, tip, sight, VFX trail start/end).
	SocketPresetWeapon AutoSocketPreset = "weapon"
	// SocketPresetVehicle places vehicle hardpoints (driver, 4 wheels, headlights, exhaust, roof mount).
	SocketPresetVehicle AutoSocketPreset = "vehicle"
	// SocketPresetProp places prop hardpoints (base, top, VFX anchor, interact).
	SocketPresetProp AutoSocketPreset = "prop"
)

// AutoSocketPresets lists all valid -auto preset names in deterministic order.
var AutoSocketPresets = []string{
	string(SocketPresetCharacter),
	string(SocketPresetWeapon),
	string(SocketPresetVehicle),
	string(SocketPresetProp),
}

// ParseAutoSocketPreset validates a preset name.
func ParseAutoSocketPreset(s string) (AutoSocketPreset, error) {
	switch AutoSocketPreset(strings.ToLower(strings.TrimSpace(s))) {
	case SocketPresetCharacter:
		return SocketPresetCharacter, nil
	case SocketPresetWeapon:
		return SocketPresetWeapon, nil
	case SocketPresetVehicle:
		return SocketPresetVehicle, nil
	case SocketPresetProp:
		return SocketPresetProp, nil
	default:
		return "", fmt.Errorf("unknown socket preset %q (want one of %s)", s, strings.Join(AutoSocketPresets, ", "))
	}
}

// SocketSpec describes a socket node to insert or update in a GLB hierarchy.
type SocketSpec struct {
	Name          string
	Parent        string     // empty attaches to the default scene root
	LocalPosition [3]float64 // local translation relative to Parent
	LocalEulerDeg [3]float64 // local XYZ Euler rotation in degrees
	HasRotation   bool
	// LocalRotation overrides LocalEulerDeg when HasQuat is true.
	LocalRotation [4]float64
	HasQuat       bool
}

// ParseSocketSpec parses "name[:parent][:x,y,z[:rx,ry,rz]]".
// Parent bone names containing colons (such as "mixamorig:RightHand") are supported.
func ParseSocketSpec(raw string) (SocketSpec, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return SocketSpec{}, errors.New("socket spec is empty")
	}
	parts := strings.Split(raw, ":")
	name := strings.TrimSpace(parts[0])
	if name == "" {
		return SocketSpec{}, fmt.Errorf("socket spec %q: missing socket name", raw)
	}
	if len(parts) == 1 {
		return SocketSpec{Name: name}, nil
	}

	tail := parts[1:]
	spec := SocketSpec{Name: name}

	// Parse trailing :x,y,z or :x,y,z:rx,ry,rz from the right so parent names containing ':' work.
	if len(tail) >= 2 && looksLikeVec3(tail[len(tail)-1]) && looksLikeVec3(tail[len(tail)-2]) {
		rot, err := parseVec3(tail[len(tail)-1])
		if err != nil {
			return SocketSpec{}, fmt.Errorf("socket spec %q: rotation: %w", raw, err)
		}
		pos, err := parseVec3(tail[len(tail)-2])
		if err != nil {
			return SocketSpec{}, fmt.Errorf("socket spec %q: position: %w", raw, err)
		}
		spec.LocalPosition = pos
		spec.LocalEulerDeg = rot
		spec.HasRotation = true
		tail = tail[:len(tail)-2]
	} else if len(tail) >= 1 && looksLikeVec3(tail[len(tail)-1]) {
		pos, err := parseVec3(tail[len(tail)-1])
		if err != nil {
			return SocketSpec{}, fmt.Errorf("socket spec %q: position: %w", raw, err)
		}
		spec.LocalPosition = pos
		tail = tail[:len(tail)-1]
	}

	spec.Parent = strings.TrimSpace(strings.Join(tail, ":"))
	return spec, nil
}

func looksLikeVec3(s string) bool {
	return strings.Contains(s, ",")
}

func parseVec3(s string) ([3]float64, error) {
	fields := strings.Split(s, ",")
	if len(fields) != 3 {
		return [3]float64{}, fmt.Errorf("want x,y,z with three numbers, got %q", s)
	}
	var out [3]float64
	for i, f := range fields {
		v, err := strconv.ParseFloat(strings.TrimSpace(f), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, fmt.Errorf("want finite number for component %d, got %q", i+1, f)
		}
		out[i] = v
	}
	return out, nil
}

// SocketEntry describes one empty/socket node in a GLB document.
type SocketEntry struct {
	Name          string     `json:"name"`
	NodeIndex     int        `json:"nodeIndex"`
	Parent        string     `json:"parent,omitempty"`
	ParentIndex   int        `json:"parentIndex"`
	ParentIsBone  bool       `json:"parentIsBone"`
	LocalPosition [3]float64 `json:"localPosition"`
	LocalRotation [4]float64 `json:"localRotation"`
	LocalEulerDeg [3]float64 `json:"localEulerDeg"`
	LocalScale    [3]float64 `json:"localScale"`
	WorldPosition [3]float64 `json:"worldPosition"`
	WorldRotation [4]float64 `json:"worldRotation"`
	WorldForward  [3]float64 `json:"worldForward"`
	WorldUp       [3]float64 `json:"worldUp"`
}

// SocketManifest is the engine-ready JSON socket table exported by -manifest.
type SocketManifest struct {
	Version    int           `json:"version"`
	Source     string        `json:"source,omitempty"`
	AssetKind  string        `json:"assetKind,omitempty"`
	Coordinate string        `json:"coordinate"`
	Sockets    []SocketEntry `json:"sockets"`
}

// SocketValidationIssue describes one problem found on a socket node.
type SocketValidationIssue struct {
	Severity string `json:"severity"` // "error" or "warning"
	Socket   string `json:"socket"`
	Code     string `json:"code"`
	Message  string `json:"message"`
}

// SocketValidationReport summarizes socket validation results.
type SocketValidationReport struct {
	Passed   bool                    `json:"passed"`
	Sockets  int                     `json:"sockets"`
	Errors   int                     `json:"errors"`
	Warnings int                     `json:"warnings"`
	Issues   []SocketValidationIssue `json:"issues,omitempty"`
}

// SocketEditReport summarizes mutations applied to a GLB's sockets.
type SocketEditReport struct {
	Preset  string   `json:"preset,omitempty"`
	Added   []string `json:"added,omitempty"`
	Updated []string `json:"updated,omitempty"`
	Removed []string `json:"removed,omitempty"`
}

func (r *SocketValidationReport) AddIssue(severity, socket, code, msg string) {
	r.Issues = append(r.Issues, SocketValidationIssue{
		Severity: severity,
		Socket:   socket,
		Code:     code,
		Message:  msg,
	})
	if severity == "error" {
		r.Errors++
		r.Passed = false
	} else {
		r.Warnings++
	}
}

// --- Internal GLB representation ---

type GlbNodeView struct {
	Name        string       `json:"name,omitempty"`
	Children    []int        `json:"children,omitempty"`
	Mesh        *int         `json:"mesh,omitempty"`
	Camera      *int         `json:"camera,omitempty"`
	Skin        *int         `json:"skin,omitempty"`
	Matrix      *[16]float64 `json:"matrix,omitempty"`
	Translation *[3]float64  `json:"translation,omitempty"`
	Rotation    *[4]float64  `json:"rotation,omitempty"`
	Scale       *[3]float64  `json:"scale,omitempty"`
}

func IsSocketPrefix(name string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(name)), "socket_")
}

func PackGLBBytes(jsonChunk, binChunk []byte) []byte {
	jPad := (4 - len(jsonChunk)%4) % 4
	jLen := len(jsonChunk) + jPad
	total := 12 + 8 + jLen
	bPad := 0
	bLen := 0
	if len(binChunk) > 0 {
		bPad = (4 - len(binChunk)%4) % 4
		bLen = len(binChunk) + bPad
		total += 8 + bLen
	}
	out := make([]byte, 0, total)
	out = binary.LittleEndian.AppendUint32(out, 0x46546C67) // "glTF"
	out = binary.LittleEndian.AppendUint32(out, 2)          // version 2
	out = binary.LittleEndian.AppendUint32(out, uint32(total))

	out = binary.LittleEndian.AppendUint32(out, uint32(jLen))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A) // "JSON"
	out = append(out, jsonChunk...)
	for range jPad {
		out = append(out, 0x20)
	}
	if len(binChunk) > 0 {
		out = binary.LittleEndian.AppendUint32(out, uint32(bLen))
		out = binary.LittleEndian.AppendUint32(out, 0x004E4942) // "BIN\0"
		out = append(out, binChunk...)
		for range bPad {
			out = append(out, 0x00)
		}
	}
	return out
}

// --- Mesh world bounds & auto-placement ---

type Aabb3 struct {
	Min [3]float64 `json:"-" yaml:"-" xml:"-"`
	Max [3]float64 `json:"-" yaml:"-" xml:"-"`
	Ok  bool       `json:"-" yaml:"-" xml:"-"`
}

func (b *Aabb3) Include(p [3]float64) {
	if !b.Ok {
		b.Min, b.Max, b.Ok = p, p, true
		return
	}
	for i := range 3 {
		if p[i] < b.Min[i] {
			b.Min[i] = p[i]
		}
		if p[i] > b.Max[i] {
			b.Max[i] = p[i]
		}
	}
}

func (b Aabb3) Center() [3]float64 {
	return [3]float64{
		0.5 * (b.Min[0] + b.Max[0]),
		0.5 * (b.Min[1] + b.Max[1]),
		0.5 * (b.Min[2] + b.Max[2]),
	}
}

func (b Aabb3) Size() [3]float64 {
	return [3]float64{
		b.Max[0] - b.Min[0],
		b.Max[1] - b.Min[1],
		b.Max[2] - b.Min[2],
	}
}

func ClassifyHumanoidBone(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	for _, prefix := range []string{
		"mixamorig:", "mixamorig_", "valvebiped.bip01_",
		"bip01_", "bip01 ", "def-", "def_", "org-", "org_",
		"mch-", "mch_", "j_bip_", "bone_",
	} {
		s = strings.TrimPrefix(s, prefix)
	}
	side := detectBoneSide(s)
	compact := strings.NewReplacer("_", "", "-", "", ".", "", " ", "", ":", "").Replace(s)

	// Exclude finger / toe sub-bones from matching hand / foot.
	if containsAny(compact, "thumb", "index", "middle", "ring", "pinky", "little", "finger") {
		return ""
	}
	switch {
	case containsAny(compact, "hand", "wrist", "palm"):
		if side == "Left" {
			return "LeftHand"
		}
		if side == "Right" {
			return "RightHand"
		}
	case containsAny(compact, "lowerarm", "forearm", "elbow"):
		if side == "Left" {
			return "LeftLowerArm"
		}
		if side == "Right" {
			return "RightLowerArm"
		}
	case containsAny(compact, "head", "skull") && !containsAny(compact, "top", "end"):
		return "Head"
	case containsAny(compact, "upperchest", "spine2", "spine02", "spine3", "spine03"):
		return "UpperChest"
	case containsAny(compact, "chest", "thorax", "spine1", "spine01"):
		return "Chest"
	case containsAny(compact, "spine"):
		return "Spine"
	case containsAny(compact, "hips", "pelvis"):
		return "Hips"
	case containsAny(compact, "upperleg", "thigh", "upleg"):
		if side == "Left" {
			return "LeftUpperLeg"
		}
		if side == "Right" {
			return "RightUpperLeg"
		}
	case containsAny(compact, "foot", "ankle") && !containsAny(compact, "toe"):
		if side == "Left" {
			return "LeftFoot"
		}
		if side == "Right" {
			return "RightFoot"
		}
	}
	return ""
}

func detectBoneSide(lower string) string {
	if strings.Contains(lower, "left") ||
		strings.HasSuffix(lower, ".l") || strings.HasSuffix(lower, "_l") || strings.HasSuffix(lower, "-l") ||
		strings.HasPrefix(lower, "l_") || strings.HasPrefix(lower, "l.") || strings.HasPrefix(lower, "l-") {
		return "Left"
	}
	if strings.Contains(lower, "right") ||
		strings.HasSuffix(lower, ".r") || strings.HasSuffix(lower, "_r") || strings.HasSuffix(lower, "-r") ||
		strings.HasPrefix(lower, "r_") || strings.HasPrefix(lower, "r.") || strings.HasPrefix(lower, "r-") {
		return "Right"
	}
	return ""
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// --- Double-precision 3D math helpers ---

// EulerDegToQuat converts XYZ Euler angles in degrees (Rz * Ry * Rx) to a unit glTF quaternion [x, y, z, w].
func EulerDegToQuat(rxDeg, ryDeg, rzDeg float64) [4]float64 {
	const d2r = math.Pi / 180.0
	hx, hy, hz := rxDeg*d2r*0.5, ryDeg*d2r*0.5, rzDeg*d2r*0.5
	sx, cx := math.Sin(hx), math.Cos(hx)
	sy, cy := math.Sin(hy), math.Cos(hy)
	sz, cz := math.Sin(hz), math.Cos(hz)
	return QuatNormalize([4]float64{
		sx*cy*cz - cx*sy*sz,
		cx*sy*cz + sx*cy*sz,
		cx*cy*sz - sx*sy*cz,
		cx*cy*cz + sx*sy*sz,
	})
}

// QuatToEulerDeg converts a unit glTF quaternion [x, y, z, w] to XYZ Euler angles in degrees.
func QuatToEulerDeg(q [4]float64) [3]float64 {
	q = QuatNormalize(q)
	x, y, z, w := q[0], q[1], q[2], q[3]
	const r2d = 180.0 / math.Pi

	sinrCosp := 2 * (w*x + y*z)
	cosrCosp := 1 - 2*(x*x+y*y)
	rx := math.Atan2(sinrCosp, cosrCosp)

	sinp := 2 * (w*y - z*x)
	if sinp > 1 {
		sinp = 1
	} else if sinp < -1 {
		sinp = -1
	}
	ry := math.Asin(sinp)

	sinyCosp := 2 * (w*z + x*y)
	cosyCosp := 1 - 2*(y*y+z*z)
	rz := math.Atan2(sinyCosp, cosyCosp)

	return [3]float64{rx * r2d, ry * r2d, rz * r2d}
}

func QuatNormalize(q [4]float64) [4]float64 {
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if n < 1e-12 || math.IsNaN(n) {
		return [4]float64{0, 0, 0, 1}
	}
	return [4]float64{q[0] / n, q[1] / n, q[2] / n, q[3] / n}
}

func QuatIsIdentity(q [4]float64) bool {
	return math.Abs(q[0]) < 1e-7 && math.Abs(q[1]) < 1e-7 && math.Abs(q[2]) < 1e-7 && math.Abs(math.Abs(q[3])-1) < 1e-7
}

func Vec3IsZero(v [3]float64) bool {
	return math.Abs(v[0]) < 1e-7 && math.Abs(v[1]) < 1e-7 && math.Abs(v[2]) < 1e-7
}

func Mat4Identity() [16]float64 {
	return [16]float64{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}
}

func Mat4FromTRS(t [3]float64, r [4]float64, s [3]float64) [16]float64 {
	q := QuatNormalize(r)
	x, y, z, w := q[0], q[1], q[2], q[3]
	xx, yy, zz := x*x, y*y, z*z
	xy, xz, yz := x*y, x*z, y*z
	wx, wy, wz := w*x, w*y, w*z

	return [16]float64{
		(1 - 2*(yy+zz)) * s[0], (2 * (xy + wz)) * s[0], (2 * (xz - wy)) * s[0], 0,
		(2 * (xy - wz)) * s[1], (1 - 2*(xx+zz)) * s[1], (2 * (yz + wx)) * s[1], 0,
		(2 * (xz + wy)) * s[2], (2 * (yz - wx)) * s[2], (1 - 2*(xx+yy)) * s[2], 0,
		t[0], t[1], t[2], 1,
	}
}

func Mat4Mul(a, b [16]float64) [16]float64 {
	var out [16]float64
	for col := range 4 {
		for row := range 4 {
			var sum float64
			for k := range 4 {
				sum += a[k*4+row] * b[col*4+k]
			}
			out[col*4+row] = sum
		}
	}
	return out
}

func Mat4TransformPoint(m [16]float64, p [3]float64) [3]float64 {
	return [3]float64{
		m[0]*p[0] + m[4]*p[1] + m[8]*p[2] + m[12],
		m[1]*p[0] + m[5]*p[1] + m[9]*p[2] + m[13],
		m[2]*p[0] + m[6]*p[1] + m[10]*p[2] + m[14],
	}
}

func Mat4TransformDir(m [16]float64, d [3]float64) [3]float64 {
	v := [3]float64{
		m[0]*d[0] + m[4]*d[1] + m[8]*d[2],
		m[1]*d[0] + m[5]*d[1] + m[9]*d[2],
		m[2]*d[0] + m[6]*d[1] + m[10]*d[2],
	}
	n := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if n < 1e-12 {
		return d
	}
	return [3]float64{v[0] / n, v[1] / n, v[2] / n}
}

func Mat4DecomposeTRS(m [16]float64) (t [3]float64, r [4]float64, s [3]float64) {
	t = [3]float64{m[12], m[13], m[14]}
	sx := math.Sqrt(m[0]*m[0] + m[1]*m[1] + m[2]*m[2])
	sy := math.Sqrt(m[4]*m[4] + m[5]*m[5] + m[6]*m[6])
	sz := math.Sqrt(m[8]*m[8] + m[9]*m[9] + m[10]*m[10])

	// Check determinant sign for reflection.
	det := m[0]*(m[5]*m[10]-m[6]*m[9]) - m[4]*(m[1]*m[10]-m[2]*m[9]) + m[8]*(m[1]*m[6]-m[2]*m[5])
	if det < 0 {
		sx = -sx
	}
	s = [3]float64{sx, sy, sz}
	r = Mat4ToQuat(m)
	return t, r, s
}

func Mat4ToQuat(m [16]float64) [4]float64 {
	sx := math.Sqrt(m[0]*m[0] + m[1]*m[1] + m[2]*m[2])
	sy := math.Sqrt(m[4]*m[4] + m[5]*m[5] + m[6]*m[6])
	sz := math.Sqrt(m[8]*m[8] + m[9]*m[9] + m[10]*m[10])
	if sx < 1e-12 || sy < 1e-12 || sz < 1e-12 {
		return [4]float64{0, 0, 0, 1}
	}
	det := m[0]*(m[5]*m[10]-m[6]*m[9]) - m[4]*(m[1]*m[10]-m[2]*m[9]) + m[8]*(m[1]*m[6]-m[2]*m[5])
	if det < 0 {
		sx = -sx
	}
	r00, r10, r20 := m[0]/sx, m[1]/sx, m[2]/sx
	r01, r11, r21 := m[4]/sy, m[5]/sy, m[6]/sy
	r02, r12, r22 := m[8]/sz, m[9]/sz, m[10]/sz

	trace := r00 + r11 + r22
	var q [4]float64
	switch {
	case trace > 0:
		s := math.Sqrt(trace+1.0) * 2
		q[3] = 0.25 * s
		q[0] = (r21 - r12) / s
		q[1] = (r02 - r20) / s
		q[2] = (r10 - r01) / s
	case r00 > r11 && r00 > r22:
		s := math.Sqrt(1.0+r00-r11-r22) * 2
		q[3] = (r21 - r12) / s
		q[0] = 0.25 * s
		q[1] = (r01 + r10) / s
		q[2] = (r02 + r20) / s
	case r11 > r22:
		s := math.Sqrt(1.0+r11-r00-r22) * 2
		q[3] = (r02 - r20) / s
		q[0] = (r01 + r10) / s
		q[1] = 0.25 * s
		q[2] = (r12 + r21) / s
	default:
		s := math.Sqrt(1.0+r22-r00-r11) * 2
		q[3] = (r10 - r01) / s
		q[0] = (r02 + r20) / s
		q[1] = (r12 + r21) / s
		q[2] = 0.25 * s
	}
	return QuatNormalize(q)
}

func Mat4Inverse(m [16]float64) ([16]float64, bool) {
	var inv [16]float64
	inv[0] = m[5]*m[10]*m[15] - m[5]*m[11]*m[14] - m[9]*m[6]*m[15] + m[9]*m[7]*m[14] + m[13]*m[6]*m[11] - m[13]*m[7]*m[10]
	inv[4] = -m[4]*m[10]*m[15] + m[4]*m[11]*m[14] + m[8]*m[6]*m[15] - m[8]*m[7]*m[14] - m[12]*m[6]*m[11] + m[12]*m[7]*m[10]
	inv[8] = m[4]*m[9]*m[15] - m[4]*m[11]*m[13] - m[8]*m[5]*m[15] + m[8]*m[7]*m[13] + m[12]*m[5]*m[11] - m[12]*m[7]*m[9]
	inv[12] = -m[4]*m[9]*m[14] + m[4]*m[10]*m[13] + m[8]*m[5]*m[14] - m[8]*m[6]*m[13] - m[12]*m[5]*m[10] + m[12]*m[6]*m[9]

	inv[1] = -m[1]*m[10]*m[15] + m[1]*m[11]*m[14] + m[9]*m[2]*m[15] - m[9]*m[3]*m[14] - m[13]*m[2]*m[11] + m[13]*m[3]*m[10]
	inv[5] = m[0]*m[10]*m[15] - m[0]*m[11]*m[14] - m[8]*m[2]*m[15] + m[8]*m[3]*m[14] + m[12]*m[2]*m[11] - m[12]*m[3]*m[10]
	inv[9] = -m[0]*m[9]*m[15] + m[0]*m[11]*m[13] + m[8]*m[1]*m[15] - m[8]*m[3]*m[13] - m[12]*m[1]*m[11] + m[12]*m[3]*m[9]
	inv[13] = m[0]*m[9]*m[14] - m[0]*m[10]*m[13] - m[8]*m[1]*m[14] + m[8]*m[2]*m[13] + m[12]*m[1]*m[10] - m[12]*m[2]*m[9]

	inv[2] = m[1]*m[6]*m[15] - m[1]*m[7]*m[14] - m[5]*m[2]*m[15] + m[5]*m[3]*m[14] + m[13]*m[2]*m[7] - m[13]*m[3]*m[6]
	inv[6] = -m[0]*m[6]*m[15] + m[0]*m[7]*m[14] + m[4]*m[2]*m[15] - m[4]*m[3]*m[14] - m[12]*m[2]*m[7] + m[12]*m[3]*m[6]
	inv[10] = m[0]*m[5]*m[15] - m[0]*m[7]*m[13] - m[4]*m[1]*m[15] + m[4]*m[3]*m[13] + m[12]*m[1]*m[7] - m[12]*m[3]*m[5]
	inv[14] = -m[0]*m[5]*m[14] + m[0]*m[6]*m[13] + m[4]*m[1]*m[14] - m[4]*m[2]*m[13] - m[12]*m[1]*m[6] + m[12]*m[2]*m[5]

	inv[3] = -m[1]*m[6]*m[11] + m[1]*m[7]*m[10] + m[5]*m[2]*m[11] - m[5]*m[3]*m[10] - m[9]*m[2]*m[7] + m[9]*m[3]*m[6]
	inv[7] = m[0]*m[6]*m[11] - m[0]*m[7]*m[10] - m[4]*m[2]*m[11] + m[4]*m[3]*m[10] + m[8]*m[2]*m[7] - m[8]*m[3]*m[6]
	inv[11] = -m[0]*m[5]*m[11] + m[0]*m[7]*m[9] + m[4]*m[1]*m[11] - m[4]*m[3]*m[9] - m[8]*m[1]*m[7] + m[8]*m[3]*m[5]
	inv[15] = m[0]*m[5]*m[10] - m[0]*m[6]*m[9] - m[4]*m[1]*m[10] + m[4]*m[2]*m[9] + m[8]*m[1]*m[6] - m[8]*m[2]*m[5]

	det := m[0]*inv[0] + m[1]*inv[4] + m[2]*inv[8] + m[3]*inv[12]
	if math.Abs(det) < 1e-12 || math.IsNaN(det) {
		return [16]float64{}, false
	}
	invDet := 1.0 / det
	for i := range 16 {
		inv[i] *= invDet
	}
	return inv, true
}

func cleanZero(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

func RoundVec3(v [3]float64) [3]float64 {
	return [3]float64{cleanZero(v[0]), cleanZero(v[1]), cleanZero(v[2])}
}

func RoundQuat(q [4]float64) [4]float64 {
	return [4]float64{cleanZero(q[0]), cleanZero(q[1]), cleanZero(q[2]), cleanZero(q[3])}
}
