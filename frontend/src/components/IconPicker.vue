<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { describeError, iconsApi, type IconAsset } from '../api'
import AppIcon from './AppIcon.vue'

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
  <div class="modal-backdrop modal-top" @click.self="emit('close')" @keydown.esc.stop="emit('close')">
    <div class="dialog dialog-wide icon-picker" role="dialog" aria-modal="true" aria-labelledby="icon-picker-title">
      <button type="button" class="icon-btn dialog-close" aria-label="关闭" @click="emit('close')"><AppIcon name="close" :size="16"/></button>
      <p class="overline">图标</p>
      <h2 id="icon-picker-title">选择图标</h2>
      <div class="segmented icon-tabs" role="tablist" aria-label="图标来源">
        <button type="button" class="segment" :class="{ active: tab === 'emoji' }" role="tab" :aria-selected="tab === 'emoji'" @click="tab = 'emoji'">表情</button>
        <button type="button" class="segment" :class="{ active: tab === 'library' }" role="tab" :aria-selected="tab === 'library'" @click="tab = 'library'; loadLibrary()">图标库</button>
        <button type="button" class="segment" :class="{ active: tab === 'upload' }" role="tab" :aria-selected="tab === 'upload'" @click="tab = 'upload'">上传</button>
      </div>

      <template v-if="tab === 'emoji'">
        <div class="emoji-grid">
          <button v-for="value in EMOJI" :key="value" type="button" :class="{ active: emoji === value }" :aria-pressed="emoji === value" :title="value" @click="useEmoji(value)">{{ value }}</button>
        </div>
        <div class="form-row iconify-row">
          <label class="field">Iconify 图标名
            <input v-model="iconifyName" placeholder="例如 simple-icons:github" @keydown.enter.prevent="chooseIconify">
          </label>
          <button type="button" class="btn btn-secondary" @click="chooseIconify">使用</button>
        </div>
        <p class="hint">图标名会以 <code>icon:名称</code> 保存，前端按需渲染；纯文本图标（如 ↗）始终可用。</p>
      </template>

      <template v-else-if="tab === 'library'">
        <div class="library-toolbar">
          <input v-model="query" aria-label="搜索图标名称" placeholder="搜索图标名称" @keydown.enter.prevent="page = 1; loadLibrary()">
          <button type="button" class="btn btn-secondary btn-sm" @click="page = 1; loadLibrary()">搜索</button>
          <button type="button" class="btn btn-secondary btn-sm" :disabled="!assets.length" @click="selectAllVisible">全选</button>
          <button type="button" class="btn btn-danger btn-sm" :disabled="!selected.length || deleting" @click="removeSelected">{{ deleting ? '删除中…' : `删除选中 (${selected.length})` }}</button>
        </div>
        <p v-if="error" class="alert alert-error">{{ error }}</p>
        <div v-if="loading" class="hint">加载中…</div>
        <div v-else-if="!assets.length" class="hint">图标库还是空的，先在上传页添加一张图片。</div>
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
          <button type="button" class="btn btn-secondary btn-sm" :disabled="page <= 1" @click="prevPage">上一页</button>
          <span>{{ page }} / {{ pageCount }}</span>
          <button type="button" class="btn btn-secondary btn-sm" :disabled="page >= pageCount" @click="nextPage">下一页</button>
        </div>
      </template>

      <template v-else>
        <p class="hint">支持 PNG / JPEG / WebP / GIF / ICO / SVG，不超过 512 KB；上传的 SVG 按单色剪影渲染并随主题变色。</p>
        <p v-if="error" class="alert alert-error">{{ error }}</p>
        <input ref="fileInput" class="visually-hidden" type="file" accept="image/png,image/jpeg,image/webp,image/gif,image/x-icon,.ico,image/svg+xml,.svg" @change="onFile">
        <div class="form-row"><button type="button" class="btn btn-primary" :disabled="uploading" @click="fileInput?.click()"><AppIcon name="upload" :size="14"/>{{ uploading ? '上传中…' : '选择图片上传' }}</button></div>
      </template>
    </div>
  </div>
</template>
