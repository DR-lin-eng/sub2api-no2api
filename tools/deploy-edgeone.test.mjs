import { strict as assert } from 'node:assert'
import { access, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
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

async function fakeCLI(site, script) {
  const cli = join(site, 'test-cli')
  await writeFile(cli, `#!/bin/sh
set -eu
echo "$2" >> "$0.calls"
${script}
`, { mode: 0o700 })
  return cli
}

test('passes the token and China region to both CLI commands without triggering --token discovery', async t => {
  const site = await fixture(t)
  const cli = await fakeCLI(site, `
    test "$EDGEONE_PAGES_API_REGION" = china
    test "$EDGEONE_PAGES_API_TOKEN" = "${env.EDGEONE_API_TOKEN}"
    for arg do
      case "$arg" in --token*|-t|*"$EDGEONE_PAGES_API_TOKEN"*) exit 1 ;; esac
    done
    if [ "$2" = link ]; then
      echo '{"status":"success","name":"release-docs","projectId":"makers-abc123"}'
    else
      echo '{"status":"success","projectId":"makers-abc123","deploymentId":"dp012345","url":"private-url"}'
    fi
  `)
  assert.deepEqual(await deploy(cli, site, env), {
    project: env.PROJECT, environment: 'production', deploymentId: 'dp012345',
  })
  assert.equal(await readFile(cli + '.calls', 'utf8'), 'link\ndeploy\n')
})

test('reports only known failures and stops before upload on auth, missing project or invalid output', async t => {
  for (const [output, reason] of [
    ['echo "Your token is not valid." >&2', 'TOKEN_CHECK_FAILED'],
    ['echo "Request failed with status code 403" >&2', 'ACCESS_DENIED'],
    [`echo '{"status":"error","errorCode":"PROJECT_NOT_FOUND","message":"private-url"}'`, 'PROJECT_NOT_FOUND'],
    [`echo '{"status":"error","errorCode":"PRIVATE_CODE","message":"private-url"}'`, 'CLI_ERROR'],
    ['echo "private-url"', 'INVALID_CLI_RESPONSE'],
    [`echo '{"status":"success","name":"release-docs","projectId":"makers-abc123"}'`, 'INVALID_CLI_RESPONSE'],
  ]) {
    const site = await fixture(t)
    const cli = await fakeCLI(site, `echo "$EDGEONE_PAGES_API_TOKEN private-url" >&2\n${output}\nexit 1`)
    await assert.rejects(deploy(cli, site, env), { message: `EdgeOne link failed (${reason})` })
    assert.equal(await readFile(cli + '.calls', 'utf8'), 'link\n')
  }
})

test('retries a transient lookup but never replays an ambiguous upload', async t => {
  const site = await fixture(t)
  const cli = await fakeCLI(site, `
    if [ "$2" = link ] && [ -e attempted ]; then
      echo '{"status":"success","name":"release-docs","projectId":"makers-abc123"}'
      exit 0
    fi
    touch attempted
    echo "Request failed with status code 503" >&2
    exit 1
  `)
  await assert.rejects(deploy(cli, site, env), { message: 'EdgeOne deploy failed (TRANSIENT_REQUEST_FAILURE)' })
  assert.equal(await readFile(cli + '.calls', 'utf8'), 'link\nlink\ndeploy\n')
})
