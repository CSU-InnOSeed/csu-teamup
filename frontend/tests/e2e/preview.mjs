import { defineConfig } from 'vite'

// Reproduce the same-origin deployment only in the integration suite.
const target = process.env.TEAMUP_BACKEND
const admin = process.env.TEAMUP_ADMIN_SITE
export default defineConfig({
  preview: {
    proxy: {
      '/api/v1': { target, ws: true },
      '/admin/api/v1': { target },
      ...(admin ? { '/admin': { target: admin } } : {}),
    },
  },
})
