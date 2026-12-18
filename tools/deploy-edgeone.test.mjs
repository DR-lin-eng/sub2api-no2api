import { strict as assert } from 'node:assert'
import { mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { deploy } from './deploy-edgeone.mjs'

// Exercise the locked SDK and its request/retry logic. Replace only the two
// network transports, including COS so no credentials or real service are needed.
const { setCosUploadForTesting } = await import(new URL('./runtime.js', import.meta.resolve('@edgeone/makers-sdk')))
const env = {
  PROJECT: 'release-docs', PROJECT_ID: 'makers-abc123', TARGET: 'production',
  EDGEONE_API_TOKEN: 'unit-test-placeholder',
}
const project = { Name: env.PROJECT, ProjectId: env.PROJECT_ID, Provider: 'Upload', Area: 'mainland' }
const deployment = {
  DeploymentId: 'dp012345', ProjectId: env.PROJECT_ID, Env: 'Production', Status: 'Success',
  PreviewUrl: 'https://example.invalid/?eo_token=private-url',
}
const success = response => Response.json({ Code: 0, Data: { Response: response } })
const failure = status => Response.json({ Code: 1, Message: 'private-url ' + env.EDGEONE_API_TOKEN }, { status })

async function fixture(t, overrides = {}) {
  const site = await mkdtemp(join(tmpdir(), 'edgeone-test-'))
  t.after(() => rm(site, { recursive: true, force: true }))
  await writeFile(join(site, 'index.html'), '<h1>Docs</h1>')
  await writeFile(join(site, 'edgeone.json'), '{"headers":[{}]}')
  const calls = []
  const handlers = {
    DescribePagesProjects: () => success({ Projects: [project] }),
    DescribePagesCosTempToken: () => success({
      Bucket: 'test-123', Region: 'ap-guangzhou', TargetPath: 'site',
      Credentials: { TmpSecretId: 'fake', TmpSecretKey: 'fake', Token: 'private-token' },
    }),
    CreatePagesDeployment: () => success({ DeploymentId: deployment.DeploymentId }),
    DescribePagesDeployments: () => success({ Deployments: [deployment] }),
    ...overrides,
  }
  const fetchMock = t.mock.method(globalThis, 'fetch', async (url, options) => {
    const body = JSON.parse(options.body)
    calls.push(body)
    assert.equal(String(url), 'https://pages-api.cloud.tencent.com/v1')
    assert.equal(options.redirect, 'error')
    assert.equal(options.headers.Authorization, 'Bearer ' + env.EDGEONE_API_TOKEN)
    return handlers[body.Action](body)
  })
  setCosUploadForTesting(request => {
    calls.push({ Action: 'COS' })
    assert.equal(request.region, 'ap-guangzhou')
    assert.equal(request.key, 'site/artifact.zip')
    assert.ok(request.archive.length > 0)
    return overrides.COS?.() ?? { outcome: 'response', httpStatus: 200, body: {}, headers: {} }
  })
  t.after(() => setCosUploadForTesting(undefined))
  t.after(() => {
    // The SDK wraps network errors. Also verify failed requests outside it.
    for (const call of fetchMock.mock.calls) assert.equal(String(call.arguments[0]), 'https://pages-api.cloud.tencent.com/v1')
  })
  return { site, calls, actions: () => calls.map(c => c.Action) }
}

test('uses China only and verifies the existing Upload project and exact deployment', async t => {
  const { site, calls, actions } = await fixture(t)
  assert.deepEqual(await deploy(site, { ...env, EDGEONE_PAGES_API_REGION: 'global' }), {
    region: 'china', project: env.PROJECT, environment: 'production', deploymentId: deployment.DeploymentId,
  })
  assert.deepEqual(actions(), [
    'DescribePagesProjects', 'DescribePagesProjects', 'DescribePagesCosTempToken',
    'COS', 'CreatePagesDeployment', 'DescribePagesDeployments',
  ])
  assert.deepEqual(calls[0].Filters, [{ Name: 'ProjectId', Values: [env.PROJECT_ID] }])
  assert.equal(calls[2].ProjectId, env.PROJECT_ID)
  assert.equal(calls[4].Env, 'Production')
  assert.equal(calls[4].ProjectId, env.PROJECT_ID)
  assert.equal(calls[4].TempBucketPath, 'site/artifact.zip')
  assert.equal(calls[4].DistType, 'Zip')
  assert.deepEqual(calls[5].DeploymentIds, [deployment.DeploymentId])
})

test('preview uploads stay in Preview and do not request a signed URL', async t => {
  const { site, calls } = await fixture(t, {
    DescribePagesDeployments: () => success({ Deployments: [{ ...deployment, Env: 'Preview' }] }),
  })
  const result = await deploy(site, { ...env, TARGET: 'preview' })
  assert.equal(result.environment, 'preview')
  assert.equal(calls.find(c => c.Action === 'CreatePagesDeployment').Env, 'Preview')
})

test('invalid inputs or incomplete sites fail before any requests', async t => {
  const { site, calls } = await fixture(t)
  for (const field of Object.keys(env)) {
    await assert.rejects(deploy(site, { ...env, [field]: '' }), /Invalid EdgeOne/)
  }
  await assert.rejects(deploy(site, { ...env, TARGET: 'staging' }), /Invalid EdgeOne/)
  await writeFile(join(site, 'index.html'), '')
  await assert.rejects(deploy(site, env), /Missing documentation/)
  assert.equal(calls.length, 0)
})

test('does not create projects or upload to missing, mismatched or Git targets', async t => {
  const results = [[], [{ ...project, ProjectId: 'makers-other' }], [{ ...project, Name: 'other' }], [{ ...project, Provider: 'Github' }]]
  const { site, actions } = await fixture(t, {
    DescribePagesProjects: () => success({ Projects: results.shift() }),
  })
  for (const error of [/NOT_FOUND/, /NOT_FOUND/, /does not match/, /does not match/]) {
    await assert.rejects(deploy(site, env), error)
  }
  assert.deepEqual(actions(), Array(4).fill('DescribePagesProjects'))
})

test('China authentication and service failures never trigger international discovery', async t => {
  let status = 403
  const { site, actions } = await fixture(t, { DescribePagesProjects: () => failure(status) })
  await assert.rejects(deploy(site, env), { message: 'EdgeOne china project lookup failed (ACCESS_DENIED, HTTP 403)' })
  assert.equal(actions().length, 1)
  status = 503
  await assert.rejects(deploy(site, env), { message: 'EdgeOne china project lookup failed (REQUEST_FAILED, HTTP 503)' })
  assert.deepEqual(actions(), Array(4).fill('DescribePagesProjects'))
})

test('a network outage exhausts only China lookups and does not disclose the error', async t => {
  const { site, actions } = await fixture(t, {
    DescribePagesProjects: () => { throw new Error('private-url ' + env.EDGEONE_API_TOKEN) },
  })
  await assert.rejects(deploy(site, env), { message: 'EdgeOne china project lookup failed (NETWORK_ERROR)' })
  assert.deepEqual(actions(), Array(3).fill('DescribePagesProjects'))
})

test('COS failure is redacted and never submits a deployment', async t => {
  const { site, actions } = await fixture(t, {
    COS: () => ({ outcome: 'network-error', message: 'private-token private-url' }),
  })
  await assert.rejects(deploy(site, env), { message: 'EdgeOne china upload failed (COS_UPLOAD_FAILED)' })
  assert.deepEqual(actions().slice(-2), ['DescribePagesCosTempToken', 'COS'])
})

test('a transient read recovers but an ambiguous creation is not replayed', async t => {
  let first = true
  const { site, actions } = await fixture(t, {
    DescribePagesProjects: () => {
      if (!first) return success({ Projects: [project] })
      first = false
      return failure(503)
    },
    CreatePagesDeployment: () => failure(503),
  })
  await assert.rejects(deploy(site, env), { message: 'EdgeOne china create deployment failed (REQUEST_FAILED, HTTP 503)' })
  assert.equal(actions().filter(action => action === 'DescribePagesProjects').length, 3)
  assert.deepEqual(actions().slice(3), ['DescribePagesCosTempToken', 'COS', 'CreatePagesDeployment'])
})

test('polling failure keeps the submitted ID without creating another deployment', async t => {
  let polls = 0
  const { site, actions } = await fixture(t, {
    DescribePagesDeployments: () => ++polls === 1
      ? success({ Deployments: [{ ...deployment, Status: 'Pending' }] })
      : failure(403),
  })
  await assert.rejects(deploy(site, env), { message: 'EdgeOne china status failed (ACCESS_DENIED, HTTP 403, deployment=dp012345)' })
  assert.deepEqual(actions().slice(3), ['COS', 'CreatePagesDeployment', 'DescribePagesDeployments', 'DescribePagesDeployments'])
})

test('rejects missing IDs, mismatched confirmations and unsuccessful terminal states', async t => {
  const variants = [{ ProjectId: 'makers-wrong' }, { DeploymentId: 'dp-other' }, { Env: 'Preview' },
    { Status: 'Failed' }, { Status: 'private-url' }]
  let missing = true
  const { site, actions } = await fixture(t, {
    CreatePagesDeployment: () => success({ DeploymentId: missing ? undefined : deployment.DeploymentId }),
    DescribePagesDeployments: () => success({ Deployments: [{ ...deployment, ...variants.shift() }] }),
  })
  await assert.rejects(deploy(site, env), /did not confirm/)
  assert.equal(actions().at(-1), 'CreatePagesDeployment')
  missing = false
  for (const error of [/unexpected/, /unexpected/, /unexpected/, /dp012345 ended with status Failed$/, /status Unknown$/]) {
    await assert.rejects(deploy(site, env), error)
  }
})
