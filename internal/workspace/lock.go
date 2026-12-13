package workspace

import (
	"context"
	"errors"
	"runtime"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/crypto/bcrypt"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/locales"
)

// The app lock hides the whole workspace, including popups, on this device.
// The local database and exported files remain ordinary unencrypted files.
func (w *Workspace) loadLock() error {
	ctx := context.Background()
	if _, err := w.db.Execute(ctx, "CREATE TABLE IF NOT EXISTS app_lock (id INTEGER PRIMARY KEY CHECK(id=1), hash TEXT NOT NULL, enabled INTEGER NOT NULL CHECK(enabled IN (0,1))) STRICT"); err != nil {
		return err
	}
	rows, err := w.db.Query(ctx, "SELECT hash,enabled FROM app_lock")
	if err != nil {
		return err
	}
	if len(rows.Values) > 0 {
		w.hash = []byte(rows.Values[0][0].(string))
		w.passwordRunes = 0
		if _, err := bcrypt.Cost(w.hash); err != nil {
			return err
		}
	}
	enabled := len(rows.Values) > 0 && rows.Values[0][1].(int64) == 1
	w.lockEnabled = ui.NewSignal(enabled)
	w.locked = ui.NewSignal(enabled)
	return nil
}

func (w *Workspace) verify(password string) error {
	if !validPassword(password) || bcrypt.CompareHashAndPassword(w.hash, []byte(password)) != nil {
		return errors.New(locales.LockInvalidPassword())
	}
	return nil
}

