// Command tk-desktop is the Windows app for tk. It shows the frontend in a Wails
// window and talks to `tk serve` over HTTP. It never opens the database.
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	cfg := loadConfig()
	b := newBridge(cfg)
	err := wails.Run(&options.App{
		Title:     "tk",
		Width:     1440,
		Height:    900,
		MinWidth:  900,
		MinHeight: 600,
		// Transparent so the Mica backdrop shows through the sidebar.
		BackgroundColour: &options.RGBA{R: 0, G: 0, B: 0, A: 0},
		AssetServer: &assetserver.Options{
			Assets:  assets,
			Handler: b, // /api/* goes to tk serve with the token attached
		},
		OnStartup:     b.startup,
		OnShutdown:    b.shutdown,
		OnBeforeClose: b.beforeClose,
		Windows: &windows.Options{
			WebviewIsTransparent: true,
			WindowIsTranslucent:  true,
			BackdropType:         windows.Mica,
			Theme:                windows.SystemDefault,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
