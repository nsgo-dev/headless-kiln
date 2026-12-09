package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var mcpCommand = &command{
	name:    "mcp",
	summary: "Serve check, inspect, build, render, views, compare, fit, export and assets as Model Context Protocol tools, and each format's spec and schema as resources, over stdin and stdout, running each call as its own kiln process",
	define:  defineMCP,
}

func defineMCP(a *app, fs *flag.FlagSet) func(args []string) error {
	return func(args []string) error {
		if len(args) != 0 {
			return usagef("mcp takes no arguments, got %d", len(args))
		}
		t := &mcp.IOTransport{Reader: io.NopCloser(a.stdin), Writer: nopWriteCloser{a.stdout}}
		err := newMCPServer(a).Run(context.Background(), t)
		if errors.Is(err, io.EOF) || errors.Is(err, mcp.ErrConnectionClosed) {
			return nil
		}
		return err
	}
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

// mcpInput is the arguments of every kiln MCP tool; each tool's schema lists the subset it takes.
type mcpInput struct {
	Path    string   `json:"path"`
	Text    string   `json:"text"`
	Dir     string   `json:"dir"`
	Out     string   `json:"out"`
	Preview string   `json:"preview"`
	Image   bool     `json:"image"`
	Args    []string `json:"args"`
}

// mcpTool is one tool: its schema properties beyond the shared ones, and how it turns the input file's kind into a kiln command line.
type mcpTool struct {
	name, desc string
	props      map[string]any
	// argv returns the kiln arguments for the input file, which is already relative to the working directory, and a temporary directory to remove afterwards, if any.
	argv func(in *mcpInput, file string) (args []string, tmp string, err error)
	// fileless tools take no path or text, only dir and args.
	fileless bool
	// fileOnly tools take a path but no inline text, which would cost every turn its schema for files that are already written by then.
	fileOnly bool
	// image is the report field naming the PNG returned as an image content when the call sets image; build returns its preview whenever one is asked for.
	image string
}

// Shared schema properties. Every token of a tool schema costs the calling agent context, so the descriptions say only what the name does not.
var (
	mcpPath    = map[string]any{"type": "string", "description": "File, relative to dir"}
	mcpText    = map[string]any{"type": "string", "description": "YAML used as path's content without touching path; its relative paths resolve from path's directory"}
	mcpDir     = map[string]any{"type": "string", "description": "Working directory (default: the server's, or a temp dir for text)"}
	mcpDirFile = map[string]any{"type": "string", "description": "Working directory"}
	mcpArgs    = map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Extra kiln flags, e.g. [\"-anim\",\"a.cutscene.yaml\"]"}
	mcpImage   = map[string]any{"type": "boolean", "description": "Also return the PNG as an image"}
)

// mcpOut is the schema of a tool's out property.
func mcpOut(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

// mcpCommandArgv returns an argv function running the kiln command name on the input file with -json, and -o when the call sets out.
func mcpCommandArgv(name string) func(in *mcpInput, file string) ([]string, string, error) {
	return func(in *mcpInput, file string) ([]string, string, error) {
		args := []string{name, file, "-json"}
		if in.Out != "" {
			args = append(args, "-o", in.Out)
		}
		return append(args, in.Args...), "", nil
	}
}

// mcpTools are the tools kiln mcp serves, in the order it lists them.
var mcpTools = []mcpTool{
	{
		name: "check",
		desc: "Check a scene (args: -anim, -budget), or build and check a *.cad.yaml, *.sculpt.yaml, *.assembly.yaml, .glb, .obj or .stl; args -print fdm|sla|sls, -min-wall, -min-clearance. Returns kiln's JSON: ok, diagnostics with file, line, message, fix.",
		argv: func(in *mcpInput, file string) ([]string, string, error) {
			return append([]string{"check", file, "-json"}, in.Args...), "", nil
		},
	},
	{
		name: "inspect",
		desc: "Inspect a scene: JSON counts, bounds, camera, lights, islands, diagnostics; args add -nodes, -skins, -topology, -features, -anim, -pick, -measure, -contacts, -section, -thickness, -print fdm|sla|sls. A *.cad.yaml, *.sculpt.yaml, *.assembly.yaml, .glb, .obj or .stl takes only -measure, -contacts, -section, -thickness, -print, -topology, -features.",
		argv: func(in *mcpInput, file string) ([]string, string, error) {
			return append([]string{"inspect", file, "-json"}, in.Args...), "", nil
		},
	},
	{
		name:  "build",
		desc:  "Build a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml into a mesh. Returns kiln's JSON report.",
		props: map[string]any{"out": mcpOut(meshFormatExts + " (default: under out/)"), "preview": mcpOut("Preview PNG to render and return")},
		image: "preview",
		argv: func(in *mcpInput, file string) ([]string, string, error) {
			kind := mcpKind(file)
			if kind == "check" {
				return nil, "", fmt.Errorf("build takes a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file, got %q", file)
			}
			args := []string{kind, file, "-json"}
			if in.Out != "" {
				args = append(args, "-o", in.Out)
			}
			if in.Preview != "" {
				args = append(args, "-preview", in.Preview)
			}
			return append(args, in.Args...), "", nil
		},
	},
	{
		name:  "render",
		desc:  "Render a scene still (args: -size, -anim, -t, -frame, -camera, -view). Returns kiln's JSON report.",
		props: map[string]any{"out": mcpOut("PNG (default: under out/)"), "image": mcpImage},
		image: "file",
		argv:  mcpCommandArgv("render"),
	},
	{
		name:     "views",
		desc:     "Render a scene's front, right, back, left, top and iso views as one sheet (args: -o, -views, -target, -anim, -t).",
		fileOnly: true,
		props:    map[string]any{"image": mcpImage},
		image:    "file",
		argv:     mcpCommandArgv("views"),
	},
	{
		name:     "compare",
		desc:     "Compare a model's silhouettes with references (args: a *.reference.yaml or -ref-front etc., -o overlay PNG, -target, -suggest). JSON per view: iou, regions over or under by part.",
		fileOnly: true,
		props:    map[string]any{"image": mcpImage},
		image:    "file",
		argv:     mcpCommandArgv("compare"),
	},
	{
		name:     "fit",
		desc:     "Fit numbers of a *.sculpt.yaml or *.cad.yaml to references (args: -ref, -vary PATH:DELTA, -auto, -o) into a copy.",
		fileOnly: true,
		argv:     mcpCommandArgv("fit"),
	},
	{
		name:     "export",
		desc:     "Export a scene to .glb, .obj, .stl, .3mf or .step (args: -o, -anim, -only, -t).",
		fileOnly: true,
		argv:     mcpCommandArgv("export"),
	},
	{
		name: "assets",
		desc: "CC0/CC-BY models, materials, HDRIs. needsKey: keys a person must set.",
		props: map[string]any{
			"dir":  map[string]any{"type": "string", "description": "Working directory"},
			"args": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "kiln assets args: [\"search\",\"sky\",\"-type\",\"hdri\"], [\"get\",\"polyhaven:Lantern_01\"], thumb, sources"},
		},
		fileless: true,
		argv: func(in *mcpInput, _ string) ([]string, string, error) {
			if len(in.Args) == 0 || !slices.Contains([]string{"search", "get", "thumb", "sources"}, in.Args[0]) {
				return nil, "", errors.New("args must start with search, get, thumb or sources")
			}
			return append([]string{"assets", "-json"}, in.Args...), "", nil
		},
	},
}

// mcpKind returns the kiln command that builds file: cad, sculpt or assemble, or check for anything else.
func mcpKind(file string) string {
	switch {
	case isCADFile(file):
		return "cad"
	case isSculptFile(file):
		return "sculpt"
	case isAssemblyFile(file):
		return "assemble"
	}
	return "check"
}

// newMCPServer returns the MCP server of kiln mcp, its tools running kiln as the executable of a.
func newMCPServer(a *app) *mcp.Server {
	version := "devel"
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" {
		version = bi.Main.Version
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "kiln", Version: version}, &mcp.ServerOptions{Instructions: mcpInstructions})
	addMCPFormatResources(s)
	for _, t := range mcpTools {
		props := map[string]any{"path": mcpPath, "text": mcpText, "dir": mcpDir, "args": mcpArgs}
		switch {
		case t.fileless:
			props = map[string]any{}
		case t.fileOnly:
			props = map[string]any{"path": mcpPath, "dir": mcpDirFile, "args": mcpArgs}
		}
		for k, v := range t.props {
			props[k] = v
		}
		schema := map[string]any{"type": "object", "properties": props}
		s.AddTool(&mcp.Tool{Name: t.name, Description: t.desc, InputSchema: schema}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return a.callMCPTool(ctx, t, req.Params.Arguments)
		})
	}
	return s
}

