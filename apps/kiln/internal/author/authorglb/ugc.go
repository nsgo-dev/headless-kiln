package authorglb

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// UGC platforms and the kinds of asset kiln ugc checks for them.
const (
	UGCRoblox = "roblox"
	UGCVRChat = "vrchat"

	UGCAvatar    = "avatar"
	UGCAccessory = "accessory"
	UGCClothing  = "clothing"
)

// UGCPlatforms lists the platforms kiln ugc knows.
var UGCPlatforms = []string{UGCRoblox, UGCVRChat}

// UGCKinds lists the kinds of asset each platform takes.
var UGCKinds = map[string][]string{
	UGCRoblox: {UGCAvatar, UGCAccessory, UGCClothing},
	UGCVRChat: {UGCAvatar},
}

// UGCStatus is the outcome of one rule.
type UGCStatus string

const (
	UGCPass UGCStatus = "pass"
	UGCWarn UGCStatus = "warn"
	UGCFail UGCStatus = "fail"
)

// UGCOptions picks the platform and asset kind a model is checked and fixed for.
type UGCOptions struct {
	Platform string
	// Kind is avatar (the default), or for Roblox accessory (rigid) or clothing (layered).
	Kind string
	// Attachment is the Roblox attachment an accessory or clothing item fits to, such as HatAttachment.
	Attachment string
	// Fit and Rank are the VRChat platform (pc or mobile) and performance rank FixUGC downscales textures toward; empty is pc and good.
	Fit, Rank string
}

// UGCRule is one platform rule and how the model fares against it.
type UGCRule struct {
	ID      string    `json:"id"`
	Status  UGCStatus `json:"status"`
	Value   string    `json:"value,omitempty"`
	Limit   string    `json:"limit,omitempty"`
	Message string    `json:"message,omitempty"`
	// Fixable says FixUGC repairs it.
	Fixable bool `json:"fixable"`
	// Source is the platform's documentation the limit comes from.
	Source string `json:"source"`
	// Unconfirmed marks a limit or reading the source does not state outright, which kiln assumes.
	Unconfirmed string `json:"unconfirmed,omitempty"`
}

// UGCReport is a model checked against one platform.
type UGCReport struct {
	Platform string    `json:"platform"`
	Kind     string    `json:"kind"`
	Passed   bool      `json:"passed"`
	Rules    []UGCRule `json:"rules"`
	// VRChat holds the performance ranks of a VRChat avatar.
	VRChat *VRChatRanks `json:"vrchat,omitempty"`
}

// UGCFixReport is what FixUGC changed.
type UGCFixReport struct {
	Before  UGCReport `json:"before"`
	After   UGCReport `json:"after"`
	Applied []string  `json:"applied,omitempty"`
	// Renamed maps the joints FixUGC renamed to their new names, and Folded lists the joints whose weights it folded into their nearest kept ancestor.
	Renamed map[string]string `json:"renamed,omitempty"`
	Folded  []string          `json:"folded,omitempty"`
	// Added lists the nodes FixUGC added.
	Added []string `json:"added,omitempty"`
}

// NormalizeUGCOptions fills in defaults and rejects an unknown platform, kind, attachment, fit or rank.
func NormalizeUGCOptions(o *UGCOptions) error {
	o.Platform = strings.ToLower(strings.TrimSpace(o.Platform))
	kinds, ok := UGCKinds[o.Platform]
	if !ok {
		return fmt.Errorf("unknown platform %q (want %s)", o.Platform, strings.Join(UGCPlatforms, " or "))
	}
	o.Kind = strings.ToLower(strings.TrimSpace(o.Kind))
	if o.Kind == "" {
		o.Kind = UGCAvatar
	}
	if !slices.Contains(kinds, o.Kind) {
		return fmt.Errorf("%s takes kind %s, not %q", o.Platform, strings.Join(kinds, ", "), o.Kind)
	}
	switch o.Platform {
	case UGCRoblox:
		if o.Fit != "" || o.Rank != "" {
			return errors.New("a fit platform and rank apply to vrchat only")
		}
		if o.Kind == UGCAvatar && o.Attachment != "" {
			return errors.New("an attachment applies to a roblox accessory or clothing item, not an avatar, whose attachments are fixed")
		}
		if o.Kind != UGCAvatar {
			if o.Attachment == "" {
				return fmt.Errorf("a roblox %s needs the attachment it fits to: %s", o.Kind, strings.Join(RobloxAccessoryAttachments(), ", "))
			}
			if !slices.Contains(RobloxAccessoryAttachments(), o.Attachment) {
				return fmt.Errorf("unknown roblox accessory attachment %q (want %s)", o.Attachment, strings.Join(RobloxAccessoryAttachments(), ", "))
			}
		}
	case UGCVRChat:
		if o.Attachment != "" {
			return errors.New("an attachment applies to roblox only")
		}
		o.Fit = strings.ToLower(strings.TrimSpace(o.Fit))
		if o.Fit == "" {
			o.Fit = VRChatPC
		}
		if o.Fit != VRChatPC && o.Fit != VRChatMobile {
			return fmt.Errorf("unknown vrchat platform %q (want %s or %s)", o.Fit, VRChatPC, VRChatMobile)
		}
		o.Rank = strings.ToLower(strings.TrimSpace(o.Rank))
		if o.Rank == "" {
			o.Rank = strings.ToLower(VRChatGood)
		}
		if vrchatRankIndex(o.Rank) < 0 || vrchatRankIndex(o.Rank) > 3 {
			return fmt.Errorf("unknown vrchat rank %q (want excellent, good, medium or poor)", o.Rank)
		}
	}
	return nil
}

