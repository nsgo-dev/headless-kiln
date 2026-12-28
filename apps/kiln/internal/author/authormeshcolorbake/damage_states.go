package authormeshcolorbake

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DamageManifestVersion is the schema version of damage.json.
	DamageManifestVersion = 1
	// DefaultDamageStages is the default number of stages, intact included.
	DefaultDamageStages = 4
	// MaxDamageStages bounds the number of stages.
	MaxDamageStages = 16
	// DefaultDamageDecals is the default number of decals on the last stage.
	DefaultDamageDecals = 8
	// MaxDamageDecals bounds the number of decals on the last stage.
	MaxDamageDecals = 64
	// DefaultDamageChunks is the default number of Voronoi cells of the partial fracture.
	DefaultDamageChunks = 12
	// DefaultDamageMissing is the default share of the cells gone on the last stage.
	DefaultDamageMissing = 0.25
	// DefaultDamageTexSize is the default size of the stamped base color textures.
	DefaultDamageTexSize = 1024
	// DamageCapMaterialName names the material of the faces that close the holes missing pieces leave.
	DamageCapMaterialName = "damage_inner"

	// damageDentPerDiag and damageFreqPerDiag set the automatic dent depth and noise frequency against the bounds' diagonal; damageDecalPerDiag the automatic decal size.
	damageDentPerDiag  = 0.012
	damageFreqPerDiag  = 3.0
	damageDecalPerDiag = 0.25
)

// DamageHoleModes lists the ways the holes of missing pieces are finished: closed with cut faces, or left open.
var DamageHoleModes = []string{"cap", "keep"}

// DamageExportEngines lists the engines BuildDamageStates writes swap sidecars for.
var DamageExportEngines = []string{"unity", "unreal", "godot"}

// DefaultDamageDecalStyles are the mediatexdelight damage styles the decals cycle through.
var DefaultDamageDecalStyles = []string{mediatexdelight.TexDamageStyleScorch, mediatexdelight.TexDamageStyleCrack}

var damageStageNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// DamageOptions configures BuildDamageStates.
type DamageOptions struct {
	// Name is the asset stem recorded in damage.json and the sidecars (defaults to the input's).
	Name string
	// Stages is the number of stages, the intact one first (>= 2; 0 takes DefaultDamageStages).
	Stages int
	// StageNames names each stage and its file; empty takes intact, scuffed, damaged, wrecked and the like.
	StageNames []string
	// Thresholds is the health, in [0, 1], at or below which each stage shows; strictly decreasing from 1. Empty spaces them evenly.
	Thresholds []float64
	// Dent is the depth in metres of the dents on the last stage; negative picks one from the size of the model, 0 dents nothing.
	Dent float64
	// DentFrequency is the spatial frequency of the dent noise; 0 picks one from the size of the model.
	DentFrequency float64
	// Decals is the number of scorch and crack decals on the last stage; earlier stages carry a share of them.
	Decals int
	// DecalStyles are the mediatexdelight damage styles the decals cycle through; empty takes DefaultDamageDecalStyles.
	DecalStyles []string
	// DecalSize is a decal's width in metres; 0 picks one from the size of the model.
	DecalSize float64
	// TexSize is the size of the stamped base color texture (0 takes DefaultDamageTexSize).
	TexSize int
	// Chunks is the number of Voronoi cells of the partial fracture.
	Chunks int
	// Missing is the share, in [0, 1), of the cells gone on the last stage; 0 removes nothing.
	Missing float64
	// MissingFrom is the first stage with missing pieces; 0 takes the last two stages.
	MissingFrom int
	// Holes is how holes are finished: cap (the default) or keep.
	Holes string
	// Material is the destruct material preset whose interior colour the caps take and whose density weighs missing chunks.
	Material string
	// Impact is the world point damage grows from; nil picks a point on the upper surface from Seed.
	Impact *cadcore.Vec3
	// Seed drives the decal placement, the impact point, the fracture and the noise.
	Seed int64
	// Exports lists the engines, among DamageExportEngines, to write swap sidecars for.
	Exports []string
	// OpenModel returns the file system and name the scene loader reads the model at the absolute path abs by, such as a converted .glb served beside a model file of another format; nil reads abs from its directory as it is.
	OpenModel func(abs string) (fs.FS, string, error)
}

// DamageChunk is one Voronoi cell of the partial fracture that goes missing.
type DamageChunk struct {
	Name         string     `json:"name"`
	Volume       float64    `json:"volume"`
	MassKg       float64    `json:"massKg"`
	CenterOfMass [3]float64 `json:"centerOfMass"`
}

