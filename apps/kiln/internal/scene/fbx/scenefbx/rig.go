package scenefbx

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Rig is what deforms and moves a model: how many skins its drawables share and the names of its clips.
type Rig struct {
	Skins int
	Clips []string
}

// ModelRig is the rig of b's visible models.
func ModelRig(b *scenemodel.Built) Rig {
	clips, _ := ModelClips(b, 30)
	r := Rig{Skins: CountSkins(b)}
	for _, c := range clips {
		r.Clips = append(r.Clips, c.Animation.Name)
	}
	return r
}

// CountSkins is the number of skins b's drawables share.
func CountSkins(b *scenemodel.Built) int {
	if b == nil {
		return 0
	}
	skins := map[*scenemodel.Skin]bool{}
	for _, d := range b.Drawables {
		if d != nil && d.Skin != nil {
			skins[d.Skin] = true
		}
	}
	return len(skins)
}

// String names the rig, such as "1 skin and 2 clips (idle, walk)", and is empty when there is none.
func (r Rig) String() string {
	count := func(n int, noun string) string {
		if n == 1 {
			return "1 " + noun
		}
		return fmt.Sprintf("%d %ss", n, noun)
	}
	var parts []string
	if r.Skins > 0 {
		parts = append(parts, count(r.Skins, "skin"))
	}
	if n := len(r.Clips); n > 0 {
		parts = append(parts, fmt.Sprintf("%s (%s)", count(n, "clip"), strings.Join(r.Clips, ", ")))
	}
	return strings.Join(parts, " and ")
}

// Dropped is the model-dropped-content warning that the output writer names, such as "merge" or "the .obj output", leaves r, the part of the rig of file's model that is lost, out. It is empty when nothing is lost.
func (r Rig) Dropped(file, writer, fix string) []diag.Diagnostic {
	what := r.String()
	if what == "" {
		return nil
	}
	return []diag.Diagnostic{{
		Severity: diag.Warning,
		Code:     diag.CodeModelDroppedContent,
		Stage:    diag.StageExport,
		File:     file,
		Message:  fmt.Sprintf("%s drops %s", writer, what),
		Fix:      fix,
	}}
}
