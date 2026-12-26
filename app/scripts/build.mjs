import { cpSync, existsSync, mkdirSync, rmSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import { dirname, join, resolve } from 'node:path';
import { tmpdir } from 'node:os';

const root = resolve(import.meta.dirname, '..');
const stage = join(tmpdir(), 'futebas-ng-stage');
const cachedNodeDir = join(tmpdir(), 'futebas-node22');
const cachedNode = join(cachedNodeDir, 'node_modules/node/bin/node');

function isSupportedNode(binary) {
  try {
    execFileSync(binary, ['-e', 'const [a,b]=process.versions.node.split(".").map(Number);process.exit(((a===22&&b>=22)||(a===24&&b>=15)||a>=26)?0:1);'], { stdio: 'ignore' });
    return true;
  } catch {
    return false;
  }
}

function findNode22() {
  for (const candidate of [process.execPath, cachedNode]) {
    if (existsSync(candidate) && isSupportedNode(candidate)) return candidate;
  }
  console.log('Node local incompatível com Angular 22; preparando Node 22.22.3 isolado em', cachedNodeDir);
  mkdirSync(cachedNodeDir, { recursive: true });
  execFileSync('npm', ['install', '--prefix', cachedNodeDir, '--no-save', '--no-audit', '--no-fund', 'node@22.22.3'], { stdio: 'inherit' });
  if (!isSupportedNode(cachedNode)) throw new Error('Não foi possível preparar Node 22.22.3 para o build.');
  return cachedNode;
}

const nodeBinary = findNode22();
const nodeEnv = { ...process.env, PATH: `${dirname(nodeBinary)}:${process.env.PATH || ''}` };

function runNg(cwd) {
  execFileSync(nodeBinary, [join(cwd, 'node_modules/@angular/cli/bin/ng.js'), 'build'], {
    cwd,
    env: nodeEnv,
    stdio: 'inherit'
  });
}

function locateBrowserDist(cwd) {
  const candidates = [join(cwd, 'dist/futebas/browser'), join(cwd, 'dist/browser'), join(cwd, 'dist')];
  const found = candidates.find(path => existsSync(join(path, 'index.html')));
  if (!found) throw new Error('Build Angular concluído, mas index.html não foi encontrado em dist/.');
  return found;
}

// O mount drive9 de /mnt/agents interfere no resolvedor de diretórios do esbuild.
// Fora desse mount (máquina do usuário/CI comum), usa o build Angular direto.
if (root.startsWith('/mnt/agents/')) {
  rmSync(stage, { recursive: true, force: true });
  mkdirSync(stage, { recursive: true });
  for (const item of ['src', 'public', 'angular.json', 'ngsw-config.json', 'package.json', 'package-lock.json', 'tsconfig.json', 'tsconfig.app.json', 'tsconfig.spec.json']) {
    cpSync(join(root, item), join(stage, item), { recursive: true });
  }
  execFileSync('npm', ['ci', '--no-audit', '--no-fund'], { cwd: stage, env: nodeEnv, stdio: 'inherit' });
  runNg(stage);
  const sourceDist = locateBrowserDist(stage);
  const targetDist = join(root, 'dist');
  rmSync(targetDist, { recursive: true, force: true });
  mkdirSync(targetDist, { recursive: true });
  cpSync(sourceDist, targetDist, { recursive: true });
  console.log('Build Angular 22 PWA sincronizado para dist/index.html.');
} else {
  runNg(root);
  const browserDist = locateBrowserDist(root);
  if (browserDist !== join(root, 'dist')) cpSync(browserDist, join(root, 'dist'), { recursive: true });
}