// DamageStage is one stage of damage.json: the model to swap in once health falls to Health.
type DamageStage struct {
	Index  int     `json:"index"`
	Name   string  `json:"name"`
	File   string  `json:"file"`
	Health float64 `json:"health"`
	// Dent is the dent noise amplitude in metres; MeanDisplacement and MaxDisplacement measure what it moved.
	Dent             float64 `json:"dent"`
	MeanDisplacement float64 `json:"meanDisplacement"`
	MaxDisplacement  float64 `json:"maxDisplacement"`
	Decals           int     `json:"decals"`
	// DecalCoverage is the percentage of the model's texels the decals paint.
	DecalCoverage float64 `json:"decalCoverage"`
	// Missing names every chunk gone by this stage; Debris holds those that go at it, where engines spawn falling pieces.
	Missing   []string      `json:"missing"`
	Debris    []DamageChunk `json:"debris"`
	Triangles int           `json:"triangles"`
	Materials int           `json:"materials"`
}

// DamageManifest is damage.json: the stages in order and how they were made.
type DamageManifest struct {
	Version     int           `json:"version"`
	Name        string        `json:"name"`
	Seed        int64         `json:"seed"`
	Stages      []DamageStage `json:"stages"`
	BoundsMin   [3]float64    `json:"boundsMin"`
	BoundsMax   [3]float64    `json:"boundsMax"`
	ImpactPoint [3]float64    `json:"impactPoint"`
	// Chunks is the number of cells of the partial fracture; 0 when no stage loses pieces.
	Chunks      int      `json:"chunks"`
	Holes       string   `json:"holes,omitempty"`
	Material    string   `json:"material,omitempty"`
	ExportFiles []string `json:"exportFiles,omitempty"`
	// Warnings say where the stages fall short of what was asked, such as holes left open on a model that is not one closed solid.
	Warnings []string `json:"warnings,omitempty"`
}

// DamageFile is one file BuildDamageStates writes, named relative to the output directory.
type DamageFile struct {
	Name string
	Data []byte
}

// DamageResult is what BuildDamageStates made: one model per stage, damage.json and the engine sidecars.
type DamageResult struct {
	Manifest     DamageManifest
	ManifestJSON []byte
	Models       []DamageFile
	Exports      []DamageFile
}

// DefaultDamageStageNames returns the stage names for n stages: intact first and wrecked last when there are more than two.
func DefaultDamageStageNames(n int) []string {
	switch n {
	case 2:
		return []string{"intact", "wrecked"}
	case 3:
		return []string{"intact", "damaged", "wrecked"}
	case 4:
		return []string{"intact", "scuffed", "damaged", "wrecked"}
	case 5:
		return []string{"intact", "scuffed", "dented", "damaged", "wrecked"}
	}
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf("stage_%02d", i)
	}
	if n > 0 {
		names[0] = "intact"
		names[n-1] = "wrecked"
	}
	return names
}

// DefaultDamageThresholds returns n evenly spaced health thresholds from 1 down.
func DefaultDamageThresholds(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = authormorph.Round6(1 - float64(i)/float64(n))
	}
	return out
}

