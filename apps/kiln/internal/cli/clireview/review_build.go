package clireview

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshobservatory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/partnodes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenesurface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// reviewBuilds is how many files kiln review builds at the same time: a sculpt uses all cores and much memory by itself.
const reviewBuilds = 4

// reviewBuild is what kiln review makes one model of before it looks at it.
type reviewBuild struct {
	files []string
	vars  clicore.ModelVars
	// out is the .glb to write, or empty for one that is only looked at.
	out string
	// textured gives the flat-coloured materials of CAD files and assemblies the detail kiln texture -auto gives them, with these settings.
	textured bool
	wear     float64
	as       []scenesurface.As
	skip     []string
	ground   bool
	// maps are the texels across the colour and normal maps of a sculpt, 0 for what kiln sculpt picks, and device is what bakes them, as sculptFlags takes it.
	maps   int
	device string
	// draft builds sculpts as kiln sculpt -draft does, for a model that is only looked at.
	draft bool
}

// reviewInput is one file of a build and what it made.
type reviewInput struct {
	file string
	// glb is the model it made, and built that model loaded, which only the joining of several files needs.
	glb   string
	built *scenemodel.Built
	parts []reviewPart
	// raised is how far -ground moved a finished model up, in metres.
	raised float64
	ds     []diag.Diagnostic
	use    climesh.BuildCacheUse
	err    error
	// rest is what is still to do once the shapes of all files are known to build, which takes longer than building them: textures, and sculpts.
	rest func()
}

// failed reports whether in did not build.
func (in *reviewInput) failed() bool { return in.err != nil || diag.HasErrors(in.ds) }

// run builds the files and joins them into one .glb, whose path it returns with the inputs. Files that do not build stop it, all of them named, before any is textured or sculpted.
func (b *reviewBuild) run(a *cliassemble2.App, dir string) (string, []reviewInput, []diag.Diagnostic, error) {
	inputs := make([]reviewInput, len(b.files))
	slots := make(chan struct{}, min(reviewBuilds, runtime.GOMAXPROCS(0)))
	each := func(do func(i int, in *reviewInput)) {
		var wg sync.WaitGroup
		for i := range inputs {
			wg.Go(func() {
				slots <- struct{}{}
				defer func() { <-slots }()
				do(i, &inputs[i])
			})
		}
		wg.Wait()
	}
	each(func(i int, in *reviewInput) {
		in.file = b.files[i]
		b.build(a, in, filepath.Join(dir, strconv.Itoa(i)))
	})
	if !slices.ContainsFunc(inputs, func(in reviewInput) bool { return in.failed() }) {
		each(func(_ int, in *reviewInput) {
			if in.rest != nil {
				in.rest()
			}
		})
	}
	var ds []diag.Diagnostic
	for i := range inputs {
		ds = append(ds, inputs[i].ds...)
	}
	ds = b.unusedPairs(ds)
	if err := inputError(inputs, ds); err != nil || diag.HasErrors(ds) {
		return "", nil, ds, err
	}
	glb := inputs[0].glb
	if len(inputs) > 1 {
		raw, more, err := b.joined(inputs)
		if ds = append(ds, more...); err != nil || diag.HasErrors(ds) {
			return "", nil, ds, err
		}
		glb = filepath.Join(dir, "joined.glb")
		if err := os.WriteFile(glb, raw, 0o644); err != nil {
			return "", nil, ds, err
		}
	}
	return glb, inputs, ds, nil
}

// inputError is the errors of inputs that ds do not hold.
func inputError(inputs []reviewInput, ds []diag.Diagnostic) error {
	var errs []error
	for i := range inputs {
		if inputs[i].err != nil {
			errs = append(errs, inputs[i].err)
		}
	}
	if len(errs) == 1 && !diag.HasErrors(ds) {
		return errs[0]
	}
	return errors.Join(errs...)
}

