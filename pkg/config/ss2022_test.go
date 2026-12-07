package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadSS2022(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		bypass        int
	}{
		{"toml", "ss2022Method = \"2022-blake3-aes-256-gcm\"\nss2022Password = \"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\"\n", 0},
		{"json", "{\"ss2022Method\":\"2022-blake3-aes-256-gcm\",\"ss2022Password\":\"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\"}", 0},
		{"yaml", "ss2022Method: 2022-blake3-aes-256-gcm\nss2022Password: AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n", 0},
		{"ini", "[common]\nss2022_method = 2022-blake3-aes-256-gcm\nss2022_password = AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n", 0},
		{"bypass-toml", "ss2022Bypass = 1\n", 1},
		{"bypass-ini", "[common]\nss2022_bypass = 1\n", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config")
			require.NoError(t, os.WriteFile(path, []byte(tc.content), 0o600))
			client, _, _, _, err := LoadClientConfig(path, true)
			require.NoError(t, err)
			require.NoError(t, client.Validate())
			require.Equal(t, tc.bypass, client.SS2022Bypass)
			server, _, err := LoadServerConfig(path, true)
			require.NoError(t, err)
			require.NoError(t, server.Validate())
			require.Equal(t, client.SS2022Config, server.SS2022Config)
		})
	}
}
