<?php
// Service LAMA: produk (90% trafik) dan pesanan (belum dipindah ke Go).
require __DIR__ . '/config.php';

ini_set('display_errors', '0');
header('Content-Type: application/json');

function respond(int $status, array $body): never
{
    http_response_code($status);
    echo json_encode($body + ['served_by' => 'php-legacy'], JSON_UNESCAPED_UNICODE);
    exit;
}

function db(): PDO
{
    static $pdo = null;
    return $pdo ??= new PDO(DB_DSN, DB_USER, DB_PASSWORD, [
        PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION,
        PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC,
    ]);
}

// APISIX sudah memeriksa token. Diperiksa lagi di sini karena port PHP
// bisa diakses langsung, dan pesanan harus tahu siapa pemiliknya.
function currentUserId(): int
{
    $auth = $_SERVER['HTTP_AUTHORIZATION'] ?? '';
    $token = preg_replace('/^Bearer\s+/i', '', $auth);
    $parts = explode('.', $token);
    if (count($parts) !== 3) {
        respond(401, ['error' => 'token tidak ada']);
    }

    [$header, $payload, $signature] = $parts;
    $expected = rtrim(strtr(base64_encode(hash_hmac('sha256', "$header.$payload", JWT_SECRET, true)), '+/', '-_'), '=');
    $claims = json_decode(base64_decode(strtr($payload, '-_', '+/')), true);

    if (!hash_equals($expected, $signature) || ($claims['exp'] ?? 0) < time()) {
        respond(401, ['error' => 'token tidak valid']);
    }

    $stmt = db()->prepare('SELECT id FROM users WHERE email = ?');
    $stmt->execute([$claims['sub'] ?? '']);
    $id = $stmt->fetchColumn();
    if ($id === false) {
        respond(401, ['error' => 'user tidak dikenal']);
    }
    return (int) $id;
}

function listProducts(): never
{
    $q = trim((string) ($_GET['q'] ?? ''));
    $stmt = db()->prepare(
        'SELECT id, name, category, price, stock, icon
           FROM products
          WHERE name ILIKE ? OR category ILIKE ?
          ORDER BY id'
    );
    $stmt->execute(["%$q%", "%$q%"]);
    respond(200, ['data' => $stmt->fetchAll()]);
}

function listOrders(int $userId): never
{
    $stmt = db()->prepare(
        'SELECT o.id, o.total, o.created_at, i.qty, i.price, p.name
           FROM orders o
           JOIN order_items i ON i.order_id = o.id
           JOIN products p ON p.id = i.product_id
          WHERE o.user_id = ?
          ORDER BY o.id DESC, i.id'
    );
    $stmt->execute([$userId]);

    $orders = [];
    foreach ($stmt as $row) {
        $orders[$row['id']] ??= [
            'id' => (int) $row['id'],
            'total' => (int) $row['total'],
            'created_at' => $row['created_at'],
            'items' => [],
        ];
        $orders[$row['id']]['items'][] = [
            'name' => $row['name'],
            'qty' => (int) $row['qty'],
            'price' => (int) $row['price'],
        ];
    }
    respond(200, ['data' => array_values($orders)]);
}

function createOrder(int $userId): never
{
    $input = json_decode(file_get_contents('php://input'), true);
    $items = $input['items'] ?? null;
    if (!is_array($items) || $items === []) {
        respond(400, ['error' => 'keranjang kosong']);
    }

    // Gabungkan item ganda, lalu urutkan supaya urutan penguncian baris konsisten
    $wanted = [];
    foreach ($items as $item) {
        $id = filter_var($item['product_id'] ?? null, FILTER_VALIDATE_INT);
        $qty = filter_var($item['qty'] ?? null, FILTER_VALIDATE_INT, ['options' => ['min_range' => 1, 'max_range' => 100]]);
        if ($id === false || $qty === false) {
            respond(400, ['error' => 'item tidak valid']);
        }
        $wanted[$id] = ($wanted[$id] ?? 0) + $qty;
    }
    ksort($wanted);

    $pdo = db();
    $pdo->beginTransaction();

    $find = $pdo->prepare('SELECT name, price, stock FROM products WHERE id = ? FOR UPDATE');
    $lines = [];
    $total = 0;
    foreach ($wanted as $id => $qty) {
        $find->execute([$id]);
        $product = $find->fetch();
        if (!$product || $product['stock'] < $qty) {
            $pdo->rollBack();
            respond(409, ['error' => 'stok tidak cukup: ' . ($product['name'] ?? "produk $id")]);
        }
        // Harga SELALU dari database, bukan dari browser
        $lines[] = [$id, $qty, (int) $product['price']];
        $total += $qty * $product['price'];
    }

    $stmt = $pdo->prepare('INSERT INTO orders (user_id, total) VALUES (?, ?) RETURNING id');
    $stmt->execute([$userId, $total]);
    $orderId = (int) $stmt->fetchColumn();

    $addItem = $pdo->prepare('INSERT INTO order_items (order_id, product_id, qty, price) VALUES (?, ?, ?, ?)');
    $reduce = $pdo->prepare('UPDATE products SET stock = stock - ? WHERE id = ?');
    foreach ($lines as [$id, $qty, $price]) {
        $addItem->execute([$orderId, $id, $qty, $price]);
        $reduce->execute([$qty, $id]);
    }

    $pdo->commit();
    respond(201, ['order_id' => $orderId, 'total' => $total]);
}

$path = parse_url($_SERVER['REQUEST_URI'], PHP_URL_PATH);
$method = $_SERVER['REQUEST_METHOD'];

try {
    if ($path === '/api/products' && $method === 'GET') {
        listProducts();
    }
    if ($path === '/api/orders' && $method === 'GET') {
        listOrders(currentUserId());
    }
    if ($path === '/api/orders' && $method === 'POST') {
        createOrder(currentUserId());
    }
    // Route latihan (/lab/..., /api/cart) tetap dijawab seperti sebelumnya
    respond(200, ['port' => (int) $_SERVER['SERVER_PORT']]);
} catch (Throwable $e) {
    error_log($e->getMessage());
    respond(500, ['error' => 'kesalahan server']);
}
