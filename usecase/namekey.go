package usecase

import "strings"

// accented lists, per base letter, the lower-case letters Unicode also lets you
// write as that letter plus combining marks (Latin, Greek and Cyrillic).
// It also has the Turkish ı, whose capital is a plain I.
var accented = map[rune]string{
	'a': "àáâãäåāăąǎǟǡǻȁȃȧḁạảấầẩẫậắằẳẵặ",
	'b': "ḃḅḇ",
	'c': "çćĉċčḉ",
	'd': "ďḋḍḏḑḓ",
	'e': "èéêëēĕėęěȅȇȩḕḗḙḛḝẹẻẽếềểễệ",
	'f': "ḟ",
	'g': "ĝğġģǧǵḡ",
	'h': "ĥȟḣḥḧḩḫẖ",
	'i': "ìíîïĩīĭįǐȉȋḭḯỉịı",
	'j': "ĵǰ",
	'k': "ķǩḱḳḵ",
	'l': "ĺļľḷḹḻḽ",
	'm': "ḿṁṃ",
	'n': "ñńņňǹṅṇṉṋ",
	'o': "òóôõöōŏőơǒǫǭȍȏȫȭȯȱṍṏṑṓọỏốồổỗộớờởỡợ",
	'p': "ṕṗ",
	'r': "ŕŗřȑȓṙṛṝṟ",
	's': "śŝşšșṡṣṥṧṩ",
	't': "ţťțṫṭṯṱẗ",
	'u': "ùúûüũūŭůűųưǔǖǘǚǜȕȗṳṵṷṹṻụủứừửữự",
	'v': "ṽṿ",
	'w': "ŵẁẃẅẇẉẘ",
	'x': "ẋẍ",
	'y': "ýÿŷȳẏẙỳỵỷỹ",
	'z': "źżžẑẓẕ",
	'æ': "ǣǽ",
	'ø': "ǿ",
	'ſ': "ẛ",
	'ʒ': "ǯ",
	'α': "ά",
	'ε': "έ",
	'η': "ή",
	'ι': "ΐίϊ",
	'ο': "ό",
	'υ': "ΰϋύ",
	'ω': "ώ",
	'а': "ӑӓ",
	'г': "ѓ",
	'е': "ѐёӗ",
	'ж': "ӂӝ",
	'з': "ӟ",
	'и': "йѝӣӥ",
	'к': "ќ",
	'о': "ӧ",
	'у': "ўӯӱӳ",
	'ч': "ӵ",
	'ы': "ӹ",
	'э': "ӭ",
	'і': "ї",
	'ѵ': "ѷ",
	'ә': "ӛ",
	'ө': "ӫ",
}

var unaccented = func() map[rune]rune {
	m := map[rune]rune{}
	for base, letters := range accented {
		for _, r := range letters {
			m[r] = base
		}
	}
	return m
}()

// nameKey is equal for names players could mistake for each other: it ignores
// case, accents (so both encodings of "Zoë" match) and the joiners
// CleanNickname allows.
func nameKey(name string) string {
	return strings.Map(func(r rune) rune {
		if r == zwj || r == zwnj || r == emojiSelector || (r >= '\u0300' && r <= '\u036f') {
			return -1
		}
		if base, ok := unaccented[r]; ok {
			return base
		}
		return r
	}, strings.ToLower(name))
}
