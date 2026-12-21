package server

import (
	"errors"
	"fmt"

	dbstore "github.com/live-control/internal/db_store"
)

// validateAuth checks the email/access code from the browser's
// auth message against the doctors table in SQLite.
func validateAuth(email, code string) error {

	dbEmail, accessCode, err := dbstore.GetRemoteUser()

	if err != nil {
		return fmt.Errorf("credentials unavailable: %w", err)
	}

	if email != dbEmail || code != accessCode {
		return errors.New("invalid username or access code")
	}

	return nil
}
