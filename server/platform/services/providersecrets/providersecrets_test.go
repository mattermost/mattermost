// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package providersecrets

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func encodedKey(fill byte) string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{fill}, keySize))
}

func loadEnv(env map[string]string) (*Keyring, error) {
	return Load(func(name string) string { return env[name] }, os.ReadFile)
}

func newKeyring(t *testing.T, env map[string]string) *Keyring {
	t.Helper()
	keyring, err := loadEnv(env)
	require.NoError(t, err)
	return keyring
}

func TestLoad(t *testing.T) {
	write := func(content string) string {
		path := filepath.Join(t.TempDir(), "key")
		require.NoError(t, os.WriteFile(path, []byte(content), 0600))
		return path
	}

	t.Run("no key is its own error", func(t *testing.T) {
		keyring, err := loadEnv(nil)
		assert.Nil(t, keyring)
		assert.ErrorIs(t, err, ErrNoKey)
	})

	t.Run("a variable and a file with the same key read each other's values", func(t *testing.T) {
		fromEnv := newKeyring(t, map[string]string{EnvKey: encodedKey(1)})
		fromFile := newKeyring(t, map[string]string{EnvKeyFile: write(encodedKey(1) + "\n")})
		got, err := fromFile.Decrypt("saml", "PrivateKey", fromEnv.Encrypt("saml", "PrivateKey", "s3cret"))
		require.NoError(t, err)
		assert.Equal(t, "s3cret", got)
	})

	short := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 16))
	for name, env := range map[string]map[string]string{
		"both current sources":     {EnvKey: encodedKey(1), EnvKeyFile: write(encodedKey(1))},
		"both previous sources":    {EnvKey: encodedKey(1), EnvPreviousKey: encodedKey(2), EnvPreviousKeyFile: write(encodedKey(2))},
		"previous without current": {EnvPreviousKey: encodedKey(1)},
		"missing file":             {EnvKeyFile: filepath.Join(t.TempDir(), "missing")},
		"empty file":               {EnvKeyFile: write("")},
		"wrong length":             {EnvKey: short},
		"wrong length previous":    {EnvKey: encodedKey(1), EnvPreviousKey: short},
		"passphrase":               {EnvKey: "correct horse battery staple"},
	} {
		t.Run(name, func(t *testing.T) {
			keyring, err := loadEnv(env)
			assert.Nil(t, keyring)
			require.Error(t, err)
			assert.NotErrorIs(t, err, ErrNoKey, "a key that cannot be used is not the same as no key")
			for _, value := range env {
				if !strings.HasPrefix(value, "/") {
					assert.NotContains(t, err.Error(), value)
				}
			}
		})
	}
}

func TestEncryptDecrypt(t *testing.T) {
	const secret = "s3cret-value"
	keyring := newKeyring(t, map[string]string{EnvKey: encodedKey(1)})
	value := keyring.Encrypt("saml", "PrivateKey", secret)

	t.Run("round trip", func(t *testing.T) {
		for _, plaintext := range []string{secret, "", strings.Repeat("long ü ", 2000)} {
			got, err := keyring.Decrypt("saml", "PrivateKey", keyring.Encrypt("saml", "PrivateKey", plaintext))
			require.NoError(t, err)
			assert.Equal(t, plaintext, got)
		}
	})

	t.Run("the same secret never encrypts to the same value", func(t *testing.T) {
		assert.NotEqual(t, value, keyring.Encrypt("saml", "PrivateKey", secret))
	})

	t.Run("a provider accepts the value as encrypted", func(t *testing.T) {
		provider := &model.AuthProvider{Id: "saml", Type: "saml", BuiltIn: true, ProtectedSecrets: model.ProtectedSecrets{"PrivateKey": value}}
		provider.SetDefaults()
		assert.Nil(t, provider.IsValid())
	})

	parts := strings.Split(value, ":")
	sealed, err := base64.StdEncoding.DecodeString(parts[2])
	require.NoError(t, err)
	withData := func(data []byte) string {
		return parts[0] + ":" + parts[1] + ":" + base64.StdEncoding.EncodeToString(data)
	}
	flip := func(i int) string {
		changed := bytes.Clone(sealed)
		changed[i] ^= 1
		return withData(changed)
	}
	for name, tc := range map[string]struct {
		keyring           *Keyring
		provider, setting string
		value             string
		want              error
	}{
		"another key":        {newKeyring(t, map[string]string{EnvKey: encodedKey(2)}), "saml", "PrivateKey", value, ErrUnknownKey},
		"another provider":   {keyring, "openid", "PrivateKey", value, ErrDamaged},
		"another setting":    {keyring, "saml", "Secret", value, ErrDamaged},
		"shifted place":      {keyring, "samlP", "rivateKey", value, ErrDamaged},
		"changed nonce":      {keyring, "saml", "PrivateKey", flip(0), ErrDamaged},
		"changed ciphertext": {keyring, "saml", "PrivateKey", flip(12), ErrDamaged},
		"changed tag":        {keyring, "saml", "PrivateKey", flip(len(sealed) - 1), ErrDamaged},
		"cut short":          {keyring, "saml", "PrivateKey", withData(sealed[:5]), ErrDamaged},
		"invalid base64":     {keyring, "saml", "PrivateKey", parts[0] + ":" + parts[1] + ":!", ErrDamaged},
		"another version":    {keyring, "saml", "PrivateKey", "v2:" + parts[1] + ":" + parts[2], ErrDamaged},
		"plain text":         {keyring, "saml", "PrivateKey", secret, ErrDamaged},
		"empty":              {keyring, "saml", "PrivateKey", "", ErrDamaged},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := tc.keyring.Decrypt(tc.provider, tc.setting, tc.value)
			assert.Empty(t, got)
			require.ErrorIs(t, err, tc.want)
			assert.ErrorContains(t, err, fmt.Sprintf("%q of provider %q", tc.setting, tc.provider))
			assert.NotContains(t, err.Error(), secret)
			assert.NotContains(t, err.Error(), parts[2])
		})
	}
}

