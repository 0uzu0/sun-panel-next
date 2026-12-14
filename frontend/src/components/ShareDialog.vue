<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { describeError, sharesApi, type ShareLink } from '../api'

const props = defineProps<{ scope: 'group' | 'card'; targetId: number; title: string }>()
const emit = defineEmits<{ (e: 'close'): void }>()

const password = ref('')
const expiresInHours = ref(0)
const creating = ref(false)
const error = ref('')
const created = ref<ShareLink | null>(null)
const links = ref<ShareLink[]>([])
const copied = ref(false)

const targetLinks = computed(() => links.value.filter((item) => item.scope === props.scope && item.target_id === props.targetId))

async function load() {
  try {
    const result = await sharesApi.list()
    links.value = result.items || []
  } catch (e) {
    error.value = describeError(e)
  }
}
async function create() {
  if (creating.value) return
  creating.value = true
  error.value = ''
  try {
    created.value = await sharesApi.create(props.scope, props.targetId, password.value, expiresInHours.value)
    password.value = ''
    await load()
  } catch (e) {
    error.value = describeError(e)
  } finally {
    creating.value = false
  }
}
async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    copied.value = true
    window.setTimeout(() => { copied.value = false }, 1600)
  } catch {
    error.value = '复制失败，请手动选择链接'
  }
}
async function remove(item: ShareLink) {
  try {
    await sharesApi.remove(item.id)
    if (created.value?.id === item.id) created.value = null
    await load()
  } catch (e) {
    error.value = describeError(e)
  }
}
function fullURL(path: string) {
  return path.startsWith('http') ? path : window.location.origin + path
}
function expiresLabel(value: string | null) {
  return value ? new Date(value).toLocaleString() : '永不过期'
}
onMounted(load)
</script>

<template>
  <div class="share-backdrop" @click.self="emit('close')">
    <div class="share-dialog" role="dialog" aria-modal="true" aria-labelledby="share-title">
      <header>
        <div>
          <p class="overline">SHARE</p>
          <h2 id="share-title">分享「{{ title }}」</h2>
        </div>
        <button class="share-close" aria-label="关闭" @click="emit('close')">×</button>
      </header>
      <p class="share-hint">分享链接只读、无需登录；说明与备注不会出现在分享页。</p>
      <div class="share-form">
        <label>访问密码（可选，至少 8 位）
          <input v-model="password" type="password" autocomplete="new-password" maxlength="128" placeholder="留空则公开访问">
        </label>
        <label>有效期
          <select v-model.number="expiresInHours">
            <option :value="0">永不过期</option>
            <option :value="24">1 天</option>
            <option :value="168">7 天</option>
            <option :value="720">30 天</option>
          </select>
        </label>
        <button class="primary-button" :disabled="creating" @click="create">{{ creating ? '创建中…' : '创建分享链接' }}</button>
      </div>
      <p v-if="error" class="share-error">{{ error }}</p>

      <div v-if="created" class="share-created">
        <p>链接已创建：</p>
        <div class="share-link-row">
          <input :value="fullURL(created.url)" readonly @focus="($event.target as HTMLInputElement).select()">
          <button class="secondary-button" @click="copy(fullURL(created.url))">{{ copied ? '已复制' : '复制' }}</button>
        </div>
        <p class="share-hint">{{ created.has_password ? '访问者需要输入密码。' : '无密码，持有链接即可访问。' }} · {{ expiresLabel(created.expires_at) }}</p>
      </div>

      <section v-if="targetLinks.length" class="share-existing">
        <h3>已有链接</h3>
        <ul>
          <li v-for="item in targetLinks" :key="item.id">
            <span class="share-token">{{ item.token.slice(0, 10) }}…</span>
            <span>{{ item.has_password ? '有密码' : '公开' }}</span>
            <span>{{ expiresLabel(item.expires_at) }}</span>
            <button class="secondary-button" @click="copy(fullURL(item.url))">复制</button>
            <button class="share-delete" @click="remove(item)">删除</button>
          </li>
        </ul>
      </section>
    </div>
  </div>
</template>

<style scoped>
.share-backdrop{position:fixed;inset:0;z-index:80;display:grid;place-items:center;background:#02070fcc;padding:20px}
.share-dialog{width:min(600px,100%);max-height:82vh;overflow:auto;border-radius:18px;border:1px solid #9eb4d833;background:#0b1728;padding:20px}
.share-dialog header{display:flex;align-items:flex-start;justify-content:space-between;gap:12px}
.share-dialog h2{margin:2px 0 0;font-size:20px}
.share-close{border:0;background:transparent;color:#a9bee5;font-size:22px;cursor:pointer}
.share-hint{font-size:12px;color:#7f96bd;margin:8px 0}
.share-form{display:grid;grid-template-columns:1fr 1fr auto;gap:10px;align-items:end;margin-top:12px}
.share-form label{display:flex;flex-direction:column;gap:6px;font-size:12px;color:#a9bee5}
.share-error{color:#ff9b9b;font-size:12px}
.share-created{margin-top:16px;padding:14px;border-radius:14px;background:#0f2138;border:1px solid #9eb4d81f}
.share-link-row{display:flex;gap:8px}
.share-link-row input{flex:1}
.share-existing{margin-top:18px}
.share-existing h3{font-size:14px;margin:0 0 8px}
.share-existing ul{list-style:none;margin:0;padding:0;display:flex;flex-direction:column;gap:8px}
.share-existing li{display:flex;align-items:center;gap:10px;font-size:12px;color:#a9bee5;padding:8px 10px;border-radius:10px;background:#ffffff06}
.share-token{font-family:ui-monospace,monospace;color:#dbe6ff}
.share-delete{border:0;background:transparent;color:#ff9b9b;cursor:pointer;margin-left:auto}
@media (max-width:640px){.share-form{grid-template-columns:1fr}}
</style>
