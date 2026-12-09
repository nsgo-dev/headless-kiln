package main

// The root nsgo package links NSGo's headless hardware GPU backend (Metal, Direct3D 11 or OpenGL), which gpu.NewHardwareRenderer needs for -device gpu and auto; kiln opens no window and never calls nsgo.Run. NSGo has no smaller public package that links only that backend.
import _ "github.com/nsgo-dev/nsgo"
