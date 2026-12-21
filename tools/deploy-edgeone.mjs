// The CLI's deploy command can probe the international endpoint even after
// linking in China. The official SDK accepts an explicit region for all calls.
import { execFileSync } from 'node:child_process'
import { readFile } from 'node:fs/promises'
import { join, resolve } from 'node:path'
import timers from 'node:timers/promises'
import { pathToFileURL } from 'node:url'

const region = 'china'
const deploymentIdPattern = /^[a-zA-Z0-9-]{4,64}$/
const readBackoffMs = [5000, 10_000, 20_000, 40_000]

// Do not print raw SDK errors, project records, COS credentials or signed URLs.
function failureCode(error) {
  if (error?.name === 'UploadError') return 'COS_UPLOAD_FAILED'
  if (error?.httpStatus === 403) return 'ACCESS_DENIED'
  if (error?.name === 'AuthError' || error?.httpStatus === 401) return 'AUTHENTICATION_FAILED'
  if (error?.name === 'NotFoundError') return 'NOT_FOUND'
  if (error?.name === 'RateLimitError') return 'RATE_LIMITED'
  if (error?.name === 'TimeoutError') return 'TIMEOUT'
  if (error?.name === 'ConflictError') return 'CONFLICT'
  if (error?.name === 'ValidationError') return 'VALIDATION_FAILED'
  if (error?.cause?.type === 'network-error') return 'NETWORK_ERROR'
  return 'REQUEST_FAILED'
}

function requestError(stage, error, deploymentId) {
  const { httpStatus, requestId } = error ?? {}
  const details = [failureCode(error)]
  if (Number.isInteger(httpStatus) && httpStatus >= 400 && httpStatus < 600) details.push(`HTTP ${httpStatus}`)
  if (/^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/i.test(requestId)) details.push(`request=${requestId}`)
  if (deploymentId) details.push(`deployment=${deploymentId}`)
  return new Error(`EdgeOne ${region} ${stage} failed (${details.join(', ')})`)
}

function transientReadError(error) {
  const status = error?.httpStatus
  if (['AuthError', 'NotFoundError', 'ConflictError', 'ValidationError', 'UploadError'].includes(error?.name)) return false
  if (status >= 400 && status < 500) return status === 408 || status === 429
  return (status >= 500 && status < 600) || error?.name === 'RateLimitError' ||
    error?.name === 'TimeoutError' || error?.cause?.type === 'network-error'
}

// Limit retries to these two lookups. Never re-enter deploy() on a timeout:
// COS or CreatePagesDeployment may already have accepted the request.
async function readWithBackoff(client, { projectId, deploymentId }, deadline) {
  const stage = deploymentId ? 'status' : 'project lookup'
  for (let attempt = 0; ; attempt++) {
    try {
      return deploymentId
        ? await client.deployments.get({ projectId, deploymentId })
        : await client.projects.get({ projectId })
    } catch (error) {
      if (deploymentId && error?.name === 'NotFoundError') return null
      const failure = requestError(stage, error, deploymentId)
      if (!transientReadError(error) || attempt >= readBackoffMs.length) throw failure
      const wait = readBackoffMs[attempt]
      if (Date.now() + wait >= deadline) throw failure
      console.warn(`${failure.message}. Retrying read ${attempt + 1}/${readBackoffMs.length} in ${wait / 1000}s`)
      await timers.setTimeout(wait)
      if (Date.now() >= deadline) throw failure
    }
  }
}

