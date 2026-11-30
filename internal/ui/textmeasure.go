package ui

import "unicode"

// Layout runs before any canvas exists, so widgets that size or wrap
// themselves estimate Inter's advance widths. The table errs slightly
// wide: a line wraps a word early rather than overflowing its box
// (TestTextWidthCoversRealMeasurement pins that against the real font).

// runeEm returns the approximate advance of r in em.
func runeEm(r rune) float32 {
	switch r {
	case 'i', 'j', 'l', 'î', '\'', '|':
		return 0.28
	case ' ', '.', ',', ':', ';', '!', 'I', 'Î':
		return 0.32
	case 'f', 't', 'r', 'ț', '(', ')', '[', ']', '-', '/', '"':
		return 0.42
	case '1':
		return 0.48
	case 'm', 'M':
		return 0.92
	case 'w':
		return 0.84
	case 'W', '—', '…', '%', '@':
		return 1.0
	}
	switch {
	case unicode.IsDigit(r):
		return 0.66
	case unicode.IsUpper(r):
		return 0.74
	case unicode.IsLower(r):
		return 0.60
	}
	return 0.66
}

// estimateTextWidth estimates the pixel width of text at size.
func estimateTextWidth(text string, size float32, bold bool) float32 {
	var em float32
	for _, r := range text {
		em += runeEm(r)
	}
	if bold {
		em *= 1.07
	}
	w := em * size
	if w < 10 {
		w = 10
	}
	return w
}