// Normalize fills in the defaults of o and checks it, as BuildDamageStates does first.
func (o *DamageOptions) Normalize() error {
	if o.Stages == 0 {
		o.Stages = DefaultDamageStages
	}
	if o.Stages < 2 || o.Stages > MaxDamageStages {
		return fmt.Errorf("damage: stages must be in [2, %d], got %d", MaxDamageStages, o.Stages)
	}
	if len(o.StageNames) == 0 {
		o.StageNames = DefaultDamageStageNames(o.Stages)
	}
	if len(o.StageNames) != o.Stages {
		return fmt.Errorf("damage: %d stage names for %d stages", len(o.StageNames), o.Stages)
	}
	seen := map[string]bool{}
	for _, n := range o.StageNames {
		if !damageStageNameRE.MatchString(n) {
			return fmt.Errorf("damage: stage name %q must be letters, digits, _ and -", n)
		}
		if seen[strings.ToLower(n)] {
			return fmt.Errorf("damage: stage name %q is used twice", n)
		}
		seen[strings.ToLower(n)] = true
	}
	if len(o.Thresholds) == 0 {
		o.Thresholds = DefaultDamageThresholds(o.Stages)
	}
	if len(o.Thresholds) != o.Stages {
		return fmt.Errorf("damage: %d thresholds for %d stages", len(o.Thresholds), o.Stages)
	}
	if o.Thresholds[0] != 1 {
		return fmt.Errorf("damage: the intact stage's threshold must be 1, got %v", o.Thresholds[0])
	}
	for i := 1; i < len(o.Thresholds); i++ {
		t := o.Thresholds[i]
		if math.IsNaN(t) || t < 0 || t >= o.Thresholds[i-1] {
			return fmt.Errorf("damage: thresholds must fall strictly from 1 and stay >= 0, got %v after %v", t, o.Thresholds[i-1])
		}
	}
	if math.IsNaN(o.Dent) || math.IsInf(o.Dent, 0) {
		return fmt.Errorf("damage: dent must be finite, got %v", o.Dent)
	}
	if math.IsNaN(o.DentFrequency) || math.IsInf(o.DentFrequency, 0) || o.DentFrequency < 0 {
		return fmt.Errorf("damage: dent frequency must be >= 0, got %v", o.DentFrequency)
	}
	if o.Decals < 0 || o.Decals > MaxDamageDecals {
		return fmt.Errorf("damage: decals must be in [0, %d], got %d", MaxDamageDecals, o.Decals)
	}
	if len(o.DecalStyles) == 0 {
		o.DecalStyles = slices.Clone(DefaultDamageDecalStyles)
	}
	for i, s := range o.DecalStyles {
		st, err := mediatexdelight.ParseTexDamageStyle(s)
		if err != nil {
			return fmt.Errorf("damage: %w", err)
		}
		o.DecalStyles[i] = st
	}
	if math.IsNaN(o.DecalSize) || math.IsInf(o.DecalSize, 0) || o.DecalSize < 0 {
		return fmt.Errorf("damage: decal size must be >= 0, got %v", o.DecalSize)
	}
	if o.TexSize == 0 {
		o.TexSize = DefaultDamageTexSize
	}
	if o.TexSize < MinDecalStampTexSize || o.TexSize > MaxDecalStampTexSize {
		return fmt.Errorf("damage: tex size must be in [%d, %d], got %d", MinDecalStampTexSize, MaxDecalStampTexSize, o.TexSize)
	}
	if o.Chunks == 0 {
		o.Chunks = DefaultDamageChunks
	}
	if math.IsNaN(o.Missing) || o.Missing < 0 || o.Missing >= 1 {
		return fmt.Errorf("damage: missing must be in [0, 1), got %v", o.Missing)
	}
	if o.Missing > 0 && o.Chunks < 2 {
		return fmt.Errorf("damage: missing pieces need at least 2 chunks, got %d", o.Chunks)
	}
	if o.MissingFrom == 0 {
		o.MissingFrom = max(1, o.Stages-2)
	}
	if o.MissingFrom < 1 || o.MissingFrom >= o.Stages {
		return fmt.Errorf("damage: the first stage with missing pieces must be in [1, %d], got %d", o.Stages-1, o.MissingFrom)
	}
	if o.Holes == "" {
		o.Holes = "cap"
	}
	if !slices.Contains(DamageHoleModes, o.Holes) {
		return fmt.Errorf("damage: holes %q: want one of %s", o.Holes, strings.Join(DamageHoleModes, ", "))
	}
	if _, err := authormeshislands.LookupDestructMaterial(o.Material); err != nil {
		return fmt.Errorf("damage: %w", err)
	}
	for _, e := range o.Exports {
		if !slices.Contains(DamageExportEngines, e) {
			return fmt.Errorf("damage: unknown engine %q (want %s)", e, strings.Join(DamageExportEngines, ", "))
		}
	}
	return nil
}

// damageLoadBuilt loads the model at path as a fresh built scene.
func damageLoadBuilt(path string, open func(string) (fs.FS, string, error)) (*sceneclothedit1.Scene, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("damage: resolve input path: %w", err)
	}
	dir := filepath.Dir(abs)
	stem := mnoiSanitizeSlug(strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs)))
	if stem == "" {
		stem = "model"
	}
	var fsys fs.FS = os.DirFS(dir)
	name := filepath.Base(abs)
	if open != nil {
		if fsys, name, err = open(abs); err != nil {
			return nil, fmt.Errorf("damage: load %s: %w", path, err)
		}
	} else if _, err := os.Stat(abs); err != nil {
		return nil, fmt.Errorf("damage: load %s: %w", path, err)
	}
	wrapper := filepath.Join(dir, "_kiln_damage_wrapper.scene.yaml")
	sc, _, err := sceneclothedit1.LoadWrappedModel(wrapper, path, scenecore8.WrapModelYAML(stem, stem, name), scenecore2.LoadOptions{FS: fsys})
	if err != nil {
		return nil, fmt.Errorf("damage: load %s: %w", path, err)
	}
	return sc, nil
}

