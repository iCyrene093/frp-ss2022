package v1

import (
	"encoding/base64"
	"fmt"
)

// SS2022Config encrypts frpc/frps transport streams unless explicitly bypassed.
type SS2022Config struct {
	SS2022Method   string `json:"ss2022Method,omitempty" ini:"ss2022_method"`
	SS2022Password string `json:"ss2022Password,omitempty" ini:"ss2022_password"`
	// SS2022Bypass must be 0 (SS2022 required) or 1 (upstream transport).
	SS2022Bypass int `json:"ss2022Bypass,omitempty" ini:"ss2022_bypass"`
}

func (c SS2022Config) Enabled() bool {
	return c.SS2022Bypass != 1
}

func (c SS2022Config) Validate() error {
	if c.SS2022Bypass != 0 && c.SS2022Bypass != 1 {
		return fmt.Errorf("ss2022Bypass must be 0 or 1")
	}
	if !c.Enabled() {
		return nil
	}
	keySize := 32
	switch c.SS2022Method {
	case "":
		return fmt.Errorf("ss2022Method is required unless ss2022Bypass is 1")
	case "2022-blake3-aes-128-gcm":
		keySize = 16
	case "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305":
	default:
		return fmt.Errorf("unsupported ss2022Method")
	}
	key, err := base64.StdEncoding.DecodeString(c.SS2022Password)
	if err != nil || len(key) != keySize {
		return fmt.Errorf("ss2022Password must be a base64-encoded %d-byte key", keySize)
	}
	return nil
}
