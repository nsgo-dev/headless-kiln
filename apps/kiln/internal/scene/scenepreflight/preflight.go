package scenepreflight

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvabf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// PreflightProfile selects the target game-engine budget profile for RunPreflight and PreflightFix.
type PreflightProfile string

const (
	PreflightProfileMobile  PreflightProfile = "mobile"
	PreflightProfileDesktop PreflightProfile = "desktop"
	PreflightProfileVR      PreflightProfile = "vr"
	PreflightProfileWeb     PreflightProfile = "web"
	PreflightProfileNSGo    PreflightProfile = "nsgo"
)

// PreflightStatus is the pass/warn/fail outcome of a single preflight check.
type PreflightStatus string

const (
	PreflightPass PreflightStatus = "pass"
	PreflightWarn PreflightStatus = "warn"
	PreflightFail PreflightStatus = "fail"
)

// PreflightBudget defines target engine budgets for a PreflightProfile.
type PreflightBudget struct {
	Profile        PreflightProfile `json:"profile"`
	MaxTriangles   int              `json:"maxTriangles"`
	MaxDrawCalls   int              `json:"maxDrawCalls"`
	MaxTextureSize int              `json:"maxTextureSize"`
	MaxBones       int              `json:"maxBones"`
	MaxInfluences  int              `json:"maxInfluences"`
	MaxACMR        float64          `json:"maxACMR"`
	GroundEps      float64          `json:"groundEps"`
}

// PreflightCheck is one structured result row in PreflightReport.
type PreflightCheck struct {
	ID      string          `json:"id"`
	Status  PreflightStatus `json:"status"`
	Fixable bool            `json:"fixable"`
	Value   string          `json:"value"`
	Budget  string          `json:"budget"`
	Message string          `json:"message"`
	// Fix says how to pass the check, for one that can fail in several ways.
	Fix string `json:"fix,omitempty"`
}

// PreflightReport summarizes game-readiness validation for a built scene or model.
type PreflightReport struct {
	Profile PreflightProfile `json:"profile"`
	Passed  bool             `json:"passed"`
	Score   int              `json:"score"`
	Checks  []PreflightCheck `json:"checks"`
}

// PreflightFixReport summarizes the before/after state of PreflightFix.
type PreflightFixReport struct {
	Profile      PreflightProfile `json:"profile"`
	Before       PreflightReport  `json:"before"`
	After        PreflightReport  `json:"after"`
	FixedChecks  []string         `json:"fixedChecks,omitempty"`
	AppliedFixes []string         `json:"appliedFixes,omitempty"`
}

// ParsePreflightProfile parses a target profile name, one of the platform profiles (PlatformProfiles); empty defaults to nsgo.
func ParsePreflightProfile(s string) (PreflightProfile, error) {
	if strings.TrimSpace(s) == "" {
		return PreflightProfileNSGo, nil
	}
	p, err := ParsePlatformProfile(s)
	if err != nil {
		return "", fmt.Errorf("unknown preflight profile %q (want %s)", s, PlatformProfileNames())
	}
	return PreflightProfile(p), nil
}

// PreflightProfileBudget returns the engine budget for profile: the limits of its platform budget (PlatformBudgetFor) with the mesh-quality thresholds every profile shares.
func PreflightProfileBudget(profile PreflightProfile) (PreflightBudget, error) {
	p, err := ParsePreflightProfile(string(profile))
	if err != nil {
		return PreflightBudget{}, err
	}
	pb, err := PlatformBudgetFor(PlatformProfile(p))
	if err != nil {
		return PreflightBudget{}, err
	}
	return PreflightBudget{
		Profile:        p,
		MaxTriangles:   pb.MaxTriangles,
		MaxDrawCalls:   pb.MaxDrawCalls,
		MaxTextureSize: pb.MaxTextureDim,
		MaxBones:       pb.MaxBones,
		MaxInfluences:  pb.MaxInfluences,
		MaxACMR:        1.5,
		GroundEps:      0.02,
	}, nil
}