func (w *Workspace) setPassword(old, password string) error {
	if w.hash != nil {
		if err := w.verify(old); err != nil {
			return err
		}
	}
	ctx := context.Background()
	if !validPassword(password) {
		return errors.New(locales.LockPasswordLength(minPasswordLength, maxPasswordLength))
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	enabled := w.hash == nil || w.lockEnabled.Peek()
	if _, err := w.db.Execute(ctx, "INSERT OR REPLACE INTO app_lock VALUES (1, ?, ?)", string(hash), enabled); err != nil {
		return err
	}
	w.hash = hash
	w.passwordRunes = utf8.RuneCountInString(password)
	w.applyLockEnabled(enabled)
	return nil
}

func (w *Workspace) setLockEnabled(enabled bool, password string) error {
	if !enabled {
		if err := w.verify(password); err != nil {
			return err
		}
	}
	if _, err := w.db.Execute(context.Background(), "UPDATE app_lock SET enabled=?", enabled); err != nil {
		return err
	}
	w.applyLockEnabled(enabled)
	return nil
}

func (w *Workspace) applyLockEnabled(enabled bool) {
	if w.lockEnabled.Peek() == enabled {
		return
	}
	w.lockEnabled.Set(enabled)
	w.syncGlobals(false)
	if w.main != nil {
		w.menus()
		w.trayMenu()
	}
}

func (w *Workspace) Locked() bool { return w.locked.Peek() }

func (w *Workspace) lock() {
	if w.Locked() {
		w.showMain()
		return
	}
	if !w.lockEnabled.Peek() {
		return
	}
	// A failed flush must neither reveal text nor discard the editing session.
	_ = w.Flush()
	w.showSettings.Set(false)
	if w.mainContext != nil {
		w.mainContext.CloseToast("")
	}
	if r := w.room.Peek(); r != nil {
		w.lockedWriter = r.window()
	}
	w.locked.Set(true)
	if w.main != nil {
		w.showLockWindow()
	}
}

func (w *Workspace) showLockWindow() {
	// A writer can be the only visible window when the shelf is in the tray.
	hide := func(win *mygo.Window) {
		if win != w.lockedWriter && win.IsVisible() {
			w.visibleBeforeLock = append(w.visibleBeforeLock, win)
			win.Hide()
		}
	}
	hide(w.main)
	for _, e := range w.editors {
		e.window.SetTitle(AppName)
		hide(e.window)
	}
	w.trayMenu()
	if w.lockedWriter != nil {
		w.lockedWriter.Focus()
		return
	}
	w.lockWindow = mygo.NewWindow(mygo.WindowOptions{Title: AppName, Frameless: true, Transparent: true, DisableShadow: true, SkipTaskbar: true, Width: 640, Height: 360, Content: ui.View(w.unlockView)})
	w.lockWindow.SetResizable(false)
	w.lockWindow.OnClose(func(e *mygo.CloseEvent) {
		if !w.quitting && w.Locked() {
			e.PreventDefault()
			w.mainContext.Post(mygo.App.Quit)
		}
	})
}

func (w *Workspace) restoreWindows() {
	w.locked.Set(false)
	if w.main == nil {
		return
	}
	w.trayMenu()
	for _, e := range w.editors {
		e.window.SetTitle(e.book.title.Peek() + " - " + AppName)
	}
	restored := false
	for _, win := range w.visibleBeforeLock {
		if !win.IsDestroyed() {
			win.Show()
			restored = true
		}
	}
	w.visibleBeforeLock = nil
	if w.lockedWriter != nil {
		w.lockedWriter.Focus()
		w.lockedWriter = nil
		return
	}
	if !restored {
		w.showMain() // Locked on startup, or the last visible writer closed.
	}
	w.lockWindow.Destroy()
	w.lockWindow = nil
}

type lockAction int

const (
	noLockAction lockAction = iota
	setupLock
	changeLockPassword
	disableLock
)

func (w *Workspace) lockSetting() {
	action := ui.NewSignal(noLockAction)
	w.settingsRow(locales.SettingsAppLock(), locales.SettingsAppLockHint(), func() {
		ui.Row().Style(s.NoShrink(true), s.Gap(8)).Children(func() {
			ui.Show(func() bool { w.lockEnabled.Get(); return w.hash != nil }, func() {
				ui.Button(locales.SettingsChangePassword()).Style(d.Ghost).OnClick(func() { action.Set(changeLockPassword) })
			})
			ui.Show(w.lockEnabled.Get, func() { ui.Button(locales.SettingsLock()).Style(d.Ghost).OnClick(w.lock) })
			enable := ui.NewSignal(w.lockEnabled.Peek())
			ui.Watch(w.lockEnabled.Get, func(v, _ bool) { enable.Set(v) })
			d.Switch(enable, locales.SettingsEnableLock()).OnChange(func() {
				enable.Set(w.lockEnabled.Peek())
				switch {
				case w.lockEnabled.Peek():
					action.Set(disableLock)
				case w.hash == nil:
					action.Set(setupLock)
				default:
					notify(w.setLockEnabled(true, ""))
				}
			})
		})
	})
	w.lockDialog(action)
}

func (w *Workspace) lockDialog(action *ui.Signal[lockAction]) {
	ui.DialogFor(action, func(mode lockAction, panel ui.Element) {
		d.Modal(panel)
		panel.Style(s.Width(384), s.Padding(0), s.Gap(0), s.Radius(16), s.Background(d.Surface), s.Overflow(s.Clip))
		old, pass, warning := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
		close := func() { action.Set(noLockAction) }
		save := func() {
			var err error
			if mode == disableLock {
				err = w.setLockEnabled(false, pass.Peek())
			} else {
				err = w.setPassword(old.Peek(), pass.Peek())
			}
			if err != nil {
				warning.Set(err.Error())
				return
			}
			close()
		}
		title, label, submit := locales.SettingsEnableLock(), locales.SettingsSetPassword(), locales.SettingsEnable()
		switch mode {
		case changeLockPassword:
			title, label, submit = locales.SettingsChangeLock(), locales.SettingsNewPassword(), locales.SettingsChangePassword()
		case disableLock:
			title, label, submit = locales.SettingsDisableLock(), locales.SettingsCurrentPassword(), locales.SettingsConfirmDisable()
		}
		clear := func() { warning.Set("") }
		ui.Row().Style(s.Padding(0, 16), s.Height(48)).Children(func() {
			ui.Text(title).Style(d.Heading, s.FontSize(15))
			ui.Spacer()
			d.IconButton("x", locales.SettingsClosePassword(), close)
		})
		ui.Divider().Style(d.Line)
		ui.Column().Style(s.Padding(16), s.Gap(8)).Children(func() {
			if mode == changeLockPassword {
				ui.Text(locales.SettingsCurrentPassword()).Style(s.FontSize(15), w.settingsWeight(s.Medium))
				ui.TextInput(old).Password(true).MaxLength(maxPasswordLength).OnChange(clear).Label(locales.SettingsCurrentPassword()).Style(s.Height(37), s.Margin(0, 0, 8, 0)).Focus()
			}
			ui.Text(label).Style(s.FontSize(15), w.settingsWeight(s.Medium))
			input := ui.TextInput(pass).Password(true).MaxLength(maxPasswordLength).Placeholder(locales.LockPasswordHint(minPasswordLength, maxPasswordLength)).OnChange(clear).OnSubmit(save).Label(label)
			input.Style(s.Height(37))
			if mode != changeLockPassword {
				input.Focus()
			}
			ui.Show(func() bool { return warning.Get() != "" }, func() { ui.Text(warning).Style(s.TextColor(d.Danger)) })
		})
		ui.Divider().Style(d.Line)
		ui.Row().Style(s.Justify(s.End), s.Padding(12, 16), s.Gap(10)).Children(func() {
			ui.Button(locales.Cancel()).Style(d.Button).OnClick(close)
			ui.Button(submit).Style(d.PrimaryButton).Disabled(func() bool { return !validPassword(pass.Get()) || mode == changeLockPassword && old.Get() == "" }).OnClick(save)
		})
	})
}

var lockBackground = ui.GradientFill(ui.RadialGradient{
	Center: ui.Point{X: .7, Y: .3},
	Stops:  []ui.GradientStop{{Color: s.Hex("#ffffff")}, {At: 1, Color: s.Hex("#fcfcfc")}},
})

func (w *Workspace) unlockView() {
	c := ui.Current()
	if w.main != nil && w.lockedWriter == nil {
		c.SetMenuPresentation(ui.PopoverMenus)
		d.Notifications()
	}
	start := time.Now()
	now := ui.NewSignal(start)
	var tick func()
	nextMinute := func(t time.Time) time.Duration { return t.Truncate(time.Minute).Add(time.Minute).Sub(t) }
	var stop func()
	tick = func() {
		t := time.Now()
		now.Set(t)
		stop = c.After(nextMinute(t), tick)
	}
	stop = c.After(nextMinute(start), tick)
	ui.OnCleanup(func() { stop() })
	entering := ui.NewSignal(false)
	pass := ui.NewSignal("")
	submitted := ui.NewSignal(false)
	clear := func() {
		submitted.Set(false)
		c.CloseToast("lock-error")
	}
	submit := func() {
		if pass.Peek() != "" {
			submitted.Set(true)
		}
	}
	var input ui.Element
	type attempt struct {
		text   string
		submit bool
	}
	ui.Watch(func() attempt { return attempt{pass.Get(), submitted.Get()} }, func(a, _ attempt) {
		if a.text == "" {
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		ui.OnCleanup(cancel)
		hash, knownSize := w.hash, w.passwordRunes
		check := func() {
			go func() {
				size := matchPassword(ctx, hash, a.text, knownSize)
				c.Post(func() {
					if ctx.Err() != nil || !input.Valid() {
						return
					}
					if size > 0 {
						w.passwordRunes = size
						w.restoreWindows()
						return
					}
					if a.submit || passwordLength(a.text) == maxPasswordLength {
						pass.Set("")
						submitted.Set(false)
						input.Focus()
						c.AddToast(ui.Toast{ID: "lock-error", Title: locales.LockInvalidPassword(), Type: "error", Timeout: 5 * time.Second})
					}
				})
			}()
		}
		if a.submit {
			check()
		} else {
			// Leave time to type trailing padding before restoring the editor.
			ui.OnCleanup(c.After(600*time.Millisecond, check))
		}
	})
	ui.Shortcut(0, ui.KeyEnter, func() {
		if !entering.Peek() {
			entering.Set(true)
		} else {
			submit()
		}
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		entering.Set(false)
		pass.Set("")
		clear()
	})
	serif := "Noto Serif SC"
	if runtime.GOOS == "darwin" {
		serif = "Songti SC"
	}
	hover := ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 300 * time.Millisecond, Ease: cssEase}})
	ui.Column().DragWindow().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), lockBackground, s.TextColor(s.Hex("#666666")), s.Gap(20), s.Overflow(s.Clip)).Children(func() {
		orchid()
		ui.Button("").Label(locales.AppQuitLabel()).Style(d.Ghost, hover, s.Width(24), s.Height(24), s.Padding(0), s.TextColor(s.Hex("#999999")), s.Hover(s.TextColor(s.Hex("#666666")), s.Background(s.Transparent)), s.Position(s.Absolute), s.Top(12), s.Right(16)).OnClick(mygo.App.Quit).Children(func() { ui.Icon(d.Icon("x")).Style(s.FontSize(24)) })
		ui.Column().Style(s.Align(s.Center), s.Gap(8), s.Font(serif)).Children(func() {
			ui.Text(AppName).Style(s.FontSize(25.71), s.FixedLineHeight(38.57), s.FontWeight(400), s.LetterSpacing(.64), s.TextColor(s.Hex("#808080")))
			ui.Text(locales.LockContinue()).Style(s.FontSize(10.71), s.LetterSpacing(4.29), s.FixedLineHeight(16), s.TextColor(s.Hex("#bdbdbd")))
		})
		ui.Row().Style(s.Gap(6)).Children(func() {
			for i := range 5 {
				if i == 2 {
					ui.Text(":").Style(s.FontSize(32.14), s.FontWeight(200), s.Width(10), s.TextAlign(s.Center))
					continue
				}
				ui.Box().Style(s.Width(48), s.Height(48), s.Radius(4), s.Background(s.Hex("#e8e8e875")), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(func() string { return now.Get().Format("15:04")[i : i+1] }).Style(s.FontSize(38.57), s.FixedLineHeight(39), s.FontWeight(600))
				})
			}
		})
		ui.Text(func() string {
			return locales.LockDate(now.Get())
		}).Style(s.Font(serif), s.LetterSpacing(5.89), s.FontSize(11.79), s.FixedLineHeight(12), s.TextColor(s.Hex("#adadad")))
		ui.Box().Style(s.Height(60), s.Width(240), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.DynamicOn(entering.Get, func(enter bool) {
				view := ui.Column().Style(s.Width(s.Fill), s.Height(60), s.Align(s.Center), s.Justify(s.Center))
				if !ui.Untrack(c.Preferences).ReduceMotion {
					hide := s.Of(s.Y(10), s.Scale(.98), s.Opacity(0))
					view.Style(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 600 * time.Millisecond, Ease: d.Standard.Ease}, Pose: true, Opacity: true}), s.Enter(hide), s.Exit(hide))
				}
				view.Children(func() {
					if !enter {
						ui.Button("").Label(locales.LockUnlock()).OnClick(func() { entering.Set(true) }).Style(hover, s.Width(56), s.Height(56), s.Radius(28), s.BorderWidth(1), s.BorderColor(s.Hex("#0000000d")), s.Background(s.Transparent), s.TextColor(s.Hex("#adadad")), s.Hover(s.BorderColor(s.Hex("#00000033")), s.Background(s.Hex("#00000005")), s.TextColor(s.Hex("#666666")))).Children(func() { ui.Icon(d.Icon("lock-open")).Style(s.FontSize(18)) })
						return
					}
					input = lockPassword(pass, serif, clear, submit)
				})
			})
		})
	})
}

