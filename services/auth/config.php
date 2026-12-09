<?php
// Kredensial khusus lab (lihat docker/docker-compose.yml)
const DB_DSN = 'pgsql:host=127.0.0.1;port=5433;dbname=ecommerce';
const DB_USER = 'lab';
const DB_PASSWORD = 'lab_password';

// Satu aplikasi = satu Consumer di APISIX.
// "key" dan "secret" HARUS sama dengan credential jwt-auth Consumer tersebut,
// dan dengan daftar secret di services/checkout/main.go.
const CLIENTS = [
    'web' => ['key' => 'ecommerce-web', 'secret' => '48ru9sTF5IvXvpCqPsB455vQcrHs7nRD'],
    'mobile' => ['key' => 'ecommerce-mobile', 'secret' => '93bf755526eadb95155c766e8d4dd40b'],
];
