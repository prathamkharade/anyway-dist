package i18n

import "testing"

func TestAllLanguagesComplete(t *testing.T) {
	for _, l := range Langs {
		for _, k := range Keys() {
			if !Has(l.Code, k) {
				t.Errorf("%s missing %q", l.Code, k)
			}
		}
		if len(dict[l.Code]) != len(dict["en"]) {
			t.Errorf("%s has %d keys, en has %d", l.Code, len(dict[l.Code]), len(dict["en"]))
		}
	}
}