// RunPreflight evaluates every game-readiness check on b against the given target profile.
func RunPreflight(b *scenemodel.Built, profile PreflightProfile) (PreflightReport, error) {
	if b == nil {
		return PreflightReport{}, errors.New("preflight: scene is not built")
	}
	budget, err := PreflightProfileBudget(profile)
	if err != nil {
		return PreflightReport{}, err
	}

	matReport := scenelod.ListMaterials(b)
	var visibleMeshes []render3d.Mesh
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			visibleMeshes = append(visibleMeshes, d.Parts[pi].Mesh)
		}
	}

	checks := []PreflightCheck{
		checkPreflightTriangles(matReport, budget),
		checkPreflightDrawCalls(b, matReport, budget),
		checkPreflightDuplicateMaterials(matReport),
		checkPreflightTextureSize(b, budget),
		checkPreflightUnappliedTransforms(b),
		checkPreflightPivotGround(b, budget),
		checkPreflightUV0Present(b),
		checkPreflightUV0Bounds(b),
		checkPreflightTopologyHealth(visibleMeshes, budget),
		checkPreflightSkinWeights(b, budget),
		checkPreflightBoneCount(b, budget),
	}

	return buildPreflightReport(budget.Profile, checks), nil
}

// PreflightFix repairs all auto-fixable issues on b in deterministic order, then re-runs preflight.
func PreflightFix(b *scenemodel.Built, profile PreflightProfile) (PreflightFixReport, error) {
	if b == nil {
		return PreflightFixReport{}, errors.New("preflight fix: scene is not built")
	}
	budget, err := PreflightProfileBudget(profile)
	if err != nil {
		return PreflightFixReport{}, err
	}

	before, err := RunPreflight(b, budget.Profile)
	if err != nil {
		return PreflightFixReport{}, err
	}

	checkByID := func(rep PreflightReport, id string) (PreflightCheck, bool) {
		for _, c := range rep.Checks {
			if c.ID == id {
				return c, true
			}
		}
		return PreflightCheck{}, false
	}

	var applied []string

	// 1. Bake unapplied or negative-determinant node transforms into vertices.
	if c, ok := checkByID(before, "unapplied_transforms"); ok && c.Status != PreflightPass && c.Fixable {
		if _, err := scenemesh.ApplyPivot(b, scenescatter.PivotOptions{ApplyTransforms: true}); err != nil {
			return PreflightFixReport{}, fmt.Errorf("preflight fix transforms: %w", err)
		}
		applied = append(applied, "baked unapplied node transforms into mesh vertices")
	}

	// 2. Deduplicate identical material slots (and join compatible rigid parts if draw calls exceed budget).
	dupCheck, _ := checkByID(before, "duplicate_materials")
	dcCheck, _ := checkByID(before, "draw_calls")
	needMatMerge := (dupCheck.Status != PreflightPass && dupCheck.Fixable) ||
		(dcCheck.Status != PreflightPass && dcCheck.Fixable)
	if needMatMerge {
		joinParts := dcCheck.Status != PreflightPass
		if _, err := scenelod.MergeMaterials(b, scenelod.MaterialMergeOptions{
			Tolerance: scenelod.DefaultMaterialMergeTolerance,
			JoinParts: joinParts,
		}); err != nil {
			return PreflightFixReport{}, fmt.Errorf("preflight fix materials: %w", err)
		}
		if joinParts {
			applied = append(applied, "deduplicated materials and joined compatible rigid parts")
		} else {
			applied = append(applied, "deduplicated identical material slots")
		}
	}

	// 3. Limit and normalize skin weights to 4 influences on skinned meshes.
	if swCheck, ok := checkByID(before, "skin_weights"); ok && swCheck.Status != PreflightPass && swCheck.Fixable && scenelod.HasSkin(b) {
		if _, err := scenelod.LimitSkinWeights(b, budget.MaxInfluences); err != nil {
			return PreflightFixReport{}, fmt.Errorf("preflight fix skin limit: %w", err)
		}
		if _, err := scenelod.NormalizeSkinWeights(b); err != nil {
			return PreflightFixReport{}, fmt.Errorf("preflight fix skin normalize: %w", err)
		}
		applied = append(applied, fmt.Sprintf("limited and normalized skin weights to %d influences", budget.MaxInfluences))
	}

	// 4. Generate Smart UV projection if UV0 is missing.
	if uvCheck, ok := checkByID(before, "uv0_present"); ok && uvCheck.Status != PreflightPass && uvCheck.Fixable {
		if _, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{
			Mode: sceneuvproject.UVProjectSmart,
			Pack: true,
		}); err != nil {
			return PreflightFixReport{}, fmt.Errorf("preflight fix uvs: %w", err)
		}
		applied = append(applied, "generated Smart UV projection for missing UV0")
	}

	after, err := RunPreflight(b, budget.Profile)
	if err != nil {
		return PreflightFixReport{}, err
	}

	var fixed []string
	for _, bc := range before.Checks {
		if ac, ok := checkByID(after, bc.ID); ok && preflightStatusRank(ac.Status) > preflightStatusRank(bc.Status) {
			fixed = append(fixed, bc.ID)
		}
	}

	return PreflightFixReport{
		Profile:      budget.Profile,
		Before:       before,
		After:        after,
		FixedChecks:  fixed,
		AppliedFixes: applied,
	}, nil
}

