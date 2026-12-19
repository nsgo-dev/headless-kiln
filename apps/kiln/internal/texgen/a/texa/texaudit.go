package texa

import (
	"flag"
	"fmt"
	"math"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var TexauditCommand = &clikit.Command{
	Name:    "texaudit",
	Args:    "<dir|image.png|image.jpg|model.glb>",
	Summary: "Audit texture VRAM budgets, power-of-2 sizes and wasted alpha, and batch downscale",
	Define:  defineTexaudit,
}

type texauditResult struct {
	clikit.Result
	*mediatexpack.TextureAuditReport
}

type texauditFixResult struct {
	clikit.Result
	Passed bool `json:"passed"`
	*mediatexpack.TextureFixReport
}

func defineTexaudit(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		maxSize    int
		mipmaps    bool
		formatStr  string
		budgetMB   float64
		strict     bool
		fix        bool
		outDir     string
		pow2       bool
		stripAlpha bool
		asJSON     bool
	)
	fs.IntVar(&maxSize, "max-size", 2048, "maximum allowed texture width or height in `pixels`")
	fs.BoolVar(&mipmaps, "mipmaps", true, "include mipmap chain (~1.333x) in VRAM estimates")
	fs.StringVar(&formatStr, "format", string(mediatexpack.TextureFormatBC7), "target GPU compression `format` for budget check: bc7, bc1, astc4, astc6 or rgba8")
	fs.Float64Var(&budgetMB, "budget-mb", 0, "maximum total VRAM budget in `MB` for -format (0 disables budget check)")
	fs.BoolVar(&strict, "strict", false, "fail if any texture has non-power-of-2 dimensions or exceeds -max-size")
	fs.BoolVar(&fix, "fix", false, "downscale oversized or non-power-of-2 textures and write results to -out-dir")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for -fix (required with -fix)")
	fs.BoolVar(&pow2, "pow2", false, "snap non-power-of-2 dimensions to the nearest power of two <= -max-size when -fix is set")
	fs.BoolVar(&stripAlpha, "strip-alpha", false, "strip fully opaque alpha channels to 24-bit RGB PNG when -fix is set")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texaudit takes one directory, image or .glb file, got %d arguments", len(args))
		}
		if maxSize < 1 {
			return clikit.Usagef("-max-size must be >= 1, got %d", maxSize)
		}
		if math.IsNaN(budgetMB) || math.IsInf(budgetMB, 0) || budgetMB < 0 {
			return clikit.Usagef("-budget-mb must be >= 0, got %v", budgetMB)
		}
		format, err := mediatexpack.ParseTextureFormat(formatStr)
		if err != nil {
			return clikit.Usagef("-format: %v", err)
		}
		if fix {
			if strings.TrimSpace(outDir) == "" {
				return clikit.Usagef("-fix requires -out-dir <dir>")
			}
		} else {
			if strings.TrimSpace(outDir) != "" {
				return clikit.Usagef("-out-dir requires -fix")
			}
			if pow2 {
				return clikit.Usagef("-pow2 requires -fix")
			}
			if stripAlpha {
				return clikit.Usagef("-strip-alpha requires -fix")
			}
		}

		auditOpts := mediatexpack.TextureAuditOptions{
			MaxSize:  maxSize,
			Mipmaps:  mipmaps,
			Format:   format,
			BudgetMB: budgetMB,
			Strict:   strict,
		}

		if !fix {
			rep, err := mediatexpack.AuditTexturePath(args[0], auditOpts)
			if err != nil {
				return err
			}
			doc := texauditResult{
				Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texaudit"},
				TextureAuditReport: &rep,
			}
			if !rep.Passed {
				doc.Error = strings.Join(rep.FailureReasons, "; ")
			}
			if !asJSON {
				printTexauditReport(a, rep)
			}
			return a.Finish(asJSON, &doc, &doc.Result)
		}

		fixRep, err := mediatexpack.FixTexturePath(args[0], mediatexpack.TextureFixOptions{
			Audit:      auditOpts,
			OutDir:     outDir,
			Pow2:       pow2,
			StripAlpha: stripAlpha,
		})
		if err != nil {
			return err
		}
		doc := texauditFixResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texaudit"},
			Passed:           fixRep.After.Passed,
			TextureFixReport: &fixRep,
		}
		if !fixRep.After.Passed {
			doc.Error = strings.Join(fixRep.After.FailureReasons, "; ")
		}
		if !asJSON {
			printTexauditFixReport(a, fixRep)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func printTexauditReport(a *clikit.IO, rep mediatexpack.TextureAuditReport) {
	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "TEXTURE\tSIZE\tPO2\tALPHA\t%s(MB)\tRGBA8(MB)\tISSUES\n", strings.ToUpper(string(rep.TargetFormat)))
	for _, t := range rep.Textures {
		po2Str := "yes"
		if !t.IsPowerOfTwo {
			po2Str = "NO"
		}
		alphaStr := "rgb"
		if t.HasAlphaChannel {
			if t.WastedAlpha {
				alphaStr = "WASTED"
			} else {
				alphaStr = "used"
			}
		}
		issueStr := "-"
		if len(t.Issues) > 0 {
			issueStr = strings.Join(t.Issues, "; ")
		}
		fmt.Fprintf(tw, "%s\t%dx%d\t%s\t%s\t%.4f\t%.4f\t%s\n",
			t.Name, t.Width, t.Height, po2Str, alphaStr, t.TargetVRAMMB, t.VRAM.RGBA8MB, issueStr)
	}
	_ = tw.Flush()
	verdict := "PASS"
	if !rep.Passed {
		verdict = "FAIL"
	}
	fmt.Fprintf(a.Stdout, "texaudit (%s, mipmaps=%t): %s — %d texture(s), %s=%.4f MB (RGBA8=%.4f MB, BC7=%.4f MB, BC1=%.4f MB, ASTC6=%.4f MB)\n",
		rep.TargetFormat, rep.Mipmaps, verdict, rep.TextureCount,
		strings.ToUpper(string(rep.TargetFormat)), rep.TargetVRAMMB,
		rep.TotalVRAM.RGBA8MB, rep.TotalVRAM.BC7MB, rep.TotalVRAM.BC1MB, rep.TotalVRAM.ASTC6MB)
}

