package authorbuild

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// coarseNormals is the one warning that says which parts of sculpt object normal map nm is too coarse for, the one it draws worst first, and none when it carries every layer. tag prints a layer's path with the name of its part.
func coarseNormals(nm *scenesculpt.SculptNormalMap, file, object string, raw []byte, tag func(path string) string) []diag.Diagnostic {
	var worst *scenesculpt.SculptNormalLayer
	var others []string
	// carry is the smallest map that carries every layer, and most whether the largest one cannot.
	carry, most := nm.Size, false
	part := func(path string) string {
		p, _, _ := strings.Cut(path, ".detail[")
		return tag(p)
	}
	share := func(l *scenesculpt.SculptNormalLayer) float64 { return l.Texels / l.Need }
	for i := range nm.Layers {
		l := &nm.Layers[i]
		if l.Texels >= l.Need {
			continue
		}
		// The texels across a layer grow with the map's size.
		size := nm.Size
		for size <= scenecore3.MaxTextureSize && l.Texels*float64(size)/float64(nm.Size) < l.Need {
			size *= 2
		}
		if size > scenecore3.MaxTextureSize {
			most = true
		} else {
			carry = max(carry, size)
		}
		if worst == nil || share(l) < share(worst) {
			worst = l
		}
	}
	if worst == nil {
		return nil
	}
	first := part(worst.Path)
	for i := range nm.Layers {
		if l := &nm.Layers[i]; l.Texels < l.Need {
			if p := part(l.Path); p != first && (len(others) == 0 || others[len(others)-1] != p) {
				others = append(others, p)
			}
		}
	}
	stripes := worst.Need == scenesculpt.SculptStripeMinTexels
	lower := " or lower its octaves"
	loss := "the map aliases the layer into noise"
	if stripes {
		lower, loss = "", "the map fades the stripes"
		if worst.Texels <= scenesculpt.SculptStripeGoneTexels {
			loss = "the map leaves the stripes out"
		}
	}
	also := ""
	switch n := len(others); {
	case n > 3:
		also = fmt.Sprintf("; it is too coarse for %s and %d more parts too", strings.Join(others[:3], ", "), n-3)
	case n > 0:
		also = "; it is too coarse for " + strings.Join(others, ", ") + " too"
	}
	fix := fmt.Sprintf("use -normal-map %d, or raise the layer's scale%s", carry, lower)
	if most {
		fix = fmt.Sprintf("raise the layer's scale%s, since even a %d-texel map gives its finest octave fewer than %g texels on this surface, or make it layer: mesh at a resolution that samples it", lower, scenecore3.MaxTextureSize, worst.Need)
	}
	line, col := scenesculpt.SculptFieldLine(raw, worst.Path)
	return []diag.Diagnostic{{
		Severity: diag.Warning,
		Code:     diag.CodeSculptNormalMapCoarse,
		Stage:    diag.StageExport,
		File:     file,
		Line:     line,
		Column:   col,
		Field:    worst.Path,
		Object:   object,
		Message:  fmt.Sprintf("%s is too fine for the %d-texel normal map, which spans its detail's finest octave (%.3g m) with %.2g texels, fewer than the %g it needs, so %s%s", first, nm.Size, worst.Finest, worst.Texels, worst.Need, loss, also),
		Fix:      fix,
	}}
}
