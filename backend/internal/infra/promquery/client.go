// Package promquery is the infra wrapper around Prometheus's HTTP API: it
// asks the platform's fixed questions and never forwards a caller's own query.
package promquery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
)

// ErrUnavailable means Prometheus couldn't answer: unreachable, too slow,
// or refusing the query.
var ErrUnavailable = errors.New("prometheus unavailable")

// Client asks one Prometheus.
type Client struct {
	base    string
	timeout time.Duration
	http    *http.Client
}

// NewClient asks the Prometheus at base (e.g. http://prometheus:9090), each
// question bounded by timeout.
func NewClient(base string, timeout time.Duration) *Client {
	return &Client{base: base, timeout: timeout, http: &http.Client{}}
}

// PollSuccess is each Device's share of Polls answered over the last 5
// minutes (0–1). A Device Prometheus has no number for (no data yet, or no
// Polls in the window) is absent.
func (c *Client) PollSuccess(ctx context.Context) (map[device.Device]float64, error) {
	samples, err := c.instant(ctx, pollSuccessQuery)
	if err != nil {
		return nil, err
	}
	out := make(map[device.Device]float64, len(samples))
	for _, s := range samples {
		if v, ok := s.number(); ok {
			out[device.Device(s.Metric.Device)] = v
		}
	}
	return out, nil
}

// instant runs query now and returns its vector.
func (c *Client) instant(ctx context.Context, query string) ([]sample, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	endpoint, err := url.JoinPath(c.base, instantQueryPath) // a base with or without a trailing slash
	if err != nil {
		return nil, fmt.Errorf("build query address: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+url.Values{"query": {query}}.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("build query: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	var a answer
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswerBytes)).Decode(&a); err != nil {
		return nil, fmt.Errorf("%w: read answer: %w", ErrUnavailable, err)
	}
	if resp.StatusCode != http.StatusOK || a.Status != statusSuccess {
		return nil, fmt.Errorf("%w: %d %s", ErrUnavailable, resp.StatusCode, a.Error)
	}
	return a.Data.Result, nil
}

// answer is Prometheus's instant-query answer (a vector).
type answer struct {
	Status string `json:"status"`
	Error  string `json:"error"`
	Data   struct {
		Result []sample `json:"result"`
	} `json:"data"`
}

// sample is one series' value: [unix time, "value"].
type sample struct {
	Metric struct {
		Device string `json:"device"`
	} `json:"metric"`
	Value [2]json.RawMessage `json:"value"`
}

// number is the sample's value, unless it isn't a finite number (NaN when a
// Device had no Polls in the window).
func (s sample) number() (float64, bool) {
	var text string
	if err := json.Unmarshal(s.Value[1], &text); err != nil {
		return 0, false
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}
