package main

import (
	"errors"
	"flag"
	"fmt"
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
	"github.com/egoist/mygo/ui"

	"atools/internal/appview"
	"atools/internal/clipboard"
	"atools/internal/config"
	"atools/internal/feature"
	base64feature "atools/internal/feature/base64"
	calculatorfeature "atools/internal/feature/calculator"
	clipboardfeature "atools/internal/feature/clipboard"
	cropfeature "atools/internal/feature/crop"
	filesearchfeature "atools/internal/feature/filesearch"
	imgcompressfeature "atools/internal/feature/imgcompress"
	imgconvertfeature "atools/internal/feature/imgconvert"
	imgresizefeature "atools/internal/feature/imgresize"
	jsonformatfeature "atools/internal/feature/jsonformat"
	launcherfeature "atools/internal/feature/launcher"
	qrcodefeature "atools/internal/feature/qrcode"
	randomfeature "atools/internal/feature/random"
	"atools/internal/feature/removebg"
	settingsfeature "atools/internal/feature/settings"
	timestampfeature "atools/internal/feature/timestamp"
	translatefeature "atools/internal/feature/translate"
	urlencodefeature "atools/internal/feature/urlencode"
	"atools/internal/history"
	"atools/internal/hotkey"
	"atools/internal/quickaction"
	"atools/internal/recent"
	"atools/internal/suggestusage"
	"atools/internal/theme"
	"atools/internal/trayicon"
	"atools/internal/updates"
	"atools/internal/version"
)

const appName = "ATools"

type doubleCtrlListener interface {
	Start() error
	Active() bool
	Stop()
	SetModifier(hotkey.Modifier)
}

type detachedWindow struct {
	featureID string
	win       *mygo.Window
	view      *appview.DetachedView
}

type atoolsApp struct {
	dataDir     string
	cfgMu       sync.RWMutex
	cfg         config.Config
	store       *history.Store
	recentStore *recent.Store
	usageStore  *suggestusage.Store
	coord       *clipboard.Coordinator
	registry    *feature.Registry
	launcher    *launcherfeature.Feature
	fileSearch  *filesearchfeature.Feature
	compressor  *imgcompressfeature.Feature
	translate   *translatefeature.Feature
	panel       *appview.Panel
	win         *mygo.Window
	detachedMu  sync.Mutex
	detached    []*detachedWindow
	tray        *mygo.Tray
	updates     *settingsfeature.UpdateControls
	listener    doubleCtrlListener
	newListener func(time.Duration, func()) doubleCtrlListener
	stopClip    func()

	activeShortcut     string
	pausedShortcut     string
	registerShortcut   func(string, func()) error
	unregisterShortcut func(string)
	openAtLoginGet     func() bool
	openAtLoginSet     func(bool) error
	readClipboard      func() *appview.ClipboardSnapshot
	revealPath         func(string) error
	openPath           func(string) error
	openURL            func(string) error

	positioned bool
	dialogOpen atomic.Int32
}

func newAToolsApp() *atoolsApp {
	return &atoolsApp{
		newListener: func(interval time.Duration, onToggle func()) doubleCtrlListener {
			return hotkey.NewListener(interval, onToggle)
		},
		registerShortcut: func(acc string, fn func()) error {
			return mygo.GlobalShortcut.Register(acc, fn)
		},
		unregisterShortcut: func(acc string) {
			mygo.GlobalShortcut.Unregister(acc)
		},
		openAtLoginGet: mygo.App.OpenAtLogin,
		openAtLoginSet: mygo.App.SetOpenAtLogin,
		readClipboard:  readSystemClipboard,
		revealPath:     mygo.Shell.RevealItem,
		openPath:       mygo.Shell.OpenPath,
		openURL:        mygo.Shell.OpenExternal,
	}
}