// damagePlan is what every stage shares: the decals in placement order, the fracture cells in removal order and the noise settings.
type damagePlan struct {
	opts       DamageOptions
	preset     authormeshislands.DestructMaterialPreset
	boundsMin  [3]float64
	boundsMax  [3]float64
	impact     cadcore.Vec3
	dent       float64
	freq       float64
	stamps     []DecalStampSpec
	cells      *damageCells
	order      []int // seed indices in removal order
	chunks     []DamageChunk
	capShards  []cadcore.FractureShard
	shardOwner []int
	uvOrigin   cadcore.Vec3
	uvScale    float64
	boxCells   bool
	warnings   []string
}

// BuildDamageStates makes progressive damage stages of the model at inPath: dents that deepen, scorch and crack decals that spread and, in the last stages, pieces of a partial Voronoi fracture that go missing, keeping the model's materials and UVs. Every stage is a whole model to swap in once health falls to its threshold, and the result is deterministic for a seed.
func BuildDamageStates(inPath string, opts DamageOptions) (*DamageResult, error) {
	if err := opts.Normalize(); err != nil {
		return nil, err
	}
	if opts.Name == "" {
		base := filepath.Base(inPath)
		opts.Name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	preset, _ := authormeshislands.LookupDestructMaterial(opts.Material)

	pristine, err := damageLoadBuilt(inPath, opts.OpenModel)
	if err != nil {
		return nil, err
	}
	tris := damageWorldTriangles(pristine.Built)
	if len(tris) == 0 {
		return nil, fmt.Errorf("damage: %s has no visible triangles", inPath)
	}
	plan := &damagePlan{opts: opts, preset: preset}
	lo, hi := damageTriBounds(tris)
	plan.boundsMin, plan.boundsMax = lo, hi
	diag := math.Sqrt((hi[0]-lo[0])*(hi[0]-lo[0]) + (hi[1]-lo[1])*(hi[1]-lo[1]) + (hi[2]-lo[2])*(hi[2]-lo[2]))
	if diag < 1e-9 {
		return nil, fmt.Errorf("damage: %s is degenerate", inPath)
	}

	plan.dent = opts.Dent
	if plan.dent < 0 {
		plan.dent = diag * damageDentPerDiag
	}
	plan.freq = opts.DentFrequency
	if plan.freq == 0 {
		plan.freq = damageFreqPerDiag / diag
	}

	rng := rand.New(rand.NewPCG(uint64(opts.Seed), 0x6b696c6e64616d67))
	samples := damageSurfaceSamples(tris, opts.Decals+1, rng)
	if opts.Impact != nil {
		plan.impact = *opts.Impact
	} else {
		plan.impact = samples[0].p
	}

	if opts.Decals > 0 {
		size := opts.DecalSize
		if size == 0 {
			size = diag * damageDecalPerDiag
		}
		stamps, err := damageStamps(samples[1:], size, opts, rng)
		if err != nil {
			return nil, err
		}
		plan.stamps = stamps
	}

	if opts.Missing > 0 {
		if err := plan.fracture(inPath); err != nil {
			return nil, err
		}
	}

	res := &DamageResult{}
	man := DamageManifest{
		Version:     DamageManifestVersion,
		Name:        opts.Name,
		Seed:        opts.Seed,
		BoundsMin:   authormeshislands.Vec3Arr6(cadcore.Vec3{X: lo[0], Y: lo[1], Z: lo[2]}),
		BoundsMax:   authormeshislands.Vec3Arr6(cadcore.Vec3{X: hi[0], Y: hi[1], Z: hi[2]}),
		ImpactPoint: authormeshislands.Vec3Arr6(plan.impact),
	}
	if plan.cells != nil {
		man.Chunks = len(plan.order)
		man.Holes = opts.Holes
		if plan.boxCells {
			man.Holes = "keep"
		}
		man.Material = preset.Name
	}
	removedBefore := 0
	for s := range opts.Stages {
		st, glb, err := plan.stage(inPath, s, removedBefore)
		if err != nil {
			return nil, err
		}
		removedBefore = len(st.Missing)
		res.Models = append(res.Models, DamageFile{Name: st.File, Data: glb})
		man.Stages = append(man.Stages, st)
	}
	exports, err := damageSidecars(man, opts.Exports)
	if err != nil {
		return nil, err
	}
	for _, f := range exports {
		man.ExportFiles = append(man.ExportFiles, f.Name)
	}
	man.Warnings = plan.warnings
	res.Exports = exports
	js, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("damage: marshal manifest: %w", err)
	}
	res.Manifest = man
	res.ManifestJSON = append(js, '\n')
	return res, nil
}

