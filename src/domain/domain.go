// Package domain holds what the domain packages recipes, extraction and accounts share.
package domain

import (
	"errors"
	"time"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrForbidden = errors.New("not allowed")
	// ErrInvalid matches every InvalidError.
	ErrInvalid = errors.New("invalid input")
)

// InvalidError rejects input. Its message is meant for the user who sent the input.
type InvalidError struct {
	Message string
}

func Invalid(message string) error {
	return &InvalidError{Message: message}
}

func (e *InvalidError) Error() string {
	return e.Message
}

func (e *InvalidError) Is(target error) bool {
	return target == ErrInvalid
}

// ForbiddenError refuses something to a user for a reason that is worth telling. It matches
// ErrForbidden.
type ForbiddenError struct {
	Message string
}

func Forbidden(message string) error {
	return &ForbiddenError{Message: message}
}

func (e *ForbiddenError) Error() string {
	return e.Message
}

func (e *ForbiddenError) Is(target error) bool {
	return target == ErrForbidden
}

// Clock returns the current time. Services take one, so that rules about time can be tested.
type Clock func() time.Time

// Actor is the user on whose behalf a service acts. The zero value is an anonymous visitor.
type Actor struct {
	UserID  int
	IsAdmin bool
}

func (a Actor) IsAnonymous() bool {
	return a.UserID == 0
}

// Is reports whether the actor is the user with the given ID.
func (a Actor) Is(userID int) bool {
	return !a.IsAnonymous() && a.UserID == userID
}

// LookupError says that the thing a use case works on could not be loaded: it doesn't exist,
// in which case the error also matches ErrNotFound, or the repository failed.
type LookupError struct {
	Err error
}

func (e *LookupError) Error() string {
	return "lookup failed: " + e.Err.Error()
}

func (e *LookupError) Unwrap() error {
	return e.Err
}
