package randomfeature

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
)

func TestRandomFeatureGenerators(t *testing.T) {
	var copied string
	f := New(func(s string) error {
		copied = s
		return nil
	})

	// Empty query produces 5 ready-to-copy generators.
	defaults := f.MatchScoped("")
	if len(defaults) != 5 {
		t.Fatalf("default len = %d, want 5", len(defaults))
	}
	if len(defaults[2].Title) != 36 {
		t.Fatalf("UUID len = %d (%q), want 36", len(defaults[2].Title), defaults[2].Title)
	}
	if len(defaults[3].Title) != 16 {
		t.Fatalf("password len = %d, want 16", len(defaults[3].Title))
	}

	// Range query "10-20" generates numbers within [10, 20].
	rangeRes := f.MatchScoped("10-20")
	if len(rangeRes) != 2 {
		t.Fatalf("range len = %d, want 2", len(rangeRes))
	}
	val, err := strconv.ParseInt(rangeRes[0].Title, 10, 64)
	if err != nil || val < 10 || val > 20 {
		t.Fatalf("range value = %q, want [10,20]", rangeRes[0].Title)
	}
	if err := rangeRes[0].Execute(); err != nil {
		t.Fatal(err)
	}
	if copied != rangeRes[0].Title {
		t.Fatalf("copied = %q, want %q", copied, rangeRes[0].Title)
	}

	// Custom password length and hex length.
	pwdRes := f.MatchScoped("pwd 24")
	if len(pwdRes) < 1 || len(pwdRes[0].Title) != 24 {
		t.Fatalf("pwd 24 = %+v", pwdRes)
	}
	hexRes := f.MatchScoped("hex 12")
	if len(hexRes) != 1 || len(hexRes[0].Title) != 12 {
		t.Fatalf("hex 12 = %+v", hexRes)
	}
}

func TestPasswordOptionsAndStrength(t *testing.T) {
	opts := DefaultPasswordOptions()
	opts.Length = 24
	opts.ExcludeSimilar = true
	pwd := GeneratePassword(opts)
	if len(pwd) != 24 {
		t.Fatalf("len(pwd) = %d, want 24", len(pwd))
	}
	if strings.ContainsAny(pwd, "0O1lIi") {
		t.Fatalf("password %q contains excluded similar characters", pwd)
	}
	if !strings.ContainsAny(pwd, lowerClean) || !strings.ContainsAny(pwd, upperClean) || !strings.ContainsAny(pwd, digitClean) || !strings.ContainsAny(pwd, symbolClean) {
		t.Fatalf("password %q should contain every enabled character class", pwd)
	}

	// All classes disabled falls back safely without panicking.
	fallback := GeneratePassword(PasswordOptions{Length: 10})
	if len(fallback) != 10 {
		t.Fatalf("fallback len = %d, want 10", len(fallback))
	}

	weak := EvaluateStrength(PasswordOptions{Length: 6, Digits: true})
	strong := EvaluateStrength(DefaultPasswordOptions())
	if weak.Level >= strong.Level {
		t.Fatalf("expected weak (%+v) < strong (%+v)", weak, strong)
	}
}

func TestRandomCustomViewInteractive(t *testing.T) {
	var copied []string
	f := New(func(s string) error {
		copied = append(copied, s)
		return nil
	})
	query := ui.NewSignal("")
	tt := ui.NewTester(func() {
		f.RenderView(feature.ViewHost{Query: query})
	}, 680, 380)

	// Default password mode renders controls and strength indicator.
	if !tt.HasText("随机密码") || !tt.HasText("小写 abc") || !tt.HasText("排除相似字符 (0O1lI)") || !tt.HasText("强度：") {
		t.Fatalf("missing password form elements: %q", tt.Texts())
	}

	// Copy password updates button text and invokes copyText callback.
	if err := tt.Click("复制结果"); err != nil {
		t.Fatalf("click 复制结果: %v", err)
	}
	tt.Frame()
	if len(copied) != 1 || len(copied[0]) != 16 {
		t.Fatalf("copied password = %q, want len 16", copied)
	}
	if !tt.HasText("已复制") {
		t.Fatalf("expected 已复制 feedback: %q", tt.Texts())
	}
	tt.Advance(1600 * time.Millisecond)
	if tt.HasText("已复制") {
		t.Fatalf("expected copy feedback to reset after 1.5s: %q", tt.Texts())
	}

	// Toggle off uppercase/symbols/digits -> still keeps lowercase and regenerates valid lowercase password.
	for _, label := range []string{"大写 ABC", "数字 123", "符号 !@#"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %s: %v", label, err)
		}
	}
	// Attempting to uncheck the last remaining class must keep it checked.
	if err := tt.Click("小写 abc"); err != nil {
		t.Fatalf("click 小写 abc: %v", err)
	}
	tt.Frame()
	if err := tt.Click("复制结果"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := copied[len(copied)-1]; strings.ToLower(got) != got {
		t.Fatalf("expected lowercase-only password, got %q", got)
	}

	// Switch to UUID mode, enable uppercase + no dash, copy and verify format.
	if err := tt.Click("UUID"); err != nil {
		t.Fatalf("click UUID: %v", err)
	}
	tt.Frame()
	if err := tt.Click("大写字母"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("去掉连字符"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("复制结果"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	uuidVal := copied[len(copied)-1]
	if len(uuidVal) != 32 || strings.Contains(uuidVal, "-") || strings.ToUpper(uuidVal) != uuidVal {
		t.Fatalf("unexpected uppercase no-dash UUID: %q", uuidVal)
	}

	// Switch to 随机整数 mode and test 6位码 preset.
	if err := tt.Click("随机整数"); err != nil {
		t.Fatalf("click 随机整数: %v", err)
	}
	tt.Frame()
	if err := tt.Click("6位码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("复制结果"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	n, err := strconv.Atoi(copied[len(copied)-1])
	if err != nil || n < 100000 || n > 999999 {
		t.Fatalf("expected 6-digit integer, got %q", copied[len(copied)-1])
	}

	// Switch to Hex mode and copy.
	if err := tt.Click("Hex"); err != nil {
		t.Fatalf("click Hex: %v", err)
	}
	tt.Frame()
	if err := tt.Click("复制结果"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(copied[len(copied)-1]) != 32 {
		t.Fatalf("expected 32-char hex, got %q", copied[len(copied)-1])
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}
