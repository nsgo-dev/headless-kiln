package clitexpack

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

var VrmCommand = &cliassemble2.Command{
	Name:    "vrm",
	Args:    "<rigged" + clicore.ModelArgExts + ">",
	Summary: "Export a humanoid kiln rig rigged as a VRM 1.0 avatar: its bones, the expressions its morph targets drive, springs from its hair and skirt chains and MToon materials, in a T-pose; a VRM avatar carries no animation clips, so keep those in the .glb. kiln render and kiln views draw the .vrm",
	Define:  defineVRM,
}

// tornShare is the share of a model's triangles the T-pose may tear before vrm warns of it, and restPoseSlack how far, in degrees, -pose rest may leave an arm off the X axis.
const (
	tornShare     = 0.001
	restPoseSlack = 10.0
)

type VrmResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	// Turned is how far, in degrees, -pose t turned the upper arms, and Torn how many triangles it stretched past scene.TearStretch.
	Turned float64 `json:"turned,omitempty"`
	Torn   int     `json:"torn,omitempty"`
	scenelod.VRMReport
}

// authorsFlag is the repeatable -author flag.
type authorsFlag []string

func (a *authorsFlag) String() string { return strings.Join(*a, ", ") }

func (a *authorsFlag) Set(s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		return fmt.Errorf("an author needs a name")
	}
	*a = append(*a, s)
	return nil
}

