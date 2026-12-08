import {createHash, createHmac, randomBytes as nodeRandomBytes, timingSafeEqual} from 'node:crypto';
import {readFileSync} from 'node:fs';
import {BlobPreconditionFailedError, get, put} from '@vercel/blob';

const DATA_PATH='indian-cafe/bookings.json';
const ACCESS='private';
const statuses=new Set(['New','Contacted','Confirmed','Completed','Cancelled']);
const idPattern=/^[a-f0-9]{24}$/;
const uuidPattern=/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const phonePattern=/^[+0-9][0-9 ().-]{5,29}$/;
const menu=new Map(JSON.parse(readFileSync(new URL('../menu.json',import.meta.url),'utf8')).map(item=>[item.id,item]));
const securityHeaders={'cache-control':'private, no-store, max-age=0','content-type':'application/json; charset=utf-8','x-content-type-options':'nosniff','x-robots-tag':'noindex, nofollow'};
const limits=new Map();

export function blobConfigured(env=process.env){
  return Boolean(env.BLOB_READ_WRITE_TOKEN||(env.BLOB_STORE_ID&&env.VERCEL_OIDC_TOKEN));
}

export function createBlobStore(){
  return {
    async read(){
      const result=await get(DATA_PATH,{access:ACCESS,useCache:false});
      if(!result)return {records:{},etag:null,exists:false};
      if(result.statusCode!==200||!result.stream)throw new Error('Blob storage returned an unexpected response.');
      const parsed=JSON.parse(await new Response(result.stream).text());
      if(!parsed||typeof parsed!=='object'||!parsed.records||typeof parsed.records!=='object'||Array.isArray(parsed.records))throw new Error('Stored booking data is invalid.');
      return {records:parsed.records,etag:result.blob.etag,exists:true};
    },
    async mutate(change){
      for(let attempt=0;attempt<5;attempt++){
        const current=await this.read();
        const records=structuredClone(current.records);
        const outcome=change(records);
        if(!outcome.changed)return outcome.value;
        try{
          await put(DATA_PATH,JSON.stringify({records}),{
            access:ACCESS,contentType:'application/json',cacheControlMaxAge:60,
            allowOverwrite:current.exists,...(current.etag?{ifMatch:current.etag}:{})
          });
          return outcome.value;
        }catch(error){
          if(error instanceof BlobPreconditionFailedError)continue;
          if(!current.exists){
            const latest=await this.read();
            if(latest.exists)continue;
          }
          throw error;
        }
      }
      throw new Error('Booking data changed too frequently; please retry.');
    }
  };
}

function response(status,value,extra={}){
  return Response.json(value,{status,headers:{...securityHeaders,...extra}});
}
function failure(status,message,extra){return response(status,{error:message},extra);}
function text(value,key,max,required=false){
  if(value==null)value='';
  if(typeof value!=='string'||Array.from(value).length>max)throw new ClientError('Please check the length of your input.');
  value=value.trim();
  if(required&&!value)throw new ClientError('Please complete all required fields.');
  return value;
}
function integer(value){
  if(typeof value==='string'&&/^\d+$/.test(value))return Number(value);
  return Number.isInteger(value)?value:NaN;
}
function londonDate(date){
  const parts=Object.fromEntries(new Intl.DateTimeFormat('en-GB',{timeZone:'Europe/London',year:'numeric',month:'2-digit',day:'2-digit'}).formatToParts(date).map(p=>[p.type,p.value]));
  return `${parts.year}-${parts.month}-${parts.day}`;
}
class ClientError extends Error{}

