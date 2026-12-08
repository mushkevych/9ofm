package rcwords

import (
	"fmt"
	"strings"
)

type Word struct {
	Text   string
	Quoted bool
}

func Split(line string) ([]Word, error) {
	const separators = " \t\r"
	var words []Word
	for line = strings.TrimLeft(line, separators); line != ""; line = strings.TrimLeft(line, separators) {
		var word strings.Builder
		var quoted, inQuote bool
		i := 0
		for i < len(line) && (inQuote || !strings.ContainsRune(separators, rune(line[i]))) {
			if line[i] != '\'' {
				word.WriteByte(line[i])
				i++
				continue
			}
			quoted = true
			if inQuote && i+1 < len(line) && line[i+1] == '\'' {
				word.WriteByte('\'')
				i += 2
				continue
			}
			inQuote = !inQuote
			i++
		}
		if inQuote {
			return nil, fmt.Errorf("unterminated Plan 9 quote")
		}
		words = append(words, Word{word.String(), quoted})
		line = line[i:]
	}
	return words, nil
}
