import { cpSync, readdirSync, readFileSync, rmSync } from 'node:fs';
import { join } from 'node:path';

const root = import.meta.dirname;
const target = join(root, '..', 'static', 'npm');
const { assets } = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8'));

rmSync(target, { recursive: true, force: true });
for (const [name, files] of Object.entries(assets)) {
  const source = join(root, 'node_modules', name);
  const licenses = readdirSync(source).filter(file => /^licen[cs]e/i.test(file));
  for (const file of [...files, ...licenses]) {
    cpSync(join(source, file), join(target, name, file));
  }
}
