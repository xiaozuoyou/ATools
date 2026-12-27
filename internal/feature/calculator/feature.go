package calculatorfeature

import (
	"path/filepath"

	"atools/internal/feature"
	"atools/internal/icons"
	"atools/internal/version"
)

const FeatureID = "calculator"

type Feature struct {
	path     string
	copyText func(string) error
}

func New(dir string, copyText func(string) error) *Feature {
	return &Feature{filepath.Join(dir, "calculator.json"), copyText}
}

func (*Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID: FeatureID, Name: "计算器", Description: "计算稿纸与历史记录", Version: version.Current,
		Keywords:    []string{"计算器", "计算", "calc", "calculator", "算式", "计算稿纸"},
		Placeholder: "输入算式，回车记录 · ans 引用上一条", IconPNG: icons.PNG("calculator"),
	}
}

func (*Feature) Match(string) []feature.Result       { return nil }
func (*Feature) MatchScoped(string) []feature.Result { return nil }
