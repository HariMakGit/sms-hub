package normalise

import (
	"fmt"
	"strings"
	"unicode"
)

// Normalise converts a raw MSISDN to E.164 format (e.g. "+15551234567").
// defaultCC is used (e.g. "1" for US) when the number has no country prefix.
func Normalise(msisdn, defaultCC string) (string, error) {
	// Strip whitespace, dashes, dots, parentheses
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) || r == '+' {
			return r
		}
		return -1
	}, msisdn)

	// Handle 00 prefix (international dialing)
	if strings.HasPrefix(cleaned, "00") {
		cleaned = "+" + cleaned[2:]
	}

	// Strip leading + for length check
	digits := strings.TrimPrefix(cleaned, "+")

	if !isAllDigits(digits) {
		return "", fmt.Errorf("non-numeric MSISDN: %q", msisdn)
	}

	// If no + prefix and short, prepend default country code
	if !strings.HasPrefix(cleaned, "+") {
		if len(digits) < 7 {
			return "", fmt.Errorf("MSISDN too short: %q", msisdn)
		}
		cleaned = "+" + defaultCC + digits
		digits = strings.TrimPrefix(cleaned, "+")
	}

	if len(digits) < 7 || len(digits) > 15 {
		return "", fmt.Errorf("MSISDN length %d out of range [7,15]: %q", len(digits), msisdn)
	}

	return cleaned, nil
}

// IsValid returns true if s is already a valid E.164 number.
func IsValid(s string) bool {
	if !strings.HasPrefix(s, "+") {
		return false
	}
	digits := s[1:]
	if len(digits) < 7 || len(digits) > 15 {
		return false
	}
	return isAllDigits(digits)
}

func isAllDigits(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return len(s) > 0
}
