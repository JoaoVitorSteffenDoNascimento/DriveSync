#!/usr/bin/env node
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(__dirname, '../..');

const REQUIRED_GOVERNANCE_FILES = [
  'README.md',
  'AGENTS.md',
  'docs/requirements/SRS.md',
  'docs/architecture/ADRs.md',
  'docs/testing/MULTIPLATFORM_QA.md',
];

function fail(message) {
  console.error(`[check-standards] ERRO: ${message}`);
  process.exit(1);
}

function checkFormat() {
  const gofmtRes = spawnSync('gofmt', ['-l', 'apps/engine'], {
    cwd: REPO_ROOT,
    encoding: 'utf8',
  });
  if (gofmtRes.error) {
    fail(`falha ao executar gofmt: ${gofmtRes.error.message}`);
  }
  if (gofmtRes.status !== 0) {
    fail(`gofmt retornou código ${gofmtRes.status}: ${gofmtRes.stderr || ''}`);
  }
  const unformattedGo = (gofmtRes.stdout || '')
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean);
  if (unformattedGo.length > 0) {
    console.error('[check-standards] Arquivos Go fora do padrão gofmt:');
    for (const file of unformattedGo) {
      console.error(`  - ${file}`);
    }
    process.exit(1);
  }

  const eolRes = spawnSync('git', ['ls-files', '--eol'], {
    cwd: REPO_ROOT,
    encoding: 'utf8',
  });
  if (eolRes.error) {
    fail(`falha ao executar git ls-files --eol: ${eolRes.error.message}`);
  }
  if (eolRes.status !== 0) {
    fail(`git ls-files --eol retornou código ${eolRes.status}: ${eolRes.stderr || ''}`);
  }

  const badEol = [];
  for (const line of (eolRes.stdout || '').split(/\r?\n/)) {
    if (!line.trim()) continue;
    const tabIdx = line.indexOf('\t');
    if (tabIdx === -1) continue;
    const meta = line.slice(0, tabIdx);
    const filePath = line.slice(tabIdx + 1).trim();
    const indexCol = meta.trim().split(/\s+/)[0] || '';
    if (indexCol === 'i/crlf' || indexCol === 'i/mixed') {
      badEol.push(`${filePath} (${indexCol})`);
    }
  }
  if (badEol.length > 0) {
    console.error('[check-standards] Arquivos com CRLF/mixed detectados no índice Git:');
    for (const entry of badEol) {
      console.error(`  - ${entry}`);
    }
    process.exit(1);
  }

  console.log('[check-standards] --format OK (gofmt + EOL LF no índice Git).');
}

function collectMarkdownFiles(dirPath, results = []) {
  if (!fs.existsSync(dirPath)) return results;
  for (const entry of fs.readdirSync(dirPath, { withFileTypes: true })) {
    const full = path.join(dirPath, entry.name);
    if (entry.isDirectory()) {
      collectMarkdownFiles(full, results);
    } else if (entry.isFile() && entry.name.endsWith('.md')) {
      results.push(full);
    }
  }
  return results;
}

function stripCodeBlocks(markdown) {
  const withoutFenced = markdown.replace(/```[\s\S]*?```/g, '');
  return withoutFenced.replace(/`[^`\r\n]*`/g, '');
}

function githubSlug(heading) {
  return heading
    .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replace(/<[^>]+>/g, '')
    .replace(/[*_~`]/g, '')
    .trim()
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\p{M} _-]/gu, '')
    .replace(/ /g, '-');
}

function collectAnchors(rawMarkdown) {
  const withoutFenced = rawMarkdown.replace(/```[\s\S]*?```/g, '');
  const anchors = new Set();
  const counts = new Map();

  for (const line of withoutFenced.split(/\r?\n/)) {
    const m = /^#{1,6}\s+(.+?)\s*#*\s*$/.exec(line);
    if (m) {
      const base = githubSlug(m[1]);
      if (base) {
        const count = counts.get(base) || 0;
        const slug = count === 0 ? base : `${base}-${count}`;
        counts.set(base, count + 1);
        anchors.add(slug);
      }
    }
  }

  // Suporta também âncoras HTML explícitas (<a id="..."> ou <h1 id="...">)
  const idRegex = /\bid\s*=\s*["']([^"']+)["']/g;
  let idMatch;
  while ((idMatch = idRegex.exec(withoutFenced)) !== null) {
    anchors.add(idMatch[1].toLowerCase());
  }

  return anchors;
}

