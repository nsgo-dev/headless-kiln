package cligen

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
)

// HDReport is the hd object -hd adds to a mesh generator's -json document, whose other counts are of the model before it.
type HDReport struct {
	authorsolidify.RefineReport
	Vertices int `json:"vertices"`
	Bytes    int `json:"bytes"`
}

// finish is a flag of every mesh generator that works on the .glb the generator wrote.
type finish struct {
	flag, usage string
	// on is set where the flag is on unless the caller turns it off.
	on bool
	// run finishes the file and returns the object for the -json document, whose member the flag names, and the line for people.
	run func(file string) (any, string, error)
}

// hd refines the model for close views.
var hd = finish{
	flag:  "hd",
	usage: "finish the .glb for close views: round its curves and bevel its hard edges, for several times the triangles; its flat faces, UVs and size stay as they are",
	run: func(file string) (any, string, error) {
		rep, err := refineFile(file)
		if err != nil {
			return nil, "", err
		}
		return rep, fmt.Sprintf("%d triangles, from %d, %d bytes", rep.After, rep.Before, rep.Bytes), nil
	},
}

// withFinish gives the mesh generator c the flag of f, which finishes the .glb it wrote.
func withFinish(c *cliassemble2.Command, f finish) {
	define := c.Define
	c.Define = func(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
		out := &heldWriter{w: a.Stdout}
		inner := *a
		inner.Stdout = out
		run := define(&inner, fs)
		file := fs.Lookup("o")
		if file == nil || fs.Lookup(f.flag) != nil {
			return run
		}
		on := fs.Bool(f.flag, f.on, f.usage)
		return func(args []string) error {
			if !*on {
				return run(args)
			}
			notGLB := func() bool { return strings.ToLower(filepath.Ext(strings.TrimSpace(file.Value.String()))) != ".glb" }
			if f.on && file.Value.String() != "" && notGLB() && !given(fs, f.flag) {
				return run(args)
			}
			if file.Value.String() != "" && notGLB() {
				return clicore.Usagef("-%s needs an -o file ending in .glb, got %q", f.flag, file.Value.String())
			}
			j := fs.Lookup("json")
			asJSON := j != nil && j.Value.String() == "true"
			out.hold = asJSON
			err := run(args)
			out.hold = false
			if err != nil {
				_, _ = out.held.WriteTo(a.Stdout)
				return err
			}
			// A generator without a required -o has put its default there.
			if notGLB() {
				return clicore.Usagef("-%s needs an -o file ending in .glb", f.flag)
			}
			rep, line, err := f.run(strings.TrimSpace(file.Value.String()))
			if err != nil {
				return fmt.Errorf("-%s: %w", f.flag, err)
			}
			if !asJSON {
				fmt.Fprintf(a.Stdout, "  -%s: %s\n", f.flag, line)
				return nil
			}
			return writeWith(a.Stdout, out.held.Bytes(), f.flag, rep)
		}
	}
}

// given reports whether the command line sets the flag name of fs.
func given(fs *flag.FlagSet, name string) bool {
	found := false
	fs.Visit(func(f *flag.Flag) { found = found || f.Name == name })
	return found
}

// heldWriter keeps what is written to it back while hold is set.
type heldWriter struct {
	w    io.Writer
	hold bool
	held bytes.Buffer
}

func (h *heldWriter) Write(p []byte) (int, error) {
	if h.hold {
		return h.held.Write(p)
	}
	return h.w.Write(p)
}

// writeWith writes the JSON object doc with rep as its last member, name.
func writeWith(w io.Writer, doc []byte, name string, rep any) error {
	body, ok := bytes.CutSuffix(bytes.TrimSpace(doc), []byte("}"))
	if !ok {
		_, err := w.Write(doc)
		return err
	}
	member, err := json.MarshalIndent(rep, "  ", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "%s,\n  %q: %s\n}\n", bytes.TrimRight(body, " \n"), name, member)
	return err
}

// refineFile refines the model in the .glb file and writes it back, with its animations.
func refineFile(file string) (*HDReport, error) {
	sc, ds, err := climesh.LoadMeshInput(file)
	if err != nil {
		return nil, err
	}
	for _, d := range ds {
		if d.Severity == diag.Error {
			return nil, fmt.Errorf("%s: %s", file, d.Message)
		}
	}
	rep := &HDReport{}
	if rep.RefineReport, err = authorsolidify.RefineBuilt(sc.Built); err != nil {
		return nil, err
	}
	data, _, err := sceneexportglb.ExportGLB(sc.Built, scenefbx.ModelAnimations(sc.Built))
	if err != nil {
		return nil, err
	}
	if err := mediaexr.WriteFile(file, data); err != nil {
		return nil, err
	}
	rep.Bytes = len(data)
	for _, d := range sc.Built.Drawables {
		for i := range d.Parts {
			rep.Vertices += len(d.Parts[i].Mesh.Positions)
		}
	}
	return rep, nil
}
