package protocol

import (
	"sort"
	"strings"
)

// Suggest returns kebab-case request names related to q: substring matches
// first, then names within a small edit distance (typos).
func (p *Protocol) Suggest(q string, limit int) []string {
	if p == nil {
		return nil
	}
	nq := Normalize(q)
	type cand struct {
		name string
		dist int
	}
	var cs []cand
	for _, r := range p.Requests {
		n := Normalize(r.Type)
		switch d := distance(nq, n); {
		case nq != "" && strings.Contains(n, nq):
			cs = append(cs, cand{Kebab(r.Type), 0})
		case d <= 2 || (len(nq) > 8 && d <= 3):
			cs = append(cs, cand{Kebab(r.Type), d})
		}
	}
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].dist < cs[j].dist })
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		if limit > 0 && len(out) == limit {
			break
		}
		out = append(out, c.name)
	}
	return out
}

// distance is the Levenshtein distance.
func distance(a, b string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}
