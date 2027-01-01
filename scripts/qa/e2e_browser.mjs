#!/usr/bin/env node
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import { chromium } from '/tmp/futebas-e2e/node_modules/playwright-core/index.mjs';

function argValue(flag, fallback) {
  const i = process.argv.indexOf(flag);
  return i >= 0 && process.argv[i + 1] ? process.argv[i + 1] : fallback;
}

const BASE_URL = (argValue('--base-url', 'http://127.0.0.1:4200')).replace(/\/$/, '');
const API_BASE = (argValue('--api-base-url', BASE_URL)).replace(/\/$/, '');
const OUT = argValue('--out', '/tmp/futebas-e2e/results.json');
const ARTIFACTS = argValue('--artifacts-dir', '/tmp/futebas-e2e-artifacts');
const EXE = argValue('--executable-path', '');
const PASSWORD = 'SenhaForte!123';
const TZ = 'America/Bahia';

fs.mkdirSync(path.dirname(OUT), { recursive: true });
fs.mkdirSync(ARTIFACTS, { recursive: true });

const candidates = [
  path.join(os.homedir(), '.cache/ms-playwright/chromium_headless_shell-1260/chrome-headless-shell-linux64/chrome-headless-shell'),
  path.join(os.homedir(), '.cache/ms-playwright/chromium-1260/chrome-linux64/chrome'),
];
const executablePath = EXE || candidates.find((p) => fs.existsSync(p));
if (!executablePath || !fs.existsSync(executablePath)) {
  console.error('Chromium executavel nao encontrado:', executablePath);
  process.exit(2);
}

const checks = [];
const consoleErrors = [];
const expectedConsoleErrors = [];
let intentionalGraceUntil = 0;
const pageErrors = [];
const httpErrors = [];
const expectedHttpErrors = [];
let intentionalAuthHttp = false;
let shotSeq = 0;

function sleep(ms) { return new Promise((r) => setTimeout(r, ms)); }
function exactRe(s) { return new RegExp(`^${s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`); }

async function shot(page, name) {
  shotSeq += 1;
  const file = path.join(ARTIFACTS, `${String(shotSeq).padStart(2, '0')}-${name}.png`);
  try {
    await page.screenshot({ path: file, fullPage: true, timeout: 20000 });
    return file;
  } catch (e) {
    return `screenshot_error: ${String(e)}`;
  }
}

function persistCheckpoint() {
  const summary = { total: checks.length, passed: 0, bug_reproduced: 0, failed: 0, skipped: 0 };
  for (const c of checks) summary[c.status] = (summary[c.status] || 0) + 1;
  fs.writeFileSync(OUT, JSON.stringify({ suite: 'e2e_browser', baseUrl: BASE_URL, status: summary.failed ? 'failed' : 'passed', partial: true, summary, checks,
    networkAndConsole: { consoleErrorCount: consoleErrors.length, consoleErrors, expectedConsoleErrorCount: expectedConsoleErrors.length, expectedConsoleErrors,
      pageErrorCount: pageErrors.length, pageErrors, unexpectedHttpErrorCount: httpErrors.length, httpErrors, expectedAuthHttpErrorCount: expectedHttpErrors.length, expectedHttpErrors } }, null, 2) + '\n');
}

process.on('unhandledRejection', (err) => {
  pageErrors.push({ page: 'process-unhandledRejection', error: String(err), stack: String(err?.stack || '').slice(0, 600) });
  console.error('[e2e] UNHANDLED_REJECTION capturado (nao derruba suite):', err?.stack || err);
});

function record(story, checkName, status, expected, actual, evidence, screenshot) {
  const item = { story, check: checkName, status, expected, actual, evidence, screenshot: screenshot || null };
  checks.push(item);
  console.log(`[e2e] ${status.padEnd(15)} ${story} :: ${checkName}`);
  try { persistCheckpoint(); } catch (e) { console.error('checkpoint erro', e); }
}


async function closeOverlays(page) {
  try {
    const closePairs = [
      ['app-task-payment-modal [role="dialog"]', 'app-task-payment-modal button[aria-label="Fechar modal"]'],
      ['.draw-modal', '.draw-modal-header button'],
      ['app-jogo-avulsos [role="dialog"]', 'app-jogo-avulsos .actions-row button.btn-outline'],
    ];
    for (const [box, btn] of closePairs) {
      const b = page.locator(btn).first();
      if (await page.locator(box).isVisible().catch(() => false) && await b.isVisible().catch(() => false)) {
        await b.click({ timeout: 2000 }).catch(() => {});
      }
    }
  } catch {}
}

async function runCase(story, checkName, page, expected, fn) {
  let screenshot = null;
  try {
    await closeOverlays(page);
    const result = await fn();
    screenshot = await shot(page, `${story}-${checkName}`.replace(/[^a-zA-Z0-9_-]/g, '_').slice(0, 80));
    record(story, checkName, result.status || (result.ok ? 'passed' : 'bug_reproduced'), expected, result.actual, result.evidence || {}, screenshot);
  } catch (e) {
    await closeOverlays(page);
    console.log(`[e2e] EXCEPTION em ${story} :: ${checkName}: ${e.stack || e}`);
    try { screenshot = await shot(page, `error-${story}-${shotSeq}`); } catch {}
    record(story, checkName, 'failed', expected, { error: `${e.name}: ${e.message}` }, { stack: String(e.stack || '').split('\n').slice(0, 12).join('\n') }, screenshot);
  }
}