func readSystemClipboard() *appview.ClipboardSnapshot {
	if files, err := mygo.Clipboard.ReadFiles(); err == nil && len(files) > 0 {
		return &appview.ClipboardSnapshot{Files: files}
	}
	if img := mygo.Clipboard.ReadImage(); len(img) > 0 {
		return &appview.ClipboardSnapshot{Image: img}
	}
	if text := mygo.Clipboard.ReadText(); strings.TrimSpace(text) != "" {
		return &appview.ClipboardSnapshot{Text: text}
	}
	return nil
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
	app.updates = updates.Register()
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

	usageStore, err := suggestusage.Open(dataDir)
	if err != nil {
		log.Printf("open suggestion usage store: %v", err)
	}
	a.usageStore = usageStore

	a.registry = feature.NewRegistry()
	a.registry.SetMarketVersion(version.Current)
	if a.usageStore != nil {
		a.registry.SetSuggestionUsage(a.usageStore.Count)
	}
	a.registry.AddContextActionProvider(quickaction.New(quickaction.Options{
		RevealPath: a.revealPath,
		OpenPath:   a.openPath,
		OpenURL:    a.openURL,
		CopyText:   a.copyToolText,
	}))
	a.registry.Register(clipboardfeature.New(store, a.selectClipboardItem))
	a.registry.Register(timestampfeature.New(a.copyToolText))
	a.registry.Register(calculatorfeature.New(dataDir, a.copyToolText))
	a.registry.Register(urlencodefeature.New(a.copyToolText))
	a.registry.Register(base64feature.New(a.copyToolText))
	a.registry.Register(jsonformatfeature.New(a.copyToolText))
	a.registry.Register(randomfeature.New(a.copyToolText))
	if runtime.GOOS == "darwin" {
		a.launcher = launcherfeature.New(a.openPath, func() { a.postMain(func() { a.panel.Refresh() }) })
		a.registry.Register(a.launcher)
	}
	a.fileSearch = filesearchfeature.New(filesearchfeature.Options{
		OpenPath:   a.openPath,
		RevealPath: a.revealPath,
		CopyText:   a.copyToolText,
		Notify:     func() { a.postMain(func() { a.panel.Refresh() }) },
	})
	a.registry.Register(a.fileSearch)
	a.compressor = imgcompressfeature.NewWithOptions(imgcompressfeature.Options{
		CopyImage: a.copyImage,
		PickFiles: a.imagePicker("png", "jpg", "jpeg", "gif"),
		SaveFile: func(name string, data []byte, done func(string, error)) {
			a.saveImage("另存为压缩后的图片", name, data, done)
		},
		PickDirectory: a.pickSaveDirectory,
	})
	a.registry.Register(a.compressor)
	a.registry.Register(imgconvertfeature.New(imgconvertfeature.Options{
		CopyImage: a.copyImage,
		PickFiles: a.imagePicker("png", "jpg", "jpeg", "gif", "webp", "heic", "heif"),
		SaveFile: func(name string, data []byte, done func(string, error)) {
			a.saveImage("图片另存为", name, data, done)
		},
		PickDirectory: a.pickSaveDirectory,
	}))
	a.registry.Register(cropfeature.New(cropfeature.Options{
		CopyImage: func(data []byte) error { return a.coord.WriteImageBytes(data) },
		PickFiles: func(done func([]string, error)) {
			a.openImages("选择要剪裁的图片", false, []string{"png", "jpg", "jpeg"}, done)
		},
		SaveFile: func(name string, data []byte, done func(string, error)) {
			a.saveImage("另存为剪裁后的图片", name, data, done)
		},
	}))
	a.registry.Register(imgresizefeature.New(imgcompressfeature.Options{
		CopyImage:     a.copyImage,
		PickFiles:     a.pickImageFiles,
		PickDirectory: a.pickSaveDirectory,
	}))
	a.registry.Register(removebg.New(removebg.Options{
		CopyImage: a.copyImage,
		PickFile: func(done func([]string, error)) {
			a.openImages("选择要去除背景的图片", false, []string{"png", "jpg", "jpeg"}, done)
		},
		SaveFile: func(name string, data []byte, done func(string, error)) {
			a.saveImage("另存为透明背景图片", name, data, done)
		},
	}))
	a.registry.Register(qrcodefeature.New(qrcodefeature.Options{
		CopyText:  a.copyToolText,
		CopyImage: a.copyImage,
		PickFile: func(done func([]string, error)) {
			a.openImages("选择要识别的二维码图片", false, []string{"png", "jpg", "jpeg", "gif", "webp", "bmp"}, done)
		},
		SaveFile: func(name string, data []byte, done func(string, error)) {
			a.saveImage("保存二维码 PNG", name, data, done)
		},
	}))
	a.translate = translatefeature.NewWithOptions(translatefeature.Options{
		CopyText:         a.copyToolText,
		GetProxySettings: a.getProxySettings,
	})
	a.registry.Register(a.translate)
	a.registry.Register(settingsfeature.New(settingsfeature.Options{
		Updates:              a.updates,
		GetState:             a.settingsState,
		ApplyTrigger:         a.applyTriggerConfig,
		SetRecordingShortcut: a.setRecordingShortcut,
		ApplyProxy:           a.applyProxyConfig,
		SetOpenAtLogin:       a.setOpenAtLogin,
		ApplyAppearance:      a.applyAppearanceConfig,
	}))

	var initialRecent []string
	if a.recentStore != nil {
		initialRecent = a.recentStore.Order()
	}

	wake := clipboard.NewWakeTracker(dataDir, time.Duration(cfg.ClipboardContextMaxAgeSeconds)*time.Second, time.Now, clipboard.SystemRevision(), store)
	a.panel = appview.NewPanel(appview.Options{
		Registry:           a.registry,
		TriggerHint:        a.currentTriggerLabel(),
		InitialRecent:      initialRecent,
		InitialEnabled:     cfg.EnabledList(),
		InitialAppearance:  cfg.Appearance,
		OnReadClipboard:    func() *appview.ClipboardSnapshot { return wake.Read(a.readClipboard) },
		OnRecordRecent:     a.recordRecentFeature,
		OnRecordSuggestion: a.recordSuggestionUsage,
		OnSetPluginEnabled: a.setPluginEnabled,
		OnMoveWindowBy: func(dx, dy int) {
			if w := a.win; w != nil {
				left, top := w.Position()
				w.SetPosition(left+dx, top+dy)
			}
		},
		OnDetach: func(req appview.DetachRequest) {
			a.detachFeature(req)
		},
		OnHide: a.hide,
		OnQuit: mygo.App.Quit,
	})

	if a.launcher != nil && slices.Contains(cfg.EnabledList(), launcherfeature.FeatureID) {
		a.launcher.Refresh()
	}

	a.coord = clipboard.NewCoordinator(clipboard.MyGoSystem{}, store, func([]history.Item) {
		a.postMain(func() {
			if a.panel != nil {
				a.panel.Refresh()
			}
		})
	})

	a.ensureWindow()

	a.stopClip = mygo.Clipboard.OnChanged(func() {
		wake.Changed()
		if _, err := a.coord.HandleChange(); err != nil {
			log.Printf("clipboard change: %v", err)
		}
	})

	interval := time.Duration(cfg.DoubleCtrlMs) * time.Millisecond
	a.listener = a.newListener(interval, func() {
		a.postMain(a.toggle)
	})
	a.setupTray()
	a.initTrigger()

	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.shutdown()
	})
	mygo.Updater.ConfirmStart()
}

