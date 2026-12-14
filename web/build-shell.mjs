import { readFile, readdir, writeFile } from 'node:fs/promises'
import { createHash } from 'node:crypto'

// Only build artifacts are eligible for precaching. Never cache user/API responses.
const files = ['index.html', 'appearance.js', 'manifest.webmanifest', 'icon.svg',
  ...(await readdir('dist/assets')).sort().map(name => `assets/${name}`)]
const entries = await Promise.all(files.map(async file => {
  const digest = createHash('sha256').update(await readFile(`dist/${file}`)).digest('base64')
  return [file === 'index.html' ? './' : `./${file}`, `sha256-${digest}`]
}))
const worker = await readFile('shell-worker.js', 'utf8')
const version = createHash('sha256').update(JSON.stringify(entries)).update(worker).digest('hex').slice(0,16)
await writeFile('dist/sw.js', `const version = '${version}', files = ${JSON.stringify(entries)};\n${worker}`)
