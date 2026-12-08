// Fail the Vercel build if the Docker application is not ready. No credentials needed.
import { backendOrigin } from '../vercel.mjs';
const origin = backendOrigin(process.env.CAFE_BACKEND_URL);
async function verify(path, expected, validate) {
  const response = await fetch(origin + path, { redirect: 'error', cache: 'no-store', signal: AbortSignal.timeout(10000) });
  if (response.status !== expected || !(await validate(response))) throw new Error(`${path}: expected working Docker service (HTTP ${expected}), got HTTP ${response.status}`);
}
try {
  await verify('/readyz', 200, async r => (await r.json()).ready === true);
  await verify('/api/cafe?action=session', 401, async r => typeof (await r.json()).error === 'string');
  await verify('/admin', 200, async r => (await r.text()).includes('id="login-form"'));
  console.log('Docker origin is ready: storage, protected admin API and admin page verified.');
} catch (error) {
  console.error('Deployment blocked: Docker origin check failed. Start Docker, verify HTTPS and /readyz, then redeploy. ' + error.message);
  process.exitCode = 1;
}