function validateSubmission(body,now){
  const record={
    type:text(body.type,'type',20,true),name:text(body.name,'name',100,true),phone:text(body.phone,'phone',30,true),
    email:text(body.email,'email',160),notes:text(body.notes,'notes',1000),date:'',time:'',guests:null,items:[],subtotal:0,unpriced:0,
    consent:true,status:'New',ownerNote:'',updatedAt:null
  };
  if(!['booking','party','callback','order'].includes(record.type))throw new ClientError('Invalid enquiry type.');
  if(body.website!=null&&body.website!=='')throw new ClientError('Invalid request.');
  if(body.consent!==true)throw new ClientError('Please agree to be contacted.');
  const digits=record.phone.replace(/\D/g,'').length;
  if(!phonePattern.test(record.phone)||digits<7||digits>15)throw new ClientError('Please enter a valid phone number.');
  if(record.email&&!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(record.email))throw new ClientError('Please enter a valid email.');
  if(record.type==='booking'||record.type==='party'){
    record.date=text(body.date,'date',10,record.type==='booking');
    record.time=text(body.time,'time',5,record.type==='booking');
    if(record.date&&(!/^\d{4}-\d{2}-\d{2}$/.test(record.date)||Number.isNaN(Date.parse(record.date+'T00:00:00Z'))||record.date<londonDate(now)))throw new ClientError('Please choose a valid date that is not in the past.');
    if(record.time&&!/^([01]\d|2[0-3]):[0-5]\d$/.test(record.time))throw new ClientError('Please choose a valid time.');
    if(body.guests!=null&&body.guests!==''){
      const guests=integer(body.guests);
      if(!Number.isInteger(guests)||guests<1||guests>200)throw new ClientError('Please enter a valid guest count.');
      record.guests=guests;
    }
    if(record.type==='booking'&&record.guests==null)throw new ClientError('Please enter a valid guest count.');
  }
  if(record.type==='order'){
    if(!Array.isArray(body.items)||body.items.length===0||body.items.length>menu.size)throw new ClientError('Please add menu items.');
    const seen=new Set();let pence=0;
    for(const item of body.items){
      const entry=item&&menu.get(item.id),qty=integer(item?.qty);
      if(!entry||!Number.isInteger(qty)||qty<1||qty>99||seen.has(item.id))throw new ClientError('Invalid menu item or quantity.');
      seen.add(item.id);record.items.push({id:item.id,name:entry.name,qty,price:entry.price});
      if(entry.price==null)record.unpriced+=qty;else pence+=Math.round(entry.price*100)*qty;
    }
    record.subtotal=pence/100;
  }
  const requestToken=text(body.requestToken,'requestToken',36,true).toLowerCase();
  if(!uuidPattern.test(requestToken))throw new ClientError('Invalid request reference.');
  const canonical=JSON.stringify(record);
  record.id=createHash('sha256').update(requestToken+canonical).digest('hex').slice(0,24);
  record.reference='IC-'+record.id.slice(0,10).toUpperCase();
  record.createdAt=now.toISOString();
  return record;
}

async function body(request){
  const declared=Number(request.headers.get('content-length')||0);
  if(declared>16000)throw new ClientError('Request too large.');
  const bytes=await request.arrayBuffer();
  if(bytes.byteLength>16000)throw new ClientError('Request too large.');
  try{const value=JSON.parse(new TextDecoder().decode(bytes));if(!value||typeof value!=='object'||Array.isArray(value))throw 0;return value;}catch{throw new ClientError('Invalid request.');}
}
function validPost(request,env){
  if(request.headers.get('x-cafe-request')!=='1'||!request.headers.get('content-type')?.toLowerCase().startsWith('application/json')||request.headers.get('sec-fetch-site')==='cross-site')return false;
  const origin=request.headers.get('origin');if(!origin)return true;
  const allowed=new Set([new URL(request.url).origin,...String(env.PUBLIC_ORIGIN||'').split(',').map(v=>v.trim()).filter(Boolean)]);
  return allowed.has(origin);
}
function safeEqual(a,b){
  const x=createHash('sha256').update(String(a)).digest(),y=createHash('sha256').update(String(b)).digest();
  return timingSafeEqual(x,y);
}
function cookieValue(request,name){
  for(const part of (request.headers.get('cookie')||'').split(';')){const [key,...rest]=part.trim().split('=');if(key===name)return rest.join('=');}
  return '';
}
function sessionSignature(value,password){return createHmac('sha256',password).update(value).digest('base64url');}
function issueSession(password,now,randomBytes){
  const value=`${Math.floor(now.getTime()/1000)+28800}.${randomBytes(24).toString('base64url')}`;
  return `${value}.${sessionSignature(value,password)}`;
}
function validSession(request,password,now){
  const token=cookieValue(request,'cafe_session'),parts=token.split('.');if(parts.length!==3)return false;
  const value=`${parts[0]}.${parts[1]}`,expected=sessionSignature(value,password);
  if(!safeEqual(parts[2],expected))return false;
  const expires=Number(parts[0]);return Number.isInteger(expires)&&expires>Math.floor(now.getTime()/1000)&&expires<=Math.floor(now.getTime()/1000)+28860;
}
function sessionCookie(value,maxAge){return `cafe_session=${value}; Path=/api/cafe; Max-Age=${maxAge}; Secure; HttpOnly; SameSite=Strict`;}
function rateAllowed(request,kind,max,now){
  const ip=(request.headers.get('x-forwarded-for')||'unknown').split(',')[0].trim();const key=`${kind}:${ip}`;const timestamp=now.getTime();
  for(const [k,v] of limits)if(v.until<=timestamp)limits.delete(k);
  const current=limits.get(key)||{count:0,until:timestamp+900000};if(current.count>=max)return false;current.count++;limits.set(key,current);return true;
}
function configured(env){
  if(typeof env.ADMIN_PASSWORD!=='string'||Array.from(env.ADMIN_PASSWORD).length<16||Array.from(env.ADMIN_PASSWORD).length>500)return 'Set ADMIN_PASSWORD to a unique password of 16–500 characters in Vercel Production environment variables.';
  if(!blobConfigured(env))return 'Connect a private Vercel Blob store to this project.';
  return '';
}

