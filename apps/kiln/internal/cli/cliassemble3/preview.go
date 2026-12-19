package cliassemble3

import (
	"errors"
	"flag"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/previewipc"
)

// previewCommand hands an asset to the kiln-preview desktop window: kiln itself opens no window, so it asks a running kiln-preview over the per-user endpoint of previewipc, or launches one.
var PreviewCommand = &cliassemble2.Command{
	Name:    "preview",
	Args:    "<path>",
	Summary: "Show a model or scene in the kiln-preview desktop window, reusing the running window or launching kiln-preview",
	Define:  definePreview,
	NoStep:  "kiln preview shows a window rather than writing files",
}

func definePreview(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		anim      string
		newWindow bool
		asJSON    bool
		device    string
	)
	fs.StringVar(&anim, "anim", "", "timeline cutscene `file` (*.cutscene.yaml) that animates the asset in the window")
	fs.BoolVar(&newWindow, "new-window", false, "launch another kiln-preview window instead of reusing the running one")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	clicore.AddDeviceFlag(fs, &device)
	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("preview takes one model or scene file, got %d arguments", len(args))
		}
		device, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}
		deviceSet := false
		fs.Visit(func(f *flag.Flag) { deviceSet = deviceSet || f.Name == "device" })
		path, err := clicore.PreviewInput(args[0])
		if err != nil {
			return err
		}
		if anim != "" {
			if anim, err = clicore.PreviewInput(anim); err != nil {
				return err
			}
		}
		doc := clicore.PreviewResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "preview"}, Path: path, Anim: anim}
		dir, err := a.PreviewEndpointDir()
		if err != nil {
			return err
		}
		if !newWindow {
			resp, err := previewipc.Send(dir, previewipc.Request{Action: previewipc.ActionOpen, Path: path, Anim: anim}, clicore.PreviewSendTimeout)
			if err == nil {
				doc.Mode, doc.PID = clicore.PreviewReused, resp.PID
				if !asJSON {
					fmt.Fprintf(a.Stdout, "opened %s in the running kiln-preview (pid %d)\n", path, resp.PID)
				}
				if deviceSet {
					fmt.Fprintf(a.Stderr, "kiln preview: the running kiln-preview keeps the device it was launched with; pass -new-window to open a window with -device %s\n", device)
				}
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if !errors.Is(err, previewipc.ErrNoInstance) {
				fmt.Fprintf(a.Stderr, "kiln preview: %v; launching a new window\n", err)
			}
		}
		bin, err := a.FindPreviewBinary()
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		doc.Binary = bin
		pid, logPath, err := clicore.LaunchPreview(bin, dir, path, anim, device, newWindow)
		doc.Log, doc.Device = logPath, device
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		doc.Mode, doc.PID = clicore.PreviewLaunched, pid
		if !asJSON {
			fmt.Fprintf(a.Stdout, "launched %s (pid %d) for %s\n", bin, pid, path)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
