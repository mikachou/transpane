// Command transpane is the GUI: a transparent, always-on-top window that
// captures the text under it.
package main

import (
	"embed"
	"io/fs"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/mikachou/transpane/internal/config"
	"github.com/mikachou/transpane/internal/i18n"
)

//go:embed all:frontend
var frontend embed.FS

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Printf("config: %v (using the defaults)", err)
	}
	bundle, err := i18n.Default()
	if err != nil {
		log.Fatal(err)
	}
	assets, err := fs.Sub(frontend, "frontend")
	if err != nil {
		log.Fatal(err)
	}

	svc := &App{i18n: bundle, cfg: cfg}
	app := application.New(application.Options{
		Name:     config.AppName,
		Services: []application.Service{application.NewService(svc)},
		Assets:   application.AssetOptions{Handler: application.BundledAssetFileServer(assets)},
	})
	svc.app = app

	opts := application.WebviewWindowOptions{
		Title:            bundle.T(bundle.Resolve(cfg.Display.Language), "app.title", nil),
		Width:            cfg.Window.Width,
		Height:           cfg.Window.Height,
		MinWidth:         480,
		MinHeight:        90,
		Frameless:        true,
		AlwaysOnTop:      cfg.Window.AlwaysOnTop,
		BackgroundType:   application.BackgroundTypeTransparent,
		BackgroundColour: application.NewRGBA(0, 0, 0, 0),
		URL:              "/",
		Linux:            application.LinuxWindow{WindowIsTranslucent: true},
	}
	if cfg.Window.X >= 0 && cfg.Window.Y >= 0 {
		opts.InitialPosition = application.WindowXY
		opts.X, opts.Y = cfg.Window.X, cfg.Window.Y
	} else {
		opts.InitialPosition = application.WindowCentered
	}
	svc.window = app.Window.NewWithOptions(opts)

	// The global shortcut is bound once the app runs: Wails then reports at
	// once whether the OS accepted it (another app may own the key).
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		svc.registerHotkey()
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
