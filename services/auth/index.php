<?php
// SERVICE AUTH (full PHP): login membuat token, /api/me menunjukkan siapa pemanggilnya.
require __DIR__ . '/config.php';

ini_set('display_errors', '0');
header('Content-Type: application/json');

function respond(int $status, array $body): never
{
    http_response_code($status);
    echo json_encode($body + ['served_by' => 'auth-php']);
    exit;
}

function db(): PDO
{
    return new PDO(DB_DSN, DB_USER, DB_PASSWORD, [
        PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION,
        PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC,
    ]);
}

function base64Url(string $data): string
{
    return rtrim(strtr(base64_encode($data), '+/', '-_'), '=');
}

function login(): never
{
    $input = json_decode(file_get_contents('php://input'), true);
    $email = $input['email'] ?? null;
    $password = $input['password'] ?? null;
    // Pilihan "client" hanya untuk latihan Consumer
    $name = $input['client'] ?? 'web';
    if (!is_string($email) || !is_string($password) || !is_string($name) || !isset(CLIENTS[$name])) {
        respond(400, ['error' => 'bad request']);
    }
    $client = CLIENTS[$name];

    $stmt = db()->prepare('SELECT name, password_hash FROM users WHERE email = ?');
    $stmt->execute([$email]);
    $user = $stmt->fetch();
    if (!$user || !password_verify($password, $user['password_hash'])) {
        respond(401, ['error' => 'email atau password salah']);
    }

    $header = base64Url(json_encode(['alg' => 'HS256', 'typ' => 'JWT']));
    $payload = base64Url(json_encode([
        'key' => $client['key'], // APISIX memakai claim ini untuk mencari Consumer
        'sub' => $email,
        'exp' => time() + 3600,
    ]));
    $signature = base64Url(hash_hmac('sha256', "$header.$payload", $client['secret'], true));

    respond(200, ['token' => "$header.$payload.$signature", 'name' => $user['name']]);
}

// Token sudah diperiksa APISIX. Header X-Consumer-Username diisi oleh APISIX.
function me(): never
{
    $token = preg_replace('/^Bearer\s+/i', '', $_SERVER['HTTP_AUTHORIZATION'] ?? '');
    $claims = json_decode(base64_decode(strtr(explode('.', $token)[1] ?? '', '-_', '+/')), true);

    respond(200, [
        'consumer' => $_SERVER['HTTP_X_CONSUMER_USERNAME'] ?? null, // APLIKASI mana
        'user' => $claims['sub'] ?? null,                           // ORANG mana
    ]);
}

$path = parse_url($_SERVER['REQUEST_URI'], PHP_URL_PATH);
$method = $_SERVER['REQUEST_METHOD'];

try {
    if ($path === '/api/login' && $method === 'POST') {
        login();
    }
    if ($path === '/api/me' && $method === 'GET') {
        me();
    }
    respond(404, ['error' => 'tidak ada']);
} catch (Throwable $e) {
    error_log($e->getMessage());
    respond(500, ['error' => 'kesalahan server']);
}
