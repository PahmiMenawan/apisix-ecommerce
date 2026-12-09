// SERVICE CHECKOUT (full Go): membuat pesanan dan menampilkan riwayat.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Kredensial khusus lab (lihat docker/docker-compose.yml)
const dbURL = "postgres://lab:lab_password@127.0.0.1:5433/ecommerce?sslmode=disable"

// Sama dengan services/auth/config.php: claim "key" -> secret
var secrets = map[string]string{
	"ecommerce-web":    "48ru9sTF5IvXvpCqPsB455vQcrHs7nRD",
	"ecommerce-mobile": "93bf755526eadb95155c766e8d4dd40b",
}

var db *sql.DB

type item struct {
	Name  string `json:"name"`
	Qty   int    `json:"qty"`
	Price int    `json:"price"`
}

type order struct {
	ID        int    `json:"id"`
	Total     int    `json:"total"`
	CreatedAt string `json:"created_at"`
	Items     []item `json:"items"`
}

func writeJSON(w http.ResponseWriter, status int, v map[string]any) {
	v["served_by"] = "checkout-go"
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message})
}

func serverError(w http.ResponseWriter, err error) {
	log.Println(err)
	fail(w, 500, "kesalahan server")
}

// APISIX sudah memeriksa token. Diperiksa lagi karena port ini bisa diakses
// langsung, dan pesanan harus tahu siapa pemiliknya.
func withUser(next func(http.ResponseWriter, *http.Request, int)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		claims := jwt.MapClaims{}
		_, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) {
			key, _ := claims["key"].(string)
			secret, ok := secrets[key]
			if !ok {
				return nil, errors.New("key tidak dikenal")
			}
			return []byte(secret), nil
		}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
		if err != nil {
			fail(w, 401, "token tidak valid")
			return
		}

		var userID int
		email, _ := claims["sub"].(string)
		err = db.QueryRowContext(r.Context(), `SELECT id FROM users WHERE email = $1`, email).Scan(&userID)
		if err == sql.ErrNoRows {
			fail(w, 401, "user tidak dikenal")
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
		next(w, r, userID)
	}
}

func listOrders(w http.ResponseWriter, r *http.Request, userID int) {
	rows, err := db.QueryContext(r.Context(),
		`SELECT o.id, o.total, o.created_at::text, i.qty, i.price, p.name
		   FROM orders o
		   JOIN order_items i ON i.order_id = o.id
		   JOIN products p ON p.id = i.product_id
		  WHERE o.user_id = $1
		  ORDER BY o.id DESC, i.id`, userID)
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()

	orders := []*order{}
	for rows.Next() {
		var o order
		var it item
		if err := rows.Scan(&o.ID, &o.Total, &o.CreatedAt, &it.Qty, &it.Price, &it.Name); err != nil {
			serverError(w, err)
			return
		}
		if len(orders) == 0 || orders[len(orders)-1].ID != o.ID {
			orders = append(orders, &o)
		}
		last := orders[len(orders)-1]
		last.Items = append(last.Items, it)
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"data": orders})
}

type stockError string

func (e stockError) Error() string { return "stok tidak cukup: " + string(e) }

func saveOrder(ctx context.Context, userID int, wanted map[int]int) (orderID, total int, err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback() // tidak berefek setelah Commit

	// Urutkan id supaya urutan penguncian baris konsisten
	ids := make([]int, 0, len(wanted))
	for id := range wanted {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	prices := map[int]int{}
	for _, id := range ids {
		var name string
		var price, stock int
		err := tx.QueryRowContext(ctx,
			`SELECT name, price, stock FROM products WHERE id = $1 FOR UPDATE`, id).Scan(&name, &price, &stock)
		if err == sql.ErrNoRows {
			return 0, 0, stockError("produk tidak ada")
		}
		if err != nil {
			return 0, 0, err
		}
		if stock < wanted[id] {
			return 0, 0, stockError(name)
		}
		// Harga SELALU dari database, bukan dari browser
		prices[id] = price
		total += price * wanted[id]
	}

	err = tx.QueryRowContext(ctx,
		`INSERT INTO orders (user_id, total) VALUES ($1, $2) RETURNING id`, userID, total).Scan(&orderID)
	if err != nil {
		return 0, 0, err
	}
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO order_items (order_id, product_id, qty, price) VALUES ($1, $2, $3, $4)`,
			orderID, id, wanted[id], prices[id]); err != nil {
			return 0, 0, err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE products SET stock = stock - $1 WHERE id = $2`, wanted[id], id); err != nil {
			return 0, 0, err
		}
	}
	return orderID, total, tx.Commit()
}

func createOrder(w http.ResponseWriter, r *http.Request, userID int) {
	var in struct {
		Items []struct {
			ProductID int `json:"product_id"`
			Qty       int `json:"qty"`
		} `json:"items"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.Items) == 0 {
		fail(w, 400, "keranjang kosong atau tidak valid")
		return
	}

	wanted := map[int]int{}
	for _, it := range in.Items {
		if it.ProductID < 1 || it.Qty < 1 || it.Qty > 100 {
			fail(w, 400, "item tidak valid")
			return
		}
		wanted[it.ProductID] += it.Qty
	}

	orderID, total, err := saveOrder(r.Context(), userID, wanted)
	var noStock stockError
	if errors.As(err, &noStock) {
		fail(w, 409, noStock.Error())
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, 201, map[string]any{"order_id": orderID, "total": total})
}

func main() {
	var err error
	db, err = sql.Open("pgx", dbURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	http.HandleFunc("GET /api/orders", withUser(listOrders))
	http.HandleFunc("POST /api/orders", withUser(createOrder))
	log.Println("checkout-go di :8014")
	log.Fatal(http.ListenAndServe(":8014", nil))
}
