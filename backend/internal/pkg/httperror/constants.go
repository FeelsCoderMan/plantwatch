package httperror

import (
	"net/http"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/apperror"
)

// kindStatus is the HTTP status for each failure kind.
var kindStatus = map[apperror.Kind]int{
	apperror.KindInternal:     http.StatusInternalServerError,
	apperror.KindInvalid:      http.StatusBadRequest,
	apperror.KindNotFound:     http.StatusNotFound,
	apperror.KindUnavailable:  http.StatusServiceUnavailable,
	apperror.KindDeviceFailed: http.StatusBadGateway,
	apperror.KindConflict:     http.StatusConflict,
}