// stageShare is how far stage s is along the way from intact to the last stage, in [0, 1].
func (p *damagePlan) stageShare(s int) float64 {
	return float64(s) / float64(p.opts.Stages-1)
}

// removedAt returns how many cells are gone by stage s: none before MissingFrom, then a growing share reaching Missing of them on the last stage, at least one more per stage while cells remain.
func (p *damagePlan) removedAt(s int) int {
	if p.cells == nil || s < p.opts.MissingFrom {
		return 0
	}
	cands := len(p.order)
	most := min(max(int(math.Round(p.opts.Missing*float64(cands))), 1), cands-1)
	k := s - p.opts.MissingFrom + 1
	span := p.opts.Stages - p.opts.MissingFrom
	n := int(math.Round(float64(most) * float64(k) / float64(span)))
	return min(max(n, k), most)
}

func (p *damagePlan) stage(inPath string, s, removedBefore int) (DamageStage, []byte, error) {
	o := p.opts
	share := p.stageShare(s)
	st := DamageStage{
		Index:   s,
		Name:    o.StageNames[s],
		File:    o.StageNames[s] + ".glb",
		Health:  authormorph.Round6(o.Thresholds[s]),
		Missing: []string{},
		Debris:  []DamageChunk{},
	}
	sc, err := damageLoadBuilt(inPath, o.OpenModel)
	if err != nil {
		return st, nil, err
	}
	b := sc.Built

	if n := int(math.Round(float64(len(p.stamps)) * share)); n > 0 {
		cov, err := p.stampDecals(b, p.stamps[:n])
		if err != nil {
			return st, nil, fmt.Errorf("damage: stage %s: %w", st.Name, err)
		}
		st.Decals = n
		st.DecalCoverage = authormorph.Round6(cov)
	}

	if n := p.removedAt(s); n > 0 {
		if hasSkin(b) {
			return st, nil, errors.New("damage: missing pieces cannot cut a skinned model; use -missing 0")
		}
		removed := make([]bool, len(p.cells.seeds))
		for i, seed := range p.order[:n] {
			removed[seed] = true
			st.Missing = append(st.Missing, p.chunks[i].Name)
			if i >= removedBefore {
				st.Debris = append(st.Debris, p.chunks[i])
			}
		}
		p.cells.removed = removed
		damageCutBuilt(b, p.cells)
		if o.Holes == "cap" && !p.boxCells {
			if err := p.addCaps(b, removed); err != nil {
				return st, nil, err
			}
		}
	}

	if dent := p.dent * share; dent > 0 {
		before := damageSnapshotNormals(b)
		rep, err := ApplyMeshNoiseBuilt(b, MeshNoiseOptions{
			Type:             MeshNoiseTypeFBM,
			Axis:             MeshNoiseAxisNormal,
			Amplitude:        dent,
			Frequency:        p.freq,
			Octaves:          3,
			PinBottom:        true,
			Seed:             o.Seed,
			RecalcNormalsSet: true,
		})
		if err != nil {
			return st, nil, fmt.Errorf("damage: stage %s: %w", st.Name, err)
		}
		damageRecalcNormals(b, before)
		st.Dent = authormorph.Round6(dent)
		st.MeanDisplacement = authormorph.Round6(rep.MeanDisp)
		st.MaxDisplacement = authormorph.Round6(rep.MaxDisp)
	}

	st.Triangles, st.Materials = damageCounts(b)
	var anims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(b, 30)
	for _, mc := range clips {
		anims = append(anims, mc.Animation)
	}
	glb, _, err := sceneexportglb.ExportGLB(b, anims)
	if err != nil {
		return st, nil, fmt.Errorf("damage: export stage %s: %w", st.Name, err)
	}
	return st, glb, nil
}