func preflightStatusRank(s PreflightStatus) int {
	switch s {
	case PreflightPass:
		return 2
	case PreflightWarn:
		return 1
	default:
		return 0
	}
}

func buildPreflightReport(profile PreflightProfile, checks []PreflightCheck) PreflightReport {
	passed := true
	scoreSum := 0.0
	for _, c := range checks {
		switch c.Status {
		case PreflightPass:
			scoreSum += 1.0
		case PreflightWarn:
			scoreSum += 0.6
		case PreflightFail:
			passed = false
		}
	}
	score := 100
	if len(checks) > 0 {
		score = int(math.Round(100.0 * scoreSum / float64(len(checks))))
		if score < 0 {
			score = 0
		}
		if score > 100 {
			score = 100
		}
	}
	return PreflightReport{
		Profile: profile,
		Passed:  passed,
		Score:   score,
		Checks:  checks,
	}
}

func checkPreflightTriangles(matReport scenelod.MaterialListReport, budget PreflightBudget) PreflightCheck {
	tris := matReport.Triangles
	c := PreflightCheck{
		ID:     "triangles",
		Value:  fmt.Sprintf("%d", tris),
		Budget: fmt.Sprintf("<= %d", budget.MaxTriangles),
	}
	if tris <= budget.MaxTriangles {
		c.Status = PreflightPass
		c.Message = fmt.Sprintf("%d triangles within %s budget (%d)", tris, budget.Profile, budget.MaxTriangles)
	} else {
		c.Status = PreflightFail
		c.Message = fmt.Sprintf("%d triangles exceed %s budget of %d", tris, budget.Profile, budget.MaxTriangles)
	}
	return c
}

func checkPreflightDrawCalls(b *scenemodel.Built, matReport scenelod.MaterialListReport, budget PreflightBudget) PreflightCheck {
	dc := matReport.DrawCalls
	// Check if merging materials or joining static rigid parts could reduce draw calls.
	fixable := matReport.DuplicateCount > 0 || hasMergeableRigidParts(b)
	c := PreflightCheck{
		ID:      "draw_calls",
		Value:   fmt.Sprintf("%d", dc),
		Budget:  fmt.Sprintf("<= %d", budget.MaxDrawCalls),
		Fixable: dc > budget.MaxDrawCalls && fixable,
	}
	if dc <= budget.MaxDrawCalls {
		c.Status = PreflightPass
		c.Message = fmt.Sprintf("%d draw calls within %s budget (%d)", dc, budget.Profile, budget.MaxDrawCalls)
	} else {
		c.Status = PreflightFail
		c.Message = fmt.Sprintf("%d draw calls exceed %s budget of %d", dc, budget.Profile, budget.MaxDrawCalls)
	}
	return c
}

