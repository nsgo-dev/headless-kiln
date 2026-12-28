package clirestored

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportcamera"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var UgcCommand = &cliassemble2.Command{
	Name:    "ugc",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Check a model against Roblox's avatar, accessory and layered clothing specifications or VRChat's avatar rules and Performance Ranks, and with -fix write an export with what can be fixed safely fixed: R15 joints and attachments, studs, viseme names, T-pose, merged materials and smaller textures",
	Define:  defineUGC,
}

type UgcResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	// The report is the model's, or with -fix the written file's; Before is the model's before the fixes.
	authorglb.UGCReport
	Before  *authorglb.UGCReport `json:"before,omitempty"`
	Applied []string             `json:"applied,omitempty"`
	Renamed map[string]string    `json:"renamed,omitempty"`
	Folded  []string             `json:"folded,omitempty"`
	Added   []string             `json:"added,omitempty"`
}

func defineUGC(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		o           authorglb.UGCOptions
		fix, asJSON bool
		out         string
	)
	fs.StringVar(&o.Platform, "platform", "", "target `platform`: "+strings.Join(authorglb.UGCPlatforms, " or ")+" (required)")
	fs.StringVar(&o.Kind, "kind", authorglb.UGCAvatar, "`kind` of asset: avatar, or for roblox accessory (rigid) or clothing (layered)")
	fs.StringVar(&o.Attachment, "attachment", "", "roblox accessory and clothing: the `attachment` it fits to, such as HatAttachment or BodyFrontAttachment")
	fs.StringVar(&o.Fit, "fit", "", "vrchat: the `platform`, pc or mobile, whose rank -rank names and -fix downscales textures toward (default pc)")
	fs.StringVar(&o.Rank, "rank", "", "vrchat: the performance `rank` to reach on -fit: excellent, good, medium or poor (default good)")
	fs.BoolVar(&fix, "fix", false, "repair what can be fixed safely and write the export to -o")
	fs.StringVar(&out, "o", "", "export `file` with -fix: .glb for roblox, .fbx or .glb for vrchat (default out/<name>-<platform>.glb or .fbx)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("ugc takes one model or scene file, got %d arguments", len(args))
		}
		if strings.TrimSpace(o.Platform) == "" {
			return clicore.Usagef("-platform is required: %s", strings.Join(authorglb.UGCPlatforms, " or "))
		}
		if err := authorglb.NormalizeUGCOptions(&o); err != nil {
			return clicore.Usagef("%v", err)
		}
		if !fix && out != "" {
			return clicore.Usagef("-o requires -fix")
		}
		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if fix {
			if out == "" {
				ext := ".glb"
				if o.Platform == authorglb.UGCVRChat {
					ext = ".fbx"
				}
				out = filepath.Join("out", stem+"-"+o.Platform+ext)
			}
			ext := strings.ToLower(filepath.Ext(out))
			if ext != ".glb" && (o.Platform == authorglb.UGCRoblox || ext != ".fbx") {
				if o.Platform == authorglb.UGCRoblox {
					return clicore.Usagef("-o must end in .glb for roblox, got %q", out)
				}
				return clicore.Usagef("-o must end in .fbx or .glb, got %q", out)
			}
		}

		doc := UgcResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "ugc"}, Input: inPath}
		glb, ds, err := ugcInputGLB(inPath)
		doc.Diagnostics = ds
		if err != nil {
			return err
		}
		if glb == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if !fix {
			rep, err := authorglb.CheckUGC(glb, o)
			if err != nil {
				return err
			}
			doc.UGCReport = rep
			if !asJSON {
				printUGCReport(a, rep)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		fixed, fr, err := authorglb.FixUGC(glb, o)
		if err != nil {
			return fmt.Errorf("ugc -fix: %w", err)
		}
		data := fixed
		if strings.EqualFold(filepath.Ext(out), ".fbx") {
			sc, lds, err := climesh.LoadGLBAt(strings.TrimSuffix(out, filepath.Ext(out))+".glb", fixed)
			if err != nil || sc == nil || sc.Built == nil || diag.HasErrors(lds) {
				doc.Diagnostics = append(doc.Diagnostics, lds...)
				if err == nil {
					err = fmt.Errorf("the fixed model did not load")
				}
				return fmt.Errorf("ugc -fix: %w", err)
			}
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			anims := make([]scenemodel.GLBAnimation, 0, len(clips))
			for _, c := range clips {
				anims = append(anims, c.Animation)
			}
			if data, _, _, err = sceneexportcamera.EncodeFBX(sc.Built, anims, sceneexportsolid.SolidOptions{}); err != nil {
				return fmt.Errorf("ugc -fix: %w", err)
			}
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, data); err != nil {
			return err
		}
		doc.Output, doc.Bytes = out, len(data)
		doc.UGCReport = fr.After
		doc.Before = &fr.Before
		doc.Applied, doc.Renamed, doc.Folded, doc.Added = fr.Applied, fr.Renamed, fr.Folded, fr.Added
		if !asJSON {
			printUGCReport(a, fr.After)
			for _, s := range fr.Applied {
				fmt.Fprintf(a.Stdout, "  fixed: %s\n", s)
			}
			fmt.Fprintf(a.Stdout, "%s (%d bytes)\n", out, len(data))
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// ugcInputGLB reads a .glb as it is, and builds any other model or scene into one; nil without an error means the diagnostics hold why it did not load.
func ugcInputGLB(path string) ([]byte, []diag.Diagnostic, error) {
	if strings.EqualFold(filepath.Ext(path), ".glb") {
		data, err := os.ReadFile(path)
		return data, nil, err
	}
	sc, ds, err := climesh.LoadMeshInput(path)
	if err != nil && sc == nil {
		return nil, ds, err
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return nil, ds, nil
	}
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	anims := make([]scenemodel.GLBAnimation, 0, len(clips))
	for _, c := range clips {
		anims = append(anims, c.Animation)
	}
	glb, err := sceneexportglb.EncodeGLBFull(sc.Built, anims)
	return glb, ds, err
}

func printUGCReport(a *cliassemble2.App, rep authorglb.UGCReport) {
	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "RULE\tSTATUS\tVALUE\tLIMIT\tFIXABLE\tMESSAGE")
	for _, r := range rep.Rules {
		fixable := "-"
		if r.Fixable {
			fixable = "yes"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", r.ID, strings.ToUpper(string(r.Status)), r.Value, r.Limit, fixable, r.Message)
	}
	_ = tw.Flush()
	if v := rep.VRChat; v != nil {
		tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "STAT\tVALUE\tPC\tMOBILE")
		for _, s := range v.Stats {
			value := s.Value
			if s.Estimated {
				value += " (estimated)"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", s.Stat, value, s.PC, s.Mobile)
		}
		_ = tw.Flush()
		fmt.Fprintf(a.Stdout, "rank: %s on PC, %s on mobile\n", v.PC, v.Mobile)
	}
	verdict := "FAIL"
	if rep.Passed {
		verdict = "PASS"
	}
	fmt.Fprintf(a.Stdout, "ugc %s %s: %s\n", rep.Platform, rep.Kind, verdict)
}
