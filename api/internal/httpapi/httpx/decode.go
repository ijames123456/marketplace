package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
)

// MaxBodyBytes caps a request body. A product is a few hundred bytes; 64 KiB
// leaves generous room (descriptions can be 2000 characters = up to 8 KB of
// UTF-8) while stopping a client from making the server buffer gigabytes.
const MaxBodyBytes = 64 << 10

// bodyError is a request-body problem already translated to an HTTP status.
// Its message is safe to show to the caller.
type bodyError struct {
	status int
	msg    string
}

// Error makes *bodyError satisfy the error interface. It takes no arguments
// and returns the caller-safe message.
func (e *bodyError) Error() string { return e.msg }

// ReadBody decodes the body of r into dst, a pointer, with the rules of
// decodeJSON. It returns true on success. Otherwise it writes the problem to w
// (500 for an error that is not a *bodyError) and returns false; the caller
// must then stop. decodeJSON returns only *bodyError today: the 500 branch
// guards against a future change to it.
func (rs Responder) ReadBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	err := decodeJSON(w, r, dst)
	if err == nil {
		return true
	}
	var be *bodyError
	if !errors.As(err, &be) {
		rs.Error(w, r, err) // unknown failure: never carry on with a half-read body
		return false
	}
	WriteProblem(w, r, be.status, be.msg, nil)
	return false
}

// decodeJSON reads the request body into dst as strictly as it can:
//
//   - Content-Type must be application/json            (else 415)
//   - at most MaxBodyBytes                              (else 413)
//   - must be valid JSON of the right types             (else 400)
//   - no unknown fields: a typo like "pirce" is an error, not silently ignored
//   - exactly ONE JSON value: trailing data is an error
//
// w is needed by http.MaxBytesReader; r supplies the headers and body; dst
// must be a pointer to the target value.
// It returns a *bodyError, or nil.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return &bodyError{http.StatusUnsupportedMediaType, `Content-Type must be application/json`}
	}

	// MaxBytesReader (not io.LimitReader): it returns a *http.MaxBytesError once
	// the limit is crossed, and tells the server to close the connection
	// instead of reading the rest of an oversized upload.
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return classifyDecodeError(err)
	}
	// A second Decode must hit the end of the body. Otherwise `{"a":1} {"b":2}`
	// (or garbage after the object) would be accepted with the tail ignored.
	return checkEndOfBody(dec.Decode(&struct{}{}))
}

// checkEndOfBody judges err, the result of the Decode that should hit the end
// of the body. It returns nil for io.EOF (nothing followed the value), a 413
// *bodyError when the trailing data crossed the size limit, and a 400
// *bodyError for any other trailing data.
//
// The return type is error, not *bodyError, on purpose: a nil *bodyError
// stored in an error interface would NOT compare equal to nil.
func checkEndOfBody(err error) error {
	if errors.Is(err, io.EOF) {
		return nil
	}
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		return classifyDecodeError(err)
	}
	return &bodyError{http.StatusBadRequest, "request body must contain a single JSON object"}
}

// classifyDecodeError turns err, a failed json.Decoder.Decode, into a
// *bodyError with the matching status and a caller-safe message. It never
// returns nil.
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
		return typeErrorProblem(typeErr)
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

// typeErrorProblem describes a JSON value of the wrong type. It returns a 400
// *bodyError that names the field when typeErr knows it; without a field the
// top-level value itself was wrong (for example an array instead of an object).
func typeErrorProblem(typeErr *json.UnmarshalTypeError) *bodyError {
	if typeErr.Field != "" {
		return &bodyError{http.StatusBadRequest,
			fmt.Sprintf("field %q has the wrong type (expected %s)", typeErr.Field, typeErr.Type)}
	}
	return &bodyError{http.StatusBadRequest, "request body must be a JSON object"}
}