func hasSkin(b *scenemodel.Built) bool {
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Skin != nil {
			return true
		}
		for _, p := range d.Parts {
			if p.Skin != nil {
				return true
			}
		}
	}
	return false
}

// fracture runs the partial fracture once: destruct's Voronoi cells over the model's closed solid, ordered by distance from the impact point so damage spreads from it.
func (p *damagePlan) fracture(inPath string) error {
	fopts := cadcore.FractureOptions{
		Pieces:        p.opts.Chunks,
		Seed:          p.opts.Seed,
		Impact:        &p.impact,
		ImpactBias:    authormeshislands.DefaultDestructRadialBias,
		InnerMaterial: DamageCapMaterialName,
	}
	var fres *cadcore.FractureResult
	solids, err := authormeshislands.LoadDestructSolids(inPath, true)
	if err == nil {
		fres, err = cadcore.FractureSolids(solids.United, fopts)
		if err != nil && solids.Parts != nil {
			if fres, err = cadcore.FractureSolids(solids.Parts, fopts); err == nil {
				p.warnings = append(p.warnings, "the model's overlapping parts could not be fractured as one solid and were fractured one by one, so the volume and mass of the debris count each overlap twice; make the model one closed mesh with kiln remesh first, or accept the heavier debris")
			}
		}
	}
	if err != nil {
		// A model of flat cards encloses no volume, and some solids are too intricate to cut; the cells then come from the bounding box, which still cuts the surface, but its cut faces would span empty space, so the holes stay open.
		lo, hi := p.boundsMin, p.boundsMax
		box, berr := cadcore.Box(max(hi[0]-lo[0], 1e-4), max(hi[1]-lo[1], 1e-4), max(hi[2]-lo[2], 1e-4))
		if berr != nil {
			return fmt.Errorf("damage: %w", berr)
		}
		box.Transform(cadcore.Mat4Translate(cadcore.Vec3{X: (lo[0] + hi[0]) / 2, Y: (lo[1] + hi[1]) / 2, Z: (lo[2] + hi[2]) / 2}))
		p.boxCells = true
		p.warnings = append(p.warnings, fmt.Sprintf("%v; missing pieces are cut by cells of its bounding box, their holes left open and their volumes approximate", strings.TrimPrefix(err.Error(), "damage: ")))
		if fres, err = cadcore.FractureSolids([]*cadcore.PolyMesh{box}, fopts); err != nil {
			return fmt.Errorf("damage: fracture: %w", err)
		}
	}
	// The cut runs on the loaded scene and the cells on the mesh file's triangles; both must sit in one frame.
	ib := fres.InputBounds
	for k, v := range [3][2]float64{{ib.Min.X, p.boundsMin[0]}, {ib.Min.Y, p.boundsMin[1]}, {ib.Min.Z, p.boundsMin[2]}} {
		if math.Abs(v[0]-v[1]) > 1e-3*(1+math.Abs(v[1])) {
			return fmt.Errorf("damage: the mesh and scene frames of the model disagree on axis %d (%v vs %v)", k, v[0], v[1])
		}
	}
	p.cells = &damageCells{seeds: fres.Seeds}
	p.capShards = fres.Shards
	p.shardOwner = make([]int, len(fres.Shards))
	vol := make([]float64, len(fres.Seeds))
	com := make([]cadcore.Vec3, len(fres.Seeds))
	for i, sh := range fres.Shards {
		o := p.cells.Nearest(sh.CenterOfMass, -1)
		p.shardOwner[i] = o
		vol[o] += sh.Volume
		com[o] = com[o].Add(sh.CenterOfMass.Scale(sh.Volume))
	}
	var cands []int
	for i := range fres.Seeds {
		if vol[i] > 0 {
			com[i] = com[i].Scale(1 / vol[i])
			cands = append(cands, i)
		}
	}
	if len(cands) < 2 {
		return errors.New("damage: the fracture made fewer than 2 chunks; raise -chunks")
	}
	slices.SortStableFunc(cands, func(a, b int) int {
		da, db := com[a].Sub(p.impact).LenSq(), com[b].Sub(p.impact).LenSq()
		switch {
		case da < db:
			return -1
		case da > db:
			return 1
		}
		return a - b
	})
	p.order = cands
	for _, c := range cands {
		p.chunks = append(p.chunks, DamageChunk{
			Name:         fmt.Sprintf("chunk_%03d", c),
			Volume:       authormeshchest.Sig6(vol[c]),
			MassKg:       authormeshchest.Sig6(vol[c] * p.preset.DensityKgM3),
			CenterOfMass: authormeshislands.Vec3Arr6(com[c]),
		})
	}
	bb := fres.InputBounds
	p.uvOrigin = bb.Center()
	p.uvScale = 1 / max(bb.Size().Len(), 1e-6)
	return nil
}

