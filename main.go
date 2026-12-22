package main

import (
	"context"
	"embed"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"log"
)

// The Makefile, the Debian package and the release workflow read the
// version from here; ui/index.html shows the same one (TestVersion).
const version = "0.22.1"

//go:embed all:ui
var assets embed.FS

//go:embed packaging/blushell.png
var icon []byte

func main() {
	app := &Desktop{}
	err := wails.Run(&options.App{
		Title: "BluShell", Width: 1220, Height: 820, MinWidth: 920, MinHeight: 680,
		AssetServer: &assetserver.Options{Assets: assets},
		OnStartup: func(ctx context.Context) {
			app.ctx = ctx
			app.prompts.attach(func(name string, data any) { runtime.EventsEmit(ctx, name, data) })
			runtime.OnFileDrop(ctx, app.fileDrop)
		},
		// Drops reach Go as OS paths; the page never navigates to a dropped file.
		DragAndDrop: &options.DragAndDrop{EnableFileDrop: true, DisableWebViewDrop: true},
		OnShutdown:  func(context.Context) { app.Disconnect() },
		Bind:        []interface{}{app},
		// The program name matches StartupWMClass in blushell.desktop.
		Linux: &linux.Options{ProgramName: "blushell", Icon: icon},
	})
	if err != nil {
		log.Fatal(err)
	}
}
