package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/kiln-app/apps/kiln/pkg/kiln"
	"github.com/nsgo-dev/kiln-app/apps/preview/internal/loader"
	"github.com/nsgo-dev/kiln-app/apps/preview/internal/viewport"
	"github.com/nsgo-dev/kiln-app/apps/preview/internal/watcher"
)

type cliOptions struct {
	assetPath string
	animPath  string
}

func main() {
	opts, err := parseArgs(os.Args[1:], os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "kiln-preview: %v\n", err)
		os.Exit(2)
	}

	asset, err := loader.Load(opts.assetPath, opts.animPath)
	if asset != nil {
		for _, d := range asset.Diagnostics {
			if d.Severity == kiln.SeverityError || d.Severity == kiln.SeverityWarning {
				fmt.Fprintf(os.Stderr, "%s\n", d.String())
			}
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "kiln-preview: %v\n", err)
		os.Exit(1)
	}

	state := viewport.NewState(asset)
	reloader := watcher.NewReloader(opts.assetPath, opts.animPath, watcher.ReloaderOptions{}, func(res watcher.ReloadResult) {
		if res.Err != nil {
			state.SetReloadError(res.Err, res.Diagnostics)
			return
		}
		state.ApplyReload(res.Asset)
	})
	defer reloader.Close()

	nsgo.Run(
		func(cx *core.Scope) core.Node {
			return viewport.View(cx, state)
		},
		nsgo.WindowSize(1080, 720),
		nsgo.LaunchFiles(nil),
	)
}

func parseArgs(args []string, errOut io.Writer) (cliOptions, error) {
	var opts cliOptions
	fs := flag.NewFlagSet("kiln-preview", flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.Usage = func() {
		fmt.Fprintln(errOut, "usage: kiln-preview [-anim <cutscene.yaml>] <path>")
		fs.PrintDefaults()
	}
	fs.StringVar(&opts.animPath, "anim", "", "optional cutscene YAML path")

	reordered := reorderArgs(args)
	if err := fs.Parse(reordered); err != nil {
		return cliOptions{}, err
	}
	if fs.NArg() == 0 {
		fs.Usage()
		return cliOptions{}, errors.New("missing asset path")
	}
	if fs.NArg() > 1 {
		fs.Usage()
		return cliOptions{}, fmt.Errorf("expected one asset path, got %d", fs.NArg())
	}
	opts.assetPath = fs.Arg(0)
	return opts, nil
}

// reorderArgs moves flag tokens before positional arguments so both
// `kiln-preview -anim c.yaml a.glb` and `kiln-preview a.glb -anim c.yaml` work.
func reorderArgs(args []string) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && len(arg) > 1 {
			flags = append(flags, arg)
			if (arg == "-anim" || arg == "--anim") && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, arg)
	}
	return append(flags, positional...)
}
