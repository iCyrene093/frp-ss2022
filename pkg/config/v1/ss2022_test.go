package v1

import (
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSS2022Validation(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	for _, tc := range []struct {
		name  string
		cfg   SS2022Config
		valid bool
	}{
		{"missing both", SS2022Config{}, false},
		{"missing method", SS2022Config{SS2022Password: key}, false},
		{"missing password", SS2022Config{SS2022Method: "2022-blake3-aes-256-gcm"}, false},
		{"default enabled", SS2022Config{SS2022Method: "2022-blake3-aes-256-gcm", SS2022Password: key}, true},
		{"wrong key size", SS2022Config{SS2022Method: "2022-blake3-aes-128-gcm", SS2022Password: key}, false},
		{"invalid base64", SS2022Config{SS2022Method: "2022-blake3-aes-256-gcm", SS2022Password: "invalid"}, false},
		{"unsupported method", SS2022Config{SS2022Method: "aes-256-gcm", SS2022Password: key}, false},
		{"bypass", SS2022Config{SS2022Bypass: 1}, true},
		{"bypass ignores cipher", SS2022Config{SS2022Bypass: 1, SS2022Method: "unused", SS2022Password: "unused"}, true},
		{"invalid bypass", SS2022Config{SS2022Bypass: 2}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cfg.Validate()
			if tc.valid {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
		})
	}
}
