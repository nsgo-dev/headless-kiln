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

// withHD gives the mesh generator c the flag -hd, which refines the .glb it wrote.
func withHD(c *cliassemble2.Command) {
	define := c.Define
	c.Define = func(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
		out := &heldWriter{w: a.Stdout}
		inner := *a
		inner.Stdout = out
		run := define(&inner, fs)
		file := fs.Lookup("o")
		if file == nil || fs.Lookup("hd") != nil {
			return run
		}
		hd := fs.Bool("hd", false, "finish the .glb for close views: round its curves and bevel its hard edges, for several times the triangles; its flat faces, UVs and size stay as they are")
		return func(args []string) error {
			if !*hd {
				return run(args)
			}
			notGLB := func() bool { return strings.ToLower(filepath.Ext(strings.TrimSpace(file.Value.String()))) != ".glb" }
			if file.Value.String() != "" && notGLB() {
				return clicore.Usagef("-hd needs an -o file ending in .glb, got %q", file.Value.String())
			}
			f := fs.Lookup("json")
			asJSON := f != nil && f.Value.String() == "true"
			out.hold = asJSON
			err := run(args)
			out.hold = false
			if err != nil {
				_, _ = out.held.WriteTo(a.Stdout)
				return err
			}
			// A generator without a required -o has put its default there.
			if notGLB() {
				return clicore.Usagef("-hd needs an -o file ending in .glb")
			}
			rep, err := refineFile(strings.TrimSpace(file.Value.String()))
			if err != nil {
				return fmt.Errorf("-hd: %w", err)
			}
			if !asJSON {
				fmt.Fprintf(a.Stdout, "  -hd: %d triangles, from %d, %d bytes\n", rep.After, rep.Before, rep.Bytes)
				return nil
			}
			return writeWithHD(a.Stdout, out.held.Bytes(), rep)
		}
	}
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

// writeWithHD writes the JSON object doc with rep as its last member, hd.
func writeWithHD(w io.Writer, doc []byte, rep *HDReport) error {
	body, ok := bytes.CutSuffix(bytes.TrimSpace(doc), []byte("}"))
	if !ok {
		_, err := w.Write(doc)
		return err
	}
	hd, err := json.MarshalIndent(rep, "  ", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "%s,\n  \"hd\": %s\n}\n", bytes.TrimRight(body, " \n"), hd)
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
