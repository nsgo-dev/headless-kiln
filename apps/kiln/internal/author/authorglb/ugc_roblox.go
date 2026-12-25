package authorglb

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Roblox's published specifications, the only source of the limits below (read 2026-12-18).
const (
	// Body budgets, the R15 rig, the _Geo, _Att and _OuterCage names, texture size, bounding boxes, orientation and influences.
	robloxBodySpec = "https://create.roblox.com/docs/art/characters/specifications"
	// Rigid accessory budget, single mesh, texture size and the attachment table.
	robloxAccessorySpec = "https://create.roblox.com/docs/art/accessories/specifications"
	// Layered accessory budget, single mesh, the _InnerCage and _OuterCage names and texture size.
	robloxClothingSpec = "https://create.roblox.com/docs/art/accessories/clothing-specifications"
	// The 3D Importer's formats and its Scale Unit setting, studs by default.
	robloxImporter = "https://create.roblox.com/docs/art/modeling/3d-importer"
	// 1 stud is 28 cm.
	robloxUnits = "https://create.roblox.com/docs/physics/units"
)

// robloxMetresPerStud is the length of a stud (robloxUnits).
const robloxMetresPerStud = 0.28

// Roblox triangle and texture budgets (robloxBodySpec, robloxAccessorySpec, robloxClothingSpec).
const (
	robloxHeadTriangles      = 4000
	robloxTorsoTriangles     = 1750
	robloxLimbTriangles      = 1248
	robloxBodyTriangles      = 10742
	robloxAccessoryTriangles = 4000
	robloxClothingTriangles  = 4000
	robloxMaxTextureDim      = 2048
	robloxMaxInfluences      = 4
)

// robloxBodyMin and robloxBodyMax bound a whole body, width by length by depth in studs (robloxBodySpec), read here as X by Y by Z.
var (
	robloxBodyMin = [3]float64{1.0, 4.0, 0.5}
	robloxBodyMax = [3]float64{8.0, 10.0, 4.0}
)

// robloxPart is one of the 15 R15 parts: its parent in the rig (robloxBodySpec) and the joint names, Kiln's and VRM's humanoid bones among them, that become it, first present first.
type robloxPart struct {
	Name, Parent string
	Sources      []string
}

// robloxR15 is the R15 rig under Root > HumanoidRootNode. Kiln's Neck becomes Head, since Roblox's Head joint is the base of the neck, and Kiln's own Head, Chest, shoulders, fingers, toes, eyes, jaw and chains fold into the part above them.
var robloxR15 = []robloxPart{
	{"LowerTorso", "HumanoidRootNode", []string{"LowerTorso", "Hips"}},
	{"UpperTorso", "LowerTorso", []string{"UpperTorso", "Spine", "Chest", "UpperChest"}},
	{"Head", "UpperTorso", []string{"Neck", "Head"}},
	{"LeftUpperArm", "UpperTorso", []string{"LeftUpperArm"}},
	{"LeftLowerArm", "LeftUpperArm", []string{"LeftLowerArm"}},
	{"LeftHand", "LeftLowerArm", []string{"LeftHand"}},
	{"RightUpperArm", "UpperTorso", []string{"RightUpperArm"}},
	{"RightLowerArm", "RightUpperArm", []string{"RightLowerArm"}},
	{"RightHand", "RightLowerArm", []string{"RightHand"}},
	{"LeftUpperLeg", "LowerTorso", []string{"LeftUpperLeg"}},
	{"LeftLowerLeg", "LeftUpperLeg", []string{"LeftLowerLeg"}},
	{"LeftFoot", "LeftLowerLeg", []string{"LeftFoot"}},
	{"RightUpperLeg", "LowerTorso", []string{"RightUpperLeg"}},
	{"RightLowerLeg", "RightUpperLeg", []string{"RightLowerLeg"}},
	{"RightFoot", "RightLowerLeg", []string{"RightFoot"}},
}

// The two joints above LowerTorso (robloxBodySpec).
const (
	robloxRoot     = "Root"
	robloxHumanoid = "HumanoidRootNode"
)

// robloxTriangleGroups are the body assets the triangle budgets count, each of its parts (robloxBodySpec).
var robloxTriangleGroups = []struct {
	ID     string
	Parts  []string
	Budget int
}{
	{"triangles_head", []string{"Head"}, robloxHeadTriangles},
	{"triangles_torso", []string{"UpperTorso", "LowerTorso"}, robloxTorsoTriangles},
	{"triangles_left_arm", []string{"LeftUpperArm", "LeftLowerArm", "LeftHand"}, robloxLimbTriangles},
	{"triangles_right_arm", []string{"RightUpperArm", "RightLowerArm", "RightHand"}, robloxLimbTriangles},
	{"triangles_left_leg", []string{"LeftUpperLeg", "LeftLowerLeg", "LeftFoot"}, robloxLimbTriangles},
	{"triangles_right_leg", []string{"RightUpperLeg", "RightLowerLeg", "RightFoot"}, robloxLimbTriangles},
}

