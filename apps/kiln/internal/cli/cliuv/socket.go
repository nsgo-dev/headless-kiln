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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
)

var SocketCommand = &cliassemble2.Command{
	Name:    "socket",
	Args:    "<model.glb>",
	Summary: "Attach weapons, props and gear to the bones or sockets of a rigged character, keeping its skin and clips, and inspect, add, remove, auto-place and validate attachment socket empty nodes in a GLB model",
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
	Attached   []SocketAttached                          `json:"attached,omitempty"`
	Sockets    []authormeshislands.SocketEntry           `json:"sockets"`
	Validation *authormeshislands.SocketValidationReport `json:"validation,omitempty"`
}

// SocketAttached is one model -attach hung from the input.
type SocketAttached struct {
	Model string `json:"model"`
	authorcrowd.SocketAttachReport
}

func defineSocket(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		list       bool
		adds       clicore.MultiFlag
		removes    clicore.MultiFlag
		attaches   clicore.MultiFlag
		autoPreset string
		validate   bool
		manifest   string
		out        string
		asJSON     bool
		fingers    string
	)
	fs.BoolVar(&list, "list", false, "list all empty/socket nodes with their parent bone/node, local TRS and world position/forward/up vectors")
	fs.Var(&adds, "add", "insert or update a named socket empty node as `name[:parent][:x,y,z[:rx,ry,rz]]` (positions in metres, rotations in XYZ degrees); repeatable")
	fs.Var(&removes, "remove", "remove the named socket empty node `name`; repeatable")
	fs.Var(&attaches, "attach", "attach `model.glb:node`, a weapon, shield, hat or other model to hang from the bone or socket node, so it follows that in every clip; repeatable. The input's skins, clips, morph targets, LODs and extras stay as they are, but for the fingers (see -fingers), and the model keeps its size, materials and textures. A hand bone, such as RightHand, holds it by its socket_grip node, or its origin when it has none, with that node's +Y toward the index finger: in the palm where the hand has finger bones, as kiln grip -prop puts it, else through the middle of the hand. A socket or any other bone takes that point at its own place and axes. A model's own skin and clips come along, its clips after the input's. Runs after -auto, -add and -remove")
	fs.StringVar(&fingers, "fingers", "close", "`mode` of the finger bones of a hand that takes an -attach model, in every clip of the input: close, round what it holds, or keep, as the clips have them")
	fs.StringVar(&autoPreset, "auto", "", "auto-place standard game-engine hardpoints for `preset`: "+strings.Join(authormeshislands.AutoSocketPresets, ", "))
	fs.BoolVar(&validate, "validate", false, "validate socket empty nodes for duplicate names, non-unit scale, non-normalized rotation and unreachable nodes")
	fs.StringVar(&manifest, "manifest", "", "export an engine-ready JSON socket manifest to `file`")
	fs.StringVar(&out, "o", "", "output .glb `file` (default out/<name>-sockets.glb when modifying sockets)")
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

		if fingers != "close" && fingers != "keep" {
			return clicore.Usagef("-fingers must be close or keep, got %q", fingers)
		}
		models := make([]string, len(attaches))
		attachments := make([]authorcrowd.SocketAttachment, len(attaches))
		for i, raw := range attaches {
			model, target, err := authorcrowd.ParseSocketAttachment(raw)
			if err != nil {
				return clicore.Usagef("-attach: %v", err)
			}
			base := filepath.Base(model)
			models[i] = model
			attachments[i] = authorcrowd.SocketAttachment{Name: base[:len(base)-len(".glb")], Target: target, KeepFingers: fingers == "keep"}
		}

		mutating := preset != "" || len(addSpecs) > 0 || len(removes) > 0 || len(attachments) > 0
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

		if len(attachments) > 0 {
			for i, model := range models {
				if attachments[i].GLB, err = os.ReadFile(model); err != nil {
					return err
				}
			}
			var reps []authorcrowd.SocketAttachReport
			glb, reps, err = authorcrowd.AttachModels(glb, attachments)
			if err != nil {
				return err
			}
			for i, rep := range reps {
				doc.Attached = append(doc.Attached, SocketAttached{Model: models[i], SocketAttachReport: rep})
				if d, ok := sceneclothedit1.CheckGLBSockets(models[i], attachments[i].GLB); ok {
					doc.Diagnostics = append(doc.Diagnostics, d)
				}
				doc.Diagnostics = append(doc.Diagnostics, attachWarnings(models[i], rep)...)
			}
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
			for _, at := range doc.Attached {
				fmt.Fprintln(a.Stdout, "  "+attachLine(at))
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

// attachWarnings are the warnings about what of model could not come along or will not follow its socket.
func attachWarnings(model string, rep authorcrowd.SocketAttachReport) []diag.Diagnostic {
	var ds []diag.Diagnostic
	warn := func(message, fix string) {
		ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeModelDroppedContent, File: model, Message: message, Fix: fix})
	}
	if len(rep.Dropped) > 0 {
		warn("left out the model's data in the glTF extension "+strings.Join(rep.Dropped, ", "), "add it to the output again with the tool that made it if it is needed")
	}
	if len(rep.SocketClips) > 0 {
		warn(fmt.Sprintf("the clip %s moves the socket %q itself, which the model does not follow: it hangs from %q, beside the socket", strings.Join(rep.SocketClips, ", "), rep.Target, rep.Parent), "attach it to the bone the clip moves instead, or bake the socket's motion with kiln clip constrain -rule copy_transforms:"+rep.Node+":"+rep.Target)
	}
	return ds
}

// attachLine says in one line where a model went and what of its own it brought.
func attachLine(at SocketAttached) string {
	var b strings.Builder
	point := "origin"
	switch {
	case at.Grip:
		point = "socket_grip"
	case at.Handle:
		point = "handle"
	}
	fmt.Fprintf(&b, "%s: %s, %d triangles, ", at.Model, at.Node, at.Triangles)
	switch at.Place {
	case authorcrowd.AttachPalm:
		fmt.Fprintf(&b, "its %s in the palm of %s", point, at.Target)
	case authorcrowd.AttachHand:
		fmt.Fprintf(&b, "its %s in the middle of %s, whose fingers do not close", point, at.Target)
	case authorcrowd.AttachSocket:
		parent := at.Parent
		if parent == "" {
			parent = "the scene"
		}
		fmt.Fprintf(&b, "its %s at the socket %s, under %s", point, at.Target, parent)
	default:
		fmt.Fprintf(&b, "its %s at %s", point, at.Target)
	}
	if n := len(at.Closed); n > 0 {
		clips := "its clip"
		if n > 1 {
			clips = fmt.Sprintf("its %d clips", n)
		}
		fmt.Fprintf(&b, "; the fingers close round it in %s", clips)
	}
	if at.Skins > 0 {
		b.WriteString("; its skin moves with it")
	}
	if len(at.Clips) > 0 {
		fmt.Fprintf(&b, "; its own clips are added as %s and play apart from the input's", strings.Join(at.Clips, ", "))
	}
	if at.Prefix != "" {
		fmt.Fprintf(&b, "; its node names now begin with %s, since the input has some of them", at.Prefix)
	}
	return b.String()
}

func fmtVec3(v [3]float64) string {
	return fmt.Sprintf("%.3f,%.3f,%.3f", v[0], v[1], v[2])
}
