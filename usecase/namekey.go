package usecase

import (
	"strings"
	"unicode"
)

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

func nameKey(name string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(joiners, r) || unicode.Is(combiningAccents, r) {
			return -1
		}
		if base, ok := unaccented[r]; ok {
			return base
		}
		return r
	}, strings.ToLower(name))
}
