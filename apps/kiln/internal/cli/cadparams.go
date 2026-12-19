package cli

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/sceneassembly"
)

// paramFlag is the repeatable -param name=value flag: values for a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file's top-level params, in the file's units.
type paramFlag map[string]float64

func (p *paramFlag) String() string {
	if p == nil || len(*p) == 0 {
		return ""
	}
	parts := make([]string, 0, len(*p))
	for _, k := range sortedKeys(*p) {
		parts = append(parts, k+"="+strconv.FormatFloat((*p)[k], 'f', -1, 64))
	}
	return strings.Join(parts, ",")
}

func (p *paramFlag) Set(s string) error {
	name, val, ok := strings.Cut(s, "=")
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return fmt.Errorf("want name=value, got %q", s)
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("%s: want a finite number, got %q", name, val)
	}
	if *p == nil {
		*p = paramFlag{}
	}
	if _, dup := (*p)[name]; dup {
		return fmt.Errorf("%s is set twice", name)
	}
	(*p)[name] = v
	return nil
}

// cadParamUsage is -param of the commands that pass it only to a *.cad.yaml file.
const cadParamUsage = "set a *.cad.yaml file's top-level param to `name=value`, in the file's units; repeatable"

const paramUsage = "set a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file's top-level param to `name=value`, in the file's units; repeatable"

// seedFlag is -seed N: the seed of a *.sculpt.yaml or *.assembly.yaml file's rand, randint and jitter calls, replacing the file's seed.
type seedFlag struct {
	v   int64
	set bool
}

func (s *seedFlag) String() string {
	if s == nil || !s.set {
		return ""
	}
	return strconv.FormatInt(s.v, 10)
}

func (s *seedFlag) Set(v string) error {
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return fmt.Errorf("want an integer, got %q", v)
	}
	s.v, s.set = n, true
	return nil
}

// ptr is the seed for scene.Vars: nil when -seed is not set.
func (s seedFlag) ptr() *int64 {
	if !s.set {
		return nil
	}
	return &s.v
}

const seedUsage = "replace a *.sculpt.yaml or *.assembly.yaml file's seed, which keys its rand, randint and jitter calls, with `N`"

// flagSet reports whether the flag name was given on fs's command line.
func flagSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}

// modelVars are the -param and -seed values a model file is built with.
type modelVars struct {
	params paramFlag
	seed   seedFlag
	// noCache is -no-cache: build the model afresh instead of reusing the build cache.
	noCache bool
	// variant is -variant: the KHR_materials_variants variant a .glb or .gltf is drawn with. It is not a build flag.
	variant string
}

// args are the flags that pass v to a build command.
func (v modelVars) args() []string {
	var args []string
	for _, k := range sortedKeys(v.params) {
		args = append(args, "-param", k+"="+strconv.FormatFloat(v.params[k], 'f', -1, 64))
	}
	if v.seed.set {
		args = append(args, "-seed", strconv.FormatInt(v.seed.v, 10))
	}
	return args
}

// sceneVars are v for a sculpt or assembly file named on the command line.
func (v modelVars) sceneVars() scenecore3.Vars {
	return scenecore3.Vars{Params: v.params, Seed: v.seed.ptr()}
}

// defineParam registers -param on fs.
func defineParam(fs *flag.FlagSet) *paramFlag {
	var p paramFlag
	fs.Var(&p, "param", paramUsage)
	return &p
}

// cadOverrides are values for a *.cad.yaml file's params and where they were set: field of file in an assembly, or the -param flag when file is empty.
type cadOverrides struct {
	values      map[string]float64
	file, field string
	// raw is file's content, to locate field; nil leaves the diagnostic unlocated.
	raw []byte
}

// apply overrides doc's params for the CAD file at path and returns the diagnostics of names it does not declare.
func (o cadOverrides) apply(doc *cadcore.Doc, path string) []diag.Diagnostic {
	if len(o.values) == 0 {
		return nil
	}
	if o.file == "" {
		ds := cadcore.OverrideParams(doc, o.values, path, "")
		for i := range ds {
			ds[i].Message = "-param: " + ds[i].Message
		}
		return ds
	}
	ds := cadcore.OverrideParams(doc, o.values, o.file, o.field)
	if o.raw != nil {
		for i := range ds {
			ds[i].Line, ds[i].Column = loaderr.FindField(o.raw, ds[i].Field)
		}
	}
	return ds
}

// requireCADForParams returns a usage error when -param is set for path, which is not a *.cad.yaml file, for the commands that pass -param only to CAD files.
func requireCADForParams(p paramFlag, path string) error {
	if len(p) == 0 || isCADFile(path) {
		return nil
	}
	if isAssemblyFile(path) {
		return usagef("-param sets the params of a *.cad.yaml file; set params: on the assembly's cad parts instead")
	}
	return usagef("-param sets the params of a *.cad.yaml file, and %s is not one", path)
}

// requireModelVars returns a usage error when -param is set for path, which is not a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file, or -seed for one that is not a *.sculpt.yaml or *.assembly.yaml file.
func requireModelVars(v modelVars, path string) error {
	if len(v.params) > 0 && !isCADFile(path) && !isSculptFile(path) && !isAssemblyFile(path) {
		return usagef("-param sets the params of a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file, and %s is not one", path)
	}
	if v.seed.set && !isSculptFile(path) && !isAssemblyFile(path) {
		return usagef("-seed sets the seed of a *.sculpt.yaml or *.assembly.yaml file, and %s is not one", path)
	}
	return nil
}

// partOverrides are the params of the i-th part of the assembly at asmPath, whose content is raw.
func partOverrides(asmPath string, raw []byte, i int, part sceneassembly.AssemblyPart) cadOverrides {
	return cadOverrides{values: part.Params, file: asmPath, field: fmt.Sprintf("parts[%d].params", i), raw: raw}
}
