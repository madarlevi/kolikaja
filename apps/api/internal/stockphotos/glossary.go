// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// The built-in Hungarian–English food glossary (docs/DECISIONS.md T-74). Photo services index
// English words, so dish names are translated before the automatic search. Translate handles
// fixed phrases, compounds (zöldség|krém|leves), the "-s" adjective ending (túrós → túró), the
// "-val/-vel" ending (burgonyával → with potatoes) and words that carry no meaning for a photo
// (brand names, "mini"). A translation needs its head word (the last one): an unknown head means
// no translation rather than a misleading one.

// phrases are fixed expressions of two or three words (matched before single words).
var phrases = map[string]string{
	"teljes kiőrlésű":        "whole wheat",
	"teljes kiőrlésu":        "whole wheat",
	"bolognai spagetti":      "spaghetti bolognese",
	"spagetti bolognai":      "spaghetti bolognese",
	"carbonara spagetti":     "spaghetti carbonara",
	"rakott tészta":          "pasta bake",
	"rakott krumpli":         "layered potato casserole",
	"rakott burgonya":        "layered potato casserole",
	"rakott káposzta":        "layered cabbage casserole",
	"töltött káposzta":       "stuffed cabbage",
	"töltött paprika":        "stuffed peppers",
	"debreceni kolbász":      "debrecener sausage",
	"gyümölcs tea":           "fruit tea",
	"gabona pehely":          "cereal",
	"túró rudi":              "curd snack bar",
	"bécsi szelet":           "wiener schnitzel",
	"rántott hús":            "schnitzel",
	"rántott szelet":         "schnitzel",
	"sült krumpli":           "french fries",
	"sült burgonya":          "french fries",
	"hasáb burgonya":         "french fries",
	"petrezselymes burgonya": "parsley potatoes",
	"petrezselymes krumpli":  "parsley potatoes",
	"paprikás krumpli":       "paprika potato stew",
	"paprikás burgonya":      "paprika potato stew",
	"tört burgonya":          "mashed potatoes",
	"krumpli püré":           "mashed potatoes",
	"brassói aprópecsenye":   "pork and potato stir fry",
	"tejbe rizs":             "rice pudding",
	"tejberizs":              "rice pudding",
	"rizi bizi":              "rice with peas",
	"hot dog":                "hot dog",
	"sárgaborsó főzelék":     "yellow split pea stew",
	"görög saláta":           "greek salad",
	"cézár saláta":           "caesar salad",
	"francia saláta":         "olivier salad",
	"orosz hússaláta":        "olivier salad",
	"lencse főzelék":         "lentil stew",
	"tarhonyás hús":          "pork with egg barley",
	"sajtos tészta":          "pasta with cheese",
	"mákos tészta":           "pasta with poppy seeds",
	"diós tészta":            "pasta with walnuts",
	"lekváros palacsinta":    "jam crepes",
	"somlói galuska":         "somloi sponge cake",
	"rakott zöldbab":         "green bean casserole",
	"kakaós csiga":           "cocoa roll",
	"főtt tojás":             "boiled egg",
}