async function api(method, urlPath, body, token) {
  const headers = { Accept: 'application/json' };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  if (token) headers.Authorization = `Bearer ${token}`;
  const res = await fetch(API_BASE + urlPath, {
    method, headers, body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  const text = await res.text();
  let data = null;
  try { data = text ? JSON.parse(text) : null; } catch { data = text; }
  return { status: res.status, body: data };
}

async function registerApi(localName) {
  const email = `${localName}.${Date.now()}.${Math.floor(Math.random() * 9999)}@example.com`;
  const r = await api('POST', '/auth/email/register', { email, password: PASSWORD, name: localName });
  if (r.status !== 200 || !r.body?.accessToken) throw new Error(`registerApi falhou: ${r.status} ${JSON.stringify(r.body)}`);
  return { ...r.body, email };
}

function decodeJwt(token) {
  return JSON.parse(Buffer.from(token.split('.')[1], 'base64url').toString('utf8'));
}

async function pageTokens(page) {
  return page.evaluate(() => JSON.parse(localStorage.getItem('futebas.auth.tokens.v1') || 'null'));
}

async function pageApi(page, method, urlPath, body) {
  const t = await pageTokens(page);
  return api(method, urlPath, body, t?.accessToken);
}

async function makeContext(browser) {
  const context = await browser.newContext({ viewport: { width: 1280, height: 900 }, timezoneId: TZ, locale: 'pt-BR' });
  await context.route('https://accounts.google.com/gsi/client**', (route) => route.fulfill({
    status: 200,
    contentType: 'application/javascript',
    body: 'window.google={accounts:{id:{initialize:function(){},renderButton:function(){}}}};',
  }));
  return context;
}

function watchPage(page, tag) {
  page.on('console', (msg) => {
    if (msg.type() === 'error') {
      const entry = { page: tag, text: msg.text(), url: page.url() };
      if (msg.text().includes('status of 401') && (intentionalAuthHttp || Date.now() < intentionalGraceUntil)) expectedConsoleErrors.push(entry);
      else consoleErrors.push(entry);
    }
  });
  page.on('pageerror', (err) => pageErrors.push({ page: tag, error: String(err), stack: String(err.stack || '').slice(0, 500) }));
  page.on('response', (res) => {
    const status = res.status();
    if (status >= 400) {
      const entry = { page: tag, status, method: res.request().method(), url: res.url() };
      if (intentionalAuthHttp && status === 401) expectedHttpErrors.push(entry);
      else httpErrors.push(entry);
    }
  });
}

async function waitAppReady(page) {
  await page.goto(BASE_URL + '/', { waitUntil: 'domcontentloaded', timeout: 60000 });
  await sleep(1400);
  await page.locator('app-login, .mvp-shell, app-onboarding, .shell-status').first().waitFor({ state: 'visible', timeout: 60000 });
}

async function uiRegister(page, name, email) {
  await waitAppReady(page);
  await page.locator('button.btn-link').filter({ hasText: 'Não tem conta? Cadastre-se' }).click();
  await page.locator('#login-name').waitFor({ state: 'visible' });
  await page.fill('#login-name', name);
  await page.fill('#login-email', email);
  await page.fill('#login-password', PASSWORD);
  await page.locator('form.login-form button[type="submit"]').click();
  await page.locator('.mvp-shell, .onboarding-shell, app-onboarding').first().waitFor({ state: 'visible', timeout: 30000 });
  await sleep(400);
}

async function uiLogin(page, email) {
  await waitAppReady(page);
  await page.fill('#login-email', email);
  await page.fill('#login-password', PASSWORD);
  await page.locator('form.login-form button[type="submit"]').click();
  await page.locator('.mvp-shell, app-onboarding, .shell-status').first().waitFor({ state: 'visible', timeout: 30000 });
  await sleep(500);
}

async function clickSubtab(page, label) {
  const btn = page.locator('nav.home-subtabs button').filter({ hasText: exactRe(label) }).first();
  await btn.waitFor({ state: 'visible', timeout: 15000 });
  await btn.click();
  await sleep(350);
}

async function selectTeamByName(page, teamName) {
  const current = (await page.locator('.racha-switcher-name').textContent().catch(() => ''))?.trim();
  if (current !== teamName) {
    await page.locator('.racha-switcher-btn').click();
    const opt = page.locator('.racha-option').filter({ hasText: teamName }).first();
    await opt.waitFor({ state: 'visible', timeout: 10000 });
    await opt.click();
    await sleep(500);
  }
}

async function findMemberRow(page, memberName) {
  await clickSubtab(page, 'Racha');
  await page.locator('.members-list').first().waitFor({ state: 'visible', timeout: 15000 });
  for (let guard = 0; guard < 15; guard++) {
    const prev = page.locator('button[aria-label="Página anterior"]');
    if (await prev.count() && await prev.isEnabled()) {
      await prev.click();
      await sleep(120);
    } else break;
  }
  for (let p = 0; p < 20; p++) {
    const rows = page.locator('ul.members-list li');
    const count = await rows.count();
    for (let i = 0; i < count; i++) {
      const s = rows.nth(i).locator('.member-name-row strong').first();
      if (await s.count() && (await s.innerText()).trim() === memberName) return rows.nth(i);
    }
    const next = page.locator('button[aria-label="Próxima página"]');
    if (!(await next.count()) || !(await next.isEnabled())) break;
    await next.click();
    await sleep(180);
  }
  return null;
}

function nextWeekdayOccurrences(weekdayLabel, hour = 20, minute = 0) {
  const map = { domingo: 0, 'segunda-feira': 1, 'terça-feira': 2, 'quarta-feira': 3, 'quinta-feira': 4, 'sexta-feira': 5, sábado: 6, sabado: 6 };
  const targetWd = map[weekdayLabel];
  const fmt = new Intl.DateTimeFormat('en-US', { timeZone: TZ, year: 'numeric', month: '2-digit', day: '2-digit' });
  const parts = Object.fromEntries(fmt.formatToParts(new Date()).filter((x) => x.type !== 'literal').map((x) => [x.type, Number(x.value)]));
  const baseUtc = Date.UTC(parts.year, parts.month - 1, parts.day, hour + 3, minute, 0, 0);
  const out = [];
  for (let off = 0; out.length < 3 && off < 30; off++) {
    const d = new Date(baseUtc + off * 86400000);
    if (d.getUTCDay() === targetWd && d.getTime() > Date.now()) out.push(d);
  }
  return out;
}

const wdLabels = ['domingo', 'segunda-feira', 'terça-feira', 'quarta-feira', 'quinta-feira', 'sexta-feira', 'sábado'];
const nowBahiaWeekday = Number(new Intl.DateTimeFormat('en-US', { timeZone: TZ, weekday: 'short' }).formatToParts(new Date()).length ? ({ Sun: 0, Mon: 1, Tue: 2, Wed: 3, Thu: 4, Fri: 5, Sat: 6 })[new Intl.DateTimeFormat('en-US', { timeZone: TZ, weekday: 'short' }).format(new Date())] : 0);
const teamWeekdayLabel = wdLabels[(nowBahiaWeekday + 4) % 7];

async function main() {
  const startedAt = Date.now();
  const browser = await chromium.launch({ executablePath, headless: true, args: ['--no-sandbox'] });
  const suffix = `${Date.now()}${Math.floor(Math.random() * 1000)}`;
  const ctxPres = await makeContext(browser);
  const page = await ctxPres.newPage();
  watchPage(page, 'presidente');
  page.setDefaultTimeout(15000);
  const presEmail = `guilherme.e2e.${suffix}@example.com`;
  let T1 = null;
  let teamMonthlyName = `Racha Mensal UI ${suffix.slice(-6)}`;
  let monthlyInvite = null;
  let presNameDisplayed = null;
  let presUserId = null;
  let presExtId = null;
  let plainMember = null;
    let plain2Name = null;
  let treasurerUser = null;
  const workNotes = { rolePromotionSetupNote: 'Tesoureira principal promovida via API para setup; promoção por UI testada em caso dedicado A2.' };

  try {
    await uiRegister(page, 'Guilherme Teste', presEmail);
    await runCase('C2', 'Cadastro pela UI autentica e inicia sessão sem onboarding bloquear criação', page,
      { authenticated: true, nameSent: 'Guilherme Teste' }, async () => {
        const tok = await pageTokens(page);
        const claims = decodeJwt(tok.accessToken);
        presUserId = claims.sub;
        if (await page.locator('.mvp-onboarding-skip').count()) {
          await page.locator('.mvp-onboarding-skip').click();
        } else if (await page.locator('app-onboarding').count()) {
          await page.locator('app-onboarding').waitFor({ state: 'detached', timeout: 10000 });
        }
        await page.locator('#team-name').waitFor({ state: 'visible', timeout: 20000 });
        const authMe = await pageApi(page, 'GET', '/auth/me');
        const bodyText = await page.locator('body').innerText();
        return { ok: !!tok.accessToken && authMe.status === 200,
          actual: { authenticated: true, tokenName: tok ? claims.name : null, backendUserName: authMe.body?.name, bodySnippet: bodyText.slice(0, 180) },
          evidence: { userFromRegisterMe: authMe.body, note: 'Templates não renderizam auth.user().name diretamente; após criar racha o nome aparece na linha de membro (users.name).' } };
      });

    await runCase('FUT-22', 'Access token emitido na sessão browser tem TTL de 3600s', page,
      { expMinusIat: 3600, expiresInApi: 3600 }, async () => {
        const tok = await pageTokens(page);
        const c = decodeJwt(tok.accessToken);
        return { ok: c.exp - c.iat === 3600, actual: { expMinusIat: c.exp - c.iat }, evidence: { iss: c.iss, aud: c.aud, type: c.type } };
      });

    // Criação de racha mensal pela UI + P3-04 + C1
    let createPostBody = null;
    page.on('request', (req) => {
      if (req.method() === 'POST' && req.url().endsWith('/api/teams')) {
        try { createPostBody = req.postDataJSON(); } catch {}
      }
    });
    await page.locator('#team-payment-frequency').selectOption('mensal');
    await page.fill('#team-name', teamMonthlyName);
    const dueError = page.locator('#team-payment-due-day + p.field-error');
    // FUT-44 ampliou a faixa valida de paymentDueDay para 1..31; usar 32 para testar erro de validacao.
    await page.fill('#team-payment-due-day', '32');
    await sleep(150);
    const errorBeforeBlur = await dueError.count() > 0 && await dueError.isVisible().catch(() => false);
    await page.locator('#team-payment-due-day').press('Tab');
    await sleep(200);
    const errorAfterBlur = await dueError.isVisible().catch(() => false);
    const errorText = errorAfterBlur ? await dueError.innerText() : '';
    let postsBeforeInvalidSubmit = 0;
    const countPosts = (req) => { if (req.method() === 'POST' && req.url().endsWith('/api/teams')) postsBeforeInvalidSubmit++; };
    page.on('request', countPosts);
    await page.fill('#team-payment-due-day', '0');
    await page.locator('app-create-racha-form button[type="submit"]').click();
    await sleep(400);
    const errorAfterInvalidSubmit = await dueError.isVisible().catch(() => false);
    page.off('request', countPosts);
    await page.fill('#team-payment-due-day', '10');
    await page.locator('#team-payment-due-day').press('Tab');

    await page.selectOption('#team-weekday', teamWeekdayLabel);
    await page.fill('#team-start-time', '20:00');
    await page.fill('#team-venue', 'Arena Central UI QA');
    await page.fill('#team-rent', '800,00');
    await page.fill('#team-avulso-amount', '25,50');
    const avulsoLabel = (await page.locator('label[for="team-avulso-amount"]').innerText()).trim();
    const avulsoInputValue = await page.inputValue('#team-avulso-amount');
    const rentInputValue = await page.inputValue('#team-rent');

    // FUT-44 (mergeado no L2): inputs mensais existem e memberMonthlyFee default '0,00' bloqueia submit.
    // Shim de rota so permanece como fallback caso o input nao exista no DOM.
    const hasMonthlyFeeInput = (await page.locator('#team-member-monthly-fee').count()) > 0;
    if (hasMonthlyFeeInput) {
      await page.fill('#team-member-monthly-fee', '160,00');
      await page.fill('#team-expected-members', '5');
      await page.locator('#team-expected-members').press('Tab');
      await sleep(150);
    } else {
      await page.route('**/api/teams', async (route) => {
        const req = route.request();
        if (req.method() === 'POST') {
          const body = req.postDataJSON() || {};
          await route.continue({ postData: JSON.stringify({ ...body, memberMonthlyFeeCents: 16000, expectedMembers: 5 }) });
        } else {
          await route.continue();
        }
      });
    }
    const [createResp] = await Promise.all([
      page.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith('/api/teams'), { timeout: 20000 }),
      page.locator('app-create-racha-form button[type="submit"]').click(),
    ]);
    if (!hasMonthlyFeeInput) await page.unroute('**/api/teams');
    const createdTeam = await createResp.json();
    T1 = createdTeam.id;
    monthlyInvite = createdTeam.inviteCode;
    await page.locator('.summary-panel').waitFor({ state: 'visible', timeout: 20000 });
    await sleep(700);

    record('P3-04', 'paymentDueDay inválido só mostra erro após touched/submit e submit inválido não envia POST',
      (!errorBeforeBlur && errorAfterBlur && errorAfterInvalidSubmit && postsBeforeInvalidSubmit === 0) ? 'passed' : 'bug_reproduced',
      { beforeBlurError: false, afterBlurError: true, afterInvalidSubmitError: true, invalidSubmitPosts: 0 },
      { beforeBlurError: errorBeforeBlur, afterBlurError: errorAfterBlur, errorText, afterInvalidSubmitError: errorAfterInvalidSubmit, invalidSubmitPosts: postsBeforeInvalidSubmit },
      { finalDueDaySent: createPostBody?.paymentDueDay }, await shot(page, 'p3-04-due-day'));

    record('C1', 'Valor de avulso em reais é enviado em centavos junto com aluguel mensal R$ 800,00',
      (createPostBody?.valorAvulsoCents === 2550 && createPostBody?.rentAmountCents === 80000 && createPostBody?.paymentFrequency === 'mensal' && createPostBody?.paymentDueDay === 10 && createdTeam?.valorAvulsoCents === 2550) ? 'passed' : 'bug_reproduced',
      { valorAvulsoCents: 2550, rentAmountCents: 80000, paymentFrequency: 'mensal', paymentDueDay: 10, labelHasBrl: true },
      { requestPayload: createPostBody, responseValorAvulsoCents: createdTeam?.valorAvulsoCents, avulsoLabel, avulsoInputValue, rentInputValue },
      { inputFormatNote: 'Spec FUT-33 proíbe máscara de deslocamento; formatação BRL é label (R$) + parser pt-BR, não máscara automática ao digitar.' },
      await shot(page, 'c1-create-monthly'));

    // Nome exibido no resumo (linha de membro do presidente)
    await runCase('C2', 'Nome do presidente exibido no app após registro como "Guilherme Teste"', page,
      'Guilherme Teste', async () => {
        const membersR = await pageApi(page, 'GET', `/api/teams/${T1}/members`);
        const me = membersR.body?.members?.find((x) => x.userId === presUserId);
        presNameDisplayed = me?.name || decodeJwt((await pageTokens(page)).accessToken).name;
        const row = await findMemberRow(page, presNameDisplayed);
        const rowText = row ? (await row.innerText()).replace(/\s+/g, ' ') : null;
        return { ok: presNameDisplayed === 'Guilherme Teste' && !!row, actual: { displayedName: presNameDisplayed, rowText, expectedName: 'Guilherme Teste' },
          evidence: { apiUserName: me?.name, emailPrefix: presEmail.split('@')[0], teamInputName: 'Guilherme Teste', templateEvidence: 'users.name vem de strings.Split(email,"@")[0] no register' } };
      });

    // Preparar usuários adicionais via API e promover tesoureira via PATCH (contorno explícito)
    const presAccess = (await pageTokens(page)).accessToken;
    plainMember = await registerApi('qa.ui.membro');
    await api('POST', '/api/teams/join', { inviteCode: monthlyInvite }, plainMember.accessToken);
    const plain2 = await registerApi('qa.ui.membro2');
    plain2Name = plain2.user.name;
    await api('POST', '/api/teams/join', { inviteCode: monthlyInvite }, plain2.accessToken);
    treasurerUser = await registerApi('qa.ui.tesoureira');
    await api('POST', '/api/teams/join', { inviteCode: monthlyInvite }, treasurerUser.accessToken);
    const promote = await api('PATCH', `/api/teams/${T1}/members/${treasurerUser.user.id}/role`, { role: 'tesoureira' }, presAccess);
    const membersAfter = await api('GET', `/api/teams/${T1}/members`, undefined, presAccess);
    presNameDisplayed = membersAfter.body.members.find((x) => x.userId === presUserId)?.name || presNameDisplayed;

    await page.reload({ waitUntil: 'domcontentloaded' });
    await page.locator('.summary-panel').waitFor({ state: 'visible', timeout: 45000 });
    await sleep(800);

    // FUT-20 / B1 limpeza mensal e rename
    await clickSubtab(page, 'Jogos');
    await page.locator('app-proximos-jogos').waitFor({ state: 'visible', timeout: 15000 });
    await page.locator('app-proximos-jogos .game-card').first().waitFor({ state: 'visible', timeout: 20000 });
    const bodyMonthlyJogos = await page.locator('body').innerText();
    const subtabLabels = await page.locator('nav.home-subtabs button').allInnerTexts();
    const enGamesApi = await pageApi(page, 'POST', `/api/teams/${T1}/games/ensure-next`, {});
    record('FUT-20', 'Aba renomeada para Jogos e seções legadas ausentes no mensal',
      (subtabLabels.includes('Jogos') && !subtabLabels.includes('Jogo') && !bodyMonthlyJogos.includes('Primeira vez jogando com a gente') && !bodyMonthlyJogos.includes('Criar jogo da semana')) ? 'passed' : 'bug_reproduced',
      { tabsHasJogos: true, exactJogoAbsent: true, noPrimeiraVezPhrase: true, noCriarJogoSemanaInMonthly: true },
      { subtabLabels, hasPrimeiraVez: bodyMonthlyJogos.includes('Primeira vez jogando com a gente'), hasCriarJogoSemana: bodyMonthlyJogos.includes('Criar jogo da semana') },
      {}, await shot(page, 'fut20-mensal-limpeza'));
    record('B1', 'Label visível da sub-aba é Jogos (plural) e conteúdo é Próximos jogos',
      (subtabLabels.includes('Jogos') && (await page.locator('#proximos-jogos-title').innerText()) === 'Próximos jogos') ? 'passed' : 'bug_reproduced',
      { tab: 'Jogos', heading: 'Próximos jogos' }, { tabs: subtabLabels, heading: await page.locator('#proximos-jogos-title').innerText() },
      { internalHomeSubTabKeptJogo: true }, await shot(page, 'b1-rename-jogos'));

    await clickSubtab(page, 'Racha');
    await page.locator('.summary-panel').waitFor({ state: 'visible', timeout: 15000 });

    // FUT-21 ícones cobrar/copiar lado a lado
    await runCase('FUT-21', 'Ícones Lucide HandCoins e Copy lado a lado (HandCoins -> Copy) em linha PENDING', page,
      { handLeftOfCopy: true, sameRow: true, visibleForPending: true }, async () => {
        const pendingRows = page.locator('ul.members-list li').filter({ has: page.locator('app-charge-button') });
        const cnt = await pendingRows.count();
        if (!cnt) return { ok: false, actual: { pendingRowsWithChargeButton: 0 }, evidence: {} };
        const row = pendingRows.first();
        const cb = row.locator('button[aria-label^="Cobrar pagamento de"]').first();
        const cp = row.locator('button[aria-label^="Copiar mensagem de cobrança de"]').first();
        const sb1 = await cb.locator('svg').boundingBox();
        const sb2 = await cp.locator('svg').boundingBox();
        const html1 = await cb.innerHTML();
        const html2 = await cp.innerHTML();
        const attrs = await row.locator('app-charge-button svg').evaluateAll((els) => els.map((e) => ({ names: e.getAttributeNames(), cls: e.getAttribute('class'), outer: e.outerHTML.slice(0, 180) })));
        const ok = sb1 && sb2 && sb1.x < sb2.x && Math.abs(sb1.y - sb2.y) < 4 && html1.includes('svg') && html2.includes('svg');
        return { ok: !!ok, actual: { handBox: sb1, copyBox: sb2, handLeftOfCopy: !!(sb1 && sb2 && sb1.x < sb2.x), sameRow: !!(sb1 && sb2 && Math.abs(sb1.y - sb2.y) < 4) },
          evidence: { rowText: (await row.innerText()).replace(/\s+/g, ' '), svgs: attrs, buttonTexts: [await cb.innerText(), await cp.innerText()] } };
      });

    // FUT-28/34: Detalhe colapsável, adicionar externo e bola membro/externo persistente
    await runCase('A2', 'Section "Detalhe do racha" (FUT-28) colapsa e expande', page,
      { initialExpanded: 'false', afterOpenExpanded: 'true', bodyVisibleAfterOpen: true, afterCloseExpanded: 'false' }, async () => {
        const toggle = page.locator('.detail-toggle');
        await toggle.scrollIntoViewIfNeeded();
        const initial = await toggle.getAttribute('aria-expanded');
        if (initial !== 'false') await toggle.click();
        const start = await toggle.getAttribute('aria-expanded');
        await toggle.click();
        await page.locator('#racha-detail-body').waitFor({ state: 'visible' });
        const afterOpen = await toggle.getAttribute('aria-expanded');
        await toggle.click();
        const afterClose = await toggle.getAttribute('aria-expanded');
        return { ok: start === 'false' && afterOpen === 'true' && afterClose === 'false',
          actual: { initial: start, afterOpenExpanded: afterOpen, afterCloseExpanded: afterClose }, evidence: { ariaControls: await toggle.getAttribute('aria-controls') } };
      });

    await runCase('A3', 'Adicionar externo pela UI (FUT-34/FUT-40) mostra linha no resumo com mensalidade individual fixa', page,
      { externalCreated: 201, appearsInSummaryRow: true, participantCountIncreased: true, uiBaseLabelUpdated: true }, async () => {
        const before = (await pageApi(page, 'GET', `/api/teams/${T1}/monthly-fees`)).body;
        const toggle = page.locator('.detail-toggle');
        if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click();
        await page.locator('#external-nickname').waitFor({ state: 'visible' });
        const nick = `Externo UI ${suffix.slice(-5)}`;
        await page.fill('#external-nickname', nick);
        const [resp] = await Promise.all([
          page.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith(`/api/teams/${T1}/externals`), { timeout: 15000 }),
          page.locator('.external-form button[type="submit"]').click(),
        ]);
        await page.locator('li.external-item').filter({ hasText: nick }).waitFor({ state: 'visible', timeout: 10000 });
        await sleep(900);
        const after = (await pageApi(page, 'GET', `/api/teams/${T1}/monthly-fees`)).body;
        const row = await findMemberRow(page, nick);
        const rowText = row ? (await row.innerText()).replace(/\s+/g, ' ') : null;
        const perMemberCount = await page.locator('.per-member-card').count();
        const venueSummaryCount = await page.locator('app-venue-summary').count();
        const rowAmountUi = row ? (await row.locator('.member-amount').first().innerText()).trim() : null;
        const fmtBrl = (cents) => new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' }).format(cents / 100).replace(/\s/g, ' ');
        const baseUiMatchesApi = !!rowAmountUi && rowAmountUi.replace(/\s/g, ' ') === fmtBrl(after.baseAmountCents);
        const extItem = after.fees.find((f) => f.isExternal && f.name === nick);
        presExtId = extItem?.externalId || null;
        const ok = resp.status() === 201 && after.fees.length === before.fees.length + 1 && !!row && !!extItem && baseUiMatchesApi && perMemberCount === 0 && venueSummaryCount > 0 && after.baseAmountCents === before.baseAmountCents && extItem.amountCents === after.baseAmountCents;
        return { ok, actual: { createHttp: resp.status(), beforeCount: before.fees.length, afterCount: after.fees.length, rowText, rowAmountUi, perMemberCount, venueSummaryCount, baseAmountCentsApi: after.baseAmountCents },
          evidence: { feeForExternal: extItem, externalId: presExtId, baseBefore: before.baseAmountCents, baseAfter: after.baseAmountCents, baseUiMatchesApi, perMemberCardAbsentMonthly: perMemberCount === 0, venueSummaryShown: venueSummaryCount > 0 } };
      });

    await runCase('A2', 'Editar "quem tá com a bola" para membro e externo pela UI e persistir após reload', page,
      { memberSaved: true, externalSaved: true, externalAfterReload: true }, async () => {
        const toggle = page.locator('.detail-toggle');
        if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click();
        const sel = page.locator('#ball-holder-select');
        await sel.waitFor({ state: 'visible' });
        const memberOpt = await sel.locator(`option[value="member:${plainMember.user.id}"]`).getAttribute('value');
        await sel.selectOption(`member:${plainMember.user.id}`);
        const [r1] = await Promise.all([
          page.waitForResponse((r) => r.request().method() === 'PATCH' && r.url().endsWith('/ball-holder'), { timeout: 10000 }),
          page.locator('.ball-form button[type="submit"]').click(),
        ]);
        await sleep(300);
        const memberHolderText = (await page.locator('.ball-current strong').innerText()).trim();
        const extOptVal = `external:${presExtId}`;
        await sel.selectOption(extOptVal);
        const [r2] = await Promise.all([
          page.waitForResponse((r) => r.request().method() === 'PATCH' && r.url().endsWith('/ball-holder'), { timeout: 10000 }),
          page.locator('.ball-form button[type="submit"]').click(),
        ]);
        await sleep(300);
        const externalHolderText = (await page.locator('.ball-current strong').innerText()).trim();
        await page.reload({ waitUntil: 'domcontentloaded' });
        await page.locator('.summary-panel').waitFor({ state: 'visible', timeout: 45000 });
        await sleep(700);
        await page.locator('.detail-toggle').click();
        await page.locator('#ball-holder-select').waitFor({ state: 'visible' });
        const afterReloadHolder = (await page.locator('.ball-current strong').innerText()).trim();
        const afterReloadValue = await page.inputValue('#ball-holder-select');
        return { ok: !!memberOpt && r1.status() === 200 && r2.status() === 200 && memberHolderText !== 'Ninguém definido' && externalHolderText !== 'Ninguém definido' && afterReloadValue === extOptVal && afterReloadHolder === externalHolderText,
          actual: { memberHttp: r1.status(), memberHolderText, externalHttp: r2.status(), externalHolderText, afterReloadHolder, afterReloadValue },
          evidence: { expectedReloadValue: extOptVal, expectedNameFromOpt: await sel.locator(`option[value="${extOptVal}"]`).innerText().catch(() => externalHolderText) } };
      });

    // Presidente também pode dar baixa (decisão PO) e tem UI de gestão de papéis
    await clickSubtab(page, 'Racha');
    await runCase('FUT-35', 'Presidente vê Dar baixa de mensalidade (pres/tes) e pagamento por tarefa', page,
      { settleMonthlyButtonsForPresMin: 1, chargeButtonsForPres: true }, async () => {
        const settleCount = await page.locator('button.settle-monthly-btn').count();
        const payTaskCount = await page.locator('button.pay-task-btn').count();
        return { ok: settleCount > 0 && payTaskCount > 0, actual: { settleMonthlyButtonsForPres: settleCount, payTaskButtons: payTaskCount },
          evidence: { activeRoleShown: (await page.locator('.summary-header .kicker').innerText()).trim(), canSettleRule: 'canSettleMonthly = presidente || tesoureira' } };
      });

    await runCase('A2', 'UI permite presidente promover membro a tesoureira e reverter papel (P1-01, sem contorno API)', page,
      'Seletor de papel funcional via PATCH real e reversão a membro', async () => {
        const membersR = await pageApi(page, 'GET', `/api/teams/${T1}/members`);
        const target = membersR.body.members.find((m) => m.role === 'membro');
        if (!target) return { ok: false, status: 'failed', actual: { reason: 'nenhum membro disponível para testar promoção UI' } };
        const rowBefore = await findMemberRow(page, target.name);
        const sel = rowBefore.locator('select.member-role-select');
        const selectsVisible = await page.locator('select.member-role-select:visible').count();
        const found = await sel.waitFor({ state: 'visible', timeout: 8000 }).then(() => true).catch(() => false);
        if (!found) {
          return { ok: false, status: 'bug_reproduced', actual: { selectsVisibleForPres: selectsVisible, reason: 'select.member-role-select ausente' } };
        }
        const [r1] = await Promise.all([
          page.waitForResponse((r) => r.request().method() === 'PATCH' && r.url().endsWith(`/members/${target.userId}/role`), { timeout: 15000 }),
          sel.selectOption('tesoureira'),
        ]);
        await sleep(900);
        const afterPromote = await pageApi(page, 'GET', `/api/teams/${T1}/members`);
        const roleAfterPromote = afterPromote.body.members.find((m) => m.userId === target.userId)?.role;
        const rowMid = await findMemberRow(page, target.name);
        const [r2] = await Promise.all([
          page.waitForResponse((r) => r.request().method() === 'PATCH' && r.url().endsWith(`/members/${target.userId}/role`), { timeout: 15000 }),
          rowMid.locator('select.member-role-select').selectOption('membro'),
        ]);
        await sleep(900);
        const afterRevert = await pageApi(page, 'GET', `/api/teams/${T1}/members`);
        const roleAfterRevert = afterRevert.body.members.find((m) => m.userId === target.userId)?.role;
        const ok = selectsVisible > 0 && r1.status() === 200 && roleAfterPromote === 'tesoureira' && r2.status() === 200 && roleAfterRevert === 'membro';
        return { ok, status: ok ? 'passed' : 'bug_reproduced',
          actual: { selectsVisibleForPres: selectsVisible, promoteHttp: r1.status(), roleAfterPromote, revertHttp: r2.status(), roleAfterRevert },
          evidence: { targetUserId: target.userId } };
      });

    // Contexto real da tesoureira (login pela UI)
    const ctxTreas = await makeContext(browser);
    const tPage = await ctxTreas.newPage();
    watchPage(tPage, 'tesoureira');
    tPage.setDefaultTimeout(15000);
    await uiLogin(tPage, treasurerUser.email);
    await tPage.locator('.summary-panel').waitFor({ state: 'visible', timeout: 30000 });
    await sleep(700);
    await tPage.locator('.racha-switcher-name').waitFor({ state: 'visible' });

    const plainName = (await api('GET', `/api/teams/${T1}/members`, undefined, treasurerUser.accessToken)).body.members.find((m) => m.userId === plainMember.user.id).name;
    await runCase('A1', 'Tesoureira dá baixa de mensalidade de membro pela UI e atualiza remainingCents', tPage,
      { buttonClicked: true, rowStatusAfter: 'Pago', remainingDecreasedByFeeAmount: true }, async () => {
        const before = (await pageApi(tPage, 'GET', `/api/teams/${T1}/monthly-fees`)).body;
        const feeBefore = before.fees.find((f) => f.userId === plainMember.user.id);
        const row = await findMemberRow(tPage, plainName);
        await Promise.all([
          tPage.waitForResponse((r) => r.request().method() === 'POST' && r.url().includes(`/monthly-fees/${plainMember.user.id}/settle`), { timeout: 15000 }),
          row.locator('button.settle-monthly-btn').click(),
        ]);
        await sleep(1200);
        const after = (await pageApi(tPage, 'GET', `/api/teams/${T1}/monthly-fees`)).body;
        const rowAfter = await findMemberRow(tPage, plainName);
        const textAfter = await rowAfter.innerText();
        const remainingUi = (await tPage.locator('.remaining-card .value-amount').innerText()).trim();
        return { ok: after.remainingCents === before.remainingCents - feeBefore.amountCents && textAfter.includes('Pago'),
          actual: { remainingBefore: before.remainingCents, remainingAfter: after.remainingCents, feeAmount: feeBefore.amountCents, rowStatusAfterText: textAfter.replace(/\s+/g, ' '), remainingUi },
          evidence: { expectedRemainingAfter: before.remainingCents - feeBefore.amountCents } };
      });

    await runCase('A3', 'Tesoureira dá baixa de mensalidade de externo pela UI e atualiza remainingCents', tPage,
      { rowStatusAfter: 'Pago', remainingDecreasedByFeeAmount: true }, async () => {
        const before = (await pageApi(tPage, 'GET', `/api/teams/${T1}/monthly-fees`)).body;
        const feeBefore = before.fees.find((f) => f.externalId === presExtId);
        const extName = feeBefore.name;
        const row = await findMemberRow(tPage, extName);
        await Promise.all([
          tPage.waitForResponse((r) => r.request().method() === 'POST' && r.url().includes(`/monthly-fees/externals/${presExtId}/settle`), { timeout: 15000 }),
          row.locator('button.settle-monthly-btn').click(),
        ]);
        await sleep(1200);
        const after = (await pageApi(tPage, 'GET', `/api/teams/${T1}/monthly-fees`)).body;
        const rowAfter = await findMemberRow(tPage, extName);
        const textAfter = await rowAfter.innerText();
        return { ok: after.remainingCents === before.remainingCents - feeBefore.amountCents && textAfter.includes('Pago'),
          actual: { remainingBefore: before.remainingCents, remainingAfter: after.remainingCents, feeAmount: feeBefore.amountCents, rowTextAfter: textAfter.replace(/\s+/g, ' ') },
          evidence: { externalId: presExtId } };
      });

    // P3-05 trava de botões mantida até reload do monthly-fees terminar
    await runCase('P3-05', 'Trava settlingUserId mantém Dar baixa desabilitado durante GET de recarga da mensalidade', tPage,
      { buttonsDisabledDuringReloadGet: true, buttonsReenabledOrPaidAfterReload: true }, async () => {
        let delayedGetCount = 0;
        await tPage.route(`**/api/teams/${T1}/monthly-fees**`, async (route) => {
          if (route.request().method() === 'GET' && delayedGetCount === 0) {
            delayedGetCount += 1;
            await sleep(900);
          }
          await route.continue();
        });
        const mfNow = (await pageApi(tPage, 'GET', `/api/teams/${T1}/monthly-fees`)).body;
        const pendMember = mfNow.fees.find((f) => !f.isExternal && f.status === 'PENDING' && f.userId !== plain2.user.id);
        if (!pendMember) return { ok: false, actual: { reason: 'sem membro PENDING para P3-05' }, evidence: {} };
        const row = await findMemberRow(tPage, pendMember.name);
        const settleBtn = row.locator('button.settle-monthly-btn');
        await settleBtn.scrollIntoViewIfNeeded();
        const allButtonsSelector = 'button.settle-monthly-btn';
        const [settleResp] = await Promise.all([
          tPage.waitForResponse((r) => r.request().method() === 'POST' && r.url().includes(`/monthly-fees/${pendMember.userId}/settle`) && r.status() === 200, { timeout: 15000 }),
          settleBtn.click({ timeout: 10000 }),
        ]);
        void settleResp;
        await sleep(120);
        const disabledStatesDuringGet = await tPage.locator(allButtonsSelector).evaluateAll((els) => els.map((e) => e.disabled));
        await sleep(1800);
        await tPage.unroute(`**/api/teams/${T1}/monthly-fees**`);
        const afterRow = await findMemberRow(tPage, pendMember.name);
        const afterText = (await afterRow.innerText()).replace(/\s+/g, ' ');
        const anyDisabledDuring = disabledStatesDuringGet.length > 0 && disabledStatesDuringGet.every(Boolean);
        return { ok: delayedGetCount >= 1 && anyDisabledDuring && afterText.includes('Pago'),
          actual: { delayedGetsIntercepted: delayedGetCount, settleButtonsVisibleDuringGet: disabledStatesDuringGet.length, disabledStatesDuringGet, allDisabledDuringGet: anyDisabledDuring, afterRowText: afterText },
          evidence: { memberSettled: pendMember.name } };
      });

    // A4 modal por tarefa: foco/Esc, outros nota curta, saldo intacto, Desfazer, tarefa fixa
    // Busca alvo PENDING ainda não pago por dinheiro: plain2 (membro 2) não foi liquidado acima
    const targetName = plain2Name;

    await runCase('A4', 'Pagamento por tarefa com outros: valida nota curta, confirma com nota válida e preserva saldo/quantoFalta', tPage,
      { shortNoteBlockedWithoutPost: true, validSaved: true, overlayShown: true, remainingUnchanged: true, ledgerUnchanged: true }, async () => {
        const beforeFee = (await pageApi(tPage, 'GET', `/api/teams/${T1}/monthly-fees`)).body;
        const beforeLedger = (await pageApi(tPage, 'GET', `/api/teams/${T1}/ledger`)).body;
        const row = await findMemberRow(tPage, targetName);
        await row.locator('button.pay-task-btn').click();
        await tPage.locator('app-task-payment-modal [role="dialog"]').waitFor({ state: 'visible', timeout: 10000 });
        await tPage.selectOption('#task-payment-key', 'outros');
        await tPage.fill('#task-payment-note', 'ab');
        let createTaskPosts = 0;
        const onReq = (req) => { if (req.method() === 'POST' && req.url().endsWith('/payment-tasks')) createTaskPosts++; };
        tPage.on('request', onReq);
        await tPage.locator('app-task-payment-modal button[type="submit"]').click();
        await sleep(450);
        tPage.off('request', onReq);
        const noteErrorVisible = await tPage.locator('app-task-payment-modal .field-error').filter({ hasText: '3 caracteres' }).isVisible().catch(() => false);
        await tPage.fill('#task-payment-note', 'Lavar material do racha');
        const [saveResp] = await Promise.all([
          tPage.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith('/payment-tasks'), { timeout: 15000 }),
          tPage.locator('app-task-payment-modal button[type="submit"]').click(),
        ]);
        await tPage.locator('app-task-payment-modal [role="dialog"]').waitFor({ state: 'detached', timeout: 10000 });
        await sleep(900);
        const rowAfter = await findMemberRow(tPage, targetName);
        const rowText = (await rowAfter.innerText()).replace(/\s+/g, ' ');
        const afterFee = (await pageApi(tPage, 'GET', `/api/teams/${T1}/monthly-fees`)).body;
        const afterLedger = (await pageApi(tPage, 'GET', `/api/teams/${T1}/ledger`)).body;
        const remainingUi = (await tPage.locator('.remaining-card .value-amount').innerText()).trim();
        const ok = createTaskPosts === 0 && noteErrorVisible && saveResp.status() === 200 && rowText.includes('Pago via tarefa') && afterFee.remainingCents === beforeFee.remainingCents && beforeLedger.balanceCents === afterLedger.balanceCents;
        return { ok, actual: { shortNotePostsSent: createTaskPosts, noteErrorVisible, validSaveHttp: saveResp.status(), rowText, remainingBefore: beforeFee.remainingCents, remainingAfter: afterFee.remainingCents, ledgerBefore: beforeLedger.balanceCents, ledgerAfter: afterLedger.balanceCents, remainingUi },
          evidence: { apiItem: await saveResp.json() } };
      });

    await runCase('A4', 'Botão Desfazer remove pagamento por tarefa e mantém saldo financeiro inalterado', tPage,
      { deleteHttp: 204, taskOverlayRemoved: true, remainingUnchanged: true }, async () => {
        const beforeRemaining = (await pageApi(tPage, 'GET', `/api/teams/${T1}/monthly-fees`)).body.remainingCents;
        const row = await findMemberRow(tPage, targetName);
        const [delResp] = await Promise.all([
          tPage.waitForResponse((r) => r.request().method() === 'DELETE' && r.url().includes('/payment-tasks/'), { timeout: 15000 }),
          row.locator('button.undo-task-btn').click(),
        ]);
        await sleep(900);
        const rowAfter = await findMemberRow(tPage, targetName);
        const txt = (await rowAfter.innerText()).replace(/\s+/g, ' ');
        const afterRemaining = (await pageApi(tPage, 'GET', `/api/teams/${T1}/monthly-fees`)).body.remainingCents;
        return { ok: delResp.status() === 204 && !txt.includes('Pago via tarefa') && txt.includes('Pagar com tarefa') && beforeRemaining === afterRemaining,
          actual: { deleteHttp: delResp.status(), taskOverlayRemoved: !txt.includes('Pago via tarefa'), rowTextAfter: txt, remainingBefore: beforeRemaining, remainingAfter: afterRemaining }, evidence: {} };
      });

    await runCase('A4', 'Modal aceita tarefa pré-definida (lavar_coletes) sem nota e exibe label canônico na linha', tPage,
      { http: 200, rowLabel: 'Lavar coletes', remainingUnchanged: true }, async () => {
        const beforeRemaining = (await pageApi(tPage, 'GET', `/api/teams/${T1}/monthly-fees`)).body.remainingCents;
        const row = await findMemberRow(tPage, targetName);
        await row.locator('button.pay-task-btn').click();
        await tPage.locator('#task-payment-key').selectOption('lavar_coletes');
        const [resp] = await Promise.all([
          tPage.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith('/payment-tasks'), { timeout: 15000 }),
          tPage.locator('app-task-payment-modal button[type="submit"]').click(),
        ]);
        await sleep(900);
        const afterRow = await findMemberRow(tPage, targetName);
        const txt = (await afterRow.innerText()).replace(/\s+/g, ' ');
        const afterRemaining = (await pageApi(tPage, 'GET', `/api/teams/${T1}/monthly-fees`)).body.remainingCents;
        const ok = resp.status() === 200 && txt.includes('Lavar coletes') && beforeRemaining === afterRemaining;
        if (txt.includes('Pago via tarefa')) {
          await afterRow.locator('button.undo-task-btn').click();
          await sleep(800);
        }
        return { ok, actual: { http: resp.status(), rowText: txt, remainingUnchanged: beforeRemaining === afterRemaining }, evidence: { body: await resp.json() } };
      });

    // Cenário específico de Esc/foco isolado e determinístico (alvo membro2 ainda PENDING sem tarefa)
    await runCase('A4', 'Esc imediatamente após abrir TaskPaymentModal (P3-08, sem clicar dentro) deveria fechar', tPage,
      { modalClosedByImmediateEscape: true, focusInsideDialogOnOpen: true }, async () => {
        const row = await findMemberRow(tPage, targetName);
        await row.locator('button.pay-task-btn').click();
        const dialog = tPage.locator('app-task-payment-modal [role="dialog"]');
        await dialog.waitFor({ state: 'visible', timeout: 10000 });
        await sleep(250);
        const focusInfo = await tPage.evaluate(() => {
          const dlg = document.querySelector('app-task-payment-modal [role="dialog"]');
          const active = document.activeElement;
          return { tag: active?.tagName, ariaLabel: active?.getAttribute('aria-label'), className: active?.className, insideDialog: !!(dlg && active && dlg.contains(active)) };
        });
        await tPage.keyboard.press('Escape');
        await sleep(350);
        const stillOpenAfterEsc = await dialog.isVisible().catch(() => false);
        if (stillOpenAfterEsc) {
          await tPage.locator('#task-payment-key').focus();
          await tPage.keyboard.press('Escape');
          await dialog.waitFor({ state: 'detached', timeout: 5000 }).catch(() => {});
          if (await dialog.isVisible().catch(() => false)) await tPage.locator('app-task-payment-modal button[aria-label="Fechar modal"]').click();
        }
        return { ok: !stillOpenAfterEsc && focusInfo.insideDialog, status: (!stillOpenAfterEsc && focusInfo.insideDialog) ? 'passed' : 'bug_reproduced',
          actual: { modalClosedByImmediateEscape: !stillOpenAfterEsc, focusInsideDialogOnOpen: focusInfo.insideDialog, activeElement: focusInfo },
          evidence: { codeCause: 'keydown.escape escutado apenas no div.modal-panel (task-payment-modal.html:8); sem foco inicial, activeElement continua no botão acionador fora do painel' } };
      });

    // Jogos mensal (FUT-36/B2/B3/B4/B5) logado como tesoureira (tem permissões e presença)
    await runCase('B2/B3', 'Guia Jogos mensal exibe até 2 cards da janela de vencimento (mínimo 1) e RSVP só no 1º card', tPage,
      { displayedEqualsMin2OfEnsured: true, ensuredCountMin: 1, attendButtonsTotal: 1, attendOnlyInFirstCard: true }, async () => {
        await clickSubtab(tPage, 'Jogos');
        await tPage.locator('app-proximos-jogos .game-card').first().waitFor({ state: 'visible', timeout: 20000 });
        await sleep(600);
        const cards = tPage.locator('app-proximos-jogos .game-card');
        const displayed = await cards.count();
        const en = await pageApi(tPage, 'POST', `/api/teams/${T1}/games/ensure-next`, {});
        const ensured = en.body.games || [];
        const buttonsPerCard = [];
        for (let i = 0; i < displayed; i++) buttonsPerCard.push(await cards.nth(i).locator('.attend-button').count());
        const ok = en.status === 200 && ensured.length >= 1 && displayed === Math.min(2, ensured.length) && buttonsPerCard.reduce((a, b) => a + b, 0) === 1 && buttonsPerCard[0] === 1;
        return { ok, status: ok ? 'passed' : 'bug_reproduced',
          actual: { cardsDisplayed: displayed, ensuredCount: ensured.length, attendButtonsPerCard: buttonsPerCard },
          evidence: { cardDates: await cards.locator('.game-date').allInnerTexts() } };
      });

    await runCase('B2/B3', 'Clicar "Vou comparecer" no 1º card aumenta confirmedCount', tPage,
      { rsvpHttp: 200, confirmedCountDelta: 1, presencaConfirmadaBadge: true }, async () => {
        const en = (await pageApi(tPage, 'POST', `/api/teams/${T1}/games/ensure-next`, {})).body;
        const gid = en.games[0].id;
        const before = (await pageApi(tPage, 'GET', `/api/teams/${T1}/games/${gid}`)).body;
        const hadBefore = before.confirmed.some((x) => x.userId === treasurerUser.user.id);
        const card0 = tPage.locator('app-proximos-jogos .game-card').first();
        const btnCount = await card0.locator('.attend-button').count();
        if (btnCount === 0) {
          return { ok: false, status: 'bug_reproduced', actual: { rsvpHttp: null, reason: 'botao RSVP ausente no 1o card' } };
        }
        const respPromise = tPage.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith(`/games/${gid}/rsvp`), { timeout: 15000 }).catch(() => null);
        await card0.locator('.attend-button').first().click().catch(() => {});
        const resp = await respPromise;
        await sleep(1300);
        const after = (await pageApi(tPage, 'GET', `/api/teams/${T1}/games/${gid}`)).body;
        const cardText = (await tPage.locator('app-proximos-jogos .game-card').first().innerText()).replace(/\s+/g, ' ');
        const expectedDelta = hadBefore ? 0 : 1;
        return { ok: resp?.status() === 200 && after.confirmedCount - before.confirmedCount === expectedDelta && cardText.includes('Presença confirmada'),
          actual: { rsvpHttp: resp ? resp.status() : null, beforeCount: before.confirmedCount, afterCount: after.confirmedCount, expectedDelta, badgeShown: cardText.includes('Presença confirmada') },
          evidence: { cardText } };
      });

    await runCase('B4', 'Sortear times tamanho 5 gera grupos completos, "Próximo" com lembrete e texto wa.me', tPage,
      { sizeSelected: 5, fullGroupsMatchMath: true, hasNextGroup: true, nextLabel: 'Próximo', reminderExact: true, waMeUrlHasTeamsText: true }, async () => {
        const en = (await pageApi(tPage, 'POST', `/api/teams/${T1}/games/ensure-next`, {})).body;
        const gid = en.games[0].id;
        let game = (await pageApi(tPage, 'GET', `/api/teams/${T1}/games/${gid}`)).body;
        const currentCount = game.confirmed.length;
        const modAdd = ((3 - (currentCount % 5)) % 5 + 5) % 5;
        const add = modAdd + (currentCount + modAdd < 13 ? 10 : 0);
        for (let i = 0; i < add; i++) {
          const rr = await pageApi(tPage, 'POST', `/api/teams/${T1}/games/${gid}/rsvp`, { status: 'confirmed', guestName: `Convidado Sorteio ${suffix.slice(-4)} ${i}` });
          if (rr.status !== 200) throw new Error(`RSVP convidado sorteio falhou: ${rr.status}`);
        }
        game = (await pageApi(tPage, 'GET', `/api/teams/${T1}/games/${gid}`)).body;
        const avulsos = (await pageApi(tPage, 'GET', `/api/teams/${T1}/games/${gid}/avulsos`)).body.avulsos || [];
        const N = game.confirmed.length + avulsos.length;
        const expectedFull = Math.floor(N / 5);
        const expectedNext = N % 5;
        await tPage.locator('app-sortear-times .draw-trigger').click();
        await tPage.locator('.draw-modal').waitFor({ state: 'visible', timeout: 10000 });
        await tPage.locator('#draw-team-size').selectOption('5');
        await tPage.locator('.draw-count').filter({ hasText: String(N) }).waitFor({ state: 'visible', timeout: 10000 });
        await tPage.locator('.draw-actions .draw-primary-btn').first().click();
        await tPage.locator('.draw-team-card').first().waitFor({ state: 'visible', timeout: 10000 });
        const teamCardsCount = await tPage.locator('.draw-team-card').count();
        const nextGroupText = (await tPage.locator('.draw-next-group').innerText().catch(() => '')).replace(/\s+/g, ' ');
        const nextCount = await tPage.locator('.draw-next-group li').count();
        const reminderText = (await tPage.locator('.draw-next-group p').innerText().catch(() => '')).trim();
        await tPage.evaluate(() => {
          window.__qaOpenedUrls = [];
          window.open = (u) => { window.__qaOpenedUrls.push(String(u)); return null; };
        });
        await tPage.locator('.draw-modal button').filter({ hasText: 'Enviar no WhatsApp' }).click();
        const opened = await tPage.evaluate(() => window.__qaOpenedUrls || []);
        const wa = opened[0] ? new URL(opened[0]) : null;
        const waText = wa ? wa.searchParams.get('text') || '' : '';
        const anchors = await tPage.locator('a[href*="wa.me"]').count();
        const ok = teamCardsCount === expectedFull && nextCount === expectedNext && expectedNext > 0 && (await tPage.locator('.draw-next-group h3').innerText()) === 'Próximo' && reminderText === 'quem chegar primeiro joga (se atrasar, perde a vez)' && wa?.hostname === 'wa.me' && waText.includes('*Time 1*') && waText.includes('*Próximo*');
        return { ok, actual: { participantCount: N, expectedFull, actualFullTeams: teamCardsCount, expectedNext, actualNext: nextCount, nextGroupText, reminderText, waUrl: opened[0], decodedWaText: waText.slice(0, 500) },
          evidence: { implementationNote: 'UI usa <button> + window.open("https://wa.me/?text=...") em vez de <a href> renderizado', anchorWaMeCountInDom: anchors } };
      });

    // B5 avulso UI e saldo do Caixa
    await runCase('B5', 'Adicionar avulso pelo botão/modal com "primeira vez" mostra valor do racha; baixa credita saldo do Caixa', tPage,
      { avulsoAmountText: 'R$ 25,50', firstTimeBadge: true, statusAfterSettle: 'Pago', ledgerBalanceDelta: 2550 }, async () => {
        await clickSubtab(tPage, 'Jogos');
        await tPage.locator('.avulsos-panel').waitFor({ state: 'visible', timeout: 15000 });
        const ledgerBefore = (await pageApi(tPage, 'GET', `/api/teams/${T1}/ledger`)).body;
        await tPage.locator('.add-avulso-btn').click();
        await tPage.locator('app-jogo-avulsos [role="dialog"]').waitFor({ state: 'visible' });
        const avName = `Avulso UI ${suffix.slice(-5)}`;
        await tPage.fill('#avulso-name', avName);
        await tPage.check('#avulso-first-time');
        await tPage.locator('app-jogo-avulsos .welcome-hint').waitFor({ state: 'visible', timeout: 4000 }).catch(() => {});
        const welcomeHintVisible = await tPage.locator('app-jogo-avulsos .welcome-hint').isVisible().catch(() => false);
        const welcomeHintText = (await tPage.locator('app-jogo-avulsos .welcome-hint').innerText().catch(() => '')).trim();
        await tPage.locator('app-jogo-avulsos form button[type="submit"]').click();
        await tPage.locator('app-jogo-avulsos [role="dialog"]').waitFor({ state: 'detached', timeout: 15000 });
        await sleep(900);
        const item = tPage.locator('li.avulso-item').filter({ hasText: avName }).first();
        await item.waitFor({ state: 'visible', timeout: 10000 });
        const beforeText = (await item.innerText()).replace(/\s+/g, ' ');
        const [settleResp] = await Promise.all([
          tPage.waitForResponse((r) => r.request().method() === 'POST' && r.url().includes('/avulsos/') && r.url().endsWith('/settle'), { timeout: 15000 }),
          item.locator('button.settle-btn').click(),
        ]);
        await sleep(1000);
        const afterItem = tPage.locator('li.avulso-item').filter({ hasText: avName }).first();
        const afterText = (await afterItem.innerText()).replace(/\s+/g, ' ');
        const ledgerAfter = (await pageApi(tPage, 'GET', `/api/teams/${T1}/ledger`)).body;
        const ok = beforeText.includes('R$ 25,50') && beforeText.includes('1ª vez') && welcomeHintVisible && settleResp.status() === 200 && afterText.includes('Pago') && (ledgerAfter.balanceCents - ledgerBefore.balanceCents) === 2550;
        return { ok, actual: { beforeText, welcomeHintVisible, settleHttp: settleResp.status(), afterText, ledgerBalanceBefore: ledgerBefore.balanceCents, ledgerBalanceAfter: ledgerAfter.balanceCents },
          evidence: { ledgerEntriesDelta: ledgerAfter.entries.length - ledgerBefore.entries.length, welcomeHintText } };
      });

    // Caixa / Tarefas read-only UI regressão
    await runCase('regressão Caixa/Tarefas', 'Abas Caixa e Tarefas renderizam sem erros HTTP inesperados e exibem dados do racha', tPage,
      { caixaVisible: true, tarefasVisible: true }, async () => {
        await clickSubtab(tPage, 'Caixa');
        await tPage.locator('.caixa-page').waitFor({ state: 'visible', timeout: 15000 });
        await sleep(700);
        const caixaText = (await tPage.locator('.caixa-page').innerText()).replace(/\s+/g, ' ');
        await clickSubtab(tPage, 'Tarefas');
        await tPage.locator('app-tarefas').waitFor({ state: 'visible', timeout: 15000 });
        await sleep(800);
        const tarText = (await tPage.locator('app-tarefas').innerText()).replace(/\s+/g, ' ');
        return { ok: caixaText.includes('Saldo interno do racha') && tarText.includes('Tarefas do jogo'),
          actual: { caixaVisible: caixaText.includes('Saldo interno do racha'), tarefasVisible: tarText.includes('Tarefas do jogo') },
          evidence: { caixaSnippet: caixaText.slice(0, 240), tarefasSnippet: tarText.slice(0, 240) } };
      });

    // Diário pela UI (Ajustes -> Criar novo racha) — usa contexto presidente
    let dailyTeam = null;
    await runCase('B1', 'Diário mantém formulário "Criar jogo da semana" e exibe 2 projeções com "Confirmar data" para presidente', page,
      { cardsDisplayed: 2, createHeadingPresentInitially: true, confirmDateButtonsPresent: true }, async () => {
        await clickSubtab(page, 'Racha');
        await page.locator('nav.bottom-nav button').filter({ hasText: exactRe('Ajustes') }).click();
        await page.locator('button.btn-create').click();
        await page.locator('#team-name').waitFor({ state: 'visible' });
        const dailyName = `Racha Diario UI ${suffix.slice(-6)}`;
        await page.fill('#team-name', dailyName);
        await page.selectOption('#team-payment-frequency', 'diaria');
        await page.selectOption('#team-weekday', teamWeekdayLabel);
        await page.fill('#team-start-time', '20:00');
        await page.fill('#team-venue', 'Quadra Diaria UI');
        await page.fill('#team-rent', '220,00');
        await page.fill('#team-avulso-amount', '15,00');
        const [dailyCreateResp] = await Promise.all([
          page.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith('/api/teams'), { timeout: 20000 }),
          page.locator('app-settings app-create-racha-form button[type="submit"]').click(),
        ]);
        dailyTeam = await dailyCreateResp.json();
        await clickSubtab(page, 'Jogos');
        await page.locator('app-proximos-jogos .game-card').first().waitFor({ state: 'visible', timeout: 20000 });
        await sleep(500);
        const cards = page.locator('app-proximos-jogos .game-card');
        const cardCount = await cards.count();
        const createHeading = await page.locator('section#create-game-title, h2#create-game-title').isVisible().catch(() => page.locator('h2#create-game-title').isVisible());
        const confirmBtns = await page.locator('.confirm-date-button').count();
        return { ok: cardCount === 2 && createHeading && confirmBtns === 2, actual: { cardsDisplayed: cardCount, createHeadingPresentInitially: createHeading, confirmDateButtonsPresent: confirmBtns },
          evidence: { frequency: dailyTeam.paymentFrequency, weekday: dailyTeam.weekday } };
      });

    let firstDailyGameId = null;
    await runCase('B2/B3', 'Confirmar data de projeção no diário persiste jogo e passa a exibir botão "Nova data"', page,
      { confirmDateHttp: 200, novaDataButtonVisible: true, formReopensWithNovaData: true }, async () => {
        const [resp] = await Promise.all([
          page.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith('/confirm-date'), { timeout: 15000 }),
          page.locator('.confirm-date-button').nth(1).click(),
        ]);
        firstDailyGameId = (await resp.json()).id;
        await sleep(1400);
        const novaBtn = page.locator('.new-date-btn');
        await novaBtn.waitFor({ state: 'visible', timeout: 10000 });
        await novaBtn.click();
        const headingVisible = await page.locator('h2#create-game-title').waitFor({ state: 'visible', timeout: 5000 }).then(() => true, () => false);
        await page.locator('app-jogo .actions-row button.btn-outline').first().click();
        return { ok: resp.status() === 200 && headingVisible, actual: { confirmDateHttp: resp.status(), novaDataButtonText: (await novaBtn.innerText()).trim(), formReopensWithNovaData: headingVisible }, evidence: { firstDailyGameId } };
      });

    await runCase('B2/B3', 'Daily card i=0 projeção e cards[1] jogo persistido: RSVP não aparece no jogo persistido (reprodução determinística)', page,
      { persistedCardHasAttendButton: true, cardsOrderExpected: ['projecao', 'persistido'] }, async () => {
        const projections = nextWeekdayOccurrences(teamWeekdayLabel, 20, 0);
        const p1 = projections[0];
        const p2 = projections[1];
        const manualStarts = new Date(p1.getTime() + 24 * 3600 * 1000);
        const createR = await pageApi(page, 'POST', `/api/teams/${dailyTeam.id}/games`, { startsAt: manualStarts.toISOString(), venueName: 'Quadra Intermediaria', rentAmountCents: 22000 });
        if (createR.status !== 201) throw new Error(`criar jogo intermediário falhou: ${createR.status} ${JSON.stringify(createR.body)}`);
        const manualId = createR.body.id;
        await page.reload({ waitUntil: 'domcontentloaded' });
        await page.locator('.summary-panel').waitFor({ state: 'visible', timeout: 45000 });
        await clickSubtab(page, 'Jogos');
        await page.locator('app-proximos-jogos .game-card').first().waitFor({ state: 'visible', timeout: 20000 });
        await sleep(700);
        const cards = page.locator('app-proximos-jogos .game-card');
        const count = await cards.count();
        const texts = [];
        for (let i = 0; i < count; i++) texts.push((await cards.nth(i).innerText()).replace(/\s+/g, ' '));
        const attendCounts = [];
        for (let i = 0; i < count; i++) attendCounts.push(await cards.nth(i).locator('.attend-button').count());
        const c0Projection = texts[0]?.includes('Previsão') && (await cards.nth(0).locator('.confirm-date-button').count()) === 1;
        const c1Persisted = texts[1]?.includes('confirmadas') && (await cards.nth(1).locator('.confirm-date-button').count()) === 0;
        const bug = c0Projection && c1Persisted && attendCounts[1] === 0 && count === 2;
        return { ok: !bug && (attendCounts[0] || 0) + (attendCounts[1] || 0) > 0, status: bug ? 'bug_reproduced' : 'passed',
          actual: { cardsCount: count, cardTexts: texts, attendButtonsPerCard: attendCounts, persistedManualGameId: manualId },
          evidence: { scenario: 'manual startsAt = proj1 + 24h (entre proj1 e proj2)', proj1: p1.toISOString(), proj2: p2.toISOString(), manualStartsAt: manualStarts.toISOString(),
            codeCause: 'proximos-jogos.html:46 trata !card.isPersisted primeiro (sem RSVP) e `:else if (i === 0)` só mostra RSVP quando i==0; quando projeção cai em i=0, jogo persistido em cards[1] fica sem RSVP' } };
      });

    // FUT-23 interceptor (ctxPres autenticado em memória; muta localStorage sem reload para exercitar interceptor)
    await runCase('FUT-23', 'Access token inválido em localStorage com refresh válido -> interceptor chama /auth/refresh 1 vez e recarrega /api', page,
      { refreshCalls: 1, loginGateShown: false, sessionKept: true, newAccessTokenSaved: true }, async () => {
        await clickSubtab(page, 'Racha');
        await page.locator('.summary-panel').waitFor({ state: 'visible' });
        const original = await pageTokens(page);
        await page.evaluate((badAccess) => {
          const cur = JSON.parse(localStorage.getItem('futebas.auth.tokens.v1'));
          cur.accessToken = badAccess;
          localStorage.setItem('futebas.auth.tokens.v1', JSON.stringify(cur));
        }, 'qa-invalid-access-token-' + suffix);
        let refreshCalls = 0;
        const countRefresh = (req) => { if (req.method() === 'POST' && req.url().includes('/auth/refresh')) refreshCalls++; };
        page.on('request', countRefresh);
        intentionalAuthHttp = true;
        await clickSubtab(page, 'Caixa');
        await page.locator('.caixa-page .balance-value').waitFor({ state: 'visible', timeout: 20000 });
        await sleep(1800);
        intentionalAuthHttp = false;
        intentionalGraceUntil = Date.now() + 5000;
        page.off('request', countRefresh);
        const afterTokens = await pageTokens(page);
        const loginVisible = await page.locator('app-login').isVisible().catch(() => false);
        const changed = afterTokens && afterTokens.accessToken !== ('qa-invalid-access-token-' + suffix) && afterTokens.refreshToken !== original.refreshToken;
        return { ok: refreshCalls === 1 && !loginVisible && changed, actual: { refreshCalls, loginGateShown: loginVisible, sessionKept: !!afterTokens, newAccessTokenSaved: changed },
          evidence: { expected401sInExpectedBucket: expectedHttpErrors.length } };
      });

    await runCase('FUT-23', 'Refresh token também inválido -> volta ao <app-login/> com aviso "Sessão expirada. Faça login novamente."', page,
      { refreshAttempted: 1, appLoginVisible: true, bannerText: 'Sessão expirada. Faça login novamente.', tokensCleared: true }, async () => {
        await clickSubtab(page, 'Racha').catch(() => {});
        await sleep(400);
        if (!(await page.locator('app-login').isVisible().catch(() => false))) {
          await page.evaluate(() => {
            localStorage.setItem('futebas.auth.tokens.v1', JSON.stringify({ accessToken: 'qa-bad-access-2', refreshToken: 'qa-bad-refresh-2' }));
          });
          await page.locator('nav.home-subtabs button').filter({ hasText: exactRe('Jogos') }).click();
          intentionalAuthHttp = true;
          await page.locator('app-login').waitFor({ state: 'visible', timeout: 20000 });
          await sleep(1000);
          intentionalAuthHttp = false;
        }
        intentionalAuthHttp = false;
        intentionalGraceUntil = Date.now() + 5000;
        const banner = page.locator('[data-testid="session-expired-banner"]');
        await banner.waitFor({ state: 'visible', timeout: 10000 });
        const bannerText = (await banner.innerText()).trim();
        const stored = await page.evaluate(() => localStorage.getItem('futebas.auth.tokens.v1'));
        return { ok: bannerText === 'Sessão expirada. Faça login novamente.' && stored === null, actual: { appLoginVisible: true, bannerText, tokensCleared: stored === null }, evidence: { bannerRole: await banner.getAttribute('role') } };
      });

    const tTok = await pageTokens(tPage);
    const tClaims = decodeJwt(tTok.accessToken);
    record('FUT-22', 'Token de acesso da sessão da tesoureira possui exp-iat de 1 hora', tClaims.exp - tClaims.iat === 3600 ? 'passed' : 'bug_reproduced', { expMinusIat: 3600 }, { expMinusIat: tClaims.exp - tClaims.iat }, {}, null);
  } finally {
    await browser.close();
  }

  const summary = { total: checks.length, passed: 0, bug_reproduced: 0, failed: 0, skipped: 0 };
  for (const c of checks) summary[c.status] = (summary[c.status] || 0) + 1;
  const result = {
    suite: 'e2e_browser', status: summary.failed === 0 ? 'passed' : 'failed', baseUrl: BASE_URL, executablePath, generatedAt: new Date().toISOString(),
    durationMs: Date.now() - startedAt, summary, workNotes,
    networkAndConsole: {
      consoleErrorCount: consoleErrors.length, consoleErrors, expectedConsoleErrorCount: expectedConsoleErrors.length, expectedConsoleErrors,
      pageErrorCount: pageErrors.length, pageErrors,
      unexpectedHttpErrorCount: httpErrors.length, httpErrors,
      expectedAuthHttpErrorCount: expectedHttpErrors.length, expectedHttpErrors: expectedHttpErrors.slice(0, 30),
      gsiExternalStubNote: 'Script externo https://accounts.google.com/gsi/client respondido com stub local (initialize/renderButton no-op) para isolar OAuth externo sem gerar erro de origin no login por e-mail.',
    },
    checks,
  };
  fs.mkdirSync(path.dirname(OUT), { recursive: true });
  fs.writeFileSync(OUT, JSON.stringify(result, null, 2) + '\n');
  console.log(`[e2e] RESUMO ${JSON.stringify(summary)} consoleErr=${consoleErrors.length} pageErr=${pageErrors.length} httpErr=${httpErrors.length} -> ${OUT}`);
  if (consoleErrors.length || pageErrors.length || httpErrors.length) {
    // Mantém evidência no relatório; se causarem falha funcional ela já aparece nos checks.
    console.log('[e2e] Detalhes de erros capturados:', JSON.stringify({ consoleErrors: consoleErrors.slice(0, 10), pageErrors, httpErrors: httpErrors.slice(0, 20) }));
  }
  return 0;
}

main().then((code) => process.exit(code)).catch((e) => {
  console.error('Erro fatal no E2E:', e);
  try {
    fs.writeFileSync(OUT, JSON.stringify({ suite: 'e2e_browser', fatalError: String(e), stack: e.stack, checks }, null, 2));
  } catch {}
  process.exit(2);
});