func hasMergeableRigidParts(b *scenemodel.Built) bool {
	byMat := map[uint32]int{}
	for _, d := range b.Drawables {
		if d == nil || d.Skin != nil || d.MorphTargetNames() != nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if scenelod.MergeablePart(p) {
				byMat[p.MaterialID]++
				if byMat[p.MaterialID] > 1 {
					return true
				}
			}
		}
	}
	return false
}

func checkPreflightDuplicateMaterials(matReport scenelod.MaterialListReport) PreflightCheck {
	dups := matReport.DuplicateCount
	c := PreflightCheck{
		ID:      "duplicate_materials",
		Value:   fmt.Sprintf("%d", dups),
		Budget:  "0",
		Fixable: dups > 0,
	}
	if dups == 0 {
		c.Status = PreflightPass
		c.Message = "no duplicate material slots"
	} else {
		c.Status = PreflightWarn
		c.Message = fmt.Sprintf("%d duplicate material slot(s) waste draw calls", dups)
	}
	return c
}

func checkPreflightTextureSize(b *scenemodel.Built, budget PreflightBudget) PreflightCheck {
	maxDim := 0
	oversized := 0
	seen := map[*scenemodel.Texture]bool{}
	inspectTex := func(t *scenemodel.Texture) {
		if t == nil || seen[t] {
			return
		}
		seen[t] = true
		if t.Image != nil {
			bounds := t.Image.Bounds()
			dim := max(bounds.Dx(), bounds.Dy())
			if dim > maxDim {
				maxDim = dim
			}
			if dim > budget.MaxTextureSize {
				oversized++
			}
		}
	}
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m := d.Parts[pi].Material
			inspectTex(m.BaseColorTexture)
			inspectTex(m.NormalTexture)
			inspectTex(m.MetallicRoughnessTexture)
			inspectTex(m.RoughnessTexture)
			inspectTex(m.OcclusionTexture)
			inspectTex(m.EmissiveTexture)
			inspectTex(m.TransmissionTexture)
			inspectTex(m.HeightTexture)
			inspectTex(m.SheenColorTexture)
			inspectTex(m.SheenRoughnessTexture)
			inspectTex(m.SubsurfaceTexture)
			inspectTex(m.SubsurfaceColorTexture)
			inspectTex(m.ThicknessTexture)
		}
	}
	val := "none"
	if maxDim > 0 {
		val = fmt.Sprintf("%dpx", maxDim)
	}
	c := PreflightCheck{
		ID:     "texture_size",
		Value:  val,
		Budget: fmt.Sprintf("<= %dpx", budget.MaxTextureSize),
	}
	if oversized == 0 {
		c.Status = PreflightPass
		if maxDim == 0 {
			c.Message = "no embedded textures"
		} else {
			c.Message = fmt.Sprintf("largest texture %dpx within %s budget (%dpx)", maxDim, budget.Profile, budget.MaxTextureSize)
		}
	} else {
		c.Status = PreflightFail
		c.Message = fmt.Sprintf("%d texture(s) exceed %s budget of %dpx (max %dpx)", oversized, budget.Profile, budget.MaxTextureSize, maxDim)
	}
	return c
}

