// Package auth manages credential storage for Aviary.
package auth

import (
	"errors"
	"fmt"
	"strings"
)

// Store is the interface for credential storage backends.
type Store interface {
	// Set stores a credential under the given key.
	Set(key, value string) error
	// Get retrieves a credential by key.
	Get(key string) (string, error)
	// Delete removes a credential by key.
	Delete(key string) error
	// List returns all stored credential keys.
	List() ([]string, error)
}

// ErrNotFound is returned when a credential key is not found.
type ErrNotFound struct {
	Key string
}

func (e *ErrNotFound) Error() string {
	return fmt.Sprintf("credential %q not found", e.Key)
}

// IsNotFound reports whether err is an ErrNotFound.
func IsNotFound(err error) bool {
	_, ok := err.(*ErrNotFound)
	return ok
}

// ValidateCredential reports whether name and value can be stored as a
// credential. Both must contain non-whitespace characters; use Delete to
// clear a credential instead of storing an empty value. A name that is only
// the "auth:" reference prefix names nothing and is rejected too.
func ValidateCredential(name, value string) error {
	if strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "auth:")) == "" {
		return errors.New("name is required")
	}
	if strings.TrimSpace(value) == "" {
		return errors.New("value is required (use delete to remove a credential)")
	}
	return nil
}
