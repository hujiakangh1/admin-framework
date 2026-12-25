package transport

import "errors"

// ErrNotImplemented marks a business connector call whose external API has
// not been implemented yet. Callers report it as "connector not ready"
// instead of treating the run as a remote failure of a working connector.
var ErrNotImplemented = errors.New("connector_not_ready")

// Class says what a caller may do after a failed connector call.
type Class string

const (
	// ClassTransient failures may succeed later; nothing was changed.
	ClassTransient Class = "transient"
	// ClassUnknown means a write was sent but its outcome is not known, so the
	// caller must look the document up before sending it again.
	ClassUnknown Class = "unknown"
	// ClassRejected means the remote system refused this request; repeating it
	// unchanged cannot help.
	ClassRejected Class = "rejected"
	// ClassConnection means the connection itself is broken (address, login,
	// configuration), so every other request would fail too.
	ClassConnection Class = "connection"
)

// Error adds a class, the remote error code and the HTTP status of a refused
// request (both 0 if none) to an error without changing its text.
type Error struct {
	Class  Class
	Code   int
	Status int
	Err    error
}

func (e *Error) Error() string { return e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

// WithClass returns nil for a nil err.
func WithClass(class Class, err error) error {
	if err == nil {
		return nil
	}
	return &Error{Class: class, Err: err}
}

// ClassOf returns "" when err carries no class.
func ClassOf(err error) Class {
	var classified *Error
	if errors.As(err, &classified) {
		return classified.Class
	}
	return ""
}

// CodeOf returns the remote error code, 0 when there is none.
func CodeOf(err error) int {
	var classified *Error
	if errors.As(err, &classified) {
		return classified.Code
	}
	return 0
}

// StatusOf returns the HTTP status of a refused request, 0 when there is none.
func StatusOf(err error) int {
	var classified *Error
	if errors.As(err, &classified) {
		return classified.Status
	}
	return 0
}