// loadInputs loads the models of inputs, which are built.
func loadInputs(inputs []reviewInput) ([]diag.Diagnostic, error) {
	var wg sync.WaitGroup
	said := make([][]diag.Diagnostic, len(inputs))
	for i := range inputs {
		in := &inputs[i]
		wg.Go(func() {
			sc, ds, err := climesh.LoadMeshInputPacked(in.glb)
			if in.err = err; sc == nil || sc.Built == nil || diag.HasErrors(ds) {
				said[i] = renamed(ds, in.glb, in.file)
				if in.err == nil && !diag.HasErrors(ds) {
					in.err = fmt.Errorf("%s built no model", in.file)
				}
				return
			}
			in.built, in.parts = sc.Built, modelParts(sc.Built)
		})
	}
	wg.Wait()
	ds := slices.Concat(said...)
	return ds, inputError(inputs, ds)
}

// write puts the model at glb, which run made, where it was asked for. Of a CAD file it is looked at with a node for every part, so that the findings name them, and written with one for each group, which it counts. What a build draws with is then written once.
func (b *reviewBuild) write(glb string) (*partnodes.Count, *partnodes.Weight, error) {
	raw, err := os.ReadFile(glb)
	if err != nil {
		return nil, nil, err
	}
	kind, _ := cliassemble2.ModelBuilder(b.files[0])
	alone := len(b.files) == 1
	if alone && kind == "cad" {
		if raw, _, err = partnodes.Group(raw); err != nil {
			return nil, nil, err
		}
	}
	var weight *partnodes.Weight
	if !alone || kind != "" {
		// A sculpt may be rigged next, which goes by the names of its materials, and it has painted their colours into its maps.
		light, w, err := partnodes.Light(raw, !alone || kind != "sculpt")
		if err != nil {
			return nil, nil, err
		}
		raw, weight = light, &w
	}
	var count *partnodes.Count
	if alone && kind == "cad" {
		c, err := partnodes.CountOf(raw)
		if err != nil {
			return nil, nil, err
		}
		count = &c
	}
	if err := os.MkdirAll(filepath.Dir(b.out), 0o755); err != nil {
		return nil, nil, err
	}
	return count, weight, mediaexr.WriteFile(b.out, raw)
}

// build makes the .glb of one file in dir, or takes the file itself when it is one.
func (b *reviewBuild) build(a *cliassemble2.App, in *reviewInput, dir string) {
	if in.err = os.Mkdir(dir, 0o755); in.err != nil {
		return
	}
	in.glb = filepath.Join(dir, clicore.SanitizeFilePart(clicore.SceneBase(in.file))+".glb")
	kind, _ := cliassemble2.ModelBuilder(in.file)
	switch {
	case kind != "":
		b.model(in, kind)
	case !clispatial.IsModelFile(in.file):
		in.ds, in.err = runQuiet(a, cliassemble3.ExportCommand, "-o", in.glb, in.file)
	case strings.EqualFold(filepath.Ext(in.file), ".glb"):
		in.glb = in.file
	default:
		in.ds, in.err = runQuiet(a, cliassemble3.ConvertCommand, "-o", in.glb, in.file)
	}
	if b.ground && len(b.files) == 1 && kind != "cad" && kind != "sculpt" && in.err == nil && !diag.HasErrors(in.ds) {
		in.stand(dir)
	}
}

// model builds a file that kiln makes a model from, with the detail of its materials, which the build cache keeps as well.
func (b *reviewBuild) model(in *reviewInput, kind string) {
	var flags []string
	if b.ground && len(b.files) == 1 && kind != "assemble" {
		flags = append(flags, "-ground")
	}
	if kind == "cad" {
		flags = append(flags, cliassemble2.PartsFlag)
	}
	build := func() { in.ds, in.use, in.err = cliassemble2.BuildModelFile(in.file, in.glb, b.vars, flags...) }
	if kind == "sculpt" {
		flags = append(flags, sculptFlags(b.maps, b.device, b.draft)...)
		if len(b.files) == 1 {
			build()
			return
		}
		raw, err := os.ReadFile(in.file)
		if in.err = err; err != nil {
			return
		}
		if in.ds = authorbuild.CheckSculpt(context.Background(), in.file, raw, b.vars.SceneVars()); len(in.ds) == 0 {
			in.rest = build
		}
		return
	}
	if !b.textured {
		build()
		return
	}
	var cache *clicore.BuildCache
	if !b.vars.NoCache {
		key := append(append(b.vars.Args(), flags...), fmt.Sprintf("wear=%g", b.wear), "skip="+strings.Join(b.skip, ","))
		for _, p := range b.as {
			key = append(key, p.Material+"="+string(p.Surface))
		}
		cache = clicore.OpenBuildCache(in.file, kind+"+texture", key)
	}
	if glb, ds, ok := cache.Lookup(); ok {
		in.ds, in.use, in.err = ds, climesh.BuildCacheHit, os.WriteFile(in.glb, glb, 0o644)
		return
	}
	plain := filepath.Join(filepath.Dir(in.glb), "plain", filepath.Base(in.glb))
	if in.err = os.Mkdir(filepath.Dir(plain), 0o755); in.err != nil {
		return
	}
	if in.ds, in.use, in.err = cliassemble2.BuildModelFile(in.file, plain, b.vars, flags...); !in.failed() {
		in.rest = func() { b.texture(in, plain, cache) }
	}
}

