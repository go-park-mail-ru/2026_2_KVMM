package repository

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"kvmm/internal/domain"
	"net/http"
	"strconv"
	"strings"

	"github.com/elastic/go-elasticsearch/v9"
	"github.com/mozillazg/go-unidecode"
)

type SearchRepository struct{ client *elasticsearch.Client }

func NewSearchRepository(client *elasticsearch.Client) *SearchRepository {
	return &SearchRepository{client: client}
}
func (h *SearchRepository) Search(ctx context.Context, index, q string, from, limit int) ([]json.RawMessage, string, bool, error) {
	should := searchClauses(index, q)
	bq := map[string]any{"should": should}
	if terms := searchTerms(index, q); len(terms) > 0 {
		// Каждое слово должно встретиться хотя бы в одном поисковом поле. Поэтому
		// запросы «Смирнов Артём» и «Артём Смирнов» дают одинаковую выдачу.
		bq["must"] = terms
	} else {
		bq["minimum_should_match"] = 1
	}
	body, e := json.Marshal(map[string]any{"from": from, "size": limit + 1, "query": map[string]any{"bool": bq}, "sort": []any{map[string]any{"_score": "desc"}, map[string]any{"uid.keyword": "asc"}}})
	if e != nil {
		return nil, "", false, e
	}
	res, e := h.client.Search(h.client.Search.WithContext(ctx), h.client.Search.WithIndex(index), h.client.Search.WithBody(bytes.NewReader(body)))
	if e != nil {
		return nil, "", false, e
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return []json.RawMessage{}, "", false, nil
	}
	if res.IsError() {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return nil, "", false, fmt.Errorf("elasticsearch %s: %s", index, strings.TrimSpace(string(b)))
	}
	var result struct {
		Hits struct {
			Hits []struct {
				Source json.RawMessage `json:"_source"`
			} `json:"hits"`
		} `json:"hits"`
	}
	if e = json.NewDecoder(res.Body).Decode(&result); e != nil {
		return nil, "", false, e
	}
	more := len(result.Hits.Hits) > limit
	if more {
		result.Hits.Hits = result.Hits.Hits[:limit]
	}
	docs := make([]json.RawMessage, 0, len(result.Hits.Hits))
	for _, hit := range result.Hits.Hits {
		docs = append(docs, hit.Source)
	}
	next := ""
	if more {
		next = base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(from + limit)))
	}
	return docs, next, more, nil
}

// searchTerms собирает обязательные условия для каждого слова запроса.
// Поля проверяются совместно: фамилия и имя могут находиться в разных полях документа.
func searchTerms(index, q string) []any {
	if index != "profiles" {
		return nil
	}
	terms := strings.Fields(q)
	clauses := make([]any, 0, len(terms))
	for _, term := range terms {
		term = normalizeSearchText(term)
		// Одно слово может совпасть полностью либо быть началом nickname, имени
		// или фамилии. Условие остаётся обязательным для каждого слова запроса,
		// поэтому «Смирнов Арт» не вернёт только «Смирнов Михаил».
		should := []any{
			map[string]any{"multi_match": map[string]any{
				"query":  term,
				"fields": []string{"nickname^20", "nickname_search^16", "profile_name^8", "surname^6", "normalized^5"},
				"type":   "best_fields",
			}},
		}
		for _, match := range []struct {
			field string
			boost float64
		}{
			{field: "nickname", boost: 20},
			{field: "nickname_search", boost: 16},
			{field: "profile_name", boost: 8},
			{field: "surname", boost: 6},
			{field: "normalized", boost: 5},
		} {
			should = append(should, map[string]any{"match_phrase_prefix": map[string]any{
				match.field: map[string]any{"query": term, "boost": match.boost},
			}})
		}
		clauses = append(clauses, map[string]any{"bool": map[string]any{
			"should":               should,
			"minimum_should_match": 1,
		}})
	}
	return clauses
}

// searchClauses учитывает части слов и повышает вес совпадений по началу имени.
func searchClauses(index, q string) []any {
	escapeWildcard := strings.NewReplacer("\\", "\\\\", "*", "\\*", "?", "\\?")
	substring := func(field, value string, boost int) any {
		return map[string]any{"wildcard": map[string]any{field: map[string]any{
			"value": "*" + escapeWildcard.Replace(value) + "*", "case_insensitive": true, "boost": boost,
		}}}
	}
	should := []any{
		map[string]any{"match_phrase": map[string]any{"text": map[string]any{"query": q, "boost": 4}}},
		substring("text.keyword", q, 2),
	}
	switch index {
	case "profiles":
		for _, match := range []struct {
			field string
			boost float64
		}{
			{field: "nickname", boost: 20},
			{field: "nickname_search", boost: 16},
			{field: "profile_name", boost: 8},
			{field: "surname", boost: 6},
		} {
			should = append(should, map[string]any{"match_phrase_prefix": map[string]any{
				match.field: map[string]any{"query": q, "boost": match.boost},
			}})
		}
	case "communities":
		should = append(should, map[string]any{"match_phrase_prefix": map[string]any{
			"community_name": map[string]any{"query": q, "boost": 20},
		}})
	}
	if translit := strings.TrimSpace(unidecode.Unidecode(q)); translit != "" {
		should = append(should, substring("translit.keyword", translit, 1))
	}
	return should
}

// IndexProfile сохраняет в индексе только публичные данные профиля
func (h *SearchRepository) IndexProfile(ctx context.Context, p domain.Profile) error {
	return h.indexProfile(ctx, p, "wait_for")
}