// words maps single Hungarian words to English; an empty value drops the word.
var words = map[string]string{
	// Words without meaning for a photo.
	"mini": "", "suli": "", "kópé": "", "pöttyös": "", "házias": "", "módra": "", "módon": "", "szerint": "",
	"a": "", "az": "", "à": "", "la": "", "db": "", "adag": "", "fél": "", "dupla": "", "extra": "", "menü": "",
	"és": "and", "vagy": "or",

	// Bread and bakery.
	"zsemle": "bread roll", "zsömle": "bread roll", "kifli": "crescent roll", "kenyér": "bread", "kenyer": "bread",
	"pirítós": "toast", "bagett": "baguette", "kalács": "brioche loaf", "briós": "brioche", "perec": "pretzel",
	"pogácsa": "scone", "croissant": "croissant", "csiga": "pastry roll",
	"lángos": "langos fried dough", "pizza": "pizza", "tortilla": "tortilla", "wrap": "wrap", "szendvics": "sandwich",
	"melegszendvics": "toasted sandwich", "hamburger": "hamburger", "bundáskenyér": "french toast",
	"császárzsemle": "kaiser roll", "kalácsos": "brioche", "puffancs": "puff pastry", "rétes": "strudel",
	"pite": "pie", "piskóta": "sponge cake", "torta": "cake", "sütemény": "pastry", "süti": "cookie",
	"keksz": "biscuit", "muffin": "muffin", "fánk": "doughnut", "palacsinta": "crepes", "gofri": "waffle",
	"kakaós": "cocoa", "zabpehely": "oatmeal", "müzli": "muesli", "müzliszelet": "muesli bar", "zabkása": "porridge",
	"zabrudi": "oat bar", "kukoricapehely": "corn flakes", "pehely": "flakes", "gabonapehely": "cereal",
	"puffasztott": "puffed", "korpa": "bran", "rozs": "rye", "graham": "graham bread", "félbarna": "brown",
	"tönköly": "spelt", "magvas": "multigrain", "kiőrlésű": "whole grain", "zsemlemorzsa": "breadcrumbs",

	// Dairy and eggs.
	"tej": "milk", "tejes": "milk", "kakaó": "cocoa", "joghurt": "yogurt", "kefir": "kefir", "tejföl": "sour cream",
	"tejszín": "cream", "tejszínhab": "whipped cream", "vaj": "butter", "margarin": "margarine", "sajt": "cheese",
	"túró": "cottage cheese", "túrórudi": "curd snack bar", "tejszelet": "milk slice", "trappista": "cheese",
	"ementáli": "emmental", "mozzarella": "mozzarella", "parmezán": "parmesan", "feta": "feta", "camembert": "camembert",
	"krémsajt": "cream cheese", "körözött": "liptauer cheese spread", "tojás": "egg", "rántotta": "scrambled eggs",
	"omlett": "omelette", "tükörtojás": "fried egg", "tojásrántotta": "scrambled eggs",
	"puding": "pudding", "tejbegríz": "semolina pudding", "gríz": "semolina", "pudingos": "pudding",

	// Meat, fish and cold cuts.
	"hús": "meat", "sertés": "pork", "sertéshús": "pork", "disznó": "pork", "marha": "beef", "marhahús": "beef",
	"borjú": "veal", "csirke": "chicken", "csirkehús": "chicken", "pulyka": "turkey", "kacsa": "duck", "liba": "goose",
	"bárány": "lamb", "nyúl": "rabbit", "vad": "venison", "csirkemell": "chicken breast", "pulykamell": "turkey breast",
	"comb": "leg", "csirkecomb": "chicken leg", "szárny": "wings", "mell": "breast", "karaj": "pork loin",
	"tarja": "pork neck", "oldalas": "ribs", "szűzpecsenye": "pork tenderloin", "máj": "liver", "zúza": "gizzard",
	"pörkölt": "stew", "gulyás": "goulash", "paprikás": "paprika", "paprikash": "paprikash", "csirkepaprikás": "chicken paprikash",
	"fasírt": "meatballs", "fasírozott": "meatballs", "húsgombóc": "meatballs", "vagdalt": "meatloaf",
	"stefánia": "meatloaf", "szelet": "slice", "steak": "steak", "rostélyos": "steak", "sült": "roasted",
	"pecsenye": "roast", "kolbász": "sausage", "virsli": "frankfurter", "debreceni": "debrecener",
	"szalámi": "salami", "sonka": "ham", "bacon": "bacon", "szalonna": "bacon", "tepertő": "pork crackling",
	"felvágott": "cold cuts", "párizsi": "bologna sausage", "májas": "liver sausage", "hurka": "blood sausage",
	"pástétom": "pate", "májkrém": "liver pate", "hal": "fish", "halfilé": "fish fillet", "tonhal": "tuna",
	"lazac": "salmon", "harcsa": "catfish", "ponty": "carp", "hekk": "hake", "tőkehal": "cod", "rák": "shrimp",
	"garnéla": "shrimp", "halászlé": "fish soup", "hússaláta": "meat salad", "gyros": "gyros", "kebab": "kebab",
	"nugget": "nuggets", "rántotthús": "schnitzel", "cordon": "cordon bleu", "bleu": "", "ragu": "ragout",
	"aprópecsenye": "stir fry", "tokány": "stew", "lecsó": "lecso pepper stew", "chili": "chili", "carne": "",
	"bolognai": "bolognese", "milánói": "milanese", "carbonara": "carbonara", "bécsi": "viennese",

	// Vegetables and side dishes.
	"zöldség": "vegetable", "zöldségek": "vegetables", "burgonya": "potatoes", "krumpli": "potatoes",
	"püré": "puree", "krokett": "croquettes", "rizs": "rice", "rizzsel": "rice", "bulgur": "bulgur", "kuszkusz": "couscous",
	"köles": "millet", "quinoa": "quinoa", "hajdina": "buckwheat", "tarhonya": "egg barley", "galuska": "dumplings",
	"nokedli": "dumplings", "tészta": "pasta", "spagetti": "spaghetti", "makaróni": "macaroni", "penne": "penne",
	"lasagne": "lasagna", "lazanya": "lasagna", "metélt": "noodles", "gnocchi": "gnocchi", "gombóc": "dumplings",
	"derelye": "jam pockets", "főzelék": "stew", "káposzta": "cabbage", "savanyúkáposzta": "sauerkraut",
	"kelkáposzta": "savoy cabbage", "lilakáposzta": "red cabbage", "karfiol": "cauliflower", "brokkoli": "broccoli",
	"répa": "carrot", "sárgarépa": "carrot", "fehérrépa": "parsnip", "cékla": "beetroot", "zeller": "celery",
	"karalábé": "kohlrabi", "spenót": "spinach", "sóska": "sorrel", "tök": "squash", "cukkini": "zucchini",
	"padlizsán": "eggplant", "paprika": "bell pepper", "zöldpaprika": "green pepper", "kaliforniai": "bell",
	"paradicsom": "tomato", "uborka": "cucumber", "savanyúság": "pickles", "csalamádé": "pickled vegetables",
	"hagyma": "onion", "lilahagyma": "red onion", "fokhagyma": "garlic", "gomba": "mushroom", "csiperke": "mushroom",
	"borsó": "peas", "zöldborsó": "peas", "sárgaborsó": "yellow split pea", "bab": "beans", "zöldbab": "green beans",
	"lencse": "lentils", "csicseriborsó": "chickpeas", "kukorica": "corn", "csemegekukorica": "sweet corn",
	"saláta": "salad", "fejes": "lettuce", "jégsaláta": "iceberg lettuce", "rukkola": "arugula", "retek": "radish",
	"spárga": "asparagus", "olívabogyó": "olives", "avokádó": "avocado", "édesburgonya": "sweet potato",
	"hasábburgonya": "french fries", "steakburgonya": "potato wedges", "héjában": "jacket", "petrezselyem": "parsley",
	"kapor": "dill", "bazsalikom": "basil", "zöldfűszer": "herbs",

	// Soups and sauces.
	"leves": "soup", "levesgyöngy": "soup croutons", "krémleves": "cream soup", "erőleves": "consomme",
	"húsleves": "chicken soup", "raguleves": "ragout soup", "gyümölcsleves": "fruit soup", "lebbencs": "pasta soup",
	"betyár": "", "jókai": "bean soup", "frankfurti": "frankfurt", "palóc": "", "újházi": "chicken soup",
	"mártás": "sauce", "szósz": "sauce", "tartár": "tartar", "tartármártás": "tartar sauce", "ketchup": "ketchup",
	"majonéz": "mayonnaise", "mustár": "mustard", "torma": "horseradish", "pesto": "pesto", "dzsem": "jam",
	"lekvár": "jam", "íz": "jam", "méz": "honey", "mogyorókrém": "hazelnut spread", "nutella": "hazelnut spread",
	"öntet": "dressing", "krém": "cream", "pörköltszaft": "gravy", "szaft": "gravy", "vajas": "butter",

	// Fruit, nuts and sweets.
	"gyümölcs": "fruit", "alma": "apple", "körte": "pear", "banán": "banana", "narancs": "orange",
	"mandarin": "tangerine", "citrom": "lemon", "grapefruit": "grapefruit", "szőlő": "grapes", "eper": "strawberry",
	"málna": "raspberry", "áfonya": "blueberry", "meggy": "sour cherry", "cseresznye": "cherry", "szilva": "plum",
	"barack": "peach", "őszibarack": "peach", "sárgabarack": "apricot", "kajszi": "apricot", "dinnye": "melon",
	"görögdinnye": "watermelon", "sárgadinnye": "cantaloupe", "ananász": "pineapple", "kiwi": "kiwi", "mangó": "mango",
	"gyümölcssaláta": "fruit salad", "kompót": "compote", "mazsola": "raisins", "dió": "walnuts", "mogyoró": "hazelnuts",
	"mandula": "almonds", "mák": "poppy seed", "kókusz": "coconut", "gesztenye": "chestnut", "csoki": "chocolate",
	"csokoládé": "chocolate", "csokis": "chocolate", "vanília": "vanilla", "fahéj": "cinnamon", "karamell": "caramel",
	"fagylalt": "ice cream", "fagyi": "ice cream", "jégkrém": "ice cream", "zselé": "jelly", "cukor": "sugar",
	"édesség": "sweets",

	// Drinks.
	"tea": "tea", "kávé": "coffee", "tejeskávé": "coffee with milk", "kapucsínó": "cappuccino", "cappuccino": "cappuccino",
	"limonádé": "lemonade", "szörp": "fruit syrup", "üdítő": "soft drink", "gyümölcslé": "fruit juice", "lé": "juice",
	"narancslé": "orange juice", "almalé": "apple juice", "víz": "water", "ásványvíz": "mineral water",
	"turmix": "smoothie", "shake": "milkshake", "kakaóital": "chocolate milk",

	// Preparation and other adjectives.
	"rántott": "breaded", "főtt": "boiled", "párolt": "steamed", "pirított": "toasted", "füstölt": "smoked",
	"töltött": "stuffed", "rakott": "layered", "grillezett": "grilled", "grill": "grilled", "roston": "grilled",
	"sütőben": "baked", "sütött": "baked", "pácolt": "marinated", "panírozott": "breaded", "hideg": "cold",
	"meleg": "warm", "friss": "fresh", "házi": "homemade", "barna": "brown", "fehér": "white", "piros": "red",
	"zöld": "green", "sárga": "yellow", "lila": "purple", "édes": "sweet", "savanyú": "sour", "csípős": "spicy",
	"fűszeres": "spiced", "natúr": "plain", "magyaros": "hungarian", "magyar": "hungarian", "olasz": "italian",
	"görög": "greek", "francia": "french", "mexikói": "mexican", "kínai": "chinese", "indiai": "indian",
	"szegedi": "szeged", "erdélyi": "transylvanian", "zöldséges": "vegetable", "vegán": "vegan",
	"vegetáriánus": "vegetarian", "gluténmentes": "gluten free", "laktózmentes": "lactose free", "csípőstől": "",
	"kevert": "mixed", "vegyes": "mixed", "töltelékes": "filled", "krémes": "cream", "kéttál": "",
}

