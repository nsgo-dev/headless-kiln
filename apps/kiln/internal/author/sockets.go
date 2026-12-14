package author

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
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

// ListSockets inspects a binary glTF (GLB) and returns all empty/socket nodes
// with their parent bone/node, local TRS, and world-space position/forward/up vectors.
func ListSockets(glb []byte) ([]SocketEntry, error) {
	g, err := decodeGLBSocketDoc(glb)
	if err != nil {
		return nil, err
	}
	return g.listSockets(), nil
}

// BuildSocketManifest constructs an engine-ready SocketManifest from a GLB.
func BuildSocketManifest(glb []byte, source, assetKind string) (SocketManifest, error) {
	sockets, err := ListSockets(glb)
	if err != nil {
		return SocketManifest{}, err
	}
	if sockets == nil {
		sockets = []SocketEntry{}
	}
	return SocketManifest{
		Version:    1,
		Source:     source,
		AssetKind:  assetKind,
		Coordinate: "gltf-yup-rh",
		Sockets:    sockets,
	}, nil
}

// ValidateSockets validates all empty/socket nodes in a GLB.
func ValidateSockets(glb []byte) (SocketValidationReport, error) {
	g, err := decodeGLBSocketDoc(glb)
	if err != nil {
		return SocketValidationReport{}, err
	}
	rep := SocketValidationReport{Passed: true}
	sockets := g.listSockets()
	rep.Sockets = len(sockets)

	reachable := g.reachableNodes()
	seenNames := map[string]int{}

	for _, s := range sockets {
		if s.Name == "" {
			rep.addIssue("warning", fmt.Sprintf("#%d", s.NodeIndex), "socket-unnamed", "empty node has no name")
		} else {
			seenNames[s.Name]++
			if seenNames[s.Name] == 2 {
				rep.addIssue("error", s.Name, "socket-duplicate-name", fmt.Sprintf("multiple socket nodes share the name %q", s.Name))
			}
		}
		if !reachable[s.NodeIndex] {
			rep.addIssue("error", s.Name, "socket-unreachable", fmt.Sprintf("socket %q (node %d) is not attached to the active scene hierarchy", s.Name, s.NodeIndex))
		}
		// Check scale is unit [1,1,1] within tolerance.
		if math.Abs(s.LocalScale[0]-1) > 1e-3 || math.Abs(s.LocalScale[1]-1) > 1e-3 || math.Abs(s.LocalScale[2]-1) > 1e-3 {
			rep.addIssue("warning", s.Name, "socket-non-unit-scale", fmt.Sprintf("socket %q has non-unit local scale [%g, %g, %g]; game engines expect [1, 1, 1]", s.Name, s.LocalScale[0], s.LocalScale[1], s.LocalScale[2]))
		}
		// Check raw node quaternion length if explicitly specified.
		n := g.nodes[s.NodeIndex]
		if n.Rotation != nil {
			q := *n.Rotation
			qLen := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
			if math.IsNaN(qLen) || math.Abs(qLen-1) > 1e-3 {
				rep.addIssue("error", s.Name, "socket-non-unit-rotation", fmt.Sprintf("socket %q has non-normalized rotation quaternion (length %g)", s.Name, qLen))
			}
		}
		// Check finite values.
		for _, v := range s.WorldPosition {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				rep.addIssue("error", s.Name, "socket-non-finite", fmt.Sprintf("socket %q has non-finite world position", s.Name))
				break
			}
		}
	}
	return rep, nil
}

