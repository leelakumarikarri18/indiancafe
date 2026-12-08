// Vercel is only a same-origin relay. All business logic and disk writes live in Go.
const headers = {'cache-control':'private, no-store, max-age=0','content-type':'application/json; charset=utf-8','x-content-type-options':'nosniff','x-robots-tag':'noindex, nofollow'};
const error = (status,message) => Response.json({error:message},{status,headers});
const methods = {submit:'POST',login:'POST',logout:'POST',update:'POST',delete:'POST',list:'GET',session:'GET'};
function backend(env, allowLocal) {
  const url = new URL(env.CAFE_BACKEND_URL || '');
  const loopback = ['localhost','127.0.0.1','[::1]'].includes(url.hostname);
  if ((url.protocol !== 'https:' && !(allowLocal && loopback && url.protocol==='http:')) || url.username || url.password || url.pathname !== '/' || url.search || url.hash) throw Error('Invalid origin');
  return url;
}
export function createRelay({env=process.env,fetcher=fetch,allowLocal=false}={}) {
  return async function relay(request, readiness=false) {
    const incoming=new URL(request.url);
    const action=incoming.searchParams.get('action');
    if (readiness ? request.method!=='GET' : !Object.hasOwn(methods,action)) return error(readiness?405:404,'Not found or method not allowed.');
    if (!readiness && methods[action]!==request.method) return error(405,'Method not allowed.');
    if (request.method==='POST' && (request.headers.get('x-cafe-request')!=='1' || !request.headers.get('content-type')?.toLowerCase().startsWith('application/json') || request.headers.get('sec-fetch-site')==='cross-site')) return error(403,'Request not allowed.');
    let origin;
    try { origin=backend(env,allowLocal); if (origin.origin===incoming.origin) throw Error('Recursive relay'); }
    catch { return error(503,'Booking server is not configured. Set CAFE_BACKEND_URL to the HTTPS address of the cafe server.'); }
    const target=new URL(readiness?'/readyz':'/api/cafe',origin);
    if(!readiness){target.searchParams.set('action',action);if(action==='list'&&incoming.searchParams.has('offset'))target.searchParams.set('offset',incoming.searchParams.get('offset'));}
    const outgoing=new Headers();
    for(const name of ['content-type','cookie','origin','x-cafe-request','sec-fetch-site']){const value=request.headers.get(name);if(value!==null)outgoing.set(name,value);}
    let body;
    try {
      if(request.method==='POST'){
        if(Number(request.headers.get('content-length')||0)>16000)return error(413,'Request too large.');
        body=await request.arrayBuffer();if(body.byteLength>16000)return error(413,'Request too large.');
      }
      const upstream=await fetcher(target,{method:request.method,headers:outgoing,body,redirect:'manual',cache:'no-store',signal:AbortSignal.timeout(10000)});
      if(upstream.status>=300&&upstream.status<400)return error(502,'Booking server returned an unexpected redirect. Check the backend HTTPS URL.');
      if(!upstream.headers.get('content-type')?.toLowerCase().includes('application/json'))return error(502,'Booking server returned an unexpected response.');
      const payload=await upstream.text();
      try{JSON.parse(payload);}catch{return error(502,'Booking server returned invalid JSON.');}
      const resultHeaders=new Headers(headers);
      for(const cookie of upstream.headers.getSetCookie())resultHeaders.append('set-cookie',cookie);
      return new Response(payload,{status:upstream.status,headers:resultHeaders});
    }catch(e){return error(e?.name==='TimeoutError'?504:502,'Cannot reach the booking server. Check that the Go server and its HTTPS endpoint are running.');}
  };
}
const relay=createRelay();
export const handleCafeRequest=request=>relay(request);
export const handleReadinessRequest=request=>relay(request,true);