// adjectiveBase holds adjectives whose base is not found by removing the "-s" ending.
var adjectiveBase = map[string]string{
	"paprikás":  "paprikás",
	"majonézes": "majonéz",
	"tejfölös":  "tejföl",
	"tejszínes": "tejszín",
	"zöldséges": "zöldséges",
}

// Translate returns English search words for a Hungarian dish name, or false when the glossary
// does not know the dish.
func Translate(name string) (string, bool) {
	tokens := tokenize(name)
	if len(tokens) == 0 {
		return "", false
	}
	var main, with []string
	headKnown := false
	// The head is the last word that is not a "with" ending.
	head := -1
	for i, tok := range tokens {
		if _, ok := instrumental(tok); !ok {
			head = i
		}
	}
	for i := 0; i < len(tokens); {
		if en, n := phraseAt(tokens, i); n > 0 {
			main = append(main, en)
			headKnown = true
			i += n
			continue
		}
		tok := tokens[i]
		last := i == head
		i++
		if base, ok := instrumental(tok); ok {
			if en, ok := translateWord(base); ok && en != "" {
				with = append(with, en)
			}
			continue
		}
		en, ok := translateWord(tok)
		// A dish ending in "paprikás" is a paprikash (gombapaprikás), elsewhere it is an
		// adjective (paprikás szalámi).
		if last && strings.HasSuffix(tok, "paprikás") {
			en, ok = paprikash(tok)
		}
		// "párizsi" before a meat means the Parisian batter; at the end the cold cut.
		if tok == "párizsi" && !last {
			en, ok = "battered", true
		}
		switch {
		case !ok:
			// An unknown word is dropped, but the dish needs a known head word.
			headKnown = false
		case en == "":
			// A word without meaning keeps the previous head (for example "Suli perec").
		default:
			main = append(main, en)
			headKnown = true
		}
	}
	if !headKnown || len(main) == 0 {
		return "", false
	}
	ws := dedupe(strings.Fields(strings.Join(main, " ")))
	// Words before the head are modifiers: singular (potato stew, not potatoes stew).
	for i := range len(ws) - 1 {
		if one, ok := singular[ws[i]]; ok {
			ws[i] = one
		}
	}
	out := strings.Join(ws, " ")
	if len(with) > 0 {
		out += " with " + strings.Join(with, " and ")
	}
	if utf8.RuneCountInString(out) > 100 {
		out = strings.TrimSpace(string([]rune(out)[:100]))
	}
	return out, true
}

