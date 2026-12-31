package clitests7

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshfiretruck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshuvcopy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/f/meshfe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/r/meshro"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/s/meshsi"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/t/meshtr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/t/meshtu"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
)

// mergedKinds are the kinds that hold both a former top-level generator and the catalog's kind of the same name: every pick of either builder, and for the catalog's own builder a file it writes with its defaults.
var mergedKinds = []struct {
	kind string
	// top are the arguments that pick each type of the former top-level command.
	top [][]string
	// old are those that pick each type the catalog's kind had, with the name it had there.
	old []oldPick
	// write is the catalog's former generator with its default flags.
	write func(path, style string) error
}{
	{"tree", picks("-style", []string{"oak", "pine", "birch", "dead", "bush"}), oldPicks([]string{"-build", "solid", "-style"}, meshtr.MeshtreeStyles, nil), func(path, style string) error {
		o := authormeshuvcopy.DefaultMeshTreeOptions()
		o.Species = style
		_, err := authormeshuvcopy.WriteMeshTreeGLB(path, o)
		return err
	}},
	{"rock", picks("-type", sceneperf.RockPresets()), oldPicks([]string{"-type"}, meshro.MeshrockTypes, map[string]string{"smooth-boulder": "boulder", "layered-cliff": "cliff", "crystal-cluster": "crystal"}), func(path, style string) error {
		o := authormeshrocket.DefaultMeshRockOptions()
		o.Style = style
		_, err := authormeshrocket.WriteMeshRockGLB(path, o)
		return err
	}},
	{"fence", picks("-rect", []string{"6,4"}, scenewaterbody.FenceStyles()...), oldPicks([]string{"-style"}, meshfe.MeshfenceStyles, nil), func(path, style string) error {
		o := authormeshfiretruck.DefaultMeshFenceOptions()
		o.Style = style
		_, err := authormeshfiretruck.WriteMeshFenceGLB(path, o)
		return err
	}},
	{"sign", picks("-type", sceneprop.SignTypes()), oldPicks([]string{"-type"}, meshsi.MeshsignTypes, map[string]string{"blank-road-sign": "roadsign", "blank-tavern-sign": "tavern", "blank-notice-board": "noticeboard"}), func(path, style string) error {
		o := authormeshsplit.DefaultMeshSignOptions()
		o.Style = style
		_, err := authormeshsplit.WriteMeshSignGLB(path, o)
		return err
	}},
	{"turret", picks("-type", scenewaterbody.TurretTypes()), oldPicks([]string{"-type"}, meshtu.MeshturretTypes, nil), func(path, style string) error {
		o := authormeshuvcopy.DefaultMeshTurretOptions()
		o.Style = style
		_, err := authormeshuvcopy.WriteMeshTurretGLB(path, o)
		return err
	}},
	{"train", picks("-type", scenewaterbody.TrainTypes()), oldPicks([]string{"-type"}, meshtr.MeshtrainTypes, map[string]string{"steel-boxcar": "boxcar", "streetcar": "tram"}), func(path, style string) error {
		o := authormeshbook.DefaultMeshTrainOptions()
		o.Style = style
		_, err := authormeshbook.WriteMeshTrainGLB(path, o)
		return err
	}},
}

type oldPick struct {
	args []string
	// was is the type's name before the merge.
	was string
}

// picks returns name with each of values, or with values and each of styles as -style.
func picks(name string, values []string, styles ...string) [][]string {
	var all [][]string
	for _, v := range values {
		if len(styles) == 0 {
			all = append(all, []string{name, v})
		}
		for _, s := range styles {
			all = append(all, []string{name, v, "-style", s})
		}
	}
	return all
}

func oldPicks(args, values []string, was map[string]string) []oldPick {
	var all []oldPick
	for _, v := range values {
		p := oldPick{args: append(slices.Clone(args), v), was: v}
		if w := was[v]; w != "" {
			p.was = w
		}
		all = append(all, p)
	}
	return all
}

