// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package oidc

import (
	"crypto"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"

	"github.com/golang-jwt/jwt/v5"
)

type jwkDocument struct {
	Keys []jwkKey `json:"keys"`
}

type jwkKey struct {
	Kty string `json:"kty"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	// RSA
	N string `json:"n"`
	E string `json:"e"`
	// EC / OKP
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

type parsedKey struct {
	kid string
	alg string
	pub crypto.PublicKey
}

type parsedJWKS struct {
	keys  []parsedKey
	byKID map[string]parsedKey
}

func parseJWKS(raw []byte) (*parsedJWKS, error) {
	var doc jwkDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("failed to decode JWKS JSON: %w", err)
	}
	if len(doc.Keys) == 0 {
		return nil, errors.New("JWKS contains no keys")
	}

	out := &parsedJWKS{
		keys:  make([]parsedKey, 0, len(doc.Keys)),
		byKID: make(map[string]parsedKey, len(doc.Keys)),
	}
	for _, k := range doc.Keys {
		if k.Use != "" && k.Use != "sig" {
			continue
		}
		pub, err := parsePublicKey(k)
		if err != nil {
			// Skip unsupported/non-signing individual keys so mixed JWKS documents still work.
			continue
		}
		pk := parsedKey{kid: k.Kid, alg: k.Alg, pub: pub}
		out.keys = append(out.keys, pk)
		if k.Kid != "" {
			out.byKID[k.Kid] = pk
		}
	}
	if len(out.keys) == 0 {
		return nil, errors.New("JWKS contains no usable signing keys")
	}
	return out, nil
}

func (s *parsedJWKS) keyfunc(tok *jwt.Token) (any, error) {
	alg, _ := tok.Header["alg"].(string)
	kid, _ := tok.Header["kid"].(string)

	var matched parsedKey
	var found bool
	if kid != "" {
		matched, found = s.byKID[kid]
	} else if len(s.keys) == 1 {
		matched, found = s.keys[0], true
	}
	if !found {
		return nil, fmt.Errorf("%w: key %q not found", jwt.ErrTokenUnverifiable, kid)
	}
	if matched.alg != "" && alg != "" && matched.alg != alg {
		return nil, fmt.Errorf("%w: key alg %q does not match token alg %q", jwt.ErrTokenUnverifiable, matched.alg, alg)
	}
	return matched.pub, nil
}

func parsePublicKey(k jwkKey) (crypto.PublicKey, error) {
	switch k.Kty {
	case "RSA":
		return parseRSAPublicKey(k)
	case "EC":
		return parseECPublicKey(k)
	case "OKP":
		return parseOKPPublicKey(k)
	default:
		return nil, fmt.Errorf("unsupported key type %q", k.Kty)
	}
}

func parseRSAPublicKey(k jwkKey) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(k.N)
	if err != nil || len(nBytes) == 0 {
		return nil, errors.New("invalid RSA modulus")
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(k.E)
	if err != nil || len(eBytes) == 0 || len(eBytes) > 8 {
		return nil, errors.New("invalid RSA exponent")
	}
	var e int
	for _, b := range eBytes {
		e = (e << 8) | int(b)
	}
	if e < 3 || e%2 == 0 {
		return nil, errors.New("invalid RSA exponent value")
	}
	n := new(big.Int).SetBytes(nBytes)
	if n.BitLen() < 2048 {
		return nil, errors.New("RSA key too small (minimum 2048 bits)")
	}
	return &rsa.PublicKey{N: n, E: e}, nil
}

func parseECPublicKey(k jwkKey) (*ecdsa.PublicKey, error) {
	var curve elliptic.Curve
	var ecdhCurve ecdh.Curve
	switch k.Crv {
	case "P-256":
		curve = elliptic.P256()
		ecdhCurve = ecdh.P256()
	case "P-384":
		curve = elliptic.P384()
		ecdhCurve = ecdh.P384()
	case "P-521":
		curve = elliptic.P521()
		ecdhCurve = ecdh.P521()
	default:
		return nil, fmt.Errorf("unsupported EC curve %q", k.Crv)
	}

	xBytes, err := base64.RawURLEncoding.DecodeString(k.X)
	if err != nil {
		return nil, errors.New("invalid EC x coordinate")
	}
	yBytes, err := base64.RawURLEncoding.DecodeString(k.Y)
	if err != nil {
		return nil, errors.New("invalid EC y coordinate")
	}
	coordLen := (curve.Params().BitSize + 7) / 8
	if len(xBytes) > coordLen || len(yBytes) > coordLen {
		return nil, errors.New("EC coordinate exceeds curve size")
	}

	uncompressed := make([]byte, 1+2*coordLen)
	uncompressed[0] = 0x04
	copy(uncompressed[1+coordLen-len(xBytes):1+coordLen], xBytes)
	copy(uncompressed[1+2*coordLen-len(yBytes):], yBytes)
	if _, err := ecdhCurve.NewPublicKey(uncompressed); err != nil {
		return nil, fmt.Errorf("EC point not on curve: %w", err)
	}

	return &ecdsa.PublicKey{
		Curve: curve,
		X:     new(big.Int).SetBytes(xBytes),
		Y:     new(big.Int).SetBytes(yBytes),
	}, nil
}

func parseOKPPublicKey(k jwkKey) (ed25519.PublicKey, error) {
	if k.Crv != "Ed25519" {
		return nil, fmt.Errorf("unsupported OKP curve %q", k.Crv)
	}
	xBytes, err := base64.RawURLEncoding.DecodeString(k.X)
	if err != nil || len(xBytes) != ed25519.PublicKeySize {
		return nil, errors.New("invalid Ed25519 public key")
	}
	return ed25519.PublicKey(xBytes), nil
}
