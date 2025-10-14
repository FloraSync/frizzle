package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Setup test keys
func setupTestKeys(t *testing.T) (*rsa.PrivateKey, *rsa.PublicKey) {
	// Generate a new private key
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err, "Failed to generate private key")

	// Extract public key
	publicKey := &privateKey.PublicKey

	// Write private key to file
	privateKeyBytes := x509.MarshalPKCS1PrivateKey(privateKey)
	privateKeyPEM := pem.EncodeToMemory(
		&pem.Block{
			Type:  "RSA PRIVATE KEY",
			Bytes: privateKeyBytes,
		},
	)
	err = os.WriteFile(privKeyPath, privateKeyPEM, 0600)
	require.NoError(t, err, "Failed to write private key to file")

	// Write public key to file
	publicKeyBytes, err := x509.MarshalPKIXPublicKey(publicKey)
	require.NoError(t, err, "Failed to marshal public key")
	publicKeyPEM := pem.EncodeToMemory(
		&pem.Block{
			Type:  "PUBLIC KEY",
			Bytes: publicKeyBytes,
		},
	)
	err = os.WriteFile(pubKeyPath, publicKeyPEM, 0644)
	require.NoError(t, err, "Failed to write public key to file")

	return privateKey, publicKey
}

func cleanupTestKeys(t *testing.T) {
	os.Remove(privKeyPath)
	os.Remove(pubKeyPath)
}

func TestMintJWTHandler(t *testing.T) {
	// Setup test keys
	_, _ = setupTestKeys(t)
	defer cleanupTestKeys(t)

	// Test cases
	testCases := []struct {
		name           string
		queryParams    string
		expectedStatus int
		validateToken  bool
	}{
		{
			name:           "Default JWT (admin=false)",
			queryParams:    "",
			expectedStatus: http.StatusOK,
			validateToken:  true,
		},
		{
			name:           "Admin JWT (admin=true)",
			queryParams:    "?admin=true",
			expectedStatus: http.StatusOK,
			validateToken:  true,
		},
		{
			name:           "Invalid admin parameter",
			queryParams:    "?admin=invalid",
			expectedStatus: http.StatusBadRequest,
			validateToken:  false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest("GET", "/mint-jwt"+tc.queryParams, nil)
			require.NoError(t, err)

			rr := httptest.NewRecorder()
			handler := http.HandlerFunc(mintJWTHandler)

			handler.ServeHTTP(rr, req)

			// Check status code
			assert.Equal(t, tc.expectedStatus, rr.Code, "handler returned wrong status code")

			// If we expect a valid token, validate the response
			if tc.validateToken {
				// Check that we got a JSON response
				assert.Equal(t, "application/json", rr.Header().Get("Content-Type"))

				// Parse the response
				var response map[string]string
				err = json.Unmarshal(rr.Body.Bytes(), &response)
				require.NoError(t, err, "Failed to parse JSON response")

				// Check that we got a token
				token, exists := response["token"]
				assert.True(t, exists, "Response does not contain a token")
				assert.NotEmpty(t, token, "Token is empty")
			}
		})
	}
}

func TestVerifyJWTHandler(t *testing.T) {
	// Setup test keys
	_, _ = setupTestKeys(t)
	defer cleanupTestKeys(t)

	// Create a valid token for testing
	claims := CustomClaims{
		Admin: true,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			Issuer:    issuer,
		},
	}

	// Create an expired token for testing
	expiredClaims := CustomClaims{
		Admin: true,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Hour)),
			Issuer:    issuer,
		},
	}

	// Create a token with wrong issuer
	wrongIssuerClaims := CustomClaims{
		Admin: true,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			Issuer:    "wrong-issuer",
		},
	}

	// Load private key
	signBytes, err := os.ReadFile(privKeyPath)
	require.NoError(t, err, "Failed to read private key")

	signKey, err := jwt.ParseRSAPrivateKeyFromPEM(signBytes)
	require.NoError(t, err, "Failed to parse private key")

	// Sign tokens
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	validTokenString, err := token.SignedString(signKey)
	require.NoError(t, err, "Failed to sign token")

	expiredToken := jwt.NewWithClaims(jwt.SigningMethodRS256, expiredClaims)
	expiredTokenString, err := expiredToken.SignedString(signKey)
	require.NoError(t, err, "Failed to sign expired token")

	wrongIssuerToken := jwt.NewWithClaims(jwt.SigningMethodRS256, wrongIssuerClaims)
	wrongIssuerTokenString, err := wrongIssuerToken.SignedString(signKey)
	require.NoError(t, err, "Failed to sign wrong issuer token")

	// Test cases
	testCases := []struct {
		name           string
		authHeader     string
		expectedStatus int
	}{
		{
			name:           "Valid token",
			authHeader:     "Bearer " + validTokenString,
			expectedStatus: http.StatusOK,
		},
		{
			name:           "No Authorization header",
			authHeader:     "",
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "Invalid Authorization format",
			authHeader:     "InvalidFormat " + validTokenString,
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "Expired token",
			authHeader:     "Bearer " + expiredTokenString,
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "Wrong issuer",
			authHeader:     "Bearer " + wrongIssuerTokenString,
			expectedStatus: http.StatusUnauthorized,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest("GET", "/verify-jwt", nil)
			require.NoError(t, err)

			if tc.authHeader != "" {
				req.Header.Set("Authorization", tc.authHeader)
			}

			rr := httptest.NewRecorder()
			handler := http.HandlerFunc(verifyJWTHandler)

			handler.ServeHTTP(rr, req)

			// Check status code
			assert.Equal(t, tc.expectedStatus, rr.Code, "handler returned wrong status code")

			// If we expect a successful response, validate the JSON
			if tc.expectedStatus == http.StatusOK {
				// Check that we got a JSON response
				assert.Equal(t, "application/json", rr.Header().Get("Content-Type"))

				// Parse the response
				var response map[string]interface{}
				err = json.Unmarshal(rr.Body.Bytes(), &response)
				require.NoError(t, err, "Failed to parse JSON response")

				// Check that the token is valid
				valid, exists := response["valid"]
				assert.True(t, exists, "Response does not contain 'valid' field")
				assert.True(t, valid.(bool), "Token is not valid")

				// Check that we got claims
				claimsMap, exists := response["claims"]
				assert.True(t, exists, "Response does not contain claims")
				assert.NotNil(t, claimsMap, "Claims are nil")

				// Check admin claim
				claimsObj := claimsMap.(map[string]interface{})
				admin, exists := claimsObj["admin"]
				assert.True(t, exists, "Claims do not contain admin field")
				assert.True(t, admin.(bool), "Admin claim is not true")
			}
		})
	}
}

