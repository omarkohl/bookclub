package i18n

import "testing"

// Every language must have every English key, so no email mixes languages.
func TestAllLanguagesComplete(t *testing.T) {
	for _, lang := range Languages {
		for key := range messages["en"] {
			if _, ok := messages[lang][key]; !ok {
				t.Errorf("%s lacks %q", lang, key)
			}
		}
		if len(messages[lang]) != len(messages["en"]) {
			t.Errorf("%s has keys that English lacks", lang)
		}
	}
}
