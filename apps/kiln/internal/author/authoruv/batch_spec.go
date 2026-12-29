package authoruv

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"go.yaml.in/yaml/v3"
)

// MaxBuildVariants bounds the variants one batch build job expands into.
const MaxBuildVariants = 10000

// SeedList is a batch build job's seeds: one integer, a list of them, or an inclusive range written "a..b".
type SeedList []int64

func (s *SeedList) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.SequenceNode:
		var v []int64
		if err := n.Decode(&v); err != nil {
			return err
		}
		*s = v
		return nil
	case yaml.ScalarNode:
		if v, err := strconv.ParseInt(n.Value, 10, 64); err == nil {
			*s = SeedList{v}
			return nil
		}
		lo, hi, ok := strings.Cut(n.Value, "..")
		a, errA := strconv.ParseInt(strings.TrimSpace(lo), 10, 64)
		b, errB := strconv.ParseInt(strings.TrimSpace(hi), 10, 64)
		if !ok || errA != nil || errB != nil || b < a {
			return fmt.Errorf("line %d: seeds must be an integer, a list of integers or a range a..b with a <= b, got %q", n.Line, n.Value)
		}
		if b-a >= MaxBuildVariants {
			return fmt.Errorf("line %d: seeds %q gives more than %d variants", n.Line, n.Value, MaxBuildVariants)
		}
		for v := a; v <= b; v++ {
			*s = append(*s, v)
		}
		return nil
	}
	return fmt.Errorf("line %d: seeds must be an integer, a list of integers or a range a..b", n.Line)
}

// BatchManifest is the YAML file read by `kiln batch`.
type BatchManifest struct {
	Scene string `yaml:"scene"`
	Anim  string `yaml:"anim"`
	Size  string `yaml:"size"`
	FPS   int    `yaml:"fps"`
	// BuildManifest is where the outputs of build jobs are listed (default out/<batch file name>.variants.json).
	BuildManifest string     `yaml:"buildManifest"`
	Jobs          []BatchJob `yaml:"jobs"`
}

// BatchJob is one render or variant-build job inside a BatchManifest.
type BatchJob struct {
	Name string `yaml:"name"`
	// Build makes the job build this *.sculpt.yaml, *.assembly.yaml or *.cad.yaml file to o instead of rendering, once per variant: each combination of Matrix's values, by each of Seeds.
	Build  string               `yaml:"build"`
	Params map[string]float64   `yaml:"params"`
	Matrix map[string][]float64 `yaml:"matrix"`
	Seeds  SeedList             `yaml:"seeds"`
	// Flags are more flags of the build command, such as -resolution 32.
	Flags          []string `yaml:"flags"`
	Scene          string   `yaml:"scene"`
	Anim           string   `yaml:"anim"`
	Out            string   `yaml:"o"`
	Size           string   `yaml:"size"`
	SS             int      `yaml:"ss"`
	MSAA           int      `yaml:"msaa"`
	Camera         string   `yaml:"camera"`
	View           string   `yaml:"view"`
	FrameObject    string   `yaml:"frameObject"`
	T              *float64 `yaml:"t"`
	Frame          int      `yaml:"frame"`
	FPS            int      `yaml:"fps"`
	Format         string   `yaml:"format"`
	Shading        string   `yaml:"shading"`
	Passes         []string `yaml:"passes"`
	Wireframe      bool     `yaml:"wireframe"`
	WireframeColor string   `yaml:"wireframeColor"`
	Grid           bool     `yaml:"grid"`
	Bounds         bool     `yaml:"bounds"`
	Guides         bool     `yaml:"guides"`
	Stamp          bool     `yaml:"stamp"`
	Studio         bool     `yaml:"studio"`
	Transparent    bool     `yaml:"transparent"`
	Exposure       *float64 `yaml:"exposure"`
	ToneMap        string   `yaml:"tonemap"`
	Gamma          float64  `yaml:"gamma"`
	Isolate        []string `yaml:"isolate"`
	Hide           []string `yaml:"hide"`
	Stereo         string   `yaml:"stereo"`
	IPD            *float64 `yaml:"ipd"`
	Convergence    float64  `yaml:"convergence"`
	Renderer       string   `yaml:"renderer"`
	Adaptive       *float64 `yaml:"adaptive"`
	SPP            int      `yaml:"spp"`
	Bounces        int      `yaml:"bounces"`
	// Seed is the path tracer's seed in a render job and the file's seed in a build job.
	Seed *int64 `yaml:"seed"`
}