func (r *SocketValidationReport) addIssue(severity, socket, code, msg string) {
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

// UpsertSockets inserts or updates one or more named socket empty nodes in a GLB,
// preserving all meshes, skins, animations, materials, textures, and BIN data.
func UpsertSockets(glb []byte, specs []SocketSpec) ([]byte, SocketEditReport, error) {
	g, err := decodeGLBSocketDoc(glb)
	if err != nil {
		return nil, SocketEditReport{}, err
	}
	var rep SocketEditReport
	for _, spec := range specs {
		updated, err := g.upsertSocket(spec)
		if err != nil {
			return nil, rep, err
		}
		if updated {
			rep.Updated = append(rep.Updated, spec.Name)
		} else {
			rep.Added = append(rep.Added, spec.Name)
		}
	}
	out, err := g.encode()
	if err != nil {
		return nil, rep, err
	}
	return out, rep, nil
}

// RemoveSockets removes one or more named socket empty nodes from a GLB and
// remaps all glTF node references cleanly.
func RemoveSockets(glb []byte, names []string) ([]byte, SocketEditReport, error) {
	g, err := decodeGLBSocketDoc(glb)
	if err != nil {
		return nil, SocketEditReport{}, err
	}
	var rep SocketEditReport
	removeSet := map[int]bool{}
	for _, rawName := range names {
		name := strings.TrimSpace(rawName)
		if name == "" {
			return nil, rep, errors.New("remove socket: empty socket name")
		}
		idx := g.findNodeByName(name)
		if idx < 0 {
			return nil, rep, fmt.Errorf("remove socket %q: not found", name)
		}
		if !g.isEditableSocketNode(idx) {
			return nil, rep, fmt.Errorf("remove socket %q: node %d is a mesh, camera, skin or skeleton joint, not a socket empty", name, idx)
		}
		if !removeSet[idx] {
			removeSet[idx] = true
			rep.Removed = append(rep.Removed, g.nodes[idx].Name)
		}
	}
	if err := g.removeNodes(removeSet); err != nil {
		return nil, rep, err
	}
	out, err := g.encode()
	if err != nil {
		return nil, rep, err
	}
	return out, rep, nil
}

// AutoPlaceSockets automatically generates standard game-engine hardpoints for the
// given asset preset using rig bone detection (when rigged) and mesh world bounds.
func AutoPlaceSockets(glb []byte, preset AutoSocketPreset) ([]byte, SocketEditReport, error) {
	g, err := decodeGLBSocketDoc(glb)
	if err != nil {
		return nil, SocketEditReport{}, err
	}
	specs, err := g.autoSpecs(preset)
	if err != nil {
		return nil, SocketEditReport{}, err
	}
	rep := SocketEditReport{Preset: string(preset)}
	for _, spec := range specs {
		updated, err := g.upsertSocket(spec)
		if err != nil {
			return nil, rep, err
		}
		if updated {
			rep.Updated = append(rep.Updated, spec.Name)
		} else {
			rep.Added = append(rep.Added, spec.Name)
		}
	}
	out, err := g.encode()
	if err != nil {
		return nil, rep, err
	}
	return out, rep, nil
}

// --- Internal GLB representation ---

type glbNodeView struct {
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

type glbSocketDoc struct {
	doc        map[string]json.RawMessage
	bin        []byte
	rawNodes   []json.RawMessage
	nodes      []glbNodeView
	scenes     []map[string]json.RawMessage
	sceneIdx   int
	sceneNodes []int
	parents    []int
	skinJoints map[int]bool
}

func decodeGLBSocketDoc(glb []byte) (*glbSocketDoc, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("not a binary glTF (.glb) with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("truncated GLB JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, errors.New("malformed GLB BIN chunk")
		}
		bin = append([]byte(nil), rest[8:8+bLen]...)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, fmt.Errorf("parse GLB JSON: %w", err)
	}
	g := &glbSocketDoc{
		doc:        doc,
		bin:        bin,
		skinJoints: map[int]bool{},
	}
	if raw, ok := doc["nodes"]; ok {
		if err := json.Unmarshal(raw, &g.rawNodes); err != nil {
			return nil, fmt.Errorf("parse GLB nodes: %w", err)
		}
	}
	g.nodes = make([]glbNodeView, len(g.rawNodes))
	for i, raw := range g.rawNodes {
		if err := json.Unmarshal(raw, &g.nodes[i]); err != nil {
			return nil, fmt.Errorf("parse GLB node %d: %w", i, err)
		}
	}
	if raw, ok := doc["scenes"]; ok {
		if err := json.Unmarshal(raw, &g.scenes); err != nil {
			return nil, fmt.Errorf("parse GLB scenes: %w", err)
		}
	}
	if raw, ok := doc["scene"]; ok {
		if err := json.Unmarshal(raw, &g.sceneIdx); err != nil {
			return nil, fmt.Errorf("parse GLB scene index: %w", err)
		}
	}
	if len(g.scenes) == 0 {
		roots := g.inferRootNodes()
		rb, _ := json.Marshal(roots)
		g.scenes = []map[string]json.RawMessage{{"nodes": rb}}
		g.sceneIdx = 0
	}
	if g.sceneIdx < 0 || g.sceneIdx >= len(g.scenes) {
		return nil, fmt.Errorf("default scene %d is out of range", g.sceneIdx)
	}
	if raw, ok := g.scenes[g.sceneIdx]["nodes"]; ok {
		if err := json.Unmarshal(raw, &g.sceneNodes); err != nil {
			return nil, fmt.Errorf("parse GLB scene nodes: %w", err)
		}
	}
	// Collect skin joints so skeleton bones are distinguished from attachment sockets.
	if raw, ok := doc["skins"]; ok {
		var skins []struct {
			Joints   []int `json:"joints"`
			Skeleton *int  `json:"skeleton"`
		}
		if err := json.Unmarshal(raw, &skins); err == nil {
			for _, sk := range skins {
				for _, j := range sk.Joints {
					g.skinJoints[j] = true
				}
				if sk.Skeleton != nil {
					g.skinJoints[*sk.Skeleton] = true
				}
			}
		}
	}
	g.rebuildParents()
	return g, nil
}

func (g *glbSocketDoc) inferRootNodes() []int {
	hasParent := make([]bool, len(g.nodes))
	for i, n := range g.nodes {
		for _, c := range n.Children {
			if c >= 0 && c < len(g.nodes) && c != i {
				hasParent[c] = true
			}
		}
	}
	var roots []int
	for i := range g.nodes {
		if !hasParent[i] {
			roots = append(roots, i)
		}
	}
	return roots
}

func (g *glbSocketDoc) rebuildParents() {
	g.parents = make([]int, len(g.nodes))
	for i := range g.parents {
		g.parents[i] = -1
	}
	for i, n := range g.nodes {
		for _, c := range n.Children {
			if c >= 0 && c < len(g.nodes) && g.parents[c] < 0 && c != i {
				g.parents[c] = i
			}
		}
	}
}

func (g *glbSocketDoc) reachableNodes() map[int]bool {
	seen := map[int]bool{}
	var walk func(int)
	walk = func(idx int) {
		if idx < 0 || idx >= len(g.nodes) || seen[idx] {
			return
		}
		seen[idx] = true
		for _, c := range g.nodes[idx].Children {
			walk(c)
		}
	}
	for _, r := range g.sceneNodes {
		walk(r)
	}
	return seen
}

func isSocketPrefix(name string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(name)), "socket_")
}

func (g *glbSocketDoc) isSocketNode(idx int) bool {
	if idx < 0 || idx >= len(g.nodes) {
		return false
	}
	n := g.nodes[idx]
	if n.Mesh != nil || n.Camera != nil || n.Skin != nil {
		return false
	}
	if g.skinJoints[idx] {
		return false
	}
	return isSocketPrefix(n.Name) || len(n.Children) == 0
}

