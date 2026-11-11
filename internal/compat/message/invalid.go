package message

import (
	"errors"
	"net/http"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/language"
	textmessage "golang.org/x/text/message"

	"github.com/free5gc/openapi/models"
)

// Causes of TS 29.500 Table 5.2.7.2-1 for a message that does not conform.
const (
	CauseInvalidMsgFormat   = "INVALID_MSG_FORMAT"
	CauseMandatoryIEMissing = "MANDATORY_IE_MISSING"
	invalidDetail           = "the message does not conform to its OpenAPI or to a single-message clause"
)

// Violation is one way in which a message does not conform.
type Violation struct {
	// Param is the JSON pointer of the member (TS 29.571 InvalidParam).
	Param  string
	Reason string
	// Missing reports a mandatory member, or a conditional one that the
	// message requires, that is absent.
	Missing bool
}

// InvalidMessageError reports the violations of a message.
type InvalidMessageError struct {
	Violations []Violation
}

func (e *InvalidMessageError) Error() string {
	reasons := make([]string, 0, len(e.Violations))
	for _, violation := range e.Violations {
		reasons = append(reasons, strings.TrimSpace(violation.Param+" "+violation.Reason))
	}
	return strings.Join(reasons, "; ")
}

// Cause is MANDATORY_IE_MISSING when the first violation is a missing member,
// and INVALID_MSG_FORMAT otherwise (TS 29.500 section 5.2.7.2).
func (e *InvalidMessageError) Cause() string {
	if len(e.Violations) > 0 && e.Violations[0].Missing {
		return CauseMandatoryIEMissing
	}
	return CauseInvalidMsgFormat
}

// Problem is the 400 that rejects a message for err, which Check returned.
func Problem(err error) *models.ProblemDetails {
	invalid := &InvalidMessageError{Violations: []Violation{{Reason: err.Error()}}}
	errors.As(err, &invalid)
	params := make([]models.InvalidParam, 0, len(invalid.Violations))
	for _, violation := range invalid.Violations {
		params = append(params, models.InvalidParam{Param: violation.Param, Reason: violation.Reason})
	}
	return &models.ProblemDetails{
		Status:        http.StatusBadRequest,
		Cause:         invalid.Cause(),
		Detail:        invalidDetail,
		InvalidParams: params,
	}
}

var printer = textmessage.NewPrinter(language.English)

// schemaViolations are the violations that err, a schema validation error,
// reports.
func schemaViolations(err error) []Violation {
	var invalid *jsonschema.ValidationError
	if !errors.As(err, &invalid) {
		return []Violation{{Reason: err.Error()}}
	}
	var violations []Violation
	collect(invalid, &violations)
	return violations
}

// collect appends the violations under e. It descends through the errors that
// only group others; a failed anyOf or oneOf is one violation of the member
// it applies to, missing when every alternative misses a member.
func collect(e *jsonschema.ValidationError, violations *[]Violation) {
	location := pointer(e.InstanceLocation)
	switch k := e.ErrorKind.(type) {
	case *kind.Required:
		for _, name := range k.Missing {
			*violations = append(*violations, Violation{
				Param: location + "/" + escape(name), Reason: "is mandatory", Missing: true,
			})
		}
	case *kind.Schema, *kind.Reference, *kind.AllOf, *kind.Group:
		for _, cause := range e.Causes {
			collect(cause, violations)
		}
	case *kind.AnyOf, *kind.OneOf:
		if missing := alternativesMissing(e); missing != "" {
			*violations = append(*violations, Violation{
				Param: location, Reason: "requires " + missing, Missing: true,
			})
			return
		}
		*violations = append(*violations, Violation{Param: location, Reason: k.LocalizedString(printer)})
	default:
		*violations = append(*violations, Violation{Param: location, Reason: k.LocalizedString(printer)})
	}
}

// alternativesMissing describes the members that the alternatives of a
// failed anyOf or oneOf miss, or is empty when an alternative failed
// otherwise.
func alternativesMissing(e *jsonschema.ValidationError) string {
	if len(e.Causes) == 0 {
		return ""
	}
	location := pointer(e.InstanceLocation)
	alternatives := make([]string, 0, len(e.Causes))
	for _, cause := range e.Causes {
		var violations []Violation
		collect(cause, &violations)
		names := make([]string, 0, len(violations))
		for _, violation := range violations {
			if !violation.Missing {
				return ""
			}
			names = append(names, strings.TrimPrefix(violation.Param, location+"/"))
		}
		alternatives = append(alternatives, strings.Join(names, " and "))
	}
	return strings.Join(alternatives, ", or ")
}

func pointer(tokens []string) string {
	var b strings.Builder
	for _, token := range tokens {
		b.WriteString("/" + escape(token))
	}
	return b.String()
}

// escape encodes token as a JSON pointer reference token (RFC 6901).
func escape(token string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(token)
}
