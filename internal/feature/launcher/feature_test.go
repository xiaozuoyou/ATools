package launcherfeature

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"atools/internal/appview"
	"atools/internal/feature"
)

func bundle(t *testing.T, root, name string) string {
	t.Helper()
	path := filepath.Join(root, name+".app")
	if err := os.MkdirAll(filepath.Join(path, "Contents"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "Contents", "Info.plist"), []byte("<plist><dict/></plist>"), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func fixture(t *testing.T, root string, open func(string) error) (*Feature, chan struct{}) {
	t.Helper()
	ready := make(chan struct{}, 2)
	tool := New(open, func() { ready <- struct{}{} })
	tool.roots = []string{root}
	tool.displayName = func(path string) string {
		if filepath.Base(path) == "Calculator.app" {
			return "计算器"
		}
		return ""
	}
	tool.Refresh()
	waitScan(t, ready)
	return tool, ready
}

func waitScan(t *testing.T, ready chan struct{}) {
	t.Helper()
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("scan timeout")
	}
}

func TestSearchAndRefresh(t *testing.T) {
	root := t.TempDir()
	bundle(t, root, "Utilities/Calculator")
	bundle(t, root, "Calculator Plus")
	bundle(t, root, "A Calculator")
	tool, ready := fixture(t, root, nil)
	registry := feature.NewRegistry()
	registry.Register(tool)
	enabled := []string{FeatureID}
	input := feature.InputPayload{Kind: feature.InputText, Text: "计算"}
	if len(registry.SearchContext(input, nil)) != 0 || len(registry.Search(FeatureID, "", nil)) != 0 {
		t.Fatal("disabled launcher visible")
	}
	if got := registry.SearchContext(input, enabled); len(got) != 1 || got[0].Title != "计算器" {
		t.Fatal(got)
	}
	if got := registry.Search("", "CALCULATOR", enabled); len(got) != 3 || got[0].Title != "计算器" || got[1].Title != "Calculator Plus" || got[2].Title != "A Calculator" {
		t.Fatal(got)
	}
	for _, query := range []string{"jisuanqi", "jsq", "算器"} {
		if got := registry.Search(FeatureID, query, enabled); len(got) != 1 || got[0].Title != "计算器" {
			t.Fatal(query, got)
		}
	}
	bundle(t, root, "NewTool")
	if len(tool.Match("NewTool")) != 0 {
		t.Fatal("cache not used")
	}
	refresh := tool.MatchScoped("刷新")
	if len(refresh) != 1 || refresh[0].Execute() != nil {
		t.Fatal(refresh)
	}
	waitScan(t, ready)
	if len(tool.Match("NewTool")) != 1 {
		t.Fatal("missing after refresh")
	}
}

func TestRejectOutsideAndReplacedBundles(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	target := bundle(t, outside, "External")
	path := bundle(t, root, "Safe")
	bundle(t, path, "Helper")
	bundle(t, root, "one/two/three/Deep")
	for link, dest := range map[string]string{"Alias.app": target, "Escape": outside} {
		if err := os.Symlink(dest, filepath.Join(root, link)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "Fake.app"), 0755); err != nil {
		t.Fatal(err)
	}
	tool, _ := fixture(t, root, func(string) error { t.Fatal("unexpected open"); return nil })
	rows := tool.MatchScoped("")
	if len(rows) != 1 || rows[0].Title != "Safe" {
		t.Fatal(rows)
	}
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if rows[0].Execute() == nil {
		t.Fatal("accepted symlink")
	}
}

func TestEnterAndLaunchError(t *testing.T) {
	root := t.TempDir()
	path := bundle(t, root, "Demo")
	var opened string
	hidden := false
	tool, _ := fixture(t, root, func(candidate string) error {
		if opened == "" {
			opened = candidate
			return errors.New("denied")
		}
		return nil
	})
	registry := feature.NewRegistry()
	registry.Register(tool)
	panel := appview.NewPanel(appview.Options{Registry: registry, InitialEnabled: []string{FeatureID}, OnHide: func() { hidden = true }})
	tester := ui.NewTester(panel.View, appview.PanelWidth, appview.PanelHeight)
	if err := tester.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tester.Type("demo")
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if hidden || opened != path || !strings.Contains(strings.Join(tester.Texts(), ""), "无法打开「Demo」") {
		t.Fatal(opened, hidden, tester.Texts())
	}
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if !hidden || len(tester.Untracked()) != 0 || len(tester.StaticEffects()) != 0 {
		t.Fatal(hidden, tester.Untracked(), tester.StaticEffects())
	}
}