func (g *glbSocketDoc) isEditableSocketNode(idx int) bool {
	if idx < 0 || idx >= len(g.nodes) {
		return false
	}
	n := g.nodes[idx]
	return n.Mesh == nil && n.Camera == nil && n.Skin == nil && !g.skinJoints[idx]
}

func (g *glbSocketDoc) localMatrix(idx int) [16]float64 {
	n := g.nodes[idx]
	if n.Matrix != nil {
		return *n.Matrix
	}
	t := [3]float64{0, 0, 0}
	r := [4]float64{0, 0, 0, 1}
	s := [3]float64{1, 1, 1}
	if n.Translation != nil {
		t = *n.Translation
	}
	if n.Rotation != nil {
		r = *n.Rotation
	}
	if n.Scale != nil {
		s = *n.Scale
	}
	return mat4FromTRS(t, r, s)
}

func (g *glbSocketDoc) localTRS(idx int) (t [3]float64, r [4]float64, s [3]float64) {
	n := g.nodes[idx]
	if n.Matrix != nil {
		return mat4DecomposeTRS(*n.Matrix)
	}
	r = [4]float64{0, 0, 0, 1}
	s = [3]float64{1, 1, 1}
	if n.Translation != nil {
		t = *n.Translation
	}
	if n.Rotation != nil {
		r = *n.Rotation
	}
	if n.Scale != nil {
		s = *n.Scale
	}
	return t, r, s
}

func (g *glbSocketDoc) worldMatrix(idx int) [16]float64 {
	m := g.localMatrix(idx)
	for p, steps := g.parents[idx], 0; p >= 0 && steps < len(g.nodes); p, steps = g.parents[p], steps+1 {
		m = mat4Mul(g.localMatrix(p), m)
	}
	return m
}

func (g *glbSocketDoc) listSockets() []SocketEntry {
	var out []SocketEntry
	for i, n := range g.nodes {
		if !g.isSocketNode(i) {
			continue
		}
		lt, lr, ls := g.localTRS(i)
		lrNorm := quatNormalize(lr)
		euler := QuatToEulerDeg(lrNorm)
		wm := g.worldMatrix(i)
		wp := mat4TransformPoint(wm, [3]float64{0, 0, 0})
		wf := mat4TransformDir(wm, [3]float64{0, 0, 1})
		wu := mat4TransformDir(wm, [3]float64{0, 1, 0})
		wr := mat4ToQuat(wm)

		parentIdx := g.parents[i]
		parentName := ""
		parentIsBone := false
		if parentIdx >= 0 && parentIdx < len(g.nodes) {
			parentName = g.nodes[parentIdx].Name
			parentIsBone = g.skinJoints[parentIdx]
		}
		out = append(out, SocketEntry{
			Name:          n.Name,
			NodeIndex:     i,
			Parent:        parentName,
			ParentIndex:   parentIdx,
			ParentIsBone:  parentIsBone,
			LocalPosition: roundVec3(lt),
			LocalRotation: roundQuat(lrNorm),
			LocalEulerDeg: roundVec3(euler),
			LocalScale:    roundVec3(ls),
			WorldPosition: roundVec3(wp),
			WorldRotation: roundQuat(wr),
			WorldForward:  roundVec3(wf),
			WorldUp:       roundVec3(wu),
		})
	}
	return out
}

func (g *glbSocketDoc) findNodeByName(name string) int {
	for i, n := range g.nodes {
		if n.Name == name {
			return i
		}
	}
	// Case-insensitive fallback if unique.
	lower := strings.ToLower(name)
	found := -1
	for i, n := range g.nodes {
		if strings.ToLower(n.Name) == lower {
			if found >= 0 {
				return -1
			}
			found = i
		}
	}
	return found
}

func (g *glbSocketDoc) isDescendant(ancestor, node int) bool {
	for p, steps := node, 0; p >= 0 && steps < len(g.nodes); p, steps = g.parents[p], steps+1 {
		if p == ancestor {
			return true
		}
	}
	return false
}

func (g *glbSocketDoc) upsertSocket(spec SocketSpec) (updated bool, err error) {
	name := strings.TrimSpace(spec.Name)
	if name == "" {
		return false, errors.New("socket name is empty")
	}

	parentIdx := -1
	if spec.Parent != "" {
		parentIdx = g.findNodeByName(spec.Parent)
		if parentIdx < 0 {
			return false, fmt.Errorf("socket %q: parent node %q not found", name, spec.Parent)
		}
	}

	var rot [4]float64
	if spec.HasQuat {
		rot = quatNormalize(spec.LocalRotation)
	} else if spec.HasRotation {
		rot = EulerDegToQuat(spec.LocalEulerDeg[0], spec.LocalEulerDeg[1], spec.LocalEulerDeg[2])
	} else {
		rot = [4]float64{0, 0, 0, 1}
	}

	existingIdx := g.findNodeByName(name)
	if existingIdx >= 0 {
		if !g.isEditableSocketNode(existingIdx) {
			return false, fmt.Errorf("socket %q: node %d is a mesh, camera, skin or skeleton joint and cannot be overwritten", name, existingIdx)
		}
		if parentIdx == existingIdx || (parentIdx >= 0 && g.isDescendant(existingIdx, parentIdx)) {
			return false, fmt.Errorf("socket %q: cannot parent to itself or a descendant %q", name, spec.Parent)
		}
		if err := g.updateNodeTransform(existingIdx, name, spec.LocalPosition, rot); err != nil {
			return false, err
		}
		oldParent := g.parents[existingIdx]
		if oldParent != parentIdx {
			if err := g.detachChild(existingIdx, oldParent); err != nil {
				return false, err
			}
			if err := g.attachChild(existingIdx, parentIdx); err != nil {
				return false, err
			}
			g.rebuildParents()
		}
		return true, nil
	}

	// Create new empty node.
	nodeObj := map[string]any{"name": name}
	if !vec3IsZero(spec.LocalPosition) {
		nodeObj["translation"] = roundVec3(spec.LocalPosition)
	}
	if !quatIsIdentity(rot) {
		nodeObj["rotation"] = roundQuat(rot)
	}
	raw, err := json.Marshal(nodeObj)
	if err != nil {
		return false, err
	}
	newIdx := len(g.rawNodes)
	g.rawNodes = append(g.rawNodes, raw)
	var view glbNodeView
	_ = json.Unmarshal(raw, &view)
	g.nodes = append(g.nodes, view)
	g.parents = append(g.parents, -1)

	if err := g.attachChild(newIdx, parentIdx); err != nil {
		return false, err
	}
	g.rebuildParents()
	return false, nil
}

