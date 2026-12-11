package score

import (
	"strings"
	"testing"
)

// TestBareKeywords: every keyword alone on its line, in every place it
// can be, gives an error or nothing, never a panic.
func TestBareKeywords(t *testing.T) {
	contexts := []string{"%s\n", "section s\n%s\nend\n", "instrument i\n%s\nend\n", "macro m()\n%s\nend\nm()\n"}
	for _, k := range keywords {
		for _, c := range contexts {
			input := strings.Replace(c, "%s", k, 1)
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("%q: panic: %v", input, r)
					}
				}()
				Parse("test.mus", strings.NewReader(input))
			}()
		}
	}
}
