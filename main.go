package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"atools/internal/appview"
	"atools/internal/clipboard"
	"atools/internal/config"
	"atools/internal/history"
)

const appName = "ATools"

type atoolsApp struct {
	dataDir  string
	cfg      config.Config
	store    *history.Store
	coord    *clipboard.Coordinator
	panel    *appview.Panel
	win      *mygo.Window
	tray     *mygo.Tray
	shortcut string
	stopClip func()
}

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	app := &atoolsApp{}
	mygo.App.SetName(appName)
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func([]string, string) { app.show() })
	mygo.App.WhenReady(app.ready)

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (a *atoolsApp) ready() {
	dataDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Fatalf("resolve user data directory: %v", err)
	}
	a.dataDir = dataDir

	cfg, err := config.Load(dataDir)
	if err != nil {
		log.Printf("load config (%s), using defaults: %v", config.Path(dataDir), err)
	}
	a.cfg = cfg

	store, err := history.Open(dataDir, cfg.MaxItems)
	if err != nil {
		log.Fatalf("open history store: %v", err)
	}
	a.store = store

	a.panel = appview.NewPanel(appview.Options{
		Shortcut:  cfg.Shortcut,
		OnSelect:  a.selectItem,
		OnHide:    a.hide,
		OnQuit:    mygo.App.Quit,
		LoadImage: store.ReadImage,
	})
	a.panel.SetItems(store.Items())

	a.coord = clipboard.NewCoordinator(clipboard.MyGoSystem{}, store, func(items []history.Item) {
		if a.win != nil {
			a.win.Update(func() { a.panel.SetItems(items) })
		}
	})

	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title:         appName,
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		Vibrancy:      mygo.VibrancyGlass,
		CornerRadius:  16,
		Width:         appview.PanelWidth,
		Height:        appview.PanelHeight,
		DisableResize: true,
		Content:       ui.View(a.panel.View),
	})

	a.win.OnClose(func(e *mygo.CloseEvent) {
		if e.Quitting {
			return
		}
		e.PreventDefault()
		a.win.Hide()
	})
	a.win.OnBlur(a.win.Hide)

	a.stopClip = mygo.Clipboard.OnChanged(func() {
		if _, err := a.coord.HandleChange(); err != nil {
			log.Printf("clipboard change: %v", err)
		}
	})

	if err := mygo.GlobalShortcut.Register(cfg.Shortcut, a.toggle); err != nil {
		log.Printf("register global shortcut %q failed: %v", cfg.Shortcut, err)
	} else {
		a.shortcut = cfg.Shortcut
	}

	a.setupTray()

	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if a.stopClip != nil {
			a.stopClip()
		}
		mygo.GlobalShortcut.UnregisterAll()
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
}

func (a *atoolsApp) selectItem(item history.Item) error {
	if err := a.coord.WriteBack(item); err != nil {
		log.Printf("write back clipboard item %s: %v", item.ID, err)
		return err
	}
	return nil
}

func (a *atoolsApp) show() {
	if a.win == nil {
		return
	}
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	w, h := a.win.Size()
	x := d.WorkArea.X + (d.WorkArea.Width-w)/2
	y := d.WorkArea.Y + (d.WorkArea.Height-h)/2
	a.win.SetPosition(x, y)
	a.panel.PrepareShow()
	a.win.Show()
	a.win.Focus()
}

func (a *atoolsApp) hide() {
	if a.win != nil {
		a.win.Hide()
	}
}

func (a *atoolsApp) toggle() {
	if a.win == nil {
		return
	}
	if a.win.IsVisible() {
		a.hide()
	} else {
		a.show()
	}
}

func (a *atoolsApp) setupTray() {
	tooltip := appName
	if a.shortcut != "" {
		tooltip = fmt.Sprintf("%s (%s)", appName, appview.FormatShortcut(a.shortcut))
	}

	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "atools-tray",
		Icon:           trayIconPNG(),
		IconIsTemplate: true,
		ToolTip:        tooltip,
	})
	if err != nil {
		log.Printf("create tray icon failed: %v", err)
		return
	}
	a.tray = tray

	openLabel := "打开剪贴板历史"
	if a.shortcut == "" {
		openLabel = fmt.Sprintf("打开剪贴板历史（快捷键 %s 注册失败）", appview.FormatShortcut(a.cfg.Shortcut))
	}

	menu := mygo.NewMenu([]*mygo.MenuItem{
		{
			Label:       openLabel,
			Accelerator: a.shortcut,
			Click:       func(*mygo.MenuItem, *mygo.Window) { a.show() },
		},
		mygo.Separator(),
		{
			Label: "清空历史记录",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if err := a.store.Clear(); err != nil {
					log.Printf("clear history: %v", err)
					return
				}
				a.panel.SetItems(nil)
			},
		},
		{
			Label: "打开数据目录",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if err := mygo.Shell.OpenPath(a.dataDir); err != nil {
					log.Printf("open data directory: %v", err)
				}
			},
		},
		mygo.Separator(),
		{
			Label:   "登录时启动",
			Type:    mygo.MenuItemCheckbox,
			ID:      "open-at-login",
			Checked: mygo.App.OpenAtLogin(),
			Click: func(it *mygo.MenuItem, _ *mygo.Window) {
				if err := mygo.App.SetOpenAtLogin(it.Checked); err != nil {
					log.Printf("set open at login: %v", err)
				}
			},
		},
		mygo.Separator(),
		{Label: "退出 ATools", Role: mygo.RoleQuit},
	})
	tray.SetMenu(menu)
}

// trayIconPNG draws a crisp 32x32 clipboard glyph (black template for macOS).
func trayIconPNG() []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ink := color.NRGBA{R: 79, G: 124, B: 255, A: 255}
	if runtime.GOOS == "darwin" {
		ink = color.NRGBA{A: 255}
	}
	fill := func(x0, y0, x1, y1 int) {
		draw.Draw(img, image.Rect(x0, y0, x1, y1), image.NewUniform(ink), image.Point{}, draw.Src)
	}

	// Clipboard outer border
	fill(7, 7, 25, 9)   // top edge
	fill(7, 26, 25, 28) // bottom edge
	fill(7, 7, 9, 28)   // left edge
	fill(23, 7, 25, 28) // right edge

	// Top clip tab
	fill(12, 4, 20, 9)

	// Two content lines inside
	fill(11, 14, 21, 16)
	fill(11, 19, 18, 21)

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
