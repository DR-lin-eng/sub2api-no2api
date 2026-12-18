// The official CLI can create a project when the name does not exist. Link
// outside the upload directory first and require the selected project ID.
import { spawnSync } from 'node:child_process'
import { mkdtemp, readFile, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { pathToFileURL } from 'node:url'

// CLI 1.7.8 can exit during authentication before it writes JSON. Only
// report known categories, never CLI messages, credentials or signed URLs.
function failureCode(result, payload) {
  if (result.error?.code === 'ETIMEDOUT') return 'TIMEOUT'
  if (result.error || result.signal) return 'CLI_PROCESS_FAILED'
  const stderr = result.stderr || ''
  if (/Your token is not valid|Invalid EDGEONE_PAGES_API_TOKEN|status code 401/i.test(stderr)) return 'TOKEN_CHECK_FAILED'
  if (/status code 403/i.test(stderr)) return 'ACCESS_DENIED'
  if (/ECONNRESET|ETIMEDOUT|EAI_AGAIN|timeout of \d+ms exceeded|status code (?:429|5\d\d)/i.test(stderr)) return 'TRANSIENT_REQUEST_FAILURE'
  const known = ['AUTHENTICATION_FAILED', 'PROJECT_NOT_FOUND', 'PROJECT_LOOKUP_FAILED', 'PROJECT_LINK_FAILED', 'WORKSPACE_CONFIRMATION_REQUIRED']
  if (known.includes(payload?.errorCode)) return payload.errorCode
  return payload?.status === 'error' ? 'CLI_ERROR' : 'INVALID_CLI_RESPONSE'
}

async function runCLI(binary, args, cwd, token) {
  const linking = args[0] === 'link'
  for (let attempt = 1; ; attempt++) {
    // --token triggers cross-region discovery even with a region configured.
    // Use the CLI's native environment variables for both commands.
    const result = spawnSync(binary, ['makers', ...args, '--json'], {
      cwd,
      env: {
        PATH: process.env.PATH, HOME: cwd, CI: '1', NO_COLOR: '1',
        EDGEONE_PAGES_API_REGION: 'china', EDGEONE_PAGES_API_TOKEN: token,
      },
      encoding: 'utf8',
      timeout: linking ? 60_000 : 600_000,
      maxBuffer: 4 * 1024 * 1024,
    })
    let payload
    try {
      payload = JSON.parse(result.stdout?.trim().split(/\r?\n/).at(-1))
    } catch {
      // Never echo malformed CLI output.
    }
    if (result.status === 0 && payload?.status === 'success') return payload
    const code = failureCode(result, payload)
    // Only repeat read-only lookups. A failed upload may already be live.
    if (!linking || attempt >= 3 || !['TRANSIENT_REQUEST_FAILURE', 'TIMEOUT', 'PROJECT_LOOKUP_FAILED'].includes(code)) {
      throw new Error(`EdgeOne ${args[0]} failed (${code})`)
    }
    console.warn(`EdgeOne link retry after ${code} (attempt ${attempt}/3)`)
    await delay(attempt * 1000)
  }
}

export async function deploy(binary, site, env, run = runCLI) {
  const { PROJECT: name, PROJECT_ID: id, TARGET: target, EDGEONE_API_TOKEN: token } = env
  if (!token || !/^[a-z0-9][a-z0-9-]{0,53}$/.test(name || '') ||
      !/^(?:makers|pages)-[a-z0-9]+$/.test(id || '') || !['production', 'preview'].includes(target)) {
    throw new Error('Invalid EdgeOne project name, ID, environment or token')
  }
  const root = resolve(site)
  const config = JSON.parse(await readFile(join(root, 'edgeone.json'), 'utf8'))
  if (!config.headers?.length || !(await readFile(join(root, 'index.html'))).length) {
    throw new Error('Missing documentation or EdgeOne response headers')
  }
  const temp = await mkdtemp(join(tmpdir(), 'edgeone-docs-'))
  try {
    const linked = await run(binary, ['link', '--name', name, '--mode', 'link_existing', '--skip-env-sync'], temp, token)
    if (linked.projectId !== id || linked.name !== name) throw new Error('EdgeOne project does not match the intended target')
    const uploaded = await run(binary, ['deploy', root, '--name', name, '--env', target, '--skip-ai-gateway-sync'], temp, token)
    if (uploaded.projectId !== id || !/^[a-zA-Z0-9-]{4,64}$/.test(uploaded.deploymentId || '')) {
      throw new Error('EdgeOne did not confirm the expected deployment')
    }
    return { project: name, environment: target, deploymentId: uploaded.deploymentId }
  } finally {
    await rm(temp, { recursive: true, force: true })
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  const [, , binary, site] = process.argv
  if (!binary || !site) throw new Error('Usage: node tools/deploy-edgeone.mjs <cli> <site>')
  console.log(JSON.stringify(await deploy(resolve(binary), site, process.env)))
}
