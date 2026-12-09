package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// runCapture runs kiln with args and returns the exit code and what it wrote to stdout and stderr.
func runCapture(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(args, &app{stdin: strings.NewReader(""), stdout: &out, stderr: &errOut})
	return code, out.String(), errOut.String()
}

// probeSeen is what the probe command last received.
var probeSeen struct {
	args []string
	c    *common
}

// withProbe adds a test-only command, probe, that exercises the shared flags and every way a command can end, chosen by its first argument.
func withProbe(t *testing.T) {
	t.Helper()
	probe := &command{
		name:    "probe",
		args:    "<mode> [args]",
		summary: "Test command",
		define: func(a *app, fs *flag.FlagSet) func([]string) error {
			c := addCommon(fs, true, true)
			return func(args []string) error {
				if err := c.validate(fs); err != nil {
					return err
				}
				probeSeen.args, probeSeen.c = args, c
				mode := ""
				if len(args) > 0 {
					mode = args[0]
				}
				switch mode {
				case "ok":
					if c.json {
						return writeJSON(a.stdout, result{Version: jsonVersion, Command: "probe", OK: true, Diagnostics: []diag.Diagnostic{}})
					}
					fmt.Fprintln(a.stdout, "ok")
					return nil
				case "fail":
					return errors.New("it broke")
				case "report":
					fmt.Fprintln(a.stderr, "x.yaml:1: error parse: bad")
					return errReported
				case "report-json":
					if err := writeJSON(a.stdout, result{Version: jsonVersion, Command: "probe", OK: false, Diagnostics: []diag.Diagnostic{{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, Message: "bad"}}}); err != nil {
						return err
					}
					return errReported
				default:
					return usagef("unknown mode %q", mode)
				}
			}
		},
	}
	saved := commands
	commands = append(append([]*command(nil), commands...), probe)
	t.Cleanup(func() { commands = saved })
}

func TestExitCodes(t *testing.T) {
	withProbe(t)
	tests := []struct {
		name string
		args []string
		want int
	}{
		{"no arguments", nil, ExitUsage},
		{"help", []string{"help"}, ExitOK},
		{"-h", []string{"-h"}, ExitOK},
		{"--help", []string{"--help"}, ExitOK},
		{"help help", []string{"help", "help"}, ExitOK},
		{"help schema", []string{"help", "schema"}, ExitOK},
		{"help unknown", []string{"help", "bogus"}, ExitUsage},
		{"help two words", []string{"help", "schema", "probe"}, ExitUsage},
		{"unknown command", []string{"bogus"}, ExitUsage},
		{"schema", []string{"schema"}, ExitOK},
		{"schema -h", []string{"schema", "-h"}, ExitOK},
		{"schema with argument", []string{"schema", "x"}, ExitUsage},
		{"schema with unknown flag", []string{"schema", "-nope"}, ExitUsage},
		{"command -h", []string{"probe", "-h"}, ExitOK},
		{"command -help", []string{"probe", "-help"}, ExitOK},
		{"command -h after positional", []string{"probe", "ok", "-h"}, ExitOK},
		{"success", []string{"probe", "ok"}, ExitOK},
		{"failure", []string{"probe", "fail"}, ExitFailed},
		{"reported failure", []string{"probe", "report"}, ExitFailed},
		{"usage error from command", []string{"probe", "what"}, ExitUsage},
		{"bad flag value", []string{"probe", "-size", "big", "ok"}, ExitUsage},
		{"bad -ss", []string{"probe", "-ss", "4", "ok"}, ExitUsage},
		{"-t and -frame", []string{"probe", "-t", "1", "-frame", "2", "-anim", "a.cutscene.yaml", "ok"}, ExitUsage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if code, _, stderr := runCapture(t, tt.args...); code != tt.want {
				t.Errorf("kiln %s = exit %d, want %d; stderr:\n%s", strings.Join(tt.args, " "), code, tt.want, stderr)
			}
		})
	}
}

