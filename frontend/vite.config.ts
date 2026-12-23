import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), 'TEAMUP_')
  const target = env.TEAMUP_BACKEND || 'http://127.0.0.1:8080'
  const proxy = { '/api/v1': { target, ws: true }, '/admin/api/v1': { target } }
  return { plugins: [react()], server: { proxy }, preview: { proxy } }
})
