package social

import (
	"strings"
	"testing"
)

func TestStreakAndBank(t *testing.T) {
	for _, c := range []struct {
		days           []int
		day, run, best int
	}{{nil, 1, 0, 0}, {[]int{1, 2}, 3, 2, 2}, {[]int{1, 2}, 4, 0, 2}, {[]int{1, 2, 4}, 4, 1, 2}} {
		if r, b := streak(c.days, c.day); r != c.run || b != c.best {
			t.Fatal(r, b)
		}
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(bank), "\n") {
		q := strings.Split(line, "|")
		if len(q) != 5 || seen[q[0]] {
			t.Fatal(line)
		}
		seen[q[0]] = true
	}
	if len(seen) < 60 {
		t.Fatal("bank too small")
	}
	if score(candidate{Interests: []string{"a"}}, candidate{Interests: []string{"a"}}) <= score(candidate{}, candidate{}) {
		t.Fatal("ranking")
	}
}
