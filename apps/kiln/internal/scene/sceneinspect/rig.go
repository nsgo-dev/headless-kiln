package sceneinspect

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
)

// skinChecks reports skin-weights-invalid for every skin whose weights are broken, skin-vertex-unweighted for every skin with vertices of no weight, skin-weight-bleed and skin-joint-outside as skinQuality finds them, skin-influences-dropped for every glTF skin with vertices of more than four influences, whose smallest NSGo Game drops, and skin-joint-unweighted for every skin with joints that carry no weight in the file.
func (in *Inspector) SkinChecks() {
	for _, r := range scenecore5.SceneSkins(in.S.Built) {
		info := in.S.SkinInfo(r)
		field := "skin"
		if !r.Skin.WorldSpace {
			field = "model"
		}
		if w := info.Weights; w.Invalid > 0 || w.LengthMismatch > 0 {
			in.Add(r.Object, field, diag.Error, diag.CodeSkinWeightsInvalid,
				fmt.Sprintf("skin %q of %q has %d vertices with invalid weights (%d negative, %d not finite, %d not summing to 1, %d naming a joint past its %d joints) and %d primitives whose JOINTS_0 or WEIGHTS_0 does not cover every vertex; first: %s",
					info.Name, r.Object, w.Invalid, w.Negative, w.NonFinite, w.NotNormalized, w.JointOutOfRange, len(info.Joints), w.LengthMismatch, w.First),
				"re-export the model so every skinned vertex has four non-negative weights summing to 1 on joints of its skin, and every skinned primitive has one JOINTS_0 and one WEIGHTS_0 entry per vertex")
		}
		if w := info.Weights; w.Unweighted > 0 {
			in.Add(r.Object, field, diag.Error, diag.CodeSkinVertexUnweighted,
				fmt.Sprintf("skin %q of %q has %d vertices with no weight on any joint, which NSGo Game binds wholly to the first joint each lists, so they do not follow the bones around them", info.Name, r.Object, w.Unweighted),
				"weight every skinned vertex to the bones it should follow; kiln rig weights an unskinned mesh's every vertex")
		}
		in.skinQuality(r, info, field)
		if w := info.Weights; w.Dropped > 0 {
			var only []string
			for _, j := range info.Joints {
				if j.Vertices == 0 && j.DroppedVertices > 0 {
					only = append(only, j.ID)
				}
			}
			msg := fmt.Sprintf("skin %q of %q gives %d vertices more than four influences across its JOINTS_n/WEIGHTS_n sets; NSGo Game keeps each vertex's four largest and renormalises them, so kiln and the game drop up to %.3g%% of a vertex's weight", info.Name, r.Object, w.Dropped, 100*w.MaxDroppedShare)
			if len(only) > 0 {
				verb := "carries"
				if len(only) > 1 {
					verb = "carry"
				}
				msg += fmt.Sprintf(", and %s %s only dropped weight, so nothing follows them", strings.Join(only, ", "), verb)
			}
			in.Add(r.Object, field, diag.Warning, diag.CodeSkinInfluencesDropped, msg,
				"re-export the model with at most four influences per vertex (limit bone influences to 4 in the exporter) so the game draws what the file describes")
		}
		if info.Vertices == 0 {
			continue
		}
		var idle []string
		for _, j := range info.Joints {
			if j.Vertices == 0 && j.DroppedVertices == 0 {
				idle = append(idle, j.ID)
			}
		}
		if len(idle) > 0 {
			in.Add(r.Object, field, diag.Info, diag.CodeSkinJointUnweighted,
				fmt.Sprintf("%d of the %d joints of skin %q of %q carry no vertex weight: %s", len(idle), len(info.Joints), info.Name, r.Object, strings.Join(idle, ", ")),
				"nothing to do when they are end effectors or helpers; otherwise weight the vertices around them, or drop them from the skin to save bones")
		}
	}
}