func (a *atoolsApp) ensureWindow() *mygo.Window {
	if a.win != nil && !a.win.IsDestroyed() {
		return a.win
	}

	// 面板使用不透明主题画布（internal/theme），不再叠加毛玻璃材质：
	// 颜色层次完全由设计令牌绘制，任何背景上都保持一致。
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:        appName,
		Panel:        true,
		Hidden:       true,
		Frameless:    true,
		CornerRadius: theme.RadiusWindow,
		Width:        appview.PanelWidth,
		Height:       appview.PanelHeight,
		MinWidth:     appview.PanelMinWidth,
		MinHeight:    appview.PanelMinHeight,
		Content:      ui.View(a.panel.View),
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
		if a.dialogOpen.Load() > 0 {
			return
		}
		a.hide()
	})

	a.win = w
	return w
}

const (
	detachedCascadeStep     = 28
	detachedSlotTolerance   = 12
	darwinTrafficLightInset = 14
	darwinTrafficLightTop   = 13
)

// detachedTrafficLightPosition returns the platform-specific traffic light anchor
// for detached windows with TitleBarHidden. Platform chrome differences are kept
// in this single place; non-macOS platforms rely on TitleBarHeight directly.
func detachedTrafficLightPosition() *mygo.Point {
	if runtime.GOOS != "darwin" {
		return nil
	}
	return &mygo.Point{X: darwinTrafficLightInset, Y: darwinTrafficLightTop}
}

