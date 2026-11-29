// Package i18n provides the translations of the messages shown to the user.
//
// T is a pure function: the caller resolves the language once with ResolveLang
// and passes it in, so the package keeps no mutable global state.
package i18n

import "strings"

// DefaultLang is used when neither the flag nor the environment names a
// supported language.
const DefaultLang = "en"

// dictionaries holds one map per supported language. Its keys are the
// supported languages.
var dictionaries = map[string]map[string]string{
	"en": en,
	"es": es,
}

// T returns key translated into lang, with params substituted into the {name}
// placeholders. If lang does not define key, the English text is used; if
// English does not define it either, T returns key itself. T never fails.
func T(lang, key string, params map[string]string) string {
	return translate(dictionaries, lang, key, params)
}

// Supported reports whether lang has a dictionary.
func Supported(lang string) bool {
	_, ok := dictionaries[lang]
	return ok
}

// ResolveLang returns the first supported language among flag and env, in that
// order, or DefaultLang when neither is supported. The caller reads TRAMA_LANG
// and passes it as env.
func ResolveLang(flag, env string) string {
	for _, candidate := range []string{flag, env} {
		if Supported(candidate) {
			return candidate
		}
	}
	return DefaultLang
}

// translate is the implementation of T over an explicit set of dictionaries.
func translate(dicts map[string]map[string]string, lang, key string, params map[string]string) string {
	if text, ok := dicts[lang][key]; ok {
		return substitute(text, params)
	}
	if text, ok := dicts[DefaultLang][key]; ok {
		return substitute(text, params)
	}
	return key
}

// substitute replaces the {name} placeholders found in text with their value.
// A placeholder without a value stays literal, and values are not re-scanned.
func substitute(text string, params map[string]string) string {
	if len(params) == 0 {
		return text
	}

	var b strings.Builder
	for i := 0; i < len(text); {
		if text[i] == '{' {
			if end := strings.IndexByte(text[i+1:], '}'); end >= 0 {
				name := text[i+1 : i+1+end]
				if value, ok := params[name]; ok {
					b.WriteString(value)
					i += end + 2
					continue
				}
			}
		}
		b.WriteByte(text[i])
		i++
	}
	return b.String()
}
