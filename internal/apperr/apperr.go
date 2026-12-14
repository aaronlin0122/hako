// Package apperr names the failures a person can act on. The server sends
// only an error's code and parameters; the web client holds the text for each
// code in every language it speaks.
package apperr

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
)

// Kind is what sort of failure an error is. The API layer turns it into an
// HTTP status; nothing else here knows about HTTP.
type Kind int

const (
	Invalid         Kind = iota // the input is wrong
	NotFound                    // the thing asked for does not exist
	Conflict                    // the current state does not allow it
	Forbidden                   // this person may not do it
	Unauthenticated             // who is asking is not known
	Gone                        // a link or step that has expired
	TooMany                     // too many tries; wait
	TooLarge                    // over a size limit
	Incomplete                  // the request arrived cut short
	Unavailable                 // a part of this server cannot do it now
	Upstream                    // a service elsewhere did not answer
	Internal                    // a fault in the server
)

// Error is a failure with a stable code, such as "work_not_found". Params
// fill the placeholders of the message the client shows for the code.
type Error struct {
	Kind   Kind
	Code   string
	Params map[string]any
	base   *Error
}

var (
	mu    sync.Mutex
	codes = map[string]*Error{}
)

// ErrInternal is a fault in the server; the details are only in the log.
var ErrInternal = New(Internal, "internal")

// New defines an error code. Codes are snake_case and unique.
func New(kind Kind, code string) *Error {
	mu.Lock()
	defer mu.Unlock()
	if _, ok := codes[code]; ok {
		panic("apperr: code defined twice: " + code)
	}
	e := &Error{Kind: kind, Code: code}
	codes[code] = e
	return e
}

// Codes lists every defined code, sorted.
func Codes() []string {
	mu.Lock()
	defer mu.Unlock()
	return slices.Sorted(maps.Keys(codes))
}

// With returns e with parameters, given as name, value pairs. The result
// still matches e with errors.Is.
func (e *Error) With(pairs ...any) *Error {
	params := maps.Clone(e.Params)
	if params == nil {
		params = make(map[string]any, len(pairs)/2)
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		params[pairs[i].(string)] = pairs[i+1]
	}
	return &Error{Kind: e.Kind, Code: e.Code, Params: params, base: e.root()}
}

// Is matches errors of the same code: one made by With matches the error it
// was made from, whatever the parameters.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.root() == e.root()
}

func (e *Error) root() *Error {
	if e.base != nil {
		return e.base
	}
	return e
}

func (e *Error) Error() string {
	if len(e.Params) == 0 {
		return e.Code
	}
	parts := make([]string, 0, len(e.Params))
	for _, k := range slices.Sorted(maps.Keys(e.Params)) {
		parts = append(parts, fmt.Sprintf("%s=%v", k, e.Params[k]))
	}
	return e.Code + " (" + strings.Join(parts, ", ") + ")"
}

// Coder is implemented by error types that carry more than a code, such as
// a lock's end time, and can say which code they are.
type Coder interface {
	error
	AppError() *Error
}

// Encode stores err for later display: its code and parameters as JSON, or
// ErrInternal's code for an error without one.
func Encode(err error) string {
	e, ok := From(err)
	if !ok {
		e = ErrInternal
	}
	b, _ := json.Marshal(stored{e.Code, e.Params})
	return string(b)
}

// Decode reads what Encode stored. Anything else reads as ErrInternal.
func Decode(s string) *Error {
	var st stored
	if json.Unmarshal([]byte(s), &st) != nil {
		return ErrInternal
	}
	mu.Lock()
	e, ok := codes[st.Code]
	mu.Unlock()
	switch {
	case !ok:
		return ErrInternal
	case len(st.Params) > 0:
		return e.With(paramPairs(st.Params)...)
	}
	return e
}

func paramPairs(params map[string]any) []any {
	pairs := make([]any, 0, 2*len(params))
	for k, v := range params {
		pairs = append(pairs, k, v)
	}
	return pairs
}

type stored struct {
	Code   string         `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

// From finds the coded error in err's chain.
func From(err error) (*Error, bool) {
	var c Coder
	var e *Error
	switch {
	case errors.As(err, &c):
		return c.AppError(), true
	case errors.As(err, &e):
		return e, true
	}
	return nil, false
}

// Names is a parameter naming what failed, of perhaps many: the first three
// and "…" for the rest, so a long list does not fill the page. A count
// parameter beside it says how many there were.
func Names(names []string) string {
	if len(names) > 3 {
		names = append(names[:3:3], "…")
	}
	return strings.Join(names, ", ")
}
