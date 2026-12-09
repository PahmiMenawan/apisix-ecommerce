-- Dijalankan otomatis SEKALI, saat volume database masih kosong.
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE users (
    id            SERIAL PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE,
    name          TEXT NOT NULL,
    password_hash TEXT NOT NULL
);

CREATE TABLE products (
    id       SERIAL PRIMARY KEY,
    name     TEXT NOT NULL,
    category TEXT NOT NULL,
    price    INTEGER NOT NULL CHECK (price >= 0),
    stock    INTEGER NOT NULL CHECK (stock >= 0),
    icon     TEXT NOT NULL
);

CREATE TABLE orders (
    id         SERIAL PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id),
    total      INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE order_items (
    id         SERIAL PRIMARY KEY,
    order_id   INTEGER NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    product_id INTEGER NOT NULL REFERENCES products (id),
    qty        INTEGER NOT NULL CHECK (qty > 0),
    price      INTEGER NOT NULL
);

-- Akun contoh khusus lab (password disimpan sebagai hash bcrypt)
INSERT INTO users (email, name, password_hash)
VALUES ('user@test.com', 'Pembeli Contoh', crypt('password123', gen_salt('bf')));

INSERT INTO products (name, category, price, stock, icon) VALUES
    ('Keyboard Mekanik',   'Komputer', 550000,  25, '⌨️'),
    ('Mouse Wireless',     'Komputer', 175000,  40, '🖱️'),
    ('Monitor 24 inci',    'Komputer', 1850000, 12, '🖥️'),
    ('Headphone',          'Audio',    420000,  30, '🎧'),
    ('Speaker Bluetooth',  'Audio',    299000,  18, '🔊'),
    ('Mikrofon USB',       'Audio',    365000,  15, '🎙️'),
    ('Kamera Aksi',        'Gadget',   1250000,  8, '📷'),
    ('Jam Pintar',         'Gadget',   899000,  20, '⌚'),
    ('Power Bank 20000mAh','Gadget',   245000,  50, '🔋');
