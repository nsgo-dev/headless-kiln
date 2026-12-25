package authorglb

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// VRChat's creator documentation, the only source of the limits below (read 2026-12-18).
const (
	// The Performance Ranks' limits per platform, and how the worst stat sets the rank.
	vrchatRanks = "https://creators.vrchat.com/avatars/avatar-performance-ranking-system/"
	// The humanoid bones, their hierarchy and the eye bones' axes.
	vrchatRig = "https://creators.vrchat.com/avatars/rig-requirements/"
	// The 15 Oculus visemes, sil to ou.
	vrchatVisemes = "https://creators.vrchat.com/avatars/animator-parameters/"
	// An avatar works best 0.5 to 5 m tall.
	vrchatFirstAvatar = "https://creators.vrchat.com/avatars/creating-your-first-avatar/"
)

// The VRChat platforms whose ranks differ: PC, and mobile (Android, iOS and Meta Quest).
const (
	VRChatPC     = "pc"
	VRChatMobile = "mobile"
)

// VRChat's performance ranks, best first.
const (
	VRChatExcellent = "Excellent"
	VRChatGood      = "Good"
	VRChatMedium    = "Medium"
	VRChatPoor      = "Poor"
	VRChatVeryPoor  = "VeryPoor"
)

var vrchatRankNames = []string{VRChatExcellent, VRChatGood, VRChatMedium, VRChatPoor, VRChatVeryPoor}

// vrchatRankIndex is the index of the rank named name, ignoring case and spaces, or -1.
func vrchatRankIndex(name string) int {
	name = strings.ReplaceAll(strings.ToLower(name), " ", "")
	for i, r := range vrchatRankNames {
		if strings.ToLower(r) == name {
			return i
		}
	}
	return -1
}

// vrchatLimits are the Excellent, Good, Medium and Poor limits of each stat kiln can read from a model file (vrchatRanks); above Poor is Very Poor. Texture memory is in MB.
var vrchatLimits = []struct {
	Stat        string
	PC, Mobile  [4]float64
	Unconfirmed string
}{
	{Stat: "triangles", PC: [4]float64{32000, 70000, 70000, 70000}, Mobile: [4]float64{7500, 10000, 15000, 20000}},
	{Stat: "textureMemoryMB", PC: [4]float64{40, 75, 110, 150}, Mobile: [4]float64{10, 18, 25, 40},
		Unconfirmed: "VRChat measures the textures as Unity compresses them; kiln estimates 1 byte a pixel (BC7, DXT5 or ASTC 4x4) with mipmaps, and reads MB as MiB"},
	{Stat: "skinnedMeshes", PC: [4]float64{1, 2, 8, 16}, Mobile: [4]float64{1, 1, 2, 2}},
	{Stat: "basicMeshes", PC: [4]float64{4, 8, 16, 24}, Mobile: [4]float64{1, 1, 2, 2}},
	{Stat: "materialSlots", PC: [4]float64{4, 8, 16, 32}, Mobile: [4]float64{1, 1, 2, 4}},
	{Stat: "bones", PC: [4]float64{75, 150, 256, 400}, Mobile: [4]float64{75, 90, 150, 150}},
}

// vrchatBounds are the Excellent, Good, Medium and Poor bounds in metres, the same on every platform (vrchatRanks).
var vrchatBounds = [4][3]float64{{2.5, 2.5, 2.5}, {4, 4, 4}, {5, 6, 5}, {5, 6, 5}}

// vrchatUnmeasured are the ranked stats of Unity components a model file does not carry.
var vrchatUnmeasured = []string{"PhysBones", "contacts", "constraints", "animators", "lights", "particle systems", "trail and line renderers", "cloths", "physics colliders and rigidbodies", "audio sources", "raycasts", "face tracking operations", "forwarded parameters"}

// vrchatBytesPerPixel is the texture memory estimate's bytes per pixel.
const vrchatBytesPerPixel = 1.0

// VRChatStat is one ranked stat and the rank it reaches on each platform.
type VRChatStat struct {
	Stat   string `json:"stat"`
	Value  string `json:"value"`
	PC     string `json:"pc"`
	Mobile string `json:"mobile"`
	// Estimated marks a value kiln estimates rather than measures.
	Estimated bool `json:"estimated,omitempty"`
}

