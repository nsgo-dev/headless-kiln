package authorcrowd

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// ListSockets inspects a binary glTF (GLB) and returns all empty/socket nodes
// with their parent bone/node, local TRS, and world-space position/forward/up vectors.
func ListSockets(glb []byte) ([]authormeshislands.SocketEntry, error) {
	g, err := DecodeGLBSocketDoc(glb)
	if err != nil {
		return nil, err
	}
	return g.listSockets(), nil
}

// BuildSocketManifest constructs an engine-ready SocketManifest from a GLB.
func BuildSocketManifest(glb []byte, source, assetKind string) (authormeshislands.SocketManifest, error) {
	sockets, err := ListSockets(glb)
	if err != nil {
		return authormeshislands.SocketManifest{}, err
	}
	if sockets == nil {
		sockets = []authormeshislands.SocketEntry{}
	}
	return authormeshislands.SocketManifest{
		Version:    1,
		Source:     source,
		AssetKind:  assetKind,
		Coordinate: "gltf-yup-rh",
		Sockets:    sockets,
	}, nil
}

// ValidateSockets validates all empty/socket nodes in a GLB.
func ValidateSockets(glb []byte) (authormeshislands.SocketValidationReport, error) {
	g, err := DecodeGLBSocketDoc(glb)
	if err != nil {
		return authormeshislands.SocketValidationReport{}, err
	}
	rep := authormeshislands.SocketValidationReport{Passed: true}
	sockets := g.listSockets()
	rep.Sockets = len(sockets)

	reachable := g.reachableNodes()
	seenNames := map[string]int{}

	for _, s := range sockets {
		if s.Name == "" {
			rep.AddIssue("warning", fmt.Sprintf("#%d", s.NodeIndex), "socket-unnamed", "empty node has no name")
		} else {
			seenNames[s.Name]++
			if seenNames[s.Name] == 2 {
				rep.AddIssue("error", s.Name, "socket-duplicate-name", fmt.Sprintf("multiple socket nodes share the name %q", s.Name))
			}
		}
		if !reachable[s.NodeIndex] {
			rep.AddIssue("error", s.Name, "socket-unreachable", fmt.Sprintf("socket %q (node %d) is not attached to the active scene hierarchy", s.Name, s.NodeIndex))
		}
		// Check scale is unit [1,1,1] within tolerance.
		if math.Abs(s.LocalScale[0]-1) > 1e-3 || math.Abs(s.LocalScale[1]-1) > 1e-3 || math.Abs(s.LocalScale[2]-1) > 1e-3 {
			rep.AddIssue("warning", s.Name, "socket-non-unit-scale", fmt.Sprintf("socket %q has non-unit local scale [%g, %g, %g]; game engines expect [1, 1, 1]", s.Name, s.LocalScale[0], s.LocalScale[1], s.LocalScale[2]))
		}
		// Check raw node quaternion length if explicitly specified.
		n := g.Nodes[s.NodeIndex]
		if n.Rotation != nil {
			q := *n.Rotation
			qLen := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
			if math.IsNaN(qLen) || math.Abs(qLen-1) > 1e-3 {
				rep.AddIssue("error", s.Name, "socket-non-unit-rotation", fmt.Sprintf("socket %q has non-normalized rotation quaternion (length %g)", s.Name, qLen))
			}
		}
		// Check finite values.
		for _, v := range s.WorldPosition {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				rep.AddIssue("error", s.Name, "socket-non-finite", fmt.Sprintf("socket %q has non-finite world position", s.Name))
				break
			}
		}
	}
	return rep, nil
}

// UpsertSockets inserts or updates one or more named socket empty nodes in a GLB,
// preserving all meshes, skins, animations, materials, textures, and BIN data.
func UpsertSockets(glb []byte, specs []authormeshislands.SocketSpec) ([]byte, authormeshislands.SocketEditReport, error) {
	g, err := DecodeGLBSocketDoc(glb)
	if err != nil {
		return nil, authormeshislands.SocketEditReport{}, err
	}
	var rep authormeshislands.SocketEditReport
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
	out, err := g.Encode()
	if err != nil {
		return nil, rep, err
	}
	return out, rep, nil
}

