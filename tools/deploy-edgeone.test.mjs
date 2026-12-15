import { strict as assert } from 'node:assert'
import { access, mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { deploy } from './deploy-edgeone.mjs'

const env = {
  PROJECT: 'release-docs', PROJECT_ID: 'makers-abc123', TARGET: 'production',
  EDGEONE_API_TOKEN: 'unit-test-placeholder',
}
const linked = { name: env.PROJECT, projectId: env.PROJECT_ID }

async function fixture(t) {
  const root = await mkdtemp(join(tmpdir(), 'edgeone-test-'))
  t.after(() => rm(root, { recursive: true, force: true }))
  await writeFile(join(root, 'index.html'), '<h1>Docs</h1>')
  await writeFile(join(root, 'edgeone.json'), '{"headers":[{}]}')
  return root
}

test('links only an existing matching project and uploads the complete site without exposing URLs', async t => {
  const site = await fixture(t)
  const calls = []
  const result = await deploy('cli', site, env, (binary, args, cwd, token) => {
    assert.equal(binary, 'cli')
    assert.equal(token, env.EDGEONE_API_TOKEN)
    assert.notEqual(cwd, site)
    calls.push({ args, cwd })
    if (args[0] === 'link') return linked
    return { ...linked, deploymentId: 'dp012345', url: 'https://example.invalid/?private=1' }
  })
  assert.deepEqual(calls.map(c => c.args), [
    ['link', '--name', env.PROJECT, '--mode', 'link_existing', '--skip-env-sync'],
    ['deploy', site, '--name', env.PROJECT, '--env', 'production', '--skip-ai-gateway-sync'],
  ])
  assert.equal(calls[0].cwd, calls[1].cwd)
  await assert.rejects(access(calls[0].cwd), /ENOENT/)
  assert.deepEqual(result, { project: env.PROJECT, environment: 'production', deploymentId: 'dp012345' })
})

test('missing or mismatched targets stop before upload', async t => {
  const site = await fixture(t)
  for (const field of Object.keys(env)) {
    await assert.rejects(deploy('cli', site, { ...env, [field]: '' }, assert.fail), /Invalid EdgeOne/)
  }
  for (const project of [{ ...linked, projectId: 'makers-wrong' }, { ...linked, name: 'other' }]) {
    await assert.rejects(deploy('cli', site, env, (_, args) => {
      assert.equal(args[0], 'link')
      return project
    }), /does not match/)
  }
  await assert.rejects(deploy('cli', site, env, () => linked), /did not confirm/)
})

test('an unsuccessful CLI cannot expose its diagnostic output or the token', async t => {
  const site = await fixture(t)
  const cli = join(site, 'test-cli')
  await writeFile(cli, '#!/bin/sh\necho "$@" >&2\necho "private-url"\nexit 1\n', { mode: 0o700 })
  await assert.rejects(deploy(cli, site, env), err => {
    assert.match(err.message, /EdgeOne link failed/)
    assert.ok(!err.message.includes(env.EDGEONE_API_TOKEN) && !err.message.includes('private-url'))
    return true
  })
})
