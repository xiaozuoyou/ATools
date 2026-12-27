package calculatorfeature

import (
	"math"
	"strings"
	"testing"
)

func TestCalculate(t *testing.T) {
	last := 12.0
	for input, want := range map[string]string{
		"1+2*3":                    "7",
		"(1+2)×3÷2":                "4.5",
		"2^3^2":                    "512",
		"2**4":                     "16",
		".1+0.2":                   "0.3",
		"200*15%":                  "30",
		"1/25%":                    "4",
		"cos(0)+sqrt(9)+sin(pi/2)": "5",
		"ans+1":                    "13",
		"1/3":                      "0.333333333333333",
		"1234567.89":               "1,234,567.89",
		"1e-10":                    "1e-10",
		"2^64":                     "1.84467440737096e+19",
	} {
		got, err := calculate(input, &last)
		if err != nil || format(got) != want {
			t.Errorf("%s: %v %v want %s", input, format(got), err, want)
		}
	}
	for _, input := range []string{"", "ans", "1/0", "0/0", "sqrt(-1)", "1+", "foo(1)", "sin()", "1..100000000", "1//2", "1e999", "1%2", strings.Repeat("9", 600)} {
		if v, err := calculate(input, nil); err == nil {
			t.Errorf("accepted %s: %v", input, v)
		}
	}
	if v, err := calculate("pi", nil); err != nil || v != math.Pi {
		t.Fatal(v, err)
	}
}