var batchNotes = map[string]formspec.Note{
	"BatchManifest":               {Doc: "Defaults the jobs share."},
	"BatchManifest.scene":         {Doc: "scene of jobs without one"},
	"BatchManifest.size":          {Default: "960x540", Doc: "WxH"},
	"BatchManifest.buildManifest": {Default: "out/<file>.variants.json", Doc: "lists build outputs with params, seed, sha256"},
	"BatchManifest.jobs":          {Required: true, Doc: "run in order; consecutive build jobs side by side (-workers)"},
	"BatchJob":                    {Doc: "A render job, or with build a build job taking only name, build, o, params, matrix, seed, seeds, flags."},
	"BatchJob.name":               {Doc: "default job-N, or the build file's name"},
	"BatchJob.build":              {Doc: "*.sculpt.yaml, *.assembly.yaml or *.cad.yaml to build per variant"},
	"BatchJob.params":             {Doc: "-param values"},
	"BatchJob.matrix":             {Doc: "a variant per combination"},
	"BatchJob.seeds":              {Doc: "a variant per seed"},
	"BatchJob.flags":              {Doc: "more build flags, e.g. [-resolution, '32']"},
	"BatchJob.o":                  {Doc: "output; a render job fills in {name} {i}, a build job also {variant} {seed} {<param>} or adds _<variant>; default out/<name>.png|.glb"},
	"BatchJob.seed":               {Doc: "render: path tracer's; build: the file's"},
	"BatchJob.size":               {Doc: "WxH"},
	"BatchJob.view":               {Doc: "as kiln render -view"},
	"BatchJob.t":                  {Unit: "s"},
}

var (
	batchFormatOnce sync.Once
	batchFormatDesc *formspec.Format
	batchFormatErr  error
)

// BatchFormat returns the description of kiln batch's job files, read from the Go types kiln batch decodes.
func BatchFormat() (*formspec.Format, error) {
	batchFormatOnce.Do(func() {
		root, _, err := formspec.FromStruct(reflect.TypeFor[BatchManifest](), formspec.StructOptions{
			Name: func(n string) string {
				if n == "BatchManifest" {
					return "File"
				}
				return "Job"
			},
			Types: map[reflect.Type]*formspec.Type{
				reflect.TypeFor[SeedList](): formspec.AnyOf(formspec.Int(), formspec.List(formspec.Int()), formspec.Str()).Labeled("i|[i]|'a..b'"),
			},
			Notes: batchNotes,
		})
		if err != nil {
			batchFormatErr = err
			return
		}
		batchFormatDesc = &formspec.Format{
			Name:  "batch",
			Title: "kiln batch: a YAML queue of render jobs and of build jobs that build sculpt, assembly or CAD variants over params and seeds; run with kiln batch <file>",
			Notes: []string{
				"Inputs resolve against this file's directory first, outputs against the working directory. Types: s string, b bool, i integer, n number, [t] list, {name:t} mapping. ! required, =default.",
				"Render keys mirror kiln render's flags, camelCased. A build job's variants are its matrix's combinations (names sorted, first outermost) times its seeds; the same file builds the same outputs and manifest.",
			},
			Root: root,
			Example: `scene: bike.scene.yaml
size: 480x270
jobs:
  - {name: front, view: front}
  - {name: hero, camera: hero, renderer: pathtrace, spp: 64}
  - name: rock
    build: rock.sculpt.yaml
    seeds: 1..20
    matrix: {size: [0.8, 1.2]}
`,
		}
	})
	return batchFormatDesc, batchFormatErr
}
