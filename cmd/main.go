package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/segmentio/kafka-go"
)

const (
	Port        = ":8800"
	issuer      = "frizzle-auth"
	privKeyPath = "private.key"
	pubKeyPath  = "public.key"
	kafkaBroker = "kafka:9092" // Kafka broker address
	kafkaTopic  = "frizzle"    // Kafka topic name
)

var (
	upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			// Allow all connections by default
			// In production, you should validate the origin
			return true
		},
	}
	kafkaProducer *kafka.Writer // Kafka producer
)

// Custom claims struct
type CustomClaims struct {
	Admin bool `json:"admin"`
	jwt.RegisteredClaims
}

func init() {
	fmt.Println("Starting server...")

	// Initialize Kafka producer
	kafkaProducer = &kafka.Writer{
		Addr:     kafka.TCP(kafkaBroker),
		Topic:    kafkaTopic,
		Balancer: &kafka.LeastBytes{},
	}
}

func handler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "Hello, World!")
}

func mintJWTHandler(w http.ResponseWriter, r *http.Request) {
	// Parse admin query parameter (default to false if not provided)
	adminParam := r.URL.Query().Get("admin")
	isAdmin := false
	if adminParam != "" {
		var err error
		isAdmin, err = strconv.ParseBool(adminParam)
		if err != nil {
			http.Error(w, "Invalid admin parameter, must be true or false", http.StatusBadRequest)
			return
		}
	}

	// Load private key
	signBytes, err := os.ReadFile(privKeyPath)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to read private key: %s", err), http.StatusInternalServerError)
		return
	}

	signKey, err := jwt.ParseRSAPrivateKeyFromPEM(signBytes)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to parse private key: %s", err), http.StatusInternalServerError)
		return
	}

	// Create the Claims
	claims := CustomClaims{
		Admin: isAdmin,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			Issuer:    issuer,
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tokenString, err := token.SignedString(signKey)

	if err != nil {
		http.Error(w, fmt.Sprintf("failed to sign token: %s", err), http.StatusInternalServerError)
		return
	}

	// Return token as JSON
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"token": tokenString})
}

func verifyJWTHandler(w http.ResponseWriter, r *http.Request) {
	// Extract token from Authorization header
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		http.Error(w, "Authorization header is required", http.StatusUnauthorized)
		return
	}

	// Check if the header starts with "Bearer "
	if !strings.HasPrefix(authHeader, "Bearer ") {
		http.Error(w, "Authorization header must start with Bearer", http.StatusUnauthorized)
		return
	}

	// Extract the token
	tokenString := strings.TrimPrefix(authHeader, "Bearer ")

	// Load public key
	verifyBytes, err := os.ReadFile(pubKeyPath)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to read public key: %s", err), http.StatusInternalServerError)
		return
	}

	verifyKey, err := jwt.ParseRSAPublicKeyFromPEM(verifyBytes)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to parse public key: %s", err), http.StatusInternalServerError)
		return
	}

	// Parse and verify token
	token, err := jwt.ParseWithClaims(tokenString, &CustomClaims{}, func(token *jwt.Token) (interface{}, error) {
		// Validate the alg is what we expect
		if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return verifyKey, nil
	})

	if err != nil {
		http.Error(w, fmt.Sprintf("invalid token: %s", err), http.StatusUnauthorized)
		return
	}

	// Extract claims
	claims, ok := token.Claims.(*CustomClaims)
	if !ok || !token.Valid {
		http.Error(w, "invalid token claims", http.StatusUnauthorized)
		return
	}

	// Verify issuer
	if claims.Issuer != issuer {
		http.Error(w, "invalid issuer", http.StatusUnauthorized)
		return
	}

	// Return claims as JSON
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"valid": true,
		"claims": map[string]interface{}{
			"admin":     claims.Admin,
			"issuer":    claims.Issuer,
			"expiresAt": claims.ExpiresAt,
		},
	})
}

func wsHandler(w http.ResponseWriter, r *http.Request) {
	// Verify JWT before upgrading to WebSocket
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		http.Error(w, "Authorization header is required", http.StatusUnauthorized)
		return
	}

	if !strings.HasPrefix(authHeader, "Bearer ") {
		http.Error(w, "Authorization header must start with Bearer", http.StatusUnauthorized)
		return
	}

	tokenString := strings.TrimPrefix(authHeader, "Bearer ")

	// Load public key
	verifyBytes, err := os.ReadFile(pubKeyPath)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to read public key: %s", err), http.StatusInternalServerError)
		return
	}

	verifyKey, err := jwt.ParseRSAPublicKeyFromPEM(verifyBytes)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to parse public key: %s", err), http.StatusInternalServerError)
		return
	}

	// Parse and verify token
	token, err := jwt.ParseWithClaims(tokenString, &CustomClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return verifyKey, nil
	})

	if err != nil {
		http.Error(w, fmt.Sprintf("invalid token: %s", err), http.StatusUnauthorized)
		return
	}

	_, ok := token.Claims.(*CustomClaims)
	if !ok || !token.Valid {
		http.Error(w, "invalid token claims", http.StatusUnauthorized)
		return
	}

	// Upgrade the connection to WebSocket
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("WebSocket upgrade failed:", err)
		return
	}
	defer conn.Close()

	// Handle WebSocket messages
	for {
		messageType, message, err := conn.ReadMessage()
		if err != nil {
			log.Println("WebSocket read error:", err)
			break
		}

		// Log the incoming message
		log.Printf("Received WebSocket message: %s", message)

		// Create Kafka message payload
		messagePayload := map[string]interface{}{
			"id":      uuid.New().String(),
			"payload": string(message), // Assuming message is text-based
		}
		messageJSON, err := json.Marshal(messagePayload)
		if err != nil {
			log.Println("JSON marshal error:", err)
			continue // Skip to the next WebSocket message
		}

		// Publish message to Kafka
		err = kafkaProducer.WriteMessages(context.Background(),
			kafka.Message{
				Value: messageJSON,
			},
		)
		if err != nil {
			log.Println("Kafka write error:", err)
		}

		// Echo the message back to the client
		if err := conn.WriteMessage(messageType, message); err != nil {
			log.Println("WebSocket write error:", err)
			break
		}
	}
}

func main() {
	http.HandleFunc("/", handler)
	http.HandleFunc("/mint-jwt", mintJWTHandler)
	http.HandleFunc("/verify-jwt", verifyJWTHandler)
	http.HandleFunc("/ws", wsHandler)
	fmt.Println("Server listening on port ", Port)
	error := http.ListenAndServe(Port, nil)

	if error != nil {
		fmt.Println("Error starting server")
	}

	defer func() {
		if err := kafkaProducer.Close(); err != nil {
			log.Println("Error closing Kafka producer:", err)
		}
		os.Exit(0)
	}()
}
