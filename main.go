package main

import (
	"embed"
	"log"

	"Codex/internal/envload"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/src
var assets embed.FS

func main() {
	// Pitfall 1: GUI process inherits incomplete env — load before anything else.
	if err := envload.LoadUserShellEnv(); err != nil {
		log.Println("envload:", err)
	}

	app := NewApp()

	err := wails.Run(&options.App{
		Title:            "Codex",
		Frameless:        true,
		Fullscreen:       false,
		Width:            1280,
		Height:           730,
		MinWidth:         960,
		MinHeight:        640,
		WindowStartState: options.Normal,
		BackgroundColour: &options.RGBA{R: 242, G: 242, B: 242, A: 255},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup:  app.startup,
		OnShutdown: app.shutdown,
		Bind: []interface{}{
			app,
		},
		// Only effective when built with -debug or -devtools.
		// Production builds without those flags ignore this block.
		Debug: options.Debug{
			OpenInspectorOnStartup: true,
		},
		Windows: &windows.Options{
			WebviewIsTransparent:              false,
			WindowIsTranslucent:               false,
			DisableWindowIcon:                 false,
			DisableFramelessWindowDecorations: false,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