func TestRotation(t *testing.T) {
	old := newKeyring(t, map[string]string{EnvKey: encodedKey(1)})
	value := old.Encrypt("openid", "Secret", "s3cret")
	assert.False(t, old.NeedsRotation(value))

	rotating := newKeyring(t, map[string]string{EnvKey: encodedKey(2), EnvPreviousKey: encodedKey(1)})
	assert.True(t, rotating.NeedsRotation(value))
	plaintext, err := rotating.Decrypt("openid", "Secret", value)
	require.NoError(t, err)
	assert.Equal(t, "s3cret", plaintext)

	value = rotating.Encrypt("openid", "Secret", plaintext)
	assert.False(t, rotating.NeedsRotation(value))
	assert.True(t, rotating.NeedsRotation("not encrypted"))

	rotated := newKeyring(t, map[string]string{EnvKey: encodedKey(2)})
	plaintext, err = rotated.Decrypt("openid", "Secret", value)
	require.NoError(t, err)
	assert.Equal(t, "s3cret", plaintext)
	_, err = old.Decrypt("openid", "Secret", value)
	assert.ErrorIs(t, err, ErrUnknownKey)
}

func TestFingerprint(t *testing.T) {
	keyring := newKeyring(t, map[string]string{EnvKey: encodedKey(1)})
	fingerprint := keyring.Fingerprint("openid", "Secret", "s3cret")

	again := newKeyring(t, map[string]string{EnvKey: encodedKey(1)})
	assert.Equal(t, fingerprint, again.Fingerprint("openid", "Secret", "s3cret"))
	assert.NotContains(t, fingerprint, "s3cret")

	other := newKeyring(t, map[string]string{EnvKey: encodedKey(2)})
	for name, changed := range map[string]string{
		"key":      other.Fingerprint("openid", "Secret", "s3cret"),
		"secret":   keyring.Fingerprint("openid", "Secret", "s3cret2"),
		"provider": keyring.Fingerprint("google", "Secret", "s3cret"),
		"setting":  keyring.Fingerprint("openid", "Id", "s3cret"),
	} {
		assert.NotEqual(t, fingerprint, changed, name)
	}
}

func TestKeysAreNotPrinted(t *testing.T) {
	keyring := newKeyring(t, map[string]string{EnvKey: encodedKey(1), EnvPreviousKey: encodedKey(2)})
	for _, verb := range []string{"%v", "%+v", "%#v"} {
		assert.NotContains(t, fmt.Sprintf(verb, keyring), keyring.current.id, "only pointers to the keys are printed")
	}
}

func TestReadErrorIsKept(t *testing.T) {
	want := errors.New("denied")
	_, err := Load(
		func(name string) string { return map[string]string{EnvKeyFile: "/key"}[name] },
		func(string) ([]byte, error) { return nil, want },
	)
	assert.ErrorIs(t, err, want)
	assert.ErrorContains(t, err, EnvKeyFile)
}
