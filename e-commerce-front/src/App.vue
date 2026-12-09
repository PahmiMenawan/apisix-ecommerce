<script setup>
import { ref } from 'vue'
import LoginForm from './components/LoginForm.vue'
import ShopView from './components/ShopView.vue'
import OrdersView from './components/OrdersView.vue'
import LabView from './components/LabView.vue'

// sessionStorage: cukup untuk lab, hilang saat tab ditutup
const session = ref(JSON.parse(sessionStorage.getItem('session') || 'null'))
const tab = ref('shop')
const message = ref('')

const views = { shop: ShopView, orders: OrdersView, lab: LabView }
const tabs = { shop: 'Toko', orders: 'Pesanan', lab: 'Panel Lab' }

function signIn(data) {
  session.value = data
  message.value = ''
  tab.value = 'shop'
  sessionStorage.setItem('session', JSON.stringify(data))
}

function signOut(reason = '') {
  session.value = null
  message.value = reason
  sessionStorage.removeItem('session')
}
</script>

<template>
  <header>
    <h1>Toko Lab APISIX</h1>
    <nav v-if="session">
      <button v-for="(label, key) in tabs" :key="key" :class="{ active: tab === key }" @click="tab = key">
        {{ label }}
      </button>
      <span class="muted">{{ session.name }}</span>
      <button @click="signOut()">Logout</button>
    </nav>
  </header>

  <main>
    <template v-if="!session">
      <p v-if="message" class="error">{{ message }}</p>
      <LoginForm @success="signIn" />
    </template>
    <component
      :is="views[tab]"
      v-else
      :token="session.token"
      @expired="signOut('Sesi berakhir atau token ditolak, silakan login lagi.')"
    />
  </main>
</template>

<style>
* { box-sizing: border-box; }
body { margin: 0; font-family: system-ui, sans-serif; background: #f4f5f7; color: #1d2330; }
header { display: flex; flex-wrap: wrap; gap: 12px; justify-content: space-between; align-items: center;
  padding: 12px 24px; background: #fff; border-bottom: 1px solid #e2e5ea; }
h1 { font-size: 1.2rem; margin: 0; }
h2, h3 { margin: 0 0 6px; }
h3 { font-size: 1rem; }
nav, .toolbar { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
main { max-width: 1100px; margin: 0 auto; padding: 24px; }
button { padding: 7px 14px; border: 1px solid #cfd4dc; border-radius: 6px; background: #fff; cursor: pointer; }
button.primary, button.active { background: #2557d6; border-color: #2557d6; color: #fff; }
button:disabled { opacity: .5; cursor: default; }
input, select { padding: 7px 10px; border: 1px solid #cfd4dc; border-radius: 6px; }
.card { background: #fff; border: 1px solid #e2e5ea; border-radius: 10px; padding: 16px; }
.login { max-width: 360px; margin: 40px auto; display: grid; gap: 10px; }
.login label { display: grid; gap: 4px; }
.check { display: flex; gap: 4px; align-items: center; }
.shop { display: grid; grid-template-columns: 1fr 280px; gap: 20px; align-items: start; }
@media (max-width: 760px) { .shop { grid-template-columns: 1fr; } }
.grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); gap: 14px; margin-top: 14px; }
.product .icon { font-size: 2.6rem; }
.line { display: flex; justify-content: space-between; align-items: center; gap: 8px; margin: 6px 0; }
.order { margin-bottom: 12px; }
.price { font-weight: 700; }
.muted { color: #69707d; font-size: .9rem; }
.error { color: #b3261e; }
.notice { color: #1b7a3d; }
.badge { padding: 4px 10px; border-radius: 99px; background: #fde7e5; color: #8c1d18; font-size: .85rem; }
.badge.php-legacy { background: #e8e6fb; color: #3b2f8c; }
.badge.go-new { background: #dcf3f6; color: #0b5c69; }
.log { columns: 3; font-size: .85rem; }
</style>