// callMCPTool runs one tool call as a kiln process of its own, in the call's working directory, so no state, working directory or failure is shared between calls. Problems with the call itself come back as tool errors for the agent to fix.
func (a *app) callMCPTool(ctx context.Context, t mcpTool, raw json.RawMessage) (*mcp.CallToolResult, error) {
	var in mcpInput
	if len(raw) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&in); err != nil {
			return mcpError(fmt.Errorf("%s: %v", t.name, err)), nil
		}
	}
	res, err := a.runMCPTool(ctx, t, &in)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return mcpError(fmt.Errorf("%s: %v", t.name, err)), nil
	}
	return res, nil
}

func (a *app) runMCPTool(ctx context.Context, t mcpTool, in *mcpInput) (*mcp.CallToolResult, error) {
	dir := in.Dir
	if dir != "" {
		st, err := os.Stat(dir)
		if err != nil {
			return nil, err
		}
		if !st.IsDir() {
			return nil, fmt.Errorf("dir %q is not a directory", dir)
		}
	}
	file, renamed := in.Path, false
	if t.fileless {
		if file != "" || in.Text != "" {
			return nil, errors.New("takes no path or text")
		}
	} else if t.fileOnly && in.Text != "" {
		return nil, errors.New("takes a path, not text")
	} else if in.Text != "" {
		if file == "" {
			if t.name == "build" {
				return nil, errors.New("path must name the inline text's format, such as part.cad.yaml")
			}
			file = "inline.scene.yaml"
		}
		fresh := dir == ""
		if fresh {
			tmp, err := os.MkdirTemp("", "kiln-mcp-")
			if err != nil {
				return nil, err
			}
			// Outputs default to out/ under dir, so the directory stays when they are there.
			defer os.Remove(tmp)
			dir = tmp
		}
		written, made, err := writeInlineText(dir, file, in.Text, fresh)
		if made != "" {
			defer os.Remove(made)
		}
		if err != nil {
			return nil, err
		}
		if filepath.IsAbs(written) {
			defer os.Remove(written)
		} else {
			defer os.Remove(filepath.Join(dir, written))
		}
		renamed = filepath.Base(written) != filepath.Base(file)
		file, in.Path = written, file
	} else if file == "" {
		return nil, errors.New("give path or text")
	}
	args, tmp, err := t.argv(in, file)
	if err != nil {
		return nil, err
	}
	if tmp != "" {
		defer os.RemoveAll(tmp)
	}
	stdout, stderr, code, err := a.runKiln(ctx, dir, args)
	if err != nil {
		return nil, err
	}
	if renamed {
		// The inline text sat under another name; report it under the name the call gave.
		stdout = bytes.ReplaceAll(stdout, jsonString(file), jsonString(in.Path))
	}
	res := &mcp.CallToolResult{IsError: code != ExitOK}
	if len(stdout) > 0 {
		// The same document without its indentation, which would cost the agent about a third more tokens.
		var compact bytes.Buffer
		if json.Compact(&compact, stdout) == nil {
			stdout = compact.Bytes()
		}
		res.Content = append(res.Content, &mcp.TextContent{Text: string(stdout)})
	}
	// A JSON report already holds the failure, which stderr repeats in other words; stderr is kept only when there is no report or the report points at it.
	if len(stdout) == 0 || code != ExitOK && bytes.Contains(stdout, []byte(errSeeStderr)) {
		res.Content = append(res.Content, &mcp.TextContent{Text: string(stderr)})
	}
	if t.image != "" && code == ExitOK && (in.Image || t.name == "build" && in.Preview != "") {
		img, err := reportPNG(dir, stdout, t.image)
		if err != nil {
			return nil, err
		}
		res.Content = append(res.Content, &mcp.ImageContent{Data: img, MIMEType: "image/png"})
	}
	return res, nil
}

