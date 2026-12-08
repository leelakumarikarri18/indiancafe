// Deploy this repository root as Other. Vercel only routes traffic; Docker owns data.
export function backendOrigin(value) {
  let backend;
  try { backend = new URL((value || '').trim()); } catch { throw new Error('Set CAFE_BACKEND_URL to your public HTTPS Docker origin in Vercel project environment variables.'); }
  if (backend.protocol !== 'https:' || backend.username || backend.password || backend.pathname !== '/' || backend.search || backend.hash || backend.port || backend.hostname === 'localhost' || backend.hostname.endsWith('.localhost') || backend.hostname.endsWith('.vercel.app') || backend.hostname === 'vercel.app') {
    throw new Error('CAFE_BACKEND_URL must be a separate public HTTPS origin (no path, credentials or non-default port), not a Vercel deployment.');
  }
  return backend.origin;
}
const origin = backendOrigin(process.env.CAFE_BACKEND_URL);
export const config = {
  framework: null,
  installCommand: '',
  buildCommand: 'node scripts/check-origin.mjs',
  outputDirectory: 'vercel-static',
  cleanUrls: false,
  rewrites: [
    { source: '/', destination: origin + '/' },
    { source: '/:path*', destination: origin + '/:path*' },
  ],
};
