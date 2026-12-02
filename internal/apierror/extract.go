// Package apierror is the one reader of what a vendor's error body says.
//
// Before it, provider.APIError, provider.vendorSaid, gateway.vendorMessage
// and catalog.errorMessage each parsed a body in their own way, and the
// same reply read differently on each path: WorkBuddy's {code,msg} was a
// message to APIError, "msg (code)" to vendorMessage, a bare status to
// vendorSaid and nothing to catalog; Cloudflare's errors[] was a message
// to APIError and raw JSON to vendorMessage.
//
// Extract returns the message the body names, in any shape the vendors
// answer with. A caller keeps its own wording: how long a message is cut,
// what stands in its place when the body names none, and formats like
// "msg (code)". The page and empty-body wording (provider.WebPage,
// provider.Unsaid) is not here: it is not a JSON message, and provider
// already keeps the one copy.
package apierror

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Shape is the part of a body the message came from.
type Shape uint8

const (
	None Shape = iota
	Message
	Msg
	ErrorObject
	ErrorString
	DetailString
	DetailObject
	ErrorsArray
	ErrorsObject
)

func (s Shape) String() string {
	switch s {
	case Message:
		return "message"
	case Msg:
		return "msg"
	case ErrorObject:
		return "error object"
	case ErrorString:
		return "error string"
	case DetailString:
		return "detail string"
	case DetailObject:
		return "detail object"
	case ErrorsArray:
		return "errors array"
	case ErrorsObject:
		return "errors object"
	}
	return "none"
}

// Said is what an error body says. Message is the vendor's own words, as
// sent. Code, Type and Param are the fields a caller may format beside it:
// Code is WorkBuddy's {code} or an error object's code, Type and Param are
// an error object's own.
type Said struct {
	Message string
	Code    string
	Type    string
	Param   string
	Shape   Shape

	// Parseable says the body has the top-level shape provider.APIError has
	// always decoded: an object whose message and msg, when present, are
	// strings, and whose errors, when present, is an array of objects with
	// a string message. APIError declines a body that is not, because its
	// callers depend on the wording it gave such a body before.
	Parseable bool
	// OpaqueDetail says a detail was present but named no message (an
	// array, an empty value, an object without one). APIError suppressed
	// error under such a detail, so it must not take an error or error
	// string found past one.
	OpaqueDetail bool
}

// Extract reads the message an error body names, in this order: errors[]
// (Cloudflare) or errors{} (ModelScope), detail (a FastAPI string or
// object), error (an object then a string), the top-level message, then
// WorkBuddy's msg. A detail that names no message does not hide error for
// the callers that read on; APIError uses OpaqueDetail to keep its old
// wording. The zero Said names none.
func Extract(b []byte) Said {
	var top struct {
		Error   json.RawMessage `json:"error"`
		Message json.RawMessage `json:"message"`
		Msg     json.RawMessage `json:"msg"`
		Detail  json.RawMessage `json:"detail"`
		Errors  json.RawMessage `json:"errors"`
		Code    json.RawMessage `json:"code"`
	}
	if json.Unmarshal(b, &top) != nil {
		return Said{}
	}
	s := Said{Parseable: parseable(b)}

	if said, ok := errorsMessage(top.Errors); ok {
		said.Parseable = s.Parseable
		return said
	}
	detailPresent := len(top.Detail) > 0
	if detailPresent {
		if said, ok := decodeValue(top.Detail, DetailString, DetailObject); ok {
			said.Parseable = s.Parseable
			return said
		}
		s.OpaqueDetail = true
	}
	if said, ok := decodeValue(top.Error, ErrorString, ErrorObject); ok {
		said.Parseable = s.Parseable
		said.OpaqueDetail = detailPresent
		return said
	}
	if msg, ok := stringValue(top.Message); ok && msg != "" {
		s.Message, s.Shape = msg, Message
		return s
	}
	if msg, ok := stringValue(top.Msg); ok && msg != "" {
		s.Message, s.Shape, s.Code = msg, Msg, strings.Trim(string(top.Code), `"`)
	}
	return s
}

// parseable reports whether APIError's historical top-level decode takes
// b. It is stricter than Extract's own decode: a message or msg of another
// type, or errors of another shape, made APIError echo the raw body.
func parseable(b []byte) bool {
	var v struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
		Msg     string          `json:"msg"`
		Detail  json.RawMessage `json:"detail"`
		Errors  []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	return json.Unmarshal(b, &v) == nil
}

// errorsMessage reads Cloudflare's errors[] and ModelScope's errors{}.
func errorsMessage(raw json.RawMessage) (Said, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return Said{}, false
	}
	switch raw[0] {
	case '[':
		var arr []struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(raw, &arr) == nil && len(arr) > 0 && arr[0].Message != "" {
			return Said{Message: arr[0].Message, Shape: ErrorsArray}, true
		}
	case '{':
		var obj struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(raw, &obj) == nil && obj.Message != "" {
			return Said{Message: obj.Message, Shape: ErrorsObject}, true
		}
	}
	return Said{}, false
}

// decodeValue reads an error or detail value: a string, or an object whose
// message, type, code and param are its own fields.
func decodeValue(raw json.RawMessage, strShape, objShape Shape) (Said, bool) {
	if len(raw) == 0 {
		return Said{}, false
	}
	if s, ok := stringValue(raw); ok && s != "" {
		return Said{Message: s, Shape: strShape}, true
	}
	var obj struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    any    `json:"code"`
		Param   string `json:"param"`
	}
	if json.Unmarshal(raw, &obj) == nil && obj.Message != "" {
		said := Said{Message: obj.Message, Type: obj.Type, Param: obj.Param, Shape: objShape}
		if obj.Code != nil {
			said.Code = fmt.Sprint(obj.Code)
		}
		return said, true
	}
	return Said{}, false
}

func stringValue(raw json.RawMessage) (string, bool) {
	var s string
	if len(raw) == 0 || json.Unmarshal(raw, &s) != nil {
		return "", false
	}
	return s, true
}
