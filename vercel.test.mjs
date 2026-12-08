import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync,existsSync} from 'node:fs';
import {spawnSync} from 'node:child_process';
import {createCafeHandlers} from './lib/cafe-api.mjs';
import cafe from './api/cafe.mjs';
import readiness from './api/readiness.mjs';

const front='https://indiancafeuk.vercel.app';
const env={ADMIN_PASSWORD:'test-password-which-is-long-enough',BLOB_READ_WRITE_TOKEN:'test-token',PUBLIC_ORIGIN:front};
const fixed=new Date('2026-12-08T12:00:00.000Z');
class MemoryStore{
  records={};
  async read(){return {records:structuredClone(this.records),etag:'test',exists:true};}
  async mutate(change){const records=structuredClone(this.records),outcome=change(records);if(outcome.changed)this.records=records;return outcome.value;}
}
const makeRequest=(action,{method='GET',data,cookie,headers={}}={})=>new Request(`${front}/api/cafe?action=${action}`,{
  method,headers:{...(data===undefined?{}:{'content-type':'application/json','x-cafe-request':'1','origin':front}),...(cookie?{cookie}:{}),...headers},
  ...(data===undefined?{}:{body:JSON.stringify(data)})
});

test('static config and Vercel functions build without another origin',()=>{
  const config=JSON.parse(readFileSync('vercel.json','utf8'));
  assert.equal(config.framework,null);assert.equal(config.outputDirectory,'public');assert.ok(!existsSync('vercel.mjs'));
  for(const route of config.rewrites)assert.ok(route.destination.startsWith('/'));
  const build=spawnSync(process.execPath,['scripts/build-vercel.mjs'],{encoding:'utf8'});assert.equal(build.status,0,build.stderr);
  assert.equal(typeof cafe.fetch,'function');assert.equal(typeof readiness.fetch,'function');
  assert.doesNotMatch(readFileSync('lib/cafe-api.mjs','utf8'),/CAFE_BACKEND_URL|api\.indiacafe\.uk/);
});

test('fails closed until password and private Blob storage are configured',async()=>{
  const store=new MemoryStore();
  for(const badEnv of [{BLOB_READ_WRITE_TOKEN:'x'},{ADMIN_PASSWORD:env.ADMIN_PASSWORD}]){
    const handlers=createCafeHandlers({store,env:badEnv,clock:()=>fixed});
    assert.equal((await handlers.readiness()).status,503);
    assert.equal((await handlers.cafe(makeRequest('session'))).status,503);
  }
});

test('accepts Vercel request-scoped OIDC Blob configuration',async()=>{
  const oidcEnv={ADMIN_PASSWORD:env.ADMIN_PASSWORD,BLOB_STORE_ID:'store_test'};
  const handlers=createCafeHandlers({store:new MemoryStore(),env:oidcEnv,clock:()=>fixed});
  assert.deepEqual(await (await handlers.readiness()).json(),{ready:true});
});

test('owner login uses a signed secure cookie and protects owner operations',async()=>{
  const store=new MemoryStore(),handlers=createCafeHandlers({store,env,clock:()=>fixed,randomBytes:n=>Buffer.alloc(n,7)});
  assert.deepEqual(await (await handlers.readiness()).json(),{ready:true});
  assert.equal((await handlers.cafe(makeRequest('session'))).status,401);
  assert.equal((await handlers.cafe(makeRequest('login',{method:'POST',data:{password:'wrong-password-value'}}))).status,401);
  const login=await handlers.cafe(makeRequest('login',{method:'POST',data:{password:env.ADMIN_PASSWORD}}));
  assert.equal(login.status,200);const setCookie=login.headers.get('set-cookie');assert.match(setCookie,/Secure/);assert.match(setCookie,/HttpOnly/);assert.match(setCookie,/SameSite=Strict/);
  const cookie=setCookie.split(';')[0];assert.equal((await handlers.cafe(makeRequest('session',{cookie}))).status,200);
  const tampered=cookie.slice(0,-1)+(cookie.endsWith('a')?'b':'a');assert.equal((await handlers.cafe(makeRequest('session',{cookie:tampered}))).status,401);
});

test('submits idempotently, lists, updates and deletes persistent bookings',async()=>{
  const store=new MemoryStore(),handlers=createCafeHandlers({store,env,clock:()=>fixed,randomBytes:n=>Buffer.alloc(n,3)});
  const login=await handlers.cafe(makeRequest('login',{method:'POST',data:{password:env.ADMIN_PASSWORD}})),cookie=login.headers.get('set-cookie').split(';')[0];
  const submission={type:'booking',name:'Test Customer',phone:'+44 7700 900123',email:'test@example.com',notes:'Window table',date:'2026-12-09',time:'18:30',guests:'2',consent:true,requestToken:'123e4567-e89b-42d3-a456-426614174000',items:[]};
  const first=await handlers.cafe(makeRequest('submit',{method:'POST',data:submission})),second=await handlers.cafe(makeRequest('submit',{method:'POST',data:submission}));
  assert.equal(first.status,201);assert.equal(second.status,201);assert.equal((await first.json()).reference,(await second.json()).reference);assert.equal(Object.keys(store.records).length,1);
  const listed=await (await handlers.cafe(makeRequest('list',{cookie}))).json();assert.equal(listed.records.length,1);assert.equal(listed.records[0].status,'New');
  const id=listed.records[0].id,updated=await handlers.cafe(makeRequest('update',{method:'POST',cookie,data:{id,status:'Confirmed',ownerNote:'Called customer'}}));
  assert.equal(updated.status,200);assert.equal((await updated.json()).record.status,'Confirmed');
  const deleted=await handlers.cafe(makeRequest('delete',{method:'POST',cookie,data:{id}}));assert.equal(deleted.status,200);assert.equal(Object.keys(store.records).length,0);
});

test('rejects cross-site or malformed writes and invalid enquiry data',async()=>{
  const handlers=createCafeHandlers({store:new MemoryStore(),env,clock:()=>fixed});
  assert.equal((await handlers.cafe(makeRequest('submit',{method:'POST',data:{},headers:{origin:'https://evil.example'}}))).status,403);
  const missingHeader=new Request(`${front}/api/cafe?action=submit`,{method:'POST',headers:{'content-type':'application/json'},body:'{}'});
  assert.equal((await handlers.cafe(missingHeader)).status,403);
  const invalid={type:'booking',name:'A',phone:'bad',consent:true,requestToken:'123e4567-e89b-42d3-a456-426614174000'};
  assert.equal((await handlers.cafe(makeRequest('submit',{method:'POST',data:invalid}))).status,400);
});
