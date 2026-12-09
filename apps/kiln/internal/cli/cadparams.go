package cli

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// paramFlag is the repeatable -param name=value flag: values for a *.cad.yaml file's top-level params, in the file's units.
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

const paramUsage = "set a *.cad.yaml file's top-level param to `name=value`, in the file's units; repeatable"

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
func (o cadOverrides) apply(doc *cad.Doc, path string) []diag.Diagnostic {
	if len(o.values) == 0 {
		return nil
	}
	if o.file == "" {
		ds := cad.OverrideParams(doc, o.values, path, "")
		for i := range ds {
			ds[i].Message = "-param: " + ds[i].Message
		}
		return ds
	}
	ds := cad.OverrideParams(doc, o.values, o.file, o.field)
	if o.raw != nil {
		for i := range ds {
			ds[i].Line, ds[i].Column = loaderr.FindField(o.raw, ds[i].Field)
		}
	}
	return ds
}

// requireCADForParams returns a usage error when -param is set for path, which is not a *.cad.yaml file.
func requireCADForParams(p paramFlag, path string) error {
	if len(p) == 0 || isCADFile(path) {
		return nil
	}
	if isAssemblyFile(path) {
		return usagef("-param sets the params of a *.cad.yaml file; set params: on the assembly's cad parts instead")
	}
	return usagef("-param sets the params of a *.cad.yaml file, and %s is not one", path)
}

// partOverrides are the params of the i-th part of the assembly at asmPath, whose content is raw.
func partOverrides(asmPath string, raw []byte, i int, part scene.AssemblyPart) cadOverrides {
	return cadOverrides{values: part.Params, file: asmPath, field: fmt.Sprintf("parts[%d].params", i), raw: raw}
}
