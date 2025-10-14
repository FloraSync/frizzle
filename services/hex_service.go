package services

import (
	"encoding/hex"
	"errors"
	"strings"
)

// HexService provides functionality for working with hexadecimal strings
type HexService struct{}

// NewHexService creates a new instance of HexService
func NewHexService() *HexService {
	return &HexService{}
}

// IsValidHex checks if a string is a valid hexadecimal string
func (s *HexService) IsValidHex(hexStr string) bool {
	// Remove any spaces
	hexStr = strings.ReplaceAll(hexStr, " ", "")

	// Check if the string has an even length
	if len(hexStr)%2 != 0 {
		return false
	}

	// Check if the string contains only valid hex characters
	for _, r := range strings.ToUpper(hexStr) {
		if !((r >= '0' && r <= '9') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}

	return true
}

// HexToBytes converts a hexadecimal string to a byte slice
// Returns an error if the input is not a valid hexadecimal string
func (s *HexService) HexToBytes(hexStr string) ([]byte, error) {
	// Remove any spaces and convert to uppercase for consistency
	hexStr = strings.ReplaceAll(hexStr, " ", "")
	hexStr = strings.ToUpper(hexStr)

	// Use IsValidHex to check if the string is valid
	if !s.IsValidHex(hexStr) {
		return nil, errors.New("invalid hex string")
	}

	return hex.DecodeString(hexStr)
}

// BytesToHex converts a byte slice to a hexadecimal string
func (s *HexService) BytesToHex(bytes []byte) string {
	return strings.ToUpper(hex.EncodeToString(bytes))
}