func checkPreflightUnappliedTransforms(b *scenemodel.Built) PreflightCheck {
	const scaleEps = 1e-3
	nonUnitScaleNodes := 0
	negDetNodes := 0

	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		hasRigid := false
		for pi := range d.Parts {
			if !scenecore2.PartSkinned(d, &d.Parts[pi]) {
				hasRigid = true
				break
			}
		}
		if !hasRigid {
			continue
		}
		wm := d.Node.WorldMatrix()
		if scenecore1.Mat3Det(wm) < 0 {
			negDetNodes++
		}
		sx := math.Sqrt(float64(wm[0]*wm[0] + wm[1]*wm[1] + wm[2]*wm[2]))
		sy := math.Sqrt(float64(wm[4]*wm[4] + wm[5]*wm[5] + wm[6]*wm[6]))
		sz := math.Sqrt(float64(wm[8]*wm[8] + wm[9]*wm[9] + wm[10]*wm[10]))
		if math.Abs(sx-1) > scaleEps || math.Abs(sy-1) > scaleEps || math.Abs(sz-1) > scaleEps {
			nonUnitScaleNodes++
		}
	}

	c := PreflightCheck{
		ID:      "unapplied_transforms",
		Budget:  "unit scale, det > 0",
		Fixable: negDetNodes > 0 || nonUnitScaleNodes > 0,
	}
	switch {
	case negDetNodes > 0:
		c.Status = PreflightFail
		c.Value = fmt.Sprintf("%d negative-det, %d scaled", negDetNodes, nonUnitScaleNodes)
		c.Message = fmt.Sprintf("%d drawable node(s) have negative-determinant transforms (inverted winding)", negDetNodes)
	case nonUnitScaleNodes > 0:
		c.Status = PreflightWarn
		c.Value = fmt.Sprintf("%d scaled", nonUnitScaleNodes)
		c.Message = fmt.Sprintf("%d drawable node(s) have unapplied non-unit scale transforms", nonUnitScaleNodes)
	default:
		c.Status = PreflightPass
		c.Value = "clean"
		c.Message = "all rigid drawable nodes have unit scale and positive determinant"
	}
	return c
}

func checkPreflightPivotGround(b *scenemodel.Built, budget PreflightBudget) PreflightCheck {
	bounds, ok := scenemesh.RestWorldBounds(b)
	c := PreflightCheck{
		ID:     "pivot_ground",
		Budget: fmt.Sprintf("|minY| <= %.2fm", budget.GroundEps),
	}
	if !ok {
		c.Status = PreflightPass
		c.Value = "empty"
		c.Message = "no visible geometry to check ground alignment"
		return c
	}
	minY := float64(bounds.Min.Y)
	c.Value = fmt.Sprintf("minY=%.4fm", minY)
	if math.Abs(minY) <= budget.GroundEps {
		c.Status = PreflightPass
		c.Message = fmt.Sprintf("asset bottom sits near Y=0 (minY=%.4fm)", minY)
	} else {
		c.Status = PreflightWarn
		c.Message = fmt.Sprintf("asset bottom is offset from Y=0 (minY=%.4fm); run 'kiln pivot -origin bottom-center' to ground", minY)
	}
	return c
}

func checkPreflightUV0Present(b *scenemodel.Built) PreflightCheck {
	totalParts := 0
	missingParts := 0
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			if len(m.Positions) < 3 {
				continue
			}
			totalParts++
			if len(m.UVs) != len(m.Positions) {
				missingParts++
			}
		}
	}
	c := PreflightCheck{
		ID:      "uv0_present",
		Value:   fmt.Sprintf("%d/%d parts", totalParts-missingParts, totalParts),
		Budget:  "all parts",
		Fixable: missingParts > 0,
	}
	if missingParts == 0 {
		c.Status = PreflightPass
		c.Message = "all visible mesh parts have UV0 coordinates"
	} else {
		c.Status = PreflightFail
		c.Message = fmt.Sprintf("%d of %d visible mesh part(s) are missing UV0 coordinates", missingParts, totalParts)
	}
	return c
}

