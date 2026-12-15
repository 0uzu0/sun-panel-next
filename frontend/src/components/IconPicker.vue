<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { describeError, iconsApi, type IconAsset } from '../api'

const props = defineProps<{ modelValue: string; siteUrl?: string }>()
const emit = defineEmits<{ (e: 'update:modelValue', value: string): void; (e: 'close'): void }>()

const tab = ref<'emoji' | 'auto' | 'library' | 'upload'>('emoji')
const emoji = ref(props.modelValue && !/^https?:|^\/api\/|^icon:/.test(props.modelValue) ? props.modelValue : '')
const iconifyName = ref('')
const autoUrl = ref('')
const fetching = ref(false)
const fetchError = ref('')
const assets = ref<IconAsset[]>([])
const query = ref('')
const page = ref(1)
const total = ref(0)
const loading = ref(false)
const uploading = ref(false)
const deleting = ref(false)
const error = ref('')
const selected = ref<string[]>([])
const fileInput = ref<HTMLInputElement | null>(null)

/** 常用入口图标，覆盖 NAS/媒体/开发/生活几类高频场景。 */
const EMOJI = [
  '🏠','🖥️','📁','📊','🎬','🎵','📷','🛒','⚙️','🔒','☁️','📦',
  '🧰','🛠️','🐳','💾','🌐','🔗','📡','🕹️','🎮','📚','✉️','📅',
  '🧠','🔬','🧪','🩺','🏦','💡','🔔','📈','🗂️','🧭','🚀','🌙'
]
const pageCount = computed(() => Math.max(1, Math.ceil(total.value / 60)))

async function loadLibrary() {
  loading.value = true
  error.value = ''
  try {
    const result = await iconsApi.list(page.value, 60, query.value.trim())
    assets.value = result.items || []
    total.value = result.total || 0
    selected.value = selected.value.filter(hash => assets.value.some(asset => asset.hash === hash))
  } catch (e) {
    error.value = describeError(e)
  } finally {
    loading.value = false
  }
}
function toggleSelect(hash: string) {
  selected.value = selected.value.includes(hash) ? selected.value.filter(item => item !== hash) : [...selected.value, hash]
}
function selectAllVisible() {
  selected.value = assets.value.map(asset => asset.hash)
}
async function removeSelected() {
  if (!selected.value.length || deleting.value) return
  if (!confirm(`确定删除选中的 ${selected.value.length} 个图标？引用这些图标的卡片会回退为纯文本显示。`)) return
  deleting.value = true
  error.value = ''
  try {
    await iconsApi.remove(selected.value)
    selected.value = []
    await loadLibrary()
  } catch (e) {
    error.value = describeError(e)
  } finally {
    deleting.value = false
  }
}
function choose(value: string) {
  emit('update:modelValue', value)
  emit('close')
}
function chooseIconify() {
  const name = iconifyName.value.trim()
  if (!name) return
  choose('icon:' + name.replace(/^icon:/, ''))
}
function useEmoji(value: string) {
  emoji.value = value
  choose(value)
}
async function fetchSiteIcon() {
  const value = autoUrl.value.trim()
  if (!value) {
    fetchError.value = '请输入要获取图标的网站地址'
    return
  }
  fetching.value = true
  fetchError.value = ''
  try {
    const asset = await iconsApi.fetchSite(value)
    choose(asset.url)
  } catch (e) {
    fetchError.value = describeError(e)
  } finally {
    fetching.value = false
  }
}
async function onFile(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) return
  uploading.value = true
  error.value = ''
  try {
    const asset = await iconsApi.upload(file)
    choose(asset.url)
  } catch (e) {
    error.value = describeError(e)
  } finally {
    uploading.value = false
    input.value = ''
  }
}
function prevPage() {
  if (page.value <= 1) return
  page.value -= 1
  loadLibrary()
}
function nextPage() {
  if (page.value >= pageCount.value) return
  page.value += 1
  loadLibrary()
}
onMounted(() => {
  emoji.value = props.modelValue && !/^https?:|^\/api\/|^icon:/.test(props.modelValue) ? props.modelValue : ''
  if (props.modelValue.startsWith('icon:')) iconifyName.value = props.modelValue.slice(5)
  autoUrl.value = props.siteUrl?.trim() || ''
  loadLibrary()
})
</script>

