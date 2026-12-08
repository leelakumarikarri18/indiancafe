import { forward } from '../lib/cafe-proxy.mjs';
export default { fetch(request) { return forward(request, '/api/cafe'); } };