// RemoveSockets removes one or more named socket empty nodes from a GLB and
// remaps all glTF node references cleanly.
func RemoveSockets(glb []byte, names []string) ([]byte, authormeshislands.SocketEditReport, error) {
	g, err := DecodeGLBSocketDoc(glb)
	if err != nil {
		return nil, authormeshislands.SocketEditReport{}, err
	}
	var rep authormeshislands.SocketEditReport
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
			rep.Removed = append(rep.Removed, g.Nodes[idx].Name)
		}
	}
	if err := g.removeNodes(removeSet); err != nil {
		return nil, rep, err
	}
	out, err := g.Encode()
	if err != nil {
		return nil, rep, err
	}
	return out, rep, nil
}

// AutoPlaceSockets automatically generates standard game-engine hardpoints for the
// given asset preset using rig bone detection (when rigged) and mesh world bounds.
func AutoPlaceSockets(glb []byte, preset authormeshislands.AutoSocketPreset) ([]byte, authormeshislands.SocketEditReport, error) {
	g, err := DecodeGLBSocketDoc(glb)
	if err != nil {
		return nil, authormeshislands.SocketEditReport{}, err
	}
	specs, err := g.autoSpecs(preset)
	if err != nil {
		return nil, authormeshislands.SocketEditReport{}, err
	}
	rep := authormeshislands.SocketEditReport{Preset: string(preset)}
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
	out, err := g.Encode()
	if err != nil {
		return nil, rep, err
	}
	return out, rep, nil
}

type GlbSocketDoc struct {
	Doc        map[string]json.RawMessage `json:"-" yaml:"-" xml:"-"`
	Bin        []byte                     `json:"-" yaml:"-" xml:"-"`
	RawNodes   []json.RawMessage
	Nodes      []authormeshislands.GlbNodeView `json:"-" yaml:"-" xml:"-"`
	scenes     []map[string]json.RawMessage
	sceneIdx   int
	sceneNodes []int
	Parents    []int        `json:"-" yaml:"-" xml:"-"`
	SkinJoints map[int]bool `json:"-" yaml:"-" xml:"-"`
}

func DecodeGLBSocketDoc(glb []byte) (*GlbSocketDoc, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, diag.ErrNotGLB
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
	g := &GlbSocketDoc{
		Doc:        doc,
		Bin:        bin,
		SkinJoints: map[int]bool{},
	}
	if raw, ok := doc["nodes"]; ok {
		if err := json.Unmarshal(raw, &g.RawNodes); err != nil {
			return nil, fmt.Errorf("parse GLB nodes: %w", err)
		}
	}
	g.Nodes = make([]authormeshislands.GlbNodeView, len(g.RawNodes))
	for i, raw := range g.RawNodes {
		if err := json.Unmarshal(raw, &g.Nodes[i]); err != nil {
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
					g.SkinJoints[j] = true
				}
				if sk.Skeleton != nil {
					g.SkinJoints[*sk.Skeleton] = true
				}
			}
		}
	}
	g.rebuildParents()
	return g, nil
}

func (g *GlbSocketDoc) inferRootNodes() []int {
	hasParent := make([]bool, len(g.Nodes))
	for i, n := range g.Nodes {
		for _, c := range n.Children {
			if c >= 0 && c < len(g.Nodes) && c != i {
				hasParent[c] = true
			}
		}
	}
	var roots []int
	for i := range g.Nodes {
		if !hasParent[i] {
			roots = append(roots, i)
		}
	}
	return roots
}

func (g *GlbSocketDoc) rebuildParents() {
	g.Parents = make([]int, len(g.Nodes))
	for i := range g.Parents {
		g.Parents[i] = -1
	}
	for i, n := range g.Nodes {
		for _, c := range n.Children {
			if c >= 0 && c < len(g.Nodes) && g.Parents[c] < 0 && c != i {
				g.Parents[c] = i
			}
		}
	}
}

func (g *GlbSocketDoc) reachableNodes() map[int]bool {
	seen := map[int]bool{}
	var walk func(int)
	walk = func(idx int) {
		if idx < 0 || idx >= len(g.Nodes) || seen[idx] {
			return
		}
		seen[idx] = true
		for _, c := range g.Nodes[idx].Children {
			walk(c)
		}
	}
	for _, r := range g.sceneNodes {
		walk(r)
	}
	return seen
}

