package main

import (
	"context"
	"embed"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"log"
)

//go:embed all:ui
var assets embed.FS

func main() {
	app := &Desktop{}
	err := wails.Run(&options.App{
		Title: "BluPanel Desktop", Width: 1220, Height: 820, MinWidth: 920, MinHeight: 680,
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
	})
	if err != nil {
		log.Fatal(err)
	}
}