// VRChatRanks are a VRChat avatar's performance ranks, each the worst of its stats' (vrchatRanks).
type VRChatRanks struct {
	PC         string       `json:"pc"`
	Mobile     string       `json:"mobile"`
	Stats      []VRChatStat `json:"stats"`
	Unmeasured []string     `json:"unmeasured"`
}

// vrchatRank is the rank index value reaches against limits: the first limit it stays within, else Very Poor.
func vrchatRank(limits [4]float64, value float64) int {
	for i, l := range limits {
		if value <= l {
			return i
		}
	}
	return 4
}

// vrchatBoundsRank is the rank index of a box of size: the first bounds it fits within on every axis.
func vrchatBoundsRank(size [3]float64) int {
	for i, b := range vrchatBounds {
		if size[0] <= b[0] && size[1] <= b[1] && size[2] <= b[2] {
			return i
		}
	}
	return 4
}

// vrchatStats are m's ranked stats, in vrchatLimits order then bounds.
func vrchatStats(m *ugcModel) map[string]float64 {
	return map[string]float64{
		"triangles":       float64(m.triangles),
		"textureMemoryMB": float64(m.textureBytes(vrchatBytesPerPixel)) / (1024 * 1024),
		"skinnedMeshes":   float64(m.skinned),
		"basicMeshes":     float64(m.basic),
		"materialSlots":   float64(m.slots),
		"bones":           float64(len(m.bones)),
	}
}

// rankVRChat ranks m on PC and mobile.
func rankVRChat(m *ugcModel) *VRChatRanks {
	r := &VRChatRanks{Unmeasured: vrchatUnmeasured}
	stats := vrchatStats(m)
	pc, mobile := 0, 0
	for _, l := range vrchatLimits {
		v := stats[l.Stat]
		p, mo := vrchatRank(l.PC, v), vrchatRank(l.Mobile, v)
		pc, mobile = max(pc, p), max(mobile, mo)
		r.Stats = append(r.Stats, VRChatStat{Stat: l.Stat, Value: ugcFormat(v), PC: vrchatRankNames[p], Mobile: vrchatRankNames[mo], Estimated: l.Unconfirmed != ""})
	}
	size := ugcSize(m.bounds)
	b := vrchatBoundsRank(size)
	pc, mobile = max(pc, b), max(mobile, b)
	r.Stats = append(r.Stats, VRChatStat{Stat: "bounds", Value: ugcSizeString(size, "m"), PC: vrchatRankNames[b], Mobile: vrchatRankNames[b]})
	r.PC, r.Mobile = vrchatRankNames[pc], vrchatRankNames[mobile]
	return r
}

// vrchatRequiredBones are the humanoid bones VRChat needs mapped (vrchatRig), by Kiln's and Unity's humanoid names.
var vrchatRequiredBones = []string{
	"Hips", "Spine", "Chest", "Neck", "Head", "LeftShoulder", "RightShoulder",
	"LeftUpperArm", "LeftLowerArm", "LeftHand", "RightUpperArm", "RightLowerArm", "RightHand",
	"LeftUpperLeg", "LeftLowerLeg", "LeftFoot", "RightUpperLeg", "RightLowerLeg", "RightFoot",
}

// VRChatVisemes are the 15 Oculus visemes in VRChat's order (vrchatVisemes).
var VRChatVisemes = []string{"sil", "pp", "ff", "th", "dd", "kk", "ch", "ss", "nn", "rr", "aa", "e", "ih", "oh", "ou"}

// vrchatKilnVisemes are the viseme_ shapes kiln mesh -add-shapes visemes makes, in VRChatVisemes order (scene.VisemeShapeNames).
var vrchatKilnVisemes = []string{"viseme_sil", "viseme_PP", "viseme_FF", "viseme_TH", "viseme_DD", "viseme_kk", "viseme_CH", "viseme_SS", "viseme_nn", "viseme_RR", "viseme_aa", "viseme_E", "viseme_I", "viseme_O", "viseme_U"}

// vrchatVisemeShape is the blend shape name the VRChat SDK's Auto Detect finds viseme v by.
func vrchatVisemeShape(v string) string { return "vrc.v_" + v }

// Pose limits: how far an upper arm may hang below level before kiln calls it neither a T- nor an A-pose, and how far an eye's axes may stray from the world's.
const (
	vrchatMaxArmDrop = 45.0
	vrchatEyeSlack   = 15.0
)

