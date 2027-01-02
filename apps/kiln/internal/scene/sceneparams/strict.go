package sceneparams

import (
	"errors"
	"reflect"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"go.yaml.in/yaml/v3"
)

// DecodeStrict decodes data into out, a pointer to a struct, after replacing its params, seed and numbers written as expressions with their values (applyVars) unless vars is nil, accepting what a yaml.v3 decode with KnownFields accepts, but reports every problem instead of stopping at the first: an unknown key on its line and column with the key it is likely a misspelling or alias of, a fixed-length list of the wrong length on its line (yaml.v3 abandons the decode there), and each type error on its line. format is the `kiln spec` format the fix points to, or "" for a file kiln spec does not describe. The diagnostics are nil when out holds the decoded document.
func DecodeStrict(file, format string, data []byte, out any, vars *scenecore3.Vars) []diag.Diagnostic {
	return decodeStrict(file, format, data, out, vars, nil)
}

// decodeStrict is DecodeStrict with what natural, unless it is nil, makes of the document's mapping first: what authors write by nature in the form the format takes.
func decodeStrict(file, format string, data []byte, out any, vars *scenecore3.Vars, natural func(top *yaml.Node)) []diag.Diagnostic {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return []diag.Diagnostic{{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, File: file, Line: scenesculpt.YamlErrLine(err.Error()), Message: err.Error()}}
	}
	if len(root.Content) == 0 {
		return nil
	}
	if natural != nil {
		natural(root.Content[0])
	}
	wrapOnes(root.Content[0], reflect.TypeOf(out).Elem())
	w := scenesculpt.StrictWalker{File: file, Format: format}
	if vars != nil {
		w.Ds = applyVars(file, root.Content[0], reflect.TypeOf(out).Elem(), *vars)
	}
	w.Walk(root.Content[0], reflect.TypeOf(out).Elem(), "")
	err := root.Content[0].Decode(out)
	var te *yaml.TypeError
	switch {
	case err == nil:
	case errors.As(err, &te):
		for _, msg := range te.Errors {
			d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: file, Message: msg}
			if m := scenesculpt.YamlLineRE.FindStringSubmatch(msg); m != nil {
				d.Line, _ = strconv.Atoi(m[1])
				d.Message = m[2]
			}
			w.Ds = append(w.Ds, d)
		}
	default:
		w.Ds = append(w.Ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, File: file, Line: scenesculpt.YamlErrLine(err.Error()), Message: err.Error()})
	}
	diag.Sort(w.Ds)
	return w.Ds
}

// wrapOnes puts a list around the single mapping that n, a mapping of the struct t, has for a key whose list type says with OneOrList that it may.
func wrapOnes(n *yaml.Node, t reflect.Type) {
	if n.Kind != yaml.MappingNode || t.Kind() != reflect.Struct {
		return
	}
	fields, _, _ := scenesculpt.StructKeys(t)
	for i := 0; i+1 < len(n.Content); i += 2 {
		ft := fields[n.Content[i].Value]
		if v := n.Content[i+1]; ft != nil && v.Kind == yaml.MappingNode && ft.Implements(oneOrList) {
			n.Content[i+1] = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{v}, Line: v.Line, Column: v.Column}
		}
	}
}

var oneOrList = reflect.TypeFor[interface{ OneOrList() }]()