// CheckUGC checks the binary glTF glb against the platform's rules.
func CheckUGC(glb []byte, o UGCOptions) (UGCReport, error) {
	if err := NormalizeUGCOptions(&o); err != nil {
		return UGCReport{}, err
	}
	m, err := measureUGC(glb)
	if err != nil {
		return UGCReport{}, err
	}
	var rep UGCReport
	switch o.Platform {
	case UGCRoblox:
		rep = checkRoblox(m, o, m.units())
	default:
		rep = checkVRChat(m, o)
	}
	return rep, nil
}

// FixUGC repairs what it safely can of what CheckUGC finds and returns the fixed binary glTF with the checks before and after.
func FixUGC(glb []byte, o UGCOptions) ([]byte, UGCFixReport, error) {
	if err := NormalizeUGCOptions(&o); err != nil {
		return nil, UGCFixReport{}, err
	}
	if o.Platform == UGCRoblox {
		return fixRoblox(glb, o)
	}
	return fixVRChat(glb, o)
}

// finishUGC sets Passed: no rule fails.
func finishUGC(rep *UGCReport) {
	rep.Passed = true
	for _, r := range rep.Rules {
		if r.Status == UGCFail {
			rep.Passed = false
		}
	}
}

// ugcUnits is the length unit a model's numbers are in.
type ugcUnits int

const (
	ugcMetres ugcUnits = iota
	ugcStuds
)

// ugcModel is what the checks read of a binary glTF: its document, the mesh nodes it draws and every vertex at rest in world space with the joint that weighs most on it.
type ugcModel struct {
	glb []byte
	doc *gltf.Document
	// meshNodes are the nodes that draw a mesh, in node order.
	meshNodes []int
	// triangles counts the triangles of every drawn primitive; slots counts the primitives, the material slots Unity makes of them.
	triangles, slots int
	skinned, basic   int
	// bones are the nodes some skin binds, in node order.
	bones []int
	// verts are the vertices at rest in world space, owner the node (the dominant joint, else the mesh node) of each, and triOwner the node each triangle goes with.
	verts    []math3d.Vec3
	owner    []int
	triOwner []int
	bounds   math3d.AABB
	// targets names every morph target.
	targets map[string]bool
	images  []GLBImage
	budget  GLBBudgetReport
}