func TestErrorsGoToStderr(t *testing.T) {
	withProbe(t)
	code, stdout, stderr := runCapture(t, "probe", "fail")
	if code != ExitFailed || stdout != "" || stderr != "kiln probe: it broke\n" {
		t.Errorf("got exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, stderr = runCapture(t, "probe", "report")
	if code != ExitFailed || stdout != "" || stderr != "x.yaml:1: error parse: bad\n" {
		t.Errorf("reported failure added output: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	_, _, stderr = runCapture(t, "probe", "what")
	if !strings.HasPrefix(stderr, "kiln probe: unknown mode \"what\"\nusage: kiln probe [flags] <mode> [args]\n") {
		t.Errorf("usage error stderr = %q", stderr)
	}
}

// TestUsageErrorsAreShort keeps a mistake from printing the full flag list, which costs a calling agent kilobytes per error: the usage line, the flag the error names and a pointer to kiln help, and with -json only the error line.
func TestUsageErrorsAreShort(t *testing.T) {
	withProbe(t)
	_, _, stderr := runCapture(t, "probe", "-size", "big", "ok")
	want := "invalid value \"big\" for flag -size: want WxH, such as 960x540\nusage: kiln probe [flags] <mode> [args]\n  -size WxH\n"
	if !strings.HasPrefix(stderr, want) || !strings.HasSuffix(stderr, "Run 'kiln help probe' for all its flags.\n") || strings.Contains(stderr, "Flags:") {
		t.Errorf("bad flag value stderr = %q", stderr)
	}
	_, _, stderr = runCapture(t, "probe", "-bogus", "ok")
	if stderr != "flag provided but not defined: -bogus\nusage: kiln probe [flags] <mode> [args]\nRun 'kiln help probe' for all its flags.\n" {
		t.Errorf("unknown flag stderr = %q", stderr)
	}
	for _, args := range [][]string{{"render", "-json", "-bogus"}, {"render", "-bogus", "-json"}, {"probe", "-json", "what"}} {
		_, _, stderr = runCapture(t, args...)
		if len(stderr) > 200 || strings.Contains(stderr, "usage:") {
			t.Errorf("kiln %s: %d bytes of stderr: %q", strings.Join(args, " "), len(stderr), stderr)
		}
	}
	if code, _, stderr := runCapture(t, "probe", "-h"); code != ExitOK || !strings.Contains(stderr, "Flags:\n") {
		t.Errorf("probe -h lost its flag list: exit %d, %q", code, stderr)
	}
}

func TestHelpOutput(t *testing.T) {
	code, stdout, _ := runCapture(t, "help")
	if code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	for _, c := range commands {
		if !strings.Contains(stdout, "  "+c.name+"  ") {
			t.Errorf("help does not list %s:\n%s", c.name, stdout)
		}
	}
	_, _, stderr := runCapture(t)
	if stderr != stdout {
		t.Errorf("bare kiln writes a different listing to stderr:\n%s", stderr)
	}
	_, stdout, _ = runCapture(t, "help", "schema")
	if !strings.HasPrefix(stdout, "usage: kiln schema "+formatArgs+"\n\n") {
		t.Errorf("help schema = %q", stdout)
	}
}

// TestNoFlagNamedH keeps -h meaning help for every command, so `kiln <cmd> -h` exits 0.
func TestNoFlagNamedH(t *testing.T) {
	withProbe(t)
	for _, c := range commands {
		fs := newFlagSet(c, &bytes.Buffer{})
		c.define(&app{}, fs)
		for _, name := range []string{"h", "help"} {
			if fs.Lookup(name) != nil {
				t.Errorf("kiln %s defines -%s", c.name, name)
			}
		}
	}
}

func TestSchemaIsValidJSON(t *testing.T) {
	code, stdout, stderr := runCapture(t, "schema")
	if code != ExitOK {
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
	want, err := formatSchema("scene")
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
		{"success", []string{"probe", "ok", "-json"}, ExitOK, true, ""},
		{"error", []string{"probe", "-json", "fail"}, ExitFailed, false, "it broke"},
		{"reported without document", []string{"probe", "report", "-json"}, ExitFailed, false, "the command failed; see stderr"},
		{"reported with document", []string{"probe", "report-json", "-json"}, ExitFailed, false, ""},
		{"usage error from command", []string{"probe", "-json", "what"}, ExitUsage, false, `unknown mode "what"`},
		{"flag parse error before -json", []string{"probe", "-size", "big", "-json", "ok"}, ExitUsage, false, `invalid value "big" for flag -size: want WxH, such as 960x540`},
		{"unknown flag", []string{"probe", "-json", "-nope", "ok"}, ExitUsage, false, "flag provided but not defined: -nope"},
		{"validation error", []string{"probe", "-json=true", "-ss", "9", "ok"}, ExitUsage, false, "-ss must be between 1 and 3, got 9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := runCapture(t, tt.args...)
			if code != tt.wantCode {
				t.Fatalf("exit %d, want %d; stderr:\n%s", code, tt.wantCode, stderr)
			}
			dec := json.NewDecoder(strings.NewReader(stdout))
			var got result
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
		if _, stdout, _ := runCapture(t, args...); stdout != "" {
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
			c := addCommon(fs, false, true)
			pos, err := parseInterspersed(fs, tt.args)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(pos, tt.wantPos) || c.json != tt.wantJSON || c.anim != tt.wantAnim {
				t.Errorf("positional %q json %v anim %q, want %q %v %q", pos, c.json, c.anim, tt.wantPos, tt.wantJSON, tt.wantAnim)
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
		check    func(t *testing.T, c *common)
	}{
		{name: "defaults", pose: true, check: func(t *testing.T, c *common) {
			if c.size != (size{960, 540}) || c.ss != 1 || c.json || c.anim != "" || c.camera != "" || c.tSet || c.frame != 0 || c.fps != 12 || c.loop {
				t.Errorf("defaults = %+v", *c)
			}
		}},
		{name: "size and ss", args: []string{"-size", "64X36", "-ss", "3"}, check: func(t *testing.T, c *common) {
			if c.size != (size{64, 36}) || c.ss != 3 {
				t.Errorf("got %+v", *c)
			}
		}},
		{name: "-t", pose: true, args: []string{"-t", "0.25"}, check: func(t *testing.T, c *common) {
			if !c.tSet || c.t != 0.25 {
				t.Errorf("got %+v", *c)
			}
		}},
		{name: "-t 0 is set", pose: true, args: []string{"-t", "0"}, check: func(t *testing.T, c *common) {
			if !c.tSet {
				t.Error("-t 0 not recorded as given")
			}
		}},
		{name: "-frame", pose: true, args: []string{"-frame", "4", "-anim", "a.cutscene.yaml"}, check: func(t *testing.T, c *common) {
			if c.frame != 4 || c.tSet {
				t.Errorf("got %+v", *c)
			}
		}},
		{name: "size without x", args: []string{"-size", "960"}, wantErr: `invalid value "960" for flag -size: want WxH, such as 960x540`},
		{name: "size not numbers", args: []string{"-size", "axb"}, wantErr: "want WxH with whole numbers"},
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
		{name: "fps", args: []string{"-fps", "24", "-loop", "-anim", "a"}, check: func(t *testing.T, c *common) {
			if c.fps != 24 || !c.loop {
				t.Errorf("got %+v", *c)
			}
		}},
		{name: "fps zero", args: []string{"-fps", "0", "-anim", "a"}, wantErr: "-fps must be between 1 and 240, got 0"},
		{name: "fps too high", args: []string{"-fps", "241", "-anim", "a"}, wantErr: "-fps must be between 1 and 240, got 241"},
		{name: "fps and loop without anim", args: []string{"-fps", "24", "-loop"}, wantErr: "-fps and -loop need -anim"},
		{name: "no pose flags without pose", args: []string{"-t", "1"}, wantErr: "flag provided but not defined: -t"},
		// check never renders: it has no -ss, and -size only sets the viewport the framing checks measure against.
		{name: "no ss without rendering", noRender: true, args: []string{"-ss", "2"}, wantErr: "flag provided but not defined: -ss"},
		{name: "size without rendering", noRender: true, args: []string{"-size", "8000x8000"}, check: func(t *testing.T, c *common) {
			if c.size != (size{8000, 8000}) || c.ss != 1 {
				t.Errorf("got %+v", *c)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := flag.NewFlagSet("t", flag.ContinueOnError)
			fs.SetOutput(&bytes.Buffer{})
			c := addCommon(fs, tt.pose, !tt.noRender)
			_, err := parseInterspersed(fs, tt.args)
			if err == nil {
				err = c.validate(fs)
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