func detachedWindowOptions(title string, dv *appview.DetachedView, pos mygo.Point, width, height int) mygo.WindowOptions {
	return mygo.WindowOptions{
		Title:                title,
		Width:                width,
		Height:               height,
		MinWidth:             appview.PanelMinWidth,
		MinHeight:            appview.PanelMinHeight,
		Position:             &pos,
		TitleBarStyle:        mygo.TitleBarHidden,
		TitleBarHeight:       appview.DetachedTitleBarHeight,
		TrafficLightPosition: detachedTrafficLightPosition(),
		BackgroundColor:      fmt.Sprintf("light-dark(%s, %s)", theme.LightColors.BgWindow, theme.DarkColors.BgWindow),
		Content:              ui.View(dv.View),
	}
}

func detachedWindowSize(workArea mygo.Rectangle) (int, int) {
	w, h := appview.DetachedWidth, appview.DetachedHeight
	if workArea.Width > 0 && w > workArea.Width {
		w = max(appview.PanelMinWidth, min(w, workArea.Width))
	}
	if workArea.Height > 0 && h > workArea.Height {
		h = max(appview.PanelMinHeight, min(h, workArea.Height))
	}
	return w, h
}

func computeDetachedWindowPosition(workArea mygo.Rectangle, width, height int, existingSameFeature []mygo.Point) mygo.Point {
	if workArea.Width <= 0 || workArea.Height <= 0 {
		return mygo.Point{}
	}
	maxX := workArea.X + max(0, workArea.Width-width)
	maxY := workArea.Y + max(0, workArea.Height-height)
	centerX := workArea.X + max(0, (workArea.Width-width)/2)
	centerY := workArea.Y + max(0, (workArea.Height-height)/2)

	clamp := func(x, y int) mygo.Point {
		return mygo.Point{
			X: max(workArea.X, min(x, maxX)),
			Y: max(workArea.Y, min(y, maxY)),
		}
	}
	occupied := func(p mygo.Point) bool {
		for _, e := range existingSameFeature {
			dx := p.X - e.X
			if dx < 0 {
				dx = -dx
			}
			dy := p.Y - e.Y
			if dy < 0 {
				dy = -dy
			}
			if dx <= detachedSlotTolerance && dy <= detachedSlotTolerance {
				return true
			}
		}
		return false
	}

	maxSteps := len(existingSameFeature) + 8
	for step := 0; step <= maxSteps; step++ {
		cand := clamp(centerX+step*detachedCascadeStep, centerY+step*detachedCascadeStep)
		if !occupied(cand) {
			return cand
		}
	}
	for step := 1; step <= maxSteps; step++ {
		cand := clamp(centerX-step*detachedCascadeStep, centerY-step*detachedCascadeStep)
		if !occupied(cand) {
			return cand
		}
	}
	return clamp(centerX, centerY)
}

func (a *atoolsApp) detachedDisplay() mygo.Display {
	if a.win != nil && !a.win.IsDestroyed() && a.win.IsVisible() {
		x, y := a.win.Position()
		w, h := a.win.Size()
		if d := mygo.Screen.DisplayNearestPoint(mygo.Point{X: x + w/2, Y: y + h/2}); d.WorkArea.Width > 0 && d.WorkArea.Height > 0 {
			return d
		}
	}
	if d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()); d.WorkArea.Width > 0 && d.WorkArea.Height > 0 {
		return d
	}
	return mygo.Screen.PrimaryDisplay()
}

func (a *atoolsApp) sameFeatureDetachedPositions(featureID string) []mygo.Point {
	a.detachedMu.Lock()
	var wins []*mygo.Window
	for _, d := range a.detached {
		if d.featureID == featureID && d.win != nil && !d.win.IsDestroyed() {
			wins = append(wins, d.win)
		}
	}
	a.detachedMu.Unlock()

	pts := make([]mygo.Point, 0, len(wins))
	for _, w := range wins {
		if !w.IsDestroyed() {
			x, y := w.Position()
			pts = append(pts, mygo.Point{X: x, Y: y})
		}
	}
	return pts
}