// measureUGC reads glb into an ugcModel.
func measureUGC(glb []byte) (*ugcModel, error) {
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, err
	}
	if err := doc.ComputeWorldMatrices(); err != nil {
		return nil, err
	}
	m := &ugcModel{glb: glb, doc: doc, targets: map[string]bool{}, bounds: math3d.AABBEmpty()}
	if m.budget, err = MeasureGLBBudget(glb); err != nil {
		return nil, err
	}
	if m.images, err = GLBImages(glb); err != nil {
		return nil, err
	}
	boneSet := map[int]bool{}
	for _, sk := range doc.Skins {
		for _, j := range sk.Joints {
			boneSet[j] = true
		}
	}
	for ni := range doc.Nodes {
		if boneSet[ni] {
			m.bones = append(m.bones, ni)
		}
	}
	for ni, n := range doc.Nodes {
		if n.Mesh < 0 || n.Mesh >= len(doc.Meshes) {
			continue
		}
		m.meshNodes = append(m.meshNodes, ni)
		if ugcHelperMesh(n.Name) {
			continue
		}
		mesh := doc.Meshes[n.Mesh]
		for _, t := range mesh.TargetNames() {
			m.targets[t] = true
		}
		var sk *gltf.Skin
		var skinMats []math3d.Mat4
		if n.Skin >= 0 && n.Skin < len(doc.Skins) {
			sk = &doc.Skins[n.Skin]
			skinMats = make([]math3d.Mat4, len(sk.Joints))
			for k, j := range sk.Joints {
				skinMats[k] = doc.Nodes[j].WorldMatrix
				if k < len(sk.InverseBindMatrices) {
					skinMats[k] = skinMats[k].Mul(sk.InverseBindMatrices[k])
				}
			}
			m.skinned++
		} else {
			m.basic++
		}
		for _, p := range mesh.Primitives {
			if p.Mode != gltf.ModeTriangles {
				continue
			}
			m.slots++
			base := len(m.verts)
			skinnedPrim := sk != nil && len(p.Joints0) == len(p.Positions) && len(p.Weights0) == len(p.Positions)
			for vi, pos := range p.Positions {
				owner := ni
				var w math3d.Vec3
				if skinnedPrim {
					js, ws := p.Joints0[vi], p.Weights0[vi]
					best, bestW := -1, float32(0)
					var total float32
					for k, wk := range [4]float32{ws.X, ws.Y, ws.Z, ws.W} {
						if wk <= 0 || int(js[k]) >= len(skinMats) {
							continue
						}
						w = w.Add(skinMats[js[k]].TransformPoint(pos).Scale(wk))
						total += wk
						if wk > bestW {
							best, bestW = int(js[k]), wk
						}
					}
					if total > 0 {
						w = w.Scale(1 / total)
						owner = sk.Joints[best]
					} else {
						w = n.WorldMatrix.TransformPoint(pos)
					}
				} else {
					w = n.WorldMatrix.TransformPoint(pos)
				}
				m.verts = append(m.verts, w)
				m.owner = append(m.owner, owner)
				m.bounds = m.bounds.ExpandPoint(w)
			}
			idx := p.Indices
			if len(idx) == 0 {
				idx = make([]uint32, len(p.Positions))
				for i := range idx {
					idx[i] = uint32(i)
				}
			}
			for t := 0; t+2 < len(idx); t += 3 {
				m.triangles++
				m.triOwner = append(m.triOwner, ugcTriangleOwner(m.owner, base, idx[t:t+3]))
			}
		}
	}
	return m, nil
}

// ugcHelperMesh says the mesh node named name is a Roblox attachment or cage, which the importer turns into an attachment or a cage, so it counts toward no budget.
func ugcHelperMesh(name string) bool {
	return strings.HasSuffix(name, "_Att") || strings.HasSuffix(name, "_InnerCage") || strings.HasSuffix(name, "_OuterCage")
}

// ugcTriangleOwner is the node most of a triangle's corners go with, the first corner's on a three-way split.
func ugcTriangleOwner(owner []int, base int, tri []uint32) int {
	a, b, c := owner[base+int(tri[0])], owner[base+int(tri[1])], owner[base+int(tri[2])]
	if b == c {
		return b
	}
	return a
}

// ugcUnitExtra is the asset extras key kiln ugc -fix records the unit it wrote a Roblox model in, since a glTF declares none.
const ugcUnitExtra = "kilnUnit"

// units is the unit the asset's extras record, metres when they record none.
func (m *ugcModel) units() ugcUnits {
	var extras map[string]any
	if json.Unmarshal(m.doc.Asset.Extras, &extras) == nil && extras[ugcUnitExtra] == "stud" {
		return ugcStuds
	}
	return ugcMetres
}

// ugcMarkStuds records in glb's asset extras that its lengths are studs.
func ugcMarkStuds(glb []byte) ([]byte, error) {
	g, err := openUGCGLB(glb)
	if err != nil {
		return nil, err
	}
	var asset map[string]json.RawMessage
	if err := json.Unmarshal(g.doc["asset"], &asset); err != nil {
		return nil, fmt.Errorf("asset: %w", err)
	}
	extras := map[string]json.RawMessage{}
	if raw, ok := asset["extras"]; ok {
		_ = json.Unmarshal(raw, &extras)
	}
	extras[ugcUnitExtra], _ = json.Marshal("stud")
	asset["extras"], _ = json.Marshal(extras)
	g.doc["asset"], _ = json.Marshal(asset)
	return g.Pack()
}