// TestGenMergedKinds holds every type of the two generators each merged kind holds to a model gltfcheck passes, and the types of the catalog's former kind to the bytes its engine writes with its own defaults.
func TestGenMergedKinds(t *testing.T) {
	for _, k := range mergedKinds {
		t.Run(k.kind, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			run := func(args ...string) []byte {
				t.Helper()
				out := filepath.Join(dir, "out.glb")
				if code, _, stderr := clitest1.RunCapture(t, slices.Concat([]string{"gen", "mesh", k.kind}, args, []string{"-o", out})...); code != clicore.ExitOK {
					t.Fatalf("kiln gen mesh %s %v: exit %d, %s", k.kind, args, code, stderr)
				}
				if code, stdout, stderr := clitest1.RunCapture(t, "gltfcheck", out); code != clicore.ExitOK {
					t.Errorf("kiln gltfcheck of gen mesh %s %v: exit %d, %s%s", k.kind, args, code, stdout, stderr)
				}
				data, err := os.ReadFile(out)
				if err != nil {
					t.Fatal(err)
				}
				return data
			}
			for _, args := range k.top {
				run(args...)
			}
			for _, p := range k.old {
				was := filepath.Join(dir, "was.glb")
				if err := k.write(was, p.was); err != nil {
					t.Fatal(err)
				}
				want, err := os.ReadFile(was)
				if err != nil {
					t.Fatal(err)
				}
				// Every generator's file has its z-fighting surfaces lifted apart.
				if want, _, err = authorglb.SeparateCoplanar(want); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(run(p.args...), want) {
					t.Errorf("kiln gen mesh %s %v differs from the former generator's %s", k.kind, p.args, p.was)
				}
			}
		})
	}
}

// TestGenMergedKindFlags holds a merged kind to refuse a flag of its other builder, saying whose it is, and to its defaults.
func TestGenMergedKindFlags(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.glb")
	for _, c := range []struct{ args, want string }{
		{"tree -crown-radius 2", "-crown-radius is for -build solid, not for -build cards of oak"},
		{"tree -style palm -leaf-size 1", "-leaf-size is for -build cards, not for -build solid of palm"},
		{"tree -style palm -build cards", "-style palm has no -build cards"},
		{"tree -style dead -build solid", "-style dead has no -build solid"},
		{"tree -build lace", "-build must be cards or solid"},
		{"tree -style maple", "-style must be one of oak, pine, birch, dead, bush, palm or deadwood"},
		{"rock -moss 0.5", "-moss is for the plain types, not for -type boulder"},
		{"rock -type stalagmite -facets 3", "-facets is for the fractured types, not for -type stalagmite"},
		{"rock -type crystals", "-type must be one of boulder, "},
		{"fence -style hedge", "-style hedge needs one of -points"},
		{"fence -style picket -rect 4,4", "-rect is for the styles along a path, not for -style picket"},
		{"sign -type waypost -text HI", "-text is for the types that show text, not for -type waypost"},
		{"sign -type tavern", "-type must be one of road-sign, "},
		{"turret -type tesla -theme military", "-theme is for the articulated types, not for -type tesla"},
		{"train -length 9", "-length is for the one-piece types, not for -type "},
		{"train -type steam -cargo ore", "-cargo is for the articulated types, not for -type steam"},
	} {
		args := append([]string{"gen", "mesh"}, strings.Fields(c.args)...)
		if code, _, stderr := clitest1.RunCapture(t, append(args, "-o", out)...); code != clicore.ExitUsage || !strings.Contains(stderr, c.want) {
			t.Errorf("kiln gen mesh %s: exit %d, stderr %q; want %d with %q", c.args, code, stderr, clicore.ExitUsage, c.want)
		}
	}
	for args, want := range map[string]string{
		"fence":                    `"style":"picket"`,
		"fence -circle 4":          `"style":"wooden-fence"`,
		"tree":                     `"build":"cards"`,
		"tree -style palm":         `"build":"solid"`,
		"rock":                     `"type":"boulder"`,
		"rock -type layered-cliff": `"type":"layered-cliff"`,
		"sign -type waypost":       `"type":"waypost"`,
	} {
		code, stdout, stderr := clitest1.RunCapture(t, slices.Concat([]string{"gen", "mesh"}, strings.Fields(args), []string{"-json", "-o", out})...)
		if doc := strings.ReplaceAll(stdout, `": "`, `":"`); code != clicore.ExitOK || !strings.Contains(doc, want) || !strings.Contains(doc, `"file":`) {
			t.Errorf("kiln gen mesh %s: exit %d, %s%s; want %s and a file", args, code, stdout, stderr, want)
		}
	}
}
