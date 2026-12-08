// Apply a release to the actual Git root and stage its exact files and obsolete config deletions.
import { readFileSync, writeFileSync, mkdirSync, lstatSync, realpathSync, readdirSync, unlinkSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { join, dirname, resolve, relative, isAbsolute } from 'node:path';
import { fileURLToPath } from 'node:url';
import { execFileSync } from 'node:child_process';
const release = realpathSync(fileURLToPath(new URL('../', import.meta.url)));
const git = (dir, ...args) => execFileSync('git', ['-C', dir, ...args], {encoding:'utf8', stdio:['ignore','pipe','pipe']});
const stat = p => {try{return lstatSync(p)}catch(e){if(e.code==='ENOENT')return null;throw e}};
const digest = b => createHash('sha256').update(b).digest('hex');
const conflicts = ['vercel.mjs','vercel.ts','vercel.js','vercel.cjs','vercel.mts','vercel.toml','vercel-proxy/vercel.json','vercel-proxy/vercel.ts','vercel-proxy/vercel.mjs','vercel-proxy/vercel.js','vercel-proxy/vercel.cjs','vercel-proxy/vercel.mts','vercel-proxy/vercel.toml','Dockerfile.vercel','Containerfile.vercel','vercel-static/404.html','vercel-proxy/vercel-static/404.html','vercel-proxy/config.test.mjs','compose.yaml','remote.go','remote_test.go','scripts/fix-vercel-config.mjs','scripts/fix-vercel-config.test.mjs'];
const rootConfigs = ['vercel.json','vercel.mjs','vercel.ts','vercel.js','vercel.cjs','vercel.mts','vercel.toml'];
function safePath(root, rel) {
  if (isAbsolute(rel) || rel.split('/').some(p=>!p||p==='.'||p==='..'||p==='.git')) throw Error('Invalid release path: '+rel);
  let path=root; for(const part of rel.split('/')) {path=join(path,part); if(stat(path)?.isSymbolicLink())throw Error('Refusing symbolic link: '+path);}
  return path;
}
try {
  if(process.argv.length>3) throw Error('Usage: node scripts/upgrade-repository.mjs [path-to-existing-repository]');
  const target=realpathSync(resolve(process.argv[2]||release));
  const root=realpathSync(git(target,'rev-parse','--show-toplevel').trim());
  if(root!==target) throw Error('Choose the actual Git repository root, not a nested folder: '+root);
  if(!stat(join(root,'go.mod'))?.isFile() || !readFileSync(join(root,'go.mod'),'utf8').includes('module indiancafe') || !stat(join(root,'public/index.html'))?.isFile()) throw Error('Target is not the existing Indian Cafe Go repository. No files changed.');
  const manifest=JSON.parse(readFileSync(join(release,'release-manifest.json'),'utf8'));
  const files=Object.entries(manifest.files);
  for(const [rel,hash] of files){const src=safePath(release,rel),dest=safePath(root,rel);if(digest(readFileSync(src))!==hash)throw Error('Release file does not match manifest: '+rel);if(stat(dest)&&!stat(dest).isFile())throw Error('Target is not a regular file: '+rel);}
  for(const rel of conflicts){const p=safePath(root,rel);if(stat(p)&&!stat(p).isFile())throw Error('Unexpected non-file: '+rel);}
  const allowedAPI=new Set(['cafe.mjs','readiness.mjs']);
  const api=join(root,'api');if(stat(api)&&(!stat(api).isDirectory()||readdirSync(api).some(n=>!allowedAPI.has(n))))throw Error('Unexpected old API files in api/. Review and remove obsolete handlers before retrying.');
  // Avoid committing unrelated existing staged changes. The installer does not commit or push.
  const staged=git(root,'diff','--cached','--name-only','-z').split('\0').filter(Boolean);
  const allowed=new Set([...files.map(([rel])=>rel),'release-manifest.json',...conflicts]);
  if(staged.some(p=>!allowed.has(p)))throw Error('Unrelated staged changes exist. Commit or unstage them first. No files changed.');
  for(const [rel] of files){const src=safePath(release,rel),dest=safePath(root,rel);if(src!==dest){mkdirSync(dirname(dest),{recursive:true});writeFileSync(dest,readFileSync(src));}}
  if(release!==root)writeFileSync(safePath(root,'release-manifest.json'),readFileSync(join(release,'release-manifest.json')));
  for(const rel of conflicts){const p=safePath(root,rel);if(stat(p)){unlinkSync(p);console.log('Removed obsolete file: '+rel);}}
  const active=rootConfigs.filter(n=>stat(join(root,n)));if(active.length!==1||active[0]!=='vercel.json')throw Error('Expected exactly one Vercel configuration.');
  execFileSync(process.execPath,[join(root,'scripts/build-vercel.mjs')],{cwd:root,stdio:'inherit'});
  git(root,'add','--',...files.map(([rel])=>rel),'release-manifest.json');
  const tracked=git(root,'ls-files','-z').split('\0').filter(Boolean);
  const removed=conflicts.filter(p=>tracked.includes(p));if(removed.length)git(root,'add','-u','--',...removed);
  const indexed=git(root,'ls-files','-z').split('\0').filter(Boolean);
  const configIndexed=indexed.filter(p=>rootConfigs.includes(p));
  if(configIndexed.length!==1||configIndexed[0]!=='vercel.json')throw Error('Git index still contains conflicting configurations.');
  console.log('\nPASS: Git index contains exactly one configuration: vercel.json');
  console.log(git(root,'diff','--cached','--stat'));
  console.log('Next: git commit -m "Use server JSON storage for Indian Cafe"');
  console.log('Then: git push');
  console.log('Existing .env and JSON data were not changed.');
} catch(e) {console.error(e.stderr?.toString()||e.message);process.exitCode=1;}