// robloxBodyAttachments are the attachment objects a body carries, each a mesh named with the _Att affix in the part it belongs to (robloxBodySpec).
var robloxBodyAttachments = []struct{ Name, Part string }{
	{"FaceCenter_Att", "Head"}, {"FaceFront_Att", "Head"}, {"Hat_Att", "Head"}, {"Hair_Att", "Head"},
	{"LeftCollar_Att", "UpperTorso"}, {"RightCollar_Att", "UpperTorso"}, {"Neck_Att", "UpperTorso"}, {"BodyBack_Att", "UpperTorso"}, {"BodyFront_Att", "UpperTorso"},
	{"Root_Att", "LowerTorso"}, {"WaistFront_Att", "LowerTorso"}, {"WaistBack_Att", "LowerTorso"}, {"WaistCenter_Att", "LowerTorso"},
	{"RightShoulder_Att", "RightUpperArm"}, {"RightGrip_Att", "RightHand"},
	{"LeftShoulder_Att", "LeftUpperArm"}, {"LeftGrip_Att", "LeftHand"},
	{"RightFoot_Att", "RightFoot"}, {"LeftFoot_Att", "LeftFoot"},
}

// robloxAccessoryAttachments are the attachments of the accessory table (robloxAccessorySpec), by accessory type.
var robloxAccessoryAttachments = []struct{ Type, Names string }{
	{"hat", "HatAttachment"},
	{"hair", "HairAttachment"},
	{"back", "BodyBackAttachment"},
	{"waist", "WaistFrontAttachment WaistCenterAttachment WaistBackAttachment"},
	{"shoulder", "RightShoulderAttachment RightCollarAttachment NeckAttachment LeftCollarAttachment LeftShoulderAttachment"},
	{"face", "FaceFrontAttachment FaceCenterAttachment"},
	{"neck", "NeckAttachment"},
	{"front", "BodyFrontAttachment"},
}