// writeInlineText writes text to a new file next to where path, relative to dir, points, and returns the new file's path relative to dir. It takes path's own name when no file has it, so kiln's default output names follow path, and otherwise a hidden temporary name. When dir is a new temporary directory (fresh), it makes path's missing parent and returns it as made, for the caller to remove; it never makes directories in the caller's tree.
func writeInlineText(dir, path, text string, fresh bool) (written, made string, err error) {
	target := path
	if !filepath.IsAbs(target) {
		target = filepath.Join(dir, path)
	}
	parent := filepath.Dir(target)
	if fresh && !filepath.IsAbs(path) && parent != filepath.Clean(dir) {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return "", "", err
		}
		made = parent
	}
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		f, err = os.CreateTemp(parent, ".kiln-mcp-*-"+filepath.Base(target))
	}
	if err != nil {
		return "", made, err
	}
	_, werr := f.WriteString(text)
	if err := errors.Join(werr, f.Close()); err != nil {
		os.Remove(f.Name())
		return "", made, err
	}
	if filepath.IsAbs(path) {
		return f.Name(), made, nil
	}
	return filepath.Join(filepath.Dir(path), filepath.Base(f.Name())), made, nil
}

// jsonString returns s as it appears inside a JSON string, without the quotes.
func jsonString(s string) []byte {
	b, _ := json.Marshal(s)
	return b[1 : len(b)-1]
}

