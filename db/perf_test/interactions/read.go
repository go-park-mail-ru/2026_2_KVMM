package main

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"sync"
	"time"

	"kvmm/db/perf_test/progress"
)

type readLatency struct {
	Mean float64 `json:"mean"`
	P50  float64 `json:"p50"`
	P95  float64 `json:"p95"`
	P99  float64 `json:"p99"`
	Max  float64 `json:"max"`
}
type readReport struct {
	Target                  string         `json:"target"`
	StartedUTC              string         `json:"started_utc"`
	Requested               int            `json:"requested"`
	Success                 int            `json:"success"`
	Errors                  int            `json:"errors"`
	Statuses                map[string]int `json:"statuses"`
	Workers                 int            `json:"workers"`
	TargetRPS               float64        `json:"target_rps"`
	DurationSeconds         float64        `json:"duration_seconds"`
	ActualRPS               float64        `json:"actual_rps"`
	SuccessfulRPS           float64        `json:"successful_rps"`
	LatencyMS               readLatency    `json:"latency_ms"`
	SamplePostUIDs          []string       `json:"sample_post_uids"`
	SamplePreparedPostCount int            `json:"sample_prepared_post_count"`
}

// readFeed measures the first page after preparing interactions. Throttling time
// is excluded from latency but included in elapsed time and throughput.
func readFeed(r *runner, s session, targets []string, count, workers int, rate float64) *readReport {
	started := time.Now()
	report := &readReport{Target: r.base + "/api/feed?limit=10", StartedUTC: started.UTC().Format(time.RFC3339Nano), Requested: count, Workers: workers, TargetRPS: rate, Statuses: map[string]int{}}
	prepared := make(map[string]bool, len(targets))
	for _, id := range targets {
		prepared[id] = true
	}
	var mu, paceMu sync.Mutex
	next := started
	times := make([]float64, 0, count)
	sampled := false
	bar := progress.New("Чтение ленты", count)
	parallel(count, workers, func(_ int) {
		defer bar.Add()
		paceMu.Lock()
		slot := next
		if now := time.Now(); now.After(slot) {
			slot = now
		}
		next = slot.Add(time.Duration(float64(time.Second) / rate))
		paceMu.Unlock()
		time.Sleep(time.Until(slot))
		before := time.Now()
		status, body, _, err := r.request("GET", "/api/feed?limit=10", nil, s)
		elapsed := time.Since(before).Seconds() * 1000
		key := strconv.Itoa(status)
		var feed feedResponse
		if err != nil {
			key = "network_error"
		} else if status == 200 && json.Unmarshal(body, &feed) != nil {
			key = "invalid_response"
		}
		mu.Lock()
		defer mu.Unlock()
		times = append(times, elapsed)
		report.Statuses[key]++
		if key == "200" {
			report.Success++
			if !sampled {
				sampled = true
				report.SamplePostUIDs = make([]string, 0, len(feed.Posts))
				for _, p := range feed.Posts {
					report.SamplePostUIDs = append(report.SamplePostUIDs, p.UID)
					if prepared[p.UID] {
						report.SamplePreparedPostCount++
					}
				}
			}
		}
	})
	bar.Finish()
	report.DurationSeconds = time.Since(started).Seconds()
	report.Errors = count - report.Success
	if report.DurationSeconds > 0 {
		report.ActualRPS = float64(count) / report.DurationSeconds
		report.SuccessfulRPS = float64(report.Success) / report.DurationSeconds
	}
	sort.Float64s(times)
	sum := 0.0
	for _, v := range times {
		sum += v
	}
	if len(times) > 0 {
		pct := func(n float64) float64 { return times[int(math.Ceil(float64(len(times))*n))-1] }
		report.LatencyMS = readLatency{Mean: sum / float64(len(times)), P50: pct(.50), P95: pct(.95), P99: pct(.99), Max: times[len(times)-1]}
	}
	return report
}