// damageSample is a point on the model's surface with its face normal.
type damageSample struct {
	p, n cadcore.Vec3
}

// damageSurfaceSamples picks n points on the model's surface, by area, from faces that do not face down, where damage is seen.
func damageSurfaceSamples(tris []damageTri, n int, rng *rand.Rand) []damageSample {
	cum := make([]float64, len(tris))
	var total float64
	for i, t := range tris {
		if t.n.Y > -0.3 {
			total += t.area
		}
		cum[i] = total
	}
	if total <= 0 {
		for i, t := range tris {
			total += t.area
			cum[i] = total
		}
	}
	out := make([]damageSample, n)
	for i := range out {
		x := rng.Float64() * total
		ti, _ := slices.BinarySearch(cum, x)
		ti = min(ti, len(tris)-1)
		t := tris[ti]
		u, v := rng.Float64(), rng.Float64()
		if u+v > 1 {
			u, v = 1-u, 1-v
		}
		p := t.p[0].Add(t.p[1].Sub(t.p[0]).Scale(u)).Add(t.p[2].Sub(t.p[0]).Scale(v))
		out[i] = damageSample{p: p, n: t.n}
	}
	return out
}

// damageStamps makes one projector per sample, cycling through the decal styles, each style's image drawn by mediatexdelight.GenerateTexDamage with its own seed.
func damageStamps(samples []damageSample, size float64, o DamageOptions, rng *rand.Rand) ([]DecalStampSpec, error) {
	stamps := make([]DecalStampSpec, len(samples))
	for i, s := range samples {
		style := o.DecalStyles[i%len(o.DecalStyles)]
		img, _, err := mediatexdelight.TexDamage(mediatexdelight.TexDamageOptions{
			Size:      256,
			Style:     style,
			Intensity: 1,
			Radius:    mediatexdelight.DefaultTexDamageRadius,
			Seed:      o.Seed + int64(i),
		})
		if err != nil {
			return nil, fmt.Errorf("damage: decal %d: %w", i+1, err)
		}
		up := [3]float64{0, 1, 0}
		if math.Abs(s.n.Y) > 0.9 {
			up = [3]float64{0, 0, 1}
		}
		stamps[i] = DecalStampSpec{
			Albedo:    image.Image(img),
			Origin:    [3]float64{s.p.X, s.p.Y, s.p.Z},
			HasOrigin: true,
			Dir:       [3]float64{-s.n.X, -s.n.Y, -s.n.Z},
			HasDir:    true,
			Up:        up,
			HasUp:     true,
			Size:      size * (0.75 + 0.5*rng.Float64()),
			Depth:     size * 0.5,
			RollDeg:   360 * rng.Float64(),
		}
	}
	return stamps, nil
}

// damageCounts returns the triangles and the distinct materials of b's visible parts.
func damageCounts(b *scenemodel.Built) (int, int) {
	tris := 0
	mats := map[uint32]bool{}
	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !mnoiNodeVisible(d.Node)) {
			continue
		}
		for _, p := range d.Parts {
			n := mnoiTriCount(p.Mesh)
			if n == 0 {
				continue
			}
			tris += n
			mats[p.MaterialID] = true
		}
	}
	return tris, len(mats)
}

// damageTri is a world-space triangle of a visible part.
type damageTri struct {
	p    [3]cadcore.Vec3
	n    cadcore.Vec3
	area float64
}

func damageWorldTriangles(b *scenemodel.Built) []damageTri {
	var out []damageTri
	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !mnoiNodeVisible(d.Node)) {
			continue
		}
		wm := math3d.Mat4Identity()
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
		}
		for _, part := range d.Parts {
			m := part.Mesh
			for _, t := range mnoiExtractTriangles(&m) {
				var tri damageTri
				for c := range 3 {
					w := wm.TransformPoint(m.Positions[t[c]])
					tri.p[c] = cadcore.Vec3{X: float64(w.X), Y: float64(w.Y), Z: float64(w.Z)}
				}
				cr := tri.p[1].Sub(tri.p[0]).Cross(tri.p[2].Sub(tri.p[0]))
				l := cr.Len()
				if l <= 1e-18 {
					continue
				}
				tri.n = cr.Scale(1 / l)
				tri.area = l / 2
				out = append(out, tri)
			}
		}
	}
	return out
}

