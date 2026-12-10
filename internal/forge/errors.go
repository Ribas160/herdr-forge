package forge

import (
	"errors"
	"fmt"
)

var (
	ErrToolMissing  = errors.New("forge CLI not found")
	ErrUnauthorized = errors.New("not authorized")
	ErrTimeout      = errors.New("request timed out")
	ErrNetwork      = errors.New("network error")
)

type PartialError struct {
	Messages []string
}

func (e PartialError) Error() string {
	if len(e.Messages) == 0 {
		return "partial result"
	}

	return e.Messages[0]
}

type AuthError struct {
	Status  int
	Message string
}

func (e AuthError) Error() string {
	return fmt.Sprintf("%v: %s", ErrUnauthorized, e.Message)
}

func (e AuthError) Unwrap() error {
	return ErrUnauthorized
}

type UserNotFoundError struct {
	Username string
}

func (e UserNotFoundError) Error() string {
	return fmt.Sprintf("user @%s not found", e.Username)
}
