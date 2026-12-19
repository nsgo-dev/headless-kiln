package cliuv

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var SocketCommand = &cliassemble2.Command{
	Name:    "socket",
	Args:    "<model.glb>",
	Summary: "Inspect, add, remove, auto-place and validate attachment socket empty nodes in a GLB model",
	Define:  defineSocket,
}

type SocketResult struct {
	clicore.JSONResult
	Input      string                                    `json:"input"`
	Output     string                                    `json:"output,omitempty"`
	Manifest   string                                    `json:"manifest,omitempty"`
	Bytes      int                                       `json:"bytes,omitempty"`
	Preset     string                                    `json:"preset,omitempty"`
	Added      []string                                  `json:"added,omitempty"`
	Updated    []string                                  `json:"updated,omitempty"`
	Removed    []string                                  `json:"removed,omitempty"`
	Sockets    []authormeshislands.SocketEntry           `json:"sockets"`
	Validation *authormeshislands.SocketValidationReport `json:"validation,omitempty"`
}

func defineSocket(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		list       bool
		adds       clicore.MultiFlag
		removes    clicore.MultiFlag
		autoPreset string
		validate   bool
		manifest   string
		out        string
		asJSON     bool
	)
	fs.BoolVar(&list, "list", false, "list all empty/socket nodes with their parent bone/node, local TRS and world position/forward/up vectors")
	fs.Var(&adds, "add", "insert or update a named socket empty node as `name[:parent][:x,y,z[:rx,ry,rz]]` (positions in metres, rotations in XYZ degrees); repeatable")
	fs.Var(&removes, "remove", "remove the named socket empty node `name`; repeatable")
	fs.StringVar(&autoPreset, "auto", "", "auto-place standard game-engine hardpoints for `preset`: "+strings.Join(authormeshislands.AutoSocketPresets, ", "))
	fs.BoolVar(&validate, "validate", false, "validate socket empty nodes for duplicate names, non-unit scale, non-normalized rotation and unreachable nodes")
	fs.StringVar(&manifest, "manifest", "", "export an engine-ready JSON socket manifest to `file`")
	fs.StringVar(&out, "o", "", "output `.glb` `file` (default out/<name>-sockets.glb when modifying sockets)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("socket takes one .glb file, got %d arguments", len(args))
		}
		inPath := args[0]
		if !strings.EqualFold(filepath.Ext(inPath), ".glb") {
			return clicore.Usagef("socket takes a .glb file, got %q", inPath)
		}

		var preset authormeshislands.AutoSocketPreset
		if strings.TrimSpace(autoPreset) != "" {
			var err error
			preset, err = authormeshislands.ParseAutoSocketPreset(autoPreset)
			if err != nil {
				return clicore.Usagef("-auto: %v", err)
			}
		}

		addSpecs := make([]authormeshislands.SocketSpec, 0, len(adds))
		for _, raw := range adds {
			spec, err := authormeshislands.ParseSocketSpec(raw)
			if err != nil {
				return clicore.Usagef("-add: %v", err)
			}
			addSpecs = append(addSpecs, spec)
		}

		mutating := preset != "" || len(addSpecs) > 0 || len(removes) > 0
		if !mutating && !list && !validate && manifest == "" && out == "" {
			list = true
		}

		if mutating || out != "" {
			if out == "" {
				stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
				out = filepath.Join("out", stem+"-sockets.glb")
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o %q must end with .glb", out)
			}
		}
		if manifest != "" && !strings.EqualFold(filepath.Ext(manifest), ".json") {
			return clicore.Usagef("-manifest %q must end with .json", manifest)
		}

		glb, err := os.ReadFile(inPath)
		if err != nil {
			return err
		}

		doc := SocketResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "socket"},
			Input:      inPath,
			Preset:     string(preset),
		}

		if preset != "" {
			var rep authormeshislands.SocketEditReport
			glb, rep, err = authorcrowd.AutoPlaceSockets(glb, preset)
			if err != nil {
				return err
			}
			doc.Added = append(doc.Added, rep.Added...)
			doc.Updated = append(doc.Updated, rep.Updated...)
		}

		if len(addSpecs) > 0 {
			var rep authormeshislands.SocketEditReport
			glb, rep, err = authorcrowd.UpsertSockets(glb, addSpecs)
			if err != nil {
				return err
			}
			doc.Added = append(doc.Added, rep.Added...)
			doc.Updated = append(doc.Updated, rep.Updated...)
		}

		if len(removes) > 0 {
			var rep authormeshislands.SocketEditReport
			glb, rep, err = authorcrowd.RemoveSockets(glb, removes)
			if err != nil {
				return err
			}
			doc.Removed = append(doc.Removed, rep.Removed...)
		}

		sockets, err := authorcrowd.ListSockets(glb)
		if err != nil {
			return err
		}
		if sockets == nil {
			sockets = []authormeshislands.SocketEntry{}
		}
		doc.Sockets = sockets

		if out != "" {
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, glb); err != nil {
				return err
			}
			doc.Output = out
			doc.Bytes = len(glb)
		}

		if manifest != "" {
			srcName := inPath
			if out != "" {
				srcName = out
			}
			m, err := authorcrowd.BuildSocketManifest(glb, srcName, string(preset))
			if err != nil {
				return err
			}
			mBytes, err := json.MarshalIndent(m, "", "  ")
			if err != nil {
				return err
			}
			mBytes = append(mBytes, '\n')
			if err := os.MkdirAll(filepath.Dir(manifest), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(manifest, mBytes); err != nil {
				return err
			}
			doc.Manifest = manifest
		}

		if validate {
			vrep, err := authorcrowd.ValidateSockets(glb)
			if err != nil {
				return err
			}
			doc.Validation = &vrep
			if !vrep.Passed {
				doc.Error = fmt.Sprintf("socket validation failed (%d error(s), %d warning(s))", vrep.Errors, vrep.Warnings)
			}
		}

		if !asJSON {
			if doc.Output != "" {
				fmt.Fprintf(a.Stdout, "%s (%d sockets, +%d ~%d -%d, %d bytes)\n",
					doc.Output, len(doc.Sockets), len(doc.Added), len(doc.Updated), len(doc.Removed), doc.Bytes)
			}
			if doc.Manifest != "" {
				fmt.Fprintf(a.Stdout, "manifest: %s\n", doc.Manifest)
			}
			if list || (doc.Output == "" && !validate) {
				if len(doc.Sockets) == 0 {
					fmt.Fprintln(a.Stdout, "(no socket empty nodes)")
				} else {
					tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
					fmt.Fprintln(tw, "NAME\tPARENT\tLOCAL POS\tLOCAL ROT(DEG)\tWORLD POS\tWORLD FWD\tWORLD UP")
					for _, s := range doc.Sockets {
						parent := s.Parent
						if parent == "" {
							parent = "<root>"
						} else if s.ParentIsBone {
							parent += " [bone]"
						}
						fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
							s.Name,
							parent,
							fmtVec3(s.LocalPosition),
							fmtVec3(s.LocalEulerDeg),
							fmtVec3(s.WorldPosition),
							fmtVec3(s.WorldForward),
							fmtVec3(s.WorldUp),
						)
					}
					_ = tw.Flush()
				}
			}
			if doc.Validation != nil {
				status := "OK"
				if !doc.Validation.Passed {
					status = "FAIL"
				}
				fmt.Fprintf(a.Stdout, "validate: %s (%d sockets, %d errors, %d warnings)\n",
					status, doc.Validation.Sockets, doc.Validation.Errors, doc.Validation.Warnings)
				for _, iss := range doc.Validation.Issues {
					fmt.Fprintf(a.Stdout, "  [%s] %s (%s): %s\n", iss.Severity, iss.Socket, iss.Code, iss.Message)
				}
			}
		}

		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func fmtVec3(v [3]float64) string {
	return fmt.Sprintf("%.3f,%.3f,%.3f", v[0], v[1], v[2])
}