func damageTriBounds(tris []damageTri) (lo, hi [3]float64) {
	lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, t := range tris {
		for _, p := range t.p {
			for k, v := range [3]float64{p.X, p.Y, p.Z} {
				lo[k], hi[k] = min(lo[k], v), max(hi[k], v)
			}
		}
	}
	return lo, hi
}

// stampDecals projects stamps onto b one material at a time, each into a base color texture of its own, so materials whose UVs share the same space keep apart. A material whose UVs leave [0, 1] or overlap would show a decal again wherever its texels repeat, so it is left unstamped with a warning. It returns the percentage of the stamped materials' texels the decals paint.
func (p *damagePlan) stampDecals(b *scenemodel.Built, stamps []DecalStampSpec) (float64, error) {
	for _, l := range sceneuvsets.ToFirst(b, nil) {
		p.warn("the damaged model cannot keep " + l.String())
	}
	type ref struct{ d, p int }
	groups := map[uint32][]ref{}
	for di, d := range b.Drawables {
		if d == nil || (d.Node != nil && !mnoiNodeVisible(d.Node)) {
			continue
		}
		for pi, pt := range d.Parts {
			if mnoiTriCount(pt.Mesh) > 0 {
				groups[pt.MaterialID] = append(groups[pt.MaterialID], ref{di, pi})
			}
		}
	}
	ids := make([]uint32, 0, len(groups))
	for id := range groups {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var stamped, covered int
	for _, id := range ids {
		refs := groups[id]
		name := b.Drawables[refs[0].d].Parts[refs[0].p].MaterialExportName()
		sub := &scenemodel.Built{}
		byDrawable := map[int]*scenemodel.Drawable{}
		var uvArea float64
		inRange := true
		for _, r := range refs {
			src := b.Drawables[r.d]
			sd := byDrawable[r.d]
			if sd == nil {
				sd = &scenemodel.Drawable{Node: src.Node, Object: src.Object}
				byDrawable[r.d] = sd
				sub.Drawables = append(sub.Drawables, sd)
			}
			pt := src.Parts[r.p]
			sd.Parts = append(sd.Parts, pt)
			a, ok := damageUVArea(pt.Mesh)
			uvArea += a
			inRange = inRange && ok
		}
		res, err := StampDecals(sub, DecalStampOptions{TexSize: p.opts.TexSize, Stamps: stamps})
		if err != nil {
			return 0, fmt.Errorf("material %s: %w", name, err)
		}
		texel := 1 / float64(p.opts.TexSize*p.opts.TexSize)
		if !inRange || uvArea > 1.15*float64(res.Report.CoveredTexels)*texel+0.01 {
			p.warn(fmt.Sprintf("material %s has UVs that leave [0, 1] or overlap, so it gets no decals; unwrap it first (kiln uv -project smart)", name))
			continue
		}
		covered += res.Report.CoveredTexels
		if res.Report.StampedPixels == 0 {
			continue
		}
		stamped += res.Report.StampedPixels
		tex := &scenemodel.Texture{Name: "damage_" + mnoiSanitizeSlug(name), Image: res.Albedo}
		for _, r := range refs {
			m := &b.Drawables[r.d].Parts[r.p].Material
			m.BaseColorTexture = tex
			m.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
		}
	}
	return 100 * float64(stamped) / float64(max(covered, 1)), nil
}

// damageUVArea returns the total UV area of m's triangles and whether every UV lies in [0, 1].
func damageUVArea(m render3d.Mesh) (float64, bool) {
	if len(m.UVs) != len(m.Positions) {
		return 0, false
	}
	const tol = 1e-3
	for _, uv := range m.UVs {
		if uv.X < -tol || uv.X > 1+tol || uv.Y < -tol || uv.Y > 1+tol {
			return 0, false
		}
	}
	var a float64
	for _, t := range mnoiExtractTriangles(&m) {
		u0, u1, u2 := m.UVs[t[0]], m.UVs[t[1]], m.UVs[t[2]]
		a += math.Abs(float64((u1.X-u0.X)*(u2.Y-u0.Y)-(u2.X-u0.X)*(u1.Y-u0.Y))) / 2
	}
	return a, true
}

// warn records w once.
func (p *damagePlan) warn(w string) {
	if !slices.Contains(p.warnings, w) {
		p.warnings = append(p.warnings, w)
	}
}
