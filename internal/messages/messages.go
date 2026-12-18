package messages

import "strings"

type Text struct {
	Installed   string
	Uninstalled string
	Failed      string
	PressEnter  string
	Usage       string
}

var english = Text{
	Installed:   "The Callback helper is installed. Go back to Callback: it will find the helper on its own.",
	Uninstalled: "The Callback helper is removed.",
	Failed:      "Something went wrong:",
	PressEnter:  "Press Enter to close this window.",
	Usage:       "usage: callback-mail [install | uninstall | version]",
}

var texts = map[string]Text{
	"en": english,
	"ru": {
		Installed:   "Помощник Callback установлен. Вернитесь в Callback: он найдёт помощника сам.",
		Uninstalled: "Помощник Callback удалён.",
		Failed:      "Не получилось:",
		PressEnter:  "Нажмите Enter, чтобы закрыть окно.",
		Usage:       "запуск: callback-mail [install | uninstall | version]",
	},
}

func For(locales ...string) Text {
	for _, l := range locales {
		if t, ok := texts[language(l)]; ok {
			return t
		}
	}
	return english
}

func Current() Text {
	return For(systemLocales()...)
}

func language(locale string) string {
	locale = strings.ToLower(strings.TrimSpace(locale))
	if i := strings.IndexAny(locale, "_-.@"); i >= 0 {
		locale = locale[:i]
	}
	return locale
}
