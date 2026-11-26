// Package httperror is the toolkit's HTTP response rules every server here shares,
// whatever its router: which status each failure kind gets, the body of
// error codes, and the status classes logging goes by (CODING_STANDARDS §8).
package httperror

import (
	"net/http"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/apperror"
)

// StatusFor is the HTTP status for a failure kind; an unknown kind is a 500.
func StatusFor(kind apperror.Kind) int {
	if status, ok := kindStatus[kind]; ok {
		return status
	}
	return http.StatusInternalServerError
}

// ProblemsBody is the body for a failure: nil unless it carries problems;
// one problem as an object, several as an array.
func ProblemsBody(err *apperror.Error) any {
	problems := err.Problems()
	if only, ok := onlyProblem(problems); ok {
		return only
	}
	if hasProblems(problems) {
		return problems
	}
	return nil
}

// IsServerError reports whether status is in the 5xx class.
func IsServerError(status int) bool {
	return status >= http.StatusInternalServerError
}

// IsClientError reports whether status is in the 4xx class.
func IsClientError(status int) bool {
	return status >= http.StatusBadRequest && status < http.StatusInternalServerError
}

// hasProblems reports whether any problem was recorded.
func hasProblems(problems []apperror.Problem) bool {
	return len(problems) > 0
}

// onlyProblem returns the single problem when there is exactly one.
func onlyProblem(problems []apperror.Problem) (apperror.Problem, bool) {
	if len(problems) != 1 {
		return apperror.Problem{}, false
	}
	return problems[0], true
}
