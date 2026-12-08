import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync,existsSync} from 'node:fs';
import {spawnSync} from 'node:child_process';
import {forward,backendOrigin} from './lib/cafe-proxy.mjs';
import cafe from './api/cafe.mjs';
import readiness from './api/readiness.mjs';
const front='https://indiancafeuk.vercel.app', origin='https://origin.example.com';
const request=(action,init)=>new Request(`${front}/api/cafe?action=${action}`,init);
const opts={originValue:origin};
test('static config, public output and build do not need an origin',()=>{
  const c=JSON.parse(readFileSync('vercel.json','utf8'));
  assert.equal(c.framework,null); assert.equal(c.outputDirectory,'public');
  assert.ok(!existsSync('vercel.mjs'));
  for(const r of c.rewrites) { assert.equal(typeof r.source,'string');assert.equal(typeof r.destination,'string'); assert.ok(r.destination.startsWith('/')); }
  const env={...process.env}; delete env.CAFE_BACKEND_URL;
  const build=spawnSync(process.execPath,['scripts/build-vercel.mjs'],{env,encoding:'utf8'}); assert.equal(build.status,0,build.stderr);
  assert.equal(typeof cafe.fetch,'function'); assert.equal(typeof readiness.fetch,'function');
});
test('validates HTTPS origin and fails closed if missing or invalid',async()=>{
  assert.equal(backendOrigin(origin+'/'),origin);
  for(const value of ['', 'http://example.com', 'https://example.vercel.app', 'https://origin.example.com/api','https://localhost','https://user:pass@example.com']) {
    assert.throws(()=>backendOrigin(value));
    const r=await forward(request('session'),'/api/cafe',{originValue:value,fetcher:()=>assert.fail('should not connect')});assert.equal(r.status,503);assert.match(r.headers.get('cache-control'),/no-store/);
  }
});
test('forwards body, query, browser origin and cookie; returns secure session cookie',async()=>{
  const data=JSON.stringify({password:'test-only-password'});
  const r=await forward(request('login',{method:'POST',headers:{'content-type':'application/json','origin':front,'x-cafe-request':'1','cookie':'cafe_session=old','x-forwarded-for':'spoofed'},body:data}),'/api/cafe',{...opts,fetcher:async(u,init)=>{
    assert.equal(u.href,origin+'/api/cafe?action=login');assert.equal(init.body.toString(),data);assert.equal(init.headers.get('origin'),front);assert.equal(init.headers.get('cookie'),'cafe_session=old');assert.equal(init.headers.get('x-forwarded-for'),null);assert.equal(init.redirect,'manual');
    return Response.json({ok:true},{headers:{'set-cookie':'cafe_session=abc; Path=/api/cafe; Secure; HttpOnly; SameSite=Strict'}});
  }});
  assert.equal(r.status,200);assert.match(r.headers.get('set-cookie'),/HttpOnly/);assert.match(r.headers.get('cache-control'),/no-store/);
});
test('preserves API errors and readiness; rejects redirects, excessive bodies and outage',async()=>{
  const denied=await forward(request('session'),'/api/cafe',{...opts,fetcher:async()=>Response.json({error:'Unauthorized'},{status:401})});assert.equal(denied.status,401);
  const ready=await forward(new Request(front+'/readyz'),'/readyz',{...opts,fetcher:async(u)=>{assert.equal(u.href,origin+'/readyz');return Response.json({ready:true});}});assert.deepEqual(await ready.json(),{ready:true});
  const redirect=await forward(request('session'),'/api/cafe',{...opts,fetcher:async()=>Response.redirect('https://other.example')});assert.equal(redirect.status,502);
  const offline=await forward(request('session'),'/api/cafe',{...opts,fetcher:async()=>{throw Error('offline')}});assert.equal(offline.status,503);
  const large=await forward(request('submit',{method:'POST',body:'x'.repeat(65537)}),'/api/cafe',{...opts,fetcher:()=>assert.fail('must not forward')});assert.equal(large.status,413);
});