func printTexauditFixReport(a *clikit.IO, rep mediatexpack.TextureFixReport) {
	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "TEXTURE\tBEFORE\tAFTER\tACTIONS\tSAVED(BYTES)")
	for _, e := range rep.Entries {
		var actions []string
		if e.Resized {
			actions = append(actions, "resized")
		}
		if e.StrippedAlpha {
			actions = append(actions, "strip-alpha")
		}
		actStr := "copied"
		if len(actions) > 0 {
			actStr = strings.Join(actions, ",")
		}
		fmt.Fprintf(tw, "%s\t%dx%d\t%dx%d\t%s\t%d\n",
			e.Name, e.BeforeWidth, e.BeforeHeight, e.AfterWidth, e.AfterHeight, actStr, e.SavedVRAMBytes)
	}
	_ = tw.Flush()
	verdict := "PASS"
	if !rep.After.Passed {
		verdict = "FAIL"
	}
	fmt.Fprintf(a.Stdout, "texaudit fix -> %s (%s): %d/%d modified, %s VRAM %.4f MB -> %.4f MB (saved %.4f MB, %.2f%%)\n",
		rep.OutDir, verdict, rep.ModifiedCount, len(rep.Entries),
		strings.ToUpper(string(rep.After.TargetFormat)),
		rep.Before.TargetVRAMMB, rep.After.TargetVRAMMB,
		rep.SavedVRAMMB, rep.SavedVRAMPercent)
}
