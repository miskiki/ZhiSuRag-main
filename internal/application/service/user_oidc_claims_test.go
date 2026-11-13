package service

import (
	"crypto/rand"
	"crypto/rsa"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/config"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

func TestOIDCBackchannelClaims(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	now := time.Now()
	cfg := &config.OIDCAuthConfig{IssuerURL: "https://idp.example", ClientID: "browser", RequiredACR: "urn:policy:passkey"}
	for _, tc := range []struct {
		name   string
		change func(jwt.MapClaims)
		valid  bool
	}{
		{"valid", func(jwt.MapClaims) {}, true},
		{"wrong issuer", func(c jwt.MapClaims) { c["iss"] = "https://other.example" }, false},
		{"wrong audience", func(c jwt.MapClaims) { c["aud"] = "other-client" }, false},
		{"wrong nonce", func(c jwt.MapClaims) { c["nonce"] = "different" }, false},
		{"expired", func(c jwt.MapClaims) { c["exp"] = now.Add(-time.Minute).Unix() }, false},
		{"no ACR", func(c jwt.MapClaims) { delete(c, "acr") }, false},
		{"weak ACR", func(c jwt.MapClaims) { c["acr"] = "password" }, false},
		{"wrong authorized party", func(c jwt.MapClaims) { c["azp"] = "other-client" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := jwt.MapClaims{
				"iss": cfg.IssuerURL, "aud": cfg.ClientID, "sub": "user",
				"exp": now.Add(time.Minute).Unix(), "iat": now.Unix(),
				"nonce": "expected", "acr": cfg.RequiredACR,
			}
			tc.change(claims)
			raw, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(key)
			require.NoError(t, err)
			_, err = validateOIDCBackchannelClaims(cfg, raw, "expected")
			if tc.valid {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
		})
	}
}
