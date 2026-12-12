// Package ident generates identifiers for the entities that can have many
// instances per installation (JobPosting, TailoredResume — see CLAUDE.md).
package ident

import (
	"crypto/rand"
	"fmt"
)

// NewUUID returns a random UUID v4 (RFC 9562) built with the standard
// library only — not worth a dependency for 6 lines.
func NewUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])  // crypto/rand.Read never returns an error (Go ≥ 1.24)
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // variant RFC 9562
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// IsUUID reports whether s is a UUID in its canonical lower-case text form
// (8-4-4-4-12 hexadecimal digits), the only form NewUUID produces.
func IsUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f') {
				return false
			}
		}
	}
	return true
}
