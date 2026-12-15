package models

import "testing"

func TestSlugify(t *testing.T) {
	for input, expected := range map[string]string{
		"Kalendarz sezonu 2027":              "kalendarz-sezonu-2027",
		"Zażółć gęślą jaźń":                  "zazolc-gesla-jazn",
		"ŁÓDŹ – Mityng halowy!":              "lodz-mityng-halowy",
		"  --Memoriał Kamili Skolimowskiej ": "memorial-kamili-skolimowskiej",
		"Weltklasse Zürich":                  "weltklasse-zurich",
		"!!!":                                "",
	} {
		if actual := Slugify(input); actual != expected {
			t.Errorf("Slugify(%q) = %q, expected %q", input, actual, expected)
		}
	}
}