function checkDocs() {
  const missingGovernance = REQUIRED_GOVERNANCE_FILES.filter(
    (rel) => !fs.existsSync(path.join(REPO_ROOT, rel)),
  );
  if (missingGovernance.length > 0) {
    fail(`artefatos obrigatórios ausentes: ${missingGovernance.join(', ')}`);
  }

  const mdFiles = [
    path.join(REPO_ROOT, 'README.md'),
    path.join(REPO_ROOT, 'AGENTS.md'),
    ...collectMarkdownFiles(path.join(REPO_ROOT, 'docs')),
  ];

  const anchorsCache = new Map();
  const getAnchors = (filePath) => {
    const key = path.resolve(filePath);
    if (!anchorsCache.has(key)) {
      anchorsCache.set(key, collectAnchors(fs.readFileSync(key, 'utf8')));
    }
    return anchorsCache.get(key);
  };

  for (const mdFile of mdFiles) {
    getAnchors(mdFile);
  }

  const brokenLinks = [];
  const linkRegex = /\[[^\]]*\]\(([^)]+)\)/g;
  const htmlImgRegex = /<img\b[^>]*\bsrc\s*=\s*["']([^"']+)["'][^>]*>/gi;
  const htmlHrefRegex = /<a\b[^>]*\bhref\s*=\s*["']([^"']+)["'][^>]*>/gi;

  const validateTarget = (sourceFile, rawTarget) => {
    let target = rawTarget.trim();
    if (!target) return;
    if (target.startsWith('<') && target.endsWith('>')) {
      target = target.slice(1, -1).trim();
    }
    const spaceIdx = target.search(/\s+"/);
    if (spaceIdx !== -1) {
      target = target.slice(0, spaceIdx).trim();
    }
    if (/^(https?:|mailto:|file:|data:)/i.test(target)) {
      return;
    }

    const relFromRoot = path.relative(REPO_ROOT, sourceFile);
    if (target.startsWith('#')) {
      const slug = decodeURIComponent(target.slice(1)).toLowerCase();
      if (slug && !getAnchors(sourceFile).has(slug)) {
        brokenLinks.push(`${relFromRoot} -> ${target} (âncora ausente)`);
      }
      return;
    }

    const hashIdx = target.indexOf('#');
    const filePart = hashIdx === -1 ? target : target.slice(0, hashIdx);
    const anchorPart = hashIdx === -1 ? '' : decodeURIComponent(target.slice(hashIdx + 1)).toLowerCase();
    if (!filePart) return;

    const resolved = path.resolve(path.dirname(sourceFile), filePart);
    if (!fs.existsSync(resolved)) {
      brokenLinks.push(`${relFromRoot} -> ${target}`);
      return;
    }
    if (anchorPart && resolved.endsWith('.md') && fs.statSync(resolved).isFile()) {
      if (!getAnchors(resolved).has(anchorPart)) {
        brokenLinks.push(`${relFromRoot} -> ${target} (âncora #${anchorPart} ausente em ${path.relative(REPO_ROOT, resolved)})`);
      }
    }
  };

  for (const mdFile of mdFiles) {
    const raw = fs.readFileSync(mdFile, 'utf8');
    const clean = stripCodeBlocks(raw);
    let match;
    while ((match = linkRegex.exec(clean)) !== null) {
      validateTarget(mdFile, match[1]);
    }
    while ((match = htmlImgRegex.exec(clean)) !== null) {
      validateTarget(mdFile, match[1]);
    }
    while ((match = htmlHrefRegex.exec(clean)) !== null) {
      validateTarget(mdFile, match[1]);
    }
  }

  if (brokenLinks.length > 0) {
    console.error('[check-standards] Links, âncoras ou imagens Markdown quebradas encontradas:');
    for (const item of brokenLinks) {
      console.error(`  - ${item}`);
    }
    process.exit(1);
  }

  console.log(`[check-standards] --docs OK (${mdFiles.length} arquivos Markdown verificados, 0 links/âncoras/imagens quebradas).`);
}

function checkVet() {
  const webuiDist = path.join(REPO_ROOT, 'apps', 'engine', 'internal', 'api', 'webui', 'dist');
  if (!fs.existsSync(webuiDist)) {
    fail(
      'apps/engine/internal/api/webui/dist não encontrado. Execute "npm run build" e sincronize webui/dist (via packaging/scripts/build-engine.sh) antes de rodar go vet.',
    );
  }

  const vetRes = spawnSync('go', ['vet', './...'], {
    cwd: path.join(REPO_ROOT, 'apps', 'engine'),
    encoding: 'utf8',
  });
  if (vetRes.error) {
    fail(`falha ao executar go vet: ${vetRes.error.message}`);
  }
  if (vetRes.status !== 0) {
    console.error(vetRes.stdout || '');
    console.error(vetRes.stderr || '');
    fail(`go vet ./... falhou com código ${vetRes.status}`);
  }
  console.log('[check-standards] --vet OK (go vet ./...).');
}

const flag = process.argv[2] || '--all';
if (flag === '--format') {
  checkFormat();
} else if (flag === '--docs') {
  checkDocs();
} else if (flag === '--vet') {
  checkVet();
} else if (flag === '--all') {
  checkFormat();
  checkDocs();
  checkVet();
} else {
  console.error('Uso: node packaging/scripts/check-standards.mjs <--format | --docs | --vet | --all>');
  process.exit(1);
}
