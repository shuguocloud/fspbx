package i18n

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"fspbx/pkg/constants"

	goi18n "github.com/shuguocloud/go-i18n/i18n"
	"github.com/shuguocloud/go-zero/core/logx"
)

var T goi18n.TranslateFunc
var TDefault goi18n.TranslateFunc
var locales = make(map[string]string)

// TranslationsPreInit 从 i18n 目录加载翻译文件，默认装载英文。
func TranslationsPreInit() error {
	if T != nil {
		return nil
	}

	// 即使加载失败也先给 T 兜底，避免退出流程空指针，未翻译的 ID 好过 panic。
	T = TfuncWithFallback(constants.DEFAULT_LOCALE)
	TDefault = TfuncWithFallback(constants.DEFAULT_LOCALE)

	return InitTranslationsWithDir("i18n")
}

func InitTranslations(locale string) error {
	var err error
	T, err = GetTranslationsBySystemLocale(locale)

	return err
}

func InitTranslationsWithDir(dir string) error {
	i18nDirectory, found := findDirRelBinary(dir)
	if !found {
		return fmt.Errorf("unable to find i18n directory at %q", dir)
	}

	files, err := os.ReadDir(i18nDirectory)
	if err != nil {
		return err
	}
	for _, f := range files {
		if filepath.Ext(f.Name()) != ".json" {
			continue
		}
		filename := f.Name()
		locales[strings.Split(filename, ".")[0]] = filepath.Join(i18nDirectory, filename)

		if err := goi18n.LoadTranslationFile(filepath.Join(i18nDirectory, filename)); err != nil {
			return err
		}
	}

	return nil
}

func GetTranslationsBySystemLocale(locale string) (goi18n.TranslateFunc, error) {
	if _, ok := locales[locale]; !ok {
		logx.Infof("Failed to load system translations for locale %s, attempting to fall back to default locale %s", locale, constants.DEFAULT_LOCALE)
		locale = constants.DEFAULT_LOCALE
	}

	if locales[locale] == "" {
		return nil, fmt.Errorf("failed to load system translations for '%v'", constants.DEFAULT_LOCALE)
	}

	translations := TfuncWithFallback(locale)
	if translations == nil {
		return nil, fmt.Errorf("failed to load system translations")
	}

	logx.Infof("Loaded system translations for locale %s from locale %s", locale, locales[locale])

	return translations, nil
}

func GetUserTranslations(locale string) goi18n.TranslateFunc {
	if _, ok := locales[locale]; !ok {
		locale = constants.DEFAULT_LOCALE
	}

	return TfuncWithFallback(locale)
}

func GetTranslationsAndLocale(w http.ResponseWriter, r *http.Request) (goi18n.TranslateFunc, string) {
	// 兼容 pt_BR / zn_CN 这类完整 locale
	headerLocaleFull := strings.Split(r.Header.Get("Accept-Language"), ",")[0]
	// 兼容 en / es 这类短 locale
	headerLocale := strings.Split(strings.Split(r.Header.Get("Accept-Language"), ",")[0], "-")[0]
	defaultLocale := constants.DEFAULT_LOCALE
	if locales[headerLocaleFull] != "" {
		return TfuncWithFallback(headerLocaleFull), headerLocaleFull
	} else if locales[headerLocale] != "" {
		return TfuncWithFallback(headerLocale), headerLocale
	} else if locales[defaultLocale] != "" {
		return TfuncWithFallback(defaultLocale), headerLocale
	}

	return TfuncWithFallback(constants.DEFAULT_LOCALE), constants.DEFAULT_LOCALE
}

func GetSupportedLocales() map[string]string {
	return locales
}

func TfuncWithFallback(pref string) goi18n.TranslateFunc {
	t, _ := goi18n.Tfunc(pref)

	return func(translationID string, args ...interface{}) string {
		if translated := t(translationID, args...); translated != translationID {
			return translated
		}

		t, _ := goi18n.Tfunc(constants.DEFAULT_LOCALE)

		return t(translationID, args...)
	}
}

// findDirRelBinary 优先按工作目录查找，其次按可执行文件所在目录向上查找。
func findDirRelBinary(dir string) (string, bool) {
	if wd, err := os.Getwd(); err == nil {
		if target := filepath.Join(wd, dir); isDir(target) {
			return target, true
		}
	}

	exePath, err := os.Executable()
	if err != nil {
		return "", false
	}

	for i := 0; i < 5; i++ {
		exePath = filepath.Dir(exePath)
		if target := filepath.Join(exePath, dir); isDir(target) {
			return target, true
		}
	}

	return "", false
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}

	return info.IsDir()
}