// RobloxAccessoryAttachments lists the attachment names an accessory or clothing item may fit to.
func RobloxAccessoryAttachments() []string {
	var out []string
	for _, a := range robloxAccessoryAttachments {
		for _, n := range strings.Fields(a.Names) {
			if !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	return out
}

// robloxMapping resolves which joint of m becomes each R15 part: node index to part name.
func robloxMapping(m *ugcModel) map[int]string {
	out := map[int]string{}
	for _, p := range robloxR15 {
		for _, s := range p.Sources {
			j := m.jointNamed(s)
			if j < 0 {
				continue
			}
			if _, taken := out[j]; taken {
				continue
			}
			out[j] = p.Name
			break
		}
	}
	return out
}

// robloxPartOf is the R15 part node i goes with: the part of its nearest mapped ancestor or itself, or "".
func robloxPartOf(m *ugcModel, mapping map[int]string, i int) string {
	for ; i >= 0 && i < len(m.doc.Nodes); i = m.doc.Nodes[i].Parent {
		if p, ok := mapping[i]; ok {
			return p
		}
	}
	return ""
}

// robloxRigState lists the R15 parts a joint is named for, those whose joint has the wrong parent (HumanoidRootNode among them when it is not under Root), and the joints that neither are an R15 part, Root or HumanoidRootNode nor become one (mapping).
func robloxRigState(m *ugcModel, mapping map[int]string) (named []string, wrongParent []string, extra []string) {
	parentName := func(i int) string {
		if p := m.doc.Nodes[i].Parent; p >= 0 {
			return m.doc.Nodes[p].Name
		}
		return ""
	}
	for _, p := range robloxR15 {
		j := m.jointNamed(p.Name)
		if j < 0 || m.doc.Nodes[j].Name != p.Name {
			continue
		}
		named = append(named, p.Name)
		if parentName(j) != p.Parent {
			wrongParent = append(wrongParent, p.Name)
		}
	}
	if h := m.nodeNamed(robloxHumanoid); h < 0 || parentName(h) != robloxRoot {
		wrongParent = append(wrongParent, robloxHumanoid)
	}
	for _, j := range m.bones {
		n := m.doc.Nodes[j].Name
		if _, ok := mapping[j]; ok || n == robloxRoot || n == robloxHumanoid {
			continue
		}
		extra = append(extra, n)
	}
	return named, wrongParent, extra
}

// checkRoblox checks m, whose numbers are in units, as a Roblox asset of kind o.Kind.
func checkRoblox(m *ugcModel, o UGCOptions, units ugcUnits) UGCReport {
	rep := UGCReport{Platform: UGCRoblox, Kind: o.Kind}
	add := func(r UGCRule) { rep.Rules = append(rep.Rules, r) }
	mapping := robloxMapping(m)
	rigFixable := len(mapping) == len(robloxR15)

	if o.Kind == UGCAvatar || o.Kind == UGCClothing {
		named, wrong, extra := robloxRigState(m, mapping)
		r := UGCRule{ID: "r15_bones", Value: fmt.Sprintf("%d of %d", len(named), len(robloxR15)), Limit: "15 R15 joints", Source: robloxBodySpec}
		if len(named) == len(robloxR15) {
			r.Status = UGCPass
		} else {
			r.Status, r.Fixable = UGCFail, rigFixable
			var missing, maps []string
			for _, p := range robloxR15 {
				if !slices.Contains(named, p.Name) {
					missing = append(missing, p.Name)
				}
			}
			for _, j := range m.bones {
				if p, ok := mapping[j]; ok && m.doc.Nodes[j].Name != p {
					maps = append(maps, m.doc.Nodes[j].Name+" -> "+p)
				}
			}
			r.Message = "no joint named " + strings.Join(missing, ", ")
			if rigFixable {
				r.Message += "; the fix renames " + strings.Join(maps, ", ")
			} else {
				r.Message += "; kiln maps Kiln and VRM humanoid names (Hips, Spine, Neck, LeftUpperArm...) and found too few"
			}
		}
		add(r)
		h := UGCRule{ID: "r15_hierarchy", Limit: "Root > HumanoidRootNode > LowerTorso > ...", Source: robloxBodySpec}
		if len(named) == len(robloxR15) && len(wrong) == 0 {
			h.Status, h.Value = UGCPass, "R15"
		} else {
			h.Status, h.Fixable = UGCFail, rigFixable
			h.Value = fmt.Sprintf("%d misplaced", len(wrong)+len(robloxR15)-len(named))
			if len(wrong) > 0 {
				h.Message = "wrong parent: " + strings.Join(wrong, ", ")
			}
		}
		add(h)
		e := UGCRule{ID: "extra_bones", Value: fmt.Sprint(len(extra)), Limit: "R15 joints only", Source: robloxBodySpec,
			Unconfirmed: "the spec allows up to 37 optional bones with fixed names it does not list on the page, so the fix folds every other joint into its R15 part"}
		if len(extra) == 0 {
			e.Status = UGCPass
		} else {
			e.Status, e.Fixable = UGCWarn, rigFixable
			e.Message = "folded into their R15 part by the fix: " + strings.Join(extra, ", ")
		}
		add(e)
	}

	if o.Kind == UGCAvatar {
		var missingAtt []string
		for _, a := range robloxBodyAttachments {
			if i := m.nodeNamed(a.Name); i < 0 || m.doc.Nodes[i].Mesh < 0 {
				missingAtt = append(missingAtt, a.Name)
			}
		}
		r := UGCRule{ID: "attachments", Value: fmt.Sprintf("%d of %d", len(robloxBodyAttachments)-len(missingAtt), len(robloxBodyAttachments)), Limit: "19 _Att meshes", Source: robloxBodySpec,
			Unconfirmed: "the spec groups each attachment under its part without placing it; kiln parents it to the part's joint at the surface point its name suggests"}
		if len(missingAtt) == 0 {
			r.Status = UGCPass
		} else {
			r.Status, r.Fixable = UGCFail, rigFixable
			r.Message = "missing " + strings.Join(missingAtt, ", ")
		}
		add(r)
		var geo, cages []string
		for _, p := range robloxR15 {
			if i := m.nodeNamed(p.Name + "_Geo"); i < 0 || m.doc.Nodes[i].Mesh < 0 {
				geo = append(geo, p.Name+"_Geo")
			}
			if i := m.nodeNamed(p.Name + "_OuterCage"); i < 0 || m.doc.Nodes[i].Mesh < 0 {
				cages = append(cages, p.Name+"_OuterCage")
			}
		}
		g := UGCRule{ID: "body_meshes", Value: fmt.Sprintf("%d of %d", len(robloxR15)-len(geo), len(robloxR15)), Limit: "15 <Part>_Geo meshes", Source: robloxBodySpec}
		if len(geo) == 0 {
			g.Status = UGCPass
		} else {
			g.Status = UGCFail
			g.Message = "kiln does not split a skinned body into its parts; missing " + strings.Join(geo, ", ")
		}
		add(g)
		c := UGCRule{ID: "outer_cages", Value: fmt.Sprintf("%d of %d", len(robloxR15)-len(cages), len(robloxR15)), Limit: "15 <Part>_OuterCage meshes", Source: robloxBodySpec}
		if len(cages) == 0 {
			c.Status = UGCPass
		} else {
			c.Status = UGCFail
			c.Message = "kiln does not make cages; missing " + strings.Join(cages, ", ")
		}
		add(c)
		counts := map[string]int{}
		for _, owner := range m.triOwner {
			counts[robloxPartOf(m, mapping, owner)]++
		}
		for _, g := range robloxTriangleGroups {
			n := 0
			for _, p := range g.Parts {
				n += counts[p]
			}
			add(ugcLimitRule(g.ID, n, g.Budget, robloxBodySpec, "triangles weighted most to "+strings.Join(g.Parts, ", ")+"; reduce them with kiln budgetfit or kiln mesh -decimate"))
		}
		add(ugcLimitRule("triangles_total", m.triangles, robloxBodyTriangles, robloxBodySpec, "reduce them with kiln budgetfit or kiln mesh -decimate"))
	}

	if o.Kind == UGCAccessory {
		add(ugcLimitRule("triangles", m.triangles, robloxAccessoryTriangles, robloxAccessorySpec, "reduce them with kiln budgetfit or kiln mesh -decimate"))
		add(robloxSingleMesh(len(m.meshNodes), robloxAccessorySpec))
	}

	if o.Kind == UGCClothing {
		render, inner, outer := robloxClothingParts(m)
		tris := 0
		for _, ni := range render {
			tris += ugcNodeTriangles(m.doc, ni)
		}
		add(ugcLimitRule("triangles", tris, robloxClothingTriangles, robloxClothingSpec, "the render mesh's; reduce them with kiln budgetfit or kiln mesh -decimate"))
		add(robloxSingleMesh(len(render), robloxClothingSpec))
		name := "<model>"
		if len(render) == 1 {
			name = m.doc.Nodes[render[0]].Name
		}
		r := UGCRule{ID: "cages", Limit: name + "_InnerCage, " + name + "_OuterCage", Source: robloxClothingSpec}
		wantIn, wantOut := name+"_InnerCage", name+"_OuterCage"
		okIn := inner >= 0 && m.doc.Nodes[inner].Name == wantIn
		okOut := outer >= 0 && m.doc.Nodes[outer].Name == wantOut
		switch {
		case okIn && okOut:
			r.Status, r.Value = UGCPass, "both"
		case inner >= 0 && outer >= 0 && len(render) == 1:
			r.Status, r.Fixable, r.Value = UGCFail, true, m.doc.Nodes[inner].Name+", "+m.doc.Nodes[outer].Name
			r.Message = "the fix renames the cages"
		default:
			r.Status = UGCFail
			r.Message = "kiln does not make cages; model an inner and an outer cage from Roblox's templates"
			if inner >= 0 || outer >= 0 {
				r.Message = "found only one cage, or several render meshes; " + r.Message
			}
		}
		add(r)
		if inner >= 0 && outer >= 0 {
			vi, vo := ugcNodeVertices(m.doc, inner), ugcNodeVertices(m.doc, outer)
			c := UGCRule{ID: "cage_vertices", Value: fmt.Sprintf("%d inner, %d outer", vi, vo), Limit: "equal", Source: robloxClothingSpec,
				Unconfirmed: "the spec says the cages' vertices and UVs must not be deleted; kiln reads that as the outer cage keeping the inner cage's vertex count"}
			if vi == vo {
				c.Status = UGCPass
			} else {
				c.Status, c.Message = UGCFail, "the outer cage must keep every vertex of the inner cage"
			}
			add(c)
		}
	}

	if o.Kind != UGCAvatar {
		add(UGCRule{ID: "attachment", Status: UGCPass, Value: o.Attachment, Source: robloxAccessorySpec,
			Message: "Studio's Accessory Fitting Tool adds it; the Importer does not import attachments for rigid accessories"})
	}

	tex := UGCRule{ID: "texture_size", Value: fmt.Sprintf("%dpx", m.maxTextureDim()), Limit: fmt.Sprintf("%dpx", robloxMaxTextureDim), Source: robloxBodySpec}
	if m.maxTextureDim() <= robloxMaxTextureDim {
		tex.Status = UGCPass
	} else {
		tex.Status, tex.Fixable, tex.Message = UGCFail, true, "the fix downscales the larger textures"
	}
	add(tex)
	inf := UGCRule{ID: "influences", Value: fmt.Sprint(m.budget.MaxInfluences), Limit: fmt.Sprint(robloxMaxInfluences), Source: robloxBodySpec}
	if m.budget.MaxInfluences <= robloxMaxInfluences {
		inf.Status = UGCPass
	} else {
		inf.Status, inf.Fixable, inf.Message = UGCFail, true, "the fix keeps each vertex's four strongest"
	}
	add(inf)

	u := UGCRule{ID: "units", Limit: "studs", Source: robloxImporter,
		Unconfirmed: "a .glb declares no unit, so kiln writes studs (1 stud = 0.28 m, " + robloxUnits + ") for the Importer's default Scale Unit, and records that in the asset's extras as kilnUnit"}
	if units == ugcStuds {
		u.Status, u.Value = UGCPass, "studs"
	} else {
		u.Status, u.Value, u.Fixable = UGCWarn, "metres", true
		u.Message = "the fix scales the model from metres to studs"
	}
	add(u)

	if o.Kind == UGCAvatar {
		perStud := 1.0
		if units == ugcMetres {
			perStud = 1 / robloxMetresPerStud
		}
		size := ugcSize(m.bounds)
		for i := range size {
			size[i] *= perStud
		}
		s := UGCRule{ID: "size", Value: ugcSizeString(size, "studs"), Limit: ugcSizeString(robloxBodyMin, "") + "to " + ugcSizeString(robloxBodyMax, "studs"), Source: robloxBodySpec,
			Unconfirmed: "kiln reads the spec's width, length and depth as X, Y and Z"}
		s.Status = UGCPass
		for i := range size {
			if size[i] < robloxBodyMin[i] || size[i] > robloxBodyMax[i] {
				s.Status, s.Message = UGCFail, "scale the model in a modelling tool or with kiln pivot -scale"
			}
		}
		add(s)
		add(ugcFacingRule(m, robloxBodySpec))
	}
	finishUGC(&rep)
	return rep
}

// ugcLimitRule is a rule that n stays at or below limit.
func ugcLimitRule(id string, n, limit int, source, fix string) UGCRule {
	r := UGCRule{ID: id, Value: fmt.Sprint(n), Limit: fmt.Sprint(limit), Source: source, Status: UGCPass}
	if n > limit {
		r.Status, r.Message = UGCFail, fix
	}
	return r
}

func robloxSingleMesh(n int, source string) UGCRule {
	r := UGCRule{ID: "single_mesh", Value: fmt.Sprint(n), Limit: "1", Source: source, Status: UGCPass}
	if n != 1 {
		r.Status, r.Message = UGCFail, "join the parts into one mesh"
	}
	return r
}

// ugcFacingRule checks the model stands along +Y facing +Z: its head above its hips and its left arm toward +X.
func ugcFacingRule(m *ugcModel, source string) UGCRule {
	r := UGCRule{ID: "facing", Limit: "+Y up, facing +Z", Source: source, Status: UGCPass, Value: "+Y up, facing +Z"}
	hips, head := ugcFirstJoint(m, "LowerTorso", "Hips"), ugcFirstJoint(m, "Head", "Neck")
	la, ra := ugcFirstJoint(m, "LeftUpperArm"), ugcFirstJoint(m, "RightUpperArm")
	if hips < 0 || head < 0 || la < 0 || ra < 0 {
		r.Status, r.Value, r.Message = UGCWarn, "unknown", "no humanoid joints to tell the facing by"
		return r
	}
	up := m.worldPos(head).Sub(m.worldPos(hips))
	if up.Y <= 0 || float64(up.Y) < 0.9*float64(up.Len()) {
		r.Status, r.Value, r.Message = UGCFail, "not upright", "stand the model along +Y; kiln rig -up turns it"
		return r
	}
	if m.worldPos(la).X <= m.worldPos(ra).X {
		r.Status, r.Value, r.Message = UGCFail, "facing -Z", "turn the model to face +Z; kiln rig -front turns it"
	}
	return r
}

// ugcFirstJoint is the first of names a skin joint of m has, or -1.
func ugcFirstJoint(m *ugcModel, names ...string) int {
	for _, n := range names {
		if j := m.jointNamed(n); j >= 0 {
			return j
		}
	}
	return -1
}

// robloxClothingParts splits the mesh nodes of a layered accessory into its render meshes and its inner and outer cage, by name: any name with "cage" and "inner" or "outer" in it.
func robloxClothingParts(m *ugcModel) (render []int, inner, outer int) {
	inner, outer = -1, -1
	for _, ni := range m.meshNodes {
		n := strings.ToLower(m.doc.Nodes[ni].Name)
		switch {
		case strings.Contains(n, "cage") && strings.Contains(n, "inner") && inner < 0:
			inner = ni
		case strings.Contains(n, "cage") && strings.Contains(n, "outer") && outer < 0:
			outer = ni
		case strings.Contains(n, "cage"):
		default:
			render = append(render, ni)
		}
	}
	return render, inner, outer
}

func ugcNodeTriangles(doc *gltf.Document, ni int) int {
	n := 0
	for _, p := range doc.Meshes[doc.Nodes[ni].Mesh].Primitives {
		if p.Mode != gltf.ModeTriangles {
			continue
		}
		if len(p.Indices) > 0 {
			n += len(p.Indices) / 3
		} else {
			n += len(p.Positions) / 3
		}
	}
	return n
}

func ugcNodeVertices(doc *gltf.Document, ni int) int {
	n := 0
	for _, p := range doc.Meshes[doc.Nodes[ni].Mesh].Primitives {
		n += len(p.Positions)
	}
	return n
}

// fixRoblox applies the Roblox fixes to glb.
func fixRoblox(glb []byte, o UGCOptions) ([]byte, UGCFixReport, error) {
	var fr UGCFixReport
	m, err := measureUGC(glb)
	if err != nil {
		return nil, fr, err
	}
	units := m.units()
	fr.Before = checkRoblox(m, o, units)
	failing := func(id string) bool {
		for _, r := range fr.Before.Rules {
			if r.ID == id && r.Status != UGCPass && r.Fixable {
				return true
			}
		}
		return false
	}
	out := glb
	if o.Kind != UGCAccessory && (failing("r15_bones") || failing("r15_hierarchy") || failing("extra_bones")) {
		if out, err = robloxFixRig(out, m, &fr); err != nil {
			return nil, fr, err
		}
	}
	if o.Kind == UGCAvatar && failing("attachments") {
		if out, err = robloxAddAttachments(out, &fr); err != nil {
			return nil, fr, err
		}
	}
	if o.Kind == UGCClothing && failing("cages") {
		render, inner, outer := robloxClothingParts(m)
		name := m.doc.Nodes[render[0]].Name
		renames := map[string]string{m.doc.Nodes[inner].Name: name + "_InnerCage", m.doc.Nodes[outer].Name: name + "_OuterCage"}
		if out, err = ugcRenameNodes(out, renames); err != nil {
			return nil, fr, err
		}
		fr.Applied = append(fr.Applied, fmt.Sprintf("named the cages %s_InnerCage and %s_OuterCage", name, name))
	}
	if failing("texture_size") {
		if out, _, _, _, err = scenecore7.CompactGLBTextures(out, scenecore4.TextureCompactOptions{MaxSize: robloxMaxTextureDim, Format: scenecore2.TextureFormatKeep}); err != nil {
			return nil, fr, err
		}
		fr.Applied = append(fr.Applied, fmt.Sprintf("downscaled textures to at most %dpx", robloxMaxTextureDim))
	}
	if failing("influences") {
		if out, _, err = animconstraints.PruneSkinWeightsGLB(out, animconstraints.SkinPruneOptions{MaxInfluences: robloxMaxInfluences, WeightFormat: animconstraints.SkinWeightFloat}); err != nil {
			return nil, fr, err
		}
		fr.Applied = append(fr.Applied, "kept each vertex's four strongest influences")
	}
	if units == ugcMetres {
		if out, _, err = scenecore8.RescaleRig(out, scenecore1.RescaleRigOptions{Scale: 1 / robloxMetresPerStud}); err != nil {
			return nil, fr, err
		}
		fr.Applied = append(fr.Applied, "scaled from metres to studs (1 stud = 0.28 m)")
	}
	// The joint edits each append buffers and leave the old ones behind; writing the model again drops them.
	b, err := ugcLoadBuilt(out)
	if err != nil {
		return nil, fr, err
	}
	if out, err = ugcEncodeBuilt(b); err != nil {
		return nil, fr, err
	}
	if out, err = ugcMarkStuds(out); err != nil {
		return nil, fr, err
	}
	after, err := measureUGC(out)
	if err != nil {
		return nil, fr, err
	}
	fr.After = checkRoblox(after, o, after.units())
	return out, fr, nil
}

// robloxFixRig folds every joint that is not an R15 part into its parent, renames the rest to their parts and puts Root and HumanoidRootNode above LowerTorso. VRM extensions, whose node indices the edits would leave stale, are dropped.
func robloxFixRig(glb []byte, m *ugcModel, fr *UGCFixReport) ([]byte, error) {
	out, err := ugcDropExtensions(glb, "VRMC_")
	if err != nil {
		return nil, err
	}
	mapping := robloxMapping(m)
	depth := func(i int) int {
		d := 0
		for p := m.doc.Nodes[i].Parent; p >= 0; p = m.doc.Nodes[p].Parent {
			d++
		}
		return d
	}
	var drop []int
	for _, j := range m.bones {
		n := m.doc.Nodes[j].Name
		if _, keep := mapping[j]; keep || n == robloxRoot || n == robloxHumanoid {
			continue
		}
		drop = append(drop, j)
	}
	// Deepest first, so each joint's weights reach the nearest kept ancestor in one hop.
	slices.SortStableFunc(drop, func(a, b int) int { return depth(b) - depth(a) })
	for _, j := range drop {
		name := m.doc.Nodes[j].Name
		if out, _, err = scenecore8.DeleteBone(out, scenecore1.DeleteBoneOptions{Name: name}); err != nil {
			return nil, fmt.Errorf("fold %s: %w", name, err)
		}
		fr.Folded = append(fr.Folded, name)
	}
	renames := map[string]string{}
	for j, p := range mapping {
		if n := m.doc.Nodes[j].Name; n != p {
			renames[n] = p
		}
	}
	if len(renames) > 0 {
		if out, _, err = scenelod.RenameBones(out, scenelod.BoneRenameOptions{Map: renames}); err != nil {
			return nil, err
		}
		fr.Renamed = renames
	}
	if len(fr.Folded) > 0 {
		fr.Applied = append(fr.Applied, fmt.Sprintf("folded %d joints into their R15 parts", len(fr.Folded)))
	}
	if len(renames) > 0 {
		fr.Applied = append(fr.Applied, fmt.Sprintf("renamed %d joints to R15", len(renames)))
	}
	mm, err := measureUGC(out)
	if err != nil {
		return nil, err
	}
	if mm.nodeNamed(robloxRoot) < 0 && mm.nodeNamed(robloxHumanoid) < 0 {
		if out, err = robloxInsertRoot(out, mm); err != nil {
			return nil, err
		}
		fr.Added = append(fr.Added, robloxRoot, robloxHumanoid)
		fr.Applied = append(fr.Applied, "added Root and HumanoidRootNode above LowerTorso")
	}
	return out, nil
}

// ugcDropExtensions removes the root extensions whose names start with prefix.
func ugcDropExtensions(glb []byte, prefix string) ([]byte, error) {
	g, err := openUGCGLB(glb)
	if err != nil {
		return nil, err
	}
	changed := false
	if raw, ok := g.doc["extensions"]; ok {
		var exts map[string]json.RawMessage
		if json.Unmarshal(raw, &exts) == nil {
			for k := range exts {
				if strings.HasPrefix(k, prefix) {
					delete(exts, k)
					changed = true
				}
			}
			if len(exts) == 0 {
				delete(g.doc, "extensions")
			} else {
				g.doc["extensions"], _ = json.Marshal(exts)
			}
		}
	}
	for _, key := range []string{"extensionsUsed", "extensionsRequired"} {
		var names []string
		if json.Unmarshal(g.doc[key], &names) != nil {
			continue
		}
		kept := slices.DeleteFunc(slices.Clone(names), func(n string) bool { return strings.HasPrefix(n, prefix) })
		if len(kept) == len(names) {
			continue
		}
		changed = true
		if len(kept) == 0 {
			delete(g.doc, key)
		} else {
			g.doc[key], _ = json.Marshal(kept)
		}
	}
	if !changed {
		return glb, nil
	}
	return g.Pack()
}

// robloxInsertRoot puts Root and HumanoidRootNode, with identity transforms, between LowerTorso and its parent, and binds both in every skin LowerTorso is in, so the importer reads them as joints.
func robloxInsertRoot(glb []byte, m *ugcModel) ([]byte, error) {
	lt := m.jointNamed("LowerTorso")
	if lt < 0 {
		return nil, fmt.Errorf("no LowerTorso joint")
	}
	g, err := openUGCGLB(glb)
	if err != nil {
		return nil, err
	}
	nodes, err := g.array("nodes")
	if err != nil {
		return nil, err
	}
	root, hrn := len(nodes), len(nodes)+1
	mk := func(name string, child int) map[string]json.RawMessage {
		n := map[string]json.RawMessage{}
		n["name"], _ = json.Marshal(name)
		n["children"], _ = json.Marshal([]int{child})
		return n
	}
	nodes = append(nodes, mk(robloxRoot, hrn), mk(robloxHumanoid, lt))
	parent := m.doc.Nodes[lt].Parent
	parentWorld := math3d.Mat4Identity()
	if parent >= 0 {
		parentWorld = m.doc.Nodes[parent].WorldMatrix
		var kids []int
		_ = json.Unmarshal(nodes[parent]["children"], &kids)
		for i, k := range kids {
			if k == lt {
				kids[i] = root
			}
		}
		nodes[parent]["children"], _ = json.Marshal(kids)
	} else {
		scenes, err := g.array("scenes")
		if err != nil {
			return nil, err
		}
		for _, s := range scenes {
			var roots []int
			_ = json.Unmarshal(s["nodes"], &roots)
			for i, r := range roots {
				if r == lt {
					roots[i] = root
				}
			}
			s["nodes"], _ = json.Marshal(roots)
		}
		g.setArray("scenes", scenes)
	}
	g.setArray("nodes", nodes)
	inv, ok := parentWorld.Inverse()
	if !ok {
		return nil, fmt.Errorf("LowerTorso's parent has no inverse")
	}
	skins, err := g.array("skins")
	if err != nil {
		return nil, err
	}
	for si, s := range skins {
		sk := m.doc.Skins[si]
		if !slices.Contains(sk.Joints, lt) {
			continue
		}
		joints := append(slices.Clone(sk.Joints), root, hrn)
		ibms := slices.Clone(sk.InverseBindMatrices)
		for len(ibms) < len(sk.Joints) {
			ibms = append(ibms, math3d.Mat4Identity())
		}
		ibms = append(ibms, inv, inv)
		flat := make([]float32, 0, 16*len(ibms))
		for _, mat := range ibms {
			flat = append(flat, mat[:]...)
		}
		acc, err := g.appendData(float32Bytes(flat), 5126, "MAT4", len(ibms), nil, nil, 0)
		if err != nil {
			return nil, err
		}
		s["joints"], _ = json.Marshal(joints)
		s["inverseBindMatrices"], _ = json.Marshal(acc)
		s["skeleton"], _ = json.Marshal(root)
	}
	g.setArray("skins", skins)
	return g.Pack()
}

// robloxAddAttachments adds the 19 body attachments as small cube meshes under their parts' joints, each at the point of its part its name suggests, turned to the world's axes.
func robloxAddAttachments(glb []byte, fr *UGCFixReport) ([]byte, error) {
	m, err := measureUGC(glb)
	if err != nil {
		return nil, err
	}
	mapping := robloxMapping(m)
	boxes := map[string]math3d.AABB{}
	for i, v := range m.verts {
		p := robloxPartOf(m, mapping, m.owner[i])
		b, ok := boxes[p]
		if !ok {
			b = math3d.AABBEmpty()
		}
		boxes[p] = b.ExpandPoint(v)
	}
	joint := func(part string) math3d.Vec3 {
		if j := m.jointNamed(part); j >= 0 {
			return m.worldPos(j)
		}
		return math3d.Vec3{}
	}
	box := func(part string) math3d.AABB {
		if b, ok := boxes[part]; ok && !b.Empty() {
			return b
		}
		p := joint(part)
		return math3d.AABB{Min: p, Max: p}
	}
	head, upper, lower := box("Head"), box("UpperTorso"), box("LowerTorso")
	hc, uc, lc := head.Center(), upper.Center(), lower.Center()
	neck := joint("Head")
	collar := func(arm string) math3d.Vec3 {
		a := joint(arm)
		return math3d.Vec3{X: (neck.X + a.X) / 2, Y: upper.Max.Y, Z: uc.Z}
	}
	shoulder := func(arm string) math3d.Vec3 {
		a := joint(arm)
		return math3d.Vec3{X: a.X, Y: box(arm).Max.Y, Z: a.Z}
	}
	foot := func(part string) math3d.Vec3 {
		b := box(part)
		c := b.Center()
		return math3d.Vec3{X: c.X, Y: b.Min.Y, Z: c.Z}
	}
	at := map[string]math3d.Vec3{
		"FaceCenter_Att":    hc,
		"FaceFront_Att":     {X: hc.X, Y: hc.Y, Z: head.Max.Z},
		"Hat_Att":           {X: hc.X, Y: head.Max.Y, Z: hc.Z},
		"Hair_Att":          {X: hc.X, Y: head.Max.Y, Z: hc.Z},
		"LeftCollar_Att":    collar("LeftUpperArm"),
		"RightCollar_Att":   collar("RightUpperArm"),
		"Neck_Att":          neck,
		"BodyBack_Att":      {X: uc.X, Y: uc.Y, Z: upper.Min.Z},
		"BodyFront_Att":     {X: uc.X, Y: uc.Y, Z: upper.Max.Z},
		"Root_Att":          joint("LowerTorso"),
		"WaistFront_Att":    {X: lc.X, Y: lc.Y, Z: lower.Max.Z},
		"WaistBack_Att":     {X: lc.X, Y: lc.Y, Z: lower.Min.Z},
		"WaistCenter_Att":   lc,
		"RightShoulder_Att": shoulder("RightUpperArm"),
		"RightGrip_Att":     box("RightHand").Center(),
		"LeftShoulder_Att":  shoulder("LeftUpperArm"),
		"LeftGrip_Att":      box("LeftHand").Center(),
		"RightFoot_Att":     foot("RightFoot"),
		"LeftFoot_Att":      foot("LeftFoot"),
	}

	g, err := openUGCGLB(glb)
	if err != nil {
		return nil, err
	}
	// One shared cube, 2 cm across, for every attachment.
	const h = 0.01
	var pos []float32
	for _, c := range [8][3]float32{{-h, -h, -h}, {h, -h, -h}, {h, h, -h}, {-h, h, -h}, {-h, -h, h}, {h, -h, h}, {h, h, h}, {-h, h, h}} {
		pos = append(pos, c[:]...)
	}
	idx := []uint16{0, 2, 1, 0, 3, 2, 4, 5, 6, 4, 6, 7, 0, 1, 5, 0, 5, 4, 3, 7, 6, 3, 6, 2, 0, 4, 7, 0, 7, 3, 1, 2, 6, 1, 6, 5}
	posAcc, err := g.appendData(float32Bytes(pos), 5126, "VEC3", 8, []float64{-h, -h, -h}, []float64{h, h, h}, 34962)
	if err != nil {
		return nil, err
	}
	ib := make([]byte, 0, 2*len(idx))
	for _, i := range idx {
		ib = append(ib, byte(i), byte(i>>8))
	}
	idxAcc, err := g.appendData(ib, 5123, "SCALAR", len(idx), nil, nil, 34963)
	if err != nil {
		return nil, err
	}
	meshes, err := g.array("meshes")
	if err != nil {
		return nil, err
	}
	mesh := map[string]json.RawMessage{}
	mesh["name"], _ = json.Marshal("Attachment")
	mesh["primitives"], _ = json.Marshal([]map[string]any{{"attributes": map[string]int{"POSITION": posAcc}, "indices": idxAcc}})
	meshes = append(meshes, mesh)
	meshIdx := len(meshes) - 1
	g.setArray("meshes", meshes)
	nodes, err := g.array("nodes")
	if err != nil {
		return nil, err
	}
	added := 0
	for _, a := range robloxBodyAttachments {
		if i := m.nodeNamed(a.Name); i >= 0 {
			continue
		}
		parent := m.jointNamed(a.Part)
		if parent < 0 {
			return nil, fmt.Errorf("no %s joint for %s", a.Part, a.Name)
		}
		inv, ok := m.doc.Nodes[parent].WorldMatrix.Inverse()
		if !ok {
			return nil, fmt.Errorf("joint %s has no inverse", a.Part)
		}
		local := inv.Mul(math3d.Translate(at[a.Name]))
		t, r, s, ok := local.Decompose()
		if !ok {
			return nil, fmt.Errorf("attachment %s: joint %s's transform does not decompose", a.Name, a.Part)
		}
		n := map[string]json.RawMessage{}
		n["name"], _ = json.Marshal(a.Name)
		n["mesh"], _ = json.Marshal(meshIdx)
		n["translation"], _ = json.Marshal([]float32{t.X, t.Y, t.Z})
		n["rotation"], _ = json.Marshal([]float32{r.X, r.Y, r.Z, r.W})
		n["scale"], _ = json.Marshal([]float32{s.X, s.Y, s.Z})
		nodes = append(nodes, n)
		var kids []int
		_ = json.Unmarshal(nodes[parent]["children"], &kids)
		nodes[parent]["children"], _ = json.Marshal(append(kids, len(nodes)-1))
		fr.Added = append(fr.Added, a.Name)
		added++
	}
	g.setArray("nodes", nodes)
	fr.Applied = append(fr.Applied, fmt.Sprintf("added %d _Att attachment meshes", added))
	return g.Pack()
}