// texture gives the model at plain, built from in's file, the detail of its materials and keeps it in cache.
func (b *reviewBuild) texture(in *reviewInput, plain string, cache *clicore.BuildCache) {
	sc, ds, _, err := clibakemaps.LoadBakeInput(plain)
	if err != nil || sc == nil || diag.HasErrors(ds) {
		in.ds, in.err = append(in.ds, renamed(ds, plain, in.file)...), err
		return
	}
	named := func(p *scenemodel.Part) string { return sceneexportmesh.MaterialName(p, nil) }
	// One list serves all files, so a name that this one lacks is no mistake by itself.
	var skip, unused []string
	for _, p := range b.skip {
		if hasMaterial(sc.Built, named, p) {
			skip = append(skip, p)
		} else {
			unused = append(unused, "-skip "+p)
		}
	}
	o := scenesurface.Options{Strength: 1, Wear: b.wear, As: b.as, Skip: skip}
	if !b.vars.NoCache {
		o.Kept = clicore.KeptTiles()
	}
	res, err := scenesurface.Dress(context.Background(), sc.Built, o, named)
	if err != nil {
		in.err = fmt.Errorf("%s: %w", in.file, err)
		return
	}
	raw, err := sceneexportglb.EncodeGLBFull(sc.Built, scenefbx.ModelAnimations(sc.Built))
	if err == nil {
		raw, _, err = authorglb.SeparateCoplanar(raw)
	}
	if err == nil {
		err = os.WriteFile(in.glb, raw, 0o644)
	}
	if in.err = err; err != nil {
		return
	}
	for _, p := range res.Unused {
		unused = append(unused, "-as "+p.Material)
	}
	for _, p := range unused {
		in.ds = append(in.ds, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeTextureAsUnused, Stage: diag.StageMesh, File: in.file, Field: p,
			Message: fmt.Sprintf("%s: there is no such material; %s has %s", p, in.file, strings.Join(res.Materials, ", ")),
			Fix:     "give it the name of one of these",
		})
	}
	cache.Store(in.glb, in.ds)
}

// hasMaterial reports whether m has a material that pattern names.
func hasMaterial(m *scenemodel.Built, named func(*scenemodel.Part) string, pattern string) bool {
	for _, d := range m.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			if scenesurface.Matches(pattern, named(&d.Parts[i])) {
				return true
			}
		}
	}
	return false
}

// unusedPairs leaves of the warnings that a file lacks a material of -as or -skip those about materials that every textured file lacks, once each: one list serves them all.
func (b *reviewBuild) unusedPairs(ds []diag.Diagnostic) []diag.Diagnostic {
	files := 0
	for _, f := range b.files {
		if kind, _ := cliassemble2.ModelBuilder(f); kind != "" && kind != "sculpt" {
			files++
		}
	}
	lacking := map[string]int{}
	for _, d := range ds {
		if d.Code == diag.CodeTextureAsUnused {
			lacking[d.Field]++
		}
	}
	kept := map[string]bool{}
	return slices.DeleteFunc(ds, func(d diag.Diagnostic) bool {
		if d.Code != diag.CodeTextureAsUnused {
			return false
		}
		drop := lacking[d.Field] < files || kept[d.Field]
		kept[d.Field] = true
		return drop
	})
}

