<script setup>
import { ref, computed, onMounted } from 'vue'
import { request, errorText, rupiah } from '../api'

const props = defineProps({ token: String })
const emit = defineEmits(['expired'])

const products = ref([])
const search = ref('')
const servedBy = ref('')
const error = ref('')
const notice = ref('')
const cart = ref({}) // { productId: { product, qty } }
const busy = ref(false)

const cartItems = computed(() => Object.values(cart.value))
const total = computed(() => cartItems.value.reduce((sum, i) => sum + i.qty * i.product.price, 0))

async function load() {
  error.value = ''
  const res = await request(`/api/products?q=${encodeURIComponent(search.value)}`, { token: props.token })
  if (res.status === 401) return emit('expired')
  servedBy.value = res.body.served_by || ''
  if (!res.ok) {
    error.value = errorText(res)
    return
  }
  if (!res.body.data) {
    error.value = 'Backend tidak mengirim data produk. Cek upstream product.'
    return
  }
  products.value = res.body.data
}

function add(product) {
  const line = (cart.value[product.id] ??= { product, qty: 0 })
  if (line.qty < product.stock) line.qty++
}

function remove(id) {
  if (--cart.value[id].qty <= 0) delete cart.value[id]
}

async function checkout() {
  busy.value = true
  error.value = ''
  notice.value = ''
  const res = await request('/api/orders', {
    token: props.token,
    method: 'POST',
    body: { items: cartItems.value.map((i) => ({ product_id: i.product.id, qty: i.qty })) },
  })
  busy.value = false
  if (res.status === 401) return emit('expired')
  if (!res.ok) {
    error.value = errorText(res)
    if (res.status === 0 || res.status === 404) error.value += '. Pastikan route checkout menerima method POST.'
    return
  }
  notice.value = `Pesanan #${res.body.order_id} dibuat, total ${rupiah(res.body.total)}`
  cart.value = {}
  await load()
}

onMounted(load)
</script>

<template>
  <div class="shop">
    <section>
      <form class="toolbar" @submit.prevent="load">
        <input v-model="search" placeholder="Cari nama atau kategori" />
        <button>Cari</button>
        <span v-if="servedBy" class="badge" :class="servedBy">dijawab {{ servedBy }}</span>
      </form>

      <p v-if="error" class="error">{{ error }}</p>
      <p v-if="notice" class="notice">{{ notice }}</p>

      <div class="grid">
        <article v-for="p in products" :key="p.id" class="card product">
          <div class="icon">{{ p.icon }}</div>
          <h3>{{ p.name }}</h3>
          <p class="muted">{{ p.category }} · stok {{ p.stock }}</p>
          <p class="price">{{ rupiah(p.price) }}</p>
          <button class="primary" :disabled="p.stock === 0" @click="add(p)">
            {{ p.stock === 0 ? 'Habis' : 'Tambah' }}
          </button>
        </article>
      </div>
      <p v-if="!products.length && !error" class="muted">Tidak ada produk.</p>
    </section>

    <aside class="card cart">
      <h2>Keranjang</h2>
      <p v-if="!cartItems.length" class="muted">Masih kosong.</p>
      <div v-for="i in cartItems" :key="i.product.id" class="line">
        <span>{{ i.product.name }} × {{ i.qty }}</span>
        <button @click="remove(i.product.id)">−</button>
      </div>
      <p class="price">Total {{ rupiah(total) }}</p>
      <button class="primary" :disabled="!cartItems.length || busy" @click="checkout">Checkout</button>
    </aside>
  </div>
</template>
