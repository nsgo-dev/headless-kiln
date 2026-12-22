package clitests3

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// probeSeen is what the probe command last received.
var probeSeen struct {
	args []string
	c    *clicore.Common
}

// withProbe adds a test-only command, probe, that exercises the shared flags and every way a command can end, chosen by its first argument.
func withProbe(t *testing.T) {
	t.Helper()
	probe := &cliassemble2.Command{
		Name:    "probe",
		Args:    "<mode> [args]",
		Summary: "Test command",
		Define: func(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
			c := clicore.AddCommon(fs, true, true)
			return func(args []string) error {
				if err := c.Validate(fs); err != nil {
					return err
				}
				probeSeen.args, probeSeen.c = args, c
				mode := ""
				if len(args) > 0 {
					mode = args[0]
				}
				switch mode {
				case "ok":
					if c.Json {
						return clicore.WriteJSON(a.Stdout, clicore.JSONResult{Version: clicore.JsonVersion, Command: "probe", OK: true, Diagnostics: []diag.Diagnostic{}})
					}
					fmt.Fprintln(a.Stdout, "ok")
					return nil
				case "fail":
					return errors.New("it broke")
				case "report":
					fmt.Fprintln(a.Stderr, "x.yaml:1: error parse: bad")
					return clicore.ErrReported
				case "report-json":
					if err := clicore.WriteJSON(a.Stdout, clicore.JSONResult{Version: clicore.JsonVersion, Command: "probe", OK: false, Diagnostics: []diag.Diagnostic{{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, Message: "bad"}}}); err != nil {
						return err
					}
					return clicore.ErrReported
				default:
					return clicore.Usagef("unknown mode %q", mode)
				}
			}
		},
	}
	saved := cliassetgraph.Commands
	cliassetgraph.Commands = append(append([]*cliassemble2.Command(nil), cliassetgraph.Commands...), probe)
	t.Cleanup(func() { cliassetgraph.Commands = saved })
}

func TestExitCodes(t *testing.T) {
	withProbe(t)
	tests := []struct {
		name string
		args []string
		want int
	}{
		{"no arguments", nil, clicore.ExitUsage},
		{"help", []string{"help"}, clicore.ExitOK},
		{"-h", []string{"-h"}, clicore.ExitOK},
		{"--help", []string{"--help"}, clicore.ExitOK},
		{"help help", []string{"help", "help"}, clicore.ExitOK},
		{"help schema", []string{"help", "schema"}, clicore.ExitOK},
		{"help unknown", []string{"help", "bogus"}, clicore.ExitUsage},
		{"help two words", []string{"help", "schema", "probe"}, clicore.ExitUsage},
		{"unknown command", []string{"bogus"}, clicore.ExitUsage},
		{"schema", []string{"schema"}, clicore.ExitOK},
		{"schema -h", []string{"schema", "-h"}, clicore.ExitOK},
		{"schema with argument", []string{"schema", "x"}, clicore.ExitUsage},
		{"schema with unknown flag", []string{"schema", "-nope"}, clicore.ExitUsage},
		{"command -h", []string{"probe", "-h"}, clicore.ExitOK},
		{"command -help", []string{"probe", "-help"}, clicore.ExitOK},
		{"command -h after positional", []string{"probe", "ok", "-h"}, clicore.ExitOK},
		{"success", []string{"probe", "ok"}, clicore.ExitOK},
		{"failure", []string{"probe", "fail"}, clicore.ExitFailed},
		{"reported failure", []string{"probe", "report"}, clicore.ExitFailed},
		{"usage error from command", []string{"probe", "what"}, clicore.ExitUsage},
		{"failure on an unfetched Git LFS input", []string{"probe", "what", "testdata/lfs/step.wav"}, clicore.ExitFailed},
		{"reported failure on an unfetched Git LFS input", []string{"probe", "report", "testdata/lfs/hero.glb"}, clicore.ExitFailed},
		{"bad flag value", []string{"probe", "-size", "big", "ok"}, clicore.ExitUsage},
		{"bad -ss", []string{"probe", "-ss", "4", "ok"}, clicore.ExitUsage},
		{"-t and -frame", []string{"probe", "-t", "1", "-frame", "2", "-anim", "a.cutscene.yaml", "ok"}, clicore.ExitUsage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if code, _, stderr := clitest1.RunCapture(t, tt.args...); code != tt.want {
				t.Errorf("kiln %s = exit %d, want %d; stderr:\n%s", strings.Join(tt.args, " "), code, tt.want, stderr)
			}
		})
	}
}