func (a *atoolsApp) detachFeature(req appview.DetachRequest) *mygo.Window {
	if a.registry == nil {
		return nil
	}
	f, ok := a.registry.Get(req.FeatureID)
	if !ok {
		return nil
	}
	cf, ok := f.(feature.CustomViewFeature)
	if !ok {
		return nil
	}

	a.cfgMu.RLock()
	appearance := a.cfg.Appearance
	a.cfgMu.RUnlock()

	var win *mygo.Window
	dv := appview.NewDetachedView(appview.DetachedOptions{
		Feature:           cf,
		InitialInput:      req.InitialInput,
		InitialAppearance: appearance,
		OnSetPinned: func(pinned bool) {
			if win != nil && !win.IsDestroyed() {
				win.SetAlwaysOnTop(pinned)
			}
		},
		OnToggleFullScreen: func() {
			if win != nil && !win.IsDestroyed() {
				win.ToggleFullScreen()
			}
		},
		OnClose: func() {
			if win != nil && !win.IsDestroyed() {
				win.Close()
			}
		},
		OnQuit: mygo.App.Quit,
	})

	display := a.detachedDisplay()
	width, height := detachedWindowSize(display.WorkArea)
	pos := computeDetachedWindowPosition(display.WorkArea, width, height, a.sameFeatureDetachedPositions(req.FeatureID))
	opts := detachedWindowOptions(cf.Meta().Name, dv, pos, width, height)

	win = mygo.NewWindow(opts)
	entry := &detachedWindow{
		featureID: req.FeatureID,
		win:       win,
		view:      dv,
	}
	a.detachedMu.Lock()
	a.detached = append(a.detached, entry)
	a.detachedMu.Unlock()

	win.OnClosed(func() {
		a.removeDetached(entry)
	})
	win.Show()
	return win
}

func (a *atoolsApp) removeDetached(entry *detachedWindow) {
	a.detachedMu.Lock()
	a.detached = slices.DeleteFunc(a.detached, func(d *detachedWindow) bool { return d == entry })
	a.detachedMu.Unlock()
}

func (a *atoolsApp) detachedSnapshot() []*detachedWindow {
	a.detachedMu.Lock()
	defer a.detachedMu.Unlock()
	return slices.Clone(a.detached)
}

func (a *atoolsApp) closeDetachedWindows() {
	for _, d := range a.detachedSnapshot() {
		if d.win != nil && !d.win.IsDestroyed() {
			d.win.Destroy()
		}
	}
}

func (a *atoolsApp) shutdown() {
	a.closeDetachedWindows()
	a.unregisterActiveShortcut()
	if a.listener != nil {
		a.listener.Stop()
	}
	if a.stopClip != nil {
		a.stopClip()
		a.stopClip = nil
	}
	if a.fileSearch != nil {
		a.fileSearch.Close()
	}
	if a.translate != nil {
		a.translate.StopSpeech()
	}
	if a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
	}
}

func (a *atoolsApp) currentTriggerLabel() string {
	a.cfgMu.RLock()
	mode, shortcut := a.cfg.TriggerMode, a.cfg.TriggerShortcut
	a.cfgMu.RUnlock()
	return config.TriggerDisplayLabel(mode, shortcut)
}

func (a *atoolsApp) settingsState() settingsfeature.State {
	a.cfgMu.RLock()
	cfg := a.cfg
	a.cfgMu.RUnlock()
	openAtLogin := false
	if a.openAtLoginGet != nil {
		openAtLogin = a.openAtLoginGet()
	}
	return settingsfeature.State{
		TriggerMode:     cfg.TriggerMode,
		TriggerShortcut: cfg.TriggerShortcut,
		ProxyMode:       cfg.ProxyMode,
		ProxyAddr:       cfg.ProxyAddr,
		OpenAtLogin:     openAtLogin,
		Appearance:      cfg.Appearance,
		Version:         version.Current,
	}
}

