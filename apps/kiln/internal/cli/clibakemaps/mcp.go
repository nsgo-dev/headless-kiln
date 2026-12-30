package clibakemaps

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/skills"
)

type NopWriteCloser struct{ io.Writer }

func (NopWriteCloser) Close() error { return nil }

// mcpInput is the arguments of every kiln MCP tool; each tool's schema lists the subset it takes.
type McpInput struct {
	Path    string   `json:"path"`
	Text    string   `json:"text"`
	Dir     string   `json:"dir"`
	Out     string   `json:"out"`
	Preview string   `json:"preview"`
	Image   bool     `json:"image"`
	Args    []string `json:"args"`
}

// mcpTool is one tool: its schema properties beyond the shared ones, and how it turns the input file's kind into a kiln command line.
type McpTool struct {
	Name, Desc string `json:"-" yaml:"-" xml:"-"`
	Props      map[string]any
	// argv returns the kiln arguments for the input file, which is already relative to the working directory, and a temporary directory to remove afterwards, if any.
	Argv func(in *McpInput, file string) (args []string, tmp string, err error) `json:"-" yaml:"-" xml:"-"`
	// fileOnly tools take a path but no inline text, which would cost every turn its schema for files that are already written by then.
	FileOnly bool `json:"-" yaml:"-" xml:"-"`
	// image is the report field naming the PNG returned as an image content when the call sets image; build returns its preview whenever one is asked for.
	Image string `json:"-" yaml:"-" xml:"-"`
}

// mcpMeshExts lists the mesh formats space-separated, which is shorter than the CLI's prose list.
var mcpMeshExts = strings.NewReplacer(", ", " ", " or ", " ").Replace(MeshFormatExts)

// Shared schema properties. Every token of a tool schema costs the calling agent context, so the descriptions say only what the name does not.
var (
	McpPath    = map[string]any{"type": "string", "description": "File, relative to dir"}
	McpText    = map[string]any{"type": "string", "description": "Inline YAML for path, left untouched; its paths resolve from path's directory"}
	McpDir     = map[string]any{"type": "string", "description": "Working directory (default: the server's; a temp dir for text)"}
	McpDirFile = map[string]any{"type": "string", "description": "Working directory"}
	McpArgs    = map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Extra kiln flags"}
	mcpImage   = map[string]any{"type": "boolean", "description": "Also return the PNG"}
)

// mcpOut is the schema of a tool's out property.
func mcpOut(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

// mcpCommandArgv returns an argv function running the kiln command name on the input file with -json, and -o when the call sets out.
func mcpCommandArgv(name string) func(in *McpInput, file string) ([]string, string, error) {
	return func(in *McpInput, file string) ([]string, string, error) {
		args := []string{name, file, "-json"}
		if in.Out != "" {
			args = append(args, "-o", in.Out)
		}
		return append(args, in.Args...), "", nil
	}
}

// mcpTools are the tools kiln mcp serves, in the order it lists them.
var McpTools = []McpTool{
	{
		Name: "check",
		Desc: "Check a scene (args -anim, -budget) or a model: *.cad|sculpt|assembly.yaml, .glb, .obj, .stl (args -print fdm|sla|sls, -min-wall, -min-clearance). JSON: ok, diagnostics with line and fix.",
		Argv: func(in *McpInput, file string) ([]string, string, error) {
			return append([]string{"check", file, "-json"}, in.Args...), "", nil
		},
	},
	{
		Name: "inspect",
		Desc: "Scene or model JSON: counts, bounds, camera, lights, islands. args: -measure, -contacts, -section, -thickness, -print, -topology, -features; scenes also -nodes, -skins, -anim, -pick.",
		Argv: func(in *McpInput, file string) ([]string, string, error) {
			return append([]string{"inspect", file, "-json"}, in.Args...), "", nil
		},
	},
	{
		Name:  "build",
		Desc:  "Build a *.cad|sculpt|assembly.yaml into a mesh.",
		Props: map[string]any{"out": mcpOut(mcpMeshExts + " (default: under out/)"), "preview": mcpOut("PNG preview, also returned")},
		Image: "preview",
		Argv: func(in *McpInput, file string) ([]string, string, error) {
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
		Name:  "render",
		Desc:  "Render a scene or model file still (args -size, -anim, -t, -frame, -camera, -view).",
		Props: map[string]any{"out": mcpOut("PNG (default: under out/)"), "image": mcpImage},
		Image: "file",
		Argv:  mcpCommandArgv("render"),
	},
	{
		Name:     "views",
		Desc:     "Render a scene or model file's front, right, back, left, top and iso views as one sheet (args -o, -views, -target, -anim, -t).",
		FileOnly: true,
		Props:    map[string]any{"image": mcpImage},
		Image:    "file",
		Argv:     mcpCommandArgv("views"),
	},
	{
		Name:     "compare",
		Desc:     "Compare a model's silhouettes with references (args a *.reference.yaml or -ref-front etc., -o overlay PNG, -target). JSON per view: iou, over/under regions by part.",
		FileOnly: true,
		Props:    map[string]any{"image": mcpImage},
		Image:    "file",
		Argv:     mcpCommandArgv("compare"),
	},
}

// mcpKind returns the kiln command that builds file: cad, sculpt or assemble, or check for anything else.
func mcpKind(file string) string {
	switch {
	case clicore.IsCADFile(file):
		return "cad"
	case IsSculptFile(file):
		return "sculpt"
	case clicore.IsAssemblyFile(file):
		return "assemble"
	}
	return "check"
}

// writeInlineText writes text to a new file next to where path, relative to dir, points, and returns its path. It takes path's own name when no file has it, so kiln's default output names follow path, and returns path as given, so kiln reports it in the caller's spelling; otherwise it takes a hidden temporary name and returns that file's path, relative to dir unless path is absolute. When dir is a new temporary directory (fresh), it makes path's missing parent and returns it as made, for the caller to remove; it never makes directories in the caller's tree.
func WriteInlineText(dir, path, text string, fresh bool) (written, made string, err error) {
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
	if f.Name() == target {
		return path, made, nil
	}
	if filepath.IsAbs(path) {
		return f.Name(), made, nil
	}
	return filepath.Join(filepath.Dir(path), filepath.Base(f.Name())), made, nil
}

// JsonString returns s as it appears inside a JSON string of a kiln report, without the quotes.
func JsonString(s string) []byte {
	var b bytes.Buffer
	_ = clicore.WriteJSON(&b, s) // a string always encodes
	return bytes.Trim(b.Bytes(), "\n")[1 : b.Len()-2]
}

// ReportAbsPaths returns the kiln -json report with every relative path in it that names a file under dir made absolute, for a dir the caller of the tool does not know; input, the inline text's own path, stays as the call spelled it.
func ReportAbsPaths(dir string, report []byte, input string) []byte {
	var doc any
	if json.Unmarshal(report, &doc) != nil {
		return report
	}
	seen := map[string]bool{"": true, input: true}
	var visit func(v any)
	visit = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for _, e := range v {
				visit(e)
			}
		case []any:
			for _, e := range v {
				visit(e)
			}
		case string:
			if seen[v] || filepath.IsAbs(v) {
				return
			}
			seen[v] = true
			abs := filepath.Join(dir, v)
			if st, err := os.Stat(abs); err == nil && st.Mode().IsRegular() {
				quote := func(s string) []byte { return append(append([]byte{'"'}, JsonString(s)...), '"') }
				report = bytes.ReplaceAll(report, quote(v), quote(abs))
			}
		}
	}
	visit(doc)
	return report
}

