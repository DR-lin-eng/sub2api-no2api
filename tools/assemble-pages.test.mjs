import { test } from 'node:test'
import { strict as assert } from 'node:assert'
import { createHash } from 'node:crypto'
import { mkdir, mkdtemp, readdir, readFile, rm, symlink, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { tmpdir } from 'node:os'
import { assemble } from './assemble-pages.mjs'

async function fixture(t) {
  const temp = await mkdtemp(join(tmpdir(), 'frontend-pages-'))
  t.after(() => rm(temp, { recursive: true, force: true }))
  const docs = join(temp, 'docs')
  const app = join(temp, 'app')
  const output = name => join(temp, name)
  for (const root of [app, docs]) await mkdir(join(root, 'assets'), { recursive: true })
  await writeFile(join(docs, 'index.html'), '<h1>API documentation</h1>')
  await writeFile(join(docs, '404.html'), '<h1>Missing</h1>')
  await writeFile(join(docs, 'assets/search.js'), 'search')
  await writeFile(join(app, 'index.html'), '<h1>Private app template</h1>')
  await writeFile(join(app, 'assets/private-debug.js.map'), 'not for distribution')
  const bundle = async version => {
    const manifest = {}
    for (const [file, body] of [['assets/s2a-app-q3pD_eQ9.js', 'app-' + version], ['assets/site-NV0k22Ax.css', 'style']]) {
      await writeFile(join(app, file), body)
      manifest[file] = 'sha384-' + createHash('sha384').update(body).digest('base64')
    }
    const serialized = JSON.stringify(manifest)
    await writeFile(join(app, 'frontend-assets.json'), serialized)
    return createHash('sha256').update(serialized).digest('hex')
  }
  return { docs, app, output, bundle }
}

test('both sites use the VitePress root, only verified files under /s2a and one marker per version', async t => {
  const { docs, app, output, bundle } = await fixture(t)
  const id = await bundle(1)
  const result = await assemble(docs, app, output('first'), undefined, 'main')
  assert.equal(result.id, id)
  assert.equal(result.original.count, 3)
  assert.equal(result.total.count, 6)
  const site = output('first/site')
  for (const name of ['index.html', '404.html', 'assets/search.js']) {
    assert.deepEqual(await readFile(join(site, name)), await readFile(join(docs, name)))
  }
  assert.deepEqual((await readdir(join(site, 's2a', id))).sort(), ['assets', 'ready.txt'])
  assert.equal(await readFile(join(site, 's2a', id, 'ready.txt'), 'utf8'), id + '\n')
  assert.deepEqual((await readdir(join(site, 's2a', id, 'assets'))).sort(), ['s2a-app-q3pD_eQ9.js', 'site-NV0k22Ax.css'])
  assert.equal(await readFile(join(site, 's2a', id, 'assets/s2a-app-q3pD_eQ9.js'), 'utf8'), 'app-1')
  await writeFile(join(docs, 'index.html'), 'New documentation')
  const next = await assemble(docs, app, output('next'), output('first/history'))
  assert.deepEqual(next.versions, [id])
  assert.equal(await readFile(output('next/site/index.html'), 'utf8'), 'New documentation')
})

test('rollover retains the latest release and main while limiting distinct builds', async t => {
  const { docs, app, output, bundle } = await fixture(t)
  const ids = []
  let history, latest
  for (let i = 0; i < 13; i++) {
    ids.push(await bundle(i))
    latest = await assemble(docs, app, output('out' + i), history, i === 0 ? 'release' : 'main')
    history = output('out' + i + '/history')
  }
  assert.equal(latest.versions.length, 10)
  assert.equal(latest.versions[0], ids[12])
  assert.ok(latest.versions.includes(ids[0]))
  assert.ok(!latest.versions.includes(ids[1]))
  assert.equal(await readFile(join(history, ids[0], 'assets/s2a-app-q3pD_eQ9.js'), 'utf8'), 'app-0')
  assert.deepEqual(JSON.parse(await readFile(join(history, 'tracks.json'))), { main: ids[12], release: ids[0] })
  await writeFile(join(history, ids[0], 'assets/s2a-app-q3pD_eQ9.js'), 'bad')
  await assert.rejects(assemble(docs, app, output('corrupt'), history), /Digest mismatch/)
})

test('rejects missing assets, changed bytes, path escapes and document collisions', async t => {
  const { docs, app, output, bundle } = await fixture(t)
  await bundle(1)
  const script = join(app, 'assets/s2a-app-q3pD_eQ9.js')
  await writeFile(script, 'replaced')
  await assert.rejects(assemble(docs, app, output('bad')), /Digest mismatch/)
  await rm(script)
  await assert.rejects(assemble(docs, app, output('missing')), /ENOENT/)
  await symlink(join(docs, 'index.html'), script)
  await assert.rejects(assemble(docs, app, output('link')), /Not a regular file/)
  await rm(script)
  await bundle(2)
  const name = join(app, 'frontend-assets.json')
  const manifest = JSON.parse(await readFile(name))
  manifest['../private.env'] = 'private'
  await writeFile(name, JSON.stringify(manifest))
  await assert.rejects(assemble(docs, app, output('escape')), /Unsupported asset/)
  await mkdir(join(docs, 's2a'))
  await assert.rejects(assemble(docs, app, output('conflict')), /Reserved Pages path/)
})
