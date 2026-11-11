package backend

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
)

// Responses is the response surface that the OpenAPI of one operation
// declares. Error statuses fall under the "default" response of every
// operation and always conform.
type Responses struct {
	// Success maps each declared success status to the check of its body; a
	// nil check means the status carries no body.
	Success map[int]func([]byte) error
	// Redirect reports whether the operation declares 307 and 308.
	Redirect bool
}

// Created is the success of a create: 201 with the resource and its Location.
func Created(check func([]byte) error) Responses {
	return Responses{Success: map[int]func([]byte) error{http.StatusCreated: check}}
}

// Updated is the success of an update: 200 with the resource, or 204.
func Updated(check func([]byte) error) Responses {
	return Responses{
		Success:  map[int]func([]byte) error{http.StatusOK: check, http.StatusNoContent: nil},
		Redirect: true,
	}
}

// NoContent is the success of a delete or a notification: 204.
func NoContent() Responses {
	return Responses{Success: map[int]func([]byte) error{http.StatusNoContent: nil}, Redirect: true}
}

// Check reports why a response with status, contentType, location and body
// does not conform to the operation, or nil when it does.
func (r Responses) Check(status int, contentType, location string, body []byte) error {
	if status >= http.StatusBadRequest {
		return nil
	}
	if r.Redirect && (status == http.StatusTemporaryRedirect || status == http.StatusPermanentRedirect) {
		if location == "" {
			return fmt.Errorf("status %d has no Location", status)
		}
		return nil
	}
	checkBody, declared := r.Success[status]
	if !declared {
		return fmt.Errorf("status %d is not declared for the operation", status)
	}
	if status == http.StatusCreated && location == "" {
		return errors.New("status 201 has no Location")
	}
	if checkBody == nil {
		if len(body) != 0 {
			return fmt.Errorf("status %d carries a body", status)
		}
		return nil
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != "application/json" {
		return fmt.Errorf("status %d body is not application/json", status)
	}
	return checkBody(body)
}

// Body adapts a parser of a standard type to the check of a body.
func Body[T any](parse func([]byte) (T, error)) func([]byte) error {
	return func(body []byte) error {
		_, err := parse(body)
		return err
	}
}
