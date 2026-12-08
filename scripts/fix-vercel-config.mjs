// Run from any working directory; only obsolete Vercel config files are removed.
import { existsSync, lstatSync, unlinkSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { join } from 'node:path';
const root = fileURLToPath(new URL('../', import.meta.url));
const keep = 'vercel.json';
const obsolete = [
  'vercel.mjs', 'vercel.ts', 'vercel.js', 'vercel.cjs', 'vercel.mts', 'vercel.toml',
  'vercel-proxy/vercel.json', 'vercel-proxy/vercel.ts', 'vercel-proxy/vercel.mjs', 'vercel-proxy/vercel.js', 'vercel-proxy/vercel.cjs', 'vercel-proxy/vercel.mts', 'vercel-proxy/vercel.toml',
  'Dockerfile.vercel', 'Containerfile.vercel',
];
const canonical = join(root, keep);
if (!existsSync(canonical) || !lstatSync(canonical).isFile()) {
  console.error(`Missing ${keep}. Extract the complete updated project first.`);
  process.exit(1);
}
const clean = process.argv.includes('--clean');
let conflicts = 0;
for (const relative of obsolete) {
  const path = join(root, relative);
  // lstat also catches dangling symbolic links. Never recurse into directories.
  let entry;
  try { entry = lstatSync(path); } catch (error) {
    if (error.code === 'ENOENT') continue;
    throw error;
  }
  conflicts++;
  if (clean) {
    if (!entry.isFile() && !entry.isSymbolicLink()) {
      console.error(`Refusing to delete non-file: ${relative}`);
      process.exit(1);
    }
    unlinkSync(path);
    console.log(`Removed ${relative}`);
  } else console.error(`Conflicting configuration: ${relative}`);
}
if (conflicts && !clean) {
  console.error('Run node scripts/fix-vercel-config.mjs --clean to remove these obsolete files.');
  process.exit(1);
}
console.log(`OK: ${keep} is the only supported configuration in the project and proxy roots.`);
console.log('Vercel Root Directory must be the repository root (./). Commit the deletions and push before redeploying.');