func (g *glbSocketDoc) updateNodeTransform(idx int, name string, pos [3]float64, rot [4]float64) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(g.rawNodes[idx], &m); err != nil {
		return err
	}
	delete(m, "matrix")
	delete(m, "scale")
	nb, _ := json.Marshal(name)
	m["name"] = nb
	if vec3IsZero(pos) {
		delete(m, "translation")
	} else {
		tb, _ := json.Marshal(roundVec3(pos))
		m["translation"] = tb
	}
	if quatIsIdentity(rot) {
		delete(m, "rotation")
	} else {
		rb, _ := json.Marshal(roundQuat(rot))
		m["rotation"] = rb
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	g.rawNodes[idx] = raw
	var view glbNodeView
	_ = json.Unmarshal(raw, &view)
	g.nodes[idx] = view
	return nil
}

func (g *glbSocketDoc) detachChild(childIdx, oldParent int) error {
	if oldParent < 0 {
		g.sceneNodes = slices.DeleteFunc(g.sceneNodes, func(id int) bool { return id == childIdx })
		return nil
	}
	var pm map[string]json.RawMessage
	if err := json.Unmarshal(g.rawNodes[oldParent], &pm); err != nil {
		return err
	}
	children := slices.DeleteFunc(slices.Clone(g.nodes[oldParent].Children), func(id int) bool { return id == childIdx })
	if len(children) == 0 {
		delete(pm, "children")
	} else {
		cb, _ := json.Marshal(children)
		pm["children"] = cb
	}
	raw, err := json.Marshal(pm)
	if err != nil {
		return err
	}
	g.rawNodes[oldParent] = raw
	g.nodes[oldParent].Children = children
	return nil
}

func (g *glbSocketDoc) attachChild(childIdx, parentIdx int) error {
	if parentIdx < 0 {
		if !slices.Contains(g.sceneNodes, childIdx) {
			g.sceneNodes = append(g.sceneNodes, childIdx)
		}
		return nil
	}
	var pm map[string]json.RawMessage
	if err := json.Unmarshal(g.rawNodes[parentIdx], &pm); err != nil {
		return err
	}
	children := slices.Clone(g.nodes[parentIdx].Children)
	if !slices.Contains(children, childIdx) {
		children = append(children, childIdx)
	}
	cb, _ := json.Marshal(children)
	pm["children"] = cb
	raw, err := json.Marshal(pm)
	if err != nil {
		return err
	}
	g.rawNodes[parentIdx] = raw
	g.nodes[parentIdx].Children = children
	return nil
}

