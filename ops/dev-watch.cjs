// Started by sh ops/dev --cloud from the repository root.
const fs = require('node:fs')
const http = require('node:http')
const { spawn } = require('node:child_process')
const { once } = require('node:events')
const { createInterface } = require('node:readline')

const binary = '.preview/development/watch-server'
let build, app, backend, timer
let pending = false

async function rebuild() {
  if (build) {
    pending = true
    return
  }
  do {
    pending = false
    // Keep the last successful server running during compilation and on errors.
    build = spawn('go', ['build', '-o', binary + '.next', './cmd/server'], { stdio: 'inherit' })
    const [code] = await once(build, 'exit')
    if (code !== 0) continue
    fs.renameSync(binary + '.next', binary)
    if (app) {
      const exited = once(app, 'exit')
      app.kill()
      await exited
    }
    startBackend()
  } while (pending)
  build = undefined
}

function startBackend() {
  // Use the existing sandbox profile loader. The OS assigns a free loopback port.
  const child = spawn('sh', ['ops/run-preview', 'development', '--serve-watch'],
    { stdio: ['ignore', 'inherit', 'pipe'] })
  app = child
  child.once('exit', () => {
    app = backend = undefined
  })
  createInterface({ input: child.stderr }).on('line', line => {
    console.error(line)
    const match = line.match(/Listening on http:\/\/127\.0\.0\.1:(\d+)$/)
    if (match && child === app && !backend) {
      backend = { port: Number(match[1]), version: String(Date.now()) }
      console.log('Narita preview ready on port 3000')
    }
  })
}

const reload = `
const initial = document.currentScript.dataset.version
setInterval(async () => {
  try {
    const response = await fetch('/__dev/version', { cache: 'no-store' })
    const version = await response.text()
    if (response.ok && /^\\d+$/.test(version) && version !== initial) location.reload()
  } catch {}
}, 1000)
`

function proxy(req, res, target = backend) {
  res.setHeader('Cache-Control', 'no-store')
  if (req.url === '/__dev/version') return res.end(target?.version || '')
  if (req.url === '/__dev/reload.js') {
    res.setHeader('Content-Type', 'application/javascript')
    return res.end(reload)
  }
  function unavailable() {
    if (res.headersSent) return res.destroy()
    res.writeHead(503, { Refresh: '2' })
    res.end('Waiting for Narita. Check the development server log if this persists.')
  }
  if (!target) return unavailable()
  const { port, version } = target
  const upstream = http.request({
    host: '127.0.0.1', port, method: req.method, path: req.url,
    headers: { ...req.headers, 'accept-encoding': 'identity', connection: 'close' }
  }, response => {
    const headers = { ...response.headers, 'cache-control': 'no-store' }
    delete headers['transfer-encoding']
    response.on('error', () => res.destroy())
    if (req.method !== 'GET' || !headers['content-type']?.startsWith('text/html') ||
        headers['content-encoding']) {
      res.writeHead(response.statusCode, headers)
      return response.pipe(res)
    }
    // Serve the client from this origin so script-src 'self' remains intact.
    delete headers['content-length']
    delete headers.etag
    let html = ''
    response.setEncoding('utf8')
    response.on('data', chunk => { html += chunk })
    response.on('end', () => {
      res.writeHead(response.statusCode, headers)
      res.end(html.replace(/<\/body>/i,
        `<script src="/__dev/reload.js" data-version="${version}"></script></body>`))
    })
  })
  upstream.on('error', unavailable)
  res.on('close', () => upstream.destroy())
  req.pipe(upstream)
}

function start() {
  for (const path of ['cmd', 'internal', 'web', 'db', 'go.mod', 'go.sum']) {
    fs.watch(path, { recursive: fs.statSync(path).isDirectory() }, (_, file) => {
      if (file?.endsWith('_test.go')) return
      clearTimeout(timer)
      timer = setTimeout(rebuild, 300)
    })
  }
  rebuild()
}

module.exports = { proxy }

if (require.main === module) {
  process.on('exit', () => {
    build?.kill()
    app?.kill()
  })
  for (const signal of ['SIGINT', 'SIGTERM']) process.on(signal, () => {
    process.exit()
  })
  http.createServer(proxy).listen(3000, '0.0.0.0', start)
}