func TestErrorsGoToStderr(t *testing.T) {
	withProbe(t)
	code, stdout, stderr := clitest1.RunCapture(t, "probe", "fail")
	if code != clicore.ExitFailed || stdout != "" || stderr != "kiln probe: it broke\n" {
		t.Errorf("got exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, stderr = clitest1.RunCapture(t, "probe", "report")
	if code != clicore.ExitFailed || stdout != "" || stderr != "x.yaml:1: error parse: bad\n" {
		t.Errorf("reported failure added output: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	_, _, stderr = clitest1.RunCapture(t, "probe", "what")
	if !strings.HasPrefix(stderr, "kiln probe: unknown mode \"what\"\nusage: kiln probe [flags] <mode> [args]\n") {
		t.Errorf("usage error stderr = %q", stderr)
	}
}

// TestUsageErrorsAreShort keeps a mistake from printing the full flag list, which costs a calling agent kilobytes per error: the usage line, the flag the error names and a pointer to kiln help, and with -json only the error line.
func TestUsageErrorsAreShort(t *testing.T) {
	withProbe(t)
	_, _, stderr := clitest1.RunCapture(t, "probe", "-size", "big", "ok")
	want := "invalid value \"big\" for flag -size: want N or WxH with whole numbers, such as 512 or 960x540\nusage: kiln probe [flags] <mode> [args]\n  -size N|WxH\n"
	if !strings.HasPrefix(stderr, want) || !strings.HasSuffix(stderr, "Run 'kiln help probe' for all its flags.\n") || strings.Contains(stderr, "Flags:") {
		t.Errorf("bad flag value stderr = %q", stderr)
	}
	_, _, stderr = clitest1.RunCapture(t, "probe", "-bogus", "ok")
	if stderr != "flag provided but not defined: -bogus\nusage: kiln probe [flags] <mode> [args]\nRun 'kiln help probe' for all its flags.\n" {
		t.Errorf("unknown flag stderr = %q", stderr)
	}
	for _, args := range [][]string{{"render", "-json", "-bogus"}, {"render", "-bogus", "-json"}, {"probe", "-json", "what"}} {
		_, _, stderr = clitest1.RunCapture(t, args...)
		if len(stderr) > 200 || strings.Contains(stderr, "usage:") {
			t.Errorf("kiln %s: %d bytes of stderr: %q", strings.Join(args, " "), len(stderr), stderr)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "probe", "-h"); code != clicore.ExitOK || !strings.Contains(stderr, "Flags:\n") {
		t.Errorf("probe -h lost its flag list: exit %d, %q", code, stderr)
	}
}

func TestHelpOutput(t *testing.T) {
	code, stdout, _ := clitest1.RunCapture(t, "help", "-all")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d", code)
	}
	for _, c := range cliassetgraph.Commands {
		if !strings.Contains(stdout, "  "+c.Name+"  ") {
			t.Errorf("help -all does not list %s:\n%s", c.Name, stdout)
		}
	}
	_, stdout, _ = clitest1.RunCapture(t, "help")
	_, _, stderr := clitest1.RunCapture(t)
	if stderr != stdout {
		t.Errorf("bare kiln writes a different listing to stderr:\n%s", stderr)
	}
	_, stdout, _ = clitest1.RunCapture(t, "help", "schema")
	if !strings.HasPrefix(stdout, "usage: kiln schema "+clibakemaps.FormatArgs+"\n\n") {
		t.Errorf("help schema = %q", stdout)
	}
}

// TestNoFlagNamedH keeps -h meaning help for every command and generator, so `kiln <cmd> -h` and `kiln gen <family> <kind> -h` exit 0.
func TestNoFlagNamedH(t *testing.T) {
	withProbe(t)
	commands := slices.Clone(cliassetgraph.Commands)
	for _, g := range cligen.Catalog {
		commands = append(commands, g.Named())
	}
	for _, c := range commands {
		fs := cliassemble2.NewFlagSet(c, &bytes.Buffer{})
		c.Define(&cliassemble2.App{}, fs)
		for _, name := range []string{"h", "help"} {
			if fs.Lookup(name) != nil {
				t.Errorf("kiln %s defines -%s", c.Name, name)
			}
		}
	}
}

func TestSchemaIsValidJSON(t *testing.T) {
	code, stdout, stderr := clitest1.RunCapture(t, "schema")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !json.Valid([]byte(stdout)) {
		t.Fatal("kiln schema output is not valid JSON")
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	props, _ := doc["properties"].(map[string]any)
	if _, ok := props["layers"]; !ok {
		t.Errorf("schema has no layers property; top-level keys: %v", keys(doc))
	}
	want, err := clibakemaps.FormatSchema("scene")
	if err != nil {
		t.Fatal(err)
	}
	if stdout != string(want) {
		t.Error("kiln schema differs from sceneformat.SceneSchema(nil).Marshal()")
	}
}

func keys(m map[string]any) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	return ks
}

// TestJSONStdoutIsOneDocument checks that with -json stdout holds exactly one JSON value on success and on every kind of failure.
func TestJSONStdoutIsOneDocument(t *testing.T) {
	withProbe(t)
	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantOK   bool
		wantErr  string
	}{
		{"success", []string{"probe", "ok", "-json"}, clicore.ExitOK, true, ""},
		{"error", []string{"probe", "-json", "fail"}, clicore.ExitFailed, false, "it broke"},
		{"reported without document", []string{"probe", "report", "-json"}, clicore.ExitFailed, false, "the command failed; see stderr"},
		{"reported with document", []string{"probe", "report-json", "-json"}, clicore.ExitFailed, false, ""},
		{"usage error from command", []string{"probe", "-json", "what"}, clicore.ExitUsage, false, `unknown mode "what"`},
		{"flag parse error before -json", []string{"probe", "-size", "big", "-json", "ok"}, clicore.ExitUsage, false, `invalid value "big" for flag -size: want N or WxH with whole numbers, such as 512 or 960x540`},
		{"unknown flag", []string{"probe", "-json", "-nope", "ok"}, clicore.ExitUsage, false, "flag provided but not defined: -nope"},
		{"validation error", []string{"probe", "-json=true", "-ss", "9", "ok"}, clicore.ExitUsage, false, "-ss must be between 1 and 3, got 9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := clitest1.RunCapture(t, tt.args...)
			if code != tt.wantCode {
				t.Fatalf("exit %d, want %d; stderr:\n%s", code, tt.wantCode, stderr)
			}
			dec := json.NewDecoder(strings.NewReader(stdout))
			var got clicore.JSONResult
			if err := dec.Decode(&got); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
			}
			if dec.More() {
				t.Fatalf("stdout holds more than one JSON value:\n%s", stdout)
			}
			if got.Version != 1 || got.Command != "probe" || got.OK != tt.wantOK || got.Error != tt.wantErr || got.Diagnostics == nil {
				t.Errorf("document = %+v", got)
			}
		})
	}
}

func TestNoJSONWithoutFlag(t *testing.T) {
	withProbe(t)
	for _, args := range [][]string{
		{"probe", "fail"},
		{"probe", "-json=false", "fail"},
		{"probe", "-size", "big", "-json=false", "ok"},
		{"schema", "-json"}, // schema has no -json flag
	} {
		if _, stdout, _ := clitest1.RunCapture(t, args...); stdout != "" {
			t.Errorf("kiln %s wrote to stdout: %q", strings.Join(args, " "), stdout)
		}
	}
}

func TestParseInterspersed(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantPos  []string
		wantJSON bool
		wantAnim string
	}{
		{"flags first", []string{"-json", "-anim", "a.yaml", "s.yaml"}, []string{"s.yaml"}, true, "a.yaml"},
		{"flags last", []string{"s.yaml", "-anim", "a.yaml", "-json"}, []string{"s.yaml"}, true, "a.yaml"},
		{"flags between", []string{"s.yaml", "-json", "t.yaml", "-anim=a.yaml", "u.yaml"}, []string{"s.yaml", "t.yaml", "u.yaml"}, true, "a.yaml"},
		{"double dash ends flags", []string{"s.yaml", "--", "-json", "x"}, []string{"s.yaml", "-json", "x"}, false, ""},
		{"lone dash is positional", []string{"-", "-json"}, []string{"-"}, true, ""},
		{"nothing", nil, nil, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := flag.NewFlagSet("t", flag.ContinueOnError)
			c := clicore.AddCommon(fs, false, true)
			pos, err := clicore.ParseInterspersed(fs, tt.args)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(pos, tt.wantPos) || c.Json != tt.wantJSON || c.Anim != tt.wantAnim {
				t.Errorf("positional %q json %v anim %q, want %q %v %q", pos, c.Json, c.Anim, tt.wantPos, tt.wantJSON, tt.wantAnim)
			}
		})
	}
}

