package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend
var frontend embed.FS

func main() {
	app := NewApp()
	err := wails.Run(&options.App{
		Title:            "Local Cinema",
		Width:            1440,
		Height:           920,
		MinWidth:         900,
		MinHeight:        650,
		BackgroundColour: options.NewRGBA(10, 12, 16, 1),
		AssetServer:      &assetserver.Options{Assets: frontend},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		Bind:             []interface{}{app},
	})
	if err != nil {
		log.Fatal(err)
	}
}