func (h *SearchRepository) indexProfile(ctx context.Context, p domain.Profile, refresh string) error {
	short := domain.ShortProfile{UID: p.UID, Nickname: p.Nickname, ProfileName: p.ProfileName, Surname: p.Surname, Patronymic: p.Patronymic}
	if len(p.AvatarURLs) > 0 && p.AvatarURLs[0] != "" {
		avatarURL := p.AvatarURLs[0]
		short.AvatarURL = &avatarURL
	}
	text := strings.TrimSpace(short.Nickname + " " + str(short.ProfileName) + " " + str(short.Surname))
	nicknameSearch := strings.NewReplacer("_", " ", ".", " ", "-", " ").Replace(short.Nickname)
	return h.indexDocument(ctx, "profiles", p.UID, map[string]any{
		"uid":             p.UID,
		"profile":         short,
		"nickname":        short.Nickname,
		"nickname_search": nicknameSearch,
		"profile_name":    str(short.ProfileName),
		"surname":         str(short.Surname),
		"text":            text,
		"normalized":      normalizeSearchText(text),
		"translit":        unidecode.Unidecode(text),
	}, refresh)
}

// normalizeSearchText сводит варианты «е» и «ё» к одной форме для поиска.
func normalizeSearchText(value string) string {
	return strings.NewReplacer("Ё", "Е", "ё", "е").Replace(value)
}

// IndexCommunity сохраняет сообщество в индексе Elasticsearch
func (h *SearchRepository) IndexCommunity(ctx context.Context, p domain.Community) error {
	return h.indexCommunity(ctx, p, "wait_for")
}

func (h *SearchRepository) indexCommunity(ctx context.Context, p domain.Community, refresh string) error {
	text := strings.TrimSpace(p.Name)
	return h.indexDocument(ctx, "communities", p.UID, map[string]any{
		"uid":            p.UID,
		"community":      p,
		"community_name": p.Name,
		"text":           text,
		"translit":       unidecode.Unidecode(text),
	}, refresh)
}

// ResetIndex очищает индекс перед постраничной пересборкой
func (h *SearchRepository) ResetIndex(ctx context.Context, index string) error {
	return h.resetIndex(ctx, index)
}

// IndexProfiles индексирует страницу профилей
func (h *SearchRepository) IndexProfiles(ctx context.Context, profiles []domain.Profile) error {
	for _, profile := range profiles {
		if err := h.indexProfile(ctx, profile, "false"); err != nil {
			return fmt.Errorf("index profile %s: %w", profile.UID, err)
		}
	}
	return h.refreshIndex(ctx, "profiles", len(profiles))
}

// IndexCommunities индексирует страницу сообществ
func (h *SearchRepository) IndexCommunities(ctx context.Context, communities []domain.Community) error {
	for _, community := range communities {
		if err := h.indexCommunity(ctx, community, "false"); err != nil {
			return fmt.Errorf("index community %s: %w", community.UID, err)
		}
	}
	return h.refreshIndex(ctx, "communities", len(communities))
}

func (h *SearchRepository) refreshIndex(ctx context.Context, index string, count int) error {
	if count == 0 {
		return nil
	}
	res, err := h.client.Indices.Refresh(h.client.Indices.Refresh.WithContext(ctx), h.client.Indices.Refresh.WithIndex(index))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.IsError() {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return fmt.Errorf("elasticsearch refresh %s: %s", index, strings.TrimSpace(string(body)))
	}
	return nil
}

func (h *SearchRepository) resetIndex(ctx context.Context, index string) error {
	res, err := h.client.Indices.Delete([]string{index}, h.client.Indices.Delete.WithContext(ctx))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil
	}
	if res.IsError() {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return fmt.Errorf("elasticsearch reset %s: %s", index, strings.TrimSpace(string(body)))
	}
	return nil
}

// DeleteDocument удаляет сущность из указанного поискового индекса
func (h *SearchRepository) DeleteDocument(ctx context.Context, index, uid string) error {
	res, err := h.client.Delete(index, uid, h.client.Delete.WithContext(ctx))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return nil
	}
	if res.IsError() {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return fmt.Errorf("elasticsearch delete %s: %s", index, string(b))
	}
	return nil
}
func (h *SearchRepository) indexDocument(ctx context.Context, index, uid string, doc any, refresh string) error {
	body, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	res, err := h.client.Index(index, bytes.NewReader(body), h.client.Index.WithContext(ctx), h.client.Index.WithDocumentID(uid), h.client.Index.WithRefresh(refresh))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.IsError() {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return fmt.Errorf("elasticsearch index %s: %s", index, string(b))
	}
	return nil
}
func str(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func (h *SearchRepository) SearchProfiles(ctx context.Context, q string, from, limit int) ([]domain.ShortProfile, string, bool, error) {
	docs, next, more, err := h.Search(ctx, "profiles", q, from, limit)
	if err != nil {
		return nil, "", false, err
	}
	out := make([]domain.ShortProfile, 0, len(docs))
	for _, doc := range docs {
		var v struct {
			Profile domain.ShortProfile `json:"profile"`
		}
		if err := json.Unmarshal(doc, &v); err != nil {
			return nil, "", false, err
		}
		out = append(out, v.Profile)
	}
	return out, next, more, nil
}
func (h *SearchRepository) SearchCommunities(ctx context.Context, q string, from, limit int) ([]domain.Community, string, bool, error) {
	docs, next, more, err := h.Search(ctx, "communities", q, from, limit)
	if err != nil {
		return nil, "", false, err
	}
	out := make([]domain.Community, 0, len(docs))
	for _, doc := range docs {
		var v struct {
			Community domain.Community `json:"community"`
		}
		if err := json.Unmarshal(doc, &v); err != nil {
			return nil, "", false, err
		}
		out = append(out, v.Community)
	}
	return out, next, more, nil
}
