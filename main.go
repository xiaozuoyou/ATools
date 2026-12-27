package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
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
	calculatorfeature "atools/internal/feature/calculator"
	clipboardfeature "atools/internal/feature/clipboard"
	cropfeature "atools/internal/feature/crop"
	imgcompressfeature "atools/internal/feature/imgcompress"
	imgconvertfeature "atools/internal/feature/imgconvert"
	imgresizefeature "atools/internal/feature/imgresize"
	launcherfeature "atools/internal/feature/launcher"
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
	"atools/internal/theme"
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

type atoolsApp struct {
	dataDir     string
	cfgMu       sync.RWMutex
	cfg         config.Config
	store       *history.Store
	recentStore *recent.Store
	coord       *clipboard.Coordinator
	registry    *feature.Registry
	launcher    *launcherfeature.Feature
	panel       *appview.Panel
	win         *mygo.Window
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

	a.registry = feature.NewRegistry()
	a.registry.SetMarketVersion(version.Current)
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
	a.registry.Register(randomfeature.New(a.copyToolText))
	if runtime.GOOS == "darwin" {
		a.launcher = launcherfeature.New(a.openPath, func() { a.postMain(func() { a.panel.Refresh() }) })
		a.registry.Register(a.launcher)
	}
	a.registry.Register(imgcompressfeature.NewWithOptions(imgcompressfeature.Options{
		CopyImage: a.copyImage,
		PickFiles: a.imagePicker("png", "jpg", "jpeg", "gif"),
		SaveFile: func(name string, data []byte, done func(string, error)) {
			a.saveImage("另存为压缩后的图片", name, data, done)
		},
		PickDirectory: a.pickSaveDirectory,
	}))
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
	a.registry.Register(translatefeature.NewWithOptions(translatefeature.Options{
		CopyText:         a.copyToolText,
		GetProxySettings: a.getProxySettings,
	}))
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
		Registry:            a.registry,
		TriggerHint:         a.currentTriggerLabel(),
		InitialRecent:       initialRecent,
		InitialEnabled:      cfg.EnabledList(),
		InitialAppearance:   cfg.Appearance,
		OnReadClipboard:     func() *appview.ClipboardSnapshot { return wake.Read(a.readClipboard) },
		OnRecordRecent:      a.recordRecentFeature,
		OnSetPluginEnabled:  a.setPluginEnabled,
		OnHide:              a.hide,
		OnQuit:              mygo.App.Quit,
		OnRequestPermission: a.requestInputPermission,
		OnRecheckPermission: a.tryStartDoubleCtrl,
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

	// If double-Ctrl permission is missing on a user-initiated launch, open the
	// panel so the user immediately sees the permission guide instead of silent failure.
	if a.isPermissionNeeded() && !mygo.App.WasOpenedAtLogin() {
		a.show()
	}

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
	a.unregisterActiveShortcut()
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
				a.setPermissionNeeded(false)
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
		a.setPermissionNeeded(false)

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
	return nil
}

func (a *atoolsApp) postMain(fn func()) {
	mygo.App.WhenReady(fn)
}

func (a *atoolsApp) tryStartDoubleCtrl() {
	if a.activeShortcut != "" {
		a.setPermissionNeeded(false)
		return
	}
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

func (a *atoolsApp) copyImage(pngData []byte) error {
	if err := a.coord.WriteImageBytes(pngData); err != nil {
		log.Printf("write image to clipboard: %v", err)
		return err
	}
	return nil
}

func (a *atoolsApp) saveImage(title, defaultName string, data []byte, done func(string, error)) {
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
	parent := a.win
	a.dialogOpen.Store(true)
	go func() {
		defer a.dialogOpen.Store(false)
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
		parent := a.win
		a.dialogOpen.Store(true)
		go func() {
			defer a.dialogOpen.Store(false)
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
	parent := a.win
	a.dialogOpen.Store(true)
	go func() {
		defer a.dialogOpen.Store(false)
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

	permNeeded := a.isPermissionNeeded()
	triggerLabel := a.currentTriggerLabel()
	openLabel := fmt.Sprintf("打开 ATools（%s）", triggerLabel)
	if permNeeded {
		openLabel = fmt.Sprintf("打开 ATools（%s 需授权）", triggerLabel)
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
			Checked: a.openAtLoginGet != nil && a.openAtLoginGet(),
			Click: func(it *mygo.MenuItem, _ *mygo.Window) {
				if err := a.setOpenAtLogin(it.Checked); err != nil {
					log.Printf("set open at login: %v", err)
				}
			},
		},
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
		&mygo.MenuItem{Label: "退出 ATools", Role: mygo.RoleQuit},
	)

	a.tray.SetMenu(mygo.NewMenu(items))
}

// trayIconPNG draws an anti-aliased 32x32 "A" glyph matching the app icon (black template for macOS).
func trayIconPNG() []byte {
	const size = 32
	const ss = 4 // 每像素 4×4 超采样做抗锯齿

	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ink := color.NRGBA{R: 79, G: 124, B: 255, A: 255}
	if runtime.GOOS == "darwin" {
		ink = color.NRGBA{A: 255}
	}

	// 与 App 图标一致的 A：两条斜边 + 横杠（圆头线段，坐标与线宽单位为像素）
	segs := [][5]float64{
		{16, 6, 8.55, 26, 3.9},
		{16, 6, 23.45, 26, 3.9},
		{12.3, 20, 19.7, 20, 3.5},
	}
	hit := func(px, py float64) bool {
		for _, s := range segs {
			dx, dy := s[2]-s[0], s[3]-s[1]
			t := ((px-s[0])*dx + (py-s[1])*dy) / (dx*dx + dy*dy)
			t = math.Max(0, math.Min(1, t))
			if math.Hypot(px-(s[0]+t*dx), py-(s[1]+t*dy)) <= s[4]/2 {
				return true
			}
		}
		return false
	}

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			covered := 0
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					if hit(float64(x)+(float64(sx)+0.5)/ss, float64(y)+(float64(sy)+0.5)/ss) {
						covered++
					}
				}
			}
			if covered == 0 {
				continue
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: ink.R, G: ink.G, B: ink.B,
				A: uint8(covered * 255 / (ss * ss)),
			})
		}
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
