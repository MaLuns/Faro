// Package app owns the desktop lifecycle and the local database.
package app

import (
	"encoding/json"
	"log"
	"path/filepath"

	"github.com/egoist/mygo"

	"github.com/MaLuns/faro/internal/database"
	"github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/filedialog"
	"github.com/MaLuns/faro/internal/workspace"
	"github.com/MaLuns/faro/locales"
)

func Run(manifest []byte) error {
	if handled, err := filedialog.RunHelper(); handled {
		return err
	}
	if !mygo.App.IsPackaged() {
		// A plain go run has no bundle metadata. Use the same version as MyGo.
		var cfg struct{ Version string }
		if err := json.Unmarshal(manifest, &cfg); err != nil {
			return err
		}
		mygo.App.SetName(workspace.AppName + " Dev")
		mygo.App.SetVersion(cfg.Version)
	}
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}

	var startupErr error
	mygo.App.WhenReady(func() {
		if startupErr = openWindow(); startupErr != nil {
			mygo.Dialog.Error(locales.AppOpenError(), startupErr.Error())
			mygo.App.Quit()
		}
	})
	if err := mygo.App.Run(); err != nil {
		return err
	}
	return startupErr
}

func openWindow() error {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return err
	}
	if err := design.LoadAppearance(dir); err != nil {
		mygo.Dialog.Error(locales.AppThemeError(), err.Error()+"\n"+locales.AppThemeHint())
	}
	db, err := database.Open(filepath.Join(dir, "library.db"))
	if err != nil {
		return err
	}
	mygo.App.OnQuit(func() {
		if err := db.Close(); err != nil {
			log.Printf("%s: %v", locales.AppCloseDatabaseError(), err)
		}
	})
	ws, err := workspace.New(db)
	if err != nil {
		return err
	}

	ws.Start()
	return nil
}
