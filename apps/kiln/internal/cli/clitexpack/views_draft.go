package clitexpack

import (
	"context"
	"errors"
	"os"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// draftTile is the side of a view tile with -draft: six of them, three to a row, make a sheet 1444x962, about the largest picture a vision model reads without shrinking it, and a character's face is still clear in one.
const draftTile = 480

// What a draft leaves out, by the kind of file.
const (
	draftSculptNote   = "draft: half the grid and smaller maps; kiln sculpt or kiln review -glb builds it in full"
	draftOutlineNote  = "draft: a coarse mesh whose thin parts are thickened and creases rounded, without normal detail, shapes or baked maps; run kiln check for stray pieces under a voxel off, buried primitives, unused cuts, overlapping surfaces and skin weights"
	draftCADNote      = "draft: textures at reduced size; the findings are kiln check's"
	draftAssemblyNote = "draft: coarse sculpts and textures at reduced size, without baked maps; run kiln check for the findings on each part's surface"
)

// loadSculptDraft loads the draft of the *.sculpt.yaml file at path that kiln review without -glb looks at too, from the build cache when one of them has built it. device is what bakes its maps, as sculptFlags takes it.
func loadSculptDraft(path string, vars clicore.ModelVars, device string, aspect float32) (*climesh.RenderInputs, error) {
	sc, ds, use, err := cliassemble2.LoadModelScene(path, "", aspect, vars, sculptFlags(draftMaps, device, true)...)
	if err != nil {
		return nil, err
	}
	return &climesh.RenderInputs{Sc: sc, Ds: ds, BuildCache: use}, nil
}

// loadDraft builds the *.sculpt.yaml, *.cad.yaml or *.assembly.yaml file at path at draft quality, lit and placed as loadModelScene stages the full build, with the findings that need no full mesh and a line on what the draft leaves out. It never touches the build cache.
func loadDraft(path string, vars clicore.ModelVars) (*climesh.RenderInputs, string, error) {
	ctx := context.Background()
	opts := authorbuild.BuildOptions{Quality: authorbuild.QualityDraft, StudioLighting: true, NoCenter: true, NoGround: true, Params: vars.Params, Seed: vars.Seed.Ptr()}
	res, err := authorglb.Build(ctx, path, opts)
	if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
		return nil, "", err
	}
	if err != nil || diag.HasErrors(res.Diagnostics) {
		return &climesh.RenderInputs{Ds: res.Diagnostics}, "", nil
	}
	in := &climesh.RenderInputs{Sc: res.Scene, Ds: res.Diagnostics}
	note := draftAssemblyNote
	switch {
	case clibakemaps.IsSculptFile(path):
		note = draftOutlineNote
		if in.Ds, err = authorglb.DraftSculptFindings(ctx, path, vars.SceneVars(), res.Scene); err != nil {
			return nil, "", err
		}
	case clicore.IsCADFile(path):
		note = draftCADNote
		if in.Ds, err = cadFindings(path, vars); err != nil {
			return nil, "", err
		}
	}
	pds, err := authorglb.PaletteFindings(ctx, path, "")
	if err != nil {
		return nil, "", err
	}
	in.Ds = append(in.Ds, pds...)
	diag.Sort(in.Ds)
	return in, note, nil
}

// cadFindings is what kiln check says of a *.cad.yaml file without flags; compiling its solids is all it costs.
func cadFindings(path string, vars clicore.ModelVars) ([]diag.Diagnostic, error) {
	m, ds, err := clispatial.LoadModelBuild(path, vars)
	if err != nil || m == nil {
		return ds, err
	}
	if m.BuildFindings != nil {
		if ds, err = m.BuildFindings(ds); err != nil {
			return nil, err
		}
	}
	cds, _ := clicore.ColliderFindings(path, m.Sc, 0)
	ds = append(ds, cds...)
	return append(ds, authorglb.CoplanarFindings(path, m.Sc, authorglb.SpatialLocator(m.Loc))...), nil
}

// requireDraftFile refuses a file -draft has nothing to build for.
func requireDraftFile(path string) error {
	if clibakemaps.IsSculptFile(path) || clicore.IsCADFile(path) || clicore.IsAssemblyFile(path) {
		return nil
	}
	if _, err := os.Stat(path); err != nil {
		return err
	}
	return clicore.Usagef("-draft builds a *.sculpt.yaml, *.cad.yaml or *.assembly.yaml file coarsely, and %s needs no build: leave it out, and pass -fast for a quick picture on the CPU", path)
}
