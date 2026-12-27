package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/permissionflow"
	"github.com/egoist/mygo/ui"

	"atools/internal/appview"
	"atools/internal/clipboard"
	"atools/internal/config"
	"atools/internal/feature"
	clipboardfeature "atools/internal/feature/clipboard"
	imgcompressfeature "atools/internal/feature/imgcompress"
	randomfeature "atools/internal/feature/random"
	timestampfeature "atools/internal/feature/timestamp"
	translatefeature "atools/internal/feature/translate"
	urlencodefeature "atools/internal/feature/urlencode"
	"atools/internal/history"
	"atools/internal/hotkey"
	"atools/internal/recent"
	"atools/internal/theme"
	"atools/internal/version"
)

const appName = "ATools"

type doubleCtrlListener interface {
	Start() error
	Active() bool
	Stop()
}

type atoolsApp struct {
	dataDir     string
	cfg         config.Config
	store       *history.Store
	recentStore *recent.Store
	coord       *clipboard.Coordinator
	registry    *feature.Registry
	panel       *appview.Panel
	win         *mygo.Window
	tray        *mygo.Tray
	listener    doubleCtrlListener
	newListener func(time.Duration, func()) doubleCtrlListener
	stopClip    func()

	permMu       sync.Mutex
	permNeeded   bool
	permWatching bool
	positioned   bool
	dialogOpen   atomic.Bool
	cancelCtx    context.Context
	cancelFn     context.CancelFunc
}

func newAToolsApp() *atoolsApp {
	ctx, cancel := context.WithCancel(context.Background())
	return &atoolsApp{
		cancelCtx: ctx,
		cancelFn:  cancel,
		newListener: func(interval time.Duration, onToggle func()) doubleCtrlListener {
			return hotkey.NewListener(interval, onToggle)
		},
	}
}

func main() {
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Printf("%s %s\n", appName, version.Current)
		return
	}

	mygo.App.SetName(appName)
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	app := newAToolsApp()
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func([]string, string) { app.show() })
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			app.show()
		}
	})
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

	recentStore, err := recent.Open(dataDir)
	if err != nil {
		log.Printf("open recent store: %v", err)
	}
	a.recentStore = recentStore

	a.registry = feature.NewRegistry()
	a.registry.SetMarketVersion(version.Current)
	a.registry.Register(clipboardfeature.New(store, a.selectClipboardItem))
	a.registry.Register(timestampfeature.New(a.copyToolText))
	a.registry.Register(urlencodefeature.New(a.copyToolText))
	a.registry.Register(randomfeature.New(a.copyToolText))
	a.registry.Register(imgcompressfeature.NewWithOptions(imgcompressfeature.Options{
		CopyImage:     a.copyCompressedImage,
		PickFiles:     a.pickImageFiles,
		SaveFile:      a.saveCompressedImage,
		PickDirectory: a.pickSaveDirectory,
	}))
	a.registry.Register(translatefeature.NewWithOptions(translatefeature.Options{
		CopyText:          a.copyToolText,
		DefaultProviderID: cfg.TranslateProvider,
		OnSelectProvider:  a.setTranslateProvider,
	}))

	var initialRecent []string
	if a.recentStore != nil {
		initialRecent = a.recentStore.Order()
	}

	a.panel = appview.NewPanel(appview.Options{
		Registry:            a.registry,
		TriggerHint:         "双击 Ctrl",
		InitialRecent:       initialRecent,
		InitialEnabled:      cfg.EnabledList(),
		OnRecordRecent:      a.recordRecentFeature,
		OnSetPluginEnabled:  a.setPluginEnabled,
		OnHide:              a.hide,
		OnQuit:              mygo.App.Quit,
		OnRequestPermission: a.requestInputPermission,
		OnRecheckPermission: a.tryStartDoubleCtrl,
	})

	a.coord = clipboard.NewCoordinator(clipboard.MyGoSystem{}, store, func([]history.Item) {
		a.postMain(func() {
			if a.panel != nil {
				a.panel.Refresh()
			}
		})
	})

	a.ensureWindow()

	a.stopClip = mygo.Clipboard.OnChanged(func() {
		if _, err := a.coord.HandleChange(); err != nil {
			log.Printf("clipboard change: %v", err)
		}
	})

	interval := time.Duration(cfg.DoubleCtrlMs) * time.Millisecond
	a.listener = a.newListener(interval, func() {
		a.postMain(a.toggle)
	})
	a.setupTray()
	a.tryStartDoubleCtrl()

	// If double-Ctrl permission is missing on a user-initiated launch, open the
	// panel so the user immediately sees the permission guide instead of silent failure.
	if a.isPermissionNeeded() && !mygo.App.WasOpenedAtLogin() {
		a.show()
	}

	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.shutdown()
	})
}