func (g *glbSocketDoc) removeNodes(removeSet map[int]bool) error {
	if len(removeSet) == 0 {
		return nil
	}
	// Promote any kept children of removed nodes to their nearest kept ancestor (or scene root).
	for idx := range removeSet {
		if len(g.nodes[idx].Children) == 0 {
			continue
		}
		anc := g.parents[idx]
		for anc >= 0 && removeSet[anc] {
			anc = g.parents[anc]
		}
		for _, c := range g.nodes[idx].Children {
			if removeSet[c] {
				continue
			}
			if err := g.attachChild(c, anc); err != nil {
				return err
			}
		}
	}

	oldToNew := make([]int, len(g.rawNodes))
	var newRaw []json.RawMessage
	var newViews []glbNodeView
	for i := range g.rawNodes {
		if removeSet[i] {
			oldToNew[i] = -1
			continue
		}
		oldToNew[i] = len(newRaw)
		newRaw = append(newRaw, g.rawNodes[i])
		newViews = append(newViews, g.nodes[i])
	}

	// Remap node.children in kept nodes.
	for i := range newRaw {
		if len(newViews[i].Children) == 0 {
			continue
		}
		var kept []int
		for _, c := range newViews[i].Children {
			if c >= 0 && c < len(oldToNew) && oldToNew[c] >= 0 && !slices.Contains(kept, oldToNew[c]) {
				kept = append(kept, oldToNew[c])
			}
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal(newRaw[i], &m); err != nil {
			return err
		}
		if len(kept) == 0 {
			delete(m, "children")
		} else {
			cb, _ := json.Marshal(kept)
			m["children"] = cb
		}
		raw, err := json.Marshal(m)
		if err != nil {
			return err
		}
		newRaw[i] = raw
		newViews[i].Children = kept
	}

	// Remap all scenes[*].nodes.
	for si := range g.scenes {
		var sNodes []int
		if si == g.sceneIdx {
			sNodes = g.sceneNodes
		} else if raw, ok := g.scenes[si]["nodes"]; ok {
			_ = json.Unmarshal(raw, &sNodes)
		}
		var remapped []int
		for _, n := range sNodes {
			if n >= 0 && n < len(oldToNew) && oldToNew[n] >= 0 && !slices.Contains(remapped, oldToNew[n]) {
				remapped = append(remapped, oldToNew[n])
			}
		}
		if si == g.sceneIdx {
			g.sceneNodes = remapped
		}
		sb, _ := json.Marshal(remapped)
		g.scenes[si]["nodes"] = sb
	}

	// Remap skins[*].joints and skins[*].skeleton.
	if raw, ok := g.doc["skins"]; ok {
		var skins []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &skins); err == nil {
			for si := range skins {
				if jRaw, ok := skins[si]["joints"]; ok {
					var joints []int
					if err := json.Unmarshal(jRaw, &joints); err == nil {
						for ji, j := range joints {
							if j >= 0 && j < len(oldToNew) && oldToNew[j] >= 0 {
								joints[ji] = oldToNew[j]
							}
						}
						jb, _ := json.Marshal(joints)
						skins[si]["joints"] = jb
					}
				}
				if sRaw, ok := skins[si]["skeleton"]; ok {
					var sk int
					if err := json.Unmarshal(sRaw, &sk); err == nil {
						if sk >= 0 && sk < len(oldToNew) && oldToNew[sk] >= 0 {
							sb, _ := json.Marshal(oldToNew[sk])
							skins[si]["skeleton"] = sb
						} else {
							delete(skins[si], "skeleton")
						}
					}
				}
			}
			sb, _ := json.Marshal(skins)
			g.doc["skins"] = sb
		}
	}

	// Remap animations[*].channels[*].target.node.
	if raw, ok := g.doc["animations"]; ok {
		var anims []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &anims); err == nil {
			for ai := range anims {
				cRaw, ok := anims[ai]["channels"]
				if !ok {
					continue
				}
				var channels []map[string]json.RawMessage
				if err := json.Unmarshal(cRaw, &channels); err != nil {
					continue
				}
				var kept []map[string]json.RawMessage
				for _, ch := range channels {
					tRaw, ok := ch["target"]
					if !ok {
						kept = append(kept, ch)
						continue
					}
					var target map[string]json.RawMessage
					if err := json.Unmarshal(tRaw, &target); err != nil {
						kept = append(kept, ch)
						continue
					}
					nRaw, hasNode := target["node"]
					if !hasNode {
						kept = append(kept, ch)
						continue
					}
					var ni int
					if err := json.Unmarshal(nRaw, &ni); err != nil {
						kept = append(kept, ch)
						continue
					}
					if ni >= 0 && ni < len(oldToNew) {
						if oldToNew[ni] < 0 {
							continue // drop channel targeting removed socket
						}
						nb, _ := json.Marshal(oldToNew[ni])
						target["node"] = nb
						tb, _ := json.Marshal(target)
						ch["target"] = tb
					}
					kept = append(kept, ch)
				}
				cb, _ := json.Marshal(kept)
				anims[ai]["channels"] = cb
			}
			ab, _ := json.Marshal(anims)
			g.doc["animations"] = ab
		}
	}

	// Rebuild skinJoints with new indices.
	newJoints := map[int]bool{}
	for old := range g.skinJoints {
		if old >= 0 && old < len(oldToNew) && oldToNew[old] >= 0 {
			newJoints[oldToNew[old]] = true
		}
	}
	g.skinJoints = newJoints
	g.rawNodes = newRaw
	g.nodes = newViews
	g.rebuildParents()
	return nil
}

func (g *glbSocketDoc) encode() ([]byte, error) {
	sn, err := json.Marshal(g.sceneNodes)
	if err != nil {
		return nil, err
	}
	g.scenes[g.sceneIdx]["nodes"] = sn

	nodesRaw, err := json.Marshal(g.rawNodes)
	if err != nil {
		return nil, err
	}
	scenesRaw, err := json.Marshal(g.scenes)
	if err != nil {
		return nil, err
	}
	sceneIdxRaw, err := json.Marshal(g.sceneIdx)
	if err != nil {
		return nil, err
	}
	g.doc["nodes"] = nodesRaw
	g.doc["scenes"] = scenesRaw
	g.doc["scene"] = sceneIdxRaw

	jb, err := json.Marshal(g.doc)
	if err != nil {
		return nil, err
	}
	return packGLBBytes(jb, g.bin), nil
}

