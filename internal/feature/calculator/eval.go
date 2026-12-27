package calculatorfeature

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/expr-lang/expr"
)

var (
	number    = regexp.MustCompile(`(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:e[+-]?[0-9]+)?%?`)
	invalid   = regexp.MustCompile(`[^a-z0-9()+*/.^% \t-]|[.][.]|//|/[*]|[*]/`)
	symbols   = strings.NewReplacer("×", "*", "÷", "/", "−", "-", "π", "pi", "％", "%")
	errSyntax = errors.New("请检查算式和括号")
)

func calculate(input string, last *float64) (float64, error) {
	if len(input) > 512 {
		return 0, errors.New("算式过长")
	}
	source := symbols.Replace(strings.ToLower(input))
	if invalid.MatchString(source) {
		return 0, errSyntax
	}
	source = number.ReplaceAllStringFunc(source, func(token string) string {
		literal, percent := strings.CutSuffix(token, "%")
		if !strings.ContainsAny(literal, ".e") {
			literal += ".0"
		}
		if percent {
			return "(" + literal + "/100.0)"
		}
		return literal
	})
	if strings.Contains(source, "%") {
		return 0, errSyntax
	}
	env := map[string]any{"pi": math.Pi, "e": math.E,
		"sin": math.Sin, "cos": math.Cos, "tan": math.Tan, "sqrt": math.Sqrt,
		"abs": math.Abs, "ln": math.Log, "log": math.Log10, "round": math.Round,
	}
	if last != nil {
		env["ans"] = *last
	} else if strings.Contains(source, "ans") {
		return 0, errors.New("还没有上一条结果")
	}
	program, err := expr.Compile(source, expr.Env(env), expr.DisableAllBuiltins(), expr.AsFloat64(), expr.MaxNodes(256))
	if err != nil {
		return 0, errSyntax
	}
	result, err := expr.Run(program, env)
	value, ok := result.(float64)
	if err != nil || !ok {
		return 0, errSyntax
	}
	if math.IsInf(value, 0) || math.IsNaN(value) {
		return 0, errors.New("请检查除数、函数范围或数值大小")
	}
	return value, nil
}

func format(value float64) string {
	if value == 0 {
		return "0"
	}
	text := strconv.FormatFloat(math.Abs(value), 'g', 15, 64)
	if !strings.Contains(text, "e") {
		integer, _, _ := strings.Cut(text, ".")
		for pos := len(integer) - 3; pos > 0; pos -= 3 {
			text = text[:pos] + "," + text[pos:]
		}
	}
	if value < 0 {
		return "-" + text
	}
	return text
}