// nodeNamed returns the index of the first node named name, ignoring case, or -1.
func (m *ugcModel) nodeNamed(name string) int {
	for i, n := range m.doc.Nodes {
		if strings.EqualFold(n.Name, name) {
			return i
		}
	}
	return -1
}

// jointNamed returns the index of the first skin joint named name, ignoring case, or -1.
func (m *ugcModel) jointNamed(name string) int {
	for _, j := range m.bones {
		if strings.EqualFold(m.doc.Nodes[j].Name, name) {
			return j
		}
	}
	return -1
}

// worldPos is node i's origin in world space.
func (m *ugcModel) worldPos(i int) math3d.Vec3 {
	return m.doc.Nodes[i].WorldMatrix.TransformPoint(math3d.Vec3{})
}

// textureBytes estimates the GPU memory of the model's images at bytesPerPixel with a full mip chain.
func (m *ugcModel) textureBytes(bytesPerPixel float64) int64 {
	var total int64
	for _, im := range m.images {
		total += int64(math.Ceil(float64(im.Width) * float64(im.Height) * bytesPerPixel * 4 / 3))
	}
	return total
}

// maxTextureDim is the longest side of any image.
func (m *ugcModel) maxTextureDim() int {
	d := 0
	for _, im := range m.images {
		d = max(d, im.Width, im.Height)
	}
	return d
}

// ugcLoadBuilt loads glb as a scene for the fixes that edit a built model.
func ugcLoadBuilt(glb []byte) (*scenemodel.Built, error) {
	sc, err := loadCachedGLB(glb, "model.glb")
	if err != nil {
		return nil, err
	}
	return sc.Built, nil
}

// ugcEncodeBuilt writes b back to a binary glTF with its clips.
func ugcEncodeBuilt(b *scenemodel.Built) ([]byte, error) {
	clips, _ := scenefbx.ModelClips(b, 30)
	anims := make([]scenemodel.GLBAnimation, 0, len(clips))
	for _, c := range clips {
		anims = append(anims, c.Animation)
	}
	return sceneexportglb.EncodeGLBFull(b, anims)
}

// ugcGLB is a binary glTF opened for JSON edits that may append to its BIN chunk.
type ugcGLB struct {
	doc map[string]json.RawMessage
	bin []byte
}

func openUGCGLB(glb []byte) (*ugcGLB, error) {
	c, err := authorbuild.MaudUnpackGLB(glb)
	if err != nil {
		return nil, err
	}
	g := &ugcGLB{doc: c.Doc}
	for _, ch := range c.ExtraChunks {
		if ch.ChunkType == authorbuild.MaudChunkBIN {
			g.bin = ch.Data
			break
		}
	}
	return g, nil
}

// array decodes the top-level array key, nil when absent.
func (g *ugcGLB) array(key string) ([]map[string]json.RawMessage, error) {
	raw, ok := g.doc[key]
	if !ok {
		return nil, nil
	}
	var arr []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil, fmt.Errorf("%s: %w", key, err)
	}
	return arr, nil
}

func (g *ugcGLB) setArray(key string, arr []map[string]json.RawMessage) {
	g.doc[key], _ = json.Marshal(arr)
}

// appendData appends data to the BIN chunk as a new buffer view and an accessor over it, and returns the accessor's index.
func (g *ugcGLB) appendData(data []byte, componentType int, typ string, count int, minV, maxV []float64, target int) (int, error) {
	for len(g.bin)%4 != 0 {
		g.bin = append(g.bin, 0)
	}
	off := len(g.bin)
	g.bin = append(g.bin, data...)
	views, err := g.array("bufferViews")
	if err != nil {
		return 0, err
	}
	view := map[string]json.RawMessage{}
	view["buffer"], _ = json.Marshal(0)
	view["byteOffset"], _ = json.Marshal(off)
	view["byteLength"], _ = json.Marshal(len(data))
	if target != 0 {
		view["target"], _ = json.Marshal(target)
	}
	views = append(views, view)
	g.setArray("bufferViews", views)
	accs, err := g.array("accessors")
	if err != nil {
		return 0, err
	}
	acc := map[string]json.RawMessage{}
	acc["bufferView"], _ = json.Marshal(len(views) - 1)
	acc["componentType"], _ = json.Marshal(componentType)
	acc["count"], _ = json.Marshal(count)
	acc["type"], _ = json.Marshal(typ)
	if minV != nil {
		acc["min"], _ = json.Marshal(minV)
		acc["max"], _ = json.Marshal(maxV)
	}
	accs = append(accs, acc)
	g.setArray("accessors", accs)
	return len(accs) - 1, nil
}

