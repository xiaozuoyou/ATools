package updates

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"

	settingsfeature "atools/internal/feature/settings"
)

var channel = "stable"

func configureChannel(name string) {
	mygo.Updater.SetPrereleases(name == "beta")
}

func Register() *settingsfeature.UpdateControls {
	configureChannel(channel)
	mygo.Use(updater.New(updater.Options{Language: "zh-CN", OfferRelaunch: true, ErrorDetail: errorDetail}))
	return &settingsfeature.UpdateControls{
		Automatic:    updater.AutomaticChecks,
		SetAutomatic: updater.SetAutomaticChecks,
		Check:        updater.CheckForUpdates,
		Status:       status,
		OnChange:     updater.OnChange,
	}
}

func errorDetail(err error) string {
	log.Printf("update: %v", err)
	return "请检查网络、安装目录权限或发布包，稍后重试。"
}

func status() string {
	if !mygo.Updater.Enabled() {
		return "当前安装位置或构建不支持更新"
	}
	if available := updater.AvailableVersion(); available != "" {
		return "发现新版本 v" + available
	}
	if checked := updater.LastCheck(); !checked.IsZero() {
		return "上次成功检查：" + checked.Local().Format("01-02 15:04")
	}
	return "尚未成功检查"
}
