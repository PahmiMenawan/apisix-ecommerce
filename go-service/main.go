// Service BARU: login dan produk (10% trafik).
package main

import (
	"database/sql"
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/golang-jwt/jwt/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/bcrypt"
)

// HARUS sama persis dengan credential Consumer di APISIX
const (
	jwtKey    = "ecommerce-web"
	jwtSecret = "48ru9sTF5IvXvpCqPsB455vQcrHs7nRD"
)

// Kredensial khusus lab (lihat docker/docker-compose.yml)
const dbURL = "postgres://lab:lab_password@127.0.0.1:5433/ecommerce?sslmode=disable"

var (
	db       *sql.DB
	failMode atomic.Bool
)

type product struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Price    int    `json:"price"`
	Stock    int    `json:"stock"`
	Icon     string `json:"icon"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message, "served_by": "go-new"})
}

// toggleFail menyalakan/mematikan kegagalan palsu untuk latihan circuit breaker.
func toggleFail(w http.ResponseWriter, r *http.Request) {
	failMode.Store(!failMode.Load())
	writeJSON(w, 200, map[string]bool{"fail_mode": failMode.Load()})
}

func products(w http.ResponseWriter, r *http.Request) {
	if failMode.Load() {
		fail(w, 500, "simulated failure")
		return
	}

	// Raw query dengan parameter ($1): input user tidak pernah ditempel ke SQL
	like := "%" + r.URL.Query().Get("q") + "%"
	rows, err := db.QueryContext(r.Context(),
		`SELECT id, name, category, price, stock, icon
		   FROM products
		  WHERE name ILIKE $1 OR category ILIKE $1
		  ORDER BY id`, like)
	if err != nil {
		log.Println(err)
		fail(w, 500, "kesalahan server")
		return
	}
	defer rows.Close()

	list := []product{}
	for rows.Next() {
		var p product
		if err := rows.Scan(&p.ID, &p.Name, &p.Category, &p.Price, &p.Stock, &p.Icon); err != nil {
			log.Println(err)
			fail(w, 500, "kesalahan server")
			return
		}
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		log.Println(err)
		fail(w, 500, "kesalahan server")
		return
	}
	writeJSON(w, 200, map[string]any{"served_by": "go-new", "data": list})
}

func login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		fail(w, 405, "method not allowed")
		return
	}
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, 400, "bad request")
		return
	}

	var name, hash string
	err := db.QueryRowContext(r.Context(),
		`SELECT name, password_hash FROM users WHERE email = $1`, in.Email).Scan(&name, &hash)
	if err == sql.ErrNoRows {
		fail(w, 401, "email atau password salah")
		return
	}
	if err != nil {
		log.Println(err)
		fail(w, 500, "kesalahan server")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
		fail(w, 401, "email atau password salah")
		return
	}

	claims := jwt.MapClaims{
		"key": jwtKey, // APISIX memakai claim ini untuk mencari Consumer
		"sub": in.Email,
		"exp": time.Now().Add(time.Hour).Unix(),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(jwtSecret))
	if err != nil {
		fail(w, 500, "gagal membuat token")
		return
	}
	writeJSON(w, 200, map[string]string{"token": token, "name": name})
}

func main() {
	addr := flag.String("addr", ":8002", "alamat listen")
	flag.Parse()

	var err error
	db, err = sql.Open("pgx", dbURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	http.HandleFunc("/api/products", products)
	http.HandleFunc("/api/login", login)
	http.HandleFunc("/api/toggle-fail", toggleFail)
	log.Println("go-service di " + *addr)
	log.Fatal(http.ListenAndServe(*addr, nil))
}
