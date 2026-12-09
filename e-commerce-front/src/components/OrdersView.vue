<script setup>
import { ref, onMounted } from 'vue'
import { request, errorText, rupiah } from '../api'

const props = defineProps({ token: String })
const emit = defineEmits(['expired'])

const orders = ref([])
const error = ref('')
const loading = ref(true)

onMounted(async () => {
  const res = await request('/api/orders', { token: props.token })
  loading.value = false
  if (res.status === 401) return emit('expired')
  if (!res.ok) error.value = errorText(res)
  else orders.value = res.body.data || []
})
</script>

<template>
  <section>
    <p v-if="loading" class="muted">Memuat...</p>
    <p v-else-if="error" class="error">{{ error }}</p>
    <p v-else-if="!orders.length" class="muted">Belum ada pesanan.</p>
    <article v-for="o in orders" :key="o.id" class="card order">
      <h3>Pesanan #{{ o.id }}</h3>
      <p class="muted">{{ new Date(o.created_at.replace(' ', 'T').replace(/\+00$/, 'Z')).toLocaleString('id-ID') }}</p>
      <ul>
        <li v-for="(i, n) in o.items" :key="n">{{ i.name }} × {{ i.qty }} ({{ rupiah(i.price) }})</li>
      </ul>
      <p class="price">{{ rupiah(o.total) }}</p>
    </article>
  </section>
</template>
