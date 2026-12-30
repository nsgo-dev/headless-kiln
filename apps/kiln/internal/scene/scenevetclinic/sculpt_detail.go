package scenevetclinic

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// SculptDetailDiagnostics warns, with sculpt-detail-undersampled on the layer's line, about every mesh detail layer whose wavelength is under 4 voxels or whose finest octave is under 2, which the grid aliases into blotches or loses. A repeated primitive's layer is reported once, for the first copy that undersamples it. The fix names the resolution that samples it. A sculpt whose normal map is baked keeps such a layer in the map, so kiln sculpt then calls SculptDetailBaked on them.
func SculptDetailDiagnostics(file string, data []byte, f *sceneclothedit2.SculptField) []diag.Diagnostic {
	var out []diag.Diagnostic
	seen := map[[2]int]bool{}
	// sf is the grid that samples the detail, the main solid's or a separate shell's, and setRes the key that sets its resolution.
	check := func(owner string, key [2]int, c *scenesculpt.CompiledDetail, sf *sceneclothedit2.SculptField, setRes string) {
		for k := range c.Layers {
			l := &c.Layers[k]
			if l.Normal {
				// A normal layer is never meshed; the normal map's texels sample it.
				continue
			}
			need := scenesculpt.DetailNeeds(l, c.S)
			if need >= sf.InternalVoxel || seen[[2]int{key[0], key[1]*scenesculpt.SculptMaxDetailLayers + k}] {
				continue
			}
			seen[[2]int{key[0], key[1]*scenesculpt.SculptMaxDetailLayers + k}] = true
			field := scenesculpt.SubPath(owner, "detail", k)
			line, col := scenesculpt.SculptFindField(data, field)
			fix := fmt.Sprintf("bake it with kiln sculpt -normal-map 2048, or raise the layer's scale: even resolution %d cannot sample it", scenesculpt.SculptMaxResolution)
			if res := sf.ResolutionFor(need); res > 0 {
				fix = fmt.Sprintf("bake it with kiln sculpt -normal-map 2048, set %s to %d or more, or raise the layer's scale", setRes, res)
			}
			kind := [...]string{"fbm", "ridged", "stripes", "voronoi", "cracks"}[l.Kind]
			out = append(out, diag.Diagnostic{
				Severity: diag.Warning,
				Code:     diag.CodeSculptDetailUndersampled,
				Stage:    diag.StageBuild,
				File:     file,
				Line:     line,
				Column:   col,
				Field:    field,
				Message:  fmt.Sprintf("%s (%s, scale %.3g m, %d octaves) needs voxels of %.3g m or less, 4 across its wavelength and 2 across its finest octave, but resolution %d samples %.3g m, so the mesh aliases it into blotches or loses it", f.Tag(field), kind, l.Scale*c.S, l.Octaves, need, sf.Res, sf.InternalVoxel),
				Fix:      fix,
			})
		}
	}
	if f.Detail != nil {
		sf, setRes := f, "resolution"
		if f.NoMain && len(f.Shells) > 0 {
			sf = f.Shells[0].Field
			setRes = "resolution"
			if sf.ResKey != "" {
				setRes = fmt.Sprintf("group %q's resolution", f.Groups[f.Shells[0].Group].Name)
			}
		}
		for k := range f.Shells {
			if mf := f.Shells[k].Field; mf.InternalVoxel > sf.InternalVoxel {
				sf = mf
				setRes = "resolution"
				if mf.ResKey != "" {
					setRes = fmt.Sprintf("group %q's resolution", f.Groups[f.Shells[k].Group].Name)
				}
			}
		}
		check("", [2]int{2, 0}, f.Detail, sf, setRes)
	}
	for i := range f.Prims {
		if c := f.Prims[i].Detail; c != nil {
			sf, setRes := f.GridOf(i)
			check(f.Paths[i], [2]int{0, f.Srcs[i]}, c, sf, setRes)
		}
	}
	for g := range f.Groups {
		c := f.Groups[g].Detail
		if c == nil || len(f.Groups[g].Members) == 0 {
			continue
		}
		// A separate group's members may be sampled on shells of their own (shells: member); the coarsest of them decides.
		sf, setRes := f.GridOf(int(f.Groups[g].Members[0]))
		for _, m := range f.Groups[g].Members[1:] {
			if mf, mr := f.GridOf(int(m)); mf.InternalVoxel > sf.InternalVoxel {
				sf, setRes = mf, mr
			}
		}
		check(fmt.Sprintf("groups[%d]", g), [2]int{1, g}, c, sf, setRes)
	}
	return out
}

// SculptDetailBaked turns the sculpt-detail-undersampled warnings of ds into notes: a baked normal map samples each texel of the full field, so it holds the layers the mesh cannot, and sculpt-normal-map-coarse warns of one too fine for the map too.
func SculptDetailBaked(ds []diag.Diagnostic) {
	for i := range ds {
		if d := &ds[i]; d.Code == diag.CodeSculptDetailUndersampled && d.Severity == diag.Warning {
			d.Severity = diag.Info
			d.Message += "; the baked normal map holds it"
		}
	}
}
