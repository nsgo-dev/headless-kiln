package main

import (
	"bytes"
	"errors"
	"flag"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/preview/internal/viewport"
)

func TestParseArgs(t *testing.T) {
	t.Run("positional only", func(t *testing.T) {
		var buf bytes.Buffer
		opts, err := parseArgs([]string{"model.glb"}, &buf)
		if err != nil {
			t.Fatalf("parseArgs error = %v", err)
		}
		if opts.assetPath != "model.glb" || opts.animPath != "" {
			t.Fatalf("got %+v, want assetPath=model.glb animPath=''", opts)
		}
	})

	t.Run("flag before path", func(t *testing.T) {
		var buf bytes.Buffer
		opts, err := parseArgs([]string{"-anim", "clip.cutscene.yaml", "scene.scene.yaml"}, &buf)
		if err != nil {
			t.Fatalf("parseArgs error = %v", err)
		}
		if opts.assetPath != "scene.scene.yaml" || opts.animPath != "clip.cutscene.yaml" {
			t.Fatalf("got %+v", opts)
		}
	})

	t.Run("flag after path", func(t *testing.T) {
		var buf bytes.Buffer
		opts, err := parseArgs([]string{"scene.scene.yaml", "-anim", "clip.cutscene.yaml"}, &buf)
		if err != nil {
			t.Fatalf("parseArgs error = %v", err)
		}
		if opts.assetPath != "scene.scene.yaml" || opts.animPath != "clip.cutscene.yaml" {
			t.Fatalf("got %+v", opts)
		}
	})

	t.Run("new window and separator", func(t *testing.T) {
		var buf bytes.Buffer
		opts, err := parseArgs([]string{"-anim", "clip.cutscene.yaml", "-new-window", "--", "scene.scene.yaml"}, &buf)
		if err != nil {
			t.Fatalf("parseArgs error = %v", err)
		}
		if !opts.newWindow || opts.assetPath != "scene.scene.yaml" || opts.animPath != "clip.cutscene.yaml" {
			t.Fatalf("got %+v", opts)
		}
	})

	t.Run("missing path", func(t *testing.T) {
		var buf bytes.Buffer
		if _, err := parseArgs(nil, &buf); err == nil {
			t.Fatal("expected error for missing path")
		}
	})

	t.Run("device defaults to auto", func(t *testing.T) {
		var buf bytes.Buffer
		opts, err := parseArgs([]string{"model.glb"}, &buf)
		if err != nil || opts.device != viewport.DeviceAuto {
			t.Fatalf("got device %q, err %v; want auto", opts.device, err)
		}
	})

	t.Run("device after path", func(t *testing.T) {
		var buf bytes.Buffer
		opts, err := parseArgs([]string{"model.glb", "-device", "cpu"}, &buf)
		if err != nil || opts.device != viewport.DeviceCPU || opts.assetPath != "model.glb" {
			t.Fatalf("got %+v, err %v; want device cpu for model.glb", opts, err)
		}
	})

	t.Run("unknown device", func(t *testing.T) {
		var buf bytes.Buffer
		if _, err := parseArgs([]string{"-device", "vulkan", "model.glb"}, &buf); err == nil {
			t.Fatal("parseArgs accepted -device vulkan")
		}
	})

	t.Run("help flag", func(t *testing.T) {
		var buf bytes.Buffer
		_, err := parseArgs([]string{"-h"}, &buf)
		if !errors.Is(err, flag.ErrHelp) {
			t.Fatalf("got err=%v, want flag.ErrHelp", err)
		}
	})
}
