package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/gpu"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/previewipc"
	"github.com/nsgo-dev/headless-kiln/apps/preview/internal/loader"
	"github.com/nsgo-dev/headless-kiln/apps/preview/internal/session"
	"github.com/nsgo-dev/headless-kiln/apps/preview/internal/viewport"
	"github.com/nsgo-dev/headless-kiln/apps/preview/internal/watcher"
)

type cliOptions struct {
	assetPath string
	animPath  string
	newWindow bool
	device    string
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

	if err := absPaths(&opts); err != nil {
		fmt.Fprintf(os.Stderr, "kiln-preview: %v\n", err)
		os.Exit(1)
	}
	if opts.device == viewport.DeviceGPU {
		if err := requireHardwareGPU(); err != nil {
			fmt.Fprintf(os.Stderr, "kiln-preview: -device gpu: %v\n", err)
			os.Exit(1)
		}
	}

	// Claim the endpoint before loading, so a second launch while this one loads hands its asset here instead of opening another window.
	srv := claimEndpoint(opts)

	asset, err := loader.Load(opts.assetPath, opts.animPath)
	if asset != nil {
		for _, d := range asset.Diagnostics {
			if d.Severity == kiln.SeverityError || d.Severity == kiln.SeverityWarning {
				fmt.Fprintf(os.Stderr, "%s\n", d.String())
			}
		}
	}
	if err != nil {
		if srv != nil {
			srv.Close()
		}
		fmt.Fprintf(os.Stderr, "kiln-preview: %v\n", err)
		os.Exit(1)
	}

	state := viewport.NewState(asset)
	state.Device = opts.device
	sess := session.New(watcher.ReloaderOptions{})
	sess.Attach(state, opts.assetPath, opts.animPath)
	defer sess.Close()
	if srv != nil {
		go func() {
			if err := srv.Serve(sess.Handle); err != nil {
				fmt.Fprintf(os.Stderr, "kiln-preview: preview endpoint stopped: %v\n", err)
			}
		}()
		defer srv.Close()
	}

	nsgo.Run(
		func(cx *core.Scope) core.Node {
			sess.SetFront(func() {
				cx.Post(func() {
					if !cx.Disposed() {
						desktop.OrderFront(cx)
					}
				})
			})
			return viewport.View(cx, state)
		},
		nsgo.WindowSize(1080, 720),
		nsgo.LaunchFiles(nil),
		// The preview endpoint decides which process shows an asset. A build with an app ID would otherwise also get NSGo's own single-instance handoff on Windows and Linux, which carries no -anim and would swallow -new-window, so every process gets a key of its own.
		nsgo.InstanceKey(strconv.Itoa(os.Getpid())),
	)
}

// absPaths makes the asset and cutscene paths absolute, as the endpoint carries them to a process with another working directory.
func absPaths(opts *cliOptions) error {
	var err error
	if opts.assetPath, err = filepath.Abs(opts.assetPath); err != nil {
		return err
	}
	if opts.animPath != "" {
		if opts.animPath, err = filepath.Abs(opts.animPath); err != nil {
			return err
		}
	}
	return nil
}

// claimEndpoint makes this process the single kiln-preview instance and returns its server. When another instance owns the endpoint, the asset goes to its window and this process exits; with -new-window, or when the endpoint cannot be used, it opens a window of its own and returns nil.
func claimEndpoint(opts cliOptions) *previewipc.Server {
	dir, err := previewipc.DefaultDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "kiln-preview: no preview endpoint, so kiln preview opens a new window each time: %v\n", err)
		return nil
	}
	req := previewipc.Request{Action: previewipc.ActionOpen, Path: opts.assetPath, Anim: opts.animPath}
	srv, resp, err := session.Claim(dir, req, opts.newWindow, session.ForwardWait)
	switch {
	case resp != nil:
		fmt.Fprintf(os.Stderr, "kiln-preview: opened %s in the running kiln-preview (pid %d)\n", opts.assetPath, resp.PID)
		os.Exit(0)
	case err != nil:
		fmt.Fprintf(os.Stderr, "kiln-preview: opening a separate window: %v\n", err)
	}
	return srv
}

func parseArgs(args []string, errOut io.Writer) (cliOptions, error) {
	var opts cliOptions
	fs := flag.NewFlagSet("kiln-preview", flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.Usage = func() {
		fmt.Fprintln(errOut, "usage: kiln-preview [-anim <cutscene.yaml>] [-device auto|gpu|cpu] [-new-window] <path>")
		fs.PrintDefaults()
	}
	fs.StringVar(&opts.animPath, "anim", "", "optional cutscene YAML path")
	fs.BoolVar(&opts.newWindow, "new-window", false, "open a window of its own even when kiln-preview is already running")
	fs.StringVar(&opts.device, "device", viewport.DeviceAuto, "render `device`: auto (the hardware GPU, else the software renderer), gpu (fail without a hardware GPU) or cpu (the software renderer)")

	reordered := reorderArgs(args)
	if err := fs.Parse(reordered); err != nil {
		return cliOptions{}, err
	}
	switch opts.device {
	case viewport.DeviceAuto, viewport.DeviceGPU, viewport.DeviceCPU:
	default:
		fs.Usage()
		return cliOptions{}, fmt.Errorf("-device must be auto, gpu or cpu, got %q", opts.device)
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

// requireHardwareGPU reports why this machine has no hardware GPU, or nil when it has one.
func requireHardwareGPU() error {
	r, err := gpu.NewHardwareRenderer(1, 1, gpu.FormatUndefined)
	if err != nil {
		return err
	}
	r.Close()
	return nil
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
			if (arg == "-anim" || arg == "--anim" || arg == "-device" || arg == "--device") && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, arg)
	}
	return append(flags, positional...)
}
