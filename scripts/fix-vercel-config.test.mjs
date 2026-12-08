import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, mkdirSync, copyFileSync, writeFileSync, existsSync, rmSync, readFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { spawnSync } from 'node:child_process';
const source = new URL('./fix-vercel-config.mjs', import.meta.url);
test('detects and removes stale Vercel configs without touching data or canonical config', () => {
  const root = mkdtempSync(join(tmpdir(), 'cafe-vercel-test-'));
  try {
    mkdirSync(join(root, 'scripts')); mkdirSync(join(root, 'vercel-proxy')); mkdirSync(join(root, '.data'));
    const script = join(root, 'scripts/fix-vercel-config.mjs');
    copyFileSync(source, script);
    const conflicts = ['vercel.mjs','vercel.ts','vercel.js','vercel.cjs','vercel.mts','vercel-proxy/vercel.json','vercel-proxy/vercel.ts','vercel-proxy/vercel.mjs','Dockerfile.vercel','Containerfile.vercel'];
    for (const path of conflicts) writeFileSync(join(root,path),'stale');
    const keep = ['vercel.json', '.env', '.data/requests.json', 'docker-compose.yml'];
    for (const path of keep) writeFileSync(join(root,path),'preserve');
    const run = (...args) => spawnSync(process.execPath,[script,...args],{encoding:'utf8'});
    assert.equal(run().status, 1);
    assert.ok(conflicts.every(path => existsSync(join(root,path))));
    assert.equal(run('--clean').status, 0);
    assert.ok(conflicts.every(path => !existsSync(join(root,path))));
    for (const path of keep) assert.equal(readFileSync(join(root,path),'utf8'),'preserve');
    assert.equal(run().status, 0);
    assert.equal(run('--clean').status, 0);
    rmSync(join(root,keep[0]));
    assert.equal(run('--clean').status, 1);
  } finally { rmSync(root,{recursive:true,force:true}); }
});
