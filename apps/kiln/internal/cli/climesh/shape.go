package climesh

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
)

const (
	ShapeOpList       = "list"
	ShapeOpCheck      = "check"
	ShapeOpMix        = "mix"
	ShapeOpBlend      = "blend"
	ShapeOpSplit      = "split"
	ShapeOpMirror     = "mirror"
	ShapeOpPrune      = "prune"
	ShapeOpRename     = "rename"
	ShapeOpNormalize  = "normalize"
	ShapeOpCorrective = "corrective"
	ShapeOpJoin       = "join"
	ShapeOpTransfer   = "transfer"
	ShapeOpPropagate  = "propagate"
	ShapeOpFromPose   = "from-pose"
	ShapeOpFromPoses  = "from-poses"
	ShapeOpCompress   = "compress"
)

// shapeFlags lists the flags each shape operation accepts besides -json.
var ShapeFlags = map[string][]string{
	ShapeOpList:       {},
	ShapeOpCheck:      {"set"},
	ShapeOpMix:        {"weights", "name", "bake", "strip-targets", "o"},
	ShapeOpBlend:      {"target", "blend-from", "factor", "add", "o"},
	ShapeOpSplit:      {"target", "suffix-l", "suffix-r", "falloff", "mode", "o"},
	ShapeOpMirror:     {"target", "name", "o"},
	ShapeOpPrune:      {"drop", "threshold", "o"},
	ShapeOpRename:     {"map", "o"},
	ShapeOpNormalize:  {"target", "scale", "max-delta", "o"},
	ShapeOpCorrective: {"sculpt", "name", "anim", "clip", "frame", "t", "fps", "joint", "o"},
	ShapeOpJoin:       {"from", "names", "match", "tolerance", "normals", "scale", "keep-existing", "o"},
	ShapeOpTransfer:   {"source", "shapes", "bind-max-dist", "o"},
	ShapeOpPropagate:  {"to", "names", "bind-max-dist", "o-dir"},
	ShapeOpFromPose:   {"clip", "t", "name", "relative-to", "o"},
	ShapeOpFromPoses:  {"poses", "set", "map", "strict", "drop-bones", "o"},
	ShapeOpCompress:   {"tolerance", "normal-tolerance", "quantize", "o"},
}

type ShapeResult struct {
	clicore.JSONResult
	Op         string                           `json:"op"`
	Input      string                           `json:"input"`
	File       string                           `json:"file,omitempty"`
	Bytes      int                              `json:"bytes,omitempty"`
	Shapes     []sceneface.MorphShapeInfo       `json:"shapes,omitempty"`
	Check      *sceneface.ShapeSetReport        `json:"check,omitempty"`
	Audit      *authormorph.MorphAuditReport    `json:"audit,omitempty"`
	Mix        *sceneface.MixShapeReport        `json:"mix,omitempty"`
	Blend      *sceneface.BlendShapeReport      `json:"blend,omitempty"`
	Split      *sceneface.SplitShapeReport      `json:"split,omitempty"`
	Mirror     *sceneface.MirrorShapeReport     `json:"mirror,omitempty"`
	Prune      *sceneface.PruneShapeReport      `json:"prune,omitempty"`
	Rename     *sceneface.RenameShapeReport     `json:"rename,omitempty"`
	Normalize  *sceneface.NormalizeShapeReport  `json:"normalize,omitempty"`
	Corrective *sceneface.CorrectiveShapeReport `json:"corrective,omitempty"`
	Join       *sceneface.JoinShapeReport       `json:"join,omitempty"`
	Transfer   *sceneface.TransferShapeReport   `json:"transfer,omitempty"`
	Propagate  *ShapePropagateReport            `json:"propagate,omitempty"`
	FromPose   *sceneface.FromPoseReport        `json:"fromPose,omitempty"`
	FromPoses  *sceneface.FromPosesReport       `json:"fromPoses,omitempty"`
	Compress   *scenecore6.MorphCompressReport  `json:"compress,omitempty"`
}

// shapePropagateReport is what kiln shape propagate carried: the body's morph targets it matched and, per outfit, the file it wrote, the transfer and the outfit's penetration of the body.
type ShapePropagateReport struct {
	Names   []string                `json:"names"`
	Outfits []ShapePropagatedOutfit `json:"outfits"`
}

