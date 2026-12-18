package repository

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSearchClauses(t *testing.T) {
	if got := normalizeSearchText("Ёлка и ёж"); got != "Елка и еж" {
		t.Fatalf("normalizeSearchText() = %q", got)
	}
	if len(searchTerms("profiles", "Смирнов Артём")) != 2 || searchTerms("communities", "Go") != nil {
		t.Fatal("unexpected search terms")
	}
	body, err := json.Marshal(searchClauses("profiles", "a*b"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `*a\\*b*`) || !strings.Contains(string(body), "nickname") {
		t.Fatalf("searchClauses() = %s", body)
	}
	if len(searchClauses("communities", "Go")) < 3 {
		t.Fatal("community search clauses are incomplete")
	}
}
