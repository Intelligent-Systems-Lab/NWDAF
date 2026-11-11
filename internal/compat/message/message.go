// Package message checks standard messages against the Release 18 OpenAPI of
// their specification and against the clauses that a single message decides
// (architecture section 5, D10). Members and enumeration values that the
// schema does not know are accepted; a message is forwarded as received, so
// the check never changes it.
package message

import (
	"bytes"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Message is one standard message: a body of a request, a response or a
// notification.
type Message struct {
	// clauses are the single-message clauses that the schema does not express.
	clauses []clause
	// compile compiles the body schema once.
	compile func() *jsonschema.Schema
}

// clause reports the violations of one specification clause in a body that
// conforms to the schema.
type clause func(body []byte) []Violation

// newMessage is the message whose body is the schema name of file.
func newMessage(file, name string, clauses ...clause) *Message {
	location := file + "#/components/schemas/" + name
	return &Message{clauses: clauses, compile: sync.OnceValue(func() *jsonschema.Schema {
		return compile(location)
	})}
}

// newArrayMessage is the message whose body is a non-empty array of the
// schema name of file, as the notifications of several services are.
func newArrayMessage(file, name string, clauses ...clause) *Message {
	location := "array-of-" + name + ".json"
	return &Message{clauses: clauses, compile: sync.OnceValue(func() *jsonschema.Schema {
		addArraySchema(location, file+"#/components/schemas/"+name)
		return compile(location)
	})}
}

// Check reports why body does not conform to the message as an
// *InvalidMessageError, or nil when it conforms.
func (m *Message) Check(body []byte) error {
	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(body))
	if err != nil {
		return &InvalidMessageError{Violations: []Violation{{Reason: "the body is not JSON: " + err.Error()}}}
	}
	if err = m.compile().Validate(instance); err != nil {
		return &InvalidMessageError{Violations: schemaViolations(err)}
	}
	var violations []Violation
	for _, check := range m.clauses {
		violations = append(violations, check(body)...)
	}
	if len(violations) > 0 {
		return &InvalidMessageError{Violations: violations}
	}
	return nil
}