func (a *atoolsApp) initTrigger() {
	a.cfgMu.RLock()
	mode, shortcut := a.cfg.TriggerMode, a.cfg.TriggerShortcut
	a.cfgMu.RUnlock()

	if mode == config.TriggerShortcut && strings.TrimSpace(shortcut) != "" {
		if a.registerShortcut != nil {
			if err := a.registerShortcut(shortcut, a.toggle); err == nil {
				a.activeShortcut = shortcut
				a.syncTriggerUI()
				return
			} else {
				log.Printf("register saved global shortcut %q failed, falling back to double-Ctrl: %v", shortcut, err)
			}
		}
		// Fallback to double-Ctrl for runtime usability without silently destroying the saved preference.
		if a.listener != nil {
			a.listener.SetModifier(hotkey.ModCtrl)
		}
		a.tryStartDoubleCtrl()
		if a.panel != nil {
			a.panel.SetTriggerHint(config.TriggerDisplayLabel(config.TriggerDoubleCtrl, ""))
		}
		return
	}

	if a.listener != nil {
		mod, ok := hotkey.ModifierFromTriggerMode(mode)
		if !ok {
			mod = hotkey.ModCtrl
		}
		a.listener.SetModifier(mod)
	}
	a.tryStartDoubleCtrl()
	a.syncTriggerUI()
}

func (a *atoolsApp) unregisterActiveShortcut() {
	if a.activeShortcut != "" {
		if a.unregisterShortcut != nil {
			a.unregisterShortcut(a.activeShortcut)
		}
		a.activeShortcut = ""
	}
	a.pausedShortcut = ""
}

func (a *atoolsApp) setRecordingShortcut(recording bool) {
	if recording {
		if a.activeShortcut != "" && a.pausedShortcut == "" {
			if a.unregisterShortcut != nil {
				a.unregisterShortcut(a.activeShortcut)
			}
			a.pausedShortcut = a.activeShortcut
			a.activeShortcut = ""
		}
		return
	}
	if a.pausedShortcut != "" {
		acc := a.pausedShortcut
		a.pausedShortcut = ""
		if a.registerShortcut != nil {
			if err := a.registerShortcut(acc, a.toggle); err == nil {
				a.activeShortcut = acc
			} else {
				log.Printf("restore paused global shortcut %q failed: %v", acc, err)
			}
		}
	}
}

func (a *atoolsApp) applyTriggerConfig(mode, shortcut string) error {
	mode = strings.ToLower(strings.TrimSpace(mode))
	shortcut = strings.TrimSpace(shortcut)

	switch {
	case mode == config.TriggerShortcut:
		if shortcut == "" {
			return errors.New("请先录制或选择一个组合快捷键")
		}
		if a.registerShortcut == nil {
			return errors.New("当前环境不支持注册全局组合快捷键")
		}
		if a.activeShortcut != shortcut {
			if err := a.registerShortcut(shortcut, a.toggle); err != nil {
				return fmt.Errorf("快捷键 %s 注册失败（可能与其他应用冲突）：%v", config.TriggerDisplayLabel(mode, shortcut), err)
			}
			if a.activeShortcut != "" && a.unregisterShortcut != nil {
				a.unregisterShortcut(a.activeShortcut)
			}
			a.activeShortcut = shortcut
		}
		a.pausedShortcut = ""
		if a.listener != nil {
			a.listener.Stop()
		}

		a.cfgMu.Lock()
		a.cfg.TriggerMode = config.TriggerShortcut
		a.cfg.TriggerShortcut = shortcut
		cfgSnap := a.cfg
		a.cfgMu.Unlock()
		if err := config.Save(a.dataDir, cfgSnap); err != nil {
			log.Printf("save trigger config: %v", err)
		}
		a.syncTriggerUI()
		return nil

	case config.IsDoubleTapTrigger(mode):
		a.unregisterActiveShortcut()
		if a.listener != nil {
			mod, ok := hotkey.ModifierFromTriggerMode(mode)
			if !ok {
				mod = hotkey.ModCtrl
			}
			a.listener.SetModifier(mod)
		}
		a.cfgMu.Lock()
		a.cfg.TriggerMode = mode
		a.cfg.TriggerShortcut = ""
		cfgSnap := a.cfg
		a.cfgMu.Unlock()
		if err := config.Save(a.dataDir, cfgSnap); err != nil {
			log.Printf("save trigger config: %v", err)
		}
		a.tryStartDoubleCtrl()
		a.syncTriggerUI()
		return nil

	default:
		return fmt.Errorf("不支持的唤醒方式：%s", mode)
	}
}

