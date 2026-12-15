// The official CLI can create a project when the name does not exist. Link
// outside the upload directory first and require the selected project ID.
import { spawnSync } from 'node:child_process'
import { mkdtemp, readFile, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'

// Keep signed preview URLs, CLI diagnostics and command arguments out of CI logs.
function runCLI(binary, args, cwd, token) {
  const result = spawnSync(binary, ['makers', ...args, '--json', '--token', token], {
    cwd,
    env: { PATH: process.env.PATH, HOME: cwd, CI: '1', NO_COLOR: '1', EDGEONE_PAGES_API_REGION: 'china' },
    encoding: 'utf8',
    timeout: 600_000,
    maxBuffer: 4 * 1024 * 1024,
  })
  if (result.status === 0) {
    const last = result.stdout.trim().split(/\r?\n/).at(-1)
    try {
      const payload = JSON.parse(last)
      if (payload?.status === 'success') return payload
    } catch {
      // Never echo malformed CLI output.
    }
  }
  throw new Error(`EdgeOne ${args[0]} failed. Check the project, token expiry and deployment status.`)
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
    const linked = run(binary, ['link', '--name', name, '--mode', 'link_existing', '--skip-env-sync'], temp, token)
    if (linked.projectId !== id || linked.name !== name) throw new Error('EdgeOne project does not match the intended target')
    const uploaded = run(binary, ['deploy', root, '--name', name, '--env', target, '--skip-ai-gateway-sync'], temp, token)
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