type ShapePropagatedOutfit struct {
	Input string `json:"input"`
	File  string `json:"file"`
	Bytes int    `json:"bytes"`
	sceneface.PropagateShapeReport
}

// jointRotationFlag parses repeatable -joint name=rx,ry,rz degree flags.
type JointRotationFlag []sceneface.JointRotation

func (j *JointRotationFlag) String() string {
	if j == nil || len(*j) == 0 {
		return ""
	}
	parts := make([]string, len(*j))
	for i, r := range *j {
		parts[i] = fmt.Sprintf("%s=%g,%g,%g", r.Name, r.DegXYZ[0], r.DegXYZ[1], r.DegXYZ[2])
	}
	return strings.Join(parts, " ")
}

func (j *JointRotationFlag) Set(s string) error {
	name, val, ok := strings.Cut(s, "=")
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return fmt.Errorf("want name=rx,ry,rz in degrees, got %q", s)
	}
	parts := strings.Split(val, ",")
	if len(parts) != 3 {
		return fmt.Errorf("%s: want rx,ry,rz in degrees, got %q", name, val)
	}
	var deg [3]float64
	for i, part := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("%s: want three finite numbers in degrees, got %q", name, val)
		}
		deg[i] = v
	}
	*j = append(*j, sceneface.JointRotation{Name: name, DegXYZ: deg})
	return nil
}

func ParseShapeWeights(s string) ([]sceneface.ShapeWeight, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("requires at least one name=weight pair")
	}
	var out []sceneface.ShapeWeight
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		name, val, ok := strings.Cut(part, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			return nil, fmt.Errorf("want name=weight, got %q", part)
		}
		w, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
		if err != nil || math.IsNaN(w) || math.IsInf(w, 0) {
			return nil, fmt.Errorf("%s: want finite weight, got %q", name, val)
		}
		out = append(out, sceneface.ShapeWeight{Name: name, Weight: w})
	}
	return out, nil
}

func ParseShapeRenames(s string) ([]sceneface.ShapeRename, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("requires at least one old=new pair")
	}
	var out []sceneface.ShapeRename
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		oldName, newName, ok := strings.Cut(part, "=")
		oldName = strings.TrimSpace(oldName)
		newName = strings.TrimSpace(newName)
		if !ok || oldName == "" || newName == "" {
			return nil, fmt.Errorf("want old=new, got %q", part)
		}
		out = append(out, sceneface.ShapeRename{Old: oldName, New: newName})
	}
	return out, nil
}

// shapeSetDiagnostics reports as errors the set names a checked model lacks or spells differently, so a gate on kiln shape check fails until the face binds by name.
func ShapeSetDiagnostics(file string, rep sceneface.ShapeSetReport) []diag.Diagnostic {
	var ds []diag.Diagnostic
	if len(rep.Misnamed) > 0 {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Error, Code: diag.CodeShapeSetMisnamed, Stage: diag.StageInspect, File: file,
			Message: fmt.Sprintf("%d morph targets are named differently from the %s set", len(rep.Misnamed), rep.Set),
			Fix:     fmt.Sprintf("kiln shape rename -map '%s' %s", rep.Map, file),
		})
	}
	if len(rep.Missing) > 0 {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Error, Code: diag.CodeShapeSetMissing, Stage: diag.StageInspect, File: file,
			Message: fmt.Sprintf("%d of the %d %s shapes are missing: %s", len(rep.Missing), rep.Expected, rep.Set, strings.Join(rep.Missing, ", ")),
			Fix:     "author them, carry them from another face with kiln shape transfer, or start from kiln mesh -add-shapes " + rep.Set,
		})
	}
	if off := rep.OffHead; off != nil {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeShapeOffHead, Stage: diag.StageInspect, File: file,
			Message: fmt.Sprintf("%d of the %s shapes move mostly vertices the head bone %q does not carry: %s", len(off.Shapes), rep.Set, off.Bone, strings.Join(off.Shapes, ", ")),
			Fix:     "drop them with kiln shape prune -drop and add them again with kiln mesh -add-shapes " + rep.Set + ", or weight the head to that bone with kiln rig",
		})
	}
	return ds
}

