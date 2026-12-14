// Append a verified, bounded set of application builds to a finished VitePress site.
// This module never builds Vue, reads deployment secrets, or uploads files.
import { createHash } from 'node:crypto'
import { cp, lstat, mkdir, readFile, readdir, writeFile } from 'node:fs/promises'
import { join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'

const hash = (body, algorithm, encoding) => createHash(algorithm).update(body).digest(encoding)
const assetPath = /^assets\/[\w.-]+-[\w-]{8}\.(?:js|css|woff2?|png|jpe?g|gif|webp|avif|svg|ico|wasm)$/
const idPattern = /^[a-f0-9]{64}$/
const manifestName = 'frontend-assets.json'
const keep = 10
const tracks = ['main', 'release']

async function ensureFile(path) {
  if (!(await lstat(path)).isFile()) throw new Error(`Not a regular file: ${path}`)
}
async function ensureDirectory(path) {
  if (!(await lstat(path)).isDirectory()) throw new Error(`Not a directory: ${path}`)
}

async function inspectTree(root, summary = { count: 0, bytes: 0 }) {
  await ensureDirectory(root)
  for (const entry of await readdir(root, { withFileTypes: true })) {
    const path = join(root, entry.name)
    if (entry.isDirectory()) {
      await inspectTree(path, summary)
      continue
    }
    if (!entry.isFile()) throw new Error(`Unsupported Pages entry: ${path}`)
    const { size } = await lstat(path)
    if (size > 25_000_000) throw new Error(`Oversized file: ${path}`)
    summary.count++
    summary.bytes += size
  }
  return summary
}

async function addBuild(source, archive, expectedId) {
  await ensureDirectory(source)
  await ensureDirectory(join(source, 'assets'))
  const path = join(source, manifestName)
  await ensureFile(path)
  const bytes = await readFile(path)
  const id = hash(bytes, 'sha256', 'hex')
  if (expectedId && id !== expectedId) throw new Error('Incorrect archived build ID')
  const manifest = JSON.parse(bytes.toString('utf8'))
  const files = Object.keys(manifest)
  if (!files.some(name => /^assets\/s2a-app-[\w-]{8}\.js$/.test(name)) ||
      !files.some(name => name.endsWith('.css'))) throw new Error('Missing application entry or stylesheet')
  const output = join(archive, id)
  await mkdir(join(output, 'assets'), { recursive: true })
  for (const name of files) {
    if (!assetPath.test(name)) throw new Error(`Unsupported asset: ${name}`)
    const file = join(source, name)
    await ensureFile(file)
    const body = await readFile(file)
    if (manifest[name] !== 'sha384-' + hash(body, 'sha384', 'base64')) throw new Error(`Digest mismatch: ${name}`)
    await writeFile(join(output, name), body, { flag: 'wx' })
  }
  await writeFile(join(output, manifestName), bytes)
  return id
}

// input history is always private to CI, never served as a public index.
// Every run gets a fresh output directory. An incomplete merge cannot replace a live site.
export async function assemble(docs, frontend, out, history, track = 'manual') {
  if (track !== 'manual' && !tracks.includes(track)) throw new Error('Invalid Pages track')
  await ensureFile(join(docs, 'index.html'))
  const entries = await readdir(docs)
  if (entries.some(name => name.toLowerCase() === 's2a')) throw new Error('Reserved Pages path: /s2a/')
  const original = await inspectTree(docs)
  await mkdir(out)
  const archive = join(out, 'history')
  const site = join(out, 'site')
  const id = await addBuild(frontend, archive)
  const versions = [id]
  const protectedIds = {}
  if (history) {
    await ensureDirectory(history)
    await ensureFile(join(history, 'builds.json'))
    const old = JSON.parse(await readFile(join(history, 'builds.json'), 'utf8'))
    if (!Array.isArray(old) || !old.length || old.some(key => typeof key !== 'string' || !idPattern.test(key))) {
      throw new Error('Invalid build history')
    }
    if (old.length > keep || new Set(old).size !== old.length) throw new Error('Invalid build history length')
    const trackFile = join(history, 'tracks.json')
    if ((await readdir(history)).includes('tracks.json')) {
      await ensureFile(trackFile)
      const saved = JSON.parse(await readFile(trackFile, 'utf8'))
      for (const [name, key] of Object.entries(saved)) {
        if (!tracks.includes(name) || !old.includes(key)) throw new Error('Invalid protected version')
        protectedIds[name] = key
      }
    }
    if (tracks.includes(track)) protectedIds[track] = id
    // Keep the last release even when main has changed more than ten times.
    const keepIds = new Set([id, ...Object.values(protectedIds)])
    for (const key of old) {
      if (keepIds.size < keep) keepIds.add(key)
    }
    for (const key of old) {
      if (key !== id && keepIds.has(key)) versions.push(await addBuild(join(history, key), archive, key))
    }
  } else if (tracks.includes(track)) {
    protectedIds[track] = id
  }
  await writeFile(join(archive, 'builds.json'), JSON.stringify(versions))
  await writeFile(join(archive, 'tracks.json'), JSON.stringify(protectedIds))
  await cp(docs, site, { recursive: true })
  for (const key of versions) {
    const prefix = join(site, 's2a', key)
    await cp(join(archive, key, 'assets'), join(prefix, 'assets'), { recursive: true })
    await writeFile(join(prefix, 'ready.txt'), key + '\n')
  }
  const total = await inspectTree(site)
  if (total.count > 19_900 || total.bytes > 950_000_000) throw new Error('Pages snapshot exceeds the deployment budget')
  return { id, versions, original, total }
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  const [docs, frontend, out, history] = process.argv.slice(2)
  if (!out) throw new Error('Usage: node tools/assemble-pages.mjs <vitepress-dist> <app-dist> <new-output> [history]')
  console.log(JSON.stringify(await assemble(docs, frontend, out, history, process.env.FRONTEND_TRACK)))
}
