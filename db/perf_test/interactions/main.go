// Команда заполняет тестовый стенд пользователями и взаимодействиями через API.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"kvmm/db/perf_test/progress"
)

type session struct{ cookie, csrf string }
type authResponse struct {
	CSRF string `json:"csrf_token"`
}
type feedResponse struct {
	Posts []struct {
		UID string `json:"uid"`
	} `json:"posts"`
}
type result struct {
	Success int            `json:"success"`
	Errors  map[string]int `json:"errors"`
}
type summary struct {
	Base       string      `json:"target"`
	Start      int         `json:"start"`
	Count      int         `json:"count"`
	Targets    []string    `json:"target_posts"`
	Registered result      `json:"registered"`
	Likes      result      `json:"likes"`
	Comments   result      `json:"comments"`
	Duration   float64     `json:"duration_seconds"`
	Read       *readReport `json:"feed_read,omitempty"`
}
type runner struct {
	base     string
	client   *http.Client
	mu       sync.Mutex
	next     time.Time
	interval time.Duration
}

func (r *runner) request(method, path string, body any, s session) (int, []byte, []*http.Cookie, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, nil, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, r.base+path, reader)
	if err != nil {
		return 0, nil, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if s.cookie != "" {
		req.AddCookie(&http.Cookie{Name: "session_id", Value: s.cookie})
		req.Header.Set("X-CSRF-Token", s.csrf)
	}
	if r.interval > 0 {
		r.mu.Lock()
		slot := r.next
		if time.Now().After(slot) {
			slot = time.Now()
		}
		r.next = slot.Add(r.interval)
		r.mu.Unlock()
		time.Sleep(time.Until(slot))
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	return resp.StatusCode, b, resp.Cookies(), err
}
func getSession(b []byte, cookies []*http.Cookie) (session, error) {
	var a authResponse
	if json.Unmarshal(b, &a) != nil {
		return session{}, errors.New("некорректный ответ авторизации")
	}
	s := session{csrf: a.CSRF}
	for _, c := range cookies {
		if c.Name == "session_id" {
			s.cookie = c.Value
		}
	}
	if s.csrf == "" || s.cookie == "" {
		return session{}, errors.New("нет сессии или CSRF")
	}
	return s, nil
}
func (r *runner) login() (session, error) {
	user, pass := os.Getenv("PERF_LOGIN"), os.Getenv("PERF_PASSWORD")
	if user == "" && pass == "" {
		user, pass = "demo", "demo2026"
	}
	if user == "" || pass == "" {
		return session{}, errors.New("задайте обе переменные PERF_LOGIN и PERF_PASSWORD")
	}
	status, b, c, e := r.request("POST", "/api/auth/login", map[string]string{"login": user, "password": pass}, session{})
	if e != nil {
		return session{}, e
	}
	if status != 200 {
		return session{}, fmt.Errorf("вход основного пользователя: HTTP %d", status)
	}
	return getSession(b, c)
}
func (r *runner) feed(s session) ([]string, error) {
	status, b, _, err := r.request("GET", "/api/feed?limit=10", nil, s)
	if err != nil {
		return nil, err
	}
	if status != 200 {
		return nil, fmt.Errorf("лента: HTTP %d", status)
	}
	var data feedResponse
	if err = json.Unmarshal(b, &data); err != nil {
		return nil, err
	}
	ids := []string{}
	for _, p := range data.Posts {
		if p.UID != "" {
			ids = append(ids, p.UID)
		}
	}
	if len(ids) == 0 {
		return nil, errors.New("на первой странице нет публикаций")
	}
	return ids, nil
}
func parallel(count, workers int, fn func(int)) {
	jobs := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := range jobs {
				fn(n)
			}
		}()
	}
	for i := 0; i < count; i++ {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
}
func record(mu *sync.Mutex, r *result, status, expected int, err error) {
	mu.Lock()
	defer mu.Unlock()
	if err == nil && status == expected {
		r.Success++
	} else {
		key := fmt.Sprintf("HTTP %d", status)
		if err != nil {
			key = "ошибка сети или ответа"
		}
		r.Errors[key]++
	}
}
func execute() error {
	base := flag.String("base-url", "https://nexlysocial.ru", "адрес тестового стенда")
	count := flag.Int("count", 100000, "число пользователей")
	start := flag.Int("start", 1, "первый номер пользователя")
	workers := flag.Int("workers", 5, "количество параллельных работников")
	rate := flag.Float64("rate", 20, "максимум HTTP запросов в секунду")
	ack := flag.Bool("ack-test-database", false, "подтверждение тестовой базы")
	output := flag.String("output", "interactions-result.json", "файл отчёта")
	readCount := flag.Int("read-count", 1000, "число запросов ленты после заполнения; 0 отключает чтение")
	flag.Parse()
	if err := validateTarget(*base); err != nil {
		return err
	}
	if !*ack {
		return errors.New("требуется --ack-test-database")
	}
	if *count < 1 || *count > 100000 || *start < 1 || *start > 1000000000 || *workers < 1 || *workers > 100 || !(*rate >= 0.1 && *rate <= 10000) || *readCount < 0 || *readCount > 1000000 || flag.NArg() != 0 {
		return errors.New("некорректные параметры")
	}
	out, e := os.OpenFile(*output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer out.Close()
	r := runner{base: strings.TrimRight(*base, "/"), client: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, interval: time.Duration(float64(time.Second) / *rate)}
	mainSession, e := r.login()
	if e != nil {
		os.Remove(*output)
		return e
	}
	targets, e := r.feed(mainSession)
	if e != nil {
		os.Remove(*output)
		return e
	}
	report := summary{Base: r.base, Start: *start, Count: *count, Targets: targets, Registered: result{Errors: map[string]int{}}, Likes: result{Errors: map[string]int{}}, Comments: result{Errors: map[string]int{}}}
	started := time.Now()
	sessions := make([]session, *count)
	var mu sync.Mutex
	fmt.Fprintf(os.Stderr, "Регистрация %d пользователей; целевых постов: %d\n", *count, len(targets))
	registrationBar := progress.New("Регистрация пользователей", *count)
	parallel(*count, *workers, func(i int) {
		defer registrationBar.Add()
		name := fmt.Sprintf("loadtest%d", *start+i)
		status, b, c, err := r.request("POST", "/api/auth/register", map[string]any{"nickname": name, "password": name, "confirm_password": name, "privacy_policy_allowed": true}, session{})
		if err == nil && status == 201 {
			sessions[i], err = getSession(b, c)
		}
		record(&mu, &report.Registered, status, 201, err)
	})
	registrationBar.Finish()
	fmt.Fprintf(os.Stderr, "Создано пользователей: %d; начинаю взаимодействия\n", report.Registered.Success)
	interactionBar := progress.New("Обработка пользователей", *count)
	parallel(*count, *workers, func(i int) {
		defer interactionBar.Add()
		s := sessions[i]
		if s.cookie == "" {
			return
		}
		uid := targets[i%len(targets)]
		status, _, _, err := r.request("PUT", "/api/posts/"+uid+"/like", nil, s)
		record(&mu, &report.Likes, status, 204, err)
		status, _, _, err = r.request("POST", "/api/posts/"+uid+"/comments", map[string]string{"text": "."}, s)
		record(&mu, &report.Comments, status, 201, err)
	})
	interactionBar.Finish()
	report.Duration = time.Since(started).Seconds()
	var readErr error
	if *readCount > 0 && report.Registered.Success == *count && report.Likes.Success == *count && report.Comments.Success == *count {
		fmt.Fprintf(os.Stderr, "Запускаю чтение ленты: %d запросов\n", *readCount)
		var readSession session
		readSession, readErr = r.login()
		if readErr == nil {
			readRunner := runner{base: r.base, client: r.client}
			report.Read = readFeed(&readRunner, readSession, targets, *readCount, *workers, *rate)
			if report.Read.Errors > 0 {
				readErr = errors.New("часть запросов чтения завершилась ошибкой")
			}
		}
	}
	b, e := json.MarshalIndent(report, "", "  ")
	if e != nil {
		return e
	}
	if _, e = out.Write(append(b, '\n')); e != nil {
		return e
	}
	fmt.Println(string(b))
	if report.Registered.Success != *count || report.Likes.Success != *count || report.Comments.Success != *count {
		return errors.New("часть операций не выполнена; проверьте отчёт")
	}
	if readErr != nil {
		return fmt.Errorf("чтение ленты: %w", readErr)
	}
	return nil
}
func main() {
	if err := execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// validateTarget разрешает тестовый HTTPS-сервер и локальные HTTP-адреса.
func validateTarget(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return errors.New("некорректный адрес тестового стенда")
	}
	host := u.Hostname()
	local := u.Scheme == "http" && (host == "localhost" || host == "127.0.0.1" || host == "::1")
	remote := u.Scheme == "https" && host == "nexlysocial.ru" && (u.Port() == "" || u.Port() == "443")
	if !local && !remote {
		return errors.New("разрешены https://nexlysocial.ru и локальный HTTP-адрес")
	}
	return nil
}
