package i18n

import (
	"reflect"
	"testing"
)

func TestForPicksPrimaryLanguage(t *testing.T) {
	cases := []struct {
		name   string
		langID uint16
		want   *Text
	}{
		{"fr-FR", 0x040C, &french},
		{"fr-LU", 0x140C, &french},
		{"fr-BE", 0x080C, &french},
		{"en-US", 0x0409, &english},
		{"de-DE falls back to English", 0x0407, &english},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := For(c.langID); got != c.want {
				t.Fatalf("For(%#04x) returned the wrong language", c.langID)
			}
		})
	}
}

// A text left empty in one language would show a blank label.
func TestEveryTextIsTranslated(t *testing.T) {
	for name, text := range map[string]Text{"english": english, "french": french} {
		v := reflect.ValueOf(text)
		for i := range v.NumField() {
			if v.Field(i).String() == "" {
				t.Errorf("%s: %s is empty", name, v.Type().Field(i).Name)
			}
		}
	}
}
