// Package stamp is the native Go implementation of the example
// stamp library (see ../api.trx). It uses only the standard
// library: crypto/rand for random stamp ids.
package stamp

import (
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
)

// NewStamp returns a new random stamp id as text, like
// "3f6b2a90-4c1d-4e8a-9b2f-1a2b3c4d5e6f". It panics only if the
// operating system's random source fails, which means the
// machine cannot make safe random values at all.
func NewStamp() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(fmt.Sprintf("stamp: cannot read random bytes: %v", err))
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10xx
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// IsStamp reports whether value is a stamp in the standard
// 8-4-4-4-12 hexadecimal form (either letter case).
func IsStamp(value string) bool {
	_, err := NormalizeStamp(value)
	return err == nil
}

// NormalizeStamp returns value as a lower-case stamp, or fails
// when value is not a stamp.
func NormalizeStamp(value string) (string, error) {
	parts := strings.Split(strings.TrimSpace(value), "-")
	lengths := []int{8, 4, 4, 4, 12}
	if len(parts) != len(lengths) {
		return "", errors.New("that is not a stamp: a stamp looks like 3f6b2a90-4c1d-4e8a-9b2f-1a2b3c4d5e6f")
	}
	for i, part := range parts {
		if len(part) != lengths[i] {
			return "", errors.New("that is not a stamp: a stamp looks like 3f6b2a90-4c1d-4e8a-9b2f-1a2b3c4d5e6f")
		}
		for _, r := range part {
			isDigit := r >= '0' && r <= '9'
			isLower := r >= 'a' && r <= 'f'
			isUpper := r >= 'A' && r <= 'F'
			if !isDigit && !isLower && !isUpper {
				return "", errors.New("that is not a stamp: a stamp uses only the digits 0-9 and letters a-f")
			}
		}
	}
	return strings.ToLower(strings.Join(parts, "-")), nil
}
