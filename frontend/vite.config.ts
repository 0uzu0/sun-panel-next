import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, '.', '')
  return {
    plugins: [vue()],
    server: {
      port: 5173,
      proxy: {
        '/api': {
          target: env.API_PROXY_TARGET || 'http://127.0.0.1:3002',
          // 保持原始 Host，后端同源校验会比较 Origin 与 Host；改写后开发环境写请求会被拒绝。
          changeOrigin: false,
        },
      },
    },
  }
})
