// Package secrets stores encrypted secrets (cookie files, API keys) and hands
// them to jobs.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/argon2"
)

// KeySize is the AES-256 key size.
const KeySize = 32

// ErrDecrypt is returned when a secret cannot be decrypted, usually because
// the secret key changed.
var ErrDecrypt = errors.New("cannot decrypt secret (was CT_SECRET_KEY changed?)")

// LoadKey returns the encryption key. A configured key may be 64 hex
// characters or base64 of 32 bytes; anything else is treated as a passphrase
// and stretched with argon2id. Without a configured key, the key is read from
// keyPath, or generated there (mode 0600) on first start.
func LoadKey(configured, keyPath string) ([]byte, error) {
	if configured = strings.TrimSpace(configured); configured != "" {
		return parseKey(configured), nil
	}
	if b, err := os.ReadFile(keyPath); err == nil {
		k, err := hex.DecodeString(strings.TrimSpace(string(b)))
		if err != nil || len(k) != KeySize {
			return nil, fmt.Errorf("%s: expected %d hex-encoded bytes", keyPath, KeySize)
		}
		return k, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	k := make([]byte, KeySize)
	if _, err := rand.Read(k); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(keyPath), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(keyPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, fmt.Errorf("create %s: %w", keyPath, err)
	}
	if _, err := f.WriteString(hex.EncodeToString(k) + "\n"); err != nil {
		_ = f.Close()
		return nil, err
	}
	return k, f.Close()
}

func parseKey(s string) []byte {
	if k, err := hex.DecodeString(s); err == nil && len(k) == KeySize {
		return k
	}
	if k, err := base64.StdEncoding.DecodeString(s); err == nil && len(k) == KeySize {
		return k
	}
	return argon2.IDKey([]byte(s), []byte("ciganskatorba/secret-key/v1"), 3, 64*1024, 2, KeySize)
}

// cipherBox encrypts with AES-256-GCM. The nonce is prepended to the
// ciphertext and the secret's name is bound as additional data, so a
// ciphertext cannot be moved to another secret.
type cipherBox struct{ aead cipher.AEAD }

func newCipherBox(key []byte) (*cipherBox, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("secret key must be %d bytes", KeySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &cipherBox{aead: aead}, nil
}

func (c *cipherBox) seal(name string, plaintext []byte) ([]byte, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return c.aead.Seal(nonce, nonce, plaintext, []byte(name)), nil
}

func (c *cipherBox) open(name string, data []byte) ([]byte, error) {
	n := c.aead.NonceSize()
	if len(data) < n {
		return nil, ErrDecrypt
	}
	pt, err := c.aead.Open(nil, data[:n], data[n:], []byte(name))
	if err != nil {
		return nil, ErrDecrypt
	}
	return pt, nil
}
