// Команда создаёт публикации тестовом стенде.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"kvmm/db/perf_test/progress"
)

type config struct {
	mode, base, runID, output string
	count, workers            int
	rate, timeout             float64
	ack                       bool
}
type latency struct {
	Mean float64 `json:"mean"`
	P50  float64 `json:"p50"`
	P95  float64 `json:"p95"`
	P99  float64 `json:"p99"`
	Max  float64 `json:"max"`
}
type report struct {
	Mode          string         `json:"mode"`
	RunID         string         `json:"run_id"`
	Started       string         `json:"started_utc"`
	Target        string         `json:"target"`
	ProfileUID    string         `json:"profile_uid"`
	Requested     int            `json:"requested"`
	Completed     int            `json:"completed"`
	Success       int            `json:"success"`
	Errors        int            `json:"errors"`
	Statuses      map[string]int `json:"statuses"`
	Workers       int            `json:"workers"`
	TargetRPS     float64        `json:"target_rps"`
	Duration      float64        `json:"duration_seconds"`
	ActualRPS     float64        `json:"actual_rps"`
	SuccessfulRPS float64        `json:"successful_rps"`
	Latency       latency        `json:"latency_ms"`
}

func round(n float64) float64 { return math.Round(n*1000) / 1000 }
func parse(args []string) (config, error) {
	var c config
	if len(args) == 0 || (args[0] != "create" && args[0] != "read") {
		return c, errors.New("укажите режим create или read")
	}
	c.mode = args[0]
	f := flag.NewFlagSet("load", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&c.base, "base-url", "https://nexlysocial.ru", "адрес")
	f.StringVar(&c.runID, "run-id", "", "метка")
	f.StringVar(&c.output, "output", "", "результат")
	f.IntVar(&c.count, "count", 100000, "число запросов")
	f.IntVar(&c.workers, "workers", 10, "конкуренция")
	f.Float64Var(&c.rate, "rate", 20, "RPS")
	f.Float64Var(&c.timeout, "timeout", 15, "секунды")
	f.BoolVar(&c.ack, "ack-test-database", false, "тестовая база")
	if err := f.Parse(args[1:]); err != nil {
		return c, err
	}
	if f.NArg() != 0 {
		return c, errors.New("лишние аргументы")
	}
	if err := validateTarget(c.base); err != nil {
		return c, err
	}
	if !c.ack {
		return c, errors.New("требуется --ack-test-database")
	}
	if !regexp.MustCompile(`^[a-zA-Z0-9]{1,40}$`).MatchString(c.runID) || c.output == "" {
		return c, errors.New("укажите --run-id и --output")
	}
	if c.count < 1 || c.workers < 1 || c.workers > 1000 || c.rate <= 0 || math.IsNaN(c.rate) || math.IsInf(c.rate, 0) || c.timeout <= 0 || math.IsNaN(c.timeout) || math.IsInf(c.timeout, 0) {
		return c, errors.New("некорректные параметры нагрузки")
	}
	c.base = strings.TrimRight(c.base, "/")
	return c, nil
}
func login(client *http.Client, c config, username, password string) (string, string, string, error) {
	b, _ := json.Marshal(map[string]string{"login": username, "password": password})
	req, _ := http.NewRequest("POST", c.base+"/api/auth/login", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	res, e := client.Do(req)
	if e != nil {
		return "", "", "", errors.New("ошибка подключения при авторизации")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", "", "", fmt.Errorf("авторизация: HTTP %d", res.StatusCode)
	}
	var data struct {
		CSRF    string `json:"csrf_token"`
		Profile struct {
			UID string `json:"uid"`
		} `json:"profile"`
	}
	if e = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&data); e != nil {
		return "", "", "", errors.New("некорректный ответ авторизации")
	}
	token := ""
	for _, cookie := range res.Cookies() {
		if cookie.Name == "session_id" {
			token = cookie.Value
		}
	}
	if token == "" || data.CSRF == "" || data.Profile.UID == "" {
		return "", "", "", errors.New("нет сессии, CSRF или профиля")
	}
	return token, data.CSRF, data.Profile.UID, nil
}
func textFor(run string, i int) string {
	chars := []rune("абвгдежзийклмнопрстуфхцчшщэюя abcdefghijklmnopqrstuvwxyz")
	r := rand.New(rand.NewSource(int64(i)))
	s := make([]rune, 120)
	for j := range s {
		s[j] = chars[r.Intn(len(chars))]
	}
	return fmt.Sprintf("perf%s %d %s", run, i, string(s))
}
func run(c config, username, password string) error {
	// Создаём результат до первого запроса: повторный запуск не перезапишет файл и не создаст записи.
	out, e := os.OpenFile(c.output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer out.Close()
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = c.workers + 2
	transport.MaxIdleConnsPerHost = c.workers + 2
	client := &http.Client{Transport: transport, Timeout: time.Duration(c.timeout * float64(time.Second)), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	cookie, csrf, uid, e := login(client, c, username, password)
	if e != nil {
		out.Close()
		os.Remove(c.output)
		return e
	}
	endpoint := "/api/feed?limit=10"
	method := "GET"
	expected := 200
	if c.mode == "create" {
		endpoint = "/api/posts/create"
		method = "POST"
		expected = 201
	}
	started := time.Now()
	nextSlot := started
	nextID := 0
	times := make([]float64, 0, c.count)
	statuses := map[string]int{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	label := "Чтение ленты"
	if c.mode == "create" {
		label = "Создание постов"
	}
	bar := progress.New(label, c.count)
	for w := 0; w < c.workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				if nextID >= c.count {
					mu.Unlock()
					return
				}
				i := nextID
				nextID++
				now := time.Now()
				if nextSlot.Before(now) {
					nextSlot = now
				}
				slot := nextSlot
				nextSlot = nextSlot.Add(time.Duration(float64(time.Second) / c.rate))
				mu.Unlock()
				time.Sleep(time.Until(slot))
				var body io.Reader
				if method == "POST" {
					data, _ := json.Marshal(map[string]string{"post_text": textFor(c.runID, i)})
					body = bytes.NewReader(data)
				}
				req, _ := http.NewRequest(method, c.base+endpoint, body)
				req.AddCookie(&http.Cookie{Name: "session_id", Value: cookie})
				req.Header.Set("Accept", "application/json")
				if method == "POST" {
					req.Header.Set("X-CSRF-Token", csrf)
					req.Header.Set("Content-Type", "application/json")
				}
				before := time.Now()
				status := "network_error"
				res, err := client.Do(req)
				if err == nil {
					_, readErr := io.Copy(io.Discard, res.Body)
					res.Body.Close()
					if readErr == nil {
						status = strconv.Itoa(res.StatusCode)
					}
				}
				elapsed := time.Since(before).Seconds() * 1000
				mu.Lock()
				times = append(times, elapsed)
				statuses[status]++
				mu.Unlock()
				bar.Add()
			}
		}()
	}
	wg.Wait()
	bar.Finish()
	d := time.Since(started).Seconds()
	sort.Float64s(times)
	sum := 0.0
	for _, v := range times {
		sum += v
	}
	pct := func(p float64) float64 { return round(times[int(math.Ceil(float64(len(times))*p))-1]) }
	success := statuses[strconv.Itoa(expected)]
	result := report{Mode: c.mode, RunID: c.runID, Started: started.UTC().Format(time.RFC3339Nano), Target: c.base + endpoint, ProfileUID: uid, Requested: c.count, Completed: len(times), Success: success, Errors: len(times) - success, Statuses: statuses, Workers: c.workers, TargetRPS: c.rate, Duration: round(d), ActualRPS: round(float64(len(times)) / d), SuccessfulRPS: round(float64(success) / d), Latency: latency{Mean: round(sum / float64(len(times))), P50: pct(.50), P95: pct(.95), P99: pct(.99), Max: round(times[len(times)-1])}}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if e = enc.Encode(result); e != nil {
		return e
	}
	if e = out.Close(); e != nil {
		return e
	}
	display, _ := json.MarshalIndent(result, "", "  ")
	fmt.Println(string(display))
	if result.Errors > 0 {
		return errors.New("часть запросов завершилась ошибкой")
	}
	return nil
}
func main() {
	c, e := parse(os.Args[1:])
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(2)
	}
	username, password := os.Getenv("PERF_LOGIN"), os.Getenv("PERF_PASSWORD")
	if username == "" && password == "" {
		username, password = "demo", "demo2026"
	}
	if username == "" || password == "" {
		fmt.Fprintln(os.Stderr, "задайте обе переменные PERF_LOGIN и PERF_PASSWORD")
		os.Exit(2)
	}
	if e = run(c, username, password); e != nil {
		fmt.Fprintln(os.Stderr, e)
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