<template>
  <div class="modal-backdrop modal-top" @click.self="emit('close')" @keydown.esc.stop="emit('close')">
    <div class="dialog dialog-wide icon-picker" role="dialog" aria-modal="true" aria-labelledby="icon-picker-title">
      <button type="button" class="dialog-close" aria-label="关闭" @click="emit('close')">×</button>
      <h2 id="icon-picker-title">选择图标</h2>
      <div class="icon-tabs" role="tablist" aria-label="图标来源">
        <button type="button" :class="{ active: tab === 'emoji' }" role="tab" :aria-selected="tab === 'emoji'" @click="tab = 'emoji'">表情</button>
        <button type="button" :class="{ active: tab === 'auto' }" role="tab" :aria-selected="tab === 'auto'" @click="tab = 'auto'">自动获取</button>
        <button type="button" :class="{ active: tab === 'library' }" role="tab" :aria-selected="tab === 'library'" @click="tab = 'library'; loadLibrary()">图标库</button>
        <button type="button" :class="{ active: tab === 'upload' }" role="tab" :aria-selected="tab === 'upload'" @click="tab = 'upload'">上传</button>
      </div>

      <template v-if="tab === 'emoji'">
        <div class="emoji-grid">
          <button v-for="value in EMOJI" :key="value" type="button" :class="{ active: emoji === value }" :aria-pressed="emoji === value" :title="value" @click="useEmoji(value)">{{ value }}</button>
        </div>
        <div class="iconify-row">
          <label>Iconify 图标名
            <input v-model="iconifyName" placeholder="例如 simple-icons:github" @keydown.enter.prevent="chooseIconify">
          </label>
          <button type="button" class="secondary-button" @click="chooseIconify">使用</button>
        </div>
        <p class="icon-hint">图标名会以 <code>icon:名称</code> 保存，前端按需渲染；纯文本图标（如 ↗）始终可用。</p>
      </template>

      <template v-else-if="tab === 'auto'">
        <p class="icon-hint">输入网站地址，服务端会读取网站声明的图标，找不到时回退到 <code>/favicon.ico</code>，获取成功后存入图标库。</p>
        <div class="auto-fetch-row">
          <label>网站地址
            <input v-model="autoUrl" type="text" inputmode="url" placeholder="https://example.com" @keydown.enter.prevent="fetchSiteIcon">
          </label>
          <button type="button" class="primary-button" :disabled="fetching" @click="fetchSiteIcon">{{ fetching ? '获取中…' : '自动获取' }}</button>
        </div>
        <p v-if="fetchError" class="icon-error">{{ fetchError }}</p>
        <p v-else class="icon-hint">仅支持 PNG / JPEG / WebP / GIF / ICO，不超过 512 KB；SVG 出于安全原因不接受。</p>
      </template>

      <template v-else-if="tab === 'library'">
        <div class="library-toolbar">
          <input v-model="query" aria-label="搜索图标名称" placeholder="搜索图标名称" @keydown.enter.prevent="page = 1; loadLibrary()">
          <button type="button" class="secondary-button" @click="page = 1; loadLibrary()">搜索</button>
          <button type="button" class="secondary-button" :disabled="!assets.length" @click="selectAllVisible">全选</button>
          <button type="button" class="danger-button" :disabled="!selected.length || deleting" @click="removeSelected">{{ deleting ? '删除中…' : `删除选中 (${selected.length})` }}</button>
        </div>
        <p v-if="error" class="icon-error">{{ error }}</p>
        <div v-if="loading" class="icon-hint">加载中…</div>
        <div v-else-if="!assets.length" class="icon-hint">图标库还是空的，先在上传页添加一张图片。</div>
        <div v-else class="library-grid">
          <div v-for="asset in assets" :key="asset.hash" class="library-item" :class="{ selected: selected.includes(asset.hash) }">
            <button type="button" class="library-pick" :title="asset.name" @click="choose(asset.url)">
              <img :src="asset.url" :alt="asset.name" loading="lazy">
            </button>
            <label class="library-check" :title="selected.includes(asset.hash) ? '取消选中' : '选中以批量删除'">
              <input type="checkbox" :checked="selected.includes(asset.hash)" @change="toggleSelect(asset.hash)">
            </label>
          </div>
        </div>
        <div v-if="total > 60" class="library-pager">
          <button type="button" :disabled="page <= 1" @click="prevPage">上一页</button>
          <span>{{ page }} / {{ pageCount }}</span>
          <button type="button" :disabled="page >= pageCount" @click="nextPage">下一页</button>
        </div>
      </template>

      <template v-else>
        <p class="icon-hint">支持 PNG / JPEG / WebP / GIF / ICO，不超过 512 KB；SVG 出于安全原因不接受。</p>
        <p v-if="error" class="icon-error">{{ error }}</p>
        <input ref="fileInput" class="visually-hidden" type="file" accept="image/png,image/jpeg,image/webp,image/gif,image/x-icon,.ico" @change="onFile">
        <button type="button" class="primary-button" :disabled="uploading" @click="fileInput?.click()">{{ uploading ? '上传中…' : '选择图片上传' }}</button>
      </template>
    </div>
  </div>
