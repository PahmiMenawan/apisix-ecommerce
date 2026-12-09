<?php
// SERVICE PRODUCT versi lama (PHP), menerima 90% trafik.
ini_set('display_errors', '0');
header('Content-Type: application/json');

function respond(int $status, array $body): never
{
    http_response_code($status);
    echo json_encode($body + ['served_by' => 'php-legacy'], JSON_UNESCAPED_UNICODE);
    exit;
}

if (parse_url($_SERVER['REQUEST_URI'], PHP_URL_PATH) !== '/api/products' || $_SERVER['REQUEST_METHOD'] !== 'GET') {
    respond(404, ['error' => 'tidak ada']);
}

try {
    // Kredensial khusus lab (lihat docker/docker-compose.yml)
    $pdo = new PDO('pgsql:host=127.0.0.1;port=5433;dbname=ecommerce', 'lab', 'lab_password', [
        PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION,
        PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC,
    ]);
    $q = '%' . trim((string) ($_GET['q'] ?? '')) . '%';
    $stmt = $pdo->prepare(
        'SELECT id, name, category, price, stock, icon
           FROM products
          WHERE name ILIKE ? OR category ILIKE ?
          ORDER BY id'
    );
    $stmt->execute([$q, $q]);
    respond(200, ['data' => $stmt->fetchAll()]);
} catch (Throwable $e) {
    error_log($e->getMessage());
    respond(500, ['error' => 'kesalahan server']);
}
