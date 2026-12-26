package randomfeature

import (
	"strconv"
	"testing"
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