// Accept typing immediately. The line starts spreading from the center
// at the same point at which Qwrite focuses its password field.
func lockPassword(pass *ui.Signal[string], serif string, clear, submit func()) ui.Element {
	var input ui.Element
	ui.Column().Style(s.Width(240), s.Gap(0)).Children(func() {
		field := ui.TextInputBase(pass).Password(true).MaxLength(maxPasswordLength).Placeholder("······").OnChange(clear).OnSubmit(submit).Label(locales.LockPassword())
		input = field
		// Keep the original spacing for short entries and fit all 20 bullets.
		spacing := func() float32 {
			n := max(1, utf8.RuneCountInString(pass.Get()))
			return min(12.86, 230/float32(n)-10)
		}
		field.Style(s.Height(50), s.Font(serif), s.TextAlign(s.Center), s.FontSize(25.71), s.LetterSpacing(spacing), s.TextColor(s.Hex("#1a1a1a")), s.PlaceholderColor(s.Hex("#999999"))).FocusRing(false).Focus()
		line := ui.NewAnimated(0, ui.Animation{Duration: 600 * time.Millisecond, Delay: 320 * time.Millisecond, Ease: ui.CubicBezier(.23, 1, .32, 1)})
		ui.Watch(field.Focused, func(on, prev bool) {
			if on {
				line.Set(1)
			} else if prev {
				line.Jump(0)
			}
		})
		ui.Box().Style(s.Height(1), s.Background(s.Hex("#0000001a"))).Children(func() {
			ui.Box().Style(s.Height(1), s.ScaleX(line.Get), s.Background(s.Hex("#1a1a1a")))
		})
	})
	return input
}
