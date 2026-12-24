import { Agent } from 'node:http'
import { defineConfig } from 'vite'

// Reproduce the same-origin deployment only in the integration suite.
const target = process.env.TEAMUP_BACKEND
const admin = process.env.TEAMUP_ADMIN_SITE
// Reuse loopback connections during bursts of requests from multiple browser contexts.
const agent = new Agent({ keepAlive: true, maxFreeSockets: 8 })
export default defineConfig({
  preview: {
    proxy: {
      '/api/v1': { target, ws: true, agent },
      '/admin/api/v1': { target, agent },
      ...(admin ? { '/admin': { target: admin } } : {}),
    },
  },
})
