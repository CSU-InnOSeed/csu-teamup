import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), ['TEAMUP_', 'VITE_ADMIN_URL'])
  if (env.VITE_ADMIN_URL) {
    const url = new URL(env.VITE_ADMIN_URL)
    if (!['http:', 'https:'].includes(url.protocol) || url.href !== url.origin + '/') {
      throw new Error('VITE_ADMIN_URL 应为管理站的 HTTP(S) 根地址，不含 /admin 路径')
    }
  }
  const target = env.TEAMUP_BACKEND || 'http://127.0.0.1:8080'
  const proxy = { '/api/v1': { target, ws: true } }
  return { plugins: [react()], server: { proxy }, preview: { proxy } }
})