// reportPNG reads the PNG that field of a kiln -json report names, relative to dir.
func ReportPNG(dir string, report []byte, field string) ([]byte, error) {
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

// mcpError is a tool result reporting err to the agent.
func McpError(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
}

// mcpInstructions points agents at the skill and the format resources, which cost no context until read.
const McpInstructions = "Before authoring a model, read the prompt " + McpSkillPrompt + " or the resource " + McpSkillURI + "SKILL.md, the Kiln workflow, then the recipe it names for the task, " + McpSkillURI + "recipes/<recipe>.md, and one of the example files that recipe lists. Before writing a *.<format>.yaml file, where format is one the kiln://spec/ resources list, such as cad, sculpt, assembly, texture, character, scene, material or animation, read the resource kiln://spec/<format>, its compact language reference; kiln://schema/<format> is its JSON Schema."

// addMCPFormatResources serves kiln spec and kiln schema of every authoring format as resources rather than tools, so they add nothing to the tool list an agent pays for on every turn; schemas come without indentation.
func AddMCPFormatResources(s *mcp.Server) {
	for _, name := range FormatNames {
		s.AddResource(&mcp.Resource{URI: "kiln://spec/" + name, Name: "spec-" + name, MIMEType: "text/plain", Description: name + " language reference"},
			func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				text, err := FormatSpec(name)
				if err != nil {
					return nil, err
				}
				return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: "kiln://spec/" + name, MIMEType: "text/plain", Text: text}}}, nil
			})
		s.AddResource(&mcp.Resource{URI: "kiln://schema/" + name, Name: "schema-" + name, MIMEType: "application/schema+json", Description: name + " JSON Schema"},
			func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				data, err := FormatSchema(name)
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

// McpSkillPrompt is the name of the prompt that hands an agent the skill kiln skill prints.
const McpSkillPrompt = "kiln-workflow"

// McpSkillURI is the URI prefix of the skill's files, each served at its path in the skill directory, SKILL.md at its root.
const McpSkillURI = "kiln://skill/"

// AddMCPSkill serves the agent skill kiln skill prints as the prompt kiln-workflow and every file of the skill directory as a resource under kiln://skill/, so an agent that reaches Kiln only through MCP learns its workflow as well as its formats.
func AddMCPSkill(s *mcp.Server) {
	skill := skills.Kiln()
	const desc = "The Kiln workflow and the recipe to read for each kind of task: characters, creatures, hard surfaces, scenes, concept art, rigs and clips, repair, textures and pictures"
	s.AddPrompt(&mcp.Prompt{Name: McpSkillPrompt, Description: desc},
		func(context.Context, *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
			data, err := fs.ReadFile(skill, "SKILL.md")
			if err != nil {
				return nil, err
			}
			return &mcp.GetPromptResult{Description: desc, Messages: []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: string(data)}}}}, nil
		})
	err := fs.WalkDir(skill, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		uri, mime := McpSkillURI+name, "text/plain"
		if filepath.Ext(name) == ".md" {
			mime = "text/markdown"
		}
		s.AddResource(&mcp.Resource{URI: uri, Name: "skill-" + name, MIMEType: mime, Description: "Kiln agent skill: " + name},
			func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				data, err := fs.ReadFile(skill, name)
				if err != nil {
					return nil, err
				}
				return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: mime, Text: string(data)}}}, nil
			})
		return nil
	})
	if err != nil {
		panic(err) // the embedded skill directory is fixed at build time
	}
}
