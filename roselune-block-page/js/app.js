import {
  API_CONTRACT_JSON,
  DEVICES,
  LANGS,
  SCENARIOS,
  STRIP_30D,
  TONES,
  TRAFFIC_24H,
  UI_TEXT,
} from './data.js';
import {
  renderMarkSVG,
  startMcWorld,
  startStrandingWorld,
  startTimeDial,
} from './worlds.js';

const esc = (s) =>
  String(s ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');

const ICONS = {
  palette: '<svg class="ic" viewBox="0 0 16 16"><circle cx="8" cy="8" r="6.2"/><circle cx="5.6" cy="6.6" r=".8" fill="currentColor" stroke="none"/><circle cx="8.2" cy="5.2" r=".8" fill="currentColor" stroke="none"/><circle cx="10.6" cy="6.8" r=".8" fill="currentColor" stroke="none"/><circle cx="6.6" cy="10" r=".8" fill="currentColor" stroke="none"/></svg>',
  globe: '<svg class="ic" viewBox="0 0 16 16"><circle cx="8" cy="8" r="6.2"/><path d="M1.8 8h12.4M8 1.8c2 2.1 2 10.3 0 12.4M8 1.8c-2 2.1-2 10.3 0 12.4"/></svg>',
  user: '<svg class="ic" viewBox="0 0 16 16"><circle cx="8" cy="5.4" r="2.6"/><path d="M2.8 14c.8-2.6 2.8-3.8 5.2-3.8s4.4 1.2 5.2 3.8"/></svg>',
  rain: '<svg class="ic" viewBox="0 0 16 16"><path d="M4.2 10.2h7.4a2.4 2.4 0 0 0 .3-4.8A3.6 3.6 0 0 0 5 4.4 2.8 2.8 0 0 0 4.2 10.2z"/><path d="M5.5 12.4l-.8 1.8M8.4 12.4l-.8 1.8M11.3 12.4l-.8 1.8"/></svg>',
  copy: '<svg class="ic sm" viewBox="0 0 16 16"><rect x="5" y="5" width="8.5" height="8.5" rx="1.5"/><path d="M11 5V3.5A1.5 1.5 0 0 0 9.5 2h-6A1.5 1.5 0 0 0 2 3.5v6A1.5 1.5 0 0 0 3.5 11H5"/></svg>',
  check: '<svg class="ic sm" viewBox="0 0 16 16"><path d="M3 8.5l3.2 3.2L13 4.8"/></svg>',
  shield: '<svg class="ic" viewBox="0 0 16 16"><path d="M8 1.5l5 2v4c0 3.3-2.1 5.8-5 7-2.9-1.2-5-3.7-5-7v-4l5-2z"/><path d="M8 5.2v3.3"/><circle cx="8" cy="11" r=".6" fill="currentColor" stroke="none"/></svg>',
  arrowLeft: '<svg class="ic sm" viewBox="0 0 16 16"><path d="M10 3.5L5.5 8 10 12.5"/></svg>',
  external: '<svg class="ic sm" viewBox="0 0 16 16"><path d="M9.5 2.5h4v4M13.5 2.5L7.5 8.5M12 9v4.5H2.5V4H7"/></svg>',
  code: '<svg class="ic sm" viewBox="0 0 16 16"><path d="M5.5 4.5L2 8l3.5 3.5M10.5 4.5L14 8l-3.5 3.5"/></svg>',
  close: '<svg class="ic sm" viewBox="0 0 16 16"><path d="M4 4l8 8M12 4l-8 8"/></svg>',
};

const qs = new URLSearchParams(location.search);
const validTone = (t) => (TONES.some((x) => x.id === t) ? t : 'umbrella');
const validScenario = (c) => (SCENARIOS[c] ? c : 'speedtest');
const validLang = (l) => (UI_TEXT[l] ? l : 'zh-Hans');

const state = {
  tone: validTone(qs.get('theme') || 'umbrella'),
  scenario: validScenario(qs.get('c') || 'speedtest'),
  lang: validLang(qs.get('lang') || 'zh-Hans'),
  userName: (qs.get('user') || 'Jensen').slice(0, 32),
  plan: 'Pro · 200 GB / 月',
  ruleTab: 'Sing-box',
  appealKind: 'whitelist',
  appealNote: '',
  appealTicket: '',
  ribbonOpen: true,
  openMenu: null,
  modalOpen: false,
  weather: 'timefall',
  nowStr: new Date().toLocaleString(),
};

let strandingCtrl = null;

function syncHead() {
  const toneObj = TONES.find((t) => t.id === state.tone) || TONES[0];
  document.documentElement.dataset.theme = state.tone;
  document.documentElement.lang = state.lang;
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', toneObj.b);
  document.querySelector('link[rel="icon"]')?.setAttribute('href', toneObj.icon);
  const sc = SCENARIOS[state.scenario];
  const scCopy = sc.copy[state.lang];
  document.title = `${scCopy.cat.split(' (')[0]} · ${toneObj.site}`;

  const next = new URLSearchParams();
  next.set('c', state.scenario);
  if (state.tone !== 'umbrella') next.set('theme', state.tone);
  if (state.lang !== 'zh-Hans') next.set('lang', state.lang);
  if (state.userName !== 'Jensen') next.set('user', state.userName);
  history.replaceState(null, '', `${location.pathname}?${next.toString()}`);
}

function showToast(msg, isErr = false) {
  const host = document.getElementById('toasts');
  if (!host) return;
  const el = document.createElement('div');
  el.className = `toast${isErr ? ' err' : ''}`;
  el.innerHTML = `${ICONS.check}<span>${esc(msg)}</span>`;
  host.append(el);
  setTimeout(() => el.remove(), 2600);
}

async function copyText(text) {
  const txt = UI_TEXT[state.lang];
  try {
    await navigator.clipboard.writeText(text);
    showToast(txt.copied);
  } catch {
    const ta = document.createElement('textarea');
    ta.value = text;
    document.body.append(ta);
    ta.select();
    document.execCommand('copy');
    ta.remove();
    showToast(txt.copied);
  }
}

function buildTrafficSVG() {
  const W = 440;
  const H = 112;
  const padX = 8;
  const padTop = 10;
  const padBot = 20;
  const max = Math.max(...TRAFFIC_24H, 1);
  const pts = TRAFFIC_24H.map((v, i) => {
    const x = padX + (i / (TRAFFIC_24H.length - 1)) * (W - padX * 2);
    const y = padTop + (1 - v / max) * (H - padTop - padBot);
    return [x, y];
  });
  const line = pts.map(([x, y], i) => `${i === 0 ? 'M' : 'L'}${x.toFixed(1)},${y.toFixed(1)}`).join(' ');
  const area = `${line} L${pts[pts.length - 1][0].toFixed(1)},${H - padBot} L${pts[0][0].toFixed(1)},${H - padBot} Z`;
  const gridY = [0.25, 0.5, 0.75, 1].map((k) => {
    const y = padTop + k * (H - padTop - padBot);
    return `<line class="grid-l" x1="${padX}" y1="${y.toFixed(1)}" x2="${W - padX}" y2="${y.toFixed(1)}"/>`;
  }).join('');

  return `<svg class="chart" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" aria-hidden="true">
    ${gridY}
    <path class="area" d="${area}"/>
    <path class="line" d="${line}"/>
    <text x="${padX}" y="${H - 5}">24h ago</text>
    <text x="${(W / 2 - 18).toFixed(1)}" y="${H - 5}">12h ago</text>
    <text x="${W - padX - 24}" y="${H - 5}">now</text>
  </svg>`;
}

function renderHeader(txt, toneObj) {
  const navHtml = Object.keys(SCENARIOS)
    .map((id) => `<a href="?c=${id}" data-sc="${id}" ${state.scenario === id ? 'aria-current="page"' : ''}>${esc(txt.nav[id])}</a>`)
    .join('');

  const toneMenuItems = TONES.map(
    (t) => `<button type="button" role="menuitemradio" aria-checked="${state.tone === t.id}" data-tone="${t.id}">
      <span class="sw" style="--sw-a:${t.a};--sw-b:${t.b}"></span>
      <span>${esc(t.name[state.lang])}</span>
      ${state.tone === t.id ? `<span class="push">${ICONS.check}</span>` : ''}
    </button>`,
  ).join('');

  const langMenuItems = LANGS.map(
    (l) => `<button type="button" role="menuitemradio" aria-checked="${state.lang === l.id}" data-lang="${l.id}">
      <span>${esc(l.name)}</span>
      ${state.lang === l.id ? `<span class="push">${ICONS.check}</span>` : ''}
    </button>`,
  ).join('');

  const weatherBtn =
    state.tone === 'stranding'
      ? `<button type="button" class="btn sm" id="btn-weather" title="Toggle Timefall / Clear Valley">${ICONS.rain}<span>${esc(state.weather === 'timefall' ? txt.weatherTimefall : txt.weatherClear)}</span></button>`
      : '';

  return `<header class="top">
    <a class="brand" href="?c=${state.scenario}&theme=${state.tone}" id="brand-link" aria-label="${esc(toneObj.site)}">
      ${renderMarkSVG(toneObj.mark, 'umb-once')}
      <span>${esc(toneObj.site)}</span>
    </a>
    <nav class="nav" aria-label="Scenarios">${navHtml}</nav>
    <div class="tools">
      ${weatherBtn}
      <div style="position:relative">
        <button type="button" class="icon-btn" id="btn-tone-menu" aria-label="${esc(txt.look)}" title="${esc(txt.look)}">${ICONS.palette}</button>
        ${state.openMenu === 'tone' ? `<div class="menu" role="menu"><div class="who">${esc(txt.look)}</div>${toneMenuItems}</div>` : ''}
      </div>
      <div style="position:relative">
        <button type="button" class="icon-btn" id="btn-lang-menu" aria-label="${esc(txt.language)}" title="${esc(txt.language)}">${ICONS.globe}</button>
        ${state.openMenu === 'lang' ? `<div class="menu" role="menu"><div class="who">${esc(txt.language)}</div>${langMenuItems}</div>` : ''}
      </div>
      <button type="button" class="icon-btn" id="btn-user-modal" aria-label="${esc(txt.switchUser)}" title="${esc(txt.switchUser)}">${ICONS.user}</button>
    </div>
  </header>`;
}

function renderMain(txt, toneObj) {
  const sc = SCENARIOS[state.scenario];
  const scCopy = sc.copy[state.lang];
  const usedPct = Math.min(100, Math.round((sc.usedGB / sc.quotaGB) * 100));
  const meterCls = usedPct >= 95 ? 'crit' : usedPct >= 75 ? 'warn' : '';
  const initial = (state.userName.trim()[0] || 'U').toUpperCase();

  const ribbonHtml = state.ribbonOpen
    ? `<div class="theme-ribbon">
        <span class="theme-ribbon-label">${esc(txt.ribbonLabel)}</span>
        <div class="theme-pills">
          ${TONES.map(
            (t) => `<button type="button" class="tone-opt ${state.tone === t.id ? 'on' : ''}" data-tone="${t.id}">
              <span class="sw" style="--sw-a:${t.a};--sw-b:${t.b}"></span>
              <span>${esc(t.name[state.lang])}</span>
            </button>`,
          ).join('')}
        </div>
        <button type="button" class="btn sm ghost" id="btn-hide-ribbon">${esc(txt.hideRibbon)}</button>
      </div>`
    : `<div class="ribbon-restore"><button type="button" class="btn sm" id="btn-show-ribbon">${esc(txt.showRibbon)}</button></div>`;

  const helloHtml = `<div class="hello-card">
    <div class="hello-user">
      <div class="avatar" aria-hidden="true">${esc(initial)}</div>
      <div class="hello-meta">
        <div class="hello-top">
          <span>${esc(txt.hello(state.userName))}</span>
          <span class="badge accent">${esc(state.plan)}</span>
          <span class="badge ${sc.badgeTone}">${esc(scCopy.cat)}</span>
        </div>
        <div class="hello-sub">
          <span class="dot ${sc.id === 'quota' ? 'crit' : 'good'} live"></span>
          <span>${esc(txt.helloSub(state.plan, sc.node, sc.rtt))}</span>
        </div>
      </div>
    </div>
    <div class="hello-actions">
      <button type="button" class="btn sm" id="btn-switch-user">${ICONS.user}<span>${esc(txt.switchUser)}</span></button>
    </div>
  </div>`;

  const pageHeadHtml = `<div class="page-head">
    <div>
      <div class="crumb">${esc(txt.crumb)} · <span class="mono">${esc(sc.ruleTag)}</span></div>
      <h1>${esc(scCopy.headline(state.userName))}</h1>
      <div class="sub">${esc(scCopy.subNote)}</div>
    </div>
    <div class="actions">
      <button type="button" class="btn" id="btn-back">${ICONS.arrowLeft}<span>${esc(txt.btnBack)}</span></button>
      <a class="btn" href="#me" id="btn-portal">${ICONS.external}<span>${esc(txt.btnPortal)}</span></a>
      <button type="button" class="btn primary" id="btn-copy-diag">${ICONS.copy}<span>${esc(txt.btnCopyDiag)}</span></button>
    </div>
  </div>`;

  const kpisHtml = `<section class="kpis" aria-label="Session summary">
    <div class="kpi">
      <div class="v ellipsis" style="font-size:21px;line-height:1.35">${esc(sc.target)}</div>
      <div class="l">${esc(txt.kpi1Label)}</div>
      <div class="s"><span class="badge ${sc.badgeTone}">${esc(scCopy.cat)}</span></div>
    </div>
    <div class="kpi">
      <div class="v">${esc(sc.node)} <span class="unit">${esc(sc.rtt)}</span></div>
      <div class="l">${esc(txt.kpi2Label)}</div>
      <div class="s mono">${esc(sc.protocol)}</div>
    </div>
    <div class="kpi">
      <div class="v num">${sc.usedGB.toFixed(1)} <span class="unit">/ ${sc.quotaGB} GB (${usedPct}%)</span></div>
      <div class="l">${esc(txt.kpi3Label)}</div>
      <div class="s"><div class="meter ${meterCls}" style="margin-top:6px"><i style="width:${usedPct}%"></i></div></div>
    </div>
    <div class="kpi">
      <div class="v num">${esc(txt.onlineVal(3, 5))}</div>
      <div class="l">${esc(txt.kpi4Label)}</div>
      <div class="s"><span class="dot ${sc.id === 'quota' ? 'crit' : 'good'}" style="margin-right:6px"></span>${esc(sc.id === 'quota' ? txt.statusQuota : txt.statusNormal)}</div>
    </div>
  </section>`;

  const ruleKeys = Object.keys(sc.rules);
  if (!ruleKeys.includes(state.ruleTab)) state.ruleTab = ruleKeys[0];
  const currentRuleCode = sc.rules[state.ruleTab];

  const barsHtml = `<div class="burst-grid">
    <div class="burst-head"><b>${esc(scCopy.barsTitle)}</b></div>
    ${scCopy.bars
      .map(
        (b) => `<div class="burst-row">
          <div class="burst-head"><b>${esc(b.label)}</b><span>${esc(b.val)}</span></div>
          <div class="meter ${b.tone}"><i style="width:${b.pct}%"></i></div>
        </div>`,
      )
      .join('')}
  </div>`;

  const nodesHtml = `<div class="subhead">${esc(txt.nodesTitle)}</div>
    <div class="protos">
      ${sc.nodes
        .map(
          (n) => `<div class="proto">
            <div class="head">
              <span class="dot ${n.status} ${n.status === 'good' ? 'live' : ''}"></span>
              <b>${esc(n.name)}</b>
              <span class="badge push">${esc(n.rtt)}</span>
            </div>
            <div class="kv">
              <span>Proto</span><span class="mono">${esc(n.proto)}</span>
              <span>Load</span><span class="num">${esc(n.load)}</span>
            </div>
            <div class="cell-sub">${esc(n.note)}</div>
          </div>`,
        )
        .join('')}
    </div>`;

  const panel1Html = `<section class="panel">
    <div class="ph">
      <span class="pn">${esc(txt.p1Num)}</span>
      <h2 class="h">${esc(txt.p1Title)}</h2>
      <span class="pm"><span class="badge ${sc.badgeTone}">${esc(sc.ruleTag)}</span></span>
    </div>
    <p style="margin-top:0;line-height:1.65">${esc(scCopy.reason)}</p>
    ${barsHtml}
    <div class="subhead">${esc(txt.bypassTitle)}</div>
    <div class="tabs" role="tablist">
      ${ruleKeys
        .map((k) => `<button type="button" role="tab" aria-selected="${state.ruleTab === k}" data-ruletab="${esc(k)}">${esc(k)}</button>`)
        .join('')}
    </div>
    <div class="code">
      <button type="button" class="icon-btn sm" id="btn-copy-rule" title="Copy rule">${ICONS.copy}</button>${esc(currentRuleCode)}
    </div>
    ${nodesHtml}
  </section>`;

  const stripHtml = STRIP_30D.map((v) => `<i class="${v === 1 ? 'good' : v === 2 ? 'warn' : 'crit'}"></i>`).join('');

  const panel3Html = `<section class="panel">
    <div class="ph">
      <span class="pn">${esc(txt.p3Num)}</span>
      <h2 class="h">${esc(txt.p3Title)}</h2>
      <span class="pm">99.94% · 30d</span>
    </div>
    <div class="subhead" style="margin-top:0">${esc(txt.availLabel)}</div>
    <div class="strip" aria-label="30-day availability">${stripHtml}</div>
    <div class="subhead">${esc(txt.chartTitle)}</div>
    ${buildTrafficSVG()}
    <div class="subhead">${esc(txt.devicesTitle)}</div>
    <div class="list">
      ${DEVICES.map(
        (d) => `<div class="li">
          <span class="dot ${d.current ? 'good live' : 'good'}"></span>
          <div class="grow">
            <div class="cell-main">${esc(d.name)} ${d.current ? '<span class="badge accent">Current</span>' : ''}</div>
            <div class="cell-sub mono">${esc(d.ip)} · ${esc(d.node)}</div>
          </div>
          <span class="when">${esc(d.ago)}</span>
        </div>`,
      ).join('')}
    </div>
  </section>`;

  const panel2Html = `<section class="panel">
    <div class="ph">
      <span class="pn">${esc(txt.p2Num)}</span>
      <h2 class="h">${esc(txt.p2Title)}</h2>
      <span class="pm mono">blk_9f3a7c2e</span>
    </div>
    <table class="t kv-table">
      <tbody>
        <tr><td>${esc(txt.kvKeys.user)}</td><td><b>${esc(state.userName)}</b> <span class="muted mono">(sub_1042)</span></td></tr>
        <tr><td>${esc(txt.kvKeys.plan)}</td><td>${esc(state.plan)}</td></tr>
        <tr><td>${esc(txt.kvKeys.target)}</td><td class="mono">${esc(sc.target)}</td></tr>
        <tr><td>${esc(txt.kvKeys.category)}</td><td><span class="badge ${sc.badgeTone}">${esc(scCopy.cat)}</span></td></tr>
        <tr><td>${esc(txt.kvKeys.node)}</td><td>${esc(sc.node)} <span class="muted">(${esc(sc.rtt)})</span></td></tr>
        <tr><td>${esc(txt.kvKeys.protocol)}</td><td class="mono">${esc(sc.protocol)}</td></tr>
        <tr><td>${esc(txt.kvKeys.clientIp)}</td><td class="mono">198.51.100.24</td></tr>
        <tr><td>${esc(txt.kvKeys.rule)}</td><td class="mono">${esc(sc.ruleTag)}</td></tr>
        <tr><td>${esc(txt.kvKeys.trace)}</td><td class="mono">blk_9f3a7c2e</td></tr>
        <tr><td>${esc(txt.kvKeys.time)}</td><td class="mono">${esc(state.nowStr)}</td></tr>
        <tr><td>${esc(txt.kvKeys.privacy)}</td><td class="muted">${esc(txt.privacyVal)}</td></tr>
      </tbody>
    </table>
  </section>`;

  const appealSection = state.appealTicket
    ? `<div class="appeal-done">
        <b>${esc(txt.appealDoneTitle(state.appealTicket))}</b>
        <p>${esc(txt.appealDoneBody)}</p>
        <div><button type="button" class="btn sm" id="btn-appeal-reset">${esc(txt.appealReset)}</button></div>
      </div>`
    : `<form id="appeal-form">
        <div class="subhead" style="margin-top:4px">${esc(txt.appealTitle)}</div>
        <div class="pick">
          ${txt.appealTypes
            .map(
              (opt) => `<label class="${state.appealKind === opt.id ? 'on' : ''}">
                <input type="radio" name="appealKind" value="${opt.id}" ${state.appealKind === opt.id ? 'checked' : ''}>
                <div><b>${esc(opt.title)}</b><span class="hint">${esc(opt.desc)}</span></div>
              </label>`,
            )
            .join('')}
        </div>
        <div class="field" style="margin-top:12px">
          <textarea class="input" id="appeal-note" rows="2" maxlength="300" placeholder="${esc(txt.appealPlaceholder)}">${esc(state.appealNote)}</textarea>
        </div>
        <button type="submit" class="btn primary" style="width:100%">${esc(txt.appealSubmit)}</button>
      </form>`;

  const panel4Html = `<section class="panel">
    <div class="ph">
      <span class="pn">${esc(txt.p4Num)}</span>
      <h2 class="h">${esc(txt.p4Title)}</h2>
    </div>
    <div class="callout warn">
      ${ICONS.shield}
      <div>
        <b>${esc(txt.certHead)}</b>
        <div style="margin-top:4px">${esc(txt.certBody)}</div>
      </div>
    </div>
    ${appealSection}
  </section>`;

  const apiDrawerHtml = `<details class="api-spec">
    <summary>${ICONS.code}<span>${esc(txt.apiSummary)}</span></summary>
    <div class="code">
      <button type="button" class="icon-btn sm" id="btn-copy-api" title="Copy JSON">${ICONS.copy}</button>${esc(API_CONTRACT_JSON)}
    </div>
  </details>`;

  const footHtml = `<footer class="app-foot">
    <span>${esc(txt.footLeft)}</span>
    <span>${esc(txt.footRight)}</span>
  </footer>`;

  return `<main id="main">
    ${ribbonHtml}
    ${helloHtml}
    ${pageHeadHtml}
    ${kpisHtml}
    <div class="grid side">
      <div>${panel1Html}${panel3Html}</div>
      <div>${panel2Html}${panel4Html}</div>
    </div>
    ${apiDrawerHtml}
    ${footHtml}
  </main>`;
}

function renderModal(txt) {
  if (!state.modalOpen) return '';
  return `<div class="scrim" id="modal-scrim">
    <div class="modal" role="dialog" aria-modal="true" aria-labelledby="modal-title">
      <div class="modal-head">
        <h3 id="modal-title">${esc(txt.modalTitle)}</h3>
        <button type="button" class="icon-btn sm" id="btn-modal-close">${ICONS.close}</button>
      </div>
      <form id="user-form">
        <div class="modal-body">
          <div class="field">
            <label for="mock-user-input">${esc(txt.modalUserLabel)}</label>
            <input class="input" id="mock-user-input" value="${esc(state.userName)}" maxlength="32" required>
            <div class="row wrap" style="gap:6px;margin-top:4px">
              ${txt.presets.map((p) => `<button type="button" class="btn sm" data-preset="${esc(p)}">${esc(p)}</button>`).join('')}
            </div>
          </div>
          <div class="field">
            <label for="mock-plan-select">${esc(txt.modalPlanLabel)}</label>
            <select class="input" id="mock-plan-select">
              ${txt.plans.map((p) => `<option value="${esc(p)}" ${state.plan === p ? 'selected' : ''}>${esc(p)}</option>`).join('')}
            </select>
          </div>
        </div>
        <div class="modal-foot">
          <button type="button" class="btn ghost" id="btn-modal-cancel">${esc(txt.modalCancel)}</button>
          <button type="submit" class="btn primary">${esc(txt.modalApply)}</button>
        </div>
      </form>
    </div>
  </div>`;
}

function render() {
  syncHead();
  const txt = UI_TEXT[state.lang];
  const toneObj = TONES.find((t) => t.id === state.tone) || TONES[0];
  const app = document.getElementById('app');
  app.innerHTML = `${renderHeader(txt, toneObj)}${renderMain(txt, toneObj)}${renderModal(txt)}`;
  bindEvents();
}

function bindEvents() {
  document.querySelectorAll('[data-sc]').forEach((el) => {
    el.addEventListener('click', (e) => {
      e.preventDefault();
      state.scenario = validScenario(el.dataset.sc);
      state.appealTicket = '';
      state.openMenu = null;
      render();
    });
  });

  document.querySelectorAll('[data-tone]').forEach((el) => {
    el.addEventListener('click', () => {
      state.tone = validTone(el.dataset.tone);
      state.openMenu = null;
      render();
    });
  });

  document.querySelectorAll('[data-lang]').forEach((el) => {
    el.addEventListener('click', () => {
      state.lang = validLang(el.dataset.lang);
      state.openMenu = null;
      render();
    });
  });

  document.getElementById('brand-link')?.addEventListener('click', (e) => e.preventDefault());

  document.getElementById('btn-tone-menu')?.addEventListener('click', (e) => {
    e.stopPropagation();
    state.openMenu = state.openMenu === 'tone' ? null : 'tone';
    render();
  });
  document.getElementById('btn-lang-menu')?.addEventListener('click', (e) => {
    e.stopPropagation();
    state.openMenu = state.openMenu === 'lang' ? null : 'lang';
    render();
  });

  document.getElementById('btn-weather')?.addEventListener('click', () => {
    if (strandingCtrl) state.weather = strandingCtrl.toggleWeather();
    render();
  });

  document.getElementById('btn-hide-ribbon')?.addEventListener('click', () => {
    state.ribbonOpen = false;
    render();
  });
  document.getElementById('btn-show-ribbon')?.addEventListener('click', () => {
    state.ribbonOpen = true;
    render();
  });

  const openUserModal = () => {
    state.modalOpen = true;
    state.openMenu = null;
    render();
    document.getElementById('mock-user-input')?.focus();
  };
  document.getElementById('btn-user-modal')?.addEventListener('click', openUserModal);
  document.getElementById('btn-switch-user')?.addEventListener('click', openUserModal);

  const closeModal = () => {
    state.modalOpen = false;
    render();
  };
  document.getElementById('btn-modal-close')?.addEventListener('click', closeModal);
  document.getElementById('btn-modal-cancel')?.addEventListener('click', closeModal);
  document.getElementById('modal-scrim')?.addEventListener('click', (e) => {
    if (e.target.id === 'modal-scrim') closeModal();
  });
  document.querySelectorAll('[data-preset]').forEach((el) => {
    el.addEventListener('click', () => {
      const inp = document.getElementById('mock-user-input');
      if (inp) inp.value = el.dataset.preset;
    });
  });
  document.getElementById('user-form')?.addEventListener('submit', (e) => {
    e.preventDefault();
    const name = document.getElementById('mock-user-input')?.value.trim();
    const plan = document.getElementById('mock-plan-select')?.value;
    if (name) state.userName = name.slice(0, 32);
    if (plan) state.plan = plan;
    state.modalOpen = false;
    render();
  });

  document.getElementById('btn-back')?.addEventListener('click', () => {
    if (history.length > 1) history.back();
    else showToast(UI_TEXT[state.lang].btnBack);
  });

  document.getElementById('btn-portal')?.addEventListener('click', (e) => {
    e.preventDefault();
    showToast('/me 订阅页预览链接（生产环境跳转至用户自助门户）');
  });

  document.getElementById('btn-copy-diag')?.addEventListener('click', () => {
    const sc = SCENARIOS[state.scenario];
    const summary = [
      `User: ${state.userName} (sub_1042)`,
      `Plan: ${state.plan}`,
      `Target: ${sc.target}`,
      `Rule: ${sc.ruleTag}`,
      `Node: ${sc.node} (${sc.protocol})`,
      `Trace: blk_9f3a7c2e`,
      `Time: ${state.nowStr}`,
    ].join('\n');
    void copyText(summary);
  });

  document.querySelectorAll('[data-ruletab]').forEach((el) => {
    el.addEventListener('click', () => {
      state.ruleTab = el.dataset.ruletab;
      render();
    });
  });

  document.getElementById('btn-copy-rule')?.addEventListener('click', () => {
    const sc = SCENARIOS[state.scenario];
    void copyText(sc.rules[state.ruleTab] || '');
  });

  document.getElementById('btn-copy-api')?.addEventListener('click', () => {
    void copyText(API_CONTRACT_JSON);
  });

  document.querySelectorAll('input[name="appealKind"]').forEach((el) => {
    el.addEventListener('change', () => {
      state.appealKind = el.value;
      render();
    });
  });
  document.getElementById('appeal-note')?.addEventListener('input', (e) => {
    state.appealNote = e.target.value;
  });
  document.getElementById('appeal-form')?.addEventListener('submit', (e) => {
    e.preventDefault();
    state.appealTicket = `#APL-${Math.floor(1000 + Math.random() * 9000)}`;
    render();
    showToast(UI_TEXT[state.lang].appealDoneTitle(state.appealTicket));
  });
  document.getElementById('btn-appeal-reset')?.addEventListener('click', () => {
    state.appealTicket = '';
    state.appealNote = '';
    render();
  });
}

document.addEventListener('click', () => {
  if (state.openMenu) {
    state.openMenu = null;
    render();
  }
});

// Boot native worlds + initial render
startTimeDial();
startMcWorld();
strandingCtrl = startStrandingWorld();
render();
