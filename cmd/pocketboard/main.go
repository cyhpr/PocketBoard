package main

import (
	"log"
	"os"

	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4-adwaita/pkg/adw"

	"github.com/cyhpr/PocketBoard/internal/store"
	"github.com/cyhpr/PocketBoard/internal/ui"
)

const applicationID = "io.github.cyhpr.PocketBoard"

func main() {
	notes, err := store.Open()
	if err != nil {
		log.Fatalf("open PocketBoard database: %v", err)
	}
	defer notes.Close()

	app := adw.NewApplication(applicationID, gio.ApplicationDefaultFlags)
	var mainWindow *ui.Window

	app.ConnectActivate(func() {
		if mainWindow == nil {
			mainWindow = ui.NewWindow(&app.Application, notes)
		}
		mainWindow.Present()
	})

	if code := app.Run(os.Args); code > 0 {
		os.Exit(code)
	}
}