func (a *atoolsApp) syncTriggerUI() {
	label := a.currentTriggerLabel()
	if a.panel != nil {
		a.panel.SetTriggerHint(label)
	}
	if a.tray != nil {
		a.tray.SetToolTip(fmt.Sprintf("%s（%s）", appName, label))
	}
	a.refreshTrayMenu()
}

func (a *atoolsApp) getProxySettings() translatefeature.ProxySettings {
	a.cfgMu.RLock()
	defer a.cfgMu.RUnlock()
	return translatefeature.ProxySettings{
		Mode: a.cfg.ProxyMode,
		Addr: a.cfg.ProxyAddr,
	}
}

func (a *atoolsApp) applyProxyConfig(mode, addr string) (string, error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	var normalized string
	switch mode {
	case config.ProxyModeSystem, config.ProxyModeDirect:
	case config.ProxyModeManual:
		var err error
		_, normalized, err = config.ParseProxyURL(addr)
		if err != nil {
			return "", err
		}
	default:
		return "", fmt.Errorf("不支持的代理模式：%s", mode)
	}

	a.cfgMu.Lock()
	a.cfg.ProxyMode = mode
	if mode == config.ProxyModeManual {
		a.cfg.ProxyAddr = normalized
	}
	cfgSnap := a.cfg
	a.cfgMu.Unlock()

	if err := config.Save(a.dataDir, cfgSnap); err != nil {
		log.Printf("save proxy config: %v", err)
		return normalized, fmt.Errorf("保存代理配置失败：%v", err)
	}
	return normalized, nil
}

func (a *atoolsApp) setOpenAtLogin(enabled bool) error {
	if a.openAtLoginSet == nil {
		return errors.New("当前环境不支持开机启动设置")
	}
	if err := a.openAtLoginSet(enabled); err != nil {
		return err
	}
	a.refreshTrayMenu()
	return nil
}

func (a *atoolsApp) applyAppearanceConfig(mode string) error {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if !config.ValidAppearance(mode) {
		return fmt.Errorf("不支持的外观模式：%s", mode)
	}

	a.cfgMu.Lock()
	a.cfg.Appearance = mode
	cfgSnap := a.cfg
	a.cfgMu.Unlock()

	if err := config.Save(a.dataDir, cfgSnap); err != nil {
		return fmt.Errorf("保存外观配置失败：%v", err)
	}
	if a.panel != nil {
		a.panel.SetAppearance(mode)
	}
	for _, d := range a.detachedSnapshot() {
		if d.view != nil {
			d.view.SetAppearance(mode)
		}
	}
	return nil
}

func (a *atoolsApp) postMain(fn func()) {
	mygo.App.WhenReady(fn)
}

func (a *atoolsApp) tryStartDoubleCtrl() {
	if a.activeShortcut != "" || a.listener == nil || a.listener.Active() {
		return
	}
	err := a.listener.Start()
	if err != nil && !errors.Is(err, hotkey.ErrUnsupported) {
		log.Printf("start double-ctrl listener: %v", err)
	}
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

func (a *atoolsApp) copyImage(pngData []byte) error {
	if err := a.coord.WriteImageBytes(pngData); err != nil {
		log.Printf("write image to clipboard: %v", err)
		return err
	}
	return nil
}

func (a *atoolsApp) dialogParent() *mygo.Window {
	if w := mygo.FocusedWindow(); w != nil && !w.IsDestroyed() && w.IsVisible() {
		return w
	}
	if a.win != nil && !a.win.IsDestroyed() && a.win.IsVisible() {
		return a.win
	}
	return nil
}

func (a *atoolsApp) saveImage(title, defaultName string, data []byte, done func(string, error)) {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(defaultName)), ".")
	var filters []mygo.FileFilter
	if ext != "" {
		filters = []mygo.FileFilter{{Name: strings.ToUpper(ext), Extensions: []string{ext}}}
	}
	parent := a.dialogParent()
	a.dialogOpen.Add(1)
	go func() {
		defer a.dialogOpen.Add(-1)
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      parent,
			Title:       title,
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
	a.openImages("选择要压缩的图片", true, []string{"png", "jpg", "jpeg", "gif"}, done)
}

