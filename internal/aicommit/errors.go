package aicommit

import (
	"errors"
	"fmt"
)

var (
	errInvalidEndpoint  = errors.New("the endpoint is not a valid URL")
	errInsecureEndpoint = errors.New("the endpoint must use https (plain http is only allowed for this machine)")
	// ErrNotFound is a Keychain lookup that found nothing.
	ErrNotFound = errors.New("no key saved")
	// ErrUnsupported is returned where there is no Keychain.
	ErrUnsupported = errors.New("the Keychain is only available on macOS")
	// ErrEmptyDraft is a reply with no usable message.
	ErrEmptyDraft = errors.New("the model returned no message")
)

// RequestError is a request the endpoint answered with a failure, or that
// never reached it.
type RequestError struct {
	Host   string
	Status int    // HTTP status; 0 when the request never got an answer
	Detail string // the endpoint's own message, trimmed; no request content
	Err    error
}

func (e *RequestError) Error() string {
	switch {
	case e.Status != 0 && e.Detail != "":
		return fmt.Sprintf("%s answered %d: %s", e.Host, e.Status, e.Detail)
	case e.Status != 0:
		return fmt.Sprintf("%s answered %d", e.Host, e.Status)
	case e.Err != nil:
		return fmt.Sprintf("could not reach %s: %v", e.Host, e.Err)
	}
	return "could not reach " + e.Host
}

func (e *RequestError) Unwrap() error { return e.Err }
