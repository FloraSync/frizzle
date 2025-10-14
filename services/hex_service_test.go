package services

import (
	"bytes"
	"testing"
)

func TestIsValidHex(t *testing.T) {
	hexService := NewHexService()

	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		{"Valid hex string", "48656C6C6F", true},
		{"Valid hex string with spaces", "48 65 6C 6C 6F", true},
		{"Valid hex string lowercase", "48656c6c6f", true},
		{"Invalid hex string (odd length)", "48656", false},
		{"Invalid hex string (non-hex chars)", "48656G", false},
		{"Empty string", "", true}, // Empty string has even length (0)
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := hexService.IsValidHex(test.input)
			if result != test.expected {
				t.Errorf("IsValidHex(%q) = %v; want %v", test.input, result, test.expected)
			}
		})
	}
}

func TestHexToBytes(t *testing.T) {
	hexService := NewHexService()

	tests := []struct {
		name        string
		input       string
		expected    []byte
		expectError bool
	}{
		{"Valid hex string", "48656C6C6F", []byte("Hello"), false},
		{"Valid hex string with spaces", "48 65 6C 6C 6F", []byte("Hello"), false},
		{"Valid hex string lowercase", "48656c6c6f", []byte("Hello"), false},
		{"Invalid hex string (odd length)", "48656", nil, true},
		{"Invalid hex string (non-hex chars)", "48656G", nil, true},
		{"Empty string", "", []byte{}, false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := hexService.HexToBytes(test.input)

			// Check error expectation
			if test.expectError && err == nil {
				t.Errorf("HexToBytes(%q) expected error but got none", test.input)
				return
			}
			if !test.expectError && err != nil {
				t.Errorf("HexToBytes(%q) unexpected error: %v", test.input, err)
				return
			}

			// If we don't expect an error, check the result
			if !test.expectError {
				if !bytes.Equal(result, test.expected) {
					t.Errorf("HexToBytes(%q) = %v; want %v", test.input, result, test.expected)
				}
			}
		})
	}
}

func TestBytesToHex(t *testing.T) {
	hexService := NewHexService()

	tests := []struct {
		name     string
		input    []byte
		expected string
	}{
		{"Normal string", []byte("Hello"), "48656C6C6F"},
		{"Empty string", []byte{}, ""},
		{"Binary data", []byte{0x00, 0xFF, 0x7F}, "00FF7F"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := hexService.BytesToHex(test.input)
			if result != test.expected {
				t.Errorf("BytesToHex(%v) = %q; want %q", test.input, result, test.expected)
			}
		})
	}
}
