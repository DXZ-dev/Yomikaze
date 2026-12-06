package server

import (
	"strings"
	"unicode"
)

var accentFold = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ä", "a", "ã", "a", "å", "a", "ā", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e", "ē", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "ī", "i",
	"ó", "o", "ò", "o", "ô", "o", "ö", "o", "õ", "o", "ō", "o", "ø", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u", "ū", "u",
	"ñ", "n", "ç", "c", "ß", "ss", "ý", "y", "ÿ", "y")

// normSearch lowercases, removes accents and punctuation and collapses spaces, so
// "Shingeki no Kyōjin!!" and "shingeki  no kyojin" are the same query.
func normSearch(s string) string {
	var b strings.Builder
	for _, r := range accentFold.Replace(strings.ToLower(s)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case unicode.IsSpace(r) || r == '-' || r == '_' || r == ':' || r == '.' || r == '\'' || r == '!' || r == '?':
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func levenshtein(a, b []rune) int {
	if len(a) == 0 {
		return len(b)
	}
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			c := 1
			if a[i-1] == b[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

func ratio(a, b string) float64 {
	ra, rb := []rune(a), []rune(b)
	m := max(len(ra), len(rb))
	if m == 0 {
		return 1
	}
	return 1 - float64(levenshtein(ra, rb))/float64(m)
}

// searchScore rates how well a title matches the (already normalised) query: 0 = unrelated, 100 = identical.
func searchScore(title, q string) float64 {
	t := normSearch(title)
	if q == "" || t == "" {
		return 0
	}
	if t == q {
		return 100
	}
	if strings.HasPrefix(t, q) {
		return 90
	}
	if strings.Contains(t, q) {
		return 80
	}
	tc, qc := strings.ReplaceAll(t, " ", ""), strings.ReplaceAll(q, " ", "")
	if strings.Contains(tc, qc) { // "onepiece" vs "one piece"
		return 75
	}
	all := true
	for _, w := range strings.Fields(q) {
		found := false
		for _, tw := range strings.Fields(t) {
			if strings.HasPrefix(tw, w) {
				found = true
				break
			}
		}
		if !found {
			all = false
			break
		}
	}
	if all {
		return 70
	}
	// tolerant to typos: compare with the title start and with each word
	best := 0.0
	rq := []rune(qc)
	rt := []rune(tc)
	if len(rt) > len(rq)+2 {
		rt = rt[:len(rq)+2]
	}
	best = ratio(qc, string(rt))
	for _, tw := range strings.Fields(t) {
		best = max(best, ratio(qc, tw))
	}
	if best >= 0.7 {
		return 50 * best
	}
	return 0
}