// singular are the modifier forms of plural glossary words.
var singular = map[string]string{
	"potatoes": "potato", "beans": "bean", "tomatoes": "tomato", "mushrooms": "mushroom", "peppers": "pepper",
	"eggs": "egg", "apples": "apple", "carrots": "carrot", "onions": "onion", "vegetables": "vegetable",
	"lentils": "lentil", "chickpeas": "chickpea", "peas": "pea", "noodles": "noodle", "nuts": "nut",
}

// paprikash translates a dish ending in "paprikás": csirkepaprikás → chicken paprikash.
func paprikash(tok string) (string, bool) {
	rest := strings.TrimSuffix(tok, "paprikás")
	if rest == "" {
		return "paprikash", true
	}
	en, ok := translateWord(rest)
	if !ok {
		return "", false
	}
	return strings.TrimSpace(en + " paprikash"), true
}

// tokenize lower-cases the name (NFC) and splits it into words; punctuation separates words.
func tokenize(name string) []string {
	s := strings.ToLower(norm.NFC.String(name))
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) })
}

// phraseAt matches a fixed phrase of three or two words at tokens[i].
func phraseAt(tokens []string, i int) (string, int) {
	for n := 3; n >= 2; n-- {
		if i+n > len(tokens) {
			continue
		}
		if en, ok := phrases[strings.Join(tokens[i:i+n], " ")]; ok {
			return en, n
		}
	}
	return "", 0
}