func TestCommonFlags(t *testing.T) {
	tests := []struct {
		name     string
		pose     bool
		noRender bool
		args     []string
		wantErr  string
		check    func(t *testing.T, c *clicore.Common)
	}{
		{name: "defaults", pose: true, check: func(t *testing.T, c *clicore.Common) {
			if c.Size != (clicore.Size{W: 960, H: 540}) || c.Ss != 1 || c.Json || c.Anim != "" || c.Camera != "" || c.TSet || c.Frame != 0 || c.Fps != 12 || c.Loop {
				t.Errorf("defaults = %+v", *c)
			}
		}},
		{name: "size and ss", args: []string{"-size", "64X36", "-ss", "3"}, check: func(t *testing.T, c *clicore.Common) {
			if c.Size != (clicore.Size{W: 64, H: 36}) || c.Ss != 3 {
				t.Errorf("got %+v", *c)
			}
		}},
		{name: "-t", pose: true, args: []string{"-t", "0.25"}, check: func(t *testing.T, c *clicore.Common) {
			if !c.TSet || c.T != 0.25 {
				t.Errorf("got %+v", *c)
			}
		}},
		{name: "-t 0 is set", pose: true, args: []string{"-t", "0"}, check: func(t *testing.T, c *clicore.Common) {
			if !c.TSet {
				t.Error("-t 0 not recorded as given")
			}
		}},
		{name: "-frame", pose: true, args: []string{"-frame", "4", "-anim", "a.cutscene.yaml"}, check: func(t *testing.T, c *clicore.Common) {
			if c.Frame != 4 || c.TSet {
				t.Errorf("got %+v", *c)
			}
		}},
		{name: "size N is square", args: []string{"-size", "96"}, check: func(t *testing.T, c *clicore.Common) {
			if c.Size != (clicore.Size{W: 96, H: 96}) {
				t.Errorf("-size 96 gave %+v, want 96x96", c.Size)
			}
		}},
		{name: "size not numbers", args: []string{"-size", "axb"}, wantErr: "want N or WxH with whole numbers"},
		{name: "size missing height", args: []string{"-size", "960x"}, wantErr: "want N or WxH with whole numbers"},
		{name: "size zero", args: []string{"-size", "0x10"}, wantErr: "between 1 and 8192"},
		{name: "size too big", args: []string{"-size", "9000x10"}, wantErr: "between 1 and 8192"},
		{name: "ss too big", args: []string{"-ss", "4"}, wantErr: "-ss must be between 1 and 3, got 4"},
		{name: "ss zero", args: []string{"-ss", "0"}, wantErr: "-ss must be between 1 and 3, got 0"},
		{name: "supersampled size too big", args: []string{"-size", "4000x10", "-ss", "3"}, wantErr: "renders at 12000x30"},
		{name: "t and frame", pose: true, args: []string{"-t", "1", "-frame", "1", "-anim", "a"}, wantErr: "mutually exclusive"},
		{name: "negative t", pose: true, args: []string{"-t", "-1"}, wantErr: "-t must be a time of 0 or more seconds"},
		{name: "NaN t", pose: true, args: []string{"-t", "NaN"}, wantErr: "-t must be a time of 0 or more seconds"},
		{name: "frame zero", pose: true, args: []string{"-frame", "0", "-anim", "a"}, wantErr: "-frame is 1-based, got 0"},
		{name: "frame without anim", pose: true, args: []string{"-frame", "2"}, wantErr: "-frame needs -anim"},
		{name: "fps", args: []string{"-fps", "24", "-loop", "-anim", "a"}, check: func(t *testing.T, c *clicore.Common) {
			if c.Fps != 24 || !c.Loop {
				t.Errorf("got %+v", *c)
			}
		}},
		{name: "fps zero", args: []string{"-fps", "0", "-anim", "a"}, wantErr: "-fps must be between 1 and 240, got 0"},
		{name: "fps too high", args: []string{"-fps", "241", "-anim", "a"}, wantErr: "-fps must be between 1 and 240, got 241"},
		{name: "fps and loop without anim", args: []string{"-fps", "24", "-loop"}, wantErr: "-fps and -loop need -anim"},
		{name: "no pose flags without pose", args: []string{"-t", "1"}, wantErr: "flag provided but not defined: -t"},
		// check never renders: it has no -ss, and -size only sets the viewport the framing checks measure against.
		{name: "no ss without rendering", noRender: true, args: []string{"-ss", "2"}, wantErr: "flag provided but not defined: -ss"},
		{name: "size without rendering", noRender: true, args: []string{"-size", "8000x8000"}, check: func(t *testing.T, c *clicore.Common) {
			if c.Size != (clicore.Size{W: 8000, H: 8000}) || c.Ss != 1 {
				t.Errorf("got %+v", *c)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := flag.NewFlagSet("t", flag.ContinueOnError)
			fs.SetOutput(&bytes.Buffer{})
			c := clicore.AddCommon(fs, tt.pose, !tt.noRender)
			_, err := clicore.ParseInterspersed(fs, tt.args)
			if err == nil {
				err = c.Validate(fs)
			}
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			tt.check(t, c)
		})
	}
}