func (a *atoolsApp) ensureWindow() *mygo.Window {
	if a.win != nil && !a.win.IsDestroyed() {
		return a.win
	}

	w := mygo.NewWindow(mygo.WindowOptions{
		Title:         appName,
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		Vibrancy:      mygo.VibrancyGlass,
		CornerRadius:  theme.RadiusWindow,
		Width:         appview.PanelWidth,
		Height:        appview.PanelHeight,
		DisableResize: true,
		Content:       ui.View(a.panel.View),
	})

	w.OnClose(func(e *mygo.CloseEvent) {
		if e.Quitting {
			return
		}
		e.PreventDefault()
		a.hide()
	})
	w.OnClosed(func() {
		if a.win == w {
			a.win = nil
			a.positioned = false
		}
	})
	w.OnBlur(func() {
		if a.dialogOpen.Load() {
			return
		}
		a.hide()
	})

	a.win = w
	return w
}

func (a *atoolsApp) shutdown() {
	if a.cancelFn != nil {
		a.cancelFn()
	}
	if a.listener != nil {
		a.listener.Stop()
	}
	if a.stopClip != nil {
		a.stopClip()
		a.stopClip = nil
	}
	if a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
	}
}

func (a *atoolsApp) postMain(fn func()) {
	mygo.App.WhenReady(fn)
}

func (a *atoolsApp) tryStartDoubleCtrl() {
	if a.listener == nil || a.listener.Active() {
		a.setPermissionNeeded(false)
		return
	}
	err := a.listener.Start()
	if err == nil {
		a.setPermissionNeeded(false)
		return
	}
	if errors.Is(err, hotkey.ErrPermissionDenied) {
		a.setPermissionNeeded(true)
		a.ensurePermissionWatcher()
		return
	}
	if !errors.Is(err, hotkey.ErrUnsupported) {
		log.Printf("start double-ctrl listener: %v", err)
	}
}

func (a *atoolsApp) requestInputPermission() {
	go func() {
		ctx, cancel := context.WithTimeout(a.cancelCtx, 5*time.Second)
		defer cancel()

		st, err := permissionflow.Request(ctx, permissionflow.InputMonitoring)
		if err != nil && !errors.Is(err, errors.ErrUnsupported) {
			log.Printf("request input monitoring permission: %v", err)
		}
		if st != permissionflow.Granted {
			if err := permissionflow.OpenSettings(permissionflow.InputMonitoring); err != nil && !errors.Is(err, errors.ErrUnsupported) {
				log.Printf("open input monitoring settings: %v", err)
			}
		}
		a.postMain(a.tryStartDoubleCtrl)
	}()
}

func (a *atoolsApp) ensurePermissionWatcher() {
	a.permMu.Lock()
	if a.permWatching {
		a.permMu.Unlock()
		return
	}
	a.permWatching = true
	a.permMu.Unlock()

	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		defer func() {
			a.permMu.Lock()
			a.permWatching = false
			a.permMu.Unlock()
		}()

		for {
			select {
			case <-a.cancelCtx.Done():
				return
			case <-ticker.C:
				if !a.isPermissionNeeded() {
					return
				}
				// Re-attempt listener activation once macOS reports Input Monitoring or Accessibility granted.
				inputOK := permissionflow.Allowed(permissionflow.InputMonitoring)
				axOK := permissionflow.Allowed(permissionflow.Accessibility)
				if inputOK || axOK {
					a.postMain(a.tryStartDoubleCtrl)
					if a.listener != nil && a.listener.Active() {
						return
					}
				}
			}
		}
	}()
}