// FaceShapeDiagnostics warns of what flag, the option of a command that generated the face shapes added on face, should not pass in silence: a face likely found in the wrong place, and shapes that move nothing, but for viseme_sil, which is still by definition.
func FaceShapeDiagnostics(file, flag string, added []scenecore3.AddedShape, face *sceneface.FaceLandmarks) []diag.Diagnostic {
	var ds []diag.Diagnostic
	field := strings.TrimPrefix(flag, "-")
	if face != nil && face.Doubt != "" {
		ds = append(ds, FaceDoubtDiagnostic(file, field, face))
	}
	var still []string
	for _, s := range added {
		if s.Vertices == 0 && s.Name != "viseme_sil" {
			still = append(still, s.Name)
		}
	}
	if len(still) > 0 {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeShapeDeltas, Stage: diag.StageMesh, File: file, Field: field,
			Message: fmt.Sprintf("%d of the %d shapes %s added move no vertex: %s", len(still), len(added), flag, strings.Join(still, ", ")),
			Fix:     "give the face more vertices there first, such as with kiln subdiv, and check with -json where the face was found",
		})
	}
	return ds
}

// FaceDoubtDiagnostic warns that face was likely found in the wrong place.
func FaceDoubtDiagnostic(file, field string, face *sceneface.FaceLandmarks) diag.Diagnostic {
	return diag.Diagnostic{
		Severity: diag.Warning, Code: diag.CodeShapeOffHead, Stage: diag.StageMesh, File: file, Field: field,
		Message: fmt.Sprintf("the face found, its eyes at %.4g m and its mouth at %.4g m, is likely misplaced: %s", face.Eyes, face.Mouth, face.Doubt),
		Fix:     "stand the character along +Y facing +Z or -Z, with its head weighted to its head bone, and check with -json where the face was found",
	}
}

// ShapeAuditDiagnostics reports what kiln shape check found wrong with the deltas of a model's morph targets: a delta that is not finite is an error, one that moves nothing or reaches farther than the model is long a warning.
func ShapeAuditDiagnostics(file string, rep authormorph.MorphAuditReport) []diag.Diagnostic {
	var ds []diag.Diagnostic
	add := func(sev, msg, fix string) {
		ds = append(ds, diag.Diagnostic{Severity: sev, Code: diag.CodeShapeDeltas, Stage: diag.StageInspect, File: file, Message: msg, Fix: fix})
	}
	for _, w := range rep.Warnings {
		add(diag.Warning, w, "add some with kiln morph, kiln shape join or kiln shape transfer")
	}
	for _, t := range rep.Targets {
		sev := diag.Warning
		if !t.Finite {
			sev = diag.Error
		}
		for _, w := range t.Warnings {
			add(sev, fmt.Sprintf("morph target %q: %s", t.Name, w), "remove it with kiln shape prune -drop, or author it again")
		}
	}
	return ds
}

// fromPosesDiagnostics reports the set members kiln shape from-poses baked no shape for, as errors under -strict, and the poses that name no member.
func FromPosesDiagnostics(file string, rep sceneface.FromPosesReport, strict bool) []diag.Diagnostic {
	var ds []diag.Diagnostic
	if len(rep.Missing) > 0 {
		sev := diag.Warning
		if strict {
			sev = diag.Error
		}
		msg := fmt.Sprintf("%d of the %d %s shapes have no pose: %s", len(rep.Missing), rep.Expected, rep.Set, strings.Join(rep.Missing, ", "))
		if len(rep.Still) > 0 {
			msg += fmt.Sprintf("; poses %s move no vertex", strings.Join(rep.Still, ", "))
		}
		ds = append(ds, diag.Diagnostic{
			Severity: sev, Code: diag.CodeShapeSetMissing, Stage: diag.StageInspect, File: file,
			Message: msg,
			Fix:     "add a pose for each, or map differently named poses to them with -map",
		})
	}
	if len(rep.Unused) > 0 {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeShapePoseUnused, Stage: diag.StageMesh, File: file,
			Message: fmt.Sprintf("%d poses name no %s shape: %s", len(rep.Unused), rep.Set, strings.Join(rep.Unused, ", ")),
			Fix:     "rename them after the set's shapes, or map them with -map",
		})
	}
	return ds
}
