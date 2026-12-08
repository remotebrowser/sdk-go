package remotebrowser

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

var (
	ErrBadRequest          = errors.New("remotebrowser: bad request")
	ErrAuthentication      = errors.New("remotebrowser: authentication failed")
	ErrPermissionDenied    = errors.New("remotebrowser: permission denied")
	ErrNotFound            = errors.New("remotebrowser: not found")
	ErrConflict            = errors.New("remotebrowser: conflict")
	ErrUnprocessableEntity = errors.New("remotebrowser: unprocessable entity")
	ErrRateLimit           = errors.New("remotebrowser: rate limit")
	ErrInternalServer      = errors.New("remotebrowser: internal server error")

	ErrConnection      = errors.New("remotebrowser: connection error")
	ErrTimeout         = errors.New("remotebrowser: request timed out")
	ErrMissingConfig   = errors.New("remotebrowser: missing config")
	ErrInvalidArgument = errors.New("remotebrowser: invalid argument")
	ErrInvalidResponse = errors.New("remotebrowser: invalid response body")
)

type APIError struct {
	StatusCode int
	Body       any
	Header     http.Header
}

func newAPIError(status int, raw []byte, header http.Header) *APIError {
	return &APIError{StatusCode: status, Body: parseBody(raw), Header: header}
}

func parseBody(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return string(raw)
	}
	return value
}

const maxBodyLengthInMessage = 200

func (e *APIError) Error() string {
	detail := shortenToOneLine(e.detail(), maxBodyLengthInMessage)
	if detail == "" {
		return fmt.Sprintf("remotebrowser: %d status code (no body)", e.StatusCode)
	}
	return fmt.Sprintf("remotebrowser: %d %s", e.StatusCode, detail)
}

func shortenToOneLine(text string, maxLength int) string {
	oneLine := strings.Join(strings.Fields(text), " ")
	if runes := []rune(oneLine); len(runes) > maxLength {
		return string(runes[:maxLength]) + "…"
	}
	return oneLine
}

func (e *APIError) detail() string {
	switch body := e.Body.(type) {
	case nil:
		return ""
	case string:
		return body
	case map[string]any:
		for _, key := range []string{"error", "message"} {
			if text, ok := body[key].(string); ok && text != "" {
				return text
			}
		}
	}
	encoded, _ := json.Marshal(e.Body)
	return string(encoded)
}

func (e *APIError) Is(target error) bool {
	kind := statusError(e.StatusCode)
	return kind != nil && target == kind
}

func statusError(status int) error {
	switch {
	case status == http.StatusBadRequest:
		return ErrBadRequest
	case status == http.StatusUnauthorized:
		return ErrAuthentication
	case status == http.StatusForbidden:
		return ErrPermissionDenied
	case status == http.StatusNotFound:
		return ErrNotFound
	case status == http.StatusConflict:
		return ErrConflict
	case status == http.StatusUnprocessableEntity:
		return ErrUnprocessableEntity
	case status == http.StatusTooManyRequests:
		return ErrRateLimit
	case status >= 500:
		return ErrInternalServer
	}
	return nil
}

func shouldRetry(err error) bool {
	if errors.Is(err, ErrConnection) || errors.Is(err, ErrTimeout) {
		return true
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	status := apiErr.StatusCode
	return status == http.StatusRequestTimeout || status == http.StatusTooManyRequests || status >= 500
}