func defineVRM(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out, name, version, pose, commercial, modification, avatar, copyright, otherLicense string
		authors                                                                             authorsFlag
		redistribute, asJSON                                                                bool
	)
	fs.StringVar(&out, "o", "", "output `file` (.vrm) (default out/<name>.vrm)")
	fs.StringVar(&name, "name", "", "the avatar's `name` in its meta (default the file's name)")
	fs.StringVar(&version, "version", "", "the avatar's `version` in its meta")
	fs.Var(&authors, "author", "an `author` of the avatar for its meta, repeatable; required")
	fs.StringVar(&copyright, "copyright", "", "copyright `text` for the meta")
	fs.StringVar(&otherLicense, "other-license", "", "`url` of a licence the avatar is also under, such as the terms of the service that generated it")
	fs.StringVar(&avatar, "avatar-permission", "onlyAuthor", "who may act as the avatar: `who` is onlyAuthor, onlySeparatelyLicensedPerson or everyone")
	fs.StringVar(&commercial, "commercial", "personalNonProfit", "commercial use the avatar allows: `use` is personalNonProfit, personalProfit or corporation")
	fs.BoolVar(&redistribute, "redistribute", false, "allow others to redistribute the avatar")
	fs.StringVar(&modification, "modification", "prohibited", "`rights` to modify it: prohibited, allowModification or allowModificationRedistribution")
	fs.StringVar(&pose, "pose", "t", "rest `pose`: t turns the arms out level and bakes that in, as VRM 1.0 asks of a humanoid; rest keeps the rig's own")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("vrm takes one rigged model file, got %d arguments", len(args))
		}
		inPath := args[0]
		if !clicore.IsMeshModel(inPath) {
			return clicore.Usagef("vrm takes a rigged model file, such as the .glb kiln rig writes, got %q", inPath)
		}
		if len(authors) == 0 {
			return clicore.Usagef("vrm needs -author for the avatar's meta")
		}
		for flagName, v := range map[string][2]any{
			"-avatar-permission": {avatar, []string{"onlyAuthor", "onlySeparatelyLicensedPerson", "everyone"}},
			"-commercial":        {commercial, []string{"personalNonProfit", "personalProfit", "corporation"}},
			"-modification":      {modification, []string{"prohibited", "allowModification", "allowModificationRedistribution"}},
		} {
			allowed := v[1].([]string)
			if !slices.Contains(allowed, v[0].(string)) {
				return clicore.Usagef("%s must be %s, got %q", flagName, strings.Join(allowed, ", "), v[0])
			}
		}
		if pose != "t" && pose != "rest" {
			return clicore.Usagef("-pose must be t or rest, got %q", pose)
		}
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if out == "" {
			out = filepath.Join("out", stem+".vrm")
		}
		if !strings.EqualFold(filepath.Ext(out), ".vrm") {
			return clicore.Usagef("-o %q must end with .vrm", out)
		}
		if name == "" {
			name = stem
		}
		abs, err := filepath.Abs(inPath)
		if err != nil {
			return err
		}
		if _, err := os.Stat(abs); err != nil {
			return err
		}
		dir := filepath.Dir(abs)
		id := clicore.SanitizeFilePart(stem)
		fsys, model, err := climesh.ModelDirFS(abs)
		if err != nil {
			return err
		}
		wrapper := filepath.Join(dir, "_kiln_vrm_wrapper.scene.yaml")
		sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(id, id, model), scenecore2.LoadOptions{FS: fsys})
		ds = scenecore4.WrappedModelDiagnostics(wrapper, inPath, ds)
		if err != nil && sc == nil {
			return err
		}
		doc := VrmResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "vrm", Diagnostics: ds}, Input: inPath}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		fail := func(err error, fix string) error {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeVRMUnsupported, Stage: diag.StageExport, File: inPath, Message: err.Error(), Fix: fix})
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if pose == "t" {
			pr, err := scenemesh.PoseArmsT(sc.Built)
			if err != nil {
				return fail(err, "rig the model with kiln rig -template humanoid, or keep its pose with -pose rest")
			}
			doc.Turned, doc.Torn = pr.Turned, pr.Torn
			if pr.Torn > 0 && float64(pr.Torn) >= tornShare*float64(pr.Triangles) {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeVRMPoseTorn, Stage: diag.StageExport, File: inPath,
					Message: fmt.Sprintf("turning the arms %.0f degrees into the T-pose stretched %d of the %d triangles past %.1fx, most of them weighted to %s, and the stretched mesh is the avatar's rest pose", pr.Turned, pr.Torn, pr.Triangles, scenelod.TearStretch, pr.Worst),
					Fix:     "smooth the weights where the sleeve meets the shoulder, rig the model in a T-pose, or keep its own pose with -pose rest"})
			}
		} else if off, bone := scenelod.ArmsOffT(sc.Built); off > restPoseSlack {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeVRMNotTPose, Stage: diag.StageExport, File: inPath,
				Message: fmt.Sprintf("-pose rest keeps %s %.0f degrees off the X axis, but VRM 1.0 requires a humanoid to rest with its arms along it; runtimes that retarget motions onto a T-pose rest will hold the arms off by that much", bone, off),
				Fix:     "drop -pose rest to turn the arms into the T-pose"})
		}
		doc.Diagnostics = append(doc.Diagnostics, scenefbx.Rig{Clips: scenefbx.ModelRig(sc.Built).Clips}.Dropped(inPath, "the .vrm output", "keep the .glb for its clips; a VRM runtime plays motions from files of their own")...)
		// The rig's own springs go into the VRM, the ones kiln clip bakes; a .gltf input keeps none.
		var source []byte
		if climesh.IsVRM(inPath) {
			if source, _, err = climesh.ImportGLB(inPath); err != nil {
				return fail(err, "check the input file")
			}
		} else if strings.EqualFold(filepath.Ext(inPath), ".glb") {
			if source, err = os.ReadFile(inPath); err != nil {
				return fail(err, "check the input file")
			}
		}
		data, rep, err := sceneface.EncodeVRM(sc.Built, scenelod.VRMOptions{
			Source: source,
			Meta: scenelod.VRMMeta{Name: name, Version: version, Authors: authors, Copyright: copyright, OtherLicenseURL: otherLicense,
				AvatarPermission: avatar, CommercialUsage: commercial, AllowRedistribution: redistribute, Modification: modification},
			Look: scenelod.DefaultMToonLook,
		})
		doc.VRMReport = rep
		if err != nil {
			return fail(err, "rig the model with kiln rig -template humanoid, whose joints are named for VRM's bones")
		}
		if len(rep.Missing) > 0 {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeExportAttributeDropped, Stage: diag.StageExport, File: inPath,
				Message: fmt.Sprintf("the model has no morph targets for the expressions %s", strings.Join(rep.Missing, ", ")),
				Fix:     "add them with kiln mesh -add-shapes vrm (a painted face) or arkit,visemes before exporting"})
		}
		chains := false
		for _, o := range sc.Built.Objects {
			o.Walk(func(n *scene3d.Node) bool {
				chains = chains || animbvh.IsChainJoint(n.Name)
				return !chains
			})
		}
		switch {
		case chains && rep.Springs == 0:
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeExportAttributeDropped, Stage: diag.StageExport, File: inPath,
				Message: "the hair and skirt chains get no springs in the VRM, so they hang still in VRM runtimes: the springs come from the VRMC_springBone setup kiln rig -chains writes into a .glb",
				Fix:     "export the .glb kiln rig -chains wrote, or rig the model again with it"})
		case rep.Springs > 0:
			if gd, err := modelfile.Load(source, nil); err == nil && animbvh.OutdatedSetup(gd) {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeExportAttributeDropped, Stage: diag.StageExport, File: inPath,
					Message: "the VRM's springs are the ones an older kiln rig set up, not those kiln clip bakes now",
					Fix:     "rig the model again with kiln rig -chains hair,skirt"})
			}
		}
		if err := mediaexr.WriteFile(out, data); err != nil {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		doc.Output = out
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d bones, %d expressions, %d springs, %d materials)\n", out, len(rep.Bones), len(rep.Expressions), rep.Springs, rep.Materials)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
