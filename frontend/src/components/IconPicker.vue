<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { describeError, iconsApi, type IconAsset } from '../api'

const props = defineProps<{ modelValue: string }>()
const emit = defineEmits<{ (e: 'update:modelValue', value: string): void; (e: 'close'): void }>()

const tab = ref<'emoji' | 'library' | 'upload'>('emoji')
const emoji = ref(props.modelValue && !/^https?:|^\/api\/|^icon:/.test(props.modelValue) ? props.modelValue : '')
const iconifyName = ref('')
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
  loadLibrary()
})
</script>

<template>
  <div class="icon-picker-backdrop" @click.self="emit('close')">
    <div class="icon-picker" role="dialog" aria-modal="true" aria-label="选择图标">
      <header>
        <div class="icon-tabs" role="tablist">
          <button :class="{ active: tab === 'emoji' }" role="tab" @click="tab = 'emoji'">表情</button>
          <button :class="{ active: tab === 'library' }" role="tab" @click="tab = 'library'; loadLibrary()">图标库</button>
          <button :class="{ active: tab === 'upload' }" role="tab" @click="tab = 'upload'">上传</button>
        </div>
        <button class="icon-close" aria-label="关闭" @click="emit('close')">×</button>
      </header>

      <template v-if="tab === 'emoji'">
        <div class="emoji-grid">
          <button v-for="value in EMOJI" :key="value" :class="{ active: emoji === value }" :title="value" @click="useEmoji(value)">{{ value }}</button>
        </div>
        <div class="iconify-row">
          <label>Iconify 图标名
            <input v-model="iconifyName" placeholder="例如 simple-icons:github" @keydown.enter.prevent="chooseIconify">
          </label>
          <button class="secondary-button" @click="chooseIconify">使用</button>
        </div>
        <p class="icon-hint">图标名会以 <code>icon:名称</code> 保存，前端按需渲染；纯文本图标（如 ↗）始终可用。</p>
      </template>

      <template v-else-if="tab === 'library'">
        <div class="library-toolbar">
          <input v-model="query" placeholder="搜索图标名称" @keydown.enter.prevent="page = 1; loadLibrary()">
          <button class="secondary-button" @click="page = 1; loadLibrary()">搜索</button>
          <button class="secondary-button" :disabled="!assets.length" @click="selectAllVisible">全选</button>
          <button class="danger-button" :disabled="!selected.length || deleting" @click="removeSelected">{{ deleting ? '删除中…' : `删除选中 (${selected.length})` }}</button>
        </div>
        <p v-if="error" class="icon-error">{{ error }}</p>
        <div v-if="loading" class="icon-hint">加载中…</div>
        <div v-else-if="!assets.length" class="icon-hint">图标库还是空的，先在上传页添加一张图片。</div>
        <div v-else class="library-grid">
          <div v-for="asset in assets" :key="asset.hash" class="library-item" :class="{ selected: selected.includes(asset.hash) }">
            <button class="library-pick" :title="asset.name" @click="choose(asset.url)">
              <img :src="asset.url" :alt="asset.name" loading="lazy">
            </button>
            <label class="library-check" :title="selected.includes(asset.hash) ? '取消选中' : '选中以批量删除'">
              <input type="checkbox" :checked="selected.includes(asset.hash)" @change="toggleSelect(asset.hash)">
            </label>
          </div>
        </div>
        <div v-if="total > 60" class="library-pager">
          <button :disabled="page <= 1" @click="prevPage">上一页</button>
          <span>{{ page }} / {{ pageCount }}</span>
          <button :disabled="page >= pageCount" @click="nextPage">下一页</button>
        </div>
      </template>

      <template v-else>
        <p class="icon-hint">支持 PNG / JPEG / WebP / GIF，不超过 512 KB；SVG 出于安全原因不接受。</p>
        <p v-if="error" class="icon-error">{{ error }}</p>
        <input ref="fileInput" class="visually-hidden" type="file" accept="image/png,image/jpeg,image/webp,image/gif" @change="onFile">
        <button class="primary-button" :disabled="uploading" @click="fileInput?.click()">{{ uploading ? '上传中…' : '选择图片上传' }}</button>
      </template>
    </div>
  </div>
</template>

<style scoped>
.icon-picker-backdrop{position:fixed;inset:0;z-index:80;display:grid;place-items:center;background:#02070fcc;padding:20px}
.icon-picker{width:min(560px,100%);max-height:80vh;overflow:auto;border-radius:18px;border:1px solid #9eb4d833;background:#0b1728;padding:18px}
.icon-picker header{display:flex;align-items:center;justify-content:space-between;gap:12px;margin-bottom:14px}
.icon-tabs{display:inline-flex;border:1px solid #9eb4d833;border-radius:10px;overflow:hidden}
.icon-tabs button{border:0;background:transparent;color:#a9bee5;padding:8px 12px;font-size:13px;cursor:pointer}
.icon-tabs button.active{background:#2f6bff;color:#fff}
.icon-close{border:0;background:transparent;color:#a9bee5;font-size:22px;line-height:1;cursor:pointer}
.emoji-grid{display:grid;grid-template-columns:repeat(8,1fr);gap:6px}
.emoji-grid button{font-size:22px;padding:6px 0;border-radius:10px;border:1px solid transparent;background:#ffffff08;cursor:pointer}
.emoji-grid button.active,.emoji-grid button:hover{border-color:#2f6bff;background:#2f6bff22}
.iconify-row{display:flex;align-items:flex-end;gap:10px;margin-top:14px}
.iconify-row label{flex:1;display:flex;flex-direction:column;gap:6px;font-size:12px;color:#a9bee5}
.icon-hint{font-size:12px;color:#7f96bd;margin:12px 0 0}
.icon-error{font-size:12px;color:#ff9b9b;margin:10px 0 0}
.library-toolbar{display:flex;gap:8px;margin-bottom:12px}
.danger-button{border:1px solid #ff9b9b55;border-radius:8px;background:#ff9b9b14;color:#ffb4b4;padding:5px 10px;cursor:pointer;font-size:12px}
.danger-button:disabled{opacity:.45;cursor:not-allowed}
.library-grid{display:grid;grid-template-columns:repeat(6,1fr);gap:8px}
.library-item{position:relative;border-radius:10px;border:1px solid #9eb4d81f;background:#ffffff08}
.library-item.selected{border-color:#2f6bff;background:#2f6bff18}
.library-pick{width:100%;padding:6px;border:0;border-radius:10px;background:transparent;cursor:pointer;display:grid;place-items:center}
.library-check{position:absolute;top:4px;right:4px;display:grid;place-items:center;cursor:pointer}
.library-check input{width:14px;height:14px;accent-color:#2f6bff;cursor:pointer}
.library-grid img{width:36px;height:36px;object-fit:contain}
.library-pager{display:flex;align-items:center;justify-content:center;gap:12px;margin-top:14px;font-size:12px;color:#a9bee5}
.library-pager button{border:1px solid #9eb4d833;border-radius:8px;background:#ffffff08;color:#a9bee5;padding:5px 10px;cursor:pointer}
.visually-hidden{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0)}
</style>
