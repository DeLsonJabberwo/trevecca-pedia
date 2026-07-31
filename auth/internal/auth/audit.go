package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

const minimumAuditHMACKeyLength = 32

type EmailFingerprinter struct {
	key []byte
}

func NewEmailFingerprinter(key string) (*EmailFingerprinter, error) {
	if len(key) < minimumAuditHMACKeyLength {
		return nil, fmt.Errorf("audit HMAC key must be at least %d characters", minimumAuditHMACKeyLength)
	}
	return &EmailFingerprinter{key: []byte(key)}, nil
}

// Fingerprint provides stable correlation without retaining the attempted email.
func (f *EmailFingerprinter) Fingerprint(email string) string {
	normalizedEmail := strings.ToLower(strings.TrimSpace(email))
	digest := hmac.New(sha256.New, f.key)
	_, _ = digest.Write([]byte(normalizedEmail))
	return hex.EncodeToString(digest.Sum(nil))
}
