<script setup>
import { ref } from 'vue'
import { login, errorText } from '../api'

const emit = defineEmits(['success'])

const email = ref('user@test.com')
const password = ref('password123')
const client = ref('web')
const error = ref('')
const busy = ref(false)

async function submit() {
  busy.value = true
  error.value = ''
  const res = await login(email.value, password.value, client.value)
  busy.value = false
  if (!res.ok) {
    error.value = errorText(res)
    return
  }
  emit('success', { token: res.body.token, name: res.body.name || email.value })
}
</script>

<template>
  <form class="card login" @submit.prevent="submit">
    <h2>Masuk</h2>
    <p class="muted">Payload login dienkripsi, lalu dibuka oleh plugin di APISIX.</p>
    <label>Email <input v-model="email" type="email" required /></label>
    <label>Password <input v-model="password" type="password" required /></label>
    <label>
      Masuk sebagai aplikasi
      <select v-model="client">
        <option value="web">Web (ecommerce-web)</option>
        <option value="mobile">Mobile (ecommerce-mobile)</option>
      </select>
    </label>
    <button class="primary" :disabled="busy">{{ busy ? 'Memproses...' : 'Login' }}</button>
    <p v-if="error" class="error">{{ error }}</p>
  </form>
</template>