export function createCafeHandlers({store=createBlobStore(),env=process.env,clock=()=>new Date(),randomBytes=nodeRandomBytes}={}){
  async function readiness(){
    const problem=configured(env);if(problem)return failure(503,problem);
    try{await store.read();return response(200,{ready:true});}catch(error){console.error('Blob readiness failed',error);return failure(503,'Private booking storage is unavailable.');}
  }
  async function cafe(request){
    const problem=configured(env);if(problem)return failure(503,problem);
    const now=clock(),url=new URL(request.url),action=url.searchParams.get('action')||'';
    const posts=new Set(['submit','login','logout','update','delete']),gets=new Set(['list','session']);
    if(!posts.has(action)&&!gets.has(action))return failure(404,'Not found.');
    if((posts.has(action)&&request.method!=='POST')||(gets.has(action)&&request.method!=='GET'))return failure(405,'Method not allowed.');
    if(request.method==='POST'&&!validPost(request,env))return failure(403,'Request not allowed.');
    try{
      if(action==='submit'){
        if(!rateAllowed(request,'submit',20,now))return failure(429,'Too many requests. Try again later.',{'retry-after':'900'});
        const record=validateSubmission(await body(request),now);
        const reference=await store.mutate(records=>{if(records[record.id])return {changed:false,value:records[record.id].reference};records[record.id]=record;return {changed:true,value:record.reference};});
        return response(201,{reference});
      }
      if(action==='login'){
        if(!rateAllowed(request,'login',8,now))return failure(429,'Too many login attempts. Try again in 15 minutes.',{'retry-after':'900'});
        const input=await body(request);if(typeof input.password!=='string'||input.password.length>500||!safeEqual(input.password,env.ADMIN_PASSWORD))return failure(401,'Incorrect password.');
        return response(200,{ok:true},{'set-cookie':sessionCookie(issueSession(env.ADMIN_PASSWORD,now,randomBytes),28800)});
      }
      if(action==='logout')return response(200,{ok:true},{'set-cookie':sessionCookie('',0)});
      if(!validSession(request,env.ADMIN_PASSWORD,now))return failure(401,'Please sign in.');
      if(action==='session')return response(200,{ok:true});
      if(action==='list'){
        const raw=url.searchParams.get('offset')||'0';if(!/^\d+$/.test(raw))return failure(400,'Invalid offset.');
        const offset=Number(raw),snapshot=await store.read(),records=Object.values(snapshot.records).sort((a,b)=>b.createdAt.localeCompare(a.createdAt)||b.id.localeCompare(a.id));
        const page=records.slice(Math.min(offset,records.length),Math.min(offset,records.length)+50);return response(200,{records:page,hasMore:offset+page.length<records.length});
      }
      const input=await body(request),id=text(input.id,'id',24,true);if(!idPattern.test(id))return failure(400,'Invalid reference.');
      const value=await store.mutate(records=>{
        const existing=records[id];if(!existing)return {changed:false,value:null};
        if(action==='delete'){delete records[id];return {changed:true,value:{ok:true}};}
        const status=text(input.status,'status',20,true);if(!statuses.has(status))throw new ClientError('Invalid status.');
        const ownerNote=text(input.ownerNote,'ownerNote',1500);const record={...existing,status,ownerNote,updatedAt:now.toISOString()};records[id]=record;return {changed:true,value:{record}};
      });
      if(!value)return failure(404,'Request not found.');return response(200,value);
    }catch(error){
      if(error instanceof ClientError)return failure(400,error.message);
      console.error('Cafe API failure',error);return failure(503,'Service temporarily unavailable. Please try again.');
    }
  }
  return {cafe,readiness};
}

const handlers=createCafeHandlers();
export const handleCafeRequest=handlers.cafe;
export const handleReadinessRequest=handlers.readiness;
