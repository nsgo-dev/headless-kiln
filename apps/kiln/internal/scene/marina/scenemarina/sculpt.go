package scenemarina

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// compileSculptGroups validates doc.Groups, each frame among frames, and returns them compiled, without members yet, with a name-to-index map. A group's k defaults to defaultK and its colour band to docCB, then its k, as a primitive's do, and its fur takes what it leaves out from docFur.
func CompileSculptGroups(doc *scenesculpt.SculptDoc, defaultK float64, docCB *float64, frames *scenesculpt.SculptFrames, docMirror string, docFur *scenesculpt.FurCoat) ([]scenesculpt.CompiledGroup, map[string]int, error) {
	if len(doc.Groups) > scenesculpt.SculptMaxGroups {
		return nil, nil, scenesculpt.SculptFieldErr("groups", "declares %d groups, more than the %d a sculpt may have", len(doc.Groups), scenesculpt.SculptMaxGroups)
	}
	groups := make([]scenesculpt.CompiledGroup, 0, len(doc.Groups))
	byName := make(map[string]int, len(doc.Groups))
	for i, g := range doc.Groups {
		field := func(key string) string { return loaderr.Path("groups", i, key) }
		name := strings.TrimSpace(g.Name)
		if name == "" {
			return nil, nil, scenesculpt.SculptFieldErr(field("name"), "every group needs a name")
		}
		if _, dup := byName[name]; dup {
			return nil, nil, scenesculpt.SculptFieldErr(field("name"), "group %q is declared twice", name)
		}
		op := strings.ToLower(strings.TrimSpace(g.Op))
		if op == "" {
			op = "union"
		}
		if !slices.Contains(sculptGroupOps, op) {
			return nil, nil, scenesculpt.SculptFieldErrFix(field("op"), formspec.ValueFix("op", g.Op, []string{"union", "subtract", "intersect"}, ""), "unknown op %q (want union, subtract or intersect)", g.Op)
		}
		gx, err := frames.Xform(field("frame"), g.Frame)
		if err != nil {
			return nil, nil, err
		}
		cg := scenesculpt.CompiledGroup{Name: name, Op: op, K: defaultK, Hand: g.Hand, Foot: g.Foot}
		// A group's detail is evaluated in sculpt space, or in the group's frame when it sets one, so a pose that moves the members carries the pattern with them; the point is folded first onto the frame's side of the document's mirror plane, so a mirrored sculpt stays symmetric.
		fr := scenesculpt.DetailFrame{S: 1, Fold: -1}
		if gx != nil {
			fr.Origin, fr.Rotated, fr.Rot, fr.S = gx.Point([3]float64{}), gx.Rotated, gx.R, gx.S
		}
		if docMirror != "" {
			fr.Fold = scenesculpt.AxisIdx(docMirror)
		}
		if cg.Detail, err = scenesculpt.CompileDetail(loaderr.Path("groups", i), g.Detail, fr, 0, nil); err != nil {
			return nil, nil, err
		}
		if err = ValidateSculptDeforms(loaderr.Path("groups", i), g.Deform); err != nil {
			return nil, nil, err
		}
		if g.K != nil {
			if err := scenesculpt.CheckFinite(field("k"), *g.K); err != nil {
				return nil, nil, err
			}
			if *g.K < 0 {
				return nil, nil, scenesculpt.SculptFieldErr(field("k"), "must be non-negative, got %v", *g.K)
			}
			cg.K = *g.K
		}
		cg.Cb = cg.K
		switch {
		case g.ColorBlend != nil:
			if err := scenesculpt.CheckColorBlend(field("colorBlend"), *g.ColorBlend); err != nil {
				return nil, nil, err
			}
			cg.Cb, cg.OwnCB = *g.ColorBlend, true
		case docCB != nil:
			cg.Cb = *docCB
		}
		if err := scenesculpt.CompileGroupSurface(&cg, &g, field); err != nil {
			return nil, nil, err
		}
		if cg.Fur, err = scenesculpt.CompileFur(field, g.Fur, docFur); err != nil {
			return nil, nil, err
		}
		byName[name] = len(groups)
		groups = append(groups, cg)
	}
	return groups, byName, nil
}
