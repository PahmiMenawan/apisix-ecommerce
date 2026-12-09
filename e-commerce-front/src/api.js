// Semua request lewat APISIX. Vue tidak tahu alamat PHP maupun Go.
const GATEWAY = 'http://localhost:9080'

// Harus sama dengan "key" di plugin payload-decoder (32 karakter).
// Terlihat di browser, jadi hanya menyamarkan payload, bukan pengaman.
const PAYLOAD_KEY = 'lab-payload-key-32-karakter-0001'

async function encryptPayload(obj) {
  const enc = new TextEncoder()
  const key = await crypto.subtle.importKey('raw', enc.encode(PAYLOAD_KEY), 'AES-GCM', false, ['encrypt'])
  const iv = crypto.getRandomValues(new Uint8Array(12))
  const cipher = new Uint8Array(
    await crypto.subtle.encrypt({ name: 'AES-GCM', iv }, key, enc.encode(JSON.stringify(obj))),
  )
  const out = new Uint8Array(iv.length + cipher.length)
  out.set(iv)
  out.set(cipher, iv.length)
  return { data: btoa(String.fromCharCode(...out)) }
}

// Selalu mengembalikan { status, ok, body, upstream }, tidak melempar error untuk status 4xx/5xx
export async function request(path, { token, method = 'GET', body, canary } = {}) {
  const headers = {}
  if (token) headers.Authorization = `Bearer ${token}`
  if (body) headers['Content-Type'] = 'application/json'
  if (canary) headers['X-Canary'] = 'true'

  let res
  try {
    res = await fetch(GATEWAY + path, { method, headers, body: body && JSON.stringify(body) })
  } catch {
    return { status: 0, ok: false, body: {}, upstream: null }
  }
  // Respons dari circuit breaker bisa kosong, jadi parsing dibuat aman
  const data = await res.json().catch(() => ({}))
  return { status: res.status, ok: res.ok, body: data, upstream: res.headers.get('X-Upstream-Addr') }
}

// client: 'web' atau 'mobile', menentukan Consumer mana yang tertulis di token
export async function login(email, password, client) {
  return request('/api/login', { method: 'POST', body: await encryptPayload({ email, password, client }) })
}

export function errorText({ status, body }) {
  if (status === 0) return 'Tidak bisa menghubungi gateway (APISIX mati, atau diblokir CORS)'
  if (status === 429) return 'Kuota request Consumer ini habis, coba lagi sebentar (429)'
  if (status === 503) return 'Layanan tidak tersedia (503): circuit breaker terbuka atau upstream belum diatur, cek log APISIX'
  return `${body.error || body.message || body.error_msg || 'Gagal'} (HTTP ${status})`
}

export const rupiah = (n) =>
  new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 }).format(n)
