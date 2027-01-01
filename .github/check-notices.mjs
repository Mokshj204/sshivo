// Checks that THIRD_PARTY_NOTICES.md lists exactly what ships: the Go modules linked on each
// system and the JavaScript packages in the bundle, with their current versions.
// Run from the project root: node .github/check-notices.mjs
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'

const shipped = new Set()
for (const [GOOS, tags] of [
  ['windows', 'desktop,production'],
  ['linux', 'desktop,production,webkit2_41'],
  ['darwin', 'desktop,production'],
]) {
  const format = '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}{{end}}{{end}}'
  const out = execFileSync('go', ['list', '-e', '-deps', '-tags', tags, '-f', format, '.'], {
    encoding: 'utf8',
    env: { ...process.env, GOOS, GOARCH: 'amd64', CGO_ENABLED: '1' },
  })
  for (const line of out.split(/\r?\n/)) if (line) shipped.add(line)
}

const lock = JSON.parse(readFileSync('frontend/package-lock.json', 'utf8')).packages
// Svelte and its helper are build tools by name, but parts of them end up in the bundle.
for (const name of [...Object.keys(lock[''].dependencies), 'svelte', 'esm-env']) {
  shipped.add(name + ' ' + lock['node_modules/' + name].version)
}

// Table rows look like "| name version (Windows only) | MIT |".
const notices = readFileSync('THIRD_PARTY_NOTICES.md', 'utf8')
const tables = notices.slice(notices.indexOf('## Go runtime and modules'), notices.indexOf('# Full licence texts'))
const listed = new Set()
for (const [, name, version] of tables.matchAll(/^\| (\S+) (v?\d\S*)(?: \([^)]*\))? \|/gm)) listed.add(name + ' ' + version)

const missing = [...shipped].filter((x) => !listed.has(x))
const stale = [...listed].filter((x) => !shipped.has(x))
for (const x of missing) console.error('missing from THIRD_PARTY_NOTICES.md: ' + x)
for (const x of stale) console.error('listed but not shipped: ' + x)
if (missing.length || stale.length) {
  console.error('Update the table and the licence text for these, then run this again.')
  process.exit(1)
}
console.log(shipped.size + ' components listed correctly')
