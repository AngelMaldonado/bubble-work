package bubble

import (
	"errors"
	"net/http"

	"github.com/pocketbase/pocketbase/core"
)

// What went wrong, as the doors answer it. An operation wraps its error with
// a kind (Forbidden, Invalid, NotFound…) or returns one of the sentinels
// (ErrDenied, ErrConflict, ErrNotAPerson); Fail turns any of them into the
// right HTTP status, once, for every route. The MCP door has no status: it
// renders the same error's text in the instance's language.
//
// The message keeps travelling inside the error, so a translatable one
// (i18n.Errorf) is still rendered in the request's language at the edge
// (registerLanguage).

// Kind is what kind of failure an error is.
type Kind int

const (
	// KindInvalid: the request is wrong (400). The default.
	KindInvalid Kind = iota
	// KindDenied: invisible to this person (404), as the collection rules
	// answer: a 404 tells nothing about what exists.
	KindDenied
	// KindForbidden: visible, but not theirs to do (403).
	KindForbidden
	// KindNotFound: it does not exist (404).
	KindNotFound
	// KindConflict: somebody changed it since it was read (409).
	KindConflict
)

type kindErr struct {
	kind Kind
	err  error
}

func (e *kindErr) Error() string { return e.err.Error() }
func (e *kindErr) Unwrap() error { return e.err }

func withKind(k Kind, err error) error {
	if err == nil {
		return nil
	}
	return &kindErr{kind: k, err: err}
}

// Forbidden marks an error as "not yours to do" (403).
func Forbidden(err error) error { return withKind(KindForbidden, err) }

// Invalid marks an error as "the request is wrong" (400).
func Invalid(err error) error { return withKind(KindInvalid, err) }

// NotFound marks an error as "it does not exist" (404).
func NotFound(err error) error { return withKind(KindNotFound, err) }

// KindOf is an error's kind: its mark if it has one, the sentinels' own, and
// otherwise Invalid.
func KindOf(err error) Kind {
	var k *kindErr
	switch {
	case errors.As(err, &k):
		return k.kind
	case errors.Is(err, ErrDenied):
		return KindDenied
	case errors.Is(err, ErrConflict):
		return KindConflict
	case errors.Is(err, ErrNotAPerson):
		return KindForbidden
	}
	return KindInvalid
}

// Fail answers a route's error with the status its kind says. A denied one
// says only "not found", like the collection rules.
func Fail(e *core.RequestEvent, err error) error {
	switch KindOf(err) {
	case KindDenied:
		return e.NotFoundError("not found", nil)
	case KindNotFound:
		return e.NotFoundError(err.Error(), err)
	case KindForbidden:
		return e.ForbiddenError(err.Error(), err)
	case KindConflict:
		return e.Error(http.StatusConflict, err.Error(), err)
	}
	return e.BadRequestError(err.Error(), err)
}
