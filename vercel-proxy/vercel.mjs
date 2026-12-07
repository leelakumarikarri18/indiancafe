// Vercel is a reverse proxy only. Go + Docker serve every application route.
const value = (process.env.CAFE_BACKEND_URL || '').trim();
let backend;
try { backend = new URL(value); } catch { throw new Error('Set CAFE_BACKEND_URL to your public HTTPS Docker origin in Vercel project environment variables.'); }
if (backend.protocol !== 'https:' || backend.username || backend.password || backend.pathname !== '/' || backend.search || backend.hash || backend.port || backend.hostname === 'localhost' || backend.hostname.endsWith('.vercel.app')) {
  throw new Error('CAFE_BACKEND_URL must be a separate public HTTPS origin (no path, credentials or port), not a Vercel deployment.');
}
export const config = {
  framework: null,
  installCommand: '',
  buildCommand: '',
  outputDirectory: 'vercel-static',
  cleanUrls: false,
  rewrites: [
    { source: '/', destination: backend.origin + '/' },
    { source: '/:path*', destination: backend.origin + '/:path*' },
  ],
};
