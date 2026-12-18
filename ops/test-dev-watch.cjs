const assert = require('node:assert/strict')
const http = require('node:http')
const vm = require('node:vm')
const { Readable, Writable } = require('node:stream')
const { once } = require('node:events')
const { proxy } = require('./dev-watch.cjs')

async function request(url, type) {
  const req = Object.assign(Readable.from([]), { method: 'GET', url })
  let body = ''
  const res = new Writable({
    write(chunk, encoding, done) { body += chunk; done() }
  })
  res.setHeader = () => {}
  res.writeHead = (status, headers) => { res.headers = headers }
  const finished = once(res, 'finish')
  const upstream = new Writable({ write(chunk, encoding, done) { done() } })
  const original = http.request
  http.request = (options, respond) => {
    assert.equal(options.port, 4321)
    const response = Readable.from(['<body>test</body>'])
    response.headers = { 'content-type': type, 'content-security-policy': "script-src 'self'" }
    response.statusCode = 200
    respond(response)
    return upstream
  }
  try {
    proxy(req, res, { port: 4321, version: '42' })
    await finished
    return { body, res }
  } finally {
    http.request = original
  }
}

async function test() {
  const { body, res } = await request('/', 'text/html')
  assert.match(body, /src="\/__dev\/reload.js" data-version="42"/)
  assert.equal(res.headers['content-security-policy'], "script-src 'self'")
  assert.equal((await request('/data', 'application/json')).body, '<body>test</body>')
  let poll, version, count = 0
  vm.runInNewContext((await request('/__dev/reload.js')).body, {
    document: { currentScript: { dataset: { version: '42' } } },
    setInterval(fn) { poll = fn },
    fetch: async () => ({ ok: true, text: async () => version }),
    location: { reload() { count++ } }
  })
  for (version of ['42', '', 'invalid']) await poll()
  assert.equal(count, 0)
  version = '43'
  await poll()
  assert.equal(count, 1)
}
test().catch(error => { console.error(error); process.exitCode = 1 })
