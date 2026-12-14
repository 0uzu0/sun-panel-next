<script setup lang="ts">
import { ref } from 'vue'
const apiStatus = ref<'checking' | 'online' | 'offline'>('checking')
fetch('/api/v1/health').then((r) => { if (!r.ok) throw new Error(); apiStatus.value = 'online' }).catch(() => { apiStatus.value = 'offline' })
</script>
<template>
  <main class="shell">
    <section class="hero">
      <div class="brand-mark">S</div>
      <p class="eyebrow">SELF-HOSTED DASHBOARD</p>
      <h1>Sun-Panel <span>Next</span></h1>
      <p class="intro">为你的自托管工作空间，构建一个清晰、统一的入口。</p>
      <div class="status"><span class="status-dot" :class="apiStatus"></span><span v-if="apiStatus === 'checking'">正在连接后端服务…</span><span v-else-if="apiStatus === 'online'">后端 API 已连接</span><span v-else>后端暂不可用，请启动 Go API 服务</span></div>
    </section>
    <footer>M1 · Project foundation</footer>
  </main>
</template>
