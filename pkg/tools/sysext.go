package tools

import (
	"fspbx/pkg/i18n"

	"github.com/shuguocloud/go-zero/core/logx"
)

// RegisterSysLocate 初始化多语言，defaultLocate 取 en / zh-CN。
func RegisterSysLocate(defaultLocate string) {
	if err := i18n.TranslationsPreInit(); err != nil {
		logx.Errorf("Server unable to load translation files err: %v", err)
	}

	if err := i18n.InitTranslations(defaultLocate); err != nil {
		logx.Errorf("Server unable to load translation files err: %v", err)
	}
}