// translateWord translates one word: directly, as an "-s" adjective of a known word, or as a
// compound of known words.
func translateWord(tok string) (string, bool) {
	if en, ok := words[tok]; ok {
		return en, true
	}
	if base, ok := adjectiveBase[tok]; ok {
		if en, ok := words[base]; ok {
			return en, true
		}
	}
	for _, base := range adjectiveBases(tok) {
		if en, ok := words[base]; ok {
			return en, true
		}
		if en, ok := compound(base); ok {
			return en, true
		}
	}
	return compound(tok)
}

// adjectiveBases returns the possible bases of an "-s" adjective: túrós → túró,
// kukoricás → kukorica, sajtos → sajt, zöldséges → zöldség, tepertős → tepertő.
func adjectiveBases(tok string) []string {
	r := []rune(tok)
	n := len(r)
	if n < 4 || r[n-1] != 's' {
		return nil
	}
	var out []string
	stem := r[:n-1]
	out = append(out, string(stem))
	switch stem[len(stem)-1] {
	case 'á':
		out = append(out, string(stem[:len(stem)-1])+"a")
	case 'é':
		out = append(out, string(stem[:len(stem)-1])+"e")
	case 'o', 'e', 'ö', 'a':
		out = append(out, string(stem[:len(stem)-1]))
	}
	return out
}

