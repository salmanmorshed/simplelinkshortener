package utils

import (
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var validUsernameCharsRE = regexp.MustCompile("^[a-zA-Z0-9_]+$")

func CheckUsernameValidity(username string) error {
	if len(username) < 1 {
		return errors.New("username is too short (minimum length: 1)")
	}

	if len(username) > 25 {
		return errors.New("username is too long (maximum length: 25)")
	}

	if !validUsernameCharsRE.MatchString(username) {
		return errors.New("username must only contain letters, numbers, and underscores")
	}

	return nil
}

func CheckPasswordStrengthValidity(password string) error {
	if len(password) < 6 {
		return errors.New("password is too short (minimum length: 6)")
	}
	if len(password) > 72 {
		return errors.New("password is too long (maximum length: 72)") // bcrypt
	}

	hasLetter := false
	for _, char := range password {
		if unicode.IsLetter(char) {
			hasLetter = true
			break
		}
	}
	if !hasLetter {
		return errors.New("password must contain at least one letter")
	}

	hasDigit := false
	for _, char := range password {
		if unicode.IsDigit(char) {
			hasDigit = true
			break
		}
	}
	if !hasDigit {
		return errors.New("password must contain at least one digit")
	}

	return nil
}

var unsafeSchemes = []string{"javascript", "data", "vbscript", "file"}

func CheckURLValidity(rawURL string) error {
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return errors.New("failed to parse url")
	}

	if slices.Contains(unsafeSchemes, strings.ToLower(parsedURL.Scheme)) {
		return errors.New("url scheme is unsafe")
	}

	if parsedURL.Host == "" {
		return errors.New("url is missing host")
	}

	return nil
}
