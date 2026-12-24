import { execFileSync } from 'node:child_process'
import { readdirSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = dirname(fileURLToPath(import.meta.url))
const cli = createRequire(import.meta.url).resolve('@playwright/test/cli')
const specs = readdirSync(root)
  .filter((name) => name.endsWith('.spec.mjs'))
  .sort()
if (!specs.length) throw new Error('No browser test modules found')

function run(...args) {
  execFileSync(process.execPath, [cli, 'test', ...args], {
    cwd: resolve(root, '../..'),
    stdio: 'inherit',
    windowsHide: true,
    env: { ...process.env, CI: 'true' },
  })
}

for (const spec of specs) run(spec)
run('--repeat-each=2')