// join makes one model of the inputs where they stand, with one draw call a material. What is rigged keeps its nodes and skins.
func (b *reviewBuild) join(inputs []reviewInput) ([]byte, []diag.Diagnostic, error) {
	var ds []diag.Diagnostic
	rigged := false
	builts := make([]*scenemodel.Built, len(inputs))
	named := make([]scenescatter.MergePartInput, len(inputs))
	for i := range inputs {
		in := &inputs[i]
		builts[i], named[i] = in.built, scenescatter.MergePartInput{Name: clicore.SceneBase(in.file), Built: in.built}
		rig := scenefbx.ModelRig(in.built)
		rigged = rigged || rig.Skins > 0
		ds = append(ds, scenefbx.Rig{Clips: rig.Clips}.Dropped(in.file, "joining several files", "add the other files to the animated one with kiln socket -attach, which keeps its clips, and review the result")...)
	}
	opts := authormeshobservatory.MeshMergeOptions{Layout: authormeshobservatory.MeshMergeLayoutOrigin, DedupMaterials: true, MergeByMaterial: true, Ground: b.ground}
	var merged *scenemodel.Built
	var err error
	if rigged {
		merged, _, err = authormeshobservatory.MergeKeepingParts(named, opts)
	} else {
		merged, _, err = authormeshobservatory.MergeBuiltMeshes(builts, opts)
	}
	if err != nil {
		return nil, ds, err
	}
	raw, _, err := sceneexportglb.ExportGLB(merged, nil)
	if err == nil {
		// What one file laid flush with a part of another.
		raw, _, err = authorglb.SeparateCoplanar(raw)
	}
	return raw, ds, err
}

// runQuiet runs cmd for its diagnostics. The error is set when they do not say what failed.
func runQuiet(a *cliassemble2.App, cmd *cliassemble2.Command, args ...string) ([]diag.Diagnostic, error) {
	var out bytes.Buffer
	fs := flag.NewFlagSet("kiln "+cmd.Name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	exec := cmd.Define(&cliassemble2.App{Stdin: bytes.NewReader(nil), Stdout: &out, Stderr: io.Discard, ProbeBakeOpts: a.ProbeBakeOpts}, fs)
	if err := fs.Parse(append([]string{"-json"}, args...)); err != nil {
		return nil, err
	}
	err := exec(fs.Args())
	var doc clicore.JSONResult
	if json.Unmarshal(out.Bytes(), &doc) != nil {
		return nil, err
	}
	if err != nil && !diag.HasErrors(doc.Diagnostics) {
		if doc.Error != "" {
			err = fmt.Errorf("kiln %s: %s", cmd.Name, doc.Error)
		}
		return doc.Diagnostics, err
	}
	return doc.Diagnostics, nil
}

// renamed is ds with what they say about the file made for a moment said about the file it was made from.
func renamed(ds []diag.Diagnostic, from, to string) []diag.Diagnostic {
	out := slices.Clone(ds)
	for i := range out {
		if out[i].File == from {
			out[i].File = to
		}
		out[i].Message = strings.ReplaceAll(out[i].Message, from, to)
		out[i].Fix = strings.ReplaceAll(out[i].Fix, from, to)
	}
	return out
}

// authoredAt is the source file of what stands at p, the one whose smallest part around p is smallest, with its unit.
func authoredAt(inputs []reviewInput, p math3d.Vec3) (string, float64) {
	best, at := float32(0), -1
	for i := range inputs {
		for _, part := range inputs[i].parts {
			grow := part.box.Size().Len()*0.01 + 1e-4
			near := math3d.AABB{Min: part.box.Min.Sub(math3d.Vec3{X: grow, Y: grow, Z: grow}), Max: part.box.Max.Add(math3d.Vec3{X: grow, Y: grow, Z: grow})}
			if size := part.box.Size().Len(); near.Contains(p) && (at < 0 || size < best) {
				best, at = size, i
			}
		}
	}
	if at < 0 {
		return "", 1
	}
	path := authoredSource(inputs[at].file)
	return path, authoredUnit(path)
}
