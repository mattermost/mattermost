// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Package providersecrets encrypts the secrets of sign-in providers before they
// are stored. The key comes from an environment variable or a file on the
// server, never from config or the database, and every node needs the same one.
package providersecrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const (
	// EnvKey holds the key: 32 random bytes in base64, as printed by
	// `openssl rand -base64 32`. EnvKeyFile names a file that holds it instead.
	EnvKey     = "MM_AUTH_PROVIDER_SECRET_KEY"
	EnvKeyFile = "MM_AUTH_PROVIDER_SECRET_KEY_FILE"
	// EnvPreviousKey and EnvPreviousKeyFile hold the key being replaced. It
	// only decrypts.
	EnvPreviousKey     = "MM_AUTH_PROVIDER_SECRET_KEY_PREVIOUS"
	EnvPreviousKeyFile = "MM_AUTH_PROVIDER_SECRET_KEY_FILE_PREVIOUS"

	keySize   = 32
	keyIDSize = 8
	version   = "v1"
)

var (
	// ErrNoKey means that no key is set at all. A key that is set but cannot
	// be used is another error.
	ErrNoKey = errors.New("no provider secret key is set")
	// ErrUnknownKey means that a value was encrypted with a key this server
	// does not have.
	ErrUnknownKey = errors.New("encrypted with a key this server does not have")
	// ErrDamaged means that a value is not in the stored form, was changed, or
	// belongs to another provider or setting.
	ErrDamaged = errors.New("damaged, or stored for another provider or setting")
)

// Keyring holds the current key and, during a rotation, the previous one.
type Keyring struct {
	current  *key
	previous *key
}

type key struct {
	id             string
	aead           cipher.AEAD
	fingerprintKey []byte
}

// Load reads the keys. Callers pass os.Getenv and os.ReadFile.
func Load(getenv func(string) string, readFile func(string) ([]byte, error)) (*Keyring, error) {
	current, err := loadKey(getenv, readFile, EnvKey, EnvKeyFile)
	if err != nil {
		return nil, err
	}
	previous, err := loadKey(getenv, readFile, EnvPreviousKey, EnvPreviousKeyFile)
	if err != nil {
		return nil, err
	}
	if current == nil && previous != nil {
		return nil, fmt.Errorf("a previous provider secret key is set without a current one in %s or %s", EnvKey, EnvKeyFile)
	}
	if current == nil {
		return nil, ErrNoKey
	}
	return &Keyring{current: current, previous: previous}, nil
}

// loadKey returns nil when neither variable is set.
func loadKey(getenv func(string) string, readFile func(string) ([]byte, error), envKey, envFile string) (*key, error) {
	source, encoded, path := envKey, getenv(envKey), getenv(envFile)
	switch {
	case encoded == "" && path == "":
		return nil, nil
	case encoded != "" && path != "":
		return nil, fmt.Errorf("both %s and %s are set", envKey, envFile)
	case path != "":
		content, err := readFile(path)
		if err != nil {
			return nil, fmt.Errorf("failed to read the file in %s: %w", envFile, err)
		}
		source, encoded = envFile, string(content)
	}

	// The decoding error is left out: it says where in the key it failed.
	master, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(encoded))
	if err != nil || len(master) != keySize {
		return nil, fmt.Errorf("%s must hold %d bytes in base64", source, keySize)
	}
	return deriveKey(master)
}

func deriveKey(master []byte) (*key, error) {
	derived, err := hkdf.Key(sha256.New, master, nil, "mattermost auth provider secrets "+version, 3*keySize)
	if err != nil {
		return nil, err
	}
	encryptionKey, fingerprintKey, id := derived[:keySize], derived[keySize:2*keySize], derived[2*keySize:][:keyIDSize]
	block, err := aes.NewCipher(encryptionKey)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	return &key{id: hex.EncodeToString(id), aead: aead, fingerprintKey: fingerprintKey}, err
}

// place names what a value belongs to. The lengths keep two different places
// from reading the same.
func place(providerID, setting string) []byte {
	return fmt.Appendf(nil, "%s:%d:%s:%d:%s", version, len(providerID), providerID, len(setting), setting)
}

func (k *key) format(data []byte) string {
	return version + ":" + k.id + ":" + base64.StdEncoding.EncodeToString(data)
}

// Encrypt returns the value to store for a provider's setting. It decrypts only
// for the same provider and setting.
func (k *Keyring) Encrypt(providerID, setting, plaintext string) string {
	nonce := make([]byte, k.current.aead.NonceSize())
	rand.Read(nonce) // never returns an error
	return k.current.format(k.current.aead.Seal(nonce, nonce, []byte(plaintext), place(providerID, setting)))
}

func (k *Keyring) Decrypt(providerID, setting, value string) (string, error) {
	keyID, encoded, ok := split(value)
	if !ok {
		return "", decryptError(providerID, setting, ErrDamaged)
	}
	var used *key
	for _, candidate := range []*key{k.current, k.previous} {
		if candidate != nil && candidate.id == keyID {
			used = candidate
			break
		}
	}
	if used == nil {
		return "", decryptError(providerID, setting, ErrUnknownKey)
	}
	sealed, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(sealed) < used.aead.NonceSize() {
		return "", decryptError(providerID, setting, ErrDamaged)
	}
	nonce, ciphertext := sealed[:used.aead.NonceSize()], sealed[used.aead.NonceSize():]
	plaintext, err := used.aead.Open(nil, nonce, ciphertext, place(providerID, setting))
	if err != nil {
		return "", decryptError(providerID, setting, ErrDamaged)
	}
	return string(plaintext), nil
}

// NeedsRotation reports whether a stored value was not encrypted with the
// current key.
func (k *Keyring) NeedsRotation(value string) bool {
	keyID, _, ok := split(value)
	return !ok || keyID != k.current.id
}

// Fingerprint returns a digest that shows whether a secret changed, without
// letting someone who can read it test guesses. It names the key it was made
// with, since the same secret has another fingerprint under another key.
func (k *Keyring) Fingerprint(providerID, setting, plaintext string) string {
	mac := hmac.New(sha256.New, k.current.fingerprintKey)
	mac.Write(place(providerID, setting))
	mac.Write([]byte(":" + plaintext))
	return k.current.format(mac.Sum(nil))
}

func split(value string) (keyID, encoded string, ok bool) {
	parts := strings.Split(value, ":")
	if len(parts) != 3 || parts[0] != version {
		return "", "", false
	}
	return parts[1], parts[2], true
}

func decryptError(providerID, setting string, err error) error {
	return fmt.Errorf("failed to decrypt the secret %q of provider %q: %w", setting, providerID, err)
}