func packGLBBytes(jsonChunk, binChunk []byte) []byte {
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

type aabb3 struct {
	min [3]float64
	max [3]float64
	ok  bool
}

func (b *aabb3) include(p [3]float64) {
	if !b.ok {
		b.min, b.max, b.ok = p, p, true
		return
	}
	for i := range 3 {
		if p[i] < b.min[i] {
			b.min[i] = p[i]
		}
		if p[i] > b.max[i] {
			b.max[i] = p[i]
		}
	}
}

func (b aabb3) center() [3]float64 {
	return [3]float64{
		0.5 * (b.min[0] + b.max[0]),
		0.5 * (b.min[1] + b.max[1]),
		0.5 * (b.min[2] + b.max[2]),
	}
}

func (b aabb3) size() [3]float64 {
	return [3]float64{
		b.max[0] - b.min[0],
		b.max[1] - b.min[1],
		b.max[2] - b.min[2],
	}
}

func (g *glbSocketDoc) worldBounds() aabb3 {
	var meshes []struct {
		Primitives []struct {
			Attributes map[string]int `json:"attributes"`
		} `json:"primitives"`
	}
	var accessors []struct {
		BufferView    *int      `json:"bufferView"`
		ByteOffset    int       `json:"byteOffset"`
		ComponentType int       `json:"componentType"`
		Count         int       `json:"count"`
		Type          string    `json:"type"`
		Min           []float64 `json:"min"`
		Max           []float64 `json:"max"`
	}
	var bufferViews []struct {
		Buffer     int `json:"buffer"`
		ByteOffset int `json:"byteOffset"`
		ByteLength int `json:"byteLength"`
		ByteStride int `json:"byteStride"`
	}
	if raw, ok := g.doc["meshes"]; ok {
		_ = json.Unmarshal(raw, &meshes)
	}
	if raw, ok := g.doc["accessors"]; ok {
		_ = json.Unmarshal(raw, &accessors)
	}
	if raw, ok := g.doc["bufferViews"]; ok {
		_ = json.Unmarshal(raw, &bufferViews)
	}

	var box aabb3
	for ni, n := range g.nodes {
		if n.Mesh == nil || *n.Mesh < 0 || *n.Mesh >= len(meshes) {
			continue
		}
		wm := g.worldMatrix(ni)
		// Skinned meshes in glTF ignore their mesh node transform at rest if skinning is active,
		// so if the node has a skin, use identity for bind-pose vertex bounds.
		if n.Skin != nil {
			wm = mat4Identity()
		}
		for _, prim := range meshes[*n.Mesh].Primitives {
			ai, ok := prim.Attributes["POSITION"]
			if !ok || ai < 0 || ai >= len(accessors) {
				continue
			}
			acc := accessors[ai]
			readFromBin := false
			if acc.BufferView != nil && *acc.BufferView >= 0 && *acc.BufferView < len(bufferViews) && acc.ComponentType == 5126 && acc.Type == "VEC3" && len(g.bin) > 0 {
				bv := bufferViews[*acc.BufferView]
				if bv.Buffer == 0 {
					stride := bv.ByteStride
					if stride < 12 {
						stride = 12
					}
					start := bv.ByteOffset + acc.ByteOffset
					if start >= 0 && acc.Count > 0 && start+(acc.Count-1)*stride+12 <= len(g.bin) {
						for vi := range acc.Count {
							off := start + vi*stride
							p := [3]float64{
								float64(math.Float32frombits(binary.LittleEndian.Uint32(g.bin[off : off+4]))),
								float64(math.Float32frombits(binary.LittleEndian.Uint32(g.bin[off+4 : off+8]))),
								float64(math.Float32frombits(binary.LittleEndian.Uint32(g.bin[off+8 : off+12]))),
							}
							box.include(mat4TransformPoint(wm, p))
						}
						readFromBin = true
					}
				}
			}
			if !readFromBin && len(acc.Min) == 3 && len(acc.Max) == 3 {
				for cx := range 2 {
					for cy := range 2 {
						for cz := range 2 {
							xs := [2]float64{acc.Min[0], acc.Max[0]}
							ys := [2]float64{acc.Min[1], acc.Max[1]}
							zs := [2]float64{acc.Min[2], acc.Max[2]}
							box.include(mat4TransformPoint(wm, [3]float64{xs[cx], ys[cy], zs[cz]}))
						}
					}
				}
			}
		}
	}
	if !box.ok {
		// Fallback to joint positions if there are no mesh primitives.
		for j := range g.skinJoints {
			if j >= 0 && j < len(g.nodes) {
				box.include(mat4TransformPoint(g.worldMatrix(j), [3]float64{0, 0, 0}))
			}
		}
	}
	if !box.ok {
		// Default 1m unit cube centered at origin standing on Y=0.
		box = aabb3{min: [3]float64{-0.5, 0, -0.5}, max: [3]float64{0.5, 1, 0.5}, ok: true}
	}
	return box
}

func (g *glbSocketDoc) autoSpecs(preset AutoSocketPreset) ([]SocketSpec, error) {
	bounds := g.worldBounds()
	switch preset {
	case SocketPresetCharacter:
		return g.autoCharacterSpecs(bounds), nil
	case SocketPresetWeapon:
		return g.autoWeaponSpecs(bounds), nil
	case SocketPresetVehicle:
		return g.autoVehicleSpecs(bounds), nil
	case SocketPresetProp:
		return g.autoPropSpecs(bounds), nil
	default:
		return nil, fmt.Errorf("unknown socket preset %q", preset)
	}
}

func (g *glbSocketDoc) autoCharacterSpecs(b aabb3) []SocketSpec {
	bones := g.detectHumanoidBones()
	c := b.center()
	sz := b.size()
	w, h, d := sz[0], sz[1], sz[2]
	if h < 1e-4 {
		h = 1.7
	}
	if w < 1e-4 {
		w = 0.5
	}
	if d < 1e-4 {
		d = 0.3
	}

	makeWorldAttached := func(name string, boneRoles []string, worldOffset [3]float64, worldRotDeg [3]float64, fallbackWorld [3]float64) SocketSpec {
		for _, role := range boneRoles {
			if bi, ok := bones[role]; ok {
				boneWorld := g.worldMatrix(bi)
				bonePos := mat4TransformPoint(boneWorld, [3]float64{0, 0, 0})
				targetWorldPos := [3]float64{
					bonePos[0] + worldOffset[0],
					bonePos[1] + worldOffset[1],
					bonePos[2] + worldOffset[2],
				}
				localPos := [3]float64{0, 0, 0}
				if inv, ok := mat4Inverse(boneWorld); ok {
					localPos = mat4TransformPoint(inv, targetWorldPos)
				}
				spec := SocketSpec{
					Name:          name,
					Parent:        g.nodes[bi].Name,
					LocalPosition: localPos,
				}
				if !vec3IsZero(worldRotDeg) {
					spec.LocalEulerDeg = worldRotDeg
					spec.HasRotation = true
				}
				return spec
			}
		}
		spec := SocketSpec{
			Name:          name,
			LocalPosition: fallbackWorld,
		}
		if !vec3IsZero(worldRotDeg) {
			spec.LocalEulerDeg = worldRotDeg
			spec.HasRotation = true
		}
		return spec
	}

	// Canonical frame: +Y up, facing +Z, character's left toward +X, right toward -X.
	return []SocketSpec{
		makeWorldAttached("socket_hand_r",
			[]string{"RightHand", "RightLowerArm"},
			[3]float64{0, 0, 0}, [3]float64{0, 0, 0},
			[3]float64{c[0] - 0.42*w, b.min[1] + 0.50*h, c[2]}),
		makeWorldAttached("socket_hand_l",
			[]string{"LeftHand", "LeftLowerArm"},
			[3]float64{0, 0, 0}, [3]float64{0, 0, 0},
			[3]float64{c[0] + 0.42*w, b.min[1] + 0.50*h, c[2]}),
		makeWorldAttached("socket_head",
			[]string{"Head"},
			[3]float64{0, 0, 0}, [3]float64{0, 0, 0},
			[3]float64{c[0], b.min[1] + 0.90*h, c[2]}),
		makeWorldAttached("socket_back",
			[]string{"UpperChest", "Chest", "Spine"},
			[3]float64{0, 0, -0.45 * d}, [3]float64{0, 180, 0},
			[3]float64{c[0], b.min[1] + 0.72*h, b.min[2]}),
		makeWorldAttached("socket_hip_l",
			[]string{"Hips", "LeftUpperLeg"},
			[3]float64{0.18 * w, 0, 0}, [3]float64{0, 90, 0},
			[3]float64{c[0] + 0.18*w, b.min[1] + 0.52*h, c[2]}),
		makeWorldAttached("socket_hip_r",
			[]string{"Hips", "RightUpperLeg"},
			[3]float64{-0.18 * w, 0, 0}, [3]float64{0, -90, 0},
			[3]float64{c[0] - 0.18*w, b.min[1] + 0.52*h, c[2]}),
		makeWorldAttached("socket_foot_l",
			[]string{"LeftFoot"},
			[3]float64{0, 0, 0}, [3]float64{0, 0, 0},
			[3]float64{c[0] + 0.12*w, b.min[1], c[2]}),
		makeWorldAttached("socket_foot_r",
			[]string{"RightFoot"},
			[3]float64{0, 0, 0}, [3]float64{0, 0, 0},
			[3]float64{c[0] - 0.12*w, b.min[1], c[2]}),
		makeWorldAttached("socket_vfx_chest",
			[]string{"UpperChest", "Chest", "Spine"},
			[3]float64{0, 0, 0.45 * d}, [3]float64{0, 0, 0},
			[3]float64{c[0], b.min[1] + 0.72*h, b.max[2]}),
	}
}

func (g *glbSocketDoc) autoWeaponSpecs(b aabb3) []SocketSpec {
	c := b.center()
	sz := b.size()
	w, h, d := sz[0], sz[1], sz[2]

	// Upright melee weapon (sword, axe, spear, staff) elongated along +Y.
	if h >= d && h >= w {
		return []SocketSpec{
			{Name: "socket_grip", LocalPosition: [3]float64{c[0], b.min[1] + 0.15*h, c[2]}},
			{Name: "socket_muzzle", LocalPosition: [3]float64{c[0], b.max[1], c[2]}, LocalEulerDeg: [3]float64{-90, 0, 0}, HasRotation: true},
			{Name: "socket_tip", LocalPosition: [3]float64{c[0], b.max[1], c[2]}, LocalEulerDeg: [3]float64{-90, 0, 0}, HasRotation: true},
			{Name: "socket_sight", LocalPosition: [3]float64{c[0], b.min[1] + 0.30*h, b.max[2]}},
			{Name: "socket_vfx_trail_start", LocalPosition: [3]float64{c[0], b.min[1] + 0.28*h, c[2]}},
			{Name: "socket_vfx_trail_end", LocalPosition: [3]float64{c[0], b.max[1], c[2]}},
		}
	}
	// Horizontal weapon elongated along +X.
	if w > d && w > h {
		return []SocketSpec{
			{Name: "socket_grip", LocalPosition: [3]float64{b.min[0] + 0.25*w, b.min[1] + 0.25*h, c[2]}},
			{Name: "socket_muzzle", LocalPosition: [3]float64{b.max[0], c[1] + 0.10*h, c[2]}, LocalEulerDeg: [3]float64{0, 90, 0}, HasRotation: true},
			{Name: "socket_tip", LocalPosition: [3]float64{b.max[0], c[1] + 0.10*h, c[2]}, LocalEulerDeg: [3]float64{0, 90, 0}, HasRotation: true},
			{Name: "socket_sight", LocalPosition: [3]float64{b.min[0] + 0.45*w, b.max[1], c[2]}, LocalEulerDeg: [3]float64{0, 90, 0}, HasRotation: true},
			{Name: "socket_vfx_trail_start", LocalPosition: [3]float64{b.min[0] + 0.30*w, c[1], c[2]}},
			{Name: "socket_vfx_trail_end", LocalPosition: [3]float64{b.max[0], c[1], c[2]}},
		}
	}
	// Default horizontal weapon facing +Z.
	return []SocketSpec{
		{Name: "socket_grip", LocalPosition: [3]float64{c[0], b.min[1] + 0.25*h, b.min[2] + 0.25*d}},
		{Name: "socket_muzzle", LocalPosition: [3]float64{c[0], c[1] + 0.10*h, b.max[2]}},
		{Name: "socket_tip", LocalPosition: [3]float64{c[0], c[1] + 0.10*h, b.max[2]}},
		{Name: "socket_sight", LocalPosition: [3]float64{c[0], b.max[1], b.min[2] + 0.45*d}},
		{Name: "socket_vfx_trail_start", LocalPosition: [3]float64{c[0], c[1], b.min[2] + 0.30*d}},
		{Name: "socket_vfx_trail_end", LocalPosition: [3]float64{c[0], c[1], b.max[2]}},
	}
}

func (g *glbSocketDoc) autoVehicleSpecs(b aabb3) []SocketSpec {
	c := b.center()
	sz := b.size()
	w, h, d := sz[0], sz[1], sz[2]
	// Vehicle facing +Z, +Y up, left +X, right -X.
	return []SocketSpec{
		{Name: "socket_driver", LocalPosition: [3]float64{c[0], b.min[1] + 0.55*h, b.min[2] + 0.52*d}},
		{Name: "socket_wheel_fl", LocalPosition: [3]float64{b.max[0], b.min[1] + 0.20*h, b.min[2] + 0.78*d}},
		{Name: "socket_wheel_fr", LocalPosition: [3]float64{b.min[0], b.min[1] + 0.20*h, b.min[2] + 0.78*d}},
		{Name: "socket_wheel_rl", LocalPosition: [3]float64{b.max[0], b.min[1] + 0.20*h, b.min[2] + 0.22*d}},
		{Name: "socket_wheel_rr", LocalPosition: [3]float64{b.min[0], b.min[1] + 0.20*h, b.min[2] + 0.22*d}},
		{Name: "socket_headlight_l", LocalPosition: [3]float64{c[0] + 0.35*w, b.min[1] + 0.42*h, b.max[2]}},
		{Name: "socket_headlight_r", LocalPosition: [3]float64{c[0] - 0.35*w, b.min[1] + 0.42*h, b.max[2]}},
		{Name: "socket_exhaust", LocalPosition: [3]float64{c[0] - 0.25*w, b.min[1] + 0.18*h, b.min[2]}, LocalEulerDeg: [3]float64{0, 180, 0}, HasRotation: true},
		{Name: "socket_roof_mount", LocalPosition: [3]float64{c[0], b.max[1], c[2]}},
	}
}

func (g *glbSocketDoc) autoPropSpecs(b aabb3) []SocketSpec {
	c := b.center()
	sz := b.size()
	margin := 0.05 * max(sz[0], sz[2])
	return []SocketSpec{
		{Name: "socket_base", LocalPosition: [3]float64{c[0], b.min[1], c[2]}},
		{Name: "socket_top", LocalPosition: [3]float64{c[0], b.max[1], c[2]}},
		{Name: "socket_vfx_anchor", LocalPosition: [3]float64{c[0], c[1], c[2]}},
		{Name: "socket_interact", LocalPosition: [3]float64{c[0], c[1], b.max[2] + margin}},
	}
}

// detectHumanoidBones maps canonical humanoid role names (e.g. "RightHand", "Head", "Hips")
// to node indices in the GLB, prioritizing skin joints.
func (g *glbSocketDoc) detectHumanoidBones() map[string]int {
	roles := map[string]int{}
	// First pass: skin joints only (most authoritative).
	for i, n := range g.nodes {
		if !g.skinJoints[i] || n.Name == "" {
			continue
		}
		if role := classifyHumanoidBone(n.Name); role != "" {
			if _, exists := roles[role]; !exists {
				roles[role] = i
			}
		}
	}
	return roles
}

func classifyHumanoidBone(name string) string {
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
	return quatNormalize([4]float64{
		sx*cy*cz - cx*sy*sz,
		cx*sy*cz + sx*cy*sz,
		cx*cy*sz - sx*sy*cz,
		cx*cy*cz + sx*sy*sz,
	})
}

// QuatToEulerDeg converts a unit glTF quaternion [x, y, z, w] to XYZ Euler angles in degrees.
func QuatToEulerDeg(q [4]float64) [3]float64 {
	q = quatNormalize(q)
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

func quatNormalize(q [4]float64) [4]float64 {
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if n < 1e-12 || math.IsNaN(n) {
		return [4]float64{0, 0, 0, 1}
	}
	return [4]float64{q[0] / n, q[1] / n, q[2] / n, q[3] / n}
}

func quatIsIdentity(q [4]float64) bool {
	return math.Abs(q[0]) < 1e-7 && math.Abs(q[1]) < 1e-7 && math.Abs(q[2]) < 1e-7 && math.Abs(math.Abs(q[3])-1) < 1e-7
}

func vec3IsZero(v [3]float64) bool {
	return math.Abs(v[0]) < 1e-7 && math.Abs(v[1]) < 1e-7 && math.Abs(v[2]) < 1e-7
}

func mat4Identity() [16]float64 {
	return [16]float64{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}
}

func mat4FromTRS(t [3]float64, r [4]float64, s [3]float64) [16]float64 {
	q := quatNormalize(r)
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

func mat4Mul(a, b [16]float64) [16]float64 {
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

func mat4TransformPoint(m [16]float64, p [3]float64) [3]float64 {
	return [3]float64{
		m[0]*p[0] + m[4]*p[1] + m[8]*p[2] + m[12],
		m[1]*p[0] + m[5]*p[1] + m[9]*p[2] + m[13],
		m[2]*p[0] + m[6]*p[1] + m[10]*p[2] + m[14],
	}
}

func mat4TransformDir(m [16]float64, d [3]float64) [3]float64 {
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

func mat4DecomposeTRS(m [16]float64) (t [3]float64, r [4]float64, s [3]float64) {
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
	r = mat4ToQuat(m)
	return t, r, s
}

func mat4ToQuat(m [16]float64) [4]float64 {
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
	return quatNormalize(q)
}

func mat4Inverse(m [16]float64) ([16]float64, bool) {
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

func roundVec3(v [3]float64) [3]float64 {
	return [3]float64{cleanZero(v[0]), cleanZero(v[1]), cleanZero(v[2])}
}

func roundQuat(q [4]float64) [4]float64 {
	return [4]float64{cleanZero(q[0]), cleanZero(q[1]), cleanZero(q[2]), cleanZero(q[3])}
}
