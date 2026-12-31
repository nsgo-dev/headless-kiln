package meshfo

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/editkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshformula"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var MeshformulaCommand = &clikit.Command{
	Name:    "meshformula",
	Args:    "<model" + clikit.ModelArgExts + "> '<name> = <formula>' ...",
	Summary: "Edit any mesh with formulas: positions, normals, UVs, vertex colours, skin weights and attributes computed per vertex, corner or face from position, normal, height, slope, noise or the distance to another model",
	Note:    meshformulaExamples + "\n\n" + meshformula.Reference(),
	Define:  defineMeshformula,
}

// meshformulaExamples show the edits agents ask for most, each one command.
const meshformulaExamples = `Twist: kiln meshformula post.glb 'let t = deg(120)*h' 'x = cx + (x-cx)*cos(t) + (z-cz)*sin(t)' 'z = cz + (z-cz)*cos(t) - (x-cx)*sin(t)' -o out.glb
Taper: kiln meshformula post.glb 'x = cx + (x-cx)*(1-0.6*h)' 'z = cz + (z-cz)*(1-0.6*h)' -o out.glb
Wave: kiln meshformula flag.glb 'z = z + 0.1*bx*sin(8*x)' -o out.glb
Moss on what faces up: kiln meshformula rock.glb 'r = 0.15' 'g = 0.3' 'b = 0.08' -where 'smoothstep(50, 20, slope + 15*noise(3*x,3*y,3*z))' -o out.glb
Skin weights by height: kiln meshformula worm.glb 'weight:Head = smoothstep(0.4, 0.7, h)' -o out.glb
Scatter by slope: kiln scatter hill.glb -instance rock.glb -density-attr 'formula:slope < 25' -o out.glb`

type meshformulaResult struct {
	clikit.Result
	Input    string   `json:"input"`
	Output   string   `json:"output,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	meshformula.Report
}

func defineMeshformula(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out, file, on, where, to, part string
		asJSON                         bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.StringVar(&where, "where", "", "edit only where this `condition` holds, such as 'y > 1 && slope < 30'; a value between 0 and 1 blends the edit in")
	fs.StringVar(&on, "on", string(meshformula.Vertex), "compute the formulas per `element`: vertex, corner (of each triangle, so neighbours can differ) or face (one value per triangle, which moves as a whole)")
	fs.StringVar(&part, "part", "", "edit only the parts whose node, object or material has this `name` or matches this glob pattern")
	fs.StringVar(&to, "to", "", "`model` that dist, tx, ty and tz measure to")
	fs.StringVar(&file, "f", "", "read formulas from this `file`, one per line, before the ones of the command line; # starts a comment, - is stdin")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) == 0 {
			return clikit.Usagef("meshformula takes a model file and formulas, such as kiln meshformula post.glb 'y = y + 0.1*sin(6*x)' -o out.glb")
		}
		opts := meshformula.Options{Formulas: args[1:], Where: where, On: meshformula.Domain(on), Part: strings.TrimSpace(part)}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("meshformula needs -o <output.glb>")
		}
		if file != "" {
			lines, err := readFormulas(a, file)
			if err != nil {
				return clikit.Usagef("-f: %v", err)
			}
			opts.Formulas = append(lines, opts.Formulas...)
		}
		if len(opts.Formulas) == 0 {
			return clikit.Usagef("meshformula needs at least one formula after the model, such as 'y = y + 0.1*sin(6*x)'")
		}
		doc := meshformulaResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "meshformula"}, Input: args[0]}
		load := func(path string) (*scenemodel.Built, error) {
			b, ds, err := editkit.Load(a, "meshformula", path)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			return b, err
		}
		if to != "" {
			b, err := load(to)
			if err != nil {
				return fmt.Errorf("-to: %w", err)
			}
			opts.To = b
		}
		b, err := load(args[0])
		if err != nil {
			return err
		}
		if doc.Report, err = meshformula.Apply(b, opts); err != nil {
			return clikit.Usagef("%v", err)
		}
		if doc.Output, doc.Sidecars, err = editkit.Save(a, b, out, &doc.Result); err != nil {
			return err
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d %s, %d triangles", doc.Output, doc.VerticesOut, plural(doc.VerticesOut, "vertex", "vertices"), doc.TrianglesOut)
			if where != "" {
				fmt.Fprintf(a.Stdout, ", -where chose %d", doc.Selected)
			}
			if doc.Mirrored > 0 {
				fmt.Fprintf(a.Stdout, ", %d mirrored %s turned to face outward", doc.Mirrored, plural(doc.Mirrored, "part", "parts"))
			}
			if !doc.Changed() {
				fmt.Fprint(a.Stdout, ", nothing changed: check -where, -part and the values below")
			}
			fmt.Fprintln(a.Stdout, ")")
			for _, c := range doc.Formulas {
				fmt.Fprintf(a.Stdout, "  %s: changed %d by up to %.4g, values %.4g to %.4g\n", c.Formula, c.Changed, c.MaxChange, c.Min, c.Max)
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// readFormulas reads the formulas of a file, one per line.
func readFormulas(a *clikit.IO, path string) ([]string, error) {
	var data []byte
	var err error
	if path == "-" {
		data, err = io.ReadAll(a.Stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		line, _, _ = strings.Cut(line, "#")
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out, nil
}