// vrchatArmDrop is how far, in degrees, the more lowered upper arm points below or above level, or -1 without arm joints.
func vrchatArmDrop(m *ugcModel) float64 {
	worst := -1.0
	for _, side := range []string{"Left", "Right"} {
		u, l := m.jointNamed(side+"UpperArm"), m.jointNamed(side+"LowerArm")
		if u < 0 || l < 0 {
			return -1
		}
		d := m.worldPos(l).Sub(m.worldPos(u))
		if d.Len() == 0 {
			continue
		}
		a := math.Acos(math.Min(1, math.Abs(float64(d.X))/float64(d.Len()))) * 180 / math.Pi
		worst = max(worst, a)
	}
	return worst
}

// checkVRChat checks m as a VRChat avatar.
func checkVRChat(m *ugcModel, o UGCOptions) UGCReport {
	rep := UGCReport{Platform: UGCVRChat, Kind: o.Kind, VRChat: rankVRChat(m)}
	add := func(r UGCRule) { rep.Rules = append(rep.Rules, r) }

	for _, platform := range []string{VRChatPC, VRChatMobile} {
		rank := rep.VRChat.PC
		if platform == VRChatMobile {
			rank = rep.VRChat.Mobile
		}
		target := vrchatRankIndex(VRChatPoor)
		if o.Fit == platform {
			target = vrchatRankIndex(o.Rank)
		}
		r := UGCRule{ID: "rank_" + platform, Value: rank, Limit: vrchatRankNames[target], Source: vrchatRanks, Status: UGCPass}
		got := vrchatRankIndex(rank)
		switch {
		case got == 4 && platform == VRChatMobile:
			r.Status, r.Message = UGCFail, "mobile clients hide Very Poor avatars by default"
		case got > target:
			r.Status = UGCWarn
			var worse []string
			for _, s := range rep.VRChat.Stats {
				sr := s.PC
				if platform == VRChatMobile {
					sr = s.Mobile
				}
				if vrchatRankIndex(sr) > target {
					worse = append(worse, s.Stat)
				}
			}
			r.Message = "over " + vrchatRankNames[target] + " in " + strings.Join(worse, ", ")
			if o.Fit == platform && slices.Contains(worse, "textureMemoryMB") {
				r.Fixable = true
				r.Message += "; the fix downscales textures"
			}
		}
		add(r)
	}

	var missing []string
	for _, b := range vrchatRequiredBones {
		if m.jointNamed(b) < 0 {
			missing = append(missing, b)
		}
	}
	hb := UGCRule{ID: "humanoid_bones", Value: fmt.Sprintf("%d of %d", len(vrchatRequiredBones)-len(missing), len(vrchatRequiredBones)), Limit: "hips, spine, chest, neck, head, shoulders, arms, hands, legs and feet", Source: vrchatRig, Status: UGCPass}
	if len(missing) > 0 {
		hb.Status, hb.Message = UGCFail, "no joint for "+strings.Join(missing, ", ")+"; rig the model with kiln rig"
	}
	add(hb)

	if len(missing) == 0 {
		h := UGCRule{ID: "bone_hierarchy", Limit: "neck and shoulders under the chest, every bone under the hips", Source: vrchatRig, Status: UGCPass, Value: "ok"}
		var bad []string
		for _, b := range []string{"Neck", "LeftShoulder", "RightShoulder"} {
			p := m.doc.Nodes[m.jointNamed(b)].Parent
			if p < 0 || !(strings.EqualFold(m.doc.Nodes[p].Name, "Chest") || strings.EqualFold(m.doc.Nodes[p].Name, "UpperChest")) {
				bad = append(bad, b)
			}
		}
		hips := m.jointNamed("Hips")
		for _, b := range vrchatRequiredBones[1:] {
			under := false
			for p := m.doc.Nodes[m.jointNamed(b)].Parent; p >= 0; p = m.doc.Nodes[p].Parent {
				if p == hips {
					under = true
					break
				}
			}
			if !under {
				bad = append(bad, b)
			}
		}
		if len(bad) > 0 {
			h.Status, h.Value, h.Message = UGCFail, fmt.Sprintf("%d misplaced", len(bad)), "misplaced: "+strings.Join(bad, ", ")
		}
		add(h)
	}

	f := ugcFacingRule(m, vrchatRig)
	f.Unconfirmed = "VRChat's pages do not state the facing; Unity's humanoid stands along +Y facing +Z"
	add(f)

	pose := UGCRule{ID: "pose", Limit: fmt.Sprintf("arms within %g degrees of level", vrchatMaxArmDrop), Source: vrchatRig,
		Unconfirmed: "VRChat's pages ask a T-pose only for full-body tracking; kiln takes an arm up to 45 degrees off level as an A-pose"}
	switch drop := vrchatArmDrop(m); {
	case drop < 0:
		pose.Status, pose.Value, pose.Message = UGCWarn, "unknown", "no arm joints to read the pose by"
	case drop <= vrchatMaxArmDrop:
		pose.Status, pose.Value = UGCPass, fmt.Sprintf("%s degrees", ugcFormat(drop))
	default:
		pose.Status, pose.Value, pose.Fixable = UGCWarn, fmt.Sprintf("%s degrees", ugcFormat(drop)), true
		pose.Message = "the fix turns the arms out level into a T-pose, as kiln vrm does"
	}
	add(pose)

	le, re := m.jointNamed("LeftEye"), m.jointNamed("RightEye")
	eyes := UGCRule{ID: "eye_bones", Limit: "LeftEye, RightEye", Source: vrchatRig, Status: UGCPass, Value: "both"}
	if le < 0 || re < 0 {
		eyes.Status, eyes.Value, eyes.Message = UGCWarn, "none", "eye look by bones needs eye joints; kiln rig -face-bones adds them"
	}
	add(eyes)
	if le >= 0 && re >= 0 {
		ax := UGCRule{ID: "eye_axes", Limit: "Y up, Z forward", Source: vrchatRig, Status: UGCPass, Value: "Y up, Z forward"}
		limit := math.Cos(vrchatEyeSlack * math.Pi / 180)
		for _, e := range []int{le, re} {
			w := m.doc.Nodes[e].WorldMatrix
			y, z := w.Col(1), w.Col(2)
			yv, zv := math3d.Vec3{X: y.X, Y: y.Y, Z: y.Z}, math3d.Vec3{X: z.X, Y: z.Y, Z: z.Z}
			if yv.Len() == 0 || zv.Len() == 0 || float64(yv.Y/yv.Len()) < limit || float64(zv.Z/zv.Len()) < limit {
				ax.Status, ax.Value = UGCWarn, "turned"
				ax.Message = m.doc.Nodes[e].Name + "'s Y axis should point up and its Z axis forward"
			}
		}
		add(ax)
	}

	var vrc, kiln []string
	for i, v := range VRChatVisemes {
		if m.targets[vrchatVisemeShape(v)] {
			vrc = append(vrc, v)
		} else if m.targets[vrchatKilnVisemes[i]] {
			kiln = append(kiln, v)
		}
	}
	vis := UGCRule{ID: "visemes", Value: fmt.Sprintf("%d of %d", len(vrc), len(VRChatVisemes)), Limit: "vrc.v_sil to vrc.v_ou", Source: vrchatVisemes,
		Unconfirmed: "the vrc.v_ prefix is the name the VRChat SDK's Auto Detect looks for, which the page lists the visemes without"}
	switch {
	case len(vrc) == len(VRChatVisemes):
		vis.Status = UGCPass
	case len(vrc)+len(kiln) == len(VRChatVisemes):
		vis.Status, vis.Fixable, vis.Message = UGCWarn, true, "the fix renames the viseme_ shapes to vrc.v_"
	default:
		vis.Status, vis.Message = UGCWarn, "without all 15 visemes lip sync falls back to the jaw; kiln mesh -add-shapes visemes adds them"
	}
	add(vis)

	height := float64(ugcSize(m.bounds)[1])
	ht := UGCRule{ID: "height", Value: ugcFormat(height) + " m", Limit: "0.5 to 5 m", Source: vrchatFirstAvatar, Status: UGCPass}
	if height < 0.5 || height > 5 {
		ht.Status, ht.Message = UGCWarn, "scale the model with kiln pivot -scale"
	}
	add(ht)
	finishUGC(&rep)
	return rep
}