// reportPNG reads the PNG that field of a kiln -json report names, relative to dir.
func reportPNG(dir string, report []byte, field string) ([]byte, error) {
	var doc map[string]any
	if err := json.Unmarshal(report, &doc); err != nil {
		return nil, err
	}
	p, _ := doc[field].(string)
	if !strings.EqualFold(filepath.Ext(p), ".png") {
		return nil, fmt.Errorf("image needs a PNG output, got %q", p)
	}
	if !filepath.IsAbs(p) && dir != "" {
		p = filepath.Join(dir, p)
	}
	return os.ReadFile(p)
}

// runKiln runs this kiln executable with args in dir (the server's working directory when empty) and returns what it wrote and its exit code. The process is killed when ctx is cancelled.
func (a *app) runKiln(ctx context.Context, dir string, args []string) (stdout, stderr []byte, code int, err error) {
	executable := a.executable
	if executable == nil {
		executable = os.Executable
	}
	self, err := executable()
	if err != nil {
		return nil, nil, 0, err
	}
	var out, errOut bytes.Buffer
	cmd := exec.CommandContext(ctx, self, args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, &out, &errOut
	// The call never prompts, and kiln assets refuses its key commands.
	cmd.Env = append(os.Environ(), mcpEnv+"=1")
	err = cmd.Run()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && ctx.Err() == nil {
		return out.Bytes(), errOut.Bytes(), exit.ExitCode(), nil
	}
	if err != nil {
		return nil, nil, 0, err
	}
	return out.Bytes(), errOut.Bytes(), ExitOK, nil
}

// mcpError is a tool result reporting err to the agent.
func mcpError(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
}

// mcpInstructions points agents at the format resources, which cost no context until read.
const mcpInstructions = "Before writing a *.<format>.yaml file, where format is cad, sculpt, assembly, reference, scene, material, animation or cutscene, read the resource kiln://spec/<format>, its compact language reference; kiln://schema/<format> is its JSON Schema."

// addMCPFormatResources serves kiln spec and kiln schema of every authoring format as resources rather than tools, so they add nothing to the tool list an agent pays for on every turn; schemas come without indentation.
func addMCPFormatResources(s *mcp.Server) {
	for _, name := range formatNames {
		s.AddResource(&mcp.Resource{URI: "kiln://spec/" + name, Name: "spec-" + name, MIMEType: "text/plain", Description: name + " language reference"},
			func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				text, err := formatSpec(name)
				if err != nil {
					return nil, err
				}
				return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: "kiln://spec/" + name, MIMEType: "text/plain", Text: text}}}, nil
			})
		s.AddResource(&mcp.Resource{URI: "kiln://schema/" + name, Name: "schema-" + name, MIMEType: "application/schema+json", Description: name + " JSON Schema"},
			func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				data, err := formatSchema(name)
				if err != nil {
					return nil, err
				}
				var compact bytes.Buffer
				if err := json.Compact(&compact, data); err != nil {
					return nil, err
				}
				return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: "kiln://schema/" + name, MIMEType: "application/schema+json", Text: compact.String()}}}, nil
			})
	}
}
