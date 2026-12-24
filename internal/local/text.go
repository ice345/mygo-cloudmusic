package local

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
)

// decodeText returns the text of a file that doesn't say how it is written,
// as a .lrc: by its byte order mark, or as UTF-8 if it is any, or else as
// GB18030, which most Chinese ones that aren't are.
func decodeText(b []byte) string {
	if len(b) >= 2 && (b[0] == 0xff && b[1] == 0xfe || b[0] == 0xfe && b[1] == 0xff) {
		return decodeUTF16(b, unicode.BigEndian)
	}
	b = []byte(strings.TrimPrefix(string(b), "\ufeff"))
	if utf8.Valid(b) {
		return string(b)
	}
	if s, err := simplifiedchinese.GB18030.NewDecoder().Bytes(b); err == nil {
		return string(s)
	}
	return strings.ToValidUTF8(string(b), "\ufffd")
}

// decodeUTF16 decodes UTF-16, in the order its mark says, or in order.
func decodeUTF16(b []byte, order unicode.Endianness) string {
	s, err := unicode.UTF16(order, unicode.UseBOM).NewDecoder().Bytes(b[:len(b)&^1])
	if err != nil {
		return ""
	}
	return string(s)
}

// decodeLatin1 decodes a tag that says it is Latin-1. Many a Chinese one says
// so, having no way to say GBK, or UTF-8, and is that.
func decodeLatin1(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	if looksChinese(b) {
		if s, err := simplifiedchinese.GB18030.NewDecoder().Bytes(b); err == nil {
			return string(s)
		}
	}
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

// looksChinese reports whether text said to be Latin-1 is rather GBK. In
// GBK a character is two bytes, and the common ones' are both past 0xa0;
// in Latin-1 an accented letter mostly stands alone among plain ones, as in
// Beyoncé or Motörhead, and its byte and the next make a rare character at
// best.
func looksChinese(b []byte) bool {
	common, rare := 0, 0
	for i := 0; i < len(b); i++ {
		if b[i] < 0x80 {
			continue
		}
		if i+1 == len(b) || b[i] < 0x81 || b[i] == 0xff || b[i+1] < 0x40 || b[i+1] == 0x7f || b[i+1] == 0xff {
			return false
		}
		if b[i] >= 0xa1 && b[i] <= 0xf7 && b[i+1] >= 0xa1 {
			common++
		} else {
			rare++
		}
		i++
	}
	return common > rare
}
