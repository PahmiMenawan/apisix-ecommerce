<script setup>
import { ref } from 'vue'

const GATEWAY = 'http://localhost:9080'

const email = ref('user@test.com')
const canary = ref(false)
const password = ref('password123')
const token = ref('')
const result = ref(null)
const error = ref(null)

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

async function login() {
  error.value = null
  try {
    const res = await fetch(`${GATEWAY}/api/login`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(await encryptPayload({ email: email.value, password: password.value })),
    })
    const data = await res.json()
    if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`)
    token.value = data.token
  } catch (e) {
    error.value = 'Login gagal: ' + e.message
  }
}

const path = ref('/api/products')
async function loadProducts() {
  result.value = null
  error.value = null
  try {
    const res = await fetch(`${GATEWAY}${path.value}`, {
      headers: token.value ? { Authorization: `Bearer ${token.value}` } : {},
    })
    const data = await res.json()
    if (!res.ok) throw new Error(`HTTP ${res.status}: ${JSON.stringify(data)}`)
    result.value = data
  } catch (e) {
    error.value = e.message
  }
}

function logout() {
  token.value = ''
  result.value = null
}
const tally = ref(null)

async function hit50() {
  const count = {}
  for (let i = 0; i < 50; i++) {
    const res = await fetch(`${GATEWAY}/api/products`, {
      headers: {
        Authorization: `Bearer ${token.value}`,
        ...(canary.value ? { 'X-Canary': 'true' } : {}),
      },
    })
    const name = res.ok ? (await res.json()).served_by : `HTTP ${res.status}`
    count[name] = (count[name] || 0) + 1
  }
  tally.value = count
}
</script>

<template>
  <h1>Lab APISIX</h1>

  <section>
    <h3>Login</h3>
    <input v-model="email" placeholder="email" />
    <input v-model="password" type="password" placeholder="password" />
    <button @click="login">Login</button>
    <button @click="logout">Logout</button>
    <p>Token: {{ token ? token.slice(0, 25) + '...' : '(belum login)' }}</p>
  </section>

  <section>
    <h3>Produk</h3>
    <button @click="loadProducts">Panggil /api/products</button>
    <select v-model="path">
      <option>/api/products</option>
      <option>/api/orders</option>
      <option>/api/cart</option>
    </select>
    <pre v-if="result">{{ result }}</pre>
    <button @click="hit50">Panggil 50x</button>
    <label><input type="checkbox" v-model="canary" /> X-Canary</label>
    <pre v-if="tally">{{ tally }}</pre>
  </section>

  <p v-if="error" style="color: red">{{ error }}</p>
</template>
