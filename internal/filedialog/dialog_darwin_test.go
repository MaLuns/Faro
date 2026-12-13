package filedialog

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"

	"github.com/MaLuns/faro/locales"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == helperArg {
		// Check the actual bundle resolved by macOS without displaying a panel.
		mygo.App.IsPackaged() // load Foundation
		var p panel
		if err := json.NewDecoder(os.Stdin).Decode(&p); err != nil {
			panic(err)
		}
		fmt.Print(bundleLanguage(), "/", os.Getenv("MYGO_LOCALE"), "/", p.SaveAs)
		return
	}
	os.Setenv("MYGO_LOCALE", "en") // keep language changes local to this test process
	os.Exit(apptest.Run(m))
}

func TestHelperLanguage(t *testing.T) {
	exe, err := executablePath(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	p := panel{SaveAs: "/tmp/第 1 卷.json"}
	for _, lang := range []string{"zh-Hans", "en"} {
		got, err := p.runHelper(t.Context(), exe, lang)
		if err != nil || got != lang+"/"+lang+"/"+p.SaveAs {
			t.Fatalf("helper for %s returned %q, %v", lang, got, err)
		}
	}
}

func TestMissingExecutable(t *testing.T) {
	if path, err := executablePath(-1); path != "" || err == nil || err.Error() != locales.AppRestartForFiles() {
		t.Fatalf("unresolvable process returned %q, %v", path, err)
	}
}

func TestNativeDialogLanguage(t *testing.T) {
	parent := mygo.NewWindow(mygo.WindowOptions{Title: "Editor"})
	defer parent.Destroy()
	for _, lang := range []string{"zh-Hans", "en", "zh-Hans"} {
		apptest.Reset()
		mygo.RunOnMain(func() { mygo.App.SetLocale(lang) })
		msg := locales.In(lang)
		filter := mygo.FileFilter{Name: locales.Images(), Extensions: []string{"png", "webp"}}
		cover := panel{Title: locales.BooksChooseCover(), Filter: filter}
		apptest.AnswerOpen([]string{"/tmp/封面 1.png"})
		if path, err := cover.native(parent); err != nil || path != "/tmp/封面 1.png" {
			t.Fatalf("open returned %q, %v", path, err)
		}
		backup := panel{Title: locales.BooksBackup(), SaveAs: "书名.json"}
		apptest.AnswerSave("")
		if path, err := backup.native(parent); err != nil || path != "" {
			t.Fatalf("canceled save returned %q, %v", path, err)
		}
		dialogs := apptest.Dialogs()
		if len(dialogs) != 2 || dialogs[0].Open == nil || dialogs[1].Save == nil {
			t.Fatalf("unexpected dialogs: %v", dialogs)
		}
		open, save := dialogs[0].Open, dialogs[1].Save
		if open.Parent != parent || save.Parent != parent {
			t.Fatal("file dialogs must be attached to the editor window")
		}
		if open.Message != msg.BooksChooseCover() || open.ButtonLabel != msg.Open() ||
			len(open.Filters) != 1 || open.Filters[0].Name != msg.Images() || !slices.Equal(open.Filters[0].Extensions, filter.Extensions) {
			t.Errorf("open in %s: %+v", lang, open)
		}
		if save.Message != msg.BooksBackup() || save.ButtonLabel != msg.Save() || save.DefaultPath != backup.SaveAs {
			t.Errorf("save in %s: %+v", lang, save)
		}
	}
}
