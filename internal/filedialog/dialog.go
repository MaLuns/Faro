// Package filedialog presents Faro's single-file pickers in the current UI language.
package filedialog

import (
	"github.com/egoist/mygo"

	"github.com/MaLuns/faro/locales"
)

type panel struct {
	Title  string
	Filter mygo.FileFilter
	SaveAs string
}

// Open calls done with the chosen file or an error. Cancel leaves the caller alone.
func Open(title, kind string, extensions []string, done func(string, error)) {
	p := panel{
		Title:  title,
		Filter: mygo.FileFilter{Name: kind, Extensions: extensions},
	}
	p.show(done)
}

// Save proposes a filename and, like Open, does nothing on cancel.
func Save(title, defaultPath, extension string, done func(string, error)) {
	p := panel{
		Title: title, SaveAs: defaultPath,
		Filter: mygo.FileFilter{Name: title, Extensions: []string{extension}},
	}
	p.show(done)
}

func (p panel) show(done func(string, error)) {
	p.present(func(path string, err error) {
		if path != "" || err != nil {
			done(path, err)
		}
	})
}

func (p panel) native(parent *mygo.Window) (string, error) {
	// macOS shows Message above the file list even when the title bar is hidden.
	if p.SaveAs != "" {
		return mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: parent, Title: p.Title, Message: p.Title, ButtonLabel: locales.Save(),
			DefaultPath: p.SaveAs, Filters: []mygo.FileFilter{p.Filter},
		})
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: parent, Title: p.Title, Message: p.Title, ButtonLabel: locales.Open(),
		Filters: []mygo.FileFilter{p.Filter},
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}
