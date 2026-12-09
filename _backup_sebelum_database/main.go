package main

import (
	"encoding/json"
	"net/http"
	"time"
	"sync/atomic"

	"github.com/golang-jwt/jwt/v5"
)

// HARUS sama persis dengan credential Consumer di APISIX (langkah 2)
const (
	jwtKey    = "ecommerce-web"
	jwtSecret = "48ru9sTF5IvXvpCqPsB455vQcrHs7nRD"
)

var failMode atomic.Bool

func toggleFail(w http.ResponseWriter, r *http.Request) {
	failMode.Store(!failMode.Load())
	writeJSON(w, 200, map[string]bool{"fail_mode": failMode.Load()})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func products(w http.ResponseWriter, r *http.Request) {
	if failMode.Load() {
	writeJSON(w, 500, map[string]string{"error": "simulated failure"})
	return
}
	writeJSON(w, 200, map[string]string{"served_by": "go-new"})
}

func login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, 400, map[string]string{"error": "bad request"})
		return
	}
	// Hardcode HANYA untuk lab. Aslinya cek ke database + hash password.
	if in.Email != "user@test.com" || in.Password != "password123" {
		writeJSON(w, 401, map[string]string{"error": "email atau password salah"})
		return
	}

	claims := jwt.MapClaims{
		"key": jwtKey, // APISIX memakai claim ini untuk mencari Consumer
		"sub": in.Email,
		"exp": time.Now().Add(time.Hour).Unix(),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(jwtSecret))
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "gagal membuat token"})
		return
	}
	writeJSON(w, 200, map[string]string{"token": token})
}

func main() {
	http.HandleFunc("/api/products", products)
	http.HandleFunc("/api/login", login)
	http.HandleFunc("/api/toggle-fail", toggleFail)
	http.ListenAndServe(":8002", nil)
}