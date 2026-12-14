<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ApiError, describeError, sharesApi, type ShareCard, type SharePayload } from '../api'
import { useI18n } from '../i18n'

const props = defineProps<{ token: string }>()
const { t } = useI18n()

const payload = ref<SharePayload | null>(null)
const password = ref('')
const needPassword = ref(false)
const loading = ref(true)
const error = ref('')
const title = ref('')

/** 与登录态导航页一致的地址选择：访客在私网时优先内网地址。 */
function privateNetwork() {
  const host = window.location.hostname
  return !host || host === 'localhost' || host.endsWith('.local') || /^(127\.|10\.|192\.168\.|169\.254\.)/.test(host) || /^172\.(1[6-9]|2\d|3[01])\./.test(host) || host === '::1'
}
function safeUrl(raw: string | undefined): string {
  const value = (raw || '').trim()
  if (!value) return ''
  try {
    const parsed = new URL(value, window.location.origin)
    return parsed.protocol === 'http:' || parsed.protocol === 'https:' ? value : ''
  } catch {
    return ''
  }
}
function cardURL(card: ShareCard): string {
  const lan = safeUrl(card.url_lan), wan = safeUrl(card.url_wan), base = safeUrl(card.url)
  return privateNetwork() ? (lan || base || wan) : (wan || base || lan)
}
async function load() {
  loading.value = true
  error.value = ''
  try {
    payload.value = await sharesApi.public(props.token, needPassword.value ? password.value : undefined)
    title.value = payload.value.scope === 'group' ? (payload.value.group?.title || t('share.groupFallback')) : t('share.cardFallback')
    needPassword.value = false
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) {
      needPassword.value = true
      error.value = e.message
    } else if (e instanceof ApiError && e.status === 410) {
      error.value = t('share.expired')
    } else {
      error.value = describeError(e)
    }
  } finally {
    loading.value = false
  }
}
function submitPassword() {
  if (!password.value) return
  load()
}
onMounted(load)
</script>

<template>
  <main class="share-page">
    <header class="share-head">
      <a class="brand" href="/"><span class="brand-icon">S</span><span>Sun-Panel <b>Next</b></span></a>
      <span class="share-badge">{{ t('share.badge') }}</span>
    </header>

    <section v-if="loading" class="share-state">{{ t('share.loading') }}</section>

    <section v-else-if="needPassword" class="share-state">
      <h2>{{ t('share.needPasswordTitle') }}</h2>
      <p class="share-muted">{{ t('share.needPasswordHint') }}</p>
      <form class="share-password" @submit.prevent="submitPassword">
        <input v-model="password" type="password" autocomplete="off" :placeholder="t('share.passwordPlaceholder')" :aria-label="t('share.passwordPlaceholder')">
        <button class="primary-button" type="submit">{{ t('share.enter') }}</button>
      </form>
      <p v-if="error" class="share-error">{{ error }}</p>
    </section>

    <section v-else-if="error" class="share-state">
      <h2>{{ t('share.errorTitle') }}</h2>
      <p class="share-error">{{ error }}</p>
      <a class="secondary-button" href="/">{{ t('share.backHome') }}</a>
    </section>

    <template v-else-if="payload">
      <h1 class="share-title">{{ title }}</h1>
      <div class="share-grid">
        <template v-if="payload.scope === 'group'">
          <a v-for="card in payload.cards" :key="card.title + card.url" class="link-card share-card" :class="'size-' + card.size" :href="cardURL(card) || undefined" target="_blank" rel="noopener noreferrer">
            <div class="card-top"><span class="app-icon">{{ card.icon || '↗' }}</span></div>
            <div><strong>{{ card.title }}</strong><p>{{ card.url }}</p></div>
          </a>
        </template>
        <a v-else-if="payload.card" class="link-card share-card size-2x1" :href="cardURL(payload.card) || undefined" target="_blank" rel="noopener noreferrer">
          <div class="card-top"><span class="app-icon">{{ payload.card.icon || '↗' }}</span></div>
          <div><strong>{{ payload.card.title }}</strong><p>{{ payload.card.url }}</p></div>
        </a>
      </div>
      <p v-if="!payload.cards?.length && !payload.card" class="share-muted">{{ t('share.empty') }}</p>
    </template>
    <footer class="footer">SUN-PANEL NEXT · SHARED VIEW</footer>
  </main>
</template>

<style scoped>
.share-page{min-height:100vh;padding:28px clamp(18px,4vw,56px) 40px;display:flex;flex-direction:column;gap:22px}
.share-head{display:flex;align-items:center;justify-content:space-between;gap:12px}
.share-badge{font-size:12px;color:#8ee2b0;border:1px solid #8ee2b033;border-radius:999px;padding:4px 10px}
.share-state{max-width:420px;margin:10vh auto;display:flex;flex-direction:column;gap:12px;text-align:center}
.share-muted{font-size:13px;color:#7f96bd}
.share-error{font-size:13px;color:#ff9b9b}
.share-password{display:flex;gap:8px}
.share-title{font-size:24px;margin:8px 0 0}
.share-grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(190px,1fr));gap:14px}
.share-card{text-decoration:none}
</style>