func (a *atoolsApp) openImages(title string, multiple bool, extensions []string, done func([]string, error)) {
	parent := a.dialogParent()
	a.dialogOpen.Add(1)
	go func() {
		defer a.dialogOpen.Add(-1)
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   parent,
			Title:    title,
			Multiple: multiple,
			Filters: []mygo.FileFilter{
				{Name: "图片文件", Extensions: extensions},
			},
		})
		if done != nil {
			a.postMain(func() { done(paths, err) })
		}
	}()
}

func (a *atoolsApp) imagePicker(extensions ...string) func(func([]string, error)) {
	return func(done func([]string, error)) {
		parent := a.dialogParent()
		a.dialogOpen.Add(1)
		go func() {
			defer a.dialogOpen.Add(-1)
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent:   parent,
				Title:    "选择图片",
				Multiple: true,
				Filters: []mygo.FileFilter{
					{Name: "图片文件", Extensions: extensions},
				},
			})
			if done != nil {
				a.postMain(func() { done(paths, err) })
			}
		}()
	}
}

func (a *atoolsApp) pickSaveDirectory(done func(string, error)) {
	parent := a.dialogParent()
	a.dialogOpen.Add(1)
	go func() {
		defer a.dialogOpen.Add(-1)
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            parent,
			Title:             "选择保存副本的目录",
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

func (a *atoolsApp) recordSuggestionUsage(key string) {
	if a.usageStore == nil {
		return
	}
	if err := a.usageStore.Record(key); err != nil {
		log.Printf("record suggestion usage %s: %v", key, err)
	}
}

func (a *atoolsApp) setPluginEnabled(featureID string, enabled bool) []string {
	if a.launcher != nil && featureID == launcherfeature.FeatureID && enabled {
		a.launcher.Refresh()
	}
	a.cfgMu.Lock()
	list := a.cfg.EnabledList()
	if enabled {
		if !slices.Contains(list, featureID) {
			list = append(list, featureID)
		}
	} else {
		list = slices.DeleteFunc(list, func(id string) bool { return id == featureID })
	}
	a.cfg.SetEnabledList(list)
	cfgSnap := a.cfg
	enabledOut := a.cfg.EnabledList()
	a.cfgMu.Unlock()
	if err := config.Save(a.dataDir, cfgSnap); err != nil {
		log.Printf("save enabled plugins: %v", err)
	}
	return enabledOut
}

func (a *atoolsApp) show() {
	w := a.ensureWindow()
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	ww, wh := w.Size()
	if ww > d.WorkArea.Width || wh > d.WorkArea.Height {
		ww = max(appview.PanelMinWidth, min(ww, d.WorkArea.Width))
		wh = max(appview.PanelMinHeight, min(wh, d.WorkArea.Height))
		w.SetSize(ww, wh)
	}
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
	if a.compressor != nil {
		a.compressor.CancelBatch()
	}
	if a.translate != nil {
		a.translate.StopSpeech()
	}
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
		Icon:           trayicon.PNG(32),
		IconIsTemplate: true,
		ToolTip:        fmt.Sprintf("%s（%s）", appName, a.currentTriggerLabel()),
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

	items := []*mygo.MenuItem{
		{
			Label: "打开 ATools",
			Click: func(*mygo.MenuItem, *mygo.Window) { a.show() },
		},
		{
			Label: "设置",
			Click: func(*mygo.MenuItem, *mygo.Window) { a.openSettings() },
		},
	}

	items = append(items,
		mygo.Separator(),
		&mygo.MenuItem{
			Label:    fmt.Sprintf("%s %s", appName, version.Current),
			Disabled: true,
		},
		&mygo.MenuItem{Label: "检查更新…", Click: func(*mygo.MenuItem, *mygo.Window) {
			if a.updates != nil {
				a.updates.Check()
			}
		}},
		mygo.Separator(),
		&mygo.MenuItem{Label: "重启", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Relaunch() }},
		// 不用 RoleQuit：系统角色会在标签前画一个退出图标，这里只需要纯文字。
		&mygo.MenuItem{
			Label:       "退出",
			Accelerator: "Cmd+Q",
			Click:       func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() },
		},
	)

	a.tray.SetMenu(mygo.NewMenu(items))
}

// openSettings shows the panel and enters the built-in settings page.
func (a *atoolsApp) openSettings() {
	a.show()
	if a.panel != nil {
		a.panel.OpenFeature(settingsfeature.FeatureID)
	}
}
