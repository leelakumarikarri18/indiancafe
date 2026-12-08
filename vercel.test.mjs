import {test} from 'node:test';
import assert from 'node:assert/strict';
import {spawn,execFileSync} from 'node:child_process';
import {mkdtemp,readFile,rm} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {createServer} from 'node:net';
import {once} from 'node:events';
import {createRelay} from './lib/cafe-api.mjs';
const site='https://indiancafeuk.vercel.app';
const password='integration-test-not-production';
function request(action,data,cookie='',origin=site){return new Request(`${site}/api/cafe?action=${action}`,{method:data===undefined?'GET':'POST',headers:{...(data===undefined?{}:{'content-type':'application/json','x-cafe-request':'1',origin}),...(cookie?{cookie}:{})},body:data===undefined?undefined:JSON.stringify(data)});}
async function port(){const server=createServer();server.listen(0,'127.0.0.1');await once(server,'listening');const p=server.address().port;await new Promise(r=>server.close(r));return p;}
async function stop(p){if(p.exitCode!==null)return;const done=once(p,'exit');p.kill('SIGTERM');await done;}
test('relay rejects missing configuration, unsafe URLs, bad methods and cross-site posts',async()=>{
 for(const env of [{},{CAFE_BACKEND_URL:'http://example.com'},{CAFE_BACKEND_URL:site},{CAFE_BACKEND_URL:'https://example.com/path'}])assert.equal((await createRelay({env})(request('login',{password}))).status,503);
 let called=0;const relay=createRelay({env:{CAFE_BACKEND_URL:'https://origin.example.com'},fetcher:async()=>{called++;throw Error('offline');}});
 assert.equal((await relay(request('unknown'))).status,404);
 assert.equal((await relay(request('login'))).status,405);
 assert.equal((await relay(new Request(`${site}/api/cafe?action=login`,{method:'POST',headers:{'content-type':'application/json','x-cafe-request':'1','sec-fetch-site':'cross-site'},body:'{}'}))).status,403);
 assert.equal(called,0);assert.equal((await relay(request('session'))).status,502);
});
test('real Go server via Vercel relay: readiness, admin, booking, persistence across restart, update, delete', {timeout:90000},async()=>{
 const dir=await mkdtemp(join(tmpdir(),'cafe-e2e-'));const binary=join(dir,'cafe'),file=join(dir,'requests.json');let child;
 try{
 execFileSync('go',['build','-o',binary,'.'],{stdio:'inherit'});
 const p=await port();const origin=`http://127.0.0.1:${p}`;
 const relay=createRelay({env:{CAFE_BACKEND_URL:origin},allowLocal:true});
 const ready=()=>relay(new Request(`${site}/readyz`),true);
 async function start(){child=spawn(binary,[],{env:{...process.env,PORT:String(p),CAFE_DATA_FILE:file,ADMIN_PASSWORD:password,COOKIE_SECURE:'true',PUBLIC_ORIGIN:site,TRUSTED_PROXY_CIDRS:'',VERCEL:''},stdio:'ignore'});for(let i=0;i<100;i++){if((await ready()).status===200)return;await new Promise(r=>setTimeout(r,50));}throw Error('Server not ready');}
 await start();assert.deepEqual(await (await ready()).json(),{ready:true});
 assert.equal((await relay(request('list'))).status,401);
 assert.equal((await relay(request('login',{password:'wrong'}))).status,401);
 assert.equal((await relay(request('login',{password},'', 'https://other.example'))).status,403);
 const booking={type:'booking',name:'Test Guest',phone:'07123456789',consent:true,date:'2099-01-01',time:'13:00',guests:4,requestToken:'12345678-1234-1234-1234-123456789abc'};
 let res=await relay(request('submit',booking));assert.equal(res.status,201);const first=await res.json();res=await relay(request('submit',booking));assert.deepEqual(await res.json(),first);
 async function login(){const r=await relay(request('login',{password}));assert.equal(r.status,200);const c=r.headers.get('set-cookie');assert.match(c,/Secure/);assert.match(c,/HttpOnly/);return c.split(';')[0];}
 let cookie=await login();res=await relay(request('list',undefined,cookie));assert.equal(res.status,200);let records=(await res.json()).records;assert.equal(records.length,1);const id=records[0].id;
 res=await relay(request('update',{id,status:'Confirmed',ownerNote:'Test'},cookie));assert.equal(res.status,200);
 assert.equal(JSON.parse(await readFile(file,'utf8')).records[id].status,'Confirmed');
 await stop(child);await start();assert.equal((await relay(request('session',undefined,cookie))).status,401);cookie=await login();records=(await (await relay(request('list',undefined,cookie))).json()).records;assert.equal(records[0].ownerNote,'Test');
 assert.equal((await relay(request('delete',{id},cookie))).status,200);assert.deepEqual(JSON.parse(await readFile(file,'utf8')).records,{});
 assert.equal((await relay(request('logout',{},cookie))).status,200);assert.equal((await relay(request('session',undefined,cookie))).status,401);
 for(const path of ['/','/admin','/menu.js','/assets/india-logo.png'])assert.equal((await fetch(origin+path)).status,200);
 assert.equal((await fetch(origin+'/requests.json')).status,404);
 }finally{if(child)await stop(child);await rm(dir,{recursive:true,force:true});}
});
