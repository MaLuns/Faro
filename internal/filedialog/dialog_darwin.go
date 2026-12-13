package filedialog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/locales"
)

const helperArg = "--faro-file-dialog"

var procPIDPath func(pid int32, buf *byte, size uint32) int32

func init() {
	purego.RegisterLibFunc(&procPIDPath, purego.RTLD_DEFAULT, "proc_pidpath")
}

// Rebuilding a running .app can unlink its executable. os.Executable
// still names the new file, but AppKit cannot identify the old process
// and its open/save service stalls on each retry.
func executablePath(pid int) (string, error) {
	var buf [4096]byte // PROC_PIDPATHINFO_MAXSIZE
	n := procPIDPath(int32(pid), &buf[0], uint32(len(buf)))
	if n <= 0 {
		return "", errors.New(locales.AppRestartForFiles())
	}
	return string(buf[:n]), nil
}

// RunHelper handles a single panel before the normal single-instance check.
// It never opens the library or changes the user's language preferences.
func RunHelper() (bool, error) {
	if len(os.Args) < 2 || os.Args[1] != helperArg {
		return false, nil
	}
	var p panel
	if err := json.NewDecoder(os.Stdin).Decode(&p); err != nil {
		return true, err
	}
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	var path string
	var panelErr error
	mygo.App.WhenReady(func() {
		path, panelErr = p.native(nil)
		mygo.App.Quit()
	})
	if err := mygo.App.Run(); err != nil {
		return true, err
	}
	if panelErr != nil {
		return true, panelErr
	}
	_, err := os.Stdout.WriteString(path)
	return true, err
}

// AppKit resolves its strings once per process. The app's saved preference
// can already have changed, so compare against the running bundle itself.
func bundleLanguage() string {
	bundle := objc.ID(objc.GetClass("NSBundle")).Send(objc.RegisterName("mainBundle"))
	langs := bundle.Send(objc.RegisterName("preferredLocalizations"))
	first := langs.Send(objc.RegisterName("firstObject"))
	return objc.Send[string](first, objc.RegisterName("UTF8String"))
}

func (p panel) present(done func(string, error)) {
	exe, err := executablePath(os.Getpid())
	if err != nil {
		done("", err)
		return
	}

	lang := i18n.Locale()
	native := lang == bundleLanguage()
	view := ui.Current()
	owner := mygo.FocusedWindow()
	ctx, cancel := context.WithCancel(context.Background())
	unsubscribe := []func(){mygo.App.OnQuit(cancel)}
	if owner != nil {
		unsubscribe = append(unsubscribe, owner.OnClosed(cancel), owner.OnHide(cancel))
	}
	go func() {
		defer cancel()
		var path string
		var err error
		if native {
			// Let the click finish while MyGo waits for the window's sheet.
			path, err = p.native(owner)
		} else {
			// After a live language change a fresh AppKit instance localizes
			// Cancel, search and the Finder sidebar.
			path, err = p.runHelper(ctx, exe, lang)
		}
		for _, off := range unsubscribe {
			off()
		}
		if ctx.Err() != nil {
			return
		}
		view.Post(func() {
			if owner == nil || !owner.IsDestroyed() {
				done(path, err)
			}
		})
	}()
}

func (p panel) runHelper(ctx context.Context, exe, lang string) (string, error) {
	if !mygo.App.IsPackaged() {
		// A plain go run has no bundle resources. Give just this invocation
		// a localization directory, without writing into the Go build cache.
		dir, err := os.MkdirTemp("", "faro-dialog-*")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(dir)
		if err := os.Mkdir(filepath.Join(dir, lang+".lproj"), 0700); err != nil {
			return "", err
		}
		link := filepath.Join(dir, "Faro")
		if err := os.Link(exe, link); err != nil {
			return "", err
		}
		exe = link
	}
	data, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, exe, helperArg, "-AppleLanguages", "("+lang+")")
	cmd.Env = append(os.Environ(), "MYGO_LOCALE="+lang)
	cmd.Stdin = bytes.NewReader(data)
	out, err := cmd.Output()
	return string(out), err
}
