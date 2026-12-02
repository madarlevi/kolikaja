// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import "testing"

// The maintainer's real menu names (one week of a dormitory's menu).
func TestTranslateRealMenu(t *testing.T) {
	for hu, en := range map[string]string{
		"Zsemle":                       "bread roll",
		"Paprikás szalámi":             "paprika salami",
		"Uborka":                       "cucumber",
		"Minimargarin":                 "margarine",
		"Tej":                          "milk",
		"Alma":                         "apple",
		"Zöldségkrémleves":             "vegetable cream soup",
		"Levesgyöngy":                  "soup croutons",
		"Zöldséges bulguros sertéshús": "vegetable bulgur pork",
		"Tejszelet":                    "milk slice",
		"Melegszendvics":               "toasted sandwich",
		"Ketchup":                      "ketchup",
		"Teljes kiőrlésű zsemle":       "whole wheat bread roll",
		"Zöldpaprika":                  "green pepper",
		"Füstölt sonka":                "smoked ham",
		"Gyümölcs tea":                 "fruit tea",
		"Banán":                        "banana",
		"Zöldségleves":                 "vegetable soup",
		"Sült debreceni kolbász":       "roasted debrecener sausage",
		"Teljes kiőrlésű kenyér":       "whole wheat bread",
		"Sárgaborsó főzelék":           "yellow split pea stew",
		"Zabrudi":                      "oat bar",
		"Túrós rakott tészta":          "cottage cheese pasta bake",
		"korpás zsemle":                "bran bread roll",
		"Kópé felvágott":               "cold cuts",
		"Paradicsom":                   "tomato",
		"Mandarin":                     "tangerine",
		"Paradicsomleves":              "tomato soup",
		"Párizsi csirkemell":           "battered chicken breast",
		"Kukoricás rizs":               "corn rice",
		"Müzliszelet":                  "muesli bar",
		"Bolognai spagetti":            "spaghetti bolognese",
		"Császárzsemle":                "kaiser roll",
		"Sajtos párizsi":               "cheese bologna sausage",
		"Tejeskávé":                    "coffee with milk",
		"Gulyásleves":                  "goulash soup",
		"Tepertős pogácsa":             "pork crackling scone",
		"Túrórudi":                     "curd snack bar",
		"Sült csirkecomb":              "roasted chicken leg",
		"Majonézes zöldborsó":          "mayonnaise peas",
		"Félbarna kenyér":              "brown bread",
		"Briós":                        "brioche",
		"Csokis gabona pehely":         "chocolate cereal",
		"Minilekvár":                   "jam",
		"Mini vaj":                     "butter",
		"Narancs":                      "orange",
		"Hideg gyümölcsleves":          "cold fruit soup",
		"Rántott karfiol":              "breaded cauliflower",
		"Párolt rizs":                  "steamed rice",
		"Tartármártás":                 "tartar sauce",
		"Suli perec":                   "pretzel",
	} {
		got, ok := Translate(hu)
		if !ok || got != en {
			t.Errorf("Translate(%q) = %q, %v; want %q", hu, got, ok, en)
		}
	}
}

func TestTranslateEndings(t *testing.T) {
	for hu, en := range map[string]string{
		"Rántott hal burgonyával":   "breaded fish with potatoes",
		"Csirkemell sajttal":        "chicken breast with cheese",
		"Sült kolbász mustárral":    "roasted sausage with mustard",
		"Grillezett pulykamell":     "grilled turkey breast",
		"Tökfőzelék":                "squash stew",
		"Almás pite":                "apple pie",
		"Gombás tészta":             "mushroom pasta",
		"TÚRÓS  CSUSZA, tepertővel": "", // csusza is not in the glossary: no translation
		"Brassói aprópecsenye":      "pork and potato stir fry",
		"Bableves":                  "bean soup",
		"Gombapaprikás":             "mushroom paprikash",
		"Krumplifőzelék":            "potato stew",
		"Krumplis tészta":           "potato pasta",
	} {
		got, ok := Translate(hu)
		if en == "" {
			if ok {
				t.Errorf("Translate(%q) = %q, want none", hu, got)
			}
			continue
		}
		if !ok || got != en {
			t.Errorf("Translate(%q) = %q, %v; want %q", hu, got, ok, en)
		}
	}
	for _, unknown := range []string{"", "  ", "Ismeretlen étel", "Xyzzy", "123"} {
		if got, ok := Translate(unknown); ok {
			t.Errorf("Translate(%q) = %q, want none", unknown, got)
		}
	}
}
