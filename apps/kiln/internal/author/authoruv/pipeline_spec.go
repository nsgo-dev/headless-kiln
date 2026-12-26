package authoruv

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"

// pipelineFormat describes *.pipeline.yaml, which clicore.ParsePipelineYAML reads key by key.
func pipelineFormat() *formspec.Format {
	paths := formspec.List(formspec.Str())
	step := &formspec.Object{Name: "step", Fields: []formspec.Field{
		formspec.Key("command", formspec.Str()).Req().Note("kiln command, such as sculpt; for gen, args start with its operation, such as [mesh, rock]"),
		formspec.Key("args", paths).Note("its arguments and flags, one item each"),
		formspec.Key("inputs", paths).Note("every file, directory or glob it reads; an undeclared one is not noticed when it changes"),
		formspec.Key("outputs", paths).Req().Note("files and directories it writes, in the pipeline file's directory"),
		formspec.Key("deps", paths).Note("steps to run first, besides those that write its inputs"),
	}}
	return &formspec.Format{
		Name:  "pipeline",
		Title: "kiln pipeline: *.pipeline.yaml, kiln steps rebuilt only when their command, inputs or outputs changed; run with kiln pipeline build <file>, print the order with kiln pipeline graph <file>",
		Notes: []string{
			"Types: s string, [t] list, {name:t} mapping. ! required. Paths are relative to the pipeline file, in args too. A step name holds letters, digits, '.', '_' and '-'.",
		},
		Root: &formspec.Object{Name: "pipeline", Fields: []formspec.Field{formspec.Key("steps", formspec.Map(formspec.Ref(step))).Req()}},
		Example: `steps:
  rock:
    command: sculpt
    args: [rock.sculpt.yaml, -o, out/rock.glb]
    inputs: [rock.sculpt.yaml]
    outputs: [out/rock.glb]
  lods:
    command: lodgen
    args: [out/rock.glb, -preset, prop, -o, out/rock_lods.glb]
    inputs: [out/rock.glb]
    outputs: [out/rock_lods.glb]
`,
	}
}