func checkPreflightUV0Bounds(b *scenemodel.Built) PreflightCheck {
	totalUVTris := 0
	zeroAreaTris := 0
	oobTris := 0
	hasAnyUV := false
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			if len(m.Positions) < 3 || len(m.UVs) != len(m.Positions) {
				continue
			}
			hasAnyUV = true
			tiled := tiles(&d.Parts[pi].Material)
			indexed := len(m.Indices) >= 3
			triCount := len(m.Positions) / 3
			if indexed {
				triCount = len(m.Indices) / 3
			}
			for ti := range triCount {
				var i0, i1, i2 int
				if indexed {
					i0, i1, i2 = int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])
				} else {
					i0, i1, i2 = ti*3, ti*3+1, ti*3+2
				}
				if i0 >= len(m.Positions) || i1 >= len(m.Positions) || i2 >= len(m.Positions) {
					continue
				}
				totalUVTris++
				uv0, uv1, uv2 := m.UVs[i0], m.UVs[i1], m.UVs[i2]
				u0, v0 := float64(uv0.X), float64(uv0.Y)
				u1, v1 := float64(uv1.X), float64(uv1.Y)
				u2, v2 := float64(uv2.X), float64(uv2.Y)
				area2 := math.Abs((u1-u0)*(v2-v0) - (v1-v0)*(u2-u0))
				if area2 < 2e-8 {
					zeroAreaTris++
				}
				if tiled {
					continue
				}
				if u0 < -1e-4 || u0 > 1+1e-4 || v0 < -1e-4 || v0 > 1+1e-4 ||
					u1 < -1e-4 || u1 > 1+1e-4 || v1 < -1e-4 || v1 > 1+1e-4 ||
					u2 < -1e-4 || u2 > 1+1e-4 || v2 < -1e-4 || v2 > 1+1e-4 {
					oobTris++
				}
			}
		}
	}

	c := PreflightCheck{
		ID:     "uv0_bounds",
		Budget: "0 degenerate, within [0,1]",
	}
	if !hasAnyUV {
		c.Status = PreflightWarn
		c.Fixable = true
		c.Value = "no UV0"
		c.Message = "cannot validate UV0 bounds because no mesh parts have UV0"
		return c
	}
	c.Value = fmt.Sprintf("%d zero-area, %d out-of-bounds", zeroAreaTris, oobTris)
	switch {
	case zeroAreaTris > 0 && totalUVTris > 0 && float64(zeroAreaTris)/float64(totalUVTris) > 0.10:
		c.Status = PreflightFail
		c.Message = fmt.Sprintf("%d of %d UV triangles have zero area (degenerate UVs)", zeroAreaTris, totalUVTris)
	case zeroAreaTris > 0:
		c.Status = PreflightWarn
		c.Message = fmt.Sprintf("%d UV triangle(s) have zero area", zeroAreaTris)
	case oobTris > 0:
		c.Status = PreflightWarn
		c.Message = fmt.Sprintf("%d UV triangle(s) extend outside [0,1] bounds", oobTris)
	default:
		c.Status = PreflightPass
		c.Message = "UV0 coordinates have valid non-zero area within [0,1]"
	}
	return c
}

// tiles reports whether m's texture repeats past its edges, so that UVs outside 0..1 are how it is meant to be laid out.
func tiles(m *scenemodel.Material) bool {
	repeats := func(a gpu.AddressMode) bool { return a == gpu.AddressRepeat || a == gpu.AddressMirrorRepeat }
	for _, t := range []*scenemodel.Texture{m.BaseColorTexture, m.NormalTexture, m.MetallicRoughnessTexture} {
		if t != nil {
			return repeats(t.Sampler.AddressU) && repeats(t.Sampler.AddressV)
		}
	}
	return false
}