func TestWsHandler(t *testing.T) {
	// Setup test keys
	_, _ = setupTestKeys(t)
	defer cleanupTestKeys(t)

	// Create a test server
	s := httptest.NewServer(http.HandlerFunc(wsHandler))
	defer s.Close()

	// Create a valid JWT for testing
	claims := CustomClaims{
		Admin: true,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			Issuer:    issuer,
		},
	}

	// Load private key
	signBytes, err := os.ReadFile(privKeyPath)
	require.NoError(t, err, "Failed to read private key")

	signKey, err := jwt.ParseRSAPrivateKeyFromPEM(signBytes)
	require.NoError(t, err, "Failed to parse private key")

	// Sign token
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tokenString, err := token.SignedString(signKey)
	require.NoError(t, err, "Failed to sign token")

	// Convert http:// to ws://
	u := url.URL{Scheme: "ws", Host: s.Listener.Addr().String(), Path: "/ws"}

	// Create WebSocket connection
	headers := http.Header{}
	headers.Add("Authorization", "Bearer "+tokenString)
	conn, _, err := websocket.DefaultDialer.Dial(u.String(), headers)
	require.NoError(t, err, "Failed to connect to WebSocket")
	defer conn.Close()

	// Test sending and receiving messages
	testMessage := "test message"
	err = conn.WriteMessage(websocket.TextMessage, []byte(testMessage))
	require.NoError(t, err, "Failed to write WebSocket message")

	_, message, err := conn.ReadMessage()
	require.NoError(t, err, "Failed to read WebSocket message")
	assert.Equal(t, testMessage, string(message), "Received message doesn't match sent message")
}

// Integration test that mints a token and then verifies it
func TestMintAndVerifyJWT(t *testing.T) {
	// Setup test keys
	_, _ = setupTestKeys(t)
	defer cleanupTestKeys(t)

	// Step 1: Mint a token
	mintReq, err := http.NewRequest("GET", "/mint-jwt?admin=true", nil)
	require.NoError(t, err)

	mintRR := httptest.NewRecorder()
	mintHandler := http.HandlerFunc(mintJWTHandler)

	mintHandler.ServeHTTP(mintRR, mintReq)

	// Check that minting was successful
	assert.Equal(t, http.StatusOK, mintRR.Code, "mint handler returned wrong status code")

	// Parse the response to get the token
	var mintResponse map[string]string
	err = json.Unmarshal(mintRR.Body.Bytes(), &mintResponse)
	require.NoError(t, err, "Failed to parse JSON response from mint handler")

	token, exists := mintResponse["token"]
	assert.True(t, exists, "Mint response does not contain a token")
	assert.NotEmpty(t, token, "Token is empty")

	// Step 2: Verify the token
	verifyReq, err := http.NewRequest("GET", "/verify-jwt", nil)
	require.NoError(t, err)
	verifyReq.Header.Set("Authorization", "Bearer "+token)

	verifyRR := httptest.NewRecorder()
	verifyHandler := http.HandlerFunc(verifyJWTHandler)

	verifyHandler.ServeHTTP(verifyRR, verifyReq)

	// Check that verification was successful
	assert.Equal(t, http.StatusOK, verifyRR.Code, "verify handler returned wrong status code")

	// Parse the response
	var verifyResponse map[string]interface{}
	err = json.Unmarshal(verifyRR.Body.Bytes(), &verifyResponse)
	require.NoError(t, err, "Failed to parse JSON response from verify handler")

	// Check that the token is valid
	valid, exists := verifyResponse["valid"]
	assert.True(t, exists, "Verify response does not contain 'valid' field")
	assert.True(t, valid.(bool), "Token is not valid")

	// Check that we got claims
	claimsMap, exists := verifyResponse["claims"]
	assert.True(t, exists, "Verify response does not contain claims")
	assert.NotNil(t, claimsMap, "Claims are nil")

	// Check admin claim
	claimsObj := claimsMap.(map[string]interface{})
	admin, exists := claimsObj["admin"]
	assert.True(t, exists, "Claims do not contain admin field")
	assert.True(t, admin.(bool), "Admin claim is not true")
}
