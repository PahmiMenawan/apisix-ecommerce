<?php
// Kredensial khusus lab (lihat docker/docker-compose.yml)
const DB_DSN = 'pgsql:host=127.0.0.1;port=5433;dbname=ecommerce';
const DB_USER = 'lab';
const DB_PASSWORD = 'lab_password';

// HARUS sama dengan secret di Consumer "ecommerce-web" dan jwtSecret di Go
const JWT_SECRET = '48ru9sTF5IvXvpCqPsB455vQcrHs7nRD';
