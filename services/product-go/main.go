// SERVICE PRODUCT versi baru (Go), menerima 10% trafik.
package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"sync/atomic"

	_ "github.com/jackc/pgx/v5/stdlib"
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

func serverError(w http.ResponseWriter, message string) {
	writeJSON(w, 500, map[string]string{"error": message, "served_by": "go-new"})
}

// toggleFail menyalakan/mematikan kegagalan palsu untuk latihan circuit breaker.
func toggleFail(w http.ResponseWriter, r *http.Request) {
	failMode.Store(!failMode.Load())
	writeJSON(w, 200, map[string]bool{"fail_mode": failMode.Load()})
}

func products(w http.ResponseWriter, r *http.Request) {
	if failMode.Load() {
		serverError(w, "simulated failure")
		return
	}

	like := "%" + r.URL.Query().Get("q") + "%"
	rows, err := db.QueryContext(r.Context(),
		`SELECT id, name, category, price, stock, icon
		   FROM products
		  WHERE name ILIKE $1 OR category ILIKE $1
		  ORDER BY id`, like)
	if err != nil {
		log.Println(err)
		serverError(w, "kesalahan server")
		return
	}
	defer rows.Close()

	list := []product{}
	for rows.Next() {
		var p product
		if err := rows.Scan(&p.ID, &p.Name, &p.Category, &p.Price, &p.Stock, &p.Icon); err != nil {
			log.Println(err)
			serverError(w, "kesalahan server")
			return
		}
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		log.Println(err)
		serverError(w, "kesalahan server")
		return
	}
	writeJSON(w, 200, map[string]any{"served_by": "go-new", "data": list})
}

func main() {
	var err error
	db, err = sql.Open("pgx", dbURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	http.HandleFunc("GET /api/products", products)
	http.HandleFunc("/api/toggle-fail", toggleFail)
	log.Println("product-go di :8013")
	log.Fatal(http.ListenAndServe(":8013", nil))
}
