package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var morphCommand = &command{
	name:    "morph",
	args:    "<model.glb>",
	summary: "Generate procedural facial expression and prop/vehicle damage glTF morph targets (blendshapes), and inspect or audit morph target deltas",
	define:  defineMorph,
}

type morphResult struct {
	result
	Input     string                   `json:"input"`
	File      string                   `json:"file,omitempty"`
	Bytes     int                      `json:"bytes,omitempty"`
	Pack      string                   `json:"pack,omitempty"`
	Strength  float64                  `json:"strength,omitempty"`
	Seed      int64                    `json:"seed,omitempty"`
	Generated []string                 `json:"generated,omitempty"`
	Targets   []author.MorphTargetStat `json:"targets,omitempty"`
	Audit     *author.MorphAuditReport `json:"audit,omitempty"`
}

func defineMorph(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		pack       string
		targetsStr string
		strength   float64
		seed       int64
		normals    bool
		listOnly   bool
		auditFlag  bool
		out        string
		asJSON     bool
	)
	fs.StringVar(&pack, "pack", "", "preset morph target `pack`: facial (blink_l,blink_r,jaw_open,smile,frown,brow_up,brow_down,mouth_o) or damage (dent,bend,crushed,bulge,twist)")
	fs.StringVar(&targetsStr, "targets", "", "comma-separated morph target `names` to generate (facial and/or damage targets)")
	fs.Float64Var(&strength, "strength", 1, "displacement strength `multiplier` (> 0)")
	fs.Int64Var(&seed, "seed", 1, "deterministic random `seed` for procedural damage targets")
	fs.BoolVar(&normals, "normals", true, "compute rotated NORMAL deltas alongside POSITION deltas")
	fs.BoolVar(&listOnly, "list", false, "list morph targets with affected vertex counts, max/mean displacement and delta bounds")
	fs.BoolVar(&auditFlag, "audit", false, "audit morph targets for finite deltas, affected vertices and bounding-box delta sanity")
	fs.StringVar(&out, "o", "", "output GLB `file` when generating targets (default out/<name>-morph.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("morph takes one model file, got %d arguments", len(args))
		}
		inputPath := args[0]

		var explicitTargets []string
		if strings.TrimSpace(targetsStr) != "" {
			var err error
			explicitTargets, err = parseListFlag("-targets", targetsStr)
			if err != nil {
				return err
			}
		}

		generating := strings.TrimSpace(pack) != "" || len(explicitTargets) > 0
		if !generating && !listOnly && !auditFlag {
			return usagef("specify -pack, -targets, -list or -audit")
		}
		if generating {
			if _, err := author.ResolveMorphTargets(pack, explicitTargets); err != nil {
				return usagef("%v", err)
			}
			if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 {
				return usagef("-strength must be finite and > 0, got %v", strength)
			}
			if out == "" {
				stem := sanitizeFilePart(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
				out = filepath.Join("out", stem+"-morph.glb")
			}
			if strings.ToLower(filepath.Ext(out)) != ".glb" {
				return usagef("-o %q must end with .glb", out)
			}
		} else if out != "" {
			return usagef("-o requires -pack or -targets")
		}

		doc := morphResult{
			result: result{Version: jsonVersion, Command: "morph"},
			Input:  inputPath,
		}

		sc, ds, err := loadMeshInput(inputPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		if generating {
			rep, err := author.GenerateMorphTargets(sc.Built, author.MorphGenOptions{
				Pack:     pack,
				Targets:  explicitTargets,
				Strength: strength,
				Seed:     seed,
				Normals:  normals,
			})
			if err != nil {
				return err
			}
			doc.Pack = rep.Pack
			doc.Strength = rep.Strength
			doc.Seed = rep.Seed
			doc.Generated = rep.Generated
			doc.Targets = rep.Targets

			// Preserve embedded animations when writing the output GLB.
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scene.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			outBytes, _, err := scene.ExportGLB(sc.Built, modelAnims)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := media.WriteFile(out, outBytes); err != nil {
				return err
			}
			doc.File = out
			doc.Bytes = len(outBytes)
		}

		if auditFlag {
			audit := author.AuditMorphTargets(sc.Built)
			doc.Audit = &audit
			if !generating {
				doc.Targets = audit.Targets
			}
		} else if listOnly {
			doc.Targets = author.InspectMorphTargets(sc.Built)
		}

		if !asJSON {
			if generating {
				fmt.Fprintf(a.stdout, "%s (generated %d targets: %s, %d bytes)\n",
					out, len(doc.Generated), strings.Join(doc.Generated, ", "), doc.Bytes)
			}
			if listOnly || auditFlag || generating {
				if len(doc.Targets) == 0 {
					fmt.Fprintln(a.stdout, "no morph targets")
				} else {
					tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
					fmt.Fprintln(tw, "NAME\tAFFECTED\tMAX_DELTA\tMEAN_DELTA\tBBOX_RATIO\tNORMALS")
					for _, st := range doc.Targets {
						fmt.Fprintf(tw, "%s\t%d/%d\t%.6g\t%.6g\t%.4g\t%t\n",
							st.Name, st.AffectedVertices, st.TotalVertices, st.MaxDelta, st.MeanDelta, st.BBoxRatio, st.HasNormals)
					}
					_ = tw.Flush()
				}
			}
			if doc.Audit != nil {
				status := "PASS"
				if !doc.Audit.Passed {
					status = "FAIL"
				}
				fmt.Fprintf(a.stdout, "audit: %s (%d targets, mesh diagonal %.6g)\n", status, doc.Audit.TargetCount, doc.Audit.MeshDiagonal)
				for _, w := range doc.Audit.Warnings {
					fmt.Fprintf(a.stdout, "  warning: %s\n", w)
				}
				for _, st := range doc.Audit.Targets {
					for _, w := range st.Warnings {
						fmt.Fprintf(a.stdout, "  warning [%s]: %s\n", st.Name, w)
					}
				}
			}
		}

		return a.finish(asJSON, &doc, &doc.result)
	}
}
