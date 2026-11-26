package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/httpapi"
)

func TestRequestID(t *testing.T) {
	generated := regexp.MustCompile(`^[0-9a-f]{32}$`)

	tests := map[string]struct {
		incoming   string // "" = no X-Request-ID header
		wantEchoed string // "" = expect a newly generated ID
	}{
		"incoming ID is echoed":            {incoming: "upstream-7f3a", wantEchoed: "upstream-7f3a"},
		"missing ID is generated":          {},
		"unsafe incoming ID is replaced":   {incoming: "bad id\n{\"level\":\"ERROR\"}"},
		"overlong incoming ID is replaced": {incoming: string(bytes.Repeat([]byte("a"), 200))},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			router := httpapi.NewRouter(logger.New(&logs, logger.LevelInfo, logger.FormatJSON), httpapi.NewHealth(fakeDB{}))
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil)
			if tc.incoming != "" {
				req.Header.Set("X-Request-ID", tc.incoming)
			}
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			got := rec.Header().Get("X-Request-ID")
			if tc.wantEchoed != "" {
				if diff := cmp.Diff(tc.wantEchoed, got); diff != "" {
					t.Fatalf("echoed ID mismatch (-want +got):\n%s", diff)
				}
			} else if !generated.MatchString(got) {
				t.Fatalf("want a generated 32-hex-digit ID, got %q", got)
			}
			if diff := cmp.Diff(got, loggedRequestID(t, logs.Bytes())); diff != "" {
				t.Fatalf("http_request record's request_id mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// loggedRequestID returns request_id from the single http_request log record.
func loggedRequestID(t *testing.T, logs []byte) string {
	t.Helper()
	var record struct {
		Event     string `json:"event_name"`
		RequestID string `json:"request_id"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(logs), &record); err != nil {
		t.Fatalf("want exactly one JSON log record, got %q: %v", logs, err)
	}
	if diff := cmp.Diff("http_request", record.Event); diff != "" {
		t.Fatalf("log record event mismatch (-want +got):\n%s", diff)
	}
	return record.RequestID
}
