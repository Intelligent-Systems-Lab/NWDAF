// Package message decodes the standard messages that Go receives, sends and
// forwards, and lists the members that a request or a notification lacks
// although its OpenAPI marks them required, as free5GC UDM does (D25). A
// message decodes into the free5GC openapi type when there is one and into
// the Release 18 type in models.go otherwise. Members and enumeration values
// that the type does not know are accepted; Go forwards a message as
// received, so decoding never changes it.
package message

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/free5gc/openapi"
	"github.com/free5gc/openapi/models"
)

// Causes of TS 29.500 Table 5.2.7.2-1 for a message that Go does not accept.
const (
	CauseInvalidMsgFormat   = "INVALID_MSG_FORMAT"
	CauseMandatoryIEMissing = "MANDATORY_IE_MISSING"
)

const jsonMediaType = "application/json"

// Message is a standard message whose body decodes into a T.
type Message[T any] struct {
	// missing lists the members of a decoded body that the OpenAPI marks
	// required and that are absent, as JSON pointers without the leading
	// "/"; nil when the OpenAPI requires none.
	missing func(*T) []string
}

// Decode decodes body, a JSON value, into a T; a body that does not decode
// is answered 400 INVALID_MSG_FORMAT.
func Decode[T any](body []byte) (T, *models.ProblemDetails) {
	var value T
	if err := openapi.Deserialize(&value, body, jsonMediaType); err != nil {
		return value, notDecodable(err)
	}
	return value, nil
}

// Decode decodes body, a request or a notification, and answers 400
// MANDATORY_IE_MISSING with every required member that it lacks.
func (m Message[T]) Decode(body []byte) (T, *models.ProblemDetails) {
	value, problem := Decode[T](body)
	if problem != nil || m.missing == nil {
		return value, problem
	}
	if missing := m.missing(&value); len(missing) > 0 {
		return value, missingProblem(missing)
	}
	return value, nil
}

// Check is Decode without the decoded value.
func (m Message[T]) Check(body []byte) *models.ProblemDetails {
	_, problem := m.Decode(body)
	return problem
}

// DecodeResponse reports why body, a response of contentType, does not
// decode. A response is only decoded; its required members are not checked.
func (m Message[T]) DecodeResponse(contentType string, body []byte) error {
	var value T
	return openapi.Deserialize(&value, body, contentType)
}

// notDecodable is the 400 for a body that does not decode. The decoding
// error names the member at fault, but not the index of the array items on
// its path, so it is the detail rather than a JSON pointer in invalidParams.
func notDecodable(err error) *models.ProblemDetails {
	return &models.ProblemDetails{
		Title:  "Malformed request syntax",
		Status: http.StatusBadRequest,
		Detail: "[Request Body] " + err.Error(),
		Cause:  CauseInvalidMsgFormat,
	}
}

// missingProblem is the 400 for the required members missing, as free5GC UDM
// answers it, with a JSON pointer for each member in invalidParams.
func missingProblem(missing []string) *models.ProblemDetails {
	params := make([]models.InvalidParam, 0, len(missing))
	for _, name := range missing {
		params = append(params, models.InvalidParam{Param: "/" + name, Reason: "is missing"})
	}
	return &models.ProblemDetails{
		Title:         "Missing or invalid parameter",
		Status:        http.StatusBadRequest,
		Detail:        "Mandatory IE [" + strings.Join(missing, ", ") + "] is missing",
		Cause:         CauseMandatoryIEMissing,
		InvalidParams: params,
	}
}

// ie is a member that the OpenAPI marks required, and whether a decoded
// message lacks it.
type ie struct {
	name   string
	absent bool
}

// absent lists the names of the members that are absent.
func absent(ies ...ie) []string {
	var names []string
	for _, member := range ies {
		if member.absent {
			names = append(names, member.name)
		}
	}
	return names
}

// eachMissing lists the members that missing reports for each item of a body
// that is an array, prefixed by the index of the item.
func eachMissing[T any](items []T, missing func(*T) []string) []string {
	var names []string
	for i := range items {
		for _, name := range missing(&items[i]) {
			names = append(names, strconv.Itoa(i)+"/"+name)
		}
	}
	return names
}