func (g *GlbSocketDoc) IsSocketNode(idx int) bool {
	if idx < 0 || idx >= len(g.Nodes) {
		return false
	}
	n := g.Nodes[idx]
	if n.Mesh != nil || n.Camera != nil || n.Skin != nil {
		return false
	}
	if g.SkinJoints[idx] {
		return false
	}
	return authormeshislands.IsSocketPrefix(n.Name) || len(n.Children) == 0
}

func (g *GlbSocketDoc) isEditableSocketNode(idx int) bool {
	if idx < 0 || idx >= len(g.Nodes) {
		return false
	}
	n := g.Nodes[idx]
	return n.Mesh == nil && n.Camera == nil && n.Skin == nil && !g.SkinJoints[idx]
}

func (g *GlbSocketDoc) localMatrix(idx int) [16]float64 {
	n := g.Nodes[idx]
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
	return authormeshislands.Mat4FromTRS(t, r, s)
}

func (g *GlbSocketDoc) localTRS(idx int) (t [3]float64, r [4]float64, s [3]float64) {
	n := g.Nodes[idx]
	if n.Matrix != nil {
		return authormeshislands.Mat4DecomposeTRS(*n.Matrix)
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

func (g *GlbSocketDoc) worldMatrix(idx int) [16]float64 {
	m := g.localMatrix(idx)
	for p, steps := g.Parents[idx], 0; p >= 0 && steps < len(g.Nodes); p, steps = g.Parents[p], steps+1 {
		m = authormeshislands.Mat4Mul(g.localMatrix(p), m)
	}
	return m
}

func (g *GlbSocketDoc) listSockets() []authormeshislands.SocketEntry {
	var out []authormeshislands.SocketEntry
	for i, n := range g.Nodes {
		if !g.IsSocketNode(i) {
			continue
		}
		lt, lr, ls := g.localTRS(i)
		lrNorm := authormeshislands.QuatNormalize(lr)
		euler := authormeshislands.QuatToEulerDeg(lrNorm)
		wm := g.worldMatrix(i)
		wp := authormeshislands.Mat4TransformPoint(wm, [3]float64{0, 0, 0})
		wf := authormeshislands.Mat4TransformDir(wm, [3]float64{0, 0, 1})
		wu := authormeshislands.Mat4TransformDir(wm, [3]float64{0, 1, 0})
		wr := authormeshislands.Mat4ToQuat(wm)

		parentIdx := g.Parents[i]
		parentName := ""
		parentIsBone := false
		if parentIdx >= 0 && parentIdx < len(g.Nodes) {
			parentName = g.Nodes[parentIdx].Name
			parentIsBone = g.SkinJoints[parentIdx]
		}
		out = append(out, authormeshislands.SocketEntry{
			Name:          n.Name,
			NodeIndex:     i,
			Parent:        parentName,
			ParentIndex:   parentIdx,
			ParentIsBone:  parentIsBone,
			LocalPosition: authormeshislands.RoundVec3(lt),
			LocalRotation: authormeshislands.RoundQuat(lrNorm),
			LocalEulerDeg: authormeshislands.RoundVec3(euler),
			LocalScale:    authormeshislands.RoundVec3(ls),
			WorldPosition: authormeshislands.RoundVec3(wp),
			WorldRotation: authormeshislands.RoundQuat(wr),
			WorldForward:  authormeshislands.RoundVec3(wf),
			WorldUp:       authormeshislands.RoundVec3(wu),
		})
	}
	return out
}

func (g *GlbSocketDoc) findNodeByName(name string) int {
	for i, n := range g.Nodes {
		if n.Name == name {
			return i
		}
	}
	// Case-insensitive fallback if unique.
	lower := strings.ToLower(name)
	found := -1
	for i, n := range g.Nodes {
		if strings.ToLower(n.Name) == lower {
			if found >= 0 {
				return -1
			}
			found = i
		}
	}
	return found
}

func (g *GlbSocketDoc) isDescendant(ancestor, node int) bool {
	for p, steps := node, 0; p >= 0 && steps < len(g.Nodes); p, steps = g.Parents[p], steps+1 {
		if p == ancestor {
			return true
		}
	}
	return false
}

func (g *GlbSocketDoc) upsertSocket(spec authormeshislands.SocketSpec) (updated bool, err error) {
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
		rot = authormeshislands.QuatNormalize(spec.LocalRotation)
	} else if spec.HasRotation {
		rot = authormeshislands.EulerDegToQuat(spec.LocalEulerDeg[0], spec.LocalEulerDeg[1], spec.LocalEulerDeg[2])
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
		oldParent := g.Parents[existingIdx]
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
	if !authormeshislands.Vec3IsZero(spec.LocalPosition) {
		nodeObj["translation"] = authormeshislands.RoundVec3(spec.LocalPosition)
	}
	if !authormeshislands.QuatIsIdentity(rot) {
		nodeObj["rotation"] = authormeshislands.RoundQuat(rot)
	}
	raw, err := json.Marshal(nodeObj)
	if err != nil {
		return false, err
	}
	newIdx := len(g.RawNodes)
	g.RawNodes = append(g.RawNodes, raw)
	var view authormeshislands.GlbNodeView
	_ = json.Unmarshal(raw, &view)
	g.Nodes = append(g.Nodes, view)
	g.Parents = append(g.Parents, -1)

	if err := g.attachChild(newIdx, parentIdx); err != nil {
		return false, err
	}
	g.rebuildParents()
	return false, nil
}

func (g *GlbSocketDoc) updateNodeTransform(idx int, name string, pos [3]float64, rot [4]float64) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(g.RawNodes[idx], &m); err != nil {
		return err
	}
	delete(m, "matrix")
	delete(m, "scale")
	nb, _ := json.Marshal(name)
	m["name"] = nb
	if authormeshislands.Vec3IsZero(pos) {
		delete(m, "translation")
	} else {
		tb, _ := json.Marshal(authormeshislands.RoundVec3(pos))
		m["translation"] = tb
	}
	if authormeshislands.QuatIsIdentity(rot) {
		delete(m, "rotation")
	} else {
		rb, _ := json.Marshal(authormeshislands.RoundQuat(rot))
		m["rotation"] = rb
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	g.RawNodes[idx] = raw
	var view authormeshislands.GlbNodeView
	_ = json.Unmarshal(raw, &view)
	g.Nodes[idx] = view
	return nil
}

func (g *GlbSocketDoc) detachChild(childIdx, oldParent int) error {
	if oldParent < 0 {
		g.sceneNodes = slices.DeleteFunc(g.sceneNodes, func(id int) bool { return id == childIdx })
		return nil
	}
	var pm map[string]json.RawMessage
	if err := json.Unmarshal(g.RawNodes[oldParent], &pm); err != nil {
		return err
	}
	children := slices.DeleteFunc(slices.Clone(g.Nodes[oldParent].Children), func(id int) bool { return id == childIdx })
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
	g.RawNodes[oldParent] = raw
	g.Nodes[oldParent].Children = children
	return nil
}

func (g *GlbSocketDoc) attachChild(childIdx, parentIdx int) error {
	if parentIdx < 0 {
		if !slices.Contains(g.sceneNodes, childIdx) {
			g.sceneNodes = append(g.sceneNodes, childIdx)
		}
		return nil
	}
	var pm map[string]json.RawMessage
	if err := json.Unmarshal(g.RawNodes[parentIdx], &pm); err != nil {
		return err
	}
	children := slices.Clone(g.Nodes[parentIdx].Children)
	if !slices.Contains(children, childIdx) {
		children = append(children, childIdx)
	}
	cb, _ := json.Marshal(children)
	pm["children"] = cb
	raw, err := json.Marshal(pm)
	if err != nil {
		return err
	}
	g.RawNodes[parentIdx] = raw
	g.Nodes[parentIdx].Children = children
	return nil
}

func (g *GlbSocketDoc) removeNodes(removeSet map[int]bool) error {
	if len(removeSet) == 0 {
		return nil
	}
	// Promote any kept children of removed nodes to their nearest kept ancestor (or scene root).
	for idx := range removeSet {
		if len(g.Nodes[idx].Children) == 0 {
			continue
		}
		anc := g.Parents[idx]
		for anc >= 0 && removeSet[anc] {
			anc = g.Parents[anc]
		}
		for _, c := range g.Nodes[idx].Children {
			if removeSet[c] {
				continue
			}
			if err := g.attachChild(c, anc); err != nil {
				return err
			}
		}
	}

	oldToNew := make([]int, len(g.RawNodes))
	var newRaw []json.RawMessage
	var newViews []authormeshislands.GlbNodeView
	for i := range g.RawNodes {
		if removeSet[i] {
			oldToNew[i] = -1
			continue
		}
		oldToNew[i] = len(newRaw)
		newRaw = append(newRaw, g.RawNodes[i])
		newViews = append(newViews, g.Nodes[i])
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
	if raw, ok := g.Doc["skins"]; ok {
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
			g.Doc["skins"] = sb
		}
	}

	// Remap animations[*].channels[*].target.node.
	if raw, ok := g.Doc["animations"]; ok {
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
			g.Doc["animations"] = ab
		}
	}

	// Rebuild skinJoints with new indices.
	newJoints := map[int]bool{}
	for old := range g.SkinJoints {
		if old >= 0 && old < len(oldToNew) && oldToNew[old] >= 0 {
			newJoints[oldToNew[old]] = true
		}
	}
	g.SkinJoints = newJoints
	g.RawNodes = newRaw
	g.Nodes = newViews
	g.rebuildParents()
	return nil
}

func (g *GlbSocketDoc) Encode() ([]byte, error) {
	sn, err := json.Marshal(g.sceneNodes)
	if err != nil {
		return nil, err
	}
	g.scenes[g.sceneIdx]["nodes"] = sn

	nodesRaw, err := json.Marshal(g.RawNodes)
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
	g.Doc["nodes"] = nodesRaw
	g.Doc["scenes"] = scenesRaw
	g.Doc["scene"] = sceneIdxRaw

	jb, err := json.Marshal(g.Doc)
	if err != nil {
		return nil, err
	}
	return authormeshislands.PackGLBBytes(jb, g.Bin), nil
}

func (g *GlbSocketDoc) worldBounds() authormeshislands.Aabb3 {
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
	if raw, ok := g.Doc["meshes"]; ok {
		_ = json.Unmarshal(raw, &meshes)
	}
	if raw, ok := g.Doc["accessors"]; ok {
		_ = json.Unmarshal(raw, &accessors)
	}
	if raw, ok := g.Doc["bufferViews"]; ok {
		_ = json.Unmarshal(raw, &bufferViews)
	}

	var box authormeshislands.Aabb3
	for ni, n := range g.Nodes {
		if n.Mesh == nil || *n.Mesh < 0 || *n.Mesh >= len(meshes) {
			continue
		}
		wm := g.worldMatrix(ni)
		// Skinned meshes in glTF ignore their mesh node transform at rest if skinning is active,
		// so if the node has a skin, use identity for bind-pose vertex bounds.
		if n.Skin != nil {
			wm = authormeshislands.Mat4Identity()
		}
		for _, prim := range meshes[*n.Mesh].Primitives {
			ai, ok := prim.Attributes["POSITION"]
			if !ok || ai < 0 || ai >= len(accessors) {
				continue
			}
			acc := accessors[ai]
			readFromBin := false
			if acc.BufferView != nil && *acc.BufferView >= 0 && *acc.BufferView < len(bufferViews) && acc.ComponentType == 5126 && acc.Type == "VEC3" && len(g.Bin) > 0 {
				bv := bufferViews[*acc.BufferView]
				if bv.Buffer == 0 {
					stride := bv.ByteStride
					if stride < 12 {
						stride = 12
					}
					start := bv.ByteOffset + acc.ByteOffset
					if start >= 0 && acc.Count > 0 && start+(acc.Count-1)*stride+12 <= len(g.Bin) {
						for vi := range acc.Count {
							off := start + vi*stride
							p := [3]float64{
								float64(math.Float32frombits(binary.LittleEndian.Uint32(g.Bin[off : off+4]))),
								float64(math.Float32frombits(binary.LittleEndian.Uint32(g.Bin[off+4 : off+8]))),
								float64(math.Float32frombits(binary.LittleEndian.Uint32(g.Bin[off+8 : off+12]))),
							}
							box.Include(authormeshislands.Mat4TransformPoint(wm, p))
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
							box.Include(authormeshislands.Mat4TransformPoint(wm, [3]float64{xs[cx], ys[cy], zs[cz]}))
						}
					}
				}
			}
		}
	}
	if !box.Ok {
		// Fallback to joint positions if there are no mesh primitives.
		for j := range g.SkinJoints {
			if j >= 0 && j < len(g.Nodes) {
				box.Include(authormeshislands.Mat4TransformPoint(g.worldMatrix(j), [3]float64{0, 0, 0}))
			}
		}
	}
	if !box.Ok {
		// Default 1m unit cube centered at origin standing on Y=0.
		box = authormeshislands.Aabb3{Min: [3]float64{-0.5, 0, -0.5}, Max: [3]float64{0.5, 1, 0.5}, Ok: true}
	}
	return box
}

func (g *GlbSocketDoc) autoSpecs(preset authormeshislands.AutoSocketPreset) ([]authormeshislands.SocketSpec, error) {
	bounds := g.worldBounds()
	switch preset {
	case authormeshislands.SocketPresetCharacter:
		return g.autoCharacterSpecs(bounds), nil
	case authormeshislands.SocketPresetWeapon:
		return g.autoWeaponSpecs(bounds), nil
	case authormeshislands.SocketPresetVehicle:
		return g.autoVehicleSpecs(bounds), nil
	case authormeshislands.SocketPresetProp:
		return g.autoPropSpecs(bounds), nil
	default:
		return nil, fmt.Errorf("unknown socket preset %q", preset)
	}
}

func (g *GlbSocketDoc) autoCharacterSpecs(b authormeshislands.Aabb3) []authormeshislands.SocketSpec {
	bones := g.detectHumanoidBones()
	c := b.Center()
	sz := b.Size()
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

	makeWorldAttached := func(name string, boneRoles []string, worldOffset [3]float64, worldRotDeg [3]float64, fallbackWorld [3]float64) authormeshislands.SocketSpec {
		for _, role := range boneRoles {
			if bi, ok := bones[role]; ok {
				boneWorld := g.worldMatrix(bi)
				bonePos := authormeshislands.Mat4TransformPoint(boneWorld, [3]float64{0, 0, 0})
				targetWorldPos := [3]float64{
					bonePos[0] + worldOffset[0],
					bonePos[1] + worldOffset[1],
					bonePos[2] + worldOffset[2],
				}
				localPos := [3]float64{0, 0, 0}
				if inv, ok := authormeshislands.Mat4Inverse(boneWorld); ok {
					localPos = authormeshislands.Mat4TransformPoint(inv, targetWorldPos)
				}
				spec := authormeshislands.SocketSpec{
					Name:          name,
					Parent:        g.Nodes[bi].Name,
					LocalPosition: localPos,
				}
				if !authormeshislands.Vec3IsZero(worldRotDeg) {
					spec.LocalEulerDeg = worldRotDeg
					spec.HasRotation = true
				}
				return spec
			}
		}
		spec := authormeshislands.SocketSpec{
			Name:          name,
			LocalPosition: fallbackWorld,
		}
		if !authormeshislands.Vec3IsZero(worldRotDeg) {
			spec.LocalEulerDeg = worldRotDeg
			spec.HasRotation = true
		}
		return spec
	}

	// Canonical frame: +Y up, facing +Z, character's left toward +X, right toward -X.
	return []authormeshislands.SocketSpec{
		makeWorldAttached("socket_hand_r",
			[]string{"RightHand", "RightLowerArm"},
			[3]float64{0, 0, 0}, [3]float64{0, 0, 0},
			[3]float64{c[0] - 0.42*w, b.Min[1] + 0.50*h, c[2]}),
		makeWorldAttached("socket_hand_l",
			[]string{"LeftHand", "LeftLowerArm"},
			[3]float64{0, 0, 0}, [3]float64{0, 0, 0},
			[3]float64{c[0] + 0.42*w, b.Min[1] + 0.50*h, c[2]}),
		makeWorldAttached("socket_head",
			[]string{"Head"},
			[3]float64{0, 0, 0}, [3]float64{0, 0, 0},
			[3]float64{c[0], b.Min[1] + 0.90*h, c[2]}),
		makeWorldAttached("socket_back",
			[]string{"UpperChest", "Chest", "Spine"},
			[3]float64{0, 0, -0.45 * d}, [3]float64{0, 180, 0},
			[3]float64{c[0], b.Min[1] + 0.72*h, b.Min[2]}),
		makeWorldAttached("socket_hip_l",
			[]string{"Hips", "LeftUpperLeg"},
			[3]float64{0.18 * w, 0, 0}, [3]float64{0, 90, 0},
			[3]float64{c[0] + 0.18*w, b.Min[1] + 0.52*h, c[2]}),
		makeWorldAttached("socket_hip_r",
			[]string{"Hips", "RightUpperLeg"},
			[3]float64{-0.18 * w, 0, 0}, [3]float64{0, -90, 0},
			[3]float64{c[0] - 0.18*w, b.Min[1] + 0.52*h, c[2]}),
		makeWorldAttached("socket_foot_l",
			[]string{"LeftFoot"},
			[3]float64{0, 0, 0}, [3]float64{0, 0, 0},
			[3]float64{c[0] + 0.12*w, b.Min[1], c[2]}),
		makeWorldAttached("socket_foot_r",
			[]string{"RightFoot"},
			[3]float64{0, 0, 0}, [3]float64{0, 0, 0},
			[3]float64{c[0] - 0.12*w, b.Min[1], c[2]}),
		makeWorldAttached("socket_vfx_chest",
			[]string{"UpperChest", "Chest", "Spine"},
			[3]float64{0, 0, 0.45 * d}, [3]float64{0, 0, 0},
			[3]float64{c[0], b.Min[1] + 0.72*h, b.Max[2]}),
	}
}

func (g *GlbSocketDoc) autoWeaponSpecs(b authormeshislands.Aabb3) []authormeshislands.SocketSpec {
	c := b.Center()
	sz := b.Size()
	w, h, d := sz[0], sz[1], sz[2]

	// Upright melee weapon (sword, axe, spear, staff) elongated along +Y.
	if h >= d && h >= w {
		return []authormeshislands.SocketSpec{
			{Name: "socket_grip", LocalPosition: [3]float64{c[0], b.Min[1] + 0.15*h, c[2]}},
			{Name: "socket_muzzle", LocalPosition: [3]float64{c[0], b.Max[1], c[2]}, LocalEulerDeg: [3]float64{-90, 0, 0}, HasRotation: true},
			{Name: "socket_tip", LocalPosition: [3]float64{c[0], b.Max[1], c[2]}, LocalEulerDeg: [3]float64{-90, 0, 0}, HasRotation: true},
			{Name: "socket_sight", LocalPosition: [3]float64{c[0], b.Min[1] + 0.30*h, b.Max[2]}},
			{Name: "socket_vfx_trail_start", LocalPosition: [3]float64{c[0], b.Min[1] + 0.28*h, c[2]}},
			{Name: "socket_vfx_trail_end", LocalPosition: [3]float64{c[0], b.Max[1], c[2]}},
		}
	}
	// Horizontal weapon elongated along +X.
	if w > d && w > h {
		return []authormeshislands.SocketSpec{
			{Name: "socket_grip", LocalPosition: [3]float64{b.Min[0] + 0.25*w, b.Min[1] + 0.25*h, c[2]}},
			{Name: "socket_muzzle", LocalPosition: [3]float64{b.Max[0], c[1] + 0.10*h, c[2]}, LocalEulerDeg: [3]float64{0, 90, 0}, HasRotation: true},
			{Name: "socket_tip", LocalPosition: [3]float64{b.Max[0], c[1] + 0.10*h, c[2]}, LocalEulerDeg: [3]float64{0, 90, 0}, HasRotation: true},
			{Name: "socket_sight", LocalPosition: [3]float64{b.Min[0] + 0.45*w, b.Max[1], c[2]}, LocalEulerDeg: [3]float64{0, 90, 0}, HasRotation: true},
			{Name: "socket_vfx_trail_start", LocalPosition: [3]float64{b.Min[0] + 0.30*w, c[1], c[2]}},
			{Name: "socket_vfx_trail_end", LocalPosition: [3]float64{b.Max[0], c[1], c[2]}},
		}
	}
	// Default horizontal weapon facing +Z.
	return []authormeshislands.SocketSpec{
		{Name: "socket_grip", LocalPosition: [3]float64{c[0], b.Min[1] + 0.25*h, b.Min[2] + 0.25*d}},
		{Name: "socket_muzzle", LocalPosition: [3]float64{c[0], c[1] + 0.10*h, b.Max[2]}},
		{Name: "socket_tip", LocalPosition: [3]float64{c[0], c[1] + 0.10*h, b.Max[2]}},
		{Name: "socket_sight", LocalPosition: [3]float64{c[0], b.Max[1], b.Min[2] + 0.45*d}},
		{Name: "socket_vfx_trail_start", LocalPosition: [3]float64{c[0], c[1], b.Min[2] + 0.30*d}},
		{Name: "socket_vfx_trail_end", LocalPosition: [3]float64{c[0], c[1], b.Max[2]}},
	}
}

func (g *GlbSocketDoc) autoVehicleSpecs(b authormeshislands.Aabb3) []authormeshislands.SocketSpec {
	c := b.Center()
	sz := b.Size()
	w, h, d := sz[0], sz[1], sz[2]
	// Vehicle facing +Z, +Y up, left +X, right -X.
	return []authormeshislands.SocketSpec{
		{Name: "socket_driver", LocalPosition: [3]float64{c[0], b.Min[1] + 0.55*h, b.Min[2] + 0.52*d}},
		{Name: "socket_wheel_fl", LocalPosition: [3]float64{b.Max[0], b.Min[1] + 0.20*h, b.Min[2] + 0.78*d}},
		{Name: "socket_wheel_fr", LocalPosition: [3]float64{b.Min[0], b.Min[1] + 0.20*h, b.Min[2] + 0.78*d}},
		{Name: "socket_wheel_rl", LocalPosition: [3]float64{b.Max[0], b.Min[1] + 0.20*h, b.Min[2] + 0.22*d}},
		{Name: "socket_wheel_rr", LocalPosition: [3]float64{b.Min[0], b.Min[1] + 0.20*h, b.Min[2] + 0.22*d}},
		{Name: "socket_headlight_l", LocalPosition: [3]float64{c[0] + 0.35*w, b.Min[1] + 0.42*h, b.Max[2]}},
		{Name: "socket_headlight_r", LocalPosition: [3]float64{c[0] - 0.35*w, b.Min[1] + 0.42*h, b.Max[2]}},
		{Name: "socket_exhaust", LocalPosition: [3]float64{c[0] - 0.25*w, b.Min[1] + 0.18*h, b.Min[2]}, LocalEulerDeg: [3]float64{0, 180, 0}, HasRotation: true},
		{Name: "socket_roof_mount", LocalPosition: [3]float64{c[0], b.Max[1], c[2]}},
	}
}

func (g *GlbSocketDoc) autoPropSpecs(b authormeshislands.Aabb3) []authormeshislands.SocketSpec {
	c := b.Center()
	sz := b.Size()
	margin := 0.05 * max(sz[0], sz[2])
	return []authormeshislands.SocketSpec{
		{Name: "socket_base", LocalPosition: [3]float64{c[0], b.Min[1], c[2]}},
		{Name: "socket_top", LocalPosition: [3]float64{c[0], b.Max[1], c[2]}},
		{Name: "socket_vfx_anchor", LocalPosition: [3]float64{c[0], c[1], c[2]}},
		{Name: "socket_interact", LocalPosition: [3]float64{c[0], c[1], b.Max[2] + margin}},
	}
}

// detectHumanoidBones maps canonical humanoid role names (e.g. "RightHand", "Head", "Hips")
// to node indices in the GLB, prioritizing skin joints.
func (g *GlbSocketDoc) detectHumanoidBones() map[string]int {
	roles := map[string]int{}
	// First pass: skin joints only (most authoritative).
	for i, n := range g.Nodes {
		if !g.SkinJoints[i] || n.Name == "" {
			continue
		}
		if role := authormeshislands.ClassifyHumanoidBone(n.Name); role != "" {
			if _, exists := roles[role]; !exists {
				roles[role] = i
			}
		}
	}
	return roles
}
