// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package testissuer

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type keyEntry struct {
	kid    string
	alg    string
	rsaKey *rsa.PrivateKey
	ecKey  *ecdsa.PrivateKey
}

// Server is a local OIDC/JWKS test issuer for unit and API tests.
type Server struct {
	HTTPServer *httptest.Server

	mu         sync.RWMutex
	keys       map[string]*keyEntry
	activeKID  string
	failStatus int
}

func New() (*Server, error) {
	s := &Server{
		keys: make(map[string]*keyEntry),
	}
	if _, err := s.AddRSAKey("rsa-key-1"); err != nil {
		return nil, err
	}
	s.activeKID = "rsa-key-1"

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", s.handleDiscovery)
	mux.HandleFunc("/jwks", s.handleJWKS)
	s.HTTPServer = httptest.NewServer(mux)
	return s, nil
}

func (s *Server) Close() {
	s.HTTPServer.Close()
}

func (s *Server) IssuerURL() string {
	return s.HTTPServer.URL
}

func (s *Server) JWKSURL() string {
	return s.HTTPServer.URL + "/jwks"
}

func (s *Server) SetFailStatus(code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failStatus = code
}

func (s *Server) AddRSAKey(kid string) (*rsa.PrivateKey, error) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys[kid] = &keyEntry{kid: kid, alg: "RS256", rsaKey: priv}
	return priv, nil
}

func (s *Server) AddECDSAKey(kid string) (*ecdsa.PrivateKey, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys[kid] = &keyEntry{kid: kid, alg: "ES256", ecKey: priv}
	return priv, nil
}

func (s *Server) SetActiveKID(kid string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activeKID = kid
}

func (s *Server) RemoveKey(kid string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.keys, kid)
}

func (s *Server) PublicKeyPEM(kid string) ([]byte, error) {
	s.mu.RLock()
	k, ok := s.keys[kid]
	s.mu.RUnlock()
	if !ok || k.rsaKey == nil {
		return nil, fmt.Errorf("rsa key %q not found", kid)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.rsaKey.PublicKey)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), nil
}

func (s *Server) JWKSJSON() ([]byte, error) {
	s.mu.RLock()
	keys := make([]map[string]any, 0, len(s.keys))
	for _, k := range s.keys {
		if k.rsaKey != nil {
			pub := k.rsaKey.PublicKey
			keys = append(keys, map[string]any{
				"kty": "RSA",
				"use": "sig",
				"alg": k.alg,
				"kid": k.kid,
				"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
				"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
			})
		} else if k.ecKey != nil {
			pub := k.ecKey.PublicKey
			byteLen := (pub.Curve.Params().BitSize + 7) / 8
			keys = append(keys, map[string]any{
				"kty": "EC",
				"use": "sig",
				"alg": k.alg,
				"kid": k.kid,
				"crv": "P-256",
				"x":   base64.RawURLEncoding.EncodeToString(padBytes(pub.X.Bytes(), byteLen)),
				"y":   base64.RawURLEncoding.EncodeToString(padBytes(pub.Y.Bytes(), byteLen)),
			})
		}
	}
	s.mu.RUnlock()
	return json.Marshal(map[string]any{"keys": keys})
}

func (s *Server) MintToken(claims jwt.MapClaims) (string, error) {
	s.mu.RLock()
	k := s.keys[s.activeKID]
	s.mu.RUnlock()
	return s.MintTokenWithKID(k.kid, claims)
}

func (s *Server) MintTokenWithKID(kid string, claims jwt.MapClaims) (string, error) {
	s.mu.RLock()
	k, ok := s.keys[kid]
	s.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("unknown kid %q", kid)
	}

	c := cloneClaims(claims)
	if _, hasIss := c["iss"]; !hasIss {
		c["iss"] = s.IssuerURL()
	}
	if _, hasIat := c["iat"]; !hasIat {
		c["iat"] = time.Now().Unix()
	}

	var tok *jwt.Token
	var key any
	if k.rsaKey != nil {
		tok = jwt.NewWithClaims(jwt.SigningMethodRS256, c)
		key = k.rsaKey
	} else {
		tok = jwt.NewWithClaims(jwt.SigningMethodES256, c)
		key = k.ecKey
	}
	tok.Header["kid"] = k.kid
	return tok.SignedString(key)
}

func (s *Server) MintUnpublishedKeyToken(claims jwt.MapClaims) (string, error) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", err
	}
	c := cloneClaims(claims)
	if _, hasIss := c["iss"]; !hasIss {
		c["iss"] = s.IssuerURL()
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
	tok.Header["kid"] = s.activeKID
	return tok.SignedString(priv)
}

func (s *Server) MintNoneAlgToken(claims jwt.MapClaims) (string, error) {
	c := cloneClaims(claims)
	if _, hasIss := c["iss"]; !hasIss {
		c["iss"] = s.IssuerURL()
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodNone, c)
	return tok.SignedString(jwt.UnsafeAllowNoneSignatureType)
}

func (s *Server) MintHS256WithPublicKeyToken(claims jwt.MapClaims) (string, error) {
	pubPEM, err := s.PublicKeyPEM(s.activeKID)
	if err != nil {
		return "", err
	}
	c := cloneClaims(claims)
	if _, hasIss := c["iss"]; !hasIss {
		c["iss"] = s.IssuerURL()
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, c)
	tok.Header["kid"] = s.activeKID
	return tok.SignedString(pubPEM)
}

func (s *Server) handleDiscovery(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	fail := s.failStatus
	s.mu.RUnlock()
	if fail != 0 {
		http.Error(w, "simulated error", fail)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"issuer":                                s.IssuerURL(),
		"jwks_uri":                              s.JWKSURL(),
		"id_token_signing_alg_values_supported": []string{"RS256", "ES256"},
	})
}

func (s *Server) handleJWKS(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	fail := s.failStatus
	s.mu.RUnlock()
	if fail != 0 {
		http.Error(w, "simulated error", fail)
		return
	}
	raw, err := s.JWKSJSON()
	if err != nil {
		http.Error(w, "failed to encode JWKS", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(raw)
}

func padBytes(b []byte, size int) []byte {
	if len(b) >= size {
		return b
	}
	out := make([]byte, size)
	copy(out[size-len(b):], b)
	return out
}

func cloneClaims(in jwt.MapClaims) jwt.MapClaims {
	out := make(jwt.MapClaims, len(in))
	maps.Copy(out, in)
	return out
}
