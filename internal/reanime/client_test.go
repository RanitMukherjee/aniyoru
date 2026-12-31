package reanime

import (
	"encoding/json"
	"testing"
)

func TestDecryptMegaSources(t *testing.T) {
	// AES-256-CBC ciphertext (base64url, no padding) of
	// {"file":"https://cdn.example/master.m3u8","t":"test"}, produced with
	// the megaplay key/IV.
	const enc = "wdeBruh3qqn_i5wUNnyaPetjmky2XY6ros_465Or0nhs9IKOyGsNrLwoHNbgjvAqr_sTXqZFTy1ESFKPHROB3g"
	plain, err := decryptMegaSources(enc)
	if err != nil {
		t.Fatalf("decryptMegaSources: %v", err)
	}
	var payload struct {
		File string `json:"file"`
		T    string `json:"t"`
	}
	if err := json.Unmarshal(plain, &payload); err != nil {
		t.Fatalf("payload JSON: %v (%q)", err, plain)
	}
	if payload.File != "https://cdn.example/master.m3u8" || payload.T != "test" {
		t.Errorf("unexpected payload: %+v", payload)
	}
}

func TestDecryptMegaSourcesRejectsBadInput(t *testing.T) {
	for _, enc := range []string{"", "not-base64!!!", "AAAA"} {
		if _, err := decryptMegaSources(enc); err == nil {
			t.Errorf("decryptMegaSources(%q) succeeded, want error", enc)
		}
	}
}
