<script setup>
import { ref, computed } from 'vue'
import { request, errorText } from '../api'

const props = defineProps({ token: String })

const identity = ref('')
const withToken = ref(true)
const log = ref([])
const running = ref(false)

const summary = computed(() => {
  const count = {}
  for (const r of log.value) count[r.label] = (count[r.label] || 0) + 1
  return Object.entries(count)
})

async function whoAmI() {
  const res = await request('/api/me', { token: withToken.value ? props.token : null })
  identity.value = res.ok
    ? `Consumer (aplikasi): ${res.body.consumer} · User (orang): ${res.body.user}`
    : errorText(res)
}

async function run(times) {
  running.value = true
  log.value = []
  for (let i = 1; i <= times; i++) {
    const res = await request('/api/products', {
      token: withToken.value ? props.token : null,
    })
    const label = res.ok ? res.body.served_by : `HTTP ${res.status}`
    log.value.push({ n: i, label, upstream: res.upstream })
  }
  running.value = false
}
</script>

<template>
  <section class="card">
    <p class="muted">
      Untuk melihat load balancing 90/10, circuit breaker, dan Consumer.
    </p>
    <div class="toolbar">
      <button @click="whoAmI">Cek identitas (/api/me)</button>
      <span>{{ identity }}</span>
    </div>
    <hr />
    <div class="toolbar">
      <label class="check"><input v-model="withToken" type="checkbox" /> Kirim token</label>
      <button :disabled="running" @click="run(1)">1 request</button>
      <button class="primary" :disabled="running" @click="run(50)">50 request</button>
    </div>
    <p>
      Mode rusak Go:
      <a href="http://localhost:8013/api/toggle-fail" target="_blank" rel="noopener">nyalakan / matikan</a>
    </p>

    <div v-if="summary.length" class="toolbar">
      <span v-for="[label, n] in summary" :key="label" class="badge" :class="label">{{ label }}: {{ n }}</span>
    </div>
    <ol class="log">
      <li v-for="r in log" :key="r.n">{{ r.label }} <span class="muted">{{ r.upstream }}</span></li>
    </ol>
  </section>
</template>
