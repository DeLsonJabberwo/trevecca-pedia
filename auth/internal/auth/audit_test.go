package auth

import "testing"

func TestNewEmailFingerprinterRejectsShortKey(t *testing.T) {
	if _, err := NewEmailFingerprinter("too-short"); err == nil {
		t.Fatal("expected a short audit HMAC key to be rejected")
	}
}

func TestEmailFingerprintIsNormalizedAndKeyed(t *testing.T) {
	first, err := NewEmailFingerprinter("first-audit-key-with-at-least-32-characters")
	if err != nil {
		t.Fatalf("create first fingerprinter: %v", err)
	}
	second, err := NewEmailFingerprinter("second-audit-key-with-at-least-32-characters")
	if err != nil {
		t.Fatalf("create second fingerprinter: %v", err)
	}

	fingerprint := first.Fingerprint(" Student@Trevecca.edu ")
	if fingerprint != first.Fingerprint("student@trevecca.edu") {
		t.Fatal("expected normalized emails to have the same fingerprint")
	}
	if fingerprint == second.Fingerprint("student@trevecca.edu") {
		t.Fatal("expected different keys to produce different fingerprints")
	}
	if len(fingerprint) != 64 {
		t.Fatalf("expected a 64-character SHA-256 fingerprint, got %d", len(fingerprint))
	}
	if fingerprint == "student@trevecca.edu" {
		t.Fatal("fingerprint retained the plaintext email")
	}
}
