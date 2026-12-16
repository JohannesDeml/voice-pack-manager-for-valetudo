package catalog

// English names for the catalog's voices, which it only names in their own
// language (often Chinese). Unknown voices keep the catalog's title.
var (
	languageNames = map[string]string{
		"de": "German", "en": "English", "es": "Spanish", "fr": "French", "it": "Italian",
		"ja": "Japanese", "ko": "Korean", "ru": "Russian", "uk": "Ukrainian", "pl": "Polish",
		"pt": "Portuguese", "nl": "Dutch", "tr": "Turkish", "cs": "Czech", "zh": "Chinese",
	}
	// By catalog id.
	voiceNames = map[int]string{
		1:    "Mandarin Chinese",
		2:    "Taiwanese Mandarin",
		107:  "Inter Milan (Chinese)",
		1000: "Taiwanese Hokkien",
		1001: "Cantonese",
		1002: "Announcer (Chinese, male)",
		1003: "Imperial consort (Chinese)",
		1004: "Cartoon kid (Chinese)",
		1005: "Robot (Chinese)",
		1006: "Cute girl (Chinese)",
		1007: "Daji (Chinese)",
		1008: "Hokkien",
		1009: "Jiang Xiaoyu (Chinese)",
		1010: "Special forces (Chinese)",
		1011: "Space battleship (Chinese)",
		3001: "Xiao Zhan (Chinese)",
	}
)

// englishName returns the English name for an entry, or "" if unknown.
func englishName(id int, language string) string {
	if n, ok := voiceNames[id]; ok {
		return n
	}
	return languageNames[language]
}
