package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
)

// maxBodyBytes caps a request body. A product is a few hundred bytes; 64 KiB
// leaves generous room (descriptions can be 2000 characters = up to 8 KB of
// UTF-8) while stopping a client from making the server buffer gigabytes.
const maxBodyBytes = 64 << 10

// bodyError is a request-body problem already translated to an HTTP status.
// Its message is safe to show to the caller.
type bodyError struct {
	status int
	msg    string
}

func (e *bodyError) Error() string { return e.msg }

// decodeJSON reads the request body into dst as strictly as it can:
//
//   - Content-Type must be application/json            (else 415)
//   - at most maxBodyBytes                              (else 413)
//   - must be valid JSON of the right types             (else 400)
//   - no unknown fields: a typo like "pirce" is an error, not silently ignored
//   - exactly ONE JSON value: trailing data is an error
//
// It returns a *bodyError, or nil.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return &bodyError{http.StatusUnsupportedMediaType, `Content-Type must be application/json`}
	}

	// MaxBytesReader (not io.LimitReader): it returns a *http.MaxBytesError once
	// the limit is crossed, and tells the server to close the connection
	// instead of reading the rest of an oversized upload.
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return classifyDecodeError(err)
	}
	// A second Decode must hit the end of the body. Otherwise `{"a":1} {"b":2}`
	// (or garbage after the object) would be accepted with the tail ignored.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return classifyDecodeError(err)
		}
		return &bodyError{http.StatusBadRequest, "request body must contain a single JSON object"}
	}
	return nil
}

func classifyDecodeError(err error) *bodyError {
	var (
		syntaxErr *json.SyntaxError
		typeErr   *json.UnmarshalTypeError
		tooBig    *http.MaxBytesError
	)
	switch {
	case errors.As(err, &tooBig):
		return &bodyError{http.StatusRequestEntityTooLarge,
			fmt.Sprintf("request body must be at most %d bytes", tooBig.Limit)}
	case errors.Is(err, io.EOF):
		return &bodyError{http.StatusBadRequest, "request body must not be empty"}
	case errors.Is(err, io.ErrUnexpectedEOF), errors.As(err, &syntaxErr):
		return &bodyError{http.StatusBadRequest, "request body is not valid JSON"}
	case errors.As(err, &typeErr):
		if typeErr.Field != "" {
			return &bodyError{http.StatusBadRequest,
				fmt.Sprintf("field %q has the wrong type (expected %s)", typeErr.Field, typeErr.Type)}
		}
		return &bodyError{http.StatusBadRequest, "request body must be a JSON object"}
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		// encoding/json has no typed error for this case; the text is the only
		// signal. It only repeats the caller's own field name.
		return &bodyError{http.StatusBadRequest, "request body contains an unknown field: " +
			strings.TrimPrefix(err.Error(), "json: unknown field ")}
	default:
		// Includes read errors such as a dropped connection. Say nothing specific.
		return &bodyError{http.StatusBadRequest, "request body could not be read"}
	}
}