func (a *atoolsApp) setPermissionNeeded(needed bool) {
	a.permMu.Lock()
	changed := a.permNeeded != needed
	a.permNeeded = needed
	a.permMu.Unlock()

	if a.panel != nil {
		a.panel.SetPermissionNeeded(needed)
	}
	if changed {
		a.refreshTrayMenu()
	}
}

func (a *atoolsApp) isPermissionNeeded() bool {
	a.permMu.Lock()
	defer a.permMu.Unlock()
	return a.permNeeded
}

func (a *atoolsApp) selectClipboardItem(item history.Item) error {
	if err := a.coord.WriteBack(item); err != nil {
		log.Printf("write back clipboard item %s: %v", item.ID, err)
		return err
	}
	return nil
}

func (a *atoolsApp) copyToolText(text string) error {
	mygo.Clipboard.WriteText(text)
	if err := mygo.Clipboard.Flush(); err != nil && !errors.Is(err, mygo.ErrClipboardPersistence) {
		log.Printf("flush clipboard text: %v", err)
		return err
	}
	return nil
}

func (a *atoolsApp) copyCompressedImage(pngData []byte) error {
	if err := a.coord.WriteImageBytes(pngData); err != nil {
		log.Printf("write compressed image to clipboard: %v", err)
		return err
	}
	return nil
}

func (a *atoolsApp) saveCompressedImage(defaultName string, data []byte, done func(string, error)) {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(defaultName)), ".")
	var filters []mygo.FileFilter
	if ext != "" {
		filters = []mygo.FileFilter{{Name: strings.ToUpper(ext), Extensions: []string{ext}}}
	}
	parent := a.win
	a.dialogOpen.Store(true)
	go func() {
		defer a.dialogOpen.Store(false)
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      parent,
			Title:       "另存为压缩后的图片",
			DefaultPath: defaultName,
			Filters:     filters,
		})
		if err == nil && path != "" {
			err = os.WriteFile(path, data, 0o644)
		}
		if done != nil {
			a.postMain(func() { done(path, err) })
		}
	}()
}

func (a *atoolsApp) pickImageFiles(done func([]string, error)) {
	parent := a.win
	a.dialogOpen.Store(true)
	go func() {
		defer a.dialogOpen.Store(false)
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   parent,
			Title:    "选择要无损压缩的图片",
			Multiple: true,
			Filters: []mygo.FileFilter{
				{Name: "图片文件", Extensions: []string{"png", "jpg", "jpeg", "gif"}},
			},
		})
		if done != nil {
			a.postMain(func() { done(paths, err) })
		}
	}()
}

func (a *atoolsApp) pickSaveDirectory(done func(string, error)) {
	parent := a.win
	a.dialogOpen.Store(true)
	go func() {
		defer a.dialogOpen.Store(false)
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            parent,
			Title:             "选择保存压缩副本的目录",
			Directory:         true,
			CreateDirectories: true,
		})
		var dir string
		if len(paths) > 0 {
			dir = paths[0]
		}
		if done != nil {
			a.postMain(func() { done(dir, err) })
		}
	}()
}

func (a *atoolsApp) recordRecentFeature(featureID string) []string {
	if a.recentStore == nil {
		return nil
	}
	if err := a.recentStore.Record(featureID); err != nil {
		log.Printf("record recent feature %s: %v", featureID, err)
	}
	return a.recentStore.Order()
}

func (a *atoolsApp) setPluginEnabled(featureID string, enabled bool) []string {
	list := a.cfg.EnabledList()
	if enabled {
		if !slices.Contains(list, featureID) {
			list = append(list, featureID)
		}
	} else {
		list = slices.DeleteFunc(list, func(id string) bool { return id == featureID })
	}
	a.cfg.SetEnabledList(list)
	if err := config.Save(a.dataDir, a.cfg); err != nil {
		log.Printf("save enabled plugins: %v", err)
	}
	return a.cfg.EnabledList()
}

func (a *atoolsApp) setTranslateProvider(providerID string) {
	a.cfg.TranslateProvider = providerID
	if err := config.Save(a.dataDir, a.cfg); err != nil {
		log.Printf("save translate provider: %v", err)
	}
	if a.panel != nil {
		a.panel.Refresh()
	}
}