// instrumental recognizes the "-val/-vel" ending ("with"): burgonyával → burgonya,
// sajttal → sajt, rizzsel → rizs.
func instrumental(tok string) (string, bool) {
	if v, ok := words[tok]; ok && v != "" {
		return "", false
	}
	r := []rune(tok)
	n := len(r)
	if n < 5 || (string(r[n-2:]) != "al" && string(r[n-2:]) != "el") {
		return "", false
	}
	switch r[n-3] {
	case 'v':
		stem := r[:n-3]
		switch stem[len(stem)-1] {
		case 'á':
			stem = append(append([]rune{}, stem[:len(stem)-1]...), 'a')
		case 'é':
			stem = append(append([]rune{}, stem[:len(stem)-1]...), 'e')
		}
		return string(stem), true
	default:
		// A doubled consonant: sajttal, hallal; zs, sz, cs double their first letter.
		stem := r[:n-2]
		if len(stem) >= 3 && stem[len(stem)-1] == stem[len(stem)-2] {
			return string(stem[:len(stem)-1]), true
		}
		if len(stem) >= 4 && stem[len(stem)-3] == stem[len(stem)-2] {
			return string(stem[:len(stem)-3]) + string(stem[len(stem)-2:]), true
		}
	}
	return "", false
}

// compound splits a word into known words (longest first, parts of at least three letters) and
// translates the parts: zöldségkrémleves → vegetable cream soup.
func compound(tok string) (string, bool) {
	parts, ok := split([]rune(tok), 0)
	if !ok || len(parts) < 2 {
		return "", false
	}
	var out []string
	for _, p := range parts {
		if en := words[p]; en != "" {
			out = append(out, en)
		}
	}
	if len(out) == 0 {
		return "", false
	}
	return strings.Join(out, " "), true
}

func split(r []rune, depth int) ([]string, bool) {
	if len(r) == 0 {
		return nil, true
	}
	if depth > 4 {
		return nil, false
	}
	for end := len(r); end >= 3; end-- {
		head := string(r[:end])
		if _, ok := words[head]; !ok {
			continue
		}
		if rest, ok := split(r[end:], depth+1); ok {
			return append([]string{head}, rest...), true
		}
	}
	return nil, false
}

// dedupe drops a word that repeats the one before it ("vegetable vegetable").
func dedupe(ws []string) []string {
	out := make([]string, 0, len(ws))
	for i, w := range ws {
		if i > 0 && w == ws[i-1] {
			continue
		}
		out = append(out, w)
	}
	return out
}
