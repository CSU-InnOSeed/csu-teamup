import { execFileSync } from 'node:child_process'
import { mkdtempSync, rmdirSync, unlinkSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

export default function setup() {
  for (const key of ['TEAMUP_E2E_POSTGRES', 'TEAMUP_E2E_REDIS']) {
    if (!process.env[key] || !['127.0.0.1', 'localhost'].includes(new URL(process.env[key]).hostname))
      throw new Error('E2E requires a disposable loopback ' + key)
  }
  const dir = mkdtempSync(join(tmpdir(), 'lumate-e2e-'))
  const binary = join(dir, process.platform === 'win32' ? 'teamup.test.exe' : 'teamup.test')
  execFileSync('go', ['test', '-c', '-o', binary, './internal/bootstrap'], {
    cwd: process.env.TEAMUP_BACKEND_DIR || '../csu-teamup',
    windowsHide: true,
    stdio: 'inherit',
  })
  process.env.TEAMUP_TEST_BIN = binary
  return () => {
    unlinkSync(binary)
    rmdirSync(dir)
  }
}
