package cliassemble2

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
)

// callMCPTool runs one tool call as a kiln process of its own, in the call's working directory, so no state, working directory or failure is shared between calls. Problems with the call itself come back as tool errors for the agent to fix.
func (a *App) CallMCPTool(ctx context.Context, t clibakemaps.McpTool, raw json.RawMessage) (*mcp.CallToolResult, error) {
	var in clibakemaps.McpInput
	if len(raw) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&in); err != nil {
			return clibakemaps.McpError(fmt.Errorf("%s: %v", t.Name, err)), nil
		}
	}
	res, err := a.runMCPTool(ctx, t, &in)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return clibakemaps.McpError(fmt.Errorf("%s: %v", t.Name, err)), nil
	}
	return res, nil
}

func (a *App) runMCPTool(ctx context.Context, t clibakemaps.McpTool, in *clibakemaps.McpInput) (*mcp.CallToolResult, error) {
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
	file, renamed, fresh := in.Path, false, false
	if t.FileOnly && in.Text != "" {
		return nil, errors.New("takes a path, not text")
	} else if in.Text != "" {
		if file == "" {
			if t.Name == "build" {
				return nil, errors.New("path must name the inline text's format, such as part.cad.yaml")
			}
			file = "inline.scene.yaml"
		}
		fresh = dir == ""
		if fresh {
			tmp, err := os.MkdirTemp("", "kiln-mcp-")
			if err != nil {
				return nil, err
			}
			// Outputs default to out/ under dir, so the directory stays when they are there.
			defer os.Remove(tmp)
			dir = tmp
		}
		written, made, err := clibakemaps.WriteInlineText(dir, file, in.Text, fresh)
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
	args, tmp, err := t.Argv(in, file)
	if err != nil {
		return nil, err
	}
	if tmp != "" {
		defer os.RemoveAll(tmp)
	}
	stdout, stderr, code, err := a.RunKiln(ctx, dir, args)
	if err != nil {
		return nil, err
	}
	if renamed {
		// The inline text sat under another name; report it under the name the call gave.
		stdout = bytes.ReplaceAll(stdout, clibakemaps.JsonString(file), clibakemaps.JsonString(in.Path))
	}
	if fresh {
		// The caller never named this directory, so a path relative to it would lead nowhere.
		stdout = clibakemaps.ReportAbsPaths(dir, stdout, in.Path)
	}
	res := &mcp.CallToolResult{IsError: code != clicore.ExitOK}
	if len(stdout) > 0 {
		// The same document without its indentation, which would cost the agent about a third more tokens.
		var compact bytes.Buffer
		if json.Compact(&compact, stdout) == nil {
			stdout = compact.Bytes()
		}
		res.Content = append(res.Content, &mcp.TextContent{Text: string(stdout)})
	}
	// A JSON report already holds the failure, which stderr repeats in other words; stderr is kept only when there is no report or the report points at it.
	if len(stdout) == 0 || code != clicore.ExitOK && bytes.Contains(stdout, []byte(clicore.ErrSeeStderr)) {
		res.Content = append(res.Content, &mcp.TextContent{Text: string(stderr)})
	}
	if t.Image != "" && code == clicore.ExitOK && (in.Image || t.Name == "build" && in.Preview != "") {
		img, err := clibakemaps.ReportPNG(dir, stdout, t.Image)
		if err != nil {
			return nil, err
		}
		res.Content = append(res.Content, &mcp.ImageContent{Data: img, MIMEType: "image/png"})
	}
	return res, nil
}

// runKiln runs this executable as kiln with args in dir (the server's working directory when empty) and returns what it wrote and its exit code. The process is killed when ctx is cancelled.
func (a *App) RunKiln(ctx context.Context, dir string, args []string) (stdout, stderr []byte, code int, err error) {
	executable := a.Executable
	if executable == nil {
		executable = os.Executable
	}
	self, err := executable()
	if err != nil {
		return nil, nil, 0, err
	}
	var out, errOut bytes.Buffer
	cmd := exec.CommandContext(ctx, self, args...)
	// Started as kiln, a program that embeds the CLI through pkg/kilncli runs the call as kiln, not as itself.
	cmd.Args[0] = "kiln"
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, &out, &errOut
	// The call never prompts.
	cmd.Env = append(os.Environ(), climesh.McpEnv+"=1")
	err = cmd.Run()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && ctx.Err() == nil {
		return out.Bytes(), errOut.Bytes(), exit.ExitCode(), nil
	}
	if err != nil {
		return nil, nil, 0, err
	}
	return out.Bytes(), errOut.Bytes(), clicore.ExitOK, nil
}
