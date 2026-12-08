import { test } from 'node:test';
import assert from 'node:assert/strict';
async function load(value, suffix) {
  if (value === undefined) delete process.env.CAFE_BACKEND_URL;
  else process.env.CAFE_BACKEND_URL = value;
  return import(`./vercel.mjs?test=${suffix}`);
}
test('Vercel is a proxy, not a container deployment', async () => {
  const {config} = await load('https://origin.example.com/', 'valid');
  assert.equal(config.framework, null);
  assert.equal(config.outputDirectory, 'vercel-static');
  assert.equal(config.buildCommand, 'node scripts/check-origin.mjs');
  assert.deepEqual(config.rewrites, [
    {source:'/', destination:'https://origin.example.com/'},
    {source:'/:path*', destination:'https://origin.example.com/:path*'},
  ]);
  for (const [i, value] of [undefined, 'http://example.com', 'https://example.vercel.app', 'https://origin.example.com/api', 'https://localhost', 'https://user:pass@example.com'].entries()) {
    await assert.rejects(load(value, `bad-${i}`), /CAFE_BACKEND_URL/);
  }
});
