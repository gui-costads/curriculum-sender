// Package secretbox encrypts the few secrets the database has to keep
// readable for us (second factors), with a key that is only in the
// environment: whoever copies the database, or a backup, gets nothing.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
)

const keyBytes = 32 // AES-256

var (
	// ErrBadKey never shows the key.
	ErrBadKey = errors.New("the encryption key must be 32 random bytes in base64")
	// ErrCannotOpen: usually the key is not the one used to encrypt.
	ErrCannotOpen = errors.New("cannot decrypt a stored secret: was the encryption key changed?")
)

// NewKey makes a key, in the form New reads.
func NewKey() string {
	var b [keyBytes]byte
	_, _ = rand.Read(b[:]) // never returns an error (Go ≥ 1.24)
	return base64.StdEncoding.EncodeToString(b[:])
}

// Box encrypts and decrypts with AES-256-GCM, which also notices changes.
type Box struct{ aead cipher.AEAD }

func New(key string) (*Box, error) {
	b, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(b) != keyBytes {
		return nil, ErrBadKey
	}
	block, err := aes.NewCipher(b)
	if err != nil {
		return nil, err
	}
	// The random nonce goes in front of what it encrypted, by itself.
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead}, nil
}

// Seal encrypts secret for whose: only Open with the same whose works, so a
// row copied to another person in the database opens nothing.
func (b *Box) Seal(secret []byte, whose string) []byte {
	return b.aead.Seal(nil, nil, secret, []byte(whose))
}

func (b *Box) Open(sealed []byte, whose string) ([]byte, error) {
	secret, err := b.aead.Open(nil, nil, sealed, []byte(whose))
	if err != nil {
		return nil, ErrCannotOpen
	}
	return secret, nil
}