func (g *ugcGLB) Pack() ([]byte, error) {
	for len(g.bin)%4 != 0 {
		g.bin = append(g.bin, 0)
	}
	bufs, err := g.array("buffers")
	if err != nil {
		return nil, err
	}
	if len(g.bin) > 0 {
		if len(bufs) == 0 {
			bufs = []map[string]json.RawMessage{{}}
		}
		bufs[0]["byteLength"], _ = json.Marshal(len(g.bin))
		g.setArray("buffers", bufs)
	}
	c := &authorbuild.MaudGLBContainer{Doc: g.doc}
	if len(g.bin) > 0 {
		c.ExtraChunks = []authorbuild.MaudChunk{{ChunkType: authorbuild.MaudChunkBIN, Data: g.bin}}
	}
	return authorbuild.MaudPackGLB(c)
}

// ugcRenameNodes renames nodes, and the meshes they draw when their mesh had the old name, by the map from old name to new.
func ugcRenameNodes(glb []byte, renames map[string]string) ([]byte, error) {
	if len(renames) == 0 {
		return glb, nil
	}
	g, err := openUGCGLB(glb)
	if err != nil {
		return nil, err
	}
	nodes, err := g.array("nodes")
	if err != nil {
		return nil, err
	}
	meshes, err := g.array("meshes")
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		var name string
		_ = json.Unmarshal(n["name"], &name)
		to, ok := renames[name]
		if !ok {
			continue
		}
		n["name"], _ = json.Marshal(to)
		var mi int
		if raw, ok := n["mesh"]; ok && json.Unmarshal(raw, &mi) == nil && mi >= 0 && mi < len(meshes) {
			var mname string
			_ = json.Unmarshal(meshes[mi]["name"], &mname)
			if mname == name || mname == "" {
				meshes[mi]["name"], _ = json.Marshal(to)
			}
		}
	}
	g.setArray("nodes", nodes)
	if meshes != nil {
		g.setArray("meshes", meshes)
	}
	return g.Pack()
}

// ugcRenameTargets renames morph targets by the map from old name to new.
func ugcRenameTargets(glb []byte, renames map[string]string) ([]byte, int, error) {
	g, err := openUGCGLB(glb)
	if err != nil {
		return nil, 0, err
	}
	meshes, err := g.array("meshes")
	if err != nil {
		return nil, 0, err
	}
	n := 0
	for _, mesh := range meshes {
		raw, ok := mesh["extras"]
		if !ok {
			continue
		}
		var extras map[string]json.RawMessage
		if json.Unmarshal(raw, &extras) != nil {
			continue
		}
		var names []string
		if json.Unmarshal(extras["targetNames"], &names) != nil {
			continue
		}
		changed := false
		for i, t := range names {
			if to, ok := renames[t]; ok {
				names[i] = to
				changed = true
				n++
			}
		}
		if changed {
			extras["targetNames"], _ = json.Marshal(names)
			mesh["extras"], _ = json.Marshal(extras)
		}
	}
	if n == 0 {
		return glb, 0, nil
	}
	g.setArray("meshes", meshes)
	out, err := g.Pack()
	return out, n, err
}

// float32Bytes is v as little-endian float32s.
func float32Bytes(v []float32) []byte {
	var buf bytes.Buffer
	for _, f := range v {
		_ = binary.Write(&buf, binary.LittleEndian, f)
	}
	return buf.Bytes()
}

// ugcFormat formats a number with at most two decimals, dropping trailing zeros.
func ugcFormat(v float64) string {
	s := fmt.Sprintf("%.2f", v)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" {
		return "0"
	}
	return s
}

// ugcSize is the extent of b along each axis.
func ugcSize(b math3d.AABB) [3]float64 {
	if b.Empty() {
		return [3]float64{}
	}
	return [3]float64{float64(b.Max.X - b.Min.X), float64(b.Max.Y - b.Min.Y), float64(b.Max.Z - b.Min.Z)}
}

func ugcSizeString(s [3]float64, unit string) string {
	return fmt.Sprintf("%s x %s x %s %s", ugcFormat(s[0]), ugcFormat(s[1]), ugcFormat(s[2]), unit)
}