func (a *atoolsApp) show() {
	w := a.ensureWindow()
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	ww, wh := w.Size()
	if !a.positioned {
		a.centerWindowOn(w, d, ww, wh)
	} else {
		cx, cy := w.Position()
		winDisp := mygo.Screen.DisplayNearestPoint(mygo.Point{X: cx + ww/2, Y: cy + wh/2})
		if winDisp.ID != d.ID {
			a.centerWindowOn(w, d, ww, wh)
		} else {
			nx := max(d.WorkArea.X, min(cx, d.WorkArea.X+max(0, d.WorkArea.Width-ww)))
			ny := max(d.WorkArea.Y, min(cy, d.WorkArea.Y+max(0, d.WorkArea.Height-wh)))
			if nx != cx || ny != cy {
				w.SetPosition(nx, ny)
			}
		}
	}
	a.panel.PrepareShow()
	w.Show()
}

func (a *atoolsApp) centerWindowOn(w *mygo.Window, d mygo.Display, ww, wh int) {
	x := d.WorkArea.X + (d.WorkArea.Width-ww)/2
	y := d.WorkArea.Y + (d.WorkArea.Height-wh)/3
	w.SetPosition(x, y)
	a.positioned = true
}

func (a *atoolsApp) hide() {
	if a.win != nil && !a.win.IsDestroyed() {
		a.win.Hide()
	}
}

func (a *atoolsApp) toggle() {
	if a.win != nil && !a.win.IsDestroyed() && a.win.IsVisible() {
		a.hide()
		return
	}
	a.show()
}

func (a *atoolsApp) setupTray() {
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "atools-tray",
		Icon:           trayIconPNG(),
		IconIsTemplate: true,
		ToolTip:        "ATools（双击 Ctrl）",
	})
	if err != nil {
		log.Printf("create tray icon failed: %v", err)
		return
	}
	a.tray = tray
	a.refreshTrayMenu()
}

func (a *atoolsApp) refreshTrayMenu() {
	if a.tray == nil {
		return
	}

	permNeeded := a.isPermissionNeeded()
	openLabel := "打开 ATools（双击 Ctrl）"
	if permNeeded {
		openLabel = "打开 ATools（双击 Ctrl 需授权）"
	}

	items := []*mygo.MenuItem{
		{
			Label: openLabel,
			Click: func(*mygo.MenuItem, *mygo.Window) { a.show() },
		},
	}

	if permNeeded {
		items = append(items, &mygo.MenuItem{
			Label: "前往授权「输入监控」…",
			Click: func(*mygo.MenuItem, *mygo.Window) { a.requestInputPermission() },
		})
	}

	items = append(items,
		mygo.Separator(),
		&mygo.MenuItem{
			Label: "清空剪贴板历史",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if err := a.store.Clear(); err != nil {
					log.Printf("clear history: %v", err)
					return
				}
				a.panel.Refresh()
			},
		},
		&mygo.MenuItem{
			Label: "打开数据目录",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if err := mygo.Shell.OpenPath(a.dataDir); err != nil {
					log.Printf("open data directory: %v", err)
				}
			},
		},
		mygo.Separator(),
		&mygo.MenuItem{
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
		&mygo.MenuItem{
			Label:    fmt.Sprintf("%s %s", appName, version.Current),
			Disabled: true,
		},
		&mygo.MenuItem{Label: "退出 ATools", Role: mygo.RoleQuit},
	)

	a.tray.SetMenu(mygo.NewMenu(items))
}

// trayIconPNG draws a crisp 32x32 geometric "A" launcher glyph (black template for macOS).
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

	// Outer launcher frame
	fill(5, 5, 27, 7)
	fill(5, 25, 27, 27)
	fill(5, 5, 7, 27)
	fill(25, 5, 27, 27)

	// Stylized "A" chevron + crossbar inside
	for y := 10; y <= 22; y++ {
		t := float64(y-10) / 12.0
		lx := int(16.0 - t*6.0)
		rx := int(16.0 + t*6.0)
		fill(lx-1, y, lx+1, y+1)
		fill(rx-1, y, rx+1, y+1)
	}
	fill(12, 17, 20, 19)

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