// fixVRChat applies the VRChat fixes to glb.
func fixVRChat(glb []byte, o UGCOptions) ([]byte, UGCFixReport, error) {
	var fr UGCFixReport
	m, err := measureUGC(glb)
	if err != nil {
		return nil, fr, err
	}
	fr.Before = checkVRChat(m, o)
	rule := func(id string) UGCRule {
		for _, r := range fr.Before.Rules {
			if r.ID == id {
				return r
			}
		}
		return UGCRule{Status: UGCPass}
	}
	target := vrchatRankIndex(o.Rank)
	statRank := func(r *VRChatRanks, stat string) int {
		for _, s := range r.Stats {
			if s.Stat == stat {
				if o.Fit == VRChatMobile {
					return vrchatRankIndex(s.Mobile)
				}
				return vrchatRankIndex(s.PC)
			}
		}
		return 0
	}
	out := glb
	turn := rule("pose").Status == UGCWarn && rule("pose").Fixable
	dedupe := statRank(fr.Before.VRChat, "materialSlots") > target
	if turn || dedupe {
		b, err := ugcLoadBuilt(out)
		if err != nil {
			return nil, fr, err
		}
		if turn {
			pr, err := scenemesh.PoseArmsT(b)
			if err != nil {
				return nil, fr, err
			}
			msg := fmt.Sprintf("turned the arms %s degrees into a T-pose", ugcFormat(pr.Turned))
			if pr.Torn > 0 {
				msg += fmt.Sprintf(", stretching %d triangles past %gx, most weighted to %s", pr.Torn, scenelod.TearStretch, pr.Worst)
			}
			fr.Applied = append(fr.Applied, msg)
		}
		if dedupe {
			mr, err := scenelod.MergeMaterials(b, scenelod.MaterialMergeOptions{Tolerance: scenelod.DefaultMaterialMergeTolerance})
			if err != nil {
				return nil, fr, err
			}
			fr.Applied = append(fr.Applied, fmt.Sprintf("merged identical materials, %d to %d", mr.MaterialsBefore, mr.MaterialsAfter))
		}
		if out, err = ugcEncodeBuilt(b); err != nil {
			return nil, fr, err
		}
	}
	if r := rule("visemes"); r.Fixable {
		renames := map[string]string{}
		for i, v := range VRChatVisemes {
			if !m.targets[vrchatVisemeShape(v)] {
				renames[vrchatKilnVisemes[i]] = vrchatVisemeShape(v)
			}
		}
		var n int
		if out, n, err = ugcRenameTargets(out, renames); err != nil {
			return nil, fr, err
		}
		fr.Applied = append(fr.Applied, fmt.Sprintf("renamed %d viseme_ shapes to vrc.v_", n))
	}
	if statRank(fr.Before.VRChat, "textureMemoryMB") > target {
		cur, err := measureUGC(out)
		if err != nil {
			return nil, fr, err
		}
		var limits [4]float64
		for _, l := range vrchatLimits {
			if l.Stat == "textureMemoryMB" {
				limits = l.PC
				if o.Fit == VRChatMobile {
					limits = l.Mobile
				}
			}
		}
		budget := limits[target] * 1024 * 1024
		size := cur.maxTextureDim()
		fits := func(s int) bool {
			var total float64
			for _, im := range cur.images {
				w, h := ugcScaled(im.Width, im.Height, s)
				total += float64(w) * float64(h) * vrchatBytesPerPixel * 4 / 3
			}
			return total <= budget
		}
		for size > 16 && !fits(size) {
			size = max(16, ugcHalfPow2(size))
		}
		if size < cur.maxTextureDim() {
			if out, _, _, _, err = scenecore7.CompactGLBTextures(out, scenecore4.TextureCompactOptions{MaxSize: size, Format: scenecore2.TextureFormatKeep}); err != nil {
				return nil, fr, err
			}
			fr.Applied = append(fr.Applied, fmt.Sprintf("downscaled textures to at most %dpx", size))
		}
	}
	after, err := measureUGC(out)
	if err != nil {
		return nil, fr, err
	}
	fr.After = checkVRChat(after, o)
	return out, fr, nil
}

// ugcScaled is the size of a w x h image whose longer side is at most s, keeping its aspect ratio, as scene.CompactGLBTextures scales it.
func ugcScaled(w, h, s int) (int, int) {
	if w <= s && h <= s {
		return w, h
	}
	if w >= h {
		return s, max(1, int(math.Round(float64(h)*float64(s)/float64(w))))
	}
	return max(1, int(math.Round(float64(w)*float64(s)/float64(h)))), s
}

// ugcHalfPow2 is the largest power of two below s.
func ugcHalfPow2(s int) int {
	p := 1
	for p*2 < s {
		p *= 2
	}
	return p
}