func checkPreflightTopologyHealth(parts []render3d.Mesh, budget PreflightBudget) PreflightCheck {
	topo := scenemesh.AuditGameTopologyParts(parts)
	c := PreflightCheck{
		ID:     "topology_health",
		Value:  fmt.Sprintf("nonManifold=%d, slivers=%d, ACMR=%.2f", topo.NonManifoldEdges, topo.SliverTriangles, topo.ACMR),
		Budget: fmt.Sprintf("nonManifold=0, slivers=0, ACMR<=%.1f", budget.MaxACMR),
	}
	var fixes []string
	if topo.NonManifoldEdges > 0 {
		fixes = append(fixes, "remove the faces that share edges with the surface, such as doubled or inside faces: kiln meshclean -ignore-seams drops doubled ones, kiln remesh rebuilds the model as one surface, and kiln inspect -topology counts the edges of each object")
	}
	if topo.SliverTriangles > 0 {
		fixes = append(fixes, "re-triangulate the flat faces with kiln beautify; slivers it leaves are long narrow faces, such as the edges of thin boards, which only a wider or shorter face in the model replaces")
	}
	if topo.ACMR > budget.MaxACMR {
		if least := leastACMR(parts); least > budget.MaxACMR {
			fixes = append(fixes, fmt.Sprintf("merge the vertices split at hard edges and UV seams, which hold ACMR at %.2f or more in any triangle order: shade smooth or unwrap into fewer charts", least))
		} else {
			fixes = append(fixes, "reorder the triangles for the vertex cache with kiln optimize")
		}
	}
	c.Fix = strings.Join(fixes, "; ")
	switch {
	case topo.NonManifoldEdges > 0:
		c.Status = PreflightFail
		c.Message = fmt.Sprintf("%d non-manifold edge(s) detected (slivers=%d, ACMR=%.2f)", topo.NonManifoldEdges, topo.SliverTriangles, topo.ACMR)
	case topo.SliverTriangles > 0 || topo.ACMR > budget.MaxACMR:
		c.Status = PreflightWarn
		var reasons []string
		if topo.SliverTriangles > 0 {
			reasons = append(reasons, fmt.Sprintf("%d sliver triangle(s)", topo.SliverTriangles))
		}
		if topo.ACMR > budget.MaxACMR {
			reasons = append(reasons, fmt.Sprintf("ACMR %.2f > %.1f", topo.ACMR, budget.MaxACMR))
		}
		c.Message = "topology warning: " + strings.Join(reasons, ", ")
	default:
		c.Status = PreflightPass
		c.Message = fmt.Sprintf("manifold topology, no slivers, ACMR %.2f <= %.1f", topo.ACMR, budget.MaxACMR)
	}
	return c
}

// leastACMR is the vertices parts draw per triangle, which no order of the triangles gets the average cache miss ratio under.
func leastACMR(parts []render3d.Mesh) float64 {
	verts, tris := 0, 0
	for _, m := range parts {
		if len(m.Indices) < 3 {
			verts += len(m.Positions)
			tris += len(m.Positions) / 3
			continue
		}
		used := make([]bool, len(m.Positions))
		for _, i := range m.Indices {
			if int(i) < len(used) && !used[i] {
				used[i] = true
				verts++
			}
		}
		tris += len(m.Indices) / 3
	}
	if tris == 0 {
		return 0
	}
	return float64(verts) / float64(tris)
}

