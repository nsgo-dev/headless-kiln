package cli

import (
	"reflect"
	"sync"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec"
)

var batchNotes = map[string]formspec.Note{
	"batchManifest":               {Doc: "Defaults the jobs share."},
	"batchManifest.scene":         {Doc: "scene of jobs without one"},
	"batchManifest.size":          {Default: "960x540", Doc: "WxH"},
	"batchManifest.buildManifest": {Default: "out/<file>.variants.json", Doc: "lists build outputs with params, seed, sha256"},
	"batchManifest.jobs":          {Required: true, Doc: "run in order; consecutive build jobs side by side (-workers)"},
	"batchJob":                    {Doc: "A render job, or with build a build job taking only name, build, o, params, matrix, seed, seeds, flags."},
	"batchJob.name":               {Doc: "default job-N, or the build file's name"},
	"batchJob.build":              {Doc: "*.sculpt.yaml, *.assembly.yaml or *.cad.yaml to build per variant"},
	"batchJob.params":             {Doc: "-param values"},
	"batchJob.matrix":             {Doc: "a variant per combination"},
	"batchJob.seeds":              {Doc: "a variant per seed"},
	"batchJob.flags":              {Doc: "more build flags, e.g. [-resolution, '32']"},
	"batchJob.o":                  {Doc: "output; {name} {variant} {seed} {i} {<param>}, or _<variant> added; default out/<name>.png|.glb"},
	"batchJob.seed":               {Doc: "render: path tracer's; build: the file's"},
	"batchJob.size":               {Doc: "WxH"},
	"batchJob.view":               {Doc: "as kiln render -view"},
	"batchJob.t":                  {Unit: "s"},
}

var (
	batchFormatOnce sync.Once
	batchFormatDesc *formspec.Format
	batchFormatErr  error
)

// batchFormat returns the description of kiln batch's job files, read from the Go types kiln batch decodes.
func batchFormat() (*formspec.Format, error) {
	batchFormatOnce.Do(func() {
		root, _, err := formspec.FromStruct(reflect.TypeFor[batchManifest](), formspec.StructOptions{
			Name: func(n string) string {
				if n == "batchManifest" {
					return "File"
				}
				return "Job"
			},
			Types: map[reflect.Type]*formspec.Type{
				reflect.TypeFor[seedList](): formspec.AnyOf(formspec.Int(), formspec.List(formspec.Int()), formspec.Str()).Labeled("i|[i]|'a..b'"),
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
