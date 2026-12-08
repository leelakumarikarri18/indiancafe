// Vercel is a stateless transport only. All writes and authentication stay in Go.
export function backendOrigin(value) {
  const u = new URL((value || '').trim());
  if (u.protocol !== 'https:' || u.username || u.password || u.pathname !== '/' || u.search || u.hash || u.port || u.hostname === 'localhost' || u.hostname.endsWith('.localhost') || u.hostname === 'vercel.app' || u.hostname.endsWith('.vercel.app')) throw new Error('Invalid Docker origin');
  return u.origin;
}
const security = {'cache-control':'private, no-store, max-age=0','x-content-type-options':'nosniff','x-robots-tag':'noindex, nofollow'};
const error = (status, message) => Response.json({error:message},{status,headers:security});
export async function forward(request, path, {originValue=process.env.CAFE_BACKEND_URL, fetcher=fetch}={}) {
  const method = request.method;
  const ready = path === '/readyz';
  if (!ready && path !== '/api/cafe') return error(404,'Not found.');
  if (method !== 'GET' && !(method === 'POST' && !ready)) return error(405,'Method not allowed.');
  let origin;
  try { origin = backendOrigin(originValue); } catch { return error(503,'Online service is not configured. Please contact the café.'); }
  const incoming = new URL(request.url);
  if (incoming.origin === origin) return error(503,'Online service is not configured.');
  const target = new URL(path, origin);
  if (!ready) target.search = incoming.search;
  const headers = new Headers();
  // Do not forward arbitrary host, authorization or spoofable forwarding headers.
  for (const key of ['content-type','x-cafe-request','origin','sec-fetch-site','cookie']) {
    const value = request.headers.get(key);
    if (value !== null && !ready) headers.set(key,value);
  }
  let body;
  if (method === 'POST') {
    // Bound the body before forwarding, even if Content-Length is absent.
    const max=65536; let size=0; const chunks=[];
    if (Number(request.headers.get('content-length')) > max) return error(413,'Request too large.');
    try {
      if (request.body) {
        const reader=request.body.getReader();
        while (true) { const {done,value}=await reader.read(); if(done) break; size+=value.byteLength; if(size>max){await reader.cancel();return error(413,'Request too large.');} chunks.push(Buffer.from(value)); }
      }
      body=Buffer.concat(chunks);
    } catch { return error(400,'Invalid request body.'); }
  }
  try {
    const upstream = await fetcher(target,{method,headers,body,redirect:'manual',cache:'no-store',signal:AbortSignal.timeout(12000)});
    if (upstream.status >= 300 && upstream.status < 400) return error(502,'Online service returned an unexpected redirect.');
    if (!upstream.headers.get('content-type')?.toLowerCase().includes('application/json')) return error(502,'Online service returned an unexpected response.');
    const responseHeaders = new Headers(security);
    responseHeaders.set('content-type','application/json; charset=utf-8');
    for (const cookie of upstream.headers.getSetCookie()) responseHeaders.append('set-cookie',cookie);
    const retry = upstream.headers.get('retry-after'); if(retry) responseHeaders.set('retry-after',retry);
    return new Response(await upstream.arrayBuffer(),{status:upstream.status,headers:responseHeaders});
  } catch { return error(503,'Online service is temporarily unavailable. Please try again or contact the café.'); }
}