func checkPreflightSkinWeights(b *scenemodel.Built, budget PreflightBudget) PreflightCheck {
	c := PreflightCheck{
		ID:     "skin_weights",
		Budget: fmt.Sprintf("<= %d influences, normalized", budget.MaxInfluences),
	}
	if !scenelod.HasSkin(b) {
		c.Status = PreflightPass
		c.Value = "not skinned"
		c.Message = "static mesh (no skin)"
		return c
	}

	const normEps = 1e-3
	totalVerts := 0
	zeroWeightVerts := 0
	unnormalizedVerts := 0
	overLimitVerts := 0
	dupJointVerts := 0
	badJointIdxVerts := 0

	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) || d.Skin == nil {
			continue
		}
		jointCount := len(d.Skin.Joints)
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !scenecore2.PartSkinned(d, p) || !scenecore2.SkinLengthsMatch(p) {
				continue
			}
			for v := range p.Mesh.Positions {
				totalVerts++
				j4 := p.Skin.Joints[v]
				w4 := p.Skin.Weights[v]
				ws := [4]float64{float64(w4.X), float64(w4.Y), float64(w4.Z), float64(w4.W)}
				sum := 0.0
				badNum := false
				badIdx := false
				activeCount := 0
				var seenJoints [4]uint16
				seenLen := 0
				hasDup := false

				for k := range 4 {
					w := ws[k]
					if math.IsNaN(w) || math.IsInf(w, 0) || w < 0 {
						badNum = true
						continue
					}
					if w > 0 {
						activeCount++
						sum += w
						if jointCount > 0 && int(j4[k]) >= jointCount {
							badIdx = true
						}
						for si := range seenLen {
							if seenJoints[si] == j4[k] {
								hasDup = true
								break
							}
						}
						seenJoints[seenLen] = j4[k]
						seenLen++
					}
				}
				if badIdx {
					badJointIdxVerts++
				}
				if hasDup {
					dupJointVerts++
				}
				if activeCount > budget.MaxInfluences {
					overLimitVerts++
				}
				if sum <= 1e-6 {
					zeroWeightVerts++
				} else if badNum || math.Abs(sum-1.0) > normEps {
					unnormalizedVerts++
				}
			}
		}
	}

	c.Value = fmt.Sprintf("%d verts (zero=%d, unnorm=%d, >%d=%d)", totalVerts, zeroWeightVerts, unnormalizedVerts, budget.MaxInfluences, overLimitVerts)
	switch {
	case badJointIdxVerts > 0:
		c.Status = PreflightFail
		c.Fixable = false
		c.Message = fmt.Sprintf("%d vertex(es) reference out-of-range joint indices", badJointIdxVerts)
	case zeroWeightVerts > 0 || unnormalizedVerts > 0 || overLimitVerts > 0:
		c.Status = PreflightFail
		c.Fixable = true
		c.Message = fmt.Sprintf("skin weight issues: %d zero-weight, %d unnormalized, %d exceeding %d influences", zeroWeightVerts, unnormalizedVerts, overLimitVerts, budget.MaxInfluences)
	case dupJointVerts > 0:
		c.Status = PreflightWarn
		c.Fixable = true
		c.Message = fmt.Sprintf("%d vertex(es) have duplicate joint indices across weight slots", dupJointVerts)
	default:
		c.Status = PreflightPass
		c.Message = fmt.Sprintf("all %d skinned vertices have normalized weights within %d influences", totalVerts, budget.MaxInfluences)
	}
	return c
}

func checkPreflightBoneCount(b *scenemodel.Built, budget PreflightBudget) PreflightCheck {
	bones := 0
	seenSkin := map[*scenemodel.Skin]bool{}
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) || d.Skin == nil {
			continue
		}
		if !seenSkin[d.Skin] {
			seenSkin[d.Skin] = true
			if len(d.Skin.Joints) > bones {
				bones = len(d.Skin.Joints)
			}
		}
	}
	if bones == 0 {
		for _, sk := range b.Skins {
			if sk != nil && len(sk.Joints) > bones {
				bones = len(sk.Joints)
			}
		}
	}

	c := PreflightCheck{
		ID:     "bone_count",
		Value:  fmt.Sprintf("%d", bones),
		Budget: fmt.Sprintf("<= %d", budget.MaxBones),
	}
	if bones <= budget.MaxBones {
		c.Status = PreflightPass
		if bones == 0 {
			c.Message = "no skeleton joints"
		} else {
			c.Message = fmt.Sprintf("%d skeleton joints within %s budget (%d)", bones, budget.Profile, budget.MaxBones)
		}
	} else {
		c.Status = PreflightFail
		c.Message = fmt.Sprintf("%d skeleton joints exceed %s budget of %d", bones, budget.Profile, budget.MaxBones)
	}
	return c
}