async function confirmDeployment(client, projectId, deploymentId, env, jobDeadline) {
  // get() avoids requesting a signed preview URL. A newly created deployment
  // may not be visible immediately. Only poll the ID returned by this upload.
  const deadline = Math.min(Date.now() + 600_000, jobDeadline)
  while (Date.now() < deadline) {
    const record = await readWithBackoff(client, { projectId, deploymentId }, deadline)
    if (record) {
      if (record.projectId !== projectId || record.deploymentId !== deploymentId || record.env !== env) {
        throw new Error('EdgeOne returned an unexpected deployment target')
      }
      if (record.status === 'Success') return
      if (!['Pending', 'Process'].includes(record.status)) {
        const status = ['Failed', 'Fail', 'Timeout', 'Cancelled', 'Invalid'].includes(record.status) ? record.status : 'Unknown'
        throw new Error(`EdgeOne ${region} deployment ${deploymentId} ended with status ${status}`)
      }
    }
    await timers.setTimeout(Math.max(0, Math.min(5000, deadline - Date.now())))
  }
  throw new Error(`EdgeOne ${region} deployment ${deploymentId} status timed out`)
}

export async function deploy(site, env) {
  const { PROJECT: name, PROJECT_ID: id, TARGET: target, EDGEONE_API_TOKEN: token } = env
  if (!token?.trim() || !/^[a-z0-9][a-z0-9-]{0,53}$/.test(name || '') ||
      !/^(?:makers|pages)-[a-z0-9]+$/.test(id || '') || !['production', 'preview'].includes(target)) {
    throw new Error('Invalid EdgeOne project name, ID, environment or token')
  }
  const root = resolve(site)
  const config = JSON.parse(await readFile(join(root, 'edgeone.json'), 'utf8'))
  if (!config.headers?.length || !(await readFile(join(root, 'index.html'))).length) {
    throw new Error('Missing documentation or EdgeOne response headers')
  }

  const { Makers } = await import('@edgeone/makers-sdk')
  // Leave headroom for checkout and artifact download in the 20-minute job.
  // The explicit reads use one retry budget, without nested SDK retries.
  const jobDeadline = Date.now() + 18 * 60_000
  const reader = new Makers({ token, region, retries: 0, timeout: 30 })
  const environment = target === 'production' ? 'Production' : 'Preview'
  const project = await readWithBackoff(reader, { projectId: id }, jobDeadline)
  if (project.projectId !== id || project.name !== name || project.provider !== 'Upload') {
    throw new Error('EdgeOne project does not match the intended direct-upload target')
  }

  // The SDK also checks the provider inside deploy(). Its retry option only
  // applies to that query, not to upload authorization or creation.
  const client = new Makers({ token, region, retries: 4, timeout: 60 })
  let stage = 'upload'
  let created
  try {
    created = await client.deployments.deploy({
      projectId: id, env: environment, artifact: { directory: root }, wait: false,
      onUploadProgress: () => { stage = 'create deployment' },
    })
  } catch (error) {
    throw requestError(stage, error)
  }
  const { deploymentId } = created
  if (created.projectId !== id || created.env !== environment || !deploymentIdPattern.test(deploymentId || '')) {
    throw new Error('EdgeOne did not confirm the expected deployment')
  }
  await confirmDeployment(reader, id, deploymentId, environment, jobDeadline)
  return { region, project: name, environment: target, deploymentId }
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  const args = process.argv.slice(2)
  // A rerun keeps the original job YAML, which checked out only this file
  // from main. Restore the lock from the same checkout and never run the CLI.
  if (args.length === 2 && process.env.GITHUB_ACTIONS === 'true' &&
      args[0] === `${process.env.RUNNER_TEMP}/edgeone/node_modules/.bin/edgeone`) {
    const env = { PATH: process.env.PATH, HOME: process.env.HOME, CI: '1', GIT_TERMINAL_PROMPT: '0' }
    execFileSync('git', ['sparse-checkout', 'add', '/tools/package.json', '/tools/package-lock.json'], { env })
    execFileSync('npm', ['ci', '--prefix', 'tools', '--ignore-scripts', '--no-audit', '--no-fund'], { env })
    args.shift()
  }
  if (args.length !== 1) throw new Error('Usage: node tools/deploy-edgeone.mjs <site>')
  console.log(JSON.stringify(await deploy(args[0], process.env)))
}
