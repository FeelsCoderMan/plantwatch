package promquery

// pollSuccessQuery is the one question asked: each Device's share of Polls
// answered over the last 5 minutes. Fixed: callers can't send their own.
const pollSuccessQuery = `sum by (device) (rate(plantwatch_polls_total{outcome="ok"}[5m])) / sum by (device) (rate(plantwatch_polls_total[5m]))`

// instantQueryPath is Prometheus's instant-query endpoint.
const instantQueryPath = "/api/v1/query"

// statusSuccess is the status of an answer Prometheus could give.
const statusSuccess = "success"

// maxAnswerBytes bounds how much of an answer is read.
const maxAnswerBytes = 1 << 20