</template>

<style scoped>
.icon-picker{width:min(640px,100%);max-height:86vh;overflow-y:auto}
.icon-picker h2{margin:0 0 16px;padding-right:36px}
.icon-tabs{display:inline-flex;gap:2px;margin-bottom:16px;padding:3px;border:1px solid var(--border);border-radius:var(--radius-sm);background:var(--bg-sunken)}
.icon-tabs button{border:0;border-radius:calc(var(--radius-sm) - 3px);background:transparent;color:var(--text-muted);padding:7px 14px;font:inherit;font-size:13px;cursor:pointer;transition:background .15s,color .15s}
.icon-tabs button:hover{color:var(--text);background:var(--tint)}
.icon-tabs button.active{background:var(--accent);color:var(--accent-contrast)}
.emoji-grid{display:grid;grid-template-columns:repeat(8,1fr);gap:6px}
.emoji-grid button{font-size:22px;padding:6px 0;border-radius:10px;border:1px solid transparent;background:var(--tint-weak);cursor:pointer}
.emoji-grid button.active,.emoji-grid button:hover{border-color:var(--accent);background:var(--accent-soft)}
.iconify-row{display:flex;align-items:flex-end;gap:10px;margin-top:14px}
.iconify-row label{flex:1;min-width:0;display:flex;flex-direction:column;gap:6px;margin:0;font-size:12px;color:var(--text-muted)}
.iconify-row input{margin-top:0}
.auto-fetch-row{display:flex;align-items:flex-end;gap:10px;margin-top:12px}
.auto-fetch-row label{flex:1;min-width:0;display:flex;flex-direction:column;gap:6px;margin:0;font-size:12px;color:var(--text-muted)}
.auto-fetch-row input{margin-top:0}
.icon-picker .primary-button,.icon-picker .secondary-button,.icon-picker .danger-button{display:inline-flex;align-items:center;justify-content:center;margin:0;padding:10px 14px;font-size:13px;white-space:nowrap}
.icon-hint{font-size:12px;line-height:1.6;color:var(--text-soft);margin:12px 0 0}
.icon-error{font-size:12px;color:var(--danger);margin:10px 0 0}
.library-toolbar{display:flex;flex-wrap:wrap;align-items:center;gap:8px;margin-bottom:12px}
.library-toolbar input{flex:1;min-width:160px;width:auto;margin-top:0}
.library-grid{display:grid;grid-template-columns:repeat(6,1fr);gap:8px}
.library-item{position:relative;border-radius:10px;border:1px solid var(--border);background:var(--tint-weak);transition:border-color .15s,background .15s}
.library-item:hover{border-color:var(--border-strong)}
.library-item.selected,.library-item.selected:hover{border-color:var(--accent);background:var(--accent-soft)}
.library-pick{width:100%;padding:6px;border:0;border-radius:10px;background:transparent;cursor:pointer;display:grid;place-items:center}
.library-check{position:absolute;top:4px;right:4px;display:grid;place-items:center;cursor:pointer}
.library-check input{width:14px;height:14px;margin:0;padding:0;border:0;accent-color:var(--accent);cursor:pointer}
.library-grid img{width:36px;height:36px;object-fit:contain}
.library-pager{display:flex;align-items:center;justify-content:center;gap:12px;margin-top:14px;font-size:12px;color:var(--text-muted)}
.library-pager button{border:1px solid var(--border-strong);border-radius:var(--radius-sm);background:var(--tint);color:var(--accent-text);padding:7px 12px;font:inherit;cursor:pointer}
.library-pager button:disabled{opacity:.45;cursor:not-allowed}
.visually-hidden{position:absolute;width:1px;height:1px;margin:0;padding:0;border:0;overflow:hidden;clip:rect(0 0 0 0)}
.icon-tabs button:focus-visible,.emoji-grid button:focus-visible,.library-pick:focus-visible,.library-pager button:focus-visible,.icon-picker .primary-button:focus-visible,.icon-picker .secondary-button:focus-visible,.icon-picker .danger-button:focus-visible,.auto-fetch-row input:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
@media (max-width:520px){
  .emoji-grid{grid-template-columns:repeat(6,1fr)}
  .library-grid{grid-template-columns:repeat(4,1fr)}
  .library-toolbar input{flex-basis:100%}
  .auto-fetch-row{flex-wrap:wrap}
  .auto-fetch-row .primary-button{width:100%}
}
</style>
