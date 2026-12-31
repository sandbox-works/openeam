'use strict';

// ---------------------------------------------------------------------------
// Helper functions
// ---------------------------------------------------------------------------
const $ = (s, r = document) => r.querySelector(s);

function h(tag, props, ...kids) {
  const e = document.createElement(tag);
  if (props) {
    for (const [k, v] of Object.entries(props)) {
      if (v == null || v === false) continue;
      if (k === 'class') e.className = v;
      else if (k === 'text') e.textContent = v;
      else if (k === 'style') e.style.cssText = v; // via the DOM, not as an attribute (Content-Security-Policy)
      else if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
      else if (v === true) e.setAttribute(k, '');
      else e.setAttribute(k, v);
    }
  }
  for (const kid of kids.flat()) {
    if (kid == null || kid === false) continue;
    e.append(kid.nodeType ? kid : document.createTextNode(kid));
  }
  return e;
}

// Multi-tenant mode: check value of the tenant this page shows, its number
// and the generation of its data file ("2.0"); every request sends it, and
// the server answers 409 if another tab has switched the tenant or the
// tenant was restored or reset in the meantime (never reads or writes
// then).
let TENANT = 0;
const checkValueOf = tn => `${tn.id}.${tn.generation || 0}`;

// After the first 409 (tenant switched in another tab) the page is stale
// until it is reloaded: notice, content greyed out and not operable, and
// no further request with the old check value. Only requests without a
// tenant still go out (own account, choice of the tenant), without it.
let STALE = false;
const STALE_FREE = ['/api/auth/status', '/api/auth/logout', '/api/auth/tenant', '/api/auth/language', '/api/auth/password', '/api/texts'];
let STALE_TEXT = 'ui.text.tenant_changed'; // or ui.text.tenant_replaced, ui.text.tenant_archived

// The server says 'tenant switched', 'tenant replaced', 'tenant archived'
// or 'no tenant' in two forms: the UI endpoints with tenantChanged/
// tenantReplaced/tenantArchived/chooseTenant, /api/v1 in the problem form
// with code tenant_changed/tenant_replaced/tenant_archived/tenant_missing.
const tenantReplacedIn = (status, j) => status === 409 && (!!j.tenantReplaced || j.code === 'tenant_replaced');
const tenantArchivedIn = (status, j) => status === 409 && (!!j.tenantArchived || j.code === 'tenant_archived');
const tenantChangedIn = (status, j) => status === 409 && (!!j.tenantChanged || j.code === 'tenant_changed' || tenantReplacedIn(status, j) || tenantArchivedIn(status, j));
const staleKindOf = (status, j) => (tenantArchivedIn(status, j) ? 'archived' : tenantReplacedIn(status, j) ? 'replaced' : 'changed');
const tenantMissingIn = (status, j) => status === 403 && (!!j.chooseTenant || j.code === 'tenant_missing');

// kind: 'changed' (another tab), 'replaced' (restored or reset) or
// 'archived'; each has its own text.
const STALE_TEXTS = { changed: 'ui.text.tenant_changed', replaced: 'ui.text.tenant_replaced', archived: 'ui.text.tenant_archived' };
function markStale(kind) {
  if (STALE) return;
  STALE = true;
  STALE_TEXT = STALE_TEXTS[kind] || STALE_TEXTS.changed;
  $('#tenant-stale-text').dataset.t = STALE_TEXT; // also after a switch of the language
  $('#tenant-stale-text').textContent = t(STALE_TEXT);
  $('#tenant-stale').hidden = false;
  document.body.classList.add('stale-mode');
  for (const el of document.querySelectorAll('main, #panel, header.top nav')) el.inert = true;
  for (const d of document.querySelectorAll('dialog[open]')) if (d.id !== 'pw-dialog') d.close();
  $('#tenant-reload').focus();
}

async function api(path, opts) {
  const free = STALE_FREE.some(p => path.startsWith(p));
  if (STALE && !free) {
    const err = new Error(t(STALE_TEXT));
    err.status = 409; err.auth = true; err.field = '';
    throw err; // nothing goes out with the old check value
  }
  if (TENANT && !STALE) {
    opts = opts || {};
    opts.headers = { ...(opts.headers || {}), 'X-OpenEAM-Tenant': String(TENANT) };
  }
  let r;
  try {
    r = await fetch(path, opts);
  } catch (ex) {
    if (ex.name === 'AbortError') throw ex;
    throw new Error(t('ui.text.no_answer')); // the browser's own text is in its language
  }
  if (r.ok && opts && opts.raw) return r; // a file (apiDownload): the answer itself
  let j = {};
  try { j = await r.json(); } catch (_) { /* empty */ }
  const changed = tenantChangedIn(r.status, j), missing = tenantMissingIn(r.status, j);
  if (r.status === 401 && j.login) showAuth('login'); // session expired or logged out
  if (r.status === 403 && j.mustChange && ME) openPasswordDialog(true); // initial password
  if (changed) markStale(staleKindOf(r.status, j)); // switched in another tab, replaced or archived: reload
  if (missing && ME && !STALE) refreshTenantChoice(); // membership ended or none chosen
  if (!r.ok) {
    // stale page: its own text in the language of the page; a problem text
    // of /api/v1 is in the language of the browser
    const err = new Error(changed ? t(STALE_TEXT) : j.error || j.detail || t('ui.text.http_error', { status: r.status }));
    err.field = j.field || '';
    err.status = r.status;
    err.auth = (r.status === 401 && !!j.login) || (r.status === 403 && !!j.mustChange) || // login page or password dialog is already visible
      changed || missing; // notice or choice of the tenant is visible
    throw err;
  }
  return j;
}
const postJSON = (path, body) => api(path, {
  method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body),
});

const pad = n => String(n).padStart(2, '0');
const isoDate = d => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
const TODAY = isoDate(new Date());

// Date, number, sorting and singular/plural via Intl after _meta.locale
// of the language file; set in loadTexts.
let LOCALE = 'de-DE';
let DATE_FMT = null, DATETIME_FMT = null, DATETIME_LONG_FMT = null, MONTH_FMT = null, MONTH_LONG_FMT = null, MONTH_YEAR_FMT = null, NUM_FMT = null, COLL = null, PLURAL = null;
function setLocale(locale) {
  try { new Intl.DateTimeFormat(locale); } catch (_) { locale = 'de-DE'; } // unknown value: like German
  LOCALE = locale;
  DATE_FMT = new Intl.DateTimeFormat(locale, { day: '2-digit', month: '2-digit', year: 'numeric', timeZone: 'UTC' });
  DATETIME_FMT = new Intl.DateTimeFormat(locale, { dateStyle: 'short', timeStyle: 'short' });
  DATETIME_LONG_FMT = new Intl.DateTimeFormat(locale, { dateStyle: 'short', timeStyle: 'medium' });
  MONTH_FMT = new Intl.DateTimeFormat(locale, { month: 'short', timeZone: 'UTC' });
  MONTH_LONG_FMT = new Intl.DateTimeFormat(locale, { month: 'long', year: 'numeric', timeZone: 'UTC' });
  MONTH_YEAR_FMT = new Intl.DateTimeFormat(locale, { month: 'short', year: '2-digit', timeZone: 'UTC' });
  NUM_FMT = new Intl.NumberFormat(locale);
  COLL = new Intl.Collator(locale);
  PLURAL = new Intl.PluralRules(locale);
}
setLocale(LOCALE);
// Date YYYY-MM-DD in the form of the language (German 31.12.2026, English 31/12/2026)
function fmtDate(iso) {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(iso || '');
  return m ? DATE_FMT.format(new Date(Date.UTC(+m[1], +m[2] - 1, +m[3]))) : (iso || '');
}
// Short timestamp (08.11.26, 20:55), empty: 'never'
const fmtDateTime = iso => (iso ? DATETIME_FMT.format(new Date(iso)) : t('ui.text.never'));
const fmtNum = n => NUM_FMT.format(n);
// Comparison for sorting according to the language
const cmp = (a, b) => COLL.compare(a || '', b || '');

// ---------------------------------------------------------------------------
// State
// ---------------------------------------------------------------------------
// Model keys and texts of the language file come from the server
// (/api/state: keys, texts; model.go, texts.go). No model name appears here
// as text (TestNoModelNamesInCode); comparisons only with K.…, display texts
// only via t().
let K = null, TX = {};
const hasT = key => Object.prototype.hasOwnProperty.call(TX, key);
// t returns the text of a key with named placeholders ({name}); numbers
// appear according to the language. If there is a value n and key.one/key.other,
// the form after Intl.PluralRules applies.
function t(key, params) {
  if (params && typeof params.n === 'number') {
    const form = key + '.' + PLURAL.select(params.n);
    if (hasT(form)) key = form;
    else if (hasT(key + '.other')) key += '.other';
  }
  const s = hasT(key) ? TX[key] : key;
  if (!params) return s;
  // one pass: inserted values containing {…} stay unchanged
  return s.replace(/\{([a-z_]+)\}/g, (p, k) => (k in params ? (typeof params[k] === 'number' ? fmtNum(params[k]) : String(params[k])) : p));
}
// tShort: short form in narrow places, otherwise the long form
const tShort = key => (hasT(key + '.short') ? t(key + '.short') : t(key));

// Language file from the server (GET /api/texts, the same file as in the server) and
// fixed texts of the page (data-t, data-t-title, data-t-placeholder,
// data-t-aria-label in index.html).
let LANG = '', LANGS = [];
async function loadTexts(lang) {
  TX = await api('/api/texts?lang=' + encodeURIComponent(lang || ''));
  LANG = lang || '';
  setLocale(TX['_meta.locale'] || 'de-DE');
  document.documentElement.lang = LOCALE;
  applyStatic(document);
}
function applyStatic(root) {
  for (const el of root.querySelectorAll('[data-t]')) el.textContent = t(el.dataset.t);
  for (const [attr, data] of [['title', 'tTitle'], ['placeholder', 'tPlaceholder'], ['aria-label', 'tAriaLabel']]) {
    for (const el of root.querySelectorAll(`[data-t-${attr}]`)) el.setAttribute(attr, t(el.dataset[data]));
  }
  document.title = t('ui.heading.app') + ' – ' + t('ui.label.subtitle');
}
const tAttr = n => t('attr.' + n);
const tEnum = (a, v) => (v ? t('enum.' + a + '.' + v) : '');
const tRel = n => t('rel.' + n);
const tInv = n => t('rel.' + n + '.inverse');
const tRelAttr = n => t('relattr.' + n);
// Display text of a value: choice values via the language file, everything else unchanged
function tVal(defs, a, v) {
  const ad = (defs || []).find(x => x.name === a);
  return ad && ad.kind === 'enum' && v ? tEnum(a, v) : v;
}

// Lists from the keys, once after the first /api/state
let LAYERS = [], LIFECYCLE = [], MAINT_NEVER = [], IFACE = [], SEVERITIES = [], AREA_GAPS = [], DRIVER_GAPS = [], PSTATUS = [], WK_ICON = {}, PF_ATTRS = [];
function initModel() {
  if (K) return;
  K = S.keys;
  // types: the element types with a tile in the row; stakeholders stand in
  // the strategy row
  LAYERS = [K.type.strategy, K.type.capability, K.type.application, K.type.it_system, K.type.hardware]
    .map(id => ({ id, label: tShort('type.' + id), long: t('type.' + id), types: id === K.type.strategy ? [id, K.type.stakeholder] : [id] }));
  LIFECYCLE = [K.lifecycle.planned, K.lifecycle.active, K.lifecycle.phasing_out, K.lifecycle.retired];
  MAINT_NEVER = [K.rel.affects, K.rel.serves];
  IFACE = [K.relattr.direction, K.relattr.protocol, K.relattr.exchange_format, K.relattr.mode_and_frequency, K.relattr.data_objects];
  SEVERITIES = [K.severity.high, K.severity.medium, K.severity.low];
  AREA_GAPS = [K.gap.no_business_unit, K.gap.ring];
  DRIVER_GAPS = [K.gap.driver_without_goal]; // kind 14 only when there are drivers
  PSTATUS = [K.status.planned, K.status.in_progress, K.status.completed, K.status.on_hold];
  WK_ICON = { [K.effect.new]: '＋', [K.effect.changes]: '↻', [K.effect.replaces]: '⊖', [K.effect.retires]: '✕' };
  PF_ATTRS = [K.attr.business_value, K.attr.technical_quality, K.attr.portfolio_decision, K.attr.assessment_note];
  RM.status = new Set([K.status.planned, K.status.in_progress, K.status.on_hold]);
  NEW.type = K.type.application;
  F.mode = K.mode.current;
  MANUAL = K.source.manual;
}

let S = null;                 // state from the server
let byKey = {}, outR = {}, inR = {}, typeDef = {}, relById = {};
let hoverKey = null;
let sel = null;               // clicked element
const F = { mode: '', date: TODAY, pick: '', from: '', color: 'lifecycle', resp: '', area: '', areaSub: true, lc: new Set(), lead: 12, lines: true, proj: '', mine: false, only: false };

const val = (e, a) => (e && e.attrs[a] ? e.attrs[a].v : '');
const nameOf = k => (byKey[k] ? val(byKey[k], K.attr.name) || k : k);

function index() {
  byKey = {}; outR = {}; inR = {}; typeDef = {}; relById = {};
  for (const e of S.elements) byKey[e.key] = e;
  for (const r of S.relations) {
    relById[r.id] = r;
    (outR[r.from] = outR[r.from] || []).push(r);
    (inR[r.to] = inR[r.to] || []).push(r);
  }
  for (const el of S.types) typeDef[el.id] = el;
}

async function load() {
  S = await api(`/api/state?lead=${F.lead}&date=${TODAY}`);
  initModel();
  index();
  resolvePlanPick();
  await loadPicture();
  refreshFilters();
  // The fields show the filter state F, not a value the browser put back
  // after a reload (Firefox keeps old field values after logging out).
  syncMapControls();
  $('#f-lines').checked = F.lines;
  $('#f-lead').value = $('#g-lead').value = $('#pm-lead').value = F.lead;
  renderMap();
  renderRoadmap();
  renderLog();
  if (!$('#view-gaps').hidden) renderGaps();
  renderGraph();
  renderPortfolio();
  $('#f-mine-text').textContent = t('ui.label.only_mine_count', { n: Object.keys(S.mine || {}).length });
  $('#f-mine').checked = $('#g-mine').checked = $('#pm-mine').checked = F.mine;
  $('#summary').textContent = S.elements.length
    ? t('ui.text.summary', { elements: t('ui.text.count_elements', { n: S.elements.length }), relations: t('ui.text.count_relations', { n: S.relations.length }) })
    : t('ui.text.no_data');
  syncTopHeight();
}


// ---------------------------------------------------------------------------
// Derived values
// ---------------------------------------------------------------------------
// Location, operating mode and protection need are computed by the server (derive.go);
// only looked up here.
const derivedOf = k => (S && S.derived && S.derived[k]) || {};
const locationOf = k => derivedOf(k).location || null;

function topCap(k) {
  for (let i = 0; i < 10; i++) {
    const p = (outR[k] || []).find(r => r.type === K.rel.part_of);
    if (!p) return k;
    k = p.to;
  }
  return k;
}

// Marks of the map (end of support, need for action, gaps) are
// computed by the server with the same rule as the gap analysis (gaps.go,
// mapMarks), with the lead time F.lead; only looked up here.
const marksOf = e => (S && S.marks && S.marks[e.key]) || {};
const actionOf = e => marksOf(e).action || '';
// ⚠ always applies to today. In the target state this is stated, and for an
// element that is dropped by an initiative, the initiative with its date.
function actionText(e, mark = '') {
  const need = actionOf(e);
  if (!need || !P || P.mode !== K.mode.target) return need && mark + need;
  const lv = picOf(e).leaves;
  return t('ui.text.today', { text: mark + need }) + (lv ? ' · ' + t('ui.text.leaves_with', { initiative: lv.initiative, date: fmtDate(lv.end) }) : '');
}
const gapOf = e => (marksOf(e).gaps || []).join('; ');
// Gaps 10 to 13 of an initiative, texts from the server, for the roadmap
const planGapsOf = e => marksOf(e).plan || [];
// Gaps, like ⚠, always apply to today; in the target state this is stated.
function gapText(e) {
  const gap = gapOf(e);
  if (!gap) return gap;
  const s = t('ui.text.gap', { gap });
  return P && P.mode === K.mode.target ? t('ui.text.today', { text: s }) : s;
}

const relCount = k => (outR[k] || []).length + (inR[k] || []).length;

const conflictsOf = e => Object.entries(e.attrs).filter(([, a]) => a.alt && a.alt.length);

// The picture (current state today or target state at the reference date) is computed by the server
// (picture.go): which elements exist, effect of initiatives, derived criticality.
let P = null, picSeq = 0;
// The difference view shows the target state at the reference date
// with the plan comparison from the server (/api/compare, compare.go:
// target state today against the target state at the reference date);
// the UI only looks it up (diffOf, gapDiffsOf), like marks.
let C = null, CX = null;
const picMode = () => (F.mode === K.mode.compare ? K.mode.target : F.mode);
async function loadPicture() {
  const seq = ++picSeq;
  const diff = F.mode === K.mode.compare;
  const [pic, cmpRes] = await Promise.all([
    api('/api/picture?' + new URLSearchParams({ mode: picMode(), date: F.date, today: TODAY })),
    diff ? api('/api/compare?' + new URLSearchParams({ from: compareFrom(), to: F.date, lead: F.lead })) : null,
    needPortfolio() ? loadPortfolio() : null,
  ]);
  if (seq !== picSeq) return false; // only the response to the last request counts
  P = pic;
  C = cmpRes;
  CX = C ? indexCompare(C) : null;
  return true;
}
// Portfolio (/api/portfolio, portfolio.go): suggestion, hints, supporting
// facts and what implements a decision are computed by the server for the
// picture shown; the UI only looks them up. With many elements that takes a
// moment, so it is fetched only where something shows it, and again after
// every change of the data, the picture or the lead time.
let PF = { id: '', state: null, items: {}, report: null, err: '' }, pfWait = null;
const pfType = e => !!e && S.portfolioTypes.includes(e.type);
const pfId = () => [picMode(), picMode() === K.mode.target ? F.date : '', F.lead].join('|');
const pfFresh = () => PF.state === S && PF.id === pfId();
const pfOf = k => (pfFresh() && PF.items[k]) || null;
// whether something visible needs the portfolio
function needPortfolio() {
  if (!$('#view-portfolio').hidden || F.color === 'portfolio') return true;
  return !!sel && pfType(byKey[sel]) && !$('#panel').hidden && !!PS.open.portfolio;
}
// loadPortfolio never throws: an error is kept in PF.err and shown in its
// place, the next use tries again. False: data or picture changed meanwhile.
async function loadPortfolio() {
  if (pfFresh() && !PF.err) return true;
  const id = pfId(), state = S;
  if (!pfWait || pfWait.id !== id || pfWait.state !== state) {
    const p = new URLSearchParams({ mode: picMode(), lead: F.lead });
    if (picMode() === K.mode.target) p.set('date', F.date);
    pfWait = { id, state, done: api('/api/portfolio?' + p).then(report => ({ report, err: '' }), ex => ({ report: null, err: ex.message })) };
  }
  const wait = pfWait, res = await wait.done;
  if (pfWait === wait) pfWait = null;
  if (S !== state || pfId() !== id) return false;
  PF = { id, state, report: res.report, err: res.err, items: {} };
  for (const it of res.report ? res.report.items : []) PF.items[it.key] = it;
  return true;
}
// wantPortfolio fetches it if needed and then redraws only what shows it; a
// field being edited in the side panel keeps what was typed.
async function wantPortfolio() {
  if ((pfFresh() && !PF.err) || !await loadPortfolio()) return;
  renderPortfolio();
  if (F.color === 'portfolio') { renderMap(); renderGraph(); }
  const box = $('#panel-portfolio');
  if (box && sel && byKey[sel]) box.replaceWith(portfolioBox(byKey[sel]));
}

// Lookup tables of the comparison: element -> {kind, item}, element -> gap changes
function indexCompare(c) {
  const el = {}, gaps = {};
  for (const [kind, list] of [['gone', c.gone], ['new', c.new], ['changed', c.changed]]) for (const it of list) el[it.key] = { kind, item: it };
  for (const [kind, list] of [['closed', c.gaps.closed], ['new', c.gaps.new], ['changed', c.gaps.changed]]) {
    for (const g of list) (gaps[g.key] = gaps[g.key] || []).push({ kind, gap: g });
  }
  return { el, gaps };
}
const diffOf = e => (CX && CX.el[e.key]) || null;
const gapDiffsOf = e => (CX && CX.gaps[e.key]) || [];
const DIFF_ICON = { gone: '−', new: '+', changed: '↻' };
const DIFF_TEXT = { gone: 'ui.text.diff_gone', new: 'ui.text.diff_new', changed: 'ui.text.diff_changed' };
// 'Removed by 30.06.2028: “Introduce new ERP” (V-001, replaces, end 31.12.2027)'
function diffText(e) {
  const d = diffOf(e);
  if (!d) return '';
  const it = d.item;
  const by = it.initiatives.length
    ? it.initiatives.map(x => t('ui.text.diff_initiative', { name: x.name, initiative: x.initiative, effect: tEnum(K.relattr.effect, x.effect), date: fmtDate(x.end) })).join(t('ui.text.list_sep'))
    : it.reason;
  return t(DIFF_TEXT[d.kind], { date: fmtDate(C.to), by });
}
// one line per gap change, new gaps with their cause from the server
function gapDiffText(x) {
  const g = x.gap, date = fmtDate(C.to);
  if (x.kind === 'closed') return t('ui.text.diff_gap_closed', { date, gap: g.text });
  if (x.kind === 'changed') return t('ui.text.diff_gap_severity', { date, before: t('severity.' + g.before), after: t('severity.' + g.after), gap: g.text });
  return g.cause ? t('ui.text.diff_gap_new_cause', { date, gap: g.text, cause: g.cause }) : t('ui.text.diff_gap_new', { date, gap: g.text });
}
const picOf = e => (P && P.elements[e.key]) || { in: true };
// Lifecycle for display, colour and filter: in the target state the server's
// value ('Active' instead of a stored 'Planned'), otherwise the stored one.
const lcOf = e => picOf(e).lifecycle || val(e, K.attr.lifecycle_status);

// Plan states: name and reference date from /api/state
// (S.plans, sorted by the server). The content of a plan state is the
// target state at its date; the UI only looks up the date (F.pick holds
// 'plan:<id>', a date for an initiative, or '' for a freely chosen date).
const PLAN_PICK = 'plan:';
const plansOf = () => (S && S.plans) || [];
const planOfPick = pick => (pick && pick.startsWith(PLAN_PICK) && plansOf().find(p => p.id === pick.slice(PLAN_PICK.length))) || null;
const pickedPlan = () => (F.mode !== K.mode.current ? planOfPick(F.pick) : null);
// After every load: a chosen plan state brings its current date; one that
// no longer exists (deleted elsewhere) falls back to 'freely chosen date'
// with the date kept, without a message.
function resolvePlanPick() {
  if (F.from && !planOfPick(F.from)) F.from = ''; // 'Compare from' falls back to today
  if (!F.pick.startsWith(PLAN_PICK)) return;
  const p = planOfPick(F.pick);
  if (p) F.date = p.date; else F.pick = '';
}
// 'Compare from' in the difference view: today or a plan state; the
// date of the plan state is only looked up, the comparison is the server's.
const fromPlan = () => planOfPick(F.from);
const compareFrom = () => (fromPlan() ? fromPlan().date : TODAY);
function renderFromCtl() {
  const plans = plansOf();
  $('#f-from').replaceChildren(h('option', { value: '', text: t('ui.option.compare_today') }),
    plans.length ? h('optgroup', { label: t('ui.option.group_plans') },
      plans.map(p => h('option', { value: PLAN_PICK + p.id, text: t('ui.option.plan', { name: p.name, date: fmtDate(p.date) }) }))) : null);
  $('#f-from').value = fromPlan() ? F.from : '';
  $('#f-from-wrap').hidden = F.mode !== K.mode.compare;
}

// A plan state chosen as 'Target state after' or 'Compare from' may have been
// changed or deleted in another browser since the last load: before the
// picture is fetched, the list of plan states is read again (only the list,
// GET /api/v1/plans, readable with a session) and checked like after a load.
const usesPlan = () => F.mode !== K.mode.current && (F.pick.startsWith(PLAN_PICK) || (F.mode === K.mode.compare && !!F.from));
async function refreshPlans() {
  try {
    S.plans = (await api('/api/v1/plans')).items || [];
  } catch (_) { return false; } // keep the list of the last load
  resolvePlanPick();
  return true;
}

// Fetch the picture again after a change of view or reference date, then redraw
async function pictureChanged() {
  const fresh = usesPlan() && await refreshPlans();
  if (!await loadPicture()) return;
  if (fresh) { syncMapControls(); syncGraphControls(); }
  refreshAreas();
  renderMap(); renderGraph(); renderPortfolio();
  if (sel && !$('#panel').hidden) renderPanel(sel);
}

// Criticality: own value first, otherwise the one derived by the server
// (IT systems and hardware, crit.go: highest value via "runs on" and "is located in").
function critOf(e) {
  const own = val(e, K.attr.criticality);
  const c = picOf(e).crit;
  if (own) return { v: own, derived: false };
  if (c) return { v: c.value, derived: true, text: c.text };
  return { v: '', derived: false };
}

// ---------------------------------------------------------------------------
// Filter
// ---------------------------------------------------------------------------
// Whether the element exists in the picture is decided by the server; here only the display filters.
function visible(e) {
  const d = diffOf(e);
  if (!picOf(e).in && !(d && d.kind === 'gone')) return false; // the difference view also shows what is removed
  if (CX && F.only && !d && !gapDiffsOf(e).length) return false;
  return shownBy(e);
}

// The display filters shared by map, graph and portfolio
function shownBy(e) {
  const lc = lcOf(e) || '–';
  if (F.lc.size && !F.lc.has(lc)) return false;
  if (F.resp && val(e, K.attr.responsible) !== F.resp) return false;
  if (F.area && !areaShown(e)) return false;
  if (F.mine && !mineOf(e.key)) return false;
  return true;
}

// Business units (business_units.go): who uses an element, the list of
// units and the number of units are computed by the server in the picture; here only
// looked up. Filter like areaShown in the server (graph): elements that the
// unit uses, goals via the contributing capabilities; without
// sub-units only what it uses itself (sub = only via sub-units).
const usersOf = e => picOf(e).users || [];
const unitsOf = () => (P && P.units) || [];
const unitOf = k => unitsOf().find(u => u.key === k) || null;
function areaShown(e) {
  if (e.type === K.type.business_unit) {
    const u = unitOf(F.area);
    return e.key === F.area || (F.areaSub && !!u && u.subunits.includes(e.key));
  }
  const pe = picOf(e);
  return [...(pe.users || []), ...(pe.contributors || [])].some(u => u.key === F.area && (F.areaSub || !u.sub));
}
// 'Sales (via Sales back office)'; without reasons only the name (IT systems, hardware)
const useText = (u, why = true) => u.name + (why ? ' ' + t('ui.text.paren', { text: u.via.join('; ') }) : '') + (u.planned ? ' ' + t('ui.text.planned') : '');

// Choice 'Business unit' (map and graph) from the server's list,
// indented by hierarchy
function refreshAreas() {
  const units = unitsOf();
  if (F.area && !unitOf(F.area)) F.area = '';
  for (const id of ['#f-area', '#gr-area', '#pm-area']) {
    $(id).replaceChildren(h('option', { value: '', text: t('ui.option.all') }),
      ...units.map(u => h('option', { value: u.key, text: '\u2003'.repeat(u.depth) + u.name + (u.planned ? ' ' + t('ui.text.planned') : '') })));
    $(id).value = F.area;
  }
  for (const id of ['#f-area-sub', '#gr-area-sub', '#pm-area-sub']) $(id).checked = F.areaSub;
  for (const id of ['#f-area-wrap', '#gr-area-wrap', '#pm-area-wrap']) $(id).hidden = !units.length;
  $('#f-area-open').hidden = !F.area;
}

function refreshFilters() {
  const resp = [...new Set(S.elements.map(e => val(e, K.attr.responsible)).filter(Boolean))].sort(cmp);
  const sel = $('#f-resp');
  const keep = F.resp;
  sel.replaceChildren(h('option', { value: '', text: t('ui.option.all') }), ...resp.map(r => h('option', { value: r, text: r })));
  sel.value = resp.includes(keep) ? keep : '';
  F.resp = sel.value;
  for (const id of ['#gr-resp', '#pm-resp']) {
    $(id).replaceChildren(h('option', { value: '', text: t('ui.option.all') }), ...resp.map(r => h('option', { value: r, text: r })));
    $(id).value = F.resp;
  }
  refreshAreas();
  const projs = S.elements.filter(e => e.type === K.type.initiative).sort((a, b) => (val(a, K.attr.start_date) || '9').localeCompare(val(b, K.attr.start_date) || '9'));
  const ps = $('#f-proj');
  ps.replaceChildren(h('option', { value: '', text: t('ui.option.none') }), ...projs.map(p => h('option', { value: p.key, text: val(p, K.attr.name) || p.key })));
  ps.value = projs.some(p => p.key === F.proj) ? F.proj : '';
  F.proj = ps.value;
  for (const id of ['#f-lc', '#gr-lc', '#pm-lc']) {
    $(id).replaceChildren(...[...LIFECYCLE, '–'].map(l => {
      const cb = h('input', { type: 'checkbox', checked: F.lc.has(l), 'data-lc': l });
      cb.addEventListener('change', () => {
        cb.checked ? F.lc.add(l) : F.lc.delete(l);
        for (const o of document.querySelectorAll(`#f-lc input, #gr-lc input, #pm-lc input`)) o.checked = F.lc.has(o.dataset.lc);
        renderMap(); renderGraph(); renderPortfolio();
      });
      return h('label', null, cb, l === '–' ? t('ui.option.unspecified') : tEnum(K.attr.lifecycle_status, l));
    }));
  }
}

function bindFilters() {
  $('#f-mode').addEventListener('change', e => {
    F.mode = e.target.value;
    syncMapControls();
    pictureChanged();
  });
  $('#f-date').value = F.date;
  $('#f-date').addEventListener('change', e => { F.date = e.target.value || TODAY; F.pick = ''; pictureChanged(); });
  for (const id of ['#f-pick', '#gr-pick', '#pm-pick']) {
    $(id).addEventListener('change', e => {
      F.pick = e.target.value;
      const plan = planOfPick(F.pick);
      if (plan) F.date = plan.date; else if (F.pick) F.date = F.pick;
      syncMapControls(); syncGraphControls(); pictureChanged();
    });
  }
  $('#f-from').addEventListener('change', e => { F.from = e.target.value; pictureChanged(); });
  for (const id of ['#f-plans', '#gr-plans', '#pm-plans']) $(id).addEventListener('click', openPlans);
  $('#pd-remember').addEventListener('click', rememberPlan);
  $('#pd-close').addEventListener('click', () => $('#plans-dialog').close());
  $('#pd-cancel').addEventListener('click', () => { showPlanForm(null); $('#pd-remember').focus(); });
  $('#pd-form').addEventListener('submit', savePlan);
  $('#f-only').addEventListener('change', e => { F.only = e.target.checked; renderMap(); });
  $('#f-color').addEventListener('change', e => setColor(e.target.value));
  $('#f-resp').addEventListener('change', e => { F.resp = e.target.value; renderMap(); });
  for (const id of ['#f-mine', '#g-mine', '#pm-mine']) {
    $(id).addEventListener('change', e => {
      F.mine = e.target.checked;
      $('#f-mine').checked = $('#g-mine').checked = $('#pm-mine').checked = F.mine;
      renderMap(); renderPortfolio();
      if (!$('#view-gaps').hidden) renderGaps();
    });
  }
  $('#f-area').addEventListener('change', e => { F.area = e.target.value; refreshAreas(); renderMap(); });
  $('#f-area-sub').addEventListener('change', e => { F.areaSub = e.target.checked; refreshAreas(); renderMap(); });
  $('#f-area-open').addEventListener('click', () => { if (F.area) select(F.area); });
  $('#f-lead').addEventListener('change', e => {
    F.lead = Math.max(1, Math.min(60, parseInt(e.target.value, 10) || 12));
    e.target.value = F.lead;
    $('#g-lead').value = F.lead;
    reloadPanel(sel); // marks with the new lead time from the server
  });
  $('#f-proj').addEventListener('change', e => { F.proj = e.target.value; renderMap(); });
  $('#f-lines').addEventListener('change', e => { F.lines = e.target.checked; highlight(hoverKey || sel); });
  $('#f-reset').addEventListener('click', () => {
    Object.assign(F, { mode: K.mode.current, date: TODAY, pick: '', from: '', color: 'lifecycle', resp: '', area: '', areaSub: true, lc: new Set(), lead: 12, lines: true, proj: '', mine: false, only: false });
    $('#f-proj').value = '';
    $('#f-only').checked = false; $('#f-only-wrap').hidden = true; $('#f-from-wrap').hidden = true;
    $('#f-lines').checked = true;
    $('#f-mode').value = K.mode.current; $('#f-color').value = 'lifecycle'; $('#f-lead').value = 12;
    $('#f-date').value = TODAY; $('#f-date-wrap').hidden = true;
    $('#f-mine').checked = $('#g-mine').checked = $('#pm-mine').checked = false;
    refreshFilters(); pictureChanged();
  });
}

// ---------------------------------------------------------------------------
// Colours
// ---------------------------------------------------------------------------
const GREY = '#c5c9d0';
const COLORS = {
  lifecycle: {
    title: () => t('ui.label.lifecycle'),
    colors: () => ({ [K.lifecycle.active]: '#2f9e6b', [K.lifecycle.planned]: '#3b7dd8', [K.lifecycle.phasing_out]: '#e08a00', [K.lifecycle.retired]: '#6f7782' }),
    items: () => [...Object.entries(COLORS.lifecycle.colors()).map(([v, c]) => [tEnum(K.attr.lifecycle_status, v), c]), [t('ui.option.unspecified'), GREY]],
    of: e => COLORS.lifecycle.colors()[lcOf(e)] || GREY,
  },
  crit: {
    title: () => tAttr(K.attr.criticality),
    colors: () => ({ [K.crit.low]: '#8bbf9f', [K.crit.important]: '#e0a526', [K.crit.business_critical]: '#d64545' }),
    items: () => [...Object.entries(COLORS.crit.colors()).map(([v, c]) => [tEnum(K.attr.criticality, v), c]), [t('ui.legend.no_value'), GREY]],
    of: e => COLORS.crit.colors()[critOf(e).v] || GREY,
  },
  maturity: {
    title: () => t('ui.legend.maturity'),
    items: () => [['1', '#dbe9f9'], ['2', '#b4d1f1'], ['3', '#86b3e6'], ['4', '#4d8dd6'], ['5', '#1f63b8'], [t('ui.legend.no_value'), GREY]],
    of: e => ({ '1': '#dbe9f9', '2': '#b4d1f1', '3': '#86b3e6', '4': '#4d8dd6', '5': '#1f63b8' }[val(e, K.attr.maturity)] || GREY),
  },
  support: {
    title: () => t('ui.option.color_support'),
    items: () => [[t('ui.legend.support_expired'), '#d64545'], [t('ui.legend.support_soon'), '#e08a00'], [t('ui.legend.support_later'), '#2f9e6b'], [t('ui.legend.no_value'), GREY]],
    of: e => ({ expired: '#d64545', soon: '#e08a00', later: '#2f9e6b' }[(marksOf(e).support || {}).status] || GREY),
  },
  areas: {
    title: () => t('ui.legend.areas'),
    items: () => [[t('ui.legend.areas_none'), GREY], [t('ui.legend.areas_one'), '#3b7dd8'], [t('ui.legend.areas_many'), '#8e44ad']],
    of: e => { const n = picOf(e).areas || 0; return n === 0 ? GREY : n === 1 ? '#3b7dd8' : '#8e44ad'; },
  },
  portfolio: {
    title: () => tAttr(K.attr.portfolio_decision),
    items: () => [...S.portfolioFields.map(f => [decisionText(f.decision), pfColor(f.decision)]), [t('ui.legend.pf_neither'), GREY]],
    of: e => { const it = pfOf(e.key); return pfColor(it && (it.decision || it.suggestion)); },
  },
};

// setColor changes the colour mode of map and graph. The portfolio is
// fetched first, so that the tiles do not turn grey in between.
async function setColor(mode) {
  F.color = mode;
  if (mode === 'portfolio') await loadPortfolio();
  syncMapControls(); renderMap(); renderGraph();
}

function renderLegend(target = '#legend') {
  const c = COLORS[F.color];
  $(target).replaceChildren(...[
    h('span', { text: t('ui.legend.title', { title: c.title() }) }),
    ...(typeof c.items === 'function' ? c.items() : c.items).map(([l, col]) => h('span', { class: 'item' }, h('span', { class: 'sw', style: `background:${col}` }), l)),
    F.color === 'crit' ? h('span', { class: 'item', title: t('ui.hint.crit_derived', { runs_on: tRel(K.rel.runs_on), located_in: tRel(K.rel.located_in) }) },
      h('span', { class: 'sw derived', style: 'background:repeating-linear-gradient(45deg,#d64545 0 2px,transparent 2px 4px)' }), t('ui.legend.crit_derived')) : null,
    F.color === 'portfolio' ? h('span', { class: 'item' },
      h('span', { class: 'sw derived', style: 'background:repeating-linear-gradient(45deg,currentColor 0 2px,transparent 2px 4px)' }), t('ui.legend.pf_hatched')) : null,
    F.color === 'portfolio' && pfFresh() && PF.err ? h('span', { class: 'item', role: 'alert', text: t('ui.text.pf_failed', { error: PF.err }) }) : null,
    h('span', { class: 'sep' }),
    h('span', { class: 'item' }, h('span', { class: 'badge warn', text: '⚠' }), t('ui.legend.action')),
    h('span', { class: 'item' }, h('span', { class: 'badge conf', text: '≠' }), t('ui.legend.conflict')),
    h('span', { class: 'item' }, h('span', { class: 'sw', style: 'background:none;border:1px dashed currentColor;width:14px' }), t('ui.legend.dashed')),
    h('span', { class: 'sep' }),
    h('span', { class: 'item' }, h('span', { class: 'ln-sample' }), t('ui.legend.line')),
    h('span', { class: 'item' }, h('span', { class: 'ln-sample exch' }), t('ui.legend.exchange')),
    h('span', { class: 'item' }, h('span', { class: 'ln-sample soft' }), t('ui.legend.soft', { replaces: tRel(K.rel.replaces), depends_on: tRel(K.rel.depends_on) })),
    P && P.mode === K.mode.target && !CX ? h('span', { class: 'item' }, h('span', { class: 'badge chg', text: '↻' }), t('ui.legend.changed')) : null,
    ...(CX ? [h('span', { class: 'sep' }),
      h('span', { class: 'item' }, h('span', { class: 'badge diff-gone', text: DIFF_ICON.gone }), t('ui.legend.diff_gone')),
      h('span', { class: 'item' }, h('span', { class: 'badge diff-new', text: DIFF_ICON.new }), t('ui.legend.diff_new')),
      h('span', { class: 'item' }, h('span', { class: 'badge chg', text: DIFF_ICON.changed }), t('ui.legend.diff_changed')),
      h('span', { class: 'item' }, h('span', { class: 'badge diff-gap', text: '⚑' }), t('ui.legend.diff_gap')),
      h('span', { class: 'item' }, h('span', { class: 'sw diff-same-sample' }), t('ui.legend.diff_same'))] : []),
  ].filter(Boolean));
}

// ---------------------------------------------------------------------------
// Map
// ---------------------------------------------------------------------------
function projRels(p) { return (outR[p] || []).filter(r => r.type === K.rel.affects); }
function projEffect(p, k) {
  const r = projRels(p).find(x => x.to === k);
  return r ? (r.attrs[K.relattr.effect] ? r.attrs[K.relattr.effect].v : t('ui.text.affected')) : '';
}

// Target state: "changes" initiatives that are completed by the reference date
function changesText(e) {
  const c = picOf(e).changes;
  if (!c || !c.length) return '';
  return t('ui.text.changes_done', { date: fmtDate(P.date), list: c.map(x => t('ui.text.change_item', { name: x.name, initiative: x.initiative, date: fmtDate(x.end) })).join(t('ui.text.list_sep')) });
}

// "Target state after …" and "Next change" (pre: 'f' map, 'gr' graph).
// The dates come from the server (picture.go: milestones, next; plan states
// from /api/state). Choosing a plan state only looks up its date.
function renderTimeCtl(pre) {
  // Choice 'Target state after …': plan states, then only dates with initiatives;
  // a date only from an own 'Valid from' counts for 'Next change'
  const ms = ((P && P.milestones) || []).filter(m => m.initiatives.length);
  const plans = plansOf();
  const pick = $(`#${pre}-pick`);
  pick.replaceChildren(h('option', { value: '', text: t('ui.option.free_date') }),
    plans.length ? h('optgroup', { label: t('ui.option.group_plans') },
      plans.map(p => h('option', { value: PLAN_PICK + p.id, text: t('ui.option.plan', { name: p.name, date: fmtDate(p.date) }) }))) : null,
    ms.length ? h('optgroup', { label: t('ui.option.group_initiatives') },
      ms.map(m => h('option', { value: m.date, text: t('ui.option.milestone', { label: m.label, date: fmtDate(m.date) }) }))) : null);
  pick.value = pickedPlan() ? F.pick : F.mode !== K.mode.current && F.pick === F.date && ms.some(m => m.date === F.pick) ? F.pick : '';
  $(`#${pre}-pick-wrap`).hidden = F.mode === K.mode.current || (!ms.length && !plans.length);
  $(`#${pre}-plans`).hidden = F.mode === K.mode.current || !can(R.plan);
  const box = $(`#${pre}-next`);
  if (!P || !S.elements.length) { box.replaceChildren(); return; }
  const n = P.next;
  box.replaceChildren(h('span', { class: 'muted', text: t('ui.label.next_change') + ' ' }), n
    ? h('button', { type: 'button', class: 'link', title: t('ui.hint.next_change'),
      text: t(n.text ? 'ui.text.next_change_text' : 'ui.text.next_change', { date: fmtDate(n.date), label: n.label, text: n.text }),
      onclick: () => { if (F.mode === K.mode.current) F.mode = K.mode.target; F.date = n.date; F.pick = n.date; syncMapControls(); syncGraphControls(); pictureChanged(); } })
    : h('span', { text: t('ui.text.no_next_change') }));
}

// Note above the map: what is dropped in the target state by initiatives and what
// is new at the reference date (pe.new is computed by the server, with reason)
function renderPicNote() {
  const box = $('#pic-note');
  if (CX && S.elements.length) { renderDiffNote(box); return; }
  if (!P || P.mode !== K.mode.target || !S.elements.length) { box.hidden = true; return; }
  const gone = S.elements.filter(e => picOf(e).gone);
  const come = S.elements.filter(e => picOf(e).in && picOf(e).new);
  const nchg = S.elements.filter(e => picOf(e).in && changesText(e)).length;
  const parts = [];
  if (gone.length) parts.push(t('ui.text.pic_gone', { list: gone.map(e => t('ui.text.name_paren', { name: val(e, K.attr.name) || e.key, extra: picOf(e).gone.initiative })).join(t('ui.text.list_sep')) }));
  if (come.length) parts.push(t('ui.text.pic_new', { list: come.map(e => t('ui.text.name_paren', { name: val(e, K.attr.name) || e.key, extra: picOf(e).new.reason })).join(t('ui.text.list_sep')) }));
  if (nchg) parts.push(t('ui.text.pic_changed', { n: nchg }));
  if (!parts.length) parts.push(t('ui.text.pic_nothing'));
  const plan = pickedPlan();
  const head = plan ? t('ui.text.pic_head_plan', { name: plan.name, date: fmtDate(P.date) }) : t('ui.text.pic_head', { date: fmtDate(P.date) });
  box.replaceChildren(h('strong', { text: head + ' ' }), parts.join(' '));
  box.hidden = false;
}

// Note above the map in the difference view: counts from the comparison,
// the new gaps as a list (built when opened; there can be many)
function renderDiffNote(box) {
  const g = C.gaps;
  const els = t('ui.text.diff_counts', { gone: C.gone.length, new: C.new.length, changed: C.changed.length });
  const gaps = t('ui.text.diff_gap_counts', { closed: g.closed.length, new: g.new.length, changed: g.changed.length });
  // both sides with name and date: today, a plan state or a freely chosen date
  const fp = fromPlan(), tp = pickedPlan();
  const from = fp ? t('ui.text.diff_side_plan', { name: fp.name, date: fmtDate(C.from) }) : t('ui.text.diff_side_today', { date: fmtDate(C.from) });
  const to = tp ? t('ui.text.diff_side_plan', { name: tp.name, date: fmtDate(C.to) }) : t('ui.text.diff_side_date', { date: fmtDate(C.to) });
  const kids = [h('strong', { text: t('ui.text.diff_head_between', { from, to }) + ' ' }),
    C.from === C.to ? t(fp ? 'ui.text.diff_same_date_plan' : 'ui.text.diff_same_date') : els + ' ' + gaps];
  if (g.new.length) {
    const list = h('ul', { class: 'diff-gaps' });
    const det = h('details', { class: 'diff-gaps-wrap' }, h('summary', { text: t('ui.text.diff_new_gaps', { count: fmtNum(g.new.length) }) }), list);
    det.addEventListener('toggle', () => {
      if (!det.open || list.childElementCount) return;
      list.append(...g.new.map(x => h('li', null,
        h('button', { type: 'button', class: 'link', text: x.name, onclick: () => select(x.key) }),
        ' ' + t('ui.text.paren', { text: t('gap.' + x.kind + '.title') }) + ': ' + x.text,
        x.cause ? h('span', { class: 'diff-cause', text: ' – ' + x.cause }) : null)));
    });
    kids.push(det);
  }
  box.replaceChildren(...kids);
  box.hidden = false;
}

function tile(e) {
  const need = actionOf(e);
  const conf = conflictsOf(e);
  const gap = gapOf(e);
  const crit = F.color === 'crit' ? critOf(e) : null;
  const pf = F.color === 'portfolio' ? pfOf(e.key) : null; // hatched: only suggested, not decided
  const wk = F.proj ? projEffect(F.proj, e.key) : '';
  const changes = CX ? '' : changesText(e); // in the difference view ↻ only from the comparison
  const d = diffOf(e), gd = gapDiffsOf(e);
  const diff = diffText(e), gapDiff = gd.map(gapDiffText).join('\n');
  const badges = h('span', { class: 'badges' },
    d ? h('span', { class: 'badge ' + (d.kind === 'changed' ? 'chg' : 'diff-' + d.kind), title: diff, text: DIFF_ICON[d.kind] }) : null,
    gd.length ? h('span', { class: 'badge diff-gap', title: gapDiff, text: '⚑' }) : null,
    wk ? h('span', { class: 'badge wk', title: t('ui.hint.tile_initiative', { effect: WK_ICON[wk] ? tEnum(K.relattr.effect, wk) : wk }), text: WK_ICON[wk] || '•' }) : null,
    changes ? h('span', { class: 'badge chg', title: changes, text: '↻' }) : null,
    need ? h('span', { class: 'badge warn', title: actionText(e), text: '⚠' }) : null,
    conf.length ? h('span', { class: 'badge conf', title: t('ui.hint.tile_conflict', { list: conf.map(c => tAttr(c[0])).join(t('ui.text.list_sep')) }), text: '≠' }) : null);
  const el = h('div', {
    class: 'tile' + (gap ? ' gap' : '') + ((crit && crit.derived) || (pf && !pf.decision && pf.suggestion) ? ' derived' : '') + (CX && !d && !gd.length ? ' diff-same' : '') + (d && d.kind === 'gone' ? ' diff-gone' : ''),
    tabindex: 0, role: 'button', 'data-key': e.key, 'data-layer': e.type,
    title: [t('ui.text.name_paren', { name: val(e, K.attr.name), extra: e.key }), diff, gapDiff, actionText(e), gapText(e), changes,
      crit && crit.derived ? t('ui.hint.tile_crit_derived', { attr: tAttr(K.attr.criticality), value: tEnum(K.attr.criticality, crit.v), reason: crit.text }) : '',
      pf && pf.decision ? t('ui.text.pf_decision', { decision: decisionText(pf.decision) }) : pf && pf.suggestion ? t('ui.text.pf_suggestion', { decision: decisionText(pf.suggestion) }) : ''].filter(Boolean).join('\n'),
  }, h('span', { class: 'name', text: val(e, K.attr.name) || e.key }), badges);
  el.style.setProperty('--stripe', COLORS[F.color].of(e));
  el.addEventListener('mouseenter', () => { hoverKey = e.key; highlight(e.key); });
  el.addEventListener('mouseleave', () => { hoverKey = null; highlight(sel); });
  el.addEventListener('focus', () => { hoverKey = e.key; highlight(e.key); });
  el.addEventListener('blur', () => { hoverKey = null; highlight(sel); });
  el.addEventListener('click', () => select(e.key));
  el.addEventListener('keydown', ev => { if (ev.key === 'Enter' || ev.key === ' ') { ev.preventDefault(); select(e.key); } });
  return el;
}

function buildGroups(layer, els) {
  const groups = [];
  const byName = (a, b) => cmp(val(a, K.attr.name), val(b, K.attr.name));
  const NO_CAP = t('ui.tile.no_capability'), NO_LOC = t('ui.tile.no_location');
  if (layer === K.type.strategy) {
    // stakeholders in a row of their own above, only when there
    // are any; below drivers first, then goals, side by side; an
    // empty kind counts as a goal
    const stakeholders = els.filter(e => e.type === K.type.stakeholder);
    const strategy = els.filter(e => e.type !== K.type.stakeholder);
    const drivers = strategy.filter(e => val(e, K.attr.kind) === K.kind.driver);
    const goals = strategy.filter(e => val(e, K.attr.kind) !== K.kind.driver);
    if (stakeholders.length) groups.push({ title: t('ui.tile.stakeholders'), tiles: stakeholders, row: true });
    if (drivers.length) groups.push({ title: t('ui.tile.drivers'), tiles: drivers });
    if (goals.length) groups.push({ title: t('ui.tile.goals'), tiles: goals });
  } else if (layer === K.type.capability) {
    const g = new Map();
    for (const e of els) {
      const top = topCap(e.key);
      if (!g.has(top)) g.set(top, { head: null, tiles: [] });
      if (top === e.key) g.get(top).head = e; else g.get(top).tiles.push(e);
    }
    for (const [top, v] of g) {
      v.tiles.sort(byName);
      groups.push({ title: v.head ? null : nameOf(top), head: v.head, tiles: v.tiles, sort: nameOf(top) });
    }
    groups.sort((a, b) => cmp(a.sort, b.sort));
  } else if (layer === K.type.application) {
    const g = new Map();
    for (const e of els) {
      const cap = (outR[e.key] || []).find(r => r.type === K.rel.supports);
      const title = cap ? nameOf(topCap(cap.to)) : NO_CAP;
      if (!g.has(title)) g.set(title, []);
      g.get(title).push(e);
    }
    for (const [title, tiles] of g) groups.push({ title, tiles: tiles.sort(byName) });
    groups.sort((a, b) => (a.title === NO_CAP) - (b.title === NO_CAP) || cmp(a.title, b.title));
  } else {
    const g = new Map();
    for (const e of els) {
      const loc = locationOf(e.key);
      const title = loc ? nameOf(loc) : NO_LOC;
      if (!g.has(title)) g.set(title, []);
      g.get(title).push(e);
    }
    for (const [title, tiles] of g) groups.push({ title, tiles: tiles.sort(byName) });
    groups.sort((a, b) => (a.title === NO_LOC) - (b.title === NO_LOC) || cmp(a.title, b.title));
  }
  return groups;
}

// 'My elements only': own elements without a tile (business units, initiatives,
// data objects, locations) as links to their side panel
function renderMineMore() {
  const box = $('#f-mine-more');
  const onMap = new Set(LAYERS.flatMap(L => L.types));
  const more = F.mine ? S.elements.filter(e => mineOf(e.key) && !onMap.has(e.type)) : [];
  box.hidden = !more.length;
  box.replaceChildren(...(more.length ? [h('span', { text: t('ui.text.mine_more') + ' ' }),
    ...more.flatMap((e, i) => [i ? t('ui.text.list_sep') : '', h('button', { type: 'button', class: 'link', text: t('ui.text.name_paren', { name: val(e, K.attr.name) || e.key, extra: typeDef[e.type].label }), onclick: () => select(e.key) })])] : []));
}

function renderMap() {
  renderLegend();
  renderPicNote();
  renderTimeCtl('f');
  renderMineMore();
  const map = $('#map');
  $('#empty').hidden = S.elements.length > 0;
  map.hidden = S.elements.length === 0;
  map.replaceChildren(...LAYERS.map(L => {
    const els = S.elements.filter(e => L.types.includes(e.type) && visible(e));
    const total = S.elements.filter(e => L.types.includes(e.type)).length;
    const body = h('div', { class: 'layer-body' });
    for (const g of buildGroups(L.id, els)) {
      const box = h('div', { class: 'group' + (g.head ? ' has-head' : '') },
        g.title ? h('div', { class: 'gtitle', text: g.title }) : null,
        g.head ? tile(g.head) : null,
        g.tiles.length ? h('div', { class: 'tiles' }, g.tiles.map(tile)) : null);
      // a group with a row of its own: a full-width line, so the next groups
      // start below it without an extra gap
      body.append(g.row ? h('div', { class: 'group-row' }, box) : box);
    }
    if (!els.length) body.append(h('span', { class: 'muted', text: total ? t('ui.text.layer_filtered') : t('ui.text.layer_empty') }));
    return h('div', { class: 'layer' },
      h('div', { class: 'layer-label', title: L.label !== L.long ? L.long : null }, h('span', null, L.label, h('span', { class: 'cnt', text: total ? t('ui.text.n_of_total', { n: els.length, total }) : '' }))),
      body);
  }));
  if (sel && !document.querySelector(`.tile[data-key="${CSS.escape(sel)}"]`)) {
    // the selected element is filtered out; the selection stays in the side panel
  }
  highlight(sel);
}

function neighbours(k) {
  const s = new Set([k]);
  for (const r of outR[k] || []) s.add(r.to);
  for (const r of inR[k] || []) s.add(r.from);
  return s;
}

function highlight(k) {
  const map = $('#map');
  const near = k ? neighbours(k) : (F.proj ? new Set(projRels(F.proj).map(r => r.to)) : null);
  map.classList.toggle('map-active', !!k);
  for (const el of map.querySelectorAll('.tile')) {
    const key = el.dataset.key;
    el.classList.toggle('dim', !!near && !near.has(key));
    el.classList.toggle('hl', !!near && key !== k && near.has(key));
    el.classList.toggle('sel', key === sel);
  }
  drawLinks(k);
}

// Relationship lines (map and graph): a line starts and ends LINK.gap away
// from the tile edge and runs straight for its last LINK.stub, so the arrow
// head (LINK.head, fixed size, also in the side length of the marker in
// index.html) points the way the last piece of line runs. Arrow heads
// meeting at the same tile edge stand side by side (spreadEnds).
const LINK = { gap: 3, stub: 16, head: 14, step: 18, min: 8, share: 0.9 };

// spreadEnds: offsets along a tile edge of the given length for the arrow
// heads meeting there, ordered by where the other end lies so the lines do
// not cross; LINK.step apart, closer on a short edge (the heads may touch,
// the tips stay LINK.min apart); all 0 (one point, as before) when the edge
// is too short even for that, as with many heads on a narrow tile
function spreadEnds(ends, length) {
  const n = ends.length;
  const step = n > 1 ? Math.min(LINK.step, length * LINK.share / (n - 1)) : 0;
  ends.sort((x, y) => x.other - y.other);
  ends.forEach((e, i) => e.set(step < LINK.min ? 0 : (i - (n - 1) / 2) * step));
}

// linkEnds: collects the arrow heads per tile edge and spreads them; the end
// always has one, the start only with direction 'both ways'; aPos and bPos
// are the positions of the ends along the edge, which order the heads
function linkEnds(lines) {
  const edges = new Map();
  const add = (id, length, other, set) => {
    if (!edges.has(id)) edges.set(id, { length, ends: [] });
    edges.get(id).ends.push({ other, set });
  };
  for (const l of lines) {
    add(l.bEdge, l.bLen, l.aPos, o => { l.bOff = o; });
    if (l.both) add(l.aEdge, l.aLen, l.bPos, o => { l.aOff = o; });
  }
  for (const e of edges.values()) spreadEnds(e.ends, e.length);
}

// linkStub: the straight piece at both ends, shorter when the tiles are too
// close for two of them
const linkStub = space => Math.max(0, Math.min(LINK.stub, space / 2));

// linkPath: the halo below and the line with its tooltip
function linkPath(NS, d, r, kind) {
  const halo = document.createElementNS(NS, 'path');
  halo.setAttribute('class', 'halo'); halo.setAttribute('d', d);
  const p = document.createElementNS(NS, 'path');
  p.setAttribute('class', 'ln' + kind); p.setAttribute('d', d);
  const tt = document.createElementNS(NS, 'title');
  tt.textContent = t('ui.text.rel_sentence', { a: nameOf(r.from), rel: tRel(r.type), b: nameOf(r.to) });
  p.append(tt);
  return { halo, p };
}

const linkKind = type => type === K.rel.exchanges_data_with ? ' exch' : (type === K.rel.replaces || type === K.rel.depends_on ? ' soft' : '');
const bothWays = rel => /beid|bidirekt|↔|<->/i.test(rel && rel.attrs && rel.attrs[K.relattr.direction] ? rel.attrs[K.relattr.direction].v : '');

// Relationship lines only for the hovered or selected element
function drawLinks(k) {
  const g = $('#links-g');
  g.replaceChildren();
  if (!F.lines || !k) return;
  const map = $('#map');
  const wrap = $('#mapwrap').getBoundingClientRect();
  // only tiles shown on the map: an end without a tile here (initiative,
  // location, filtered out) has no line; never a tile of another view, such
  // as the hidden graph, which would put the end at the top left corner
  const box = key => {
    const el = map.querySelector(`.tile[data-key="${CSS.escape(key)}"]`);
    if (!el || !el.getClientRects().length) return null;
    const r = el.getBoundingClientRect();
    return { l: r.left - wrap.left, r: r.right - wrap.left, t: r.top - wrap.top, b: r.bottom - wrap.top, cx: (r.left + r.right) / 2 - wrap.left, layer: el.dataset.layer };
  };
  const NS = 'http://www.w3.org/2000/svg';
  const lines = [];
  for (const r of [...(outR[k] || []), ...(inR[k] || [])]) {
    const a = box(r.from), b = box(r.to);
    if (!a || !b) continue;
    // the same row: an arc above both tiles; otherwise from the edge facing the other tile
    const arc = a.layer === b.layer && Math.abs(a.t - b.t) < 4;
    const down = !arc && a.t < b.t;
    const aTop = arc || !down, bTop = arc || down;
    lines.push({ r, a, b, arc, down, both: bothWays(r),
      ay: aTop ? a.t - LINK.gap : a.b + LINK.gap, by: bTop ? b.t - LINK.gap : b.b + LINK.gap,
      aEdge: r.from + (aTop ? '|t' : '|b'), bEdge: r.to + (bTop ? '|t' : '|b'),
      aLen: a.r - a.l, bLen: b.r - b.l, aPos: a.cx, bPos: b.cx, aOff: 0, bOff: 0 });
  }
  linkEnds(lines);
  for (const l of lines) {
    const ax = l.a.cx + l.aOff, bx = l.b.cx + l.bOff;
    let d;
    if (l.arc) {
      const s = LINK.stub, lift = 26 + Math.min(60, Math.abs(ax - bx) / 6);
      d = `M${ax},${l.ay} L${ax},${l.ay - s} C${ax},${l.ay - s - lift} ${bx},${l.by - s - lift} ${bx},${l.by - s} L${bx},${l.by}`;
    } else {
      const dir = l.down ? 1 : -1, s = linkStub((l.by - l.ay) * dir);
      const y1 = l.ay + dir * s, y2 = l.by - dir * s, m = (y1 + y2) / 2;
      d = `M${ax},${l.ay} L${ax},${y1} C${ax},${m} ${bx},${m} ${bx},${y2} L${bx},${l.by}`;
    }
    const { halo, p } = linkPath(NS, d, l.r, linkKind(l.r.type));
    p.setAttribute('marker-end', 'url(#arr)');
    if (l.both) p.setAttribute('marker-start', 'url(#arr)');
    g.append(halo, p);
  }
}

function select(k) {
  sel = k;
  document.querySelectorAll('.rm-bar').forEach(b => b.classList.toggle('sel', b.closest('.rm-row').dataset.key === k));
  highlight(k);
  renderPanel(k);
  markPortfolioSel();
}

// ---------------------------------------------------------------------------
// Side panel with manual maintenance
// Each change goes to the server on its own (one transaction per action) and
// is checked there as in the import. Then the state is reloaded.
// ---------------------------------------------------------------------------
let MANUAL = ''; // source of manual entries, set by initModel
// open editing: field in the side panel, form for a new relationship
const ED = { attr: null, err: '', draft: null, rel: null, maint: null };

// Open the side panel with the relationship dialog with a fixed kind:
// '+ affects', '+ serves' and '+ depends on' in the roadmap. Step 2
// is left out, the kind stands above as text and step 1 searches only the
// types that fit the kind; with onlyType only that type ('+ depends
// on' offers only initiatives).
function openRelation(k, rel, onlyType = '') {
  ED.key = k; ED.attr = null; ED.err = ''; ED.draft = null; ED.maint = null;
  ED.rel = newRelDraft(rel, onlyType);
  select(k);
  const q = $('#rel-search-q');
  if (q) { q.scrollIntoView({ block: 'nearest' }); q.focus(); }
}
// newRelDraft: an empty relationship dialog; fixed = kind given by a button
const newRelDraft = (fixed = '', only = '') => ({ fixed, only, to: '', choice: fixed ? 'out:' + fixed : '', attrs: {}, err: '', field: '' });

function closePanel() {
  sel = null; ED.attr = null; ED.rel = null; ED.maint = null;
  $('#panel').hidden = true;
  highlight(null);
  markPortfolioSel();
}

// after a change: reload the state and redraw the side panel
async function reloadPanel(k) {
  await load();
  if (k && byKey[k]) select(k); else closePanel();
}

// Way of a value: file import ('Import') or delivered via the API ('Delivery')
const wayLabel = (via, src) => t(via === 'delivery' ? 'ui.text.way_delivery' : 'ui.text.way_import', { source: src });

// Origin of a value: source, person (who entered or imported it),
// priority and date. Manual values without a person date from before login existed.
function originText(a) {
  const prio = S.sources[a.src];
  const when = a.at && !a.at.startsWith('0001') ? ' · ' + fmtDate(a.at.slice(0, 10)) : '';
  const p = prio != null ? t('ui.text.origin_priority', { priority: prio }) : '';
  if (a.src === MANUAL) return (a.by ? t('ui.text.origin_manual_by', { user: a.by }) : t('ui.text.origin_manual_old')) + p + when;
  return (a.by ? t('ui.text.origin_by', { way: wayLabel(a.via, a.src), user: a.by }) : wayLabel(a.via, a.src)) + p + when;
}

// levelText: a rating with its short description ('4 – indispensable')
const levelText = (name, v) => (hasT('level.' + name + '.' + v) ? t('ui.text.level', { value: v, text: t('level.' + name + '.' + v) }) : v);
function fmtVal(ad, v) {
  return ad.kind === 'date' ? fmtDate(v) : ad.kind === 'enum' ? tEnum(ad.name, v) : levelText(ad.name, v);
}

function fieldInput(ad, value, id) {
  const common = { id, 'aria-describedby': id + '-err' };
  if (ad.kind === 'enum') {
    return h('select', common, h('option', { value: '', text: t('ui.option.empty') }),
      ad.enum.map(x => h('option', { value: x, text: tEnum(ad.name, x), selected: x === value })));
  }
  if (ad.kind === 'date') return h('input', { ...common, type: 'date', value });
  if (ad.kind === 'int') { // limits from the server (the same as its check, importer.IntRange)
    const lim = S.limits[ad.name] || {};
    return h('input', { ...common, type: 'number', step: '1', min: lim.min, max: lim.max, value });
  }
  return h('input', { ...common, type: 'text', value });
}

// Fields of an initiative whose change gets a preview of consequences
// (the same list as maintenance.PreviewFields)
const previewField = name => [K.attr.start_date, K.attr.end_date, K.attr.status].includes(name);
async function saveField(k, ad, input) {
  ED.draft = input.value;
  const body = { key: k, attr: ad.name, value: input.value };
  try {
    let expect = null;
    if (byKey[k] && byKey[k].type === K.type.initiative && previewField(ad.name)) {
      const name = val(byKey[k], K.attr.name) || k;
      const ok = await confirmChange('/api/manual/attr', body, t('ui.text.cons_what_field', { name, field: tAttr(ad.name), value: input.value ? fmtVal(ad, input.value) : t('ui.option.empty') }));
      if (!ok) return; // Cancel: the field stays open
      if (ok.error) throw ok.error;
      expect = ok.expect;
    }
    await postJSON('/api/manual/attr', expect ? { ...body, expect } : body);
  } catch (err) {
    if (err.auth) return;
    if (err.status === 409) { // changed since the preview: nothing saved, values loaded again
      ED.err = t('ui.text.cons_stale', { name: val(byKey[k], K.attr.name) || k });
      await load();
      if (byKey[k]) renderPanel(k);
      return;
    }
    ED.err = err.message;
    renderPanel(k);
    return;
  }
  ED.attr = null; ED.err = ''; ED.draft = null;
  await reloadPanel(k);
}

async function discardField(k, ad) {
  try {
    await postJSON('/api/manual/discard', { key: k, attr: ad.name });
  } catch (err) {
    ED.attr = ad.name; ED.err = err.message;
    renderPanel(k);
    return;
  }
  await reloadPanel(k);
}

// one row of the details: value, origin, deviations, pencil, discard
// fieldRow: one field with pencil. brief (key details): without the
// origin, a contradiction only as ≠ at the value, linked to the origin of
// the field under 'More details and origin' (originRow).
function fieldRow(e, ad, brief = false) {
  const k = e.key;
  const a = e.attrs[ad.name];
  const dt = h('dt', { id: fieldId(ad.name), tabindex: '-1', text: tAttr(ad.name) });
  if (ED.attr === ad.name) {
    const id = 'ed-' + ad.name.replace(/\W+/g, '_');
    const input = fieldInput(ad, ED.draft != null ? ED.draft : (a ? a.v : ''), id);
    const cancel = () => { ED.attr = null; ED.err = ''; ED.draft = null; renderPanel(k); };
    input.addEventListener('keydown', ev => {
      if (ev.key === 'Enter') { ev.preventDefault(); saveField(k, ad, input); }
      if (ev.key === 'Escape') { ev.stopPropagation(); cancel(); }
    });
    const lim = S.limits[ad.name] || {}, levels = [];
    for (let v = lim.min; v <= lim.max; v++) if (hasT('level.' + ad.name + '.' + v)) levels.push(levelText(ad.name, v));
    const form = h('div', { class: 'edit' }, input,
      levels.length ? h('span', { class: 'note', text: levels.join(t('ui.text.list_sep')) }) : null,
      h('div', { class: 'edit-actions' },
        h('button', { type: 'button', class: 'primary', text: t('ui.button.save'), onclick: () => saveField(k, ad, input) }),
        h('button', { type: 'button', class: 'ghost', text: t('ui.button.cancel'), onclick: cancel })),
      h('p', { id: id + '-err', class: 'field-err', role: 'alert', text: ED.err, hidden: !ED.err }),
      a && a.src !== MANUAL ? h('span', { class: 'note', text: t('ui.text.manual_note') }) : null);
    setTimeout(() => { if (document.getElementById(id)) document.getElementById(id).focus(); }, 0);
    return [dt, h('dd', null, form)];
  }
  const dd = h('dd');
  const lcPic = ad.name === K.attr.lifecycle_status && a && picOf(e).lifecycle;
  const value = lcPic ? t('ui.text.lifecycle_in_picture', { value: picOf(e).lifecycle, stored: a.v }) : a ? (a.v === '' ? h('span', { class: 'muted', text: t('ui.text.empty_on_purpose') }) : fmtVal(ad, a.v)) : h('span', { class: 'muted', text: '–' });
  dd.append(h('span', { class: 'fv' }, value,
    canField(k, ad.name) ? h('button', { type: 'button', class: 'icon', title: t('ui.hint.edit'), 'aria-label': t('ui.label.edit_field', { field: tAttr(ad.name) }), text: '✎',
      onclick: () => { ED.attr = ad.name; ED.err = ''; ED.draft = null; ED.rel = null; renderPanel(k); } }) : null,
    brief && a && a.alt && a.alt.length ? h('a', { href: '#' + originId(ad.name), class: 'badge conf fv-conf', text: '≠',
      title: t('ui.hint.field_conflict'), 'aria-label': t('ui.hint.field_conflict'), onclick: ev => { ev.preventDefault(); jumpTo(k, 'more', originId(ad.name)); } }) : null));
  if (a && !brief) dd.append(...originParts(e, ad, a));
  return [dt, dd];
}
// originParts: origin line, the values that lost and 'Discard manual value'
function originParts(e, ad, a) {
  const parts = [h('span', { class: 'note' + (a.src === MANUAL ? ' man' : ''), text: originText(a) })];
  for (const o of a.alt || []) {
    const from = o.src === MANUAL ? t('source.manual') : wayLabel(o.via, o.src);
    parts.push(h('span', { class: 'alt', text: t('ui.text.alt_value', { value: o.v === '' ? t('ui.text.empty_value') : fmtVal(ad, o.v), from: o.by ? t('ui.text.origin_by', { way: from, user: o.by }) : from, priority: o.prio }) }));
  }
  if (a.manual && canField(e.key, ad.name)) {
    parts.push(h('button', { type: 'button', class: 'linkbtn', text: t('ui.button.discard_manual'),
      title: t('ui.hint.discard_manual'), onclick: () => discardField(e.key, ad) }));
  }
  return parts;
}
// originRow: the origin of a key detail under 'More details and origin'
function originRow(e, ad) {
  return [h('dt', { id: originId(ad.name), tabindex: '-1', text: tAttr(ad.name) }), h('dd', null, ...originParts(e, ad, e.attrs[ad.name]))];
}

// ---------------------------------------------------------------------------
// Element search:
// an input with a result list instead of a select with every element. It
// only looks up the elements the caller passes (from /api/state) and
// computes no rule of its own; the caller decides which elements may appear.
// ---------------------------------------------------------------------------
const SEARCH_MAX = 50;
// Comparison form like lang.Fold: lower case, inner spaces collapsed
const searchFold = s => String(s || '').toLocaleLowerCase(LOCALE).split(/\s+/).filter(Boolean).join(' ');

// searchElements filters elements by name or key (contains, any case) and,
// if given, by type. Groups follow the order of the model types (S.types),
// names inside sorted after the language; at most max hits, more = hits
// beyond that. types: the types with hits and their number, without the
// type filter, so the filter offers only types that have hits.
function searchElements(elements, query, type, max = SEARCH_MAX) {
  const q = searchFold(query);
  const order = S.types.map(x => x.id);
  const hits = elements.filter(e => !q || searchFold(val(e, K.attr.name)).includes(q) || searchFold(e.key).includes(q));
  const counts = new Map();
  for (const e of hits) counts.set(e.type, (counts.get(e.type) || 0) + 1);
  const types = order.filter(ty => counts.has(ty)).map(ty => ({ type: ty, n: counts.get(ty) }));
  const shown = hits.filter(e => !type || e.type === type).sort((a, b) =>
    order.indexOf(a.type) - order.indexOf(b.type) || cmp(val(a, K.attr.name) || a.key, val(b, K.attr.name) || b.key) || cmp(a.key, b.key));
  const groups = [];
  for (const e of shown.slice(0, max)) {
    const last = groups[groups.length - 1];
    if (last && last.type === e.type) last.items.push(e);
    else groups.push({ type: e.type, items: [e] });
  }
  return { total: shown.length, more: Math.max(0, shown.length - max), groups, types };
}

// elementSearch builds the search: type filter, input and result list
// (combobox with listbox, ARIA 1.2). opts: id (prefix of the element ids),
// elements, onPick(element), label (text key of the input). Without input
// and type it lists the types with their number; choosing one sets the
// type filter. Arrow keys move through the list, Enter chooses (also the
// only hit), Escape empties input and filter and only when both are empty
// goes on (closing the side panel as before).
function elementSearch(opts) {
  const id = opts.id;
  // only one type on offer (as for '+ serves'): no type selection, the elements right away
  const offered = new Set(opts.elements.map(e => e.type));
  const single = offered.size === 1 ? [...offered][0] : '';
  const st = { q: '', type: single, active: -1, rows: [] };
  const input = h('input', { id: id + '-q', type: 'search', role: 'combobox', autocomplete: 'off', spellcheck: 'false',
    'aria-autocomplete': 'list', 'aria-expanded': 'true', 'aria-controls': id + '-list', 'aria-describedby': id + '-status',
    placeholder: t('ui.placeholder.element_search') });
  const typeSel = h('select', { id: id + '-type' });
  const list = h('div', { id: id + '-list', class: 'search-list', role: 'listbox', 'aria-label': t('ui.label.search_results') });
  const status = h('p', { id: id + '-status', class: 'search-status', role: 'status' });
  const more = h('p', { class: 'search-more', hidden: true });

  const setActive = i => {
    st.active = i;
    list.querySelectorAll('[role="option"]').forEach((o, j) => {
      o.setAttribute('aria-selected', j === i ? 'true' : 'false');
      o.classList.toggle('active', j === i);
    });
    const o = i >= 0 ? document.getElementById(`${id}-o-${i}`) : null;
    if (o) { input.setAttribute('aria-activedescendant', o.id); o.scrollIntoView({ block: 'nearest' }); }
    else input.removeAttribute('aria-activedescendant');
  };
  const choose = i => {
    const row = st.rows[i];
    if (!row) return;
    if (row.type) { st.type = row.type; st.active = -1; render(); input.focus(); return; }
    opts.onPick(row.el);
  };
  const option = (i, kids) => h('div', { id: `${id}-o-${i}`, role: 'option', class: 'search-opt', 'aria-selected': 'false',
    onmousedown: ev => ev.preventDefault(), // the input keeps the focus
    onclick: () => choose(i) }, kids);

  function render() {
    const r = searchElements(opts.elements, st.q, st.type);
    if (st.type && st.type !== single && !r.types.some(x => x.type === st.type)) st.type = single; // no hits of that type any more
    const shown = st.type ? searchElements(opts.elements, st.q, st.type) : r;
    typeSel.replaceChildren(h('option', { value: '', text: t('ui.option.all_types') }),
      ...r.types.map(x => h('option', { value: x.type, selected: x.type === st.type,
        text: t('ui.text.name_paren', { name: typeDef[x.type].label, extra: fmtNum(x.n) }) })));
    st.rows = [];
    const kids = [];
    if (!st.q && !st.type) {
      for (const x of r.types) {
        kids.push(option(st.rows.length, t('ui.text.name_paren', { name: typeDef[x.type].label, extra: fmtNum(x.n) })));
        st.rows.push({ type: x.type });
      }
      status.textContent = r.types.length ? t('ui.text.search_pick_type') : t('ui.text.search_none');
      more.hidden = true;
    } else {
      for (const g of shown.groups) {
        const head = `${id}-g-${g.type}`;
        kids.push(h('div', { role: 'group', 'aria-labelledby': head },
          h('div', { id: head, class: 'search-head', role: 'presentation', text: typeDef[g.type].label }),
          g.items.map(e => {
            const o = option(st.rows.length, [h('span', { class: 'search-name', text: val(e, K.attr.name) || e.key }), h('span', { class: 'search-key', text: e.key })]);
            st.rows.push({ el: e });
            return o;
          })));
      }
      status.textContent = shown.total ? t('ui.text.search_hits', { n: shown.total }) : t('ui.text.search_none');
      more.textContent = t('ui.text.search_more', { n: shown.more });
      more.hidden = !shown.more;
    }
    list.replaceChildren(...kids);
    setActive(Math.min(st.active, st.rows.length - 1));
  }

  input.addEventListener('input', () => { st.q = input.value; st.active = -1; render(); });
  input.addEventListener('keydown', ev => {
    if (ev.key === 'ArrowDown') { ev.preventDefault(); setActive(Math.min(st.active + 1, st.rows.length - 1)); }
    else if (ev.key === 'ArrowUp') { ev.preventDefault(); setActive(Math.max(st.active - 1, 0)); }
    else if (ev.key === 'Enter') {
      const i = st.active >= 0 ? st.active : (st.rows.length === 1 ? 0 : -1);
      if (i >= 0) { ev.preventDefault(); choose(i); }
    } else if (ev.key === 'Escape' && (st.q || st.type !== single)) {
      ev.stopPropagation(); // the first Escape empties the search, it does not close the side panel
      input.value = st.q = ''; st.type = single; st.active = -1; render();
    }
  });
  typeSel.addEventListener('change', () => { st.type = typeSel.value; st.active = -1; render(); });
  render();
  return h('div', { class: 'esearch' },
    single ? null : h('label', null, t('ui.label.element_type'), typeSel),
    h('label', null, t(opts.label || 'ui.label.element_search'), input),
    status, list, more);
}

// Relationship types that are possible for an element, in both directions
function relTypeOK(name, from, to) {
  const rt = S.relTypes.find(r => r.name === name);
  if (!rt || (rt.except && (rt.except.includes(from) || rt.except.includes(to)))) return false;
  return rt.sig.some(s => s === '*>*' || (s === 'same' && from === to) || s === from + '>' + to || s === from + '>*');
}

// Relationship dialog: first the other element (search), then only the kinds
// allowed for exactly this pair, each as a sentence with both names (the
// element of the side panel first), its explanation and its effect on the
// impact analysis (field impact from the server, not calculated here).
// Maintainers only outgoing and never 'affects'/'serves' (MAINT_NEVER);
// the server stays authoritative (relationAllowed).

// relKinds: the kinds for the pair e (side panel) and o, in the order of
// the dialog. Own kinds first, 'exchanges data with' only once, 'depends
// on' ('General dependency') below; between initiative and goal 'serves'
// before 'affects', between two initiatives 'affects' last.
function relKinds(e, o, fixed = '') {
  const maint = !can(R.edit);
  const own = [], general = [], last = [];
  for (const rt of S.relTypes) {
    if (fixed && rt.name !== fixed) continue;
    if (maint && MAINT_NEVER.includes(rt.name)) continue;
    for (const dir of (maint || fixed) ? ['out'] : ['out', 'in']) {
      if (dir === 'in' && rt.name === K.rel.exchanges_data_with) continue; // the same in both directions
      if (!(dir === 'out' ? relTypeOK(rt.name, e.type, o.type) : relTypeOK(rt.name, o.type, e.type))) continue;
      const kind = { id: dir + ':' + rt.name, type: rt.name, dir, rt };
      if (rt.name === K.rel.depends_on) general.push(kind);
      else if (rt.name === K.rel.affects && e.type === K.type.initiative && o.type === K.type.initiative) last.push(kind);
      else own.push(kind);
    }
  }
  const serves = own.filter(x => x.type === K.rel.serves);
  const list = serves.length ? [...serves, ...own.filter(x => x.type !== K.rel.serves)] : own;
  return { list: [...list, ...general, ...last], preset: list.length === 1 && !last.length && !serves.length ? list[0].id : '' };
}

// relTargets: elements with at least one kind the person may create,
// looked up once per element type (10,000 elements: 9 types to check)
function relTargets(e, fixed, only) {
  const fits = new Map();
  return S.elements.filter(o => {
    if (o.key === e.key || (only && o.type !== only)) return false;
    if (!fits.has(o.type)) fits.set(o.type, relKinds(e, o, fixed).list.length > 0);
    return fits.get(o.type);
  });
}

// Texts of a kind: sentence with both names, explanation, effect
function relKindTexts(kind, e, o) {
  const a = val(e, K.attr.name) || e.key, b = val(o, K.attr.name) || o.key;
  const [from, to] = kind.dir === 'out' ? [a, b] : [b, a];
  const rel = kind.dir === 'out' ? tRel(kind.type) : tInv(kind.type);
  const planning = kind.rt.planningWith && (e.type === kind.rt.planningWith || o.type === kind.rt.planningWith);
  const impact = planning ? 'planning' : (kind.rt.impact || 'none');
  return {
    // own title line for every kind: the kind as seen from e, 'depends on' as 'General dependency'
    title: kind.type === K.rel.depends_on ? t('rel.depends_on.dialog') : rel,
    sentence: t('ui.text.rel_sentence', { a, rel, b }),
    explain: t(kind.dir === 'out' || kind.type === K.rel.exchanges_data_with ? `rel.${kind.type}.explain` : `rel.${kind.type}.inverse.explain`, { a, b }),
    impact: t('rel.impact.' + impact, { from, to }),
  };
}
const relKindBody = x => [x.title ? h('strong', { class: 'rk-title', text: x.title }) : null,
  h('span', { class: 'rk-sentence', text: x.sentence }), h('span', { class: 'rk-explain', text: x.explain }), h('span', { class: 'rk-impact', text: x.impact })];

// Note for maintainers: shorter, the sentences always show
// the own element first
const MAINT_REL_NOTE = () => t('ui.text.maint_rel_hint', { affects: tRel(K.rel.affects), serves: tRel(K.rel.serves) });

const relAttrDef = n => S.relAttrs.find(a => a.name === n);

function relForm(e) {
  const k = e.key, R0 = ED.rel;
  const err = f => (R0.field === f && R0.err) ? h('p', { class: 'field-err', role: 'alert', text: R0.err }) : null;
  const targets = relTargets(e, R0.fixed, R0.only);
  if (R0.to && !targets.some(o => o.key === R0.to)) { R0.to = ''; R0.choice = R0.fixed ? 'out:' + R0.fixed : ''; }
  if (!targets.length) return h('div', { class: 'relform' }, h('p', { class: 'muted', text: t('ui.text.no_rel_targets') }),
    h('div', { class: 'edit-actions' }, h('button', { type: 'button', class: 'ghost', text: t('ui.button.cancel'), onclick: () => { ED.rel = null; renderPanel(k); focusRelAdd(); } })));
  const o = R0.to ? byKey[R0.to] : null;
  const kinds = o ? relKinds(e, o, R0.fixed) : { list: [], preset: '' };
  if (o && !kinds.list.some(x => x.id === R0.choice)) R0.choice = R0.fixed ? kinds.list[0].id : kinds.preset;
  const kind = kinds.list.find(x => x.id === R0.choice);

  // Step 1: with which element? The search, or the chosen element with 'Change'
  const step1 = h('fieldset', { class: 'rel-step' }, h('legend', { text: t('ui.label.rel_step_element') }),
    o ? h('div', { class: 'rel-picked' },
      h('span', { text: t('ui.text.name_paren', { name: val(o, K.attr.name) || o.key, extra: o.key }) }),
      h('button', { type: 'button', class: 'small ghost', id: 'rel-change', text: t('ui.button.rel_change_element'),
        onclick: () => { R0.to = ''; R0.choice = R0.fixed ? 'out:' + R0.fixed : ''; R0.err = ''; renderPanel(k); const q = $('#rel-search-q'); if (q) q.focus(); } }))
      : elementSearch({ id: 'rel-search', elements: targets,
        onPick: x => { R0.to = x.key; R0.err = ''; R0.field = ''; renderPanel(k); const f = $('#panel .rel-kinds input:checked') || $('#panel .rel-kinds input') || $('#rel-change'); if (f) f.focus(); } }),
    err('to'));

  // Step 2: how are they connected? Only the kinds allowed for this pair;
  // with a fixed kind just the texts of that kind
  let step2 = null;
  if (o && R0.fixed && kind) {
    // the kind already stands above ('Relationship: serves'); a title line only for 'General dependency'
    const x = relKindTexts(kind, e, o);
    step2 = h('div', { class: 'rel-kind-fixed' }, relKindBody(kind.type === K.rel.depends_on ? x : { ...x, title: '' }), err('type'));
  } else if (o) {
    // the message without a chosen kind stands at the list, above the first kind
    const kindErr = R0.field === 'type' && R0.err;
    step2 = h('fieldset', { class: 'rel-step rel-kinds' + (kindErr ? ' invalid' : ''), role: 'radiogroup',
      'aria-invalid': kindErr ? 'true' : null, 'aria-describedby': kindErr ? 'rel-kind-err' : null },
      h('legend', { text: t('ui.label.rel_step_kind') }),
      kindErr ? h('p', { id: 'rel-kind-err', class: 'rk-err', role: 'alert', text: R0.err }) : null,
      kinds.list.map(x => h('label', { class: 'rel-kind' + (x.id === R0.choice ? ' chosen' : '') },
        h('input', { type: 'radio', name: 'rel-kind', value: x.id, checked: x.id === R0.choice,
          onchange: () => { R0.choice = x.id; R0.err = ''; renderPanel(k); const r = $(`#panel .rel-kinds input[value="${x.id}"]`); if (r) r.focus(); } }),
        h('span', { class: 'rk-body' }, relKindBody(relKindTexts(x, e, o))))));
  }

  // Extra details of the chosen kind: interface, effect for initiatives, description always
  const names = !kind ? [] : kind.type === K.rel.exchanges_data_with ? [...IFACE, K.relattr.description]
    : kind.type === K.rel.affects ? [K.relattr.effect, K.relattr.description] : [K.relattr.description];
  const extras = names.map(n => {
    const ad = relAttrDef(n);
    const id = 'rel-a-' + n.replace(/\W+/g, '_');
    let input;
    if (ad.kind === 'enum') {
      input = h('select', { id }, h('option', { value: '', text: t('ui.option.empty') }), ad.enum.map(x => h('option', { value: x, text: tEnum(n, x), selected: R0.attrs[n] === x })));
    } else {
      input = h('input', { id, type: 'text', value: R0.attrs[n] || '',
        placeholder: n === K.relattr.direction ? t('ui.placeholder.direction') : n === K.relattr.data_objects ? t('ui.placeholder.data_objects') : '' });
    }
    input.addEventListener('change', ev => { R0.attrs[n] = ev.target.value; });
    input.addEventListener('input', ev => { R0.attrs[n] = ev.target.value; });
    return h('label', null, tRelAttr(n), input, err(n));
  });

  const submit = async () => {
    if (!o) { R0.field = 'to'; R0.err = t('ui.text.pick_element'); renderPanel(k); const q = $('#rel-search-q'); if (q) q.focus(); return; }
    if (!kind) { R0.field = 'type'; R0.err = t('ui.text.rel_pick_kind'); renderPanel(k); const r = $('#panel .rel-kinds input'); if (r) r.focus(); return; }
    // only the attributes of the chosen kind
    const attrs = Object.fromEntries(Object.entries(R0.attrs).filter(([n, v]) => names.includes(n) && v !== ''));
    const body = { type: kind.type, from: kind.dir === 'out' ? k : o.key, to: kind.dir === 'out' ? o.key : k, attrs };
    try {
      await postJSON('/api/manual/relation', body);
    } catch (ex) {
      // "from"/"to" belong to the other element (step 1)
      R0.field = (ex.field === 'from' || ex.field === 'to') ? 'to' : (ex.field || 'type');
      R0.err = ex.message;
      renderPanel(k);
      return;
    }
    ED.rel = null;
    await reloadPanel(k);
    focusRelAdd();
  };
  return h('div', { class: 'relform', role: 'group', 'aria-label': t('ui.label.new_relation') },
    !can(R.edit) ? h('p', { class: 'note maint-note', text: MAINT_REL_NOTE() }) : null,
    R0.fixed ? h('p', { class: 'rel-fixed', text: t('ui.text.rel_fixed', { rel: tRel(R0.fixed) }) }) : null,
    step1, step2, extras,
    h('div', { class: 'edit-actions' },
      h('button', { type: 'button', class: 'primary', text: t('ui.button.add'), onclick: submit }),
      h('button', { type: 'button', class: 'ghost', text: t('ui.button.cancel'), onclick: () => { ED.rel = null; renderPanel(k); focusRelAdd(); } })));
}

async function deleteRelation(k, r) {
  if (!confirm(t('ui.text.confirm_delete_relation', { from: nameOf(r.from), rel: tRel(r.type), to: nameOf(r.to) }))) return;
  try {
    await postJSON('/api/manual/relation/delete', { id: r.id });
  } catch (err) {
    alert(err.message);
  }
  await reloadPanel(k);
}

async function deleteElement(e) {
  const n = relCount(e.key);
  const rels = n === 0 ? t('ui.text.delete_no_relations') : t('ui.text.delete_relations', { n });
  if (!confirm(t('ui.text.confirm_delete_element', { name: val(e, K.attr.name) || e.key, key: e.key, relations: rels }))) return;
  try {
    await postJSON('/api/manual/element/delete', { key: e.key });
  } catch (err) {
    alert(err.message);
    return;
  }
  closePanel();
  await load();
}

// 'Maintaining accounts': directly entered and inherited ('via …'),
// with a note if an entry has no effect. Only architect and
// administrator can change them, and only the direct entries.
let NAMES = null; // people for the selection, GET /api/users/names
function maintText(m) {
  const name = m.via ? t('ui.text.maint_via', { name: m.name, via: nameOf(m.via) }) : m.name;
  if (m.effective) return name;
  return m.roleLabel === t('role.label.maintainer') ? t('ui.text.maint_locked', { name }) : t('ui.text.maint_wrong_role', { name, role: m.roleLabel });
}
function maintRow(e) {
  const k = e.key;
  const list = maintainersOf(k);
  if (!list.length && !can(R.maint)) return null;
  const dt = h('dt', { text: t('ui.label.maintainers') });
  if (ED.maint) return [dt, h('dd', null, maintForm(e, list))];
  const dd = h('dd', { class: 'maint' });
  const value = list.length ? h('span', null, ...list.flatMap((m, i) => [i ? t('ui.text.list_sep') : '', h('span', { class: m.effective ? '' : 'muted', text: maintText(m) })]))
    : h('span', { class: 'muted', text: '–' });
  dd.append(h('span', { class: 'fv' }, value,
    can(R.maint) ? h('button', { type: 'button', class: 'icon', title: t('ui.hint.maintainers_edit'), 'aria-label': t('ui.hint.maintainers_edit'), text: '✎',
      onclick: () => openMaint(k) } ) : null));
  if (list.some(m => !m.effective)) dd.append(h('span', { class: 'note', text: t('ui.text.maint_not_effective') }));
  else if (list.length) dd.append(h('span', { class: 'note', text: t('ui.text.maint_effective') }));
  return [dt, dd];
}
async function openMaint(k) {
  ED.attr = null; ED.rel = null;
  try {
    NAMES = await api('/api/users/names');
  } catch (err) {
    alert(err.message);
    return;
  }
  ED.maint = { sel: new Set(maintainersOf(k).filter(m => !m.via).map(m => m.userId)), err: '' };
  renderPanel(k);
}
function maintForm(e, list) {
  const k = e.key;
  const inherited = list.filter(m => m.via);
  const people = (NAMES || []).filter(n => n.active || ED.maint.sel.has(n.id));
  const boxes = people.map(n => {
    const cb = h('input', { type: 'checkbox', checked: ED.maint.sel.has(n.id) });
    cb.addEventListener('change', () => { cb.checked ? ED.maint.sel.add(n.id) : ED.maint.sel.delete(n.id); });
    const why = !n.active ? ' – ' + t('ui.text.locked') : n.role !== 'maintainer' ? ' – ' + t('ui.text.maint_role_no_effect', { role: n.roleLabel }) : '';
    return h('label', { class: 'chk' }, cb, h('span', null, t('ui.text.name_paren', { name: n.name, extra: n.username }), h('span', { class: 'muted', text: why })));
  });
  const save = async () => {
    try {
      await postJSON('/api/manual/maintainers', { key: k, users: [...ED.maint.sel] });
    } catch (err) {
      ED.maint.err = err.message;
      renderPanel(k);
      return;
    }
    ED.maint = null;
    await reloadPanel(k);
  };
  return h('div', { class: 'edit maint-edit', role: 'group', 'aria-label': t('ui.label.maintainers') },
    people.length ? h('div', { class: 'maint-list' }, boxes) : h('p', { class: 'muted', text: t('ui.text.no_people') }),
    inherited.length ? h('p', { class: 'note', text: t('ui.text.maint_inherited', { list: inherited.map(maintText).join(t('ui.text.list_sep')) }) }) : null,
    h('p', { class: 'note', text: t('ui.text.maint_rule', { part_of: tRel(K.rel.part_of) }) }),
    h('div', { class: 'edit-actions' },
      h('button', { type: 'button', class: 'primary', text: t('ui.button.save'), onclick: save }),
      h('button', { type: 'button', class: 'ghost', text: t('ui.button.cancel'), onclick: () => { ED.maint = null; renderPanel(k); } })),
    h('p', { class: 'field-err', role: 'alert', text: ED.maint.err, hidden: !ED.maint.err }));
}

// Side panel in eight areas:
// head with the right, action needed (both always open),
// relationships, key details, more details, maintenance, tools, empty
// fields and deleting. Areas 3 to 8 are <details> (keyboard and screen
// readers from the browser); their state is remembered per browser
// (PANEL_OPEN_KEY), with exceptions: a contradiction opens 'more details',
// the relationship dialog opens 'relationships', a field being edited opens
// its area. Which fields are key details comes from the server
// (S.mainAttrs, model.MainAttrs).
const PANEL_OPEN_KEY = 'ea.panel.open';
const PANEL_DEFAULT = { rel: true, main: true, portfolio: false, more: false, maint: false, tools: false, empty: false };
let PANEL_PREF = (() => { try { return JSON.parse(localStorage.getItem(PANEL_OPEN_KEY) || '{}') || {}; } catch (_) { return {}; } })();
const PS = { key: '', open: {} }; // open areas of the panel shown
function panelSection(id, title, kids) {
  const d = h('details', { class: 'p-sec p-' + id, open: !!PS.open[id] }, h('summary', null, h('h3', { text: title })), kids);
  d.addEventListener('toggle', () => {
    if (d.open === !!PS.open[id]) return; // set by the program, not by the person
    PS.open[id] = d.open; PANEL_PREF[id] = d.open;
    try { localStorage.setItem(PANEL_OPEN_KEY, JSON.stringify(PANEL_PREF)); } catch (_) { /* storage blocked: only for this visit */ }
  });
  return d;
}
const fieldId = name => 'pf-' + name.replace(/\W+/g, '_');
const originId = name => 'po-' + name.replace(/\W+/g, '_');
// jumpTo opens an area of the panel and moves the focus to the row id in it
function jumpTo(k, area, id) {
  PS.open[area] = true; renderPanel(k);
  const dt = document.getElementById(id);
  if (dt) { dt.scrollIntoView({ block: 'center' }); dt.focus(); }
}
// focusRelAdd: after closing the relationship dialog the focus returns to its button
const focusRelAdd = () => { const b = $('#rel-add'); if (b) b.focus(); };

// What the server computes for the area 'Portfolio': suggestion, hints,
// what implements the decision, supporting facts per axis.
const initiativeText = x => t('ui.text.pf_initiative', { effect: tEnum(K.relattr.effect, x.effect), date: fmtDate(x.end) });
const successorText = x => (x.from ? t('ui.text.pf_successor_from', { date: fmtDate(x.from) }) : t('ui.text.pf_successor'));
// implementedBy: initiatives and successors as links, for the panel and the list
function implementedBy(it) {
  const im = it.implementation;
  if (!im) return [];
  const link = (key, name, extra) => h('span', { class: 'pf-by' }, h('button', { type: 'button', class: 'link', title: name, text: key, onclick: ev => { ev.stopPropagation(); select(key); } }), ' ' + extra);
  return [...im.initiatives.map(x => link(x.initiative, x.name, initiativeText(x))), ...im.successors.map(x => link(x.key, x.name, successorText(x)))];
}
// portfolioNotes: the gaps of an application and the hints that belong to no
// gap (target state), each once; gap is missing for a mere hint. A gap whose
// decision is open carries the button in the panel (effect).
function portfolioNotes(it) {
  return [...it.gaps.map(g => ({ gap: g, text: g.text })), ...it.hints.filter(x => !it.gaps.some(g => g.text.includes(x))).map(x => ({ text: x }))];
}
const pfOpenGap = it => it.gaps.some(g => g.effect);
function portfolioBox(e) {
  const box = h('div', { id: 'panel-portfolio' });
  if (!pfFresh()) { box.append(h('p', { class: 'muted', text: t('ui.text.pf_loading') })); return box; }
  if (PF.err) { box.append(h('p', { class: 'field-err', role: 'alert', text: t('ui.text.pf_failed', { error: PF.err }) })); return box; }
  const it = pfOf(e.key);
  if (!it) { box.append(h('p', { class: 'muted', text: t('ui.text.pf_not_listed') })); return box; }
  if (picMode() === K.mode.target) box.append(h('p', { class: 'muted', text: t('ui.text.pf_target', { date: fmtDate(F.date) }) }));
  const missing = [[K.attr.business_value, it.businessValue], [K.attr.technical_quality, it.technicalQuality]].filter(x => !x[1]).map(x => tAttr(x[0]));
  const unassessed = it.gaps.some(g => g.kind === K.gap.application_unassessed); // the gap names the missing ratings
  if (it.suggestion || !unassessed) box.append(h('p', { class: 'pf-suggestion', text: it.suggestion
    ? t('ui.text.pf_suggestion', { decision: tEnum(K.attr.portfolio_decision, it.suggestion) })
    : t('ui.text.pf_no_suggestion', { fields: missing.join(t('ui.text.list_sep')) }) }));
  const newInitiative = () => (can(R.create) ? h('button', { type: 'button', id: 'pf-new', class: 'ghost small', text: t('ui.button.pf_initiative'),
    onclick: () => { NEW.type = K.type.initiative; openCreate(e.key, it.implementation.effect); } }) : null);
  for (const x of portfolioNotes(it)) {
    box.append(x.gap ? h('div', { class: 'alert' }, h('div', null, sevBadge(x.gap.severity), ' ' + t('ui.text.pf_gap', { title: x.gap.title, text: x.text })), x.gap.effect ? newInitiative() : null)
      : h('div', { class: 'alert', text: '⚠ ' + x.text }));
  }
  if (it.deviates && (it.note || '').trim()) box.append(h('p', { class: 'muted', text: t('ui.text.pf_deviates_noted') }));
  const by = implementedBy(it);
  if (by.length) box.append(h('p', { class: 'pf-impl' }, t('ui.text.pf_implemented_by') + ' ', by.flatMap((x, i) => (i ? [t('ui.text.list_sep'), x] : [x]))));
  if (pfIsOpen(it) && !pfOpenGap(it)) box.append(h('div', { class: 'alert' }, h('div', { text: t('ui.text.pf_open') }), newInitiative()));
  for (const axis of [K.attr.business_value, K.attr.technical_quality]) {
    const facts = it.facts.filter(f => f.axis === axis);
    if (facts.length) box.append(h('h4', { class: 'p-origin-h', text: t('ui.heading.pf_facts', { axis: tAttr(axis) }) }), h('ul', { class: 'pf-facts' }, facts.map(f => h('li', { text: f.text }))));
  }
  return box;
}

function renderPanel(k) {
  const p = $('#panel');
  const e = byKey[k];
  if (!e) { p.hidden = true; return; }
  if (ED.key !== k) { ED.key = k; ED.attr = null; ED.err = ''; ED.draft = null; ED.rel = null; ED.maint = null; }
  const td = typeDef[e.type];
  const mains = S.mainAttrs[e.type] || [];
  const conflicts = conflictsOf(e);
  const pfFields = pfType(e) ? PF_ATTRS : [];
  // area of a field; the origin of a key detail stands under 'more'
  const areaOf = name => (pfFields.includes(name) ? 'portfolio' : e.attrs[name] ? 'more' : 'empty');
  if (PS.key !== k) {
    PS.key = k; PS.open = { ...PANEL_DEFAULT, ...PANEL_PREF };
    for (const [name] of conflicts) PS.open[areaOf(name)] = true;
    // a jump from the portfolio opens its area until the person decides otherwise
    if (PS.fromPortfolio && !('portfolio' in PANEL_PREF)) PS.open.portfolio = true;
  }
  if (ED.rel) PS.open.rel = true;
  if (ED.maint) PS.open.maint = true;
  if (ED.attr) PS.open[mains.includes(ED.attr) ? 'main' : areaOf(ED.attr)] = true;

  // 1 head: name, type and key, one line on the right
  const close = h('button', { class: 'close', 'aria-label': t('ui.label.close'), text: '×', onclick: closePanel });
  const kids = [close, h('h2', { text: val(e, K.attr.name) || e.key }), h('div', { class: 'sub', text: t('ui.text.type_key', { type: td.label, key: e.key }) })];
  if (isMaint() && mineOf(k)) kids.push(h('p', { class: 'p-right', text: t('ui.text.panel_mine') }));
  else if (isMaint()) kids.push(h('p', { class: 'p-right maint-view', text: t('ui.text.maint_view_only', { maintainers: t('ui.label.maintainers') }) }));
  else if (!canEdit(k)) kids.push(h('p', { class: 'p-right', text: t('ui.text.panel_view_only') }));

  // notes on the view (difference view, target state): about the view, not the element
  const pe = picOf(e);
  if (CX) {
    const lines = [diffText(e), ...gapDiffsOf(e).map(gapDiffText)].filter(Boolean);
    kids.push(h('div', { class: 'alert info diff-panel' }, ...(lines.length ? lines : [t('ui.text.diff_none', { date: fmtDate(C.to) })]).map(l => h('div', { text: l }))));
  } else if (P && P.mode === K.mode.target && !pe.in && pe.note) kids.push(h('div', { class: 'alert info', text: t('ui.text.not_in_picture', { date: fmtDate(P.date), note: pe.note }) }));
  const chg = pe.in && !CX ? changesText(e) : '';
  if (chg) kids.push(h('div', { class: 'alert info', text: '↻ ' + chg }));

  // 2 action needed: always open, missing when there is nothing to do
  const acts = [];
  const need = actionOf(e);
  if (need) acts.push(h('div', { class: 'alert', text: actionText(e, '⚠ ') }));
  const gap = gapText(e);
  if (gap) acts.push(h('div', { class: 'alert', text: gap }));
  for (const g of planGapsOf(e)) acts.push(h('div', { class: 'alert', text: '⚠ ' + g }));
  const succ = (inR[e.key] || []).filter(r => r.type === K.rel.replaces);
  if (succ.length) acts.push(h('div', { class: 'alert', text: t('ui.text.replaced_by', { list: succ.map(r => nameOf(r.from)).join(t('ui.text.list_sep')) }) }));
  if (conflicts.length) {
    const links = conflicts.flatMap(([name], i) => [i ? t('ui.text.list_sep') : '', h('a', { href: '#' + fieldId(name), class: 'link', text: tAttr(name),
      onclick: ev => { ev.preventDefault(); jumpTo(k, areaOf(name), mains.includes(name) ? originId(name) : fieldId(name)); } })]);
    acts.push(h('div', { class: 'alert' }, t('ui.text.panel_conflicts', { n: conflicts.length }), ' ', ...links));
  }
  if (acts.length) kids.push(h('section', { class: 'p-action', 'aria-labelledby': 'p-action-h' }, h('h3', { id: 'p-action-h', text: t('ui.heading.panel_action') }), acts));

  // 3 relationships, with '+ Add relationship' in the heading line and the dialog below it
  const rels = [];
  for (const r of outR[k] || []) rels.push({ label: tRel(r.type), other: r.to, r });
  for (const r of inR[k] || []) rels.push({ label: tInv(r.type), other: r.from, r });
  const relKids = [];
  if (ED.rel && canEdit(k)) relKids.push(relForm(e));
  if (rels.length) {
    const groups = new Map();
    for (const x of rels) {
      if (!groups.has(x.label)) groups.set(x.label, []);
      groups.get(x.label).push(x);
    }
    const ul = h('ul', { class: 'rels' });
    for (const [label, list] of groups) {
      for (const x of list) {
        const li = h('li', null,
          canRel(x.r) ? h('button', { type: 'button', class: 'icon del', title: t('ui.hint.delete_relation'), 'aria-label': t('ui.label.delete_relation', { rel: label, name: nameOf(x.other) }), text: '×', onclick: () => deleteRelation(k, x.r) }) : null,
          h('span', { class: 'rel', text: label }),
          h('button', { class: 'link', type: 'button', onclick: () => select(x.other), text: nameOf(x.other) }),
          h('span', { class: 'muted', text: byKey[x.other] ? ' ' + t('ui.text.paren', { text: typeDef[byKey[x.other].type].label }) : '' }),
          P && P.mode === K.mode.target && byKey[x.other] && !picOf(byKey[x.other]).in ? h('span', { class: 'muted', text: ' – ' + t('ui.text.not_in_picture_short') }) : null);
        const a = x.r.attrs;
        const parts = IFACE.slice(0, 4).map(n => a[n] && a[n].v).filter(Boolean);
        if (parts.length) li.append(h('span', { class: 'iface', text: parts.join(' · ') }));
        const dob = a[K.relattr.data_objects], eff = a[K.relattr.effect], desc = a[K.relattr.description];
        if (dob) li.append(h('span', { class: 'iface', text: t('ui.text.rel_data', { list: dob.v.split(';').map(s => nameOf(s.trim())).join(t('ui.text.list_sep')) }) }));
        if (eff) li.append(h('span', { class: 'iface', text: t('ui.text.field_value', { field: tRelAttr(K.relattr.effect), value: tEnum(K.relattr.effect, eff.v) }) }));
        if (desc) li.append(h('span', { class: 'iface', text: desc.v }));
        ul.append(li);
      }
    }
    relKids.push(ul);
  }
  const relAdd = canEdit(k) && !ED.rel ? h('button', { type: 'button', id: 'rel-add', class: 'ghost small rel-add', text: t('ui.button.add_relation'),
    onclick: () => { ED.rel = newRelDraft(); ED.attr = null; renderPanel(k); const q = $('#rel-search-q'); if (q) q.focus(); } }) : null;
  kids.push(h('div', { class: 'p-rel-wrap' }, relAdd, panelSection('rel', t('ui.heading.relations', { n: rels.length }), relKids)));

  // 4 key details (with the derived criticality next to it) and portfolio, 5 more details, 8 empty fields
  const mainDl = h('dl'), pfDl = h('dl'), moreDl = h('dl'), emptyDl = h('dl'), originDl = h('dl');
  let empties = 0;
  const der = derivedOf(e.key);
  const ec = pe.crit;
  const critRow = () => {
    if (!ec) return [];
    const own = val(e, K.attr.criticality);
    const when = P.mode === K.mode.target ? t('ui.text.in_picture_suffix', { date: fmtDate(P.date) }) : '';
    return [h('dt', { text: t(own ? 'ui.label.crit_would_derive' : 'ui.label.crit_derived', { attr: tAttr(K.attr.criticality) }) }),
      h('dd', { class: 'derived-crit' }, own ? h('span', { class: 'muted', text: tEnum(K.attr.criticality, ec.value) }) : tEnum(K.attr.criticality, ec.value),
        h('span', { class: 'note', text: own ? t('ui.text.crit_own', { value: tEnum(K.attr.criticality, own), when, reason: ec.text }) : t('ui.text.crit_max', { when, reason: ec.text }) }))];
  };
  for (const ad of td.attrs) {
    if (ad.name === K.attr.name) { if (e.attrs[ad.name] || ED.attr === ad.name) moreDl.append(...fieldRow(e, ad)); else { emptyDl.append(...fieldRow(e, ad)); empties++; } continue; }
    if (pfFields.includes(ad.name)) { pfDl.append(...fieldRow(e, ad)); continue; }
    if (mains.includes(ad.name)) {
      mainDl.append(...fieldRow(e, ad, true));
      if (e.attrs[ad.name]) originDl.append(...originRow(e, ad));
      if (ad.name === K.attr.criticality) mainDl.append(...critRow());
    } else if (e.attrs[ad.name]) moreDl.append(...fieldRow(e, ad));
    else { emptyDl.append(...fieldRow(e, ad)); empties++; }
  }
  if (!mains.includes(K.attr.criticality)) moreDl.append(...critRow());
  const ba = der.opMode;
  if (ba && !ba.own) moreDl.append(h('dt', { text: tAttr(K.attr.operating_mode) }), h('dd', null, ba.value, h('span', { class: 'note', text: ba.text })));
  const sb = der.protection;
  if (sb) moreDl.append(h('dt', { text: tAttr(K.attr.protection_need) }), h('dd', null, tEnum(K.attr.protection_need, sb.value), h('span', { class: 'note', text: sb.text })));
  const users = usersOf(e);
  if (users.length) {
    // for IT systems and hardware only the names, reasons in the tooltip (long paths)
    const short = e.type === K.type.it_system || e.type === K.type.hardware;
    const when = P.mode === K.mode.target ? ' ' + t('ui.text.in_picture_paren', { date: fmtDate(P.date) }) : '';
    const dd = h('dd', { class: 'users' });
    users.forEach((u, i) => {
      if (i) dd.append(t('ui.text.list_sep'));
      // link instead of button: wraps as text, the comma stays with the entry
      dd.append(h('a', { href: '#', class: 'link', title: short ? useText(u) : t('ui.hint.area_panel'), text: useText(u, !short),
        onclick: ev => { ev.preventDefault(); select(u.key); } }));
    });
    const n = pe.areas || 0;
    dd.append(h('span', { class: 'note', text: t('ui.text.used_by_areas', { n }) }));
    moreDl.append(h('dt', { text: t('ui.label.used_by') + when }), dd);
  }
  const unit = e.type === K.type.business_unit ? unitOf(e.key) : null;
  if (unit) {
    moreDl.append(h('dt', { text: t('ui.label.used_apps') }), h('dd', null, String(unit.apps),
      h('span', { class: 'note', text: t('ui.text.used_apps_note') + (P.mode === K.mode.target ? t('ui.text.in_picture_suffix', { date: fmtDate(P.date) }) : '') })));
  }
  if (mains.length) kids.push(panelSection('main', t('ui.heading.panel_main'), mainDl));
  // portfolio, only at the types the server names; the calculation is
  // fetched when the area is open
  if (pfFields.length) {
    const sec = panelSection('portfolio', t('ui.heading.panel_portfolio'), [pfDl, portfolioBox(e)]);
    sec.addEventListener('toggle', () => { if (sec.open) wantPortfolio(); });
    kids.push(sec);
  }
  // 5 more details, then the origin of the key details
  const more = moreDl.querySelectorAll(':scope > dt').length;
  if (more || originDl.firstChild) {
    kids.push(panelSection('more', t('ui.heading.panel_more', { n: more }), [more ? moreDl : null,
      originDl.firstChild ? h('h4', { class: 'p-origin-h', text: t('ui.heading.panel_origin') }) : null,
      originDl.firstChild ? originDl : null]));
  }

  // 6 maintenance
  const mrow = maintRow(e);
  if (mrow) kids.push(panelSection('maint', t('ui.heading.panel_maint'), h('dl', null, mrow)));

  // 7 tools
  const tools = [
    h('button', { type: 'button', class: 'ghost', text: t('ui.button.show_impact'), title: t('ui.hint.show_impact'), onclick: () => showGraph(k, 'up') }),
    h('button', { type: 'button', class: 'ghost', text: t('ui.button.show_dependencies'), title: t('ui.hint.show_dependencies'), onclick: () => showGraph(k, 'down') })];
  if (e.type === K.type.initiative) {
    tools.push(h('button', { type: 'button', class: 'ghost', text: t('ui.button.show_on_map'), onclick: () => {
      F.proj = k; $('#f-proj').value = k; closePanel(); showView('map'); renderMap();
    } }));
  }
  if (unit) {
    tools.push(h('button', { type: 'button', class: 'ghost', text: t('ui.button.filter_area'), title: t('ui.hint.filter_area'), onclick: () => {
      F.area = k; refreshAreas(); closePanel(); showView('map'); renderMap();
    } }));
  }
  kids.push(panelSection('tools', t('ui.heading.panel_tools'), h('div', { class: 'panel-actions' }, tools)));

  // 8 empty fields and deleting
  if (empties || can(R.del)) {
    kids.push(panelSection('empty', t(can(R.del) ? 'ui.heading.panel_empty_delete' : 'ui.heading.panel_empty', { n: empties }), [
      empties ? emptyDl : null,
      can(R.del) ? h('div', { class: 'danger-zone' }, h('button', { type: 'button', class: 'danger', text: t('ui.button.delete_element'), onclick: () => deleteElement(e) })) : null]));
  }
  p.replaceChildren(...kids);
  p.hidden = false;
  if (pfFields.length && PS.open.portfolio) wantPortfolio();
}

// Create a new element: type, key (suggested, editable), name
// For an initiative also start, end, status and responsible in the same
// request (form '+ Initiative' of the roadmap).
// affects: key of the element of a gap ('Create initiative for this gap'),
// sent along so that the server creates the 'affects' in the same step.
// effect: null at a gap (stays empty); from the portfolio the effect the
// server names for the decision, which the person may change.
const NEW = { type: '', key: '', keyEdited: false, name: '', attrs: {}, affects: '', effect: null, err: '', field: '' };
const newInitiativeFields = () => [K.attr.start_date, K.attr.end_date, K.attr.status, K.attr.responsible];

async function suggestNewKey() {
  try {
    const r = await api('/api/manual/suggest-key?type=' + encodeURIComponent(NEW.type));
    if (!NEW.keyEdited) NEW.key = r.key;
  } catch (_) { // the suggestion is only a help; never keep the one for another type
    if (!NEW.keyEdited) NEW.key = '';
  }
}

async function openCreate(affects = '', effect = null) {
  sel = null; highlight(null);
  Object.assign(NEW, { key: '', keyEdited: false, name: '', attrs: { [K.attr.status]: K.status.planned }, affects, effect, err: '', field: '' });
  await suggestNewKey();
  renderCreate();
  $('#new-name').focus();
}

function renderCreate() {
  const p = $('#panel');
  const err = f => (NEW.field === f && NEW.err) ? h('p', { class: 'field-err', role: 'alert', text: NEW.err }) : null;
  const typeSel = h('select', { id: 'new-type', onchange: async ev => { NEW.type = ev.target.value; await suggestNewKey(); renderCreate(); } },
    S.types.map(el => h('option', { value: el.id, text: el.label, selected: el.id === NEW.type })));
  const keyIn = h('input', { id: 'new-key', type: 'text', value: NEW.key, oninput: ev => { NEW.key = ev.target.value; NEW.keyEdited = NEW.key.trim() !== ''; } });
  const nameIn = h('input', { id: 'new-name', type: 'text', value: NEW.name, oninput: ev => { NEW.name = ev.target.value; } });
  const isInit = NEW.type === K.type.initiative;
  const fieldIn = a => {
    const set = ev => { NEW.attrs[a] = ev.target.value; };
    const v = NEW.attrs[a] || '';
    if (a === K.attr.status) return h('select', { id: 'new-' + a, onchange: set }, PSTATUS.map(st => h('option', { value: st, text: tEnum(a, st), selected: st === v })));
    return h('input', { id: 'new-' + a, type: a === K.attr.responsible ? 'text' : 'date', value: v, oninput: set });
  };
  const effectIn = () => {
    const el = fieldInput(S.relAttrs.find(a => a.name === K.relattr.effect), NEW.effect, 'new-effect');
    el.addEventListener('change', () => { NEW.effect = el.value; });
    return el;
  };
  const extra = isInit ? newInitiativeFields().map(a => h('label', null, tAttr(a), fieldIn(a), err(a))) : [];
  const submit = async () => {
    try {
      const attrs = {};
      if (isInit) for (const a of newInitiativeFields()) if (NEW.attrs[a]) attrs[a] = NEW.attrs[a];
      const body = { type: NEW.type, key: NEW.key, name: NEW.name, attrs };
      if (isInit && NEW.affects) body.affects = NEW.affects;
      if (body.affects && NEW.effect) body.effect = NEW.effect;
      const r = await postJSON('/api/manual/element', body);
      await load();
      select(r.key);
    } catch (ex) {
      NEW.err = ex.message; NEW.field = ex.field === 'to' ? 'affects' : (ex.field || 'name');
      renderCreate();
    }
  };
  for (const i of [keyIn, nameIn]) i.addEventListener('keydown', ev => { if (ev.key === 'Enter') { ev.preventDefault(); submit(); } });
  p.replaceChildren(
    h('button', { class: 'close', 'aria-label': t('ui.label.close'), text: '×', onclick: closePanel }),
    h('h2', { text: t('ui.heading.new_element') }),
    h('div', { class: 'sub', text: isInit ? t('ui.text.new_initiative_note') : t('ui.text.new_element_note', { initiative: t('type.initiative') }) }),
    h('div', { class: 'relform' },
      h('label', null, t('ui.label.element_type'), typeSel, err('type')),
      h('label', null, t('ui.label.new_key'), keyIn, err('key')),
      h('label', null, tAttr(K.attr.name), nameIn, err('name')),
      ...extra,
      isInit && NEW.affects ? h('div', { class: 'new-affects' },
        h('p', { text: t('ui.text.field_value', { field: tRel(K.rel.affects), value: t('ui.text.name_paren', { name: nameOf(NEW.affects), extra: NEW.affects }) }) }),
        NEW.effect === null ? h('p', { class: 'muted', text: t('ui.text.gap_initiative_note', { effect: tRelAttr(K.relattr.effect) }) })
          : [h('label', null, tRelAttr(K.relattr.effect), effectIn()), err(K.relattr.effect), h('p', { class: 'muted', text: t('ui.text.pf_initiative_note') })],
        h('button', { type: 'button', class: 'ghost', text: t('ui.button.drop_affects'), onclick: () => { NEW.affects = ''; renderCreate(); } }), err('affects')) : null,
      h('div', { class: 'edit-actions' },
        h('button', { type: 'button', class: 'primary', text: t('ui.button.create'), onclick: submit }),
        h('button', { type: 'button', class: 'ghost', text: t('ui.button.cancel'), onclick: closePanel }))));
  p.hidden = false;
}

// ---------------------------------------------------------------------------
// Import
// ---------------------------------------------------------------------------
const IM = { upload: null, sheet: null, preview: null, mapping: {}, key: '' };

// Tabs of the whole installation: they belong to no tenant.
const SYSTEM_VIEWS = ['users', 'tenants', 'sysaudit'];

// On a change of the tab: many tabs draw only what the page has loaded, so
// a light request with the check value asks whether the tenant is still the
// one shown; api() shows the notice to reload on a 409. Nothing else is
// done with the answer.
function checkTenant() {
  if (TENANT && !STALE) api('/api/v1/whoami').catch(() => { /* the tab itself reports errors */ });
}

function showView(v) {
  for (const b of document.querySelectorAll('.top nav button')) b.classList.toggle('active', b.dataset.view === v);
  $('#view-map').hidden = v !== 'map';
  $('#view-roadmap').hidden = v !== 'roadmap';
  $('#view-gaps').hidden = v !== 'gaps';
  $('#view-portfolio').hidden = v !== 'portfolio';
  $('#view-graph').hidden = v !== 'graph';
  $('#view-import').hidden = v !== 'import';
  $('#view-users').hidden = v !== 'users';
  $('#view-tenants').hidden = v !== 'tenants';
  $('#view-audit').hidden = v !== 'audit';
  $('#view-sysaudit').hidden = v !== 'sysaudit';
  if (!SYSTEM_VIEWS.includes(v)) checkTenant();
  if (v === 'users') loadUsers();
  if (v === 'tenants') { showTenantSub(TN.sub); loadTenants(); }
  if (v === 'sysaudit') loadLog(SA, 1);
  if (v === 'audit') loadAudit(1);
  if (v === 'roadmap') { renderRoadmap(); refreshPlans().then(fresh => { if (fresh && !$('#view-roadmap').hidden) renderRoadmap(); }); }
  if (v === 'gaps') renderGaps();
  if (v === 'graph') renderGraph();
  if (v === 'portfolio') { if (PF.err) wantPortfolio(); renderPortfolio(); }
  if (v === 'import' || v === 'users' || v === 'tenants' || v === 'audit' || v === 'sysaudit') $('#panel').hidden = true; else if (sel) renderPanel(sel);
}

function setMsg(id, text, cls) {
  const m = $(id);
  m.textContent = text || '';
  m.className = 'msg' + (cls ? ' ' + cls : '');
}

function currentSheet() {
  return IM.upload ? IM.upload.sheets.find(s => s.name === IM.sheet) : null;
}

async function onFile(ev) {
  const f = ev.target.files[0];
  IM.preview = null;
  $('#im-step3').hidden = true;
  if (!f) return;
  setMsg('#im-file-info', t('ui.text.reading_file'));
  const fd = new FormData();
  fd.append('file', f);
  try {
    IM.upload = await api('/api/import/upload', { method: 'POST', body: fd });
  } catch (err) {
    IM.upload = null;
    $('#im-sheet-wrap').hidden = true; $('#im-step2').hidden = true;
    setMsg('#im-file-info', err.message, 'err');
    return;
  }
  setMsg('#im-file-info', t('ui.text.file_sheets', { file: IM.upload.filename, n: IM.upload.sheets.length }));
  const sel2 = $('#im-sheet');
  sel2.replaceChildren(...IM.upload.sheets.map(s => h('option', { value: s.name, text: t('ui.option.sheet_rows', { name: s.name, n: s.count }) })));
  // Default: first sheet that has data and is not called "Hinweise"
  const first = IM.upload.sheets.find(s => s.count > 0 && s.headers.length > 1) || IM.upload.sheets[0];
  sel2.value = first.name;
  IM.sheet = first.name;
  $('#im-sheet-wrap').hidden = false;
  if (!$('#im-source').value || $('#im-source').dataset.auto === '1') {
    $('#im-source').value = IM.upload.filename; $('#im-source').dataset.auto = '1';
    updatePrioLock('#im-source', '#im-prio', '#im-prio-hint');
  }
  onSheet();
  setupBatch();
}

// ---- Multi-sheet import
const BT = { items: [] };

function setupBatch() {
  const known = IM.upload.sheets.filter(s => s.target && s.count > 0);
  $('#im-batch').hidden = !(IM.upload.sheets.length > 1 && known.length >= 2);
  $('#im-bresult').replaceChildren();
  setMsg('#im-bmsg', '');
  doneLabel('#im-bcommit', false, t('ui.button.commit_all'));
  $('#im-bcommit').disabled = true;
  if ($('#im-batch').hidden) return;
  if (!$('#im-bsource').value || $('#im-bsource').dataset.auto !== '0') {
    $('#im-bsource').value = IM.upload.filename; $('#im-bsource').dataset.auto = '1';
    updatePrioLock('#im-bsource', '#im-bprio', '#im-bprio-hint');
  }
  const rows = IM.upload.sheets.map(s => {
    const cb = h('input', { type: 'checkbox', 'data-sheet': s.name });
    cb.checked = !!s.target && s.count > 0;
    const sel3 = h('select', { 'data-sheet': s.name },
      h('option', { value: '', text: t('ui.option.skip_sheet') }),
      ...S.targets.map(x => h('option', { value: x.id, text: x.label })));
    sel3.value = s.target || '';
    sel3.addEventListener('change', () => { cb.checked = !!sel3.value; batchInvalidate(); });
    cb.addEventListener('change', () => { if (cb.checked && !sel3.value) cb.checked = false; batchInvalidate(); });
    return h('tr', null, h('td', null, cb),
      h('td', null, s.name, s.hint ? h('div', { class: 'muted small-hint', text: s.hint }) : null),
      h('td', { text: String(s.count) }), h('td', null, sel3));
  });
  $('#im-batch-table').replaceChildren(h('table', null,
    h('thead', null, h('tr', null, [t('ui.column.take'), t('ui.column.sheet'), t('ui.column.rows'), t('ui.label.import_target')].map(x => h('th', { text: x })))),
    h('tbody', null, rows)));
}

// After the import the button stays disabled and says why.
function doneLabel(sel, done, text) {
  $(sel).textContent = done ? t('ui.button.already_committed') : text;
}

function batchInvalidate() {
  BT.preview = null;
  doneLabel('#im-bcommit', false, t('ui.button.commit_all'));
  $('#im-bcommit').disabled = true;
  $('#im-bresult').replaceChildren();
}

function batchBody() {
  const items = [];
  for (const cb of document.querySelectorAll('#im-batch-table input[type=checkbox]')) {
    if (!cb.checked) continue;
    const target = document.querySelector(`#im-batch-table select[data-sheet="${CSS.escape(cb.dataset.sheet)}"]`).value;
    if (target) items.push({ sheet: cb.dataset.sheet, target });
  }
  return { uploadId: IM.upload.uploadId, source: $('#im-bsource').value.trim(), priority: parseInt($('#im-bprio').value, 10) || 50, items, atomic: $('#im-batomic').checked };
}

function batchCommitState() {
  const res = BT.preview;
  if (!res) return;
  doneLabel('#im-bcommit', false, t('ui.button.commit_all'));
  const blocked = $('#im-batomic').checked && res.errors > 0;
  $('#im-bcommit').disabled = blocked || (res.new + res.changed + res.unchanged) === 0;
  if (blocked) setMsg('#im-bmsg', atomicBlockMsg(res.errors), 'err');
  else setMsg('#im-bmsg', res.errors ? t('ui.text.rows_skipped', { n: res.errors }) : '');
}

// Warnings from the plausibility check (importcheck.go): not blocking,
// shown only in the preview.
function importWarnBox(items) {
  if (!items.length) return null;
  return h('div', { class: 'import-warn', role: 'alert' },
    h('b', { text: '⚠ ' + t('ui.text.check_before_commit', { n: items.length }) }),
    h('ul', null, items.map(el => h('li', { text: el }))),
    h('span', { class: 'muted', text: t('ui.text.commit_still_possible') }));
}

function renderBatch(res, committed) {
  const label = id => (S.targets.find(el => el.id === id) || { label: id }).label;
  const warns = committed ? [] : [...(res.warnings || []), ...res.sheets.flatMap(s => (s.result.warnings || []).map(w => t('ui.text.sheet_warning', { sheet: s.sheet, warning: w })))];
  const out = [importWarnBox(warns), h('div', { class: 'stats' }, statBox(res.new, t('ui.column.new')), statBox(res.changed, t('ui.column.changed')),
    statBox(res.unchanged, t('ui.column.unchanged')), statBox(res.errors, t('ui.column.errors'), true), statBox(res.conflicts, t('ui.column.conflicts')))];
  for (const s of res.sheets) {
    const r = s.result;
    out.push(h('div', { class: 'bsheet' },
      h('b', { text: t('ui.text.sheet_target', { sheet: s.sheet, target: label(s.target) }) + ' ' }),
      t('ui.text.sheet_counts', { new: r.new, changed: r.changed, unchanged: r.unchanged }) + (r.errors ? t('ui.text.list_sep') + t('ui.text.count_errors', { n: r.errors }) : '') +
      (r.conflicts.length ? t('ui.text.list_sep') + t('ui.text.count_conflicts', { n: r.conflicts.length }) : '')));
    const errs = r.details.filter(d => d.status === K.write.error);
    if (errs.length) out.push(h('table', null,
      h('thead', null, h('tr', null, [t('ui.column.row'), t('ui.column.key'), t('ui.column.problem')].map(x => h('th', { text: x })))),
      h('tbody', null, errs.map(d => h('tr', null, h('td', { text: String(d.row) }), h('td', { text: d.key }), h('td', { text: d.message }))))));
    out.push(...importNotes(r.details));
    if (r.conflicts.length) out.push(h('table', null,
      h('thead', null, h('tr', null, [t('ui.column.element'), t('ui.column.attribute'), t('ui.column.wins'), t('ui.column.differs')].map(x => h('th', { text: x })))),
      h('tbody', null, r.conflicts.map(c => h('tr', null, h('td', { text: t('ui.text.name_paren', { name: c.name, extra: c.key }) }), h('td', { text: c.attrLabel }),
        h('td', { text: c.winnerText }), h('td', { text: c.othersText.join('; ') }))))));
  }
  $('#im-bresult').replaceChildren(...out.filter(Boolean));
}

async function onBatchPreview() {
  setMsg('#im-bmsg', '');
  try {
    const res = await postJSON('/api/import/batch/preview', batchBody());
    BT.preview = res;
    renderBatch(res);
    batchCommitState();
  } catch (err) {
    setMsg('#im-bmsg', err.message, 'err');
  }
}

async function onBatchCommit() {
  $('#im-bcommit').disabled = true;
  try {
    const res = await postJSON('/api/import/batch/commit', batchBody());
    BT.preview = null;
    doneLabel('#im-bcommit', true);
    renderBatch(res, true);
    setMsg('#im-bmsg', t('ui.text.committed', { new: res.new, changed: res.changed }), 'ok');
    await load();
  } catch (err) {
    setMsg('#im-bmsg', err.message, 'err');
    $('#im-bcommit').disabled = false;
  }
}

function guessTarget(sheetName) {
  const n = sheetName.toLowerCase();
  for (const el of S.targets) if (el.label.toLowerCase() === n || el.id === n) return el.id;
  // Fallback if the server does not recognise the sheet: word beginnings of the
  // language (prefix.… in the language file, several separated by "|")
  const starts = (key, id) => (TX[key] || '').split('|').filter(p => p && n.startsWith(p)).length ? id : null;
  const rel = starts('prefix.import.target.relations', 'relations');
  if (rel) return rel;
  for (const id of Object.values(K.type)) { const g = starts('prefix.type.' + id, id); if (g) return g; }
  return null;
}

function onSheet() {
  IM.sheet = $('#im-sheet').value;
  const sh = currentSheet();
  $('#im-sample').replaceChildren(sh.hint ? h('div', { class: 'import-warn', role: 'note' }, h('b', { text: '⚠ ' }), sh.hint) : '', h('table', null,
    h('thead', null, h('tr', null, sh.headers.map(x => h('th', { text: x || t('ui.column.no_name') })))),
    h('tbody', null, sh.sample.map(r => h('tr', null, r.map(c => h('td', { text: c })))))));
  $('#im-step2').hidden = false;
  $('#im-step3').hidden = true;
  IM.preview = null;
  const el = $('#im-target');
  el.replaceChildren(...S.targets.map(x => h('option', { value: x.id, text: x.label })));
  const guess = sh.target || guessTarget(IM.sheet) || (S.elements.length && sh.headers.length <= 5 ? 'update' : K.type.application);
  el.value = guess;
  loadMapping();
}

async function loadMapping() {
  const sh = currentSheet();
  const target = $('#im-target').value;
  const sg = await postJSON('/api/import/mapping', { target, headers: sh.headers });
  IM.mapping = sg.mapping || {};
  IM.key = sg.keyColumn || '';
  $('#im-key-wrap').hidden = target === 'relations';
  const keySel = $('#im-key');
  keySel.replaceChildren(...sh.headers.filter(Boolean).map(x => h('option', { value: x, text: x })));
  keySel.value = sh.headers.includes(IM.key) ? IM.key : (sh.headers[0] || '');
  IM.key = keySel.value;
  renderMapping();
  $('#im-step3').hidden = true;
  setMsg('#im-msg', sg.saved ? t('ui.text.mapping_saved') : '');
}

function renderMapping() {
  const sh = currentSheet();
  const target = S.targets.find(x => x.id === $('#im-target').value);
  const rows = sh.headers.map((hd, i) => {
    if (!hd) return null;
    const isKey = target.id !== 'relations' && hd === IM.key;
    const sel3 = h('select', { 'aria-label': t('ui.label.mapping_for', { column: hd }), disabled: isKey },
      h('option', { value: '', text: isKey ? t('ui.option.key_column') : t('ui.option.ignore') }),
      ...target.attrs.map(a => h('option', { value: a, text: target.id === 'relations' ? t('import.column.' + a) : tAttr(a) })));
    sel3.value = IM.mapping[hd] || '';
    sel3.addEventListener('change', () => { IM.mapping[hd] = sel3.value; invalidate(); });
    return h('tr', null, h('td', { text: hd }), h('td', { class: 'muted', text: (sh.sample[0] || [])[i] || '' }), h('td', null, sel3));
  }).filter(Boolean);
  $('#im-mapping').replaceChildren(h('table', null,
    h('thead', null, h('tr', null, h('th', { text: t('ui.column.file_column') }), h('th', { text: t('ui.column.example') }), h('th', { text: t('ui.column.attribute') }))),
    h('tbody', null, rows)));
}

function invalidate(why = 'mapping') {
  IM.preview = null;
  doneLabel('#im-commit', false, t('ui.button.commit'));
  $('#im-commit').disabled = true;
  setMsg('#im-msg2', t('ui.text.preview_stale.' + why));
}

// 'All or nothing': if the preview reports errors, 'Import' stays disabled.
// The server checks the same again (atomicFailed).
function atomicBlockMsg(n) {
  return t('ui.text.atomic_blocked', { n });
}

function commitState() {
  const res = IM.preview;
  if (!res) return;
  doneLabel('#im-commit', false, t('ui.button.commit'));
  const blocked = $('#im-atomic').checked && res.errors > 0;
  $('#im-commit').disabled = blocked || res.rows === 0 || (res.new + res.changed + res.unchanged) === 0;
  if (blocked) setMsg('#im-msg2', atomicBlockMsg(res.errors), 'err');
  else setMsg('#im-msg2', res.errors ? t('ui.text.rows_skipped', { n: res.errors }) : '');
}

function importBody() {
  const mapping = {};
  for (const [k, v] of Object.entries(IM.mapping)) if (v) mapping[k] = v;
  return {
    uploadId: IM.upload.uploadId, sheet: IM.sheet, target: $('#im-target').value,
    keyColumn: $('#im-target').value === 'relations' ? '' : IM.key, mapping,
    source: $('#im-source').value.trim(), priority: parseInt($('#im-prio').value, 10) || 0,
    atomic: $('#im-atomic').checked,
  };
}

// Rows that are applied except for one value the account may not set
function importNotes(details) {
  const rows = details.filter(d => (d.notes || []).length);
  if (!rows.length) return [];
  return [h('h3', { text: t('ui.heading.import_notes') }), h('table', null,
    h('thead', null, h('tr', null, [t('ui.column.row'), t('ui.column.key'), t('ui.column.import_note')].map(x => h('th', { text: x })))),
    h('tbody', null, rows.map(d => h('tr', null, h('td', { text: String(d.row) }), h('td', { text: d.key }), h('td', { text: d.notes.join('; ') })))))];
}

function statBox(n, label, bad) {
  return h('div', { class: 'stat' + (bad && n ? ' bad' : '') }, h('b', { text: String(n) }), h('span', { text: label }));
}

function renderResult(res, committed) {
  const out = [importWarnBox(committed ? [] : (res.warnings || [])), h('div', { class: 'stats' },
    statBox(res.new, t('ui.column.new')), statBox(res.changed, t('ui.column.changed')), statBox(res.unchanged, t('ui.column.unchanged')),
    statBox(res.errors, t('ui.column.errors'), true), statBox(res.conflicts.length, t('ui.column.conflicts')))];

  if (res.conflicts.length) {
    out.push(h('h3', { text: t('ui.heading.conflicts') }), h('table', null,
      h('thead', null, h('tr', null, [t('ui.column.element'), t('ui.column.attribute'), t('ui.column.wins'), t('ui.column.differs')].map(x => h('th', { text: x })))),
      h('tbody', null, res.conflicts.map(c => h('tr', null,
        h('td', { text: t('ui.text.name_paren', { name: c.name, extra: c.key }) }), h('td', { text: c.attrLabel }),
        h('td', { text: c.winnerText }), h('td', { text: c.othersText.join('; ') }))))));
  }
  const errs = res.details.filter(d => d.status === K.write.error);
  if (errs.length) {
    out.push(h('h3', { text: t('ui.heading.errors') }), h('table', null,
      h('thead', null, h('tr', null, [t('ui.column.row'), t('ui.column.key'), t('ui.column.problem')].map(x => h('th', { text: x })))),
      h('tbody', null, errs.map(d => h('tr', null, h('td', { text: String(d.row) }), h('td', { text: d.key }), h('td', { text: d.message }))))));
  }
  out.push(...importNotes(res.details));
  out.push(h('h3', { text: t('ui.heading.all_rows') }), h('div', { class: 'table-wrap' }, h('table', null,
    h('thead', null, h('tr', null, [t('ui.column.row'), t('ui.column.key'), t('ui.column.status'), t('ui.column.changes')].map(x => h('th', { text: x })))),
    h('tbody', null, res.details.filter(d => d.status !== K.write.error).map(d => h('tr', null,
      h('td', { text: String(d.row) }), h('td', { text: d.key }),
      h('td', { class: 'st-' + d.status, text: t('write.' + d.status) }), h('td', { text: (d.changesText || []).join('; ') })))))));
  if (res.truncated) out.push(h('p', { class: 'muted', text: t('ui.text.truncated') }));
  $('#im-result').replaceChildren(...out.filter(Boolean));
}

async function onPreview() {
  setMsg('#im-msg', '');
  try {
    const res = await postJSON('/api/import/preview', importBody());
    IM.preview = res;
    renderResult(res);
    $('#im-step3').hidden = false;
    commitState();
    $('#im-step3').scrollIntoView({ behavior: 'smooth', block: 'start' });
  } catch (err) {
    setMsg('#im-msg', err.message, 'err');
  }
}

async function onCommit() {
  $('#im-commit').disabled = true;
  try {
    const res = await postJSON('/api/import/commit', importBody());
    IM.preview = null;
    doneLabel('#im-commit', true);
    renderResult(res, true);
    setMsg('#im-msg2', t('ui.text.committed', { new: res.new, changed: res.changed }), 'ok');
    await load();
  } catch (err) {
    setMsg('#im-msg2', err.message, 'err');
    $('#im-commit').disabled = false;
  }
}

// Sources with priority; only "manual" can be set here
function renderSources() {
  const rows = Object.entries(S.sources).sort((a, b) => b[1] - a[1] || cmp(a[0], b[0]));
  $('#src-table').replaceChildren(rows.length
    ? h('table', null,
      h('thead', null, h('tr', null, h('th', { text: t('ui.column.source') }), h('th', { text: t('ui.column.kind') }), h('th', { class: 'num', text: t('ui.column.priority') }))),
      h('tbody', null, rows.map(([n, p]) => h('tr', null,
        h('td', { text: n === MANUAL ? t('source.manual') : n }), h('td', { text: n === MANUAL ? t('ui.text.source_manual_kind') : t('ui.text.source_import_kind') }), h('td', { class: 'num', text: String(p) })))))
    : h('p', { class: 'muted', text: t('ui.text.no_sources') }));
  if (document.activeElement !== $('#src-manual')) $('#src-manual').value = S.sources[MANUAL] != null ? S.sources[MANUAL] : 90;
}

async function onManualPriority() {
  const v = parseInt($('#src-manual').value, 10);
  try {
    await postJSON('/api/manual/priority', { priority: v });
  } catch (err) {
    setMsg('#src-msg', err.message, 'err');
    return;
  }
  await load();
  setMsg('#src-msg', t('ui.text.manual_priority_saved', { manual: t('source.manual'), priority: v }), 'ok');
}

function renderLog() {
  renderSources();
  const log = S.imports.slice().reverse();
  const label = id => (S.targets.find(el => el.id === id) || { label: id }).label;
  const tbl = log.length
    ? h('table', null,
      h('thead', null, h('tr', null, [tShort('ui.column.time'), t('ui.column.kind'), t('ui.column.by'), t('ui.column.file'), t('ui.column.sheet'), t('ui.column.source_priority'), t('ui.column.content'), t('ui.column.new'), tShort('ui.column.changed'), tShort('ui.column.unchanged'), t('ui.column.errors'), tShort('ui.column.conflicts')].map((x, i) => h('th', { class: i > 6 ? 'num' : '', text: x })))),
      h('tbody', null, log.map(l => h('tr', null,
        h('td', { text: new Date(l.time).toLocaleString(LOCALE) }),
        h('td', { text: l.kind === 'delivery' ? t('ui.text.kind_delivery') : t('ui.text.kind_import') }),
        l.userName ? h('td', { text: l.userName }) : h('td', { class: 'muted', text: t('ui.text.before_login') }),
        h('td', { text: l.file }), h('td', { text: l.sheet }),
        h('td', { text: t('ui.text.name_paren', { name: l.source, extra: S.sources[l.source] || '' }) }), h('td', { text: l.kind === 'delivery' ? t('ui.text.batch_delivery') : label(l.target) }),
        ...[l.new, l.changed, l.unchanged, l.errors, l.conflicts].map(n => h('td', { class: 'num', text: String(n) }))))))
    : h('p', { class: 'muted', text: t('ui.text.no_imports') });
  $('#im-log').replaceChildren(tbl); // wide table: short forms with hyphenation points
  $('#im-datafile').textContent = S.dataFile || t('ui.text.in_memory');
  updatePrioLocks();
}

// Backup: copy of the database in the folder "backups" next to it (or the old "sicherungen")
async function onBackup() {
  const msg = $('#im-backup-msg');
  msg.className = 'msg'; msg.textContent = t('ui.text.backup_running');
  try {
    const r = await postJSON('/api/backup', {});
    const kb = Math.max(1, Math.round(r.size / 1024));
    msg.className = 'msg ok';
    // in multi-tenant mode the answer names no path: the backup lies in the folder of the tenant
    msg.textContent = r.path ? t('ui.text.backup_done', { path: r.path, kb }) : t('ui.text.backup_done_tenant', { kb: fmtNum(kb), tab: t('ui.tab.tenants') });
  } catch (err) {
    msg.className = 'msg err';
    msg.textContent = err.message;
  }
}

// Download of a file through api(), with the check value of the tenant: a
// tab that shows another tenant than the session gets 409, never the file.
async function apiDownload(path) {
  const r = await api(path, { raw: true }); // check value, stale tab and errors as everywhere
  const blob = await r.blob();
  const m = /filename="([^"]+)"/.exec(r.headers.get('Content-Disposition') || '');
  const a = h('a', { href: URL.createObjectURL(blob), download: m ? m[1] : '' });
  document.body.append(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(a.href), 60000);
  return m ? m[1] : '';
}

// Excel export of the landscape (of the active tenant): every role
async function onExport() {
  const btn = $('#im-export-btn');
  btn.disabled = true;
  setMsg('#im-export-msg', t('ui.text.export_running'));
  try {
    const file = await apiDownload('/api/export');
    setMsg('#im-export-msg', t('ui.text.export_done', { file }), 'ok');
  } catch (err) {
    setMsg('#im-export-msg', err.message, 'err');
  } finally {
    btn.disabled = false;
  }
}

async function onReset() {
  if (!confirm(t('ui.text.confirm_reset', { users: t('ui.tab.users'), tokens: t('ui.heading.tokens'), backup: t('ui.button.backup'), maintainers: t('ui.label.maintainers') }))) return;
  await postJSON('/api/reset', {});
  closePanel();
  await load();
}

// ---------------------------------------------------------------------------
// Login: setup of the first administrator and login page.
// Only the server decides whether something is allowed.
// ---------------------------------------------------------------------------
let ME = null; // { user, rights } after login

// Rights as the server names them in /api/auth/status (auth.go, Action)
const R = {
  edit: 'element_edit', create: 'element_create', del: 'element_delete', imp: 'import',
  prio: 'priority_change', backup: 'backup', reset: 'reset_all', serverInfo: 'data_file_view',
  users: 'accounts_manage', audit: 'audit_view', maint: 'maintainers_change', plan: 'plan_edit', exp: 'export', decide: 'portfolio_decide',
};
const can = right => !!(ME && ME.rights.includes(right));

// Maintainers (maintainers.go): change only their own elements. Which ones these are
// is computed by the server (/api/state 'mine', with inheritance); only looked up here.
const isMaint = () => !!(ME && ME.user.role === 'maintainer');
const mineOf = k => !!(S && S.mine && Object.prototype.hasOwnProperty.call(S.mine, k));
const canEdit = k => can(R.edit) || (isMaint() && mineOf(k));
// The portfolio decision needs a right of its own (accounts.FieldRight).
const canField = (k, attr) => canEdit(k) && (attr !== K.attr.portfolio_decision || can(R.decide));
const canRel = r => can(R.edit) || (isMaint() && mineOf(r.from) && !MAINT_NEVER.includes(r.type));
const maintainersOf = k => (S && S.maintainers && S.maintainers[k]) || [];

// Show buttons and areas by role; the server still checks every request.
function applyRights() {
  const u = ME.user;
  // Dialogs that ask for the own password carry the own name in a hidden
  // field (autocomplete=username): the password manager of the browser then
  // takes it as the account, never a name typed into the dialog (found in a
  // hand test: Firefox offered to save the tenant name with the password).
  for (const el of document.querySelectorAll('input.own-user')) el.value = u.username;
  $('#me').hidden = false;
  $('#me-name').textContent = t('ui.text.name_paren', { name: u.displayName || u.username, extra: u.roleLabel });
  $('#me-name').title = t('ui.hint.logged_in_as', { user: u.username });
  $('#me-version').textContent = ME.version ? t('ui.text.version', { version: ME.version }) : '';
  $('#me-tenant').hidden = !ME.tenant;
  $('#me-tenant').textContent = ME.tenant ? t('ui.text.tenant_active', { name: ME.tenant.name }) : '';
  $('#me-switch').hidden = !ME.multiTenant;
  $('#f-new').hidden = !can(R.create);
  $('#r-new').hidden = !can(R.create);
  $('#im-step1').hidden = !can(R.imp);
  $('#im-templates').hidden = !can(R.imp);
  $('#im-export').hidden = !can(R.exp);
  $('#src-actions').hidden = !can(R.prio);
  $('#src-prio-text').textContent = can(R.prio) ? t('ui.text.sources_manual_editable') : t('ui.text.sources_admin_only');
  $('#im-datafile-p').hidden = !can(R.serverInfo);
  $('#im-backup').hidden = !can(R.backup);
  $('#im-reset').hidden = !can(R.reset);
  $('#im-admin-actions').hidden = !can(R.backup) && !can(R.reset);
  $('.top nav [data-view="import"]').textContent = can(R.imp) ? t('ui.tab.import') : t('ui.tab.sources');
  $('.top nav [data-view="users"]').hidden = !can(R.users);
  $('.top nav [data-view="tenants"]').hidden = !isSystemAdmin();
  $('.top nav [data-view="sysaudit"]').hidden = !isSystemAdmin();
  $('.top nav [data-view="audit"]').hidden = !can(R.audit);
  $('#f-mine-wrap').hidden = !isMaint();
  $('#g-mine-wrap').hidden = !isMaint();
  $('#pm-mine-wrap').hidden = !isMaint();
  if (!isMaint()) F.mine = false;
  syncTopHeight();
}

// Height of the header bar for the side panel (it wraps in a narrow window)
function syncTopHeight() {
  document.documentElement.style.setProperty('--top-h', $('header.top').offsetHeight + 'px');
}

// Priority on import: without the right to change priorities, an existing
// source keeps its priority; the input applies only to new sources.
function updatePrioLock(srcSel, prioSel, hintSel) {
  const src = $(srcSel).value.trim(), prio = $(prioSel), hint = $(hintSel);
  const fixed = !can(R.prio) && S && S.sources[src] != null;
  if (fixed) prio.value = S.sources[src];
  prio.disabled = fixed;
  hint.hidden = !fixed;
  hint.textContent = fixed ? t('ui.text.priority_locked', { source: src, priority: S.sources[src] }) : '';
}
function updatePrioLocks() {
  updatePrioLock('#im-source', '#im-prio', '#im-prio-hint');
  updatePrioLock('#im-bsource', '#im-bprio', '#im-bprio-hint');
}

// ---------------------------------------------------------------------------
// Account management (administrators only)
// ---------------------------------------------------------------------------
const ROLES = ['reader', 'maintainer', 'architect', 'admin'];
const SYSTEM_ROLES = ['none', 'admin']; // multi-tenant mode: roles on the account (accounts.SystemRoleNone)

// Roles on an account: in multi-tenant mode only 'no system right' and
// 'system administrator' (the role in a tenant is the membership); the
// server refuses every other role there.
function accountRoles() { return ME && ME.multiTenant ? SYSTEM_ROLES : ROLES; }
function accountRoleLabel(id) { return t((ME && ME.multiTenant ? 'role.system.' : 'role.label.') + id); }
function fillRoleChoice() {
  const box = $('#us-role'), cur = box.value;
  const roles = accountRoles();
  box.replaceChildren(...roles.map(id => h('option', { value: id, text: accountRoleLabel(id) })));
  box.value = roles.includes(cur) ? cur : roles[0];
}

async function loadUsers() {
  fillRoleChoice();
  $('#us-intro').textContent = t(ME && ME.multiTenant ? 'ui.text.accounts_intro_multi' : 'ui.text.accounts_intro');
  try {
    renderUsers(await api('/api/users'));
  } catch (err) {
    setMsg('#us-msg', err.message, 'err');
  }
  await loadTokens();
}


// Show the initial password once (after creating or resetting)
function showOncePassword(name, pw) {
  const box = $('#us-pw');
  const copy = h('button', { type: 'button', class: 'ghost', text: t('ui.button.copy'), onclick: async () => {
    try { await navigator.clipboard.writeText(pw); copy.textContent = t('ui.button.copied'); } catch (_) { copy.textContent = t('ui.button.copy_by_hand'); }
  } });
  box.replaceChildren(h('strong', { text: t('ui.text.start_password', { user: name }) + ' ' }), h('code', { text: pw }), ' ', copy,
    h('span', { class: 'muted', text: ' ' + t('ui.text.start_password_note') }),
    ' ', h('button', { type: 'button', class: 'ghost', text: t('ui.button.hide'), onclick: () => { box.hidden = true; box.replaceChildren(); } }));
  box.hidden = false;
}

async function changeUser(u, change, done) {
  setMsg('#us-msg', '');
  try {
    const r = await postJSON('/api/users/update', { id: u.id, ...change });
    if (r.password) showOncePassword(u.username, r.password);
    setMsg('#us-msg', done, 'ok');
    // Role, lockout and name affect 'Maintaining accounts' (/api/state):
    // reload the state so that map and side panel are correct
    await reloadPanel(sel);
  } catch (err) {
    setMsg('#us-msg', err.message, 'err');
  }
  await loadUsers();
}

function renderUsers(list) {
  const rows = list.map(u => {
    const role = h('select', { 'aria-label': t('ui.label.role_of', { user: u.username }), disabled: u.self,
      title: u.self ? t('ui.hint.own_role') : null,
      onchange: ev => changeUser(u, { role: ev.target.value }, t('ui.text.role_changed', { user: u.username })) },
    accountRoles().map(id => h('option', { value: id, selected: id === u.role, text: accountRoleLabel(id) })));
    const display = h('input', { type: 'text', value: u.displayName, 'aria-label': t('ui.label.display_name_of', { user: u.username }),
      onchange: ev => changeUser(u, { displayName: ev.target.value }, t('ui.text.display_name_saved', { user: u.username })) });
    const lock = h('button', { type: 'button', class: 'ghost', disabled: u.self,
      title: u.self ? t('ui.hint.own_lock') : null,
      text: u.active ? t('ui.button.lock') : t('ui.button.unlock'),
      onclick: () => {
        if (u.active && !confirm(t('ui.text.confirm_lock_user', { user: u.username }))) return;
        changeUser(u, { active: !u.active }, t(u.active ? 'ui.text.user_locked' : 'ui.text.user_unlocked', { user: u.username }));
      } });
    const reset = h('button', { type: 'button', class: 'ghost', text: t('ui.button.new_start_password'),
      onclick: () => {
        if (ME && ME.multiTenant) { openResetDialog(u); return; }
        if (!confirm(t('ui.text.confirm_new_password', { user: u.username }))) return;
        changeUser(u, { resetPassword: true }, t('ui.text.new_password_done', { user: u.username }));
      } });
    return h('tr', { class: u.active ? '' : 'inactive' },
      h('td', null, u.username, u.self ? h('span', { class: 'muted', text: ' ' + t('ui.text.self') }) : null),
      h('td', null, display), h('td', null, role),
      h('td', { text: u.active ? t('ui.text.active') : t('ui.text.locked') }),
      h('td', { text: fmtDateTime(u.lastLoginAt) }),
      h('td', { class: 'row-actions' }, lock, reset));
  });
  $('#us-table').replaceChildren(h('table', { class: 'users' },
    h('thead', null, h('tr', null, [t('ui.label.username'), t('ui.label.display_name'), t('ui.label.role'), t('ui.column.status'), t('ui.column.last_login'), ''].map(x => h('th', { text: x })))),
    h('tbody', null, rows)));
}

// ---------------------------------------------------------------------------
// Tenants (multi-tenant mode, administrator of the program): list, create,
// rename, members, accounts from a file. The server checks every step and
// computes the plan of a bulk creation; the page only shows it.
// ---------------------------------------------------------------------------
const TN = { page: null, open: 0, backups: 0, bulk: null, plan: null, sub: storedTenantSub(), reset: null, step: null, templates: [] };
const TENANT_SUBS = ['list', 'bulk', 'templates', 'export'];
const TENANT_ROLES = ['reader', 'maintainer', 'architect', 'admin'];

// Administrator of the whole program in multi-tenant mode: the right to
// manage accounts there comes only from the role on the account.
function isSystemAdmin() { return !!(ME && ME.multiTenant && can(R.users)); }

function storedTenantSub() {
  try { return localStorage.getItem('ea.tenants.sub') || 'list'; } catch (_) { return 'list'; }
}

// File name of a template without its ending, for display only; requests
// carry the full name.
const templateLabel = file => String(file).replace(/\.db$/, '');

// Messages of the tab tenants: every action and every change of the page
// clears all of them first, so that no message of an earlier action stays.
// The start passwords (#bk-result) are no message; they are shown only once.
const TENANT_MSGS = ['#tn-msg', '#tn-create-msg', '#tm-msg', '#tb-msg', '#tp-msg', '#tp-make-msg', '#bk-msg', '#ex-all-note'];
function clearTenantMsgs() {
  for (const id of TENANT_MSGS) setMsg(id, '');
  $('#ex-all-result').replaceChildren();
}

// Pages of the tab tenants: list with members and backups, accounts
// from a file, templates, bulk export; one at a time, kept per browser.
function showTenantSub(sub) {
  TN.sub = TENANT_SUBS.includes(sub) ? sub : 'list';
  try { localStorage.setItem('ea.tenants.sub', TN.sub); } catch (_) { /* private mode */ }
  $('#view-tenants').dataset.sub = TN.sub;
  for (const b of document.querySelectorAll('#view-tenants .subtabs button')) {
    const on = b.dataset.sub === TN.sub;
    b.classList.toggle('active', on);
    b.setAttribute('aria-selected', on ? 'true' : 'false');
  }
  clearTenantMsgs();
  if (TN.sub === 'templates') loadTemplates();
}

async function loadTenants() {
  try {
    TN.page = await api('/api/tenants');
    renderTenants(TN.page);
    if (TN.open && TN.page.tenants.some(x => x.id === TN.open)) await loadMembers(TN.open);
    else closeMembers();
    if (TN.backups && TN.page.tenants.some(x => x.id === TN.backups)) await loadBackups(TN.backups);
    else closeBackups();
  } catch (err) {
    setMsg('#tn-msg', err.message, 'err');
  }
}

function renderTenants(p) {
  const tpl = $('#tn-template'), cur = tpl.value;
  tpl.replaceChildren(h('option', { value: '', text: t('ui.option.tenant_empty') }),
    ...p.templates.map(n => h('option', { value: n, text: templateLabel(n) })));
  tpl.value = p.templates.includes(cur) ? cur : '';
  $('#tn-template-wrap').hidden = !p.templates.length;
  const button = (key, label, x, onclick, cls) => h('button', { type: 'button', class: cls || 'ghost', text: t(key),
    'aria-label': t(label, { name: x.name }), onclick });
  // archived tenants after the active ones, set off
  const list = [...p.tenants].sort((a, b) => (a.status === 'archived') - (b.status === 'archived') || a.id - b.id);
  const rows = list.map(x => {
    const archived = x.status === 'archived';
    const name = h('input', { type: 'text', value: x.name, maxlength: 80, 'aria-label': t('ui.label.tenant_name_of', { number: x.id }),
      readonly: archived, onchange: ev => renameTenant(x, ev.target.value) });
    const status = archived ? t('ui.text.tenant_archived_since', { date: fmtDate(x.archivedAt) }) : x.locked ? t('ui.text.tenant_locked') : t('ui.text.tenant_ok');
    const actions = [button('ui.button.members', 'ui.label.members_of', x, () => { clearTenantMsgs(); loadMembers(x.id); }),
      h('button', { type: 'button', class: 'ghost', text: t('ui.button.tenant_backup'),
        'aria-label': t('ui.label.tenant_backup_of', { name: x.name }), onclick: ev => backupTenant(x, ev.target) })];
    if (archived) {
      actions.push(button('ui.button.tenant_backups', 'ui.label.tenant_backups_of', x, () => { clearTenantMsgs(); loadBackups(x.id); }),
        button('ui.button.tenant_reactivate', 'ui.label.tenant_reactivate_of', x, () => openTenantStep('reactivate', x)),
        button('ui.button.tenant_delete', 'ui.label.tenant_delete_of', x, () => openTenantStep('delete', x), 'ghost danger'));
    } else {
      actions.push(button('ui.button.tenant_restore', 'ui.label.tenant_restore_of', x, () => { clearTenantMsgs(); loadBackups(x.id); }),
        button('ui.button.tenant_reset', 'ui.label.tenant_reset_of', x, () => openTenantReset(x), 'ghost danger'),
        button('ui.button.tenant_archive', 'ui.label.tenant_archive_of', x, () => openTenantStep('archive', x), 'ghost danger'));
    }
    return h('tr', { class: archived ? 'archived' : (x.locked ? 'inactive' : '') },
      h('td', { text: String(x.id) }),
      h('td', null, name),
      h('td', { text: fmtNum(x.members) }),
      h('td', { text: fmtDate(x.createdAt) }),
      h('td', { text: status, title: !archived && x.locked ? t('ui.hint.tenant_locked') : null }),
      h('td', { class: 'row-actions' }, actions));
  });
  $('#tn-table').replaceChildren(p.tenants.length ? stacked(h('table', { class: 'users stack' },
    h('thead', null, h('tr', null, [t('ui.column.number'), t('ui.column.name'), t('ui.column.members'), t('ui.column.created'), t('ui.column.status'), '']
      .map(x => h('th', { text: x })))),
    h('tbody', null, rows))) : h('p', { class: 'muted', text: t('ui.text.no_tenants') }));
}

// Archive, reactivate and delete a tenant: one dialog with the
// explanation of the step, the name typed in for deleting, the own
// password. The server checks everything again.
const TENANT_STEPS = {
  archive: { title: 'ui.heading.tenant_archive_of', intro: 'ui.text.tenant_archive_intro', button: 'ui.button.tenant_archive_run', run: 'ui.text.tenant_archive_running',
    points: ['ui.text.tenant_archive_backup', 'ui.text.tenant_archive_file', 'ui.text.tenant_archive_members', 'ui.text.tenant_archive_windows', 'ui.text.tenant_archive_back'] },
  reactivate: { title: 'ui.heading.tenant_reactivate_of', intro: 'ui.text.tenant_reactivate_intro', button: 'ui.button.tenant_reactivate_run', run: 'ui.text.tenant_reactivate_running',
    points: ['ui.text.tenant_reactivate_members', 'ui.text.tenant_reactivate_windows'] },
  delete: { title: 'ui.heading.tenant_delete_of', intro: 'ui.text.tenant_delete_intro', button: 'ui.button.tenant_delete_run', run: 'ui.text.tenant_delete_running',
    points: ['ui.text.tenant_delete_backup', 'ui.text.tenant_delete_keys', 'ui.text.tenant_delete_left', 'ui.text.tenant_delete_number'] },
};

function openTenantStep(step, x) {
  clearTenantMsgs();
  TN.step = { step, x };
  const s = TENANT_STEPS[step];
  $('#ta-title').textContent = t(s.title, { name: x.name });
  $('#ta-intro').textContent = t(s.intro);
  $('#ta-points').replaceChildren(...s.points.map(k => h('li', { text: t(k) })));
  $('#ta-name-wrap').hidden = step !== 'delete';
  $('#ta-name-label').textContent = t('ui.label.tenant_delete_name', { name: x.name });
  $('#ta-name').value = '';
  $('#ta-pw').value = '';
  const run = $('#ta-form button[type=submit]');
  run.textContent = t(s.button);
  run.classList.toggle('danger', step !== 'reactivate');
  setMsg('#ta-msg', '');
  $('#ta-check').hidden = true;
  $('#ta-check').textContent = '';
  $('#ta-dialog').showModal();
  (step === 'delete' ? $('#ta-name') : $('#ta-pw')).focus();
  if (step === 'archive') showArchiveCheck(x);
}

// The check before archiving: does the newest bulk export hold the
// current state of the tenant? Only a hint, archiving stays possible. The
// server answers archived and deleted tenants with their state too.
const ARCHIVE_CHECK = {
  no_export: 'ui.text.archive_check_none', not_in_export: 'ui.text.archive_check_missing',
  changed_since: 'ui.text.archive_check_stale', current: 'ui.text.archive_check_current',
  archived: 'ui.text.archive_check_archived', deleted: 'ui.text.archive_check_deleted',
};

async function showArchiveCheck(x) {
  let text, ok = false;
  try {
    const c = await api('/api/tenants/archive-check?tenant=' + x.id);
    const key = ARCHIVE_CHECK[c.state];
    const when = (v, f) => (v ? f(v) : '');
    text = key ? t(key, { file: c.export || '', time: when(c.exportAt, fmtDateTime), changed: when(c.lastChange, fmtDateTime),
      date: when(c.archivedAt || c.deletedAt, fmtDate) }) : t('ui.text.archive_check_failed', { error: c.state });
    ok = c.state === 'current';
  } catch (err) {
    text = t('ui.text.archive_check_failed', { error: err.message });
  }
  if (!TN.step || TN.step.step !== 'archive' || TN.step.x.id !== x.id) return; // closed or another tenant meanwhile
  const box = $('#ta-check');
  box.textContent = text;
  box.className = ok ? 'notice-ok' : 'notice-warn';
  box.hidden = false;
}

function closeTenantStep() {
  $('#ta-pw').value = '';
  $('#ta-name').value = '';
  $('#ta-dialog').close();
}

async function onTenantStep(ev) {
  ev.preventDefault();
  if (!TN.step) return;
  const { step, x } = TN.step;
  const btn = $('#ta-form button[type=submit]');
  btn.disabled = true;
  setMsg('#ta-msg', t(TENANT_STEPS[step].run));
  const body = { tenant: x.id, adminPassword: $('#ta-pw').value };
  if (step === 'delete') body.name = $('#ta-name').value;
  try {
    const r = await postJSON('/api/tenants/' + step, body);
    closeTenantStep();
    const done = {
      archive: () => t('ui.text.tenant_archived_done', { name: x.name, file: r.backup.name }),
      reactivate: () => t(r.locked ? 'ui.text.tenant_reactivated_locked' : 'ui.text.tenant_reactivated_done', { name: x.name }),
      delete: () => t('ui.text.tenant_deleted_done', { name: x.name, file: r.backup }),
    }[step]();
    if (TN.open === x.id) closeMembers();
    if (TN.backups === x.id) closeBackups();
    await loadTenants();
    setMsg('#tn-msg', done, r.locked ? 'err' : 'ok');
  } catch (err) {
    setMsg('#ta-msg', err.message, 'err');
    if (err.field === 'adminPassword') $('#ta-pw').focus();
    else if (err.field === 'name') $('#ta-name').select();
  } finally {
    btn.disabled = false;
  }
}

// stacked gives each cell the name of its column (data-label); on narrow
// screens a table with class stack shows one block per row with these
// names instead of columns (style.css).
function stacked(table) {
  const heads = [...table.querySelectorAll('thead th')].map(th => th.textContent);
  for (const tr of table.querySelectorAll('tbody tr')) {
    [...tr.children].forEach((td, i) => { if (heads[i]) td.dataset.label = heads[i]; });
  }
  return table;
}

async function renameTenant(x, name) {
  clearTenantMsgs();
  try {
    const r = await postJSON('/api/tenants/rename', { id: x.id, name });
    setMsg('#tn-msg', t('ui.text.tenant_renamed', { number: r.id, name: r.name }), 'ok');
  } catch (err) {
    setMsg('#tn-msg', err.message, 'err');
  }
  await loadTenants();
}

async function createTenant() {
  clearTenantMsgs();
  try {
    const r = await postJSON('/api/tenants', { name: $('#tn-name').value, template: $('#tn-template').value });
    $('#tn-name').value = '';
    setMsg('#tn-create-msg', t('ui.text.tenant_created', { number: r.id, name: r.name }), 'ok');
  } catch (err) {
    setMsg('#tn-create-msg', err.message, 'err');
    if (err.field === 'name') $('#tn-name').focus();
    return;
  }
  await loadTenants();
}

// Backup and restore per tenant: the server writes into the folder of
// the tenant and names no paths; the list shows the backups of one tenant.
async function backupTenant(x, btn) {
  clearTenantMsgs();
  setMsg('#tn-msg', t('ui.text.backup_running'));
  btn.disabled = true;
  try {
    const b = await postJSON('/api/tenants/backup', { tenant: x.id });
    setMsg('#tn-msg', t('ui.text.tenant_backup_done', { name: x.name, kb: fmtNum(Math.max(1, Math.round(b.size / 1024))) }), 'ok');
    if (TN.backups === x.id) await loadBackups(x.id);
  } catch (err) {
    setMsg('#tn-msg', err.message, 'err');
  } finally {
    btn.disabled = false;
  }
}

const BACKUP_KINDS = ['manual', 'auto', 'before_migration', 'replaced', 'before_reset', 'before_archive'];

async function loadBackups(id) {
  const first = TN.backups !== id;
  TN.backups = id;
  const x = TN.page && TN.page.tenants.find(y => y.id === id);
  $('#tb-card').hidden = false;
  $('#tb-title').textContent = t('ui.heading.backups_of', { name: x ? x.name : String(id) });
  try {
    renderBackups(x, (await api('/api/tenants/backups?tenant=' + id)).backups || []);
  } catch (err) {
    setMsg('#tb-msg', err.message, 'err');
  }
  if (first) $('#tb-card').scrollIntoView({ block: 'nearest' });
}

function closeBackups() {
  TN.backups = 0;
  $('#tb-card').hidden = true;
}

function renderBackups(x, list) {
  const archived = !!x && x.status === 'archived'; // look only: restoring waits for the reactivation
  $('#tb-archived').hidden = !archived;
  const rows = list.map(b => h('tr', null,
    h('td', null, h('div', { text: t('ui.text.name_paren', { name: fmtDateTime(b.at),
      extra: BACKUP_KINDS.includes(b.kind) ? t('ui.text.backup_kind.' + b.kind) : b.kind }) }),
    h('div', { class: 'muted tb-file', text: b.name })),
    h('td', { class: 'num', text: fmtNum(Math.max(1, Math.round(b.size / 1024))) }),
    h('td', { class: 'row-actions' }, archived ? null : h('button', { type: 'button', class: 'ghost', text: t('ui.button.restore'),
      'aria-label': t('ui.label.restore_backup', { name: b.name }), onclick: () => restoreTenant(x, b) }))));
  $('#tb-table').replaceChildren(list.length ? stacked(h('table', { class: 'users stack' },
    h('thead', null, h('tr', null, [t('ui.column.backup'), t('ui.column.size_kb'), '']
      .map(c => h('th', { text: c })))),
    h('tbody', null, rows))) : h('p', { class: 'muted', text: t('ui.text.no_backups') }));
}

// Restoring replaces the content like a reset: a dialog with the
// explanation and the own password (found in a hand test); a wrong one restores
// nothing and the message stays in the dialog.
function restoreTenant(x, b) {
  clearTenantMsgs();
  TN.restore = { x, b };
  $('#rb-title').textContent = t('ui.heading.restore_of', { name: x.name });
  $('#rb-intro').textContent = t('ui.text.confirm_restore', { name: x.name, time: fmtDateTime(b.at), file: b.name });
  $('#rb-pw').value = '';
  setMsg('#rb-msg', '');
  $('#rb-dialog').showModal();
  $('#rb-pw').focus();
}

function closeRestore() {
  $('#rb-pw').value = '';
  $('#rb-dialog').close();
}

async function onRestore(ev) {
  ev.preventDefault();
  if (!TN.restore) return;
  const { x, b } = TN.restore;
  const btn = $('#rb-form button[type=submit]');
  btn.disabled = true;
  setMsg('#rb-msg', t('ui.text.restore_running'));
  try {
    const r = await postJSON('/api/tenants/restore', { tenant: x.id, name: b.name, adminPassword: $('#rb-pw').value });
    closeRestore();
    setMsg('#tb-msg', t('ui.text.restore_done', { name: x.name, file: r.restored, replaced: r.replaced }), 'ok');
  } catch (err) {
    setMsg('#rb-msg', err.message, 'err');
    if (err.field === 'adminPassword') $('#rb-pw').select();
    return;
  } finally {
    btn.disabled = false;
  }
  try {
    renderBackups(x, (await api('/api/tenants/backups?tenant=' + x.id)).backups || []);
  } catch (_) { /* the message stays */ }
}

// Reset of a tenant: empty or to a template, with the own password;
// the server first saves a backup in the folder of the tenant, members and
// keys stay, open windows of the tenant get the notice to reload.
function openTenantReset(x) {
  clearTenantMsgs();
  TN.reset = x;
  $('#tr-title').textContent = t('ui.heading.tenant_reset_of', { name: x.name });
  const sel = $('#tr-template');
  sel.replaceChildren(h('option', { value: '', text: t('ui.option.tenant_empty') }),
    ...((TN.page && TN.page.templates) || []).map(n => h('option', { value: n, text: templateLabel(n) })));
  $('#tr-pw').value = '';
  setMsg('#tr-msg', '');
  $('#tr-dialog').showModal();
  $('#tr-pw').focus();
}

async function onTenantReset(ev) {
  ev.preventDefault();
  const x = TN.reset;
  if (!x) return;
  const btn = $('#tr-form button[type=submit]');
  btn.disabled = true;
  setMsg('#tr-msg', t('ui.text.tenant_reset_running'));
  try {
    const r = await postJSON('/api/tenants/reset', { tenant: x.id, template: $('#tr-template').value, adminPassword: $('#tr-pw').value });
    $('#tr-pw').value = '';
    $('#tr-dialog').close();
    const done = t(r.template ? 'ui.text.tenant_reset_done_template' : 'ui.text.tenant_reset_done', { name: x.name, template: templateLabel(r.template), file: r.backup.name });
    setMsg('#tn-msg', r.deliveryKeys ? done + ' ' + t('ui.text.tenant_reset_keys_left', { n: r.deliveryKeys }) : done, 'ok');
    if (TN.backups === x.id) await loadBackups(x.id);
  } catch (err) {
    setMsg('#tr-msg', err.message, 'err');
    if (err.field === 'adminPassword') $('#tr-pw').focus();
  } finally {
    btn.disabled = false;
  }
}

// Templates: the list in the folder templates, a new one from a
// tenant the system administrator is administrator of (the server checks
// it and strips accounts and log), delete with a question.
async function loadTemplates() {
  try {
    TN.templates = (await api('/api/tenants/templates')).templates || [];
  } catch (err) {
    setMsg('#tp-msg', err.message, 'err');
    TN.templates = [];
  }
  renderTemplates();
}

function renderTemplates() {
  const list = TN.templates;
  $('#tp-table').replaceChildren(list.length ? stacked(h('table', { class: 'users stack' },
    h('thead', null, h('tr', null, [t('ui.column.name'), t('ui.column.size_kb'), t('ui.column.created'), '']
      .map(c => h('th', { text: c })))),
    h('tbody', null, list.map(x => h('tr', null,
      h('td', { text: templateLabel(x.name) }),
      h('td', { class: 'num', text: fmtNum(Math.max(1, Math.round(x.size / 1024))) }),
      h('td', { text: fmtDateTime(x.at) }),
      h('td', { class: 'row-actions' }, h('button', { type: 'button', class: 'ghost danger', text: t('ui.button.template_delete'),
        'aria-label': t('ui.label.template_delete_of', { name: templateLabel(x.name) }), onclick: () => deleteTemplate(x) }))))))) :
    h('p', { class: 'muted', text: t('ui.text.no_templates') }));
  const own = ((ME && ME.tenants) || []).filter(c => c.role === 'admin');
  const sel = $('#tp-tenant'), cur = sel.value;
  sel.replaceChildren(...own.map(c => h('option', { value: String(c.id), text: c.name })));
  if (own.some(c => String(c.id) === cur)) sel.value = cur;
  $('#tp-none').hidden = own.length > 0;
  $('#tp-form').hidden = $('#tp-actions').hidden = !own.length;
}

async function makeTemplate() {
  clearTenantMsgs();
  setMsg('#tp-make-msg', t('ui.text.make_template_running'));
  const btn = $('#tp-make');
  btn.disabled = true;
  try {
    const r = await postJSON('/api/tenants/templates', { tenant: Number($('#tp-tenant').value) || 0, name: $('#tp-name').value });
    $('#tp-name').value = '';
    setMsg('#tp-make-msg', t('ui.text.template_made', { name: templateLabel(r.name) }), 'ok');
  } catch (err) {
    setMsg('#tp-make-msg', err.message, 'err');
    if (err.field === 'name') $('#tp-name').focus();
  } finally {
    btn.disabled = false;
  }
  await loadTemplates();
  await loadTenants(); // the choice of templates when creating a tenant
}

async function deleteTemplate(x) {
  if (!confirm(t('ui.text.confirm_template_delete', { name: templateLabel(x.name) }))) return;
  clearTenantMsgs();
  try {
    await postJSON('/api/tenants/templates/delete', { name: x.name });
    setMsg('#tp-msg', t('ui.text.template_deleted', { name: templateLabel(x.name) }), 'ok');
  } catch (err) {
    setMsg('#tp-msg', err.message, 'err');
  }
  await loadTemplates();
  await loadTenants();
}

// Bulk export of all tenants: a ZIP file in the folder exports on the
// server, never a download in the browser.
async function exportAll() {
  const btn = $('#ex-all');
  btn.disabled = true;
  clearTenantMsgs();
  setMsg('#ex-all-note', t('ui.text.export_all_running'));
  try {
    const r = await postJSON('/api/tenants/export-all', {});
    setMsg('#ex-all-note', '');
    const done = h('p', { class: 'msg ok', text: t('ui.text.export_all_done', { file: r.file, folder: r.folder, n: r.tenants,
      kb: fmtNum(Math.max(1, Math.round(r.size / 1024))) }) });
    $('#ex-all-result').replaceChildren(done, ...(r.skipped.length ? [ // replaceChildren would write null as text
      h('p', { text: t('ui.text.export_all_skipped', { n: r.skipped.length }) }),
      h('ul', null, r.skipped.map(x => h('li', { text: t('ui.text.export_all_skipped_item', { name: x.name, reason: x.reason }) })))] : []),
    ...((r.removed || []).length ? [h('p', { class: 'muted', text: t('ui.text.export_all_removed', { n: r.removed.length, keep: 5 }) })] : []));
  } catch (err) {
    setMsg('#ex-all-note', err.message, 'err');
  } finally {
    btn.disabled = false;
  }
}

function fillTenantRoles(box, cur) {
  box.replaceChildren(...TENANT_ROLES.map(id => h('option', { value: id, text: t('role.label.' + id) })));
  box.value = cur;
}

async function loadMembers(id) {
  const first = TN.open !== id;
  TN.open = id;
  const x = TN.page && TN.page.tenants.find(y => y.id === id);
  $('#tm-card').hidden = false;
  $('#tm-title').textContent = t('ui.heading.members_of', { name: x ? x.name : String(id) });
  const archived = !!x && x.status === 'archived'; // memberships rest: shown, not changed
  $('#tm-add-area').hidden = archived;
  $('#tm-add').hidden = archived;
  $('#tm-archived').hidden = !archived;
  TN.membersReadOnly = archived;
  if (first) fillTenantRoles($('#tm-role'), 'architect');
  try {
    renderMembers((await api('/api/tenants/members?tenant=' + id)).members);
  } catch (err) {
    setMsg('#tm-msg', err.message, 'err');
  }
  if (first) $('#tm-card').scrollIntoView({ block: 'nearest' });
}

function closeMembers() {
  TN.open = 0;
  $('#tm-card').hidden = true;
}

function renderMembers(list) {
  const ro = !!TN.membersReadOnly;
  const rows = list.map(m => {
    const role = h('select', { 'aria-label': t('ui.label.role_of', { user: m.username }),
      onchange: ev => setMember(m.username, ev.target.value, t('ui.text.member_role_changed', { user: m.username })) },
    TENANT_ROLES.map(id => h('option', { value: id, selected: id === m.role, text: t('role.label.' + id) })));
    role.disabled = ro;
    const end = h('button', { type: 'button', class: 'ghost', text: t('ui.button.end_membership'), onclick: () => {
      if (!confirm(t('ui.text.confirm_end_membership', { user: m.username }))) return;
      setMember(m.username, 'none', t('ui.text.membership_ended', { user: m.username }));
    } });
    return h('tr', { class: m.active ? '' : 'inactive' },
      h('td', { text: m.username }), h('td', { text: m.displayName }), h('td', null, role),
      // in an archived tenant the membership rests (a locked account stays "locked")
      h('td', { text: !m.active ? t('ui.text.locked') : ro ? t('ui.text.membership_resting') : t('ui.text.active') }),
      h('td', { class: 'row-actions' }, ro ? null : end));
  });
  $('#tm-table').replaceChildren(list.length ? h('table', { class: 'users' },
    h('thead', null, h('tr', null, [t('ui.label.username'), t('ui.label.display_name'), t('ui.label.role_in_tenant'), t('ui.column.status'), '']
      .map(x => h('th', { text: x })))),
    h('tbody', null, rows)) : h('p', { class: 'muted', text: t('ui.text.no_members') }));
}

// Change of a membership; true if the server took it.
async function setMember(username, role, done) {
  clearTenantMsgs();
  let ok = false;
  try {
    await postJSON('/api/tenants/members', { tenant: TN.open, username, role });
    setMsg('#tm-msg', done, 'ok');
    ok = true;
  } catch (err) {
    setMsg('#tm-msg', err.message, 'err');
  }
  await loadTenants(); // member counts and the list of members
  return ok;
}

async function addMember() {
  const user = $('#tm-user').value.trim();
  if (await setMember(user, $('#tm-role').value, t('ui.text.member_added', { user }))) $('#tm-user').value = '';
  else $('#tm-user').focus();
}

// A CSV file as text: UTF-8, otherwise Windows-1252 (older Excel exports).
async function fileText(f) {
  const buf = await f.arrayBuffer();
  try {
    return new TextDecoder('utf-8', { fatal: true }).decode(buf);
  } catch (_) {
    return new TextDecoder('windows-1252').decode(buf);
  }
}

function clearBulkPlan() {
  TN.bulk = null;
  TN.plan = null;
  $('#bk-plan').hidden = true;
  $('#bk-table').replaceChildren();
}

async function bulkPreview() {
  clearTenantMsgs();
  clearBulkPlan();
  const f = $('#bk-file').files[0];
  if (!f) {
    setMsg('#bk-msg', t('ui.text.bulk_choose_file'), 'err');
    $('#bk-file').focus();
    return;
  }
  try {
    const csv = await fileText(f);
    const plan = await postJSON('/api/tenants/bulk/preview', { csv });
    TN.bulk = { csv, check: plan.check };
    TN.plan = plan;
    renderBulkPlan(plan);
  } catch (err) {
    setMsg('#bk-msg', err.message, 'err');
  }
}

function renderBulkPlan(p) {
  const c = p.counts;
  $('#bk-summary').textContent = [t('ui.text.bulk_count.accounts', { n: c.accounts }), t('ui.text.bulk_count.members', { n: c.members }),
    t('ui.text.bulk_count.unchanged', { n: c.unchanged }), t('ui.text.bulk_count.errors', { n: c.errors })].join(t('ui.text.list_sep'));
  const rows = p.rows.map(r => h('tr', { class: r.action === 'error' ? 'bk-error' : (r.action === 'unchanged' ? 'bk-same' : '') },
    h('td', { text: String(r.line) }), h('td', { text: r.username }), h('td', { text: r.displayName }),
    h('td', { text: r.tenantName }), h('td', { text: r.roleLabel }),
    h('td', { text: [t('ui.text.bulk_action.' + r.action), r.error, r.hint].filter(Boolean).join(' ') })));
  $('#bk-table').replaceChildren(h('table', { class: 'users' },
    h('thead', null, h('tr', null, [t('ui.column.line'), t('ui.label.username'), t('ui.label.display_name'), t('ui.label.tenant'),
      t('ui.label.role_in_tenant'), t('ui.column.result')].map(x => h('th', { text: x })))),
    h('tbody', null, rows)));
  $('#bk-plan').hidden = false;
  updateBulkRun();
}

// The run is possible only with something to do and, with 'all or
// nothing', without errors (the server checks it again).
function updateBulkRun() {
  const p = TN.plan;
  if (!p) return;
  let note = '';
  if (!p.counts.members) note = t('ui.text.bulk_nothing');
  else if (p.counts.errors && $('#bk-all').checked) note = t('ui.text.bulk_fix_errors');
  $('#bk-run').disabled = !!note;
  setMsg('#bk-run-note', note, note ? 'err' : '');
}

async function bulkRun() {
  if (!TN.bulk) return;
  const btn = $('#bk-run');
  btn.disabled = true;
  clearTenantMsgs();
  setMsg('#bk-msg', t('ui.text.bulk_running'));
  try {
    const r = await postJSON('/api/tenants/bulk', { csv: TN.bulk.csv, check: TN.bulk.check,
      allOrNothing: $('#bk-all').checked, adminPassword: $('#bk-pw').value });
    $('#bk-pw').value = '';
    $('#bk-file').value = '';
    clearBulkPlan();
    showBulkPasswords(r.passwords);
    setMsg('#bk-msg', t('ui.text.bulk_done', { accounts: t('ui.text.bulk_count.accounts', { n: r.counts.accounts }),
      members: t('ui.text.bulk_count.members', { n: r.counts.members }) }), 'ok');
  } catch (err) {
    setMsg('#bk-msg', err.message, 'err');
    if (err.status === 409) clearBulkPlan();
    else if (err.field === 'adminPassword') $('#bk-pw').select();
  } finally {
    updateBulkRun();
    if (!TN.plan) btn.disabled = false;
  }
  await loadTenants();
}

// Start passwords of a bulk creation: shown once, as a file only built in
// the browser; neither page nor server keeps them.
function showBulkPasswords(list) {
  const box = $('#bk-result');
  if (!list.length) { box.hidden = true; box.replaceChildren(); return; }
  const rows = list.map(p => h('tr', null, h('td', { text: p.username }), h('td', { text: p.displayName }), h('td', null, h('code', { text: p.password }))));
  box.replaceChildren(
    h('strong', { text: t('ui.text.bulk_passwords', { n: list.length }) }), ' ',
    h('span', { class: 'muted', text: t('ui.text.bulk_passwords_note') }),
    h('div', { class: 'table-wrap' }, h('table', { class: 'users' },
      h('thead', null, h('tr', null, [t('ui.label.username'), t('ui.label.display_name'), t('ui.label.start_password')].map(x => h('th', { text: x })))),
      h('tbody', null, rows))),
    h('div', { class: 'actions' },
      h('button', { type: 'button', class: 'primary', text: t('ui.button.save_password_file'), onclick: () => savePasswordFile(list) }),
      h('button', { type: 'button', class: 'ghost', text: t('ui.button.hide'), onclick: () => { box.hidden = true; box.replaceChildren(); } })));
  box.hidden = false;
  box.scrollIntoView({ block: 'nearest' });
}

function savePasswordFile(list) {
  // a leading = + - @ would make a formula in a spreadsheet
  const cell = s => { s = String(s); if (/^[=+\-@\t\r]/.test(s)) s = "'" + s; return '"' + s.replaceAll('"', '""') + '"'; };
  const lines = [[t('ui.label.username'), t('ui.label.display_name'), t('ui.label.start_password')],
    ...list.map(p => [p.username, p.displayName, p.password])].map(r => r.map(cell).join(';'));
  const url = URL.createObjectURL(new Blob(['﻿' + lines.join('\r\n') + '\r\n'], { type: 'text/csv;charset=utf-8' }));
  const a = h('a', { href: url, download: t('ui.text.password_file_name') });
  document.body.append(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10000);
}

// ---------------------------------------------------------------------------
// Service accounts and access keys (administrators only). The server
// provides state and date limits; the page computes nothing itself.
// ---------------------------------------------------------------------------
const SK = { page: null };

async function loadTokens() {
  try {
    SK.page = await api('/api/service-accounts');
    renderTokens(SK.page);
  } catch (err) {
    setMsg('#sk-msg', err.message, 'err');
  }
}

// Service account named the same in choice and list: 'monitoring (Monitoring at night)'.
function accountLabel(username, displayName) {
  return displayName && displayName !== username ? t('ui.text.name_paren', { name: username, extra: displayName }) : username;
}

function renderTokens(p) {
  // Choice for creating
  const owner = $('#sk-owner'), cur = owner.value;
  const active = p.accounts.filter(a => a.active);
  owner.replaceChildren(...(active.length
    ? active.map(a => h('option', { value: a.id, text: accountLabel(a.username, a.displayName) }))
    : [h('option', { value: '', text: t('ui.option.create_account_first') })]));
  if (active.some(a => a.id === cur)) owner.value = cur;
  const ten = $('#sk-tenant'), curTenant = ten.value;
  $('#sk-tenant-wrap').hidden = !p.tenants;
  // never preselected: the tenant of a key is chosen on purpose; only
  // tenants where the account is administrator (the server checks again)
  const keyTenants = (p.tenants || []).filter(x => x.keys);
  ten.replaceChildren(h('option', { value: '', text: t('ui.option.choose_tenant') }),
    ...keyTenants.map(x => h('option', { value: String(x.id), text: x.name })));
  ten.value = keyTenants.some(x => String(x.id) === curTenant) ? curTenant : '';
  renderSourceList();
  const exp = $('#sk-expires');
  exp.min = p.minExpires; exp.max = p.maxExpires;
  if (!exp.value || exp.value < p.minExpires || exp.value > p.maxExpires) exp.value = p.defaultExpires;
  if (!$('#sk-types').children.length) {
    $('#sk-types').replaceChildren(...p.types.map(el =>
      h('label', null, h('input', { type: 'checkbox', value: el.id }), el.label)));
  }
  updateDeliverFields();

  // Note: keys that expire soon
  const soon = p.tokens.filter(k => k.state === 'expiring');
  const box = $('#sk-expiring');
  box.hidden = !soon.length;
  box.replaceChildren(...(soon.length ? [
    h('strong', { text: t('ui.text.tokens_expiring', { n: soon.length }) }),
    h('ul', null, soon.map(k => h('li', { text: t('ui.text.token_expiring_item', { label: k.label, account: k.ownerName, date: fmtDate(k.expires) }) }))),
    h('span', { text: t('ui.text.tokens_expiring_hint') })] : []));

  // Delivery keys whose source has no priority (for example after 'Delete all data')
  // grouped by tenant and source (multi-tenant mode: the same source may exist in several tenants)
  const open = p.tokens.filter(k => k.noPriority && k.state !== 'revoked');
  const noPrio = [...new Map(open.map(k => [(k.tenant || 0) + '|' + k.source, { tenant: k.tenant || 0, source: k.source }])).values()]
    .sort((a, b) => a.tenant - b.tenant || cmp(a.source, b.source));
  const np = $('#sk-noprio');
  np.hidden = !noPrio.length;
  np.replaceChildren(...(noPrio.length ? [
    h('strong', { text: t('ui.text.no_priority_head', { n: noPrio.length }) }),
    h('ul', null, noPrio.map(({ tenant, source: src }) => {
      const keys = open.filter(k => k.source === src && (k.tenant || 0) === tenant).map(k => t('ui.text.quoted', { text: k.label })).join(t('ui.text.list_sep'));
      const inp = h('input', { type: 'number', min: 1, max: 100, value: 80, 'aria-label': t('ui.label.priority_for', { source: src }) });
      const item = t('ui.text.no_priority_item', { source: src, tokens: keys });
      return h('li', null, (tenant ? t('ui.text.scope_in_tenant', { tenant: tenantName(tenant), scope: item }) : item) + ' ', inp, ' ',
        h('button', { type: 'button', class: 'primary', text: t('ui.button.set_priority'), onclick: () => setSourcePriority(src, inp.value, tenant) }));
    })),
    h('span', { text: t('ui.text.no_priority_hint') })] : []));

  // Service accounts
  $('#sk-accounts').replaceChildren(p.accounts.length ? h('table', { class: 'users' },
    h('thead', null, h('tr', null, [t('ui.column.name'), t('ui.label.display_name'), t('ui.column.status'), t('ui.column.valid_tokens'), ''].map(x => h('th', { text: x })))),
    h('tbody', null, p.accounts.map(a => h('tr', { class: a.active ? '' : 'inactive' },
      h('td', { text: a.username }),
      h('td', null, h('input', { type: 'text', value: a.displayName, 'aria-label': t('ui.label.display_name_of', { user: a.username }),
        onchange: ev => changeAccount(a, { displayName: ev.target.value }, t('ui.text.display_name_saved', { user: a.username })) })),
      h('td', { text: a.active ? t('ui.text.active') : t('ui.text.locked') }),
      h('td', { text: a.active ? String(a.tokens) : t('ui.text.tokens_resting', { n: a.tokens }) }),
      h('td', { class: 'row-actions' }, h('button', { type: 'button', class: 'ghost', text: a.active ? t('ui.button.lock') : t('ui.button.unlock'),
        onclick: () => {
          if (a.active && !confirm(t('ui.text.confirm_lock_account', { user: a.username }))) return;
          changeAccount(a, { active: !a.active }, t(a.active ? 'ui.text.account_locked' : 'ui.text.user_unlocked', { user: a.username }));
        } }))))))
    : h('p', { class: 'muted', text: t('ui.text.no_service_accounts') }));

  // Keys
  $('#sk-tokens').replaceChildren(p.tokens.length ? h('table', { class: 'users' },
    h('thead', null, h('tr', null, [t('ui.label.token_label'), t('ui.column.prefix'), t('ui.label.service_account'), t('ui.column.scope'), t('ui.column.valid_until'), t('ui.column.state'), t('ui.column.last_used'), ''].map(x => h('th', { text: x })))),
    h('tbody', null, p.tokens.map(k => {
      const done = k.state === 'revoked';
      const stateText = t('token.state.' + k.state);
      const plain = k.role === 'deliver'
        ? t(k.typeLabels ? 'ui.text.scope_deliver_types' : 'ui.text.scope_deliver', { source: k.source, types: k.typeLabels })
        : t('ui.option.token_read');
      const scope = k.tenant ? t('ui.text.scope_in_tenant', { tenant: tenantName(k.tenant), scope: plain }) : plain;
      const until = done ? h('span', { text: fmtDate(k.expires) }) : h('input', { type: 'date', value: k.expires,
        min: p.minExpires, max: p.maxExpires, 'aria-label': t('ui.label.expires_for', { label: k.label }),
        onchange: ev => changeToken(k, { expires: ev.target.value }, t('ui.text.token_extended', { label: k.label, date: fmtDate(ev.target.value) })) });
      const state = k.noPriority && !done ? h('span', null, stateText, ' ', h('span', { class: 'badge warn', text: t('ui.text.source_without_priority') }))
        : k.state === 'expiring' ? h('span', { class: 'badge warn', text: stateText }) : stateText;
      const used = k.lastUsedAt ? t('ui.text.used_at_from', { time: fmtDateTime(k.lastUsedAt), from: k.lastUsedFrom }) : t('ui.text.never');
      const revoke = done ? null : h('button', { type: 'button', class: 'ghost', text: t('ui.button.lock'),
        onclick: () => {
          if (!confirm(t('ui.text.confirm_revoke', { label: k.label, prefix: k.prefix }))) return;
          changeToken(k, { revoke: true }, t('ui.text.token_revoked', { label: k.label }));
        } });
      return h('tr', { class: k.state === 'valid' || k.state === 'expiring' ? '' : 'inactive' },
        h('td', { text: k.label }), h('td', null, h('code', { text: k.prefix })),
        h('td', { text: accountLabel(k.ownerUsername, k.ownerName) }), h('td', { class: 'sub', text: scope }),
        h('td', null, until), h('td', null, state),
        h('td', { class: 'sub', text: used }), h('td', { class: 'row-actions' }, revoke));
    }))) : h('p', { class: 'muted', text: t('ui.text.no_tokens') }));
}

// Name of a tenant in the overview of the keys (multi-tenant mode).
function tenantName(id) {
  const x = SK.page && (SK.page.tenants || []).find(y => y.id === id);
  return x ? x.name : String(id);
}

// Sources to choose from: of the one file, or of the tenant chosen for the
// new key (multi-tenant mode).
function sourcesForKey() {
  if (!SK.page) return {};
  if (!SK.page.tenants) return SK.page.sources;
  const x = SK.page.tenants.find(y => String(y.id) === $('#sk-tenant').value);
  return (x && x.sources) || {};
}
function renderSourceList() {
  $('#sk-sources').replaceChildren(...Object.keys(sourcesForKey()).sort().map(s => h('option', { value: s })));
}

async function setSourcePriority(source, value, tenant) {
  setMsg('#sk-msg', '');
  try {
    await postJSON('/api/tokens/source-priority', { source, priority: parseInt(value, 10), tenant: tenant || 0 });
    await loadTokens();
    setMsg('#sk-msg', t('ui.text.source_priority_set', { source, priority: value }), 'ok');
  } catch (err) {
    setMsg('#sk-msg', err.message, 'err');
  }
}

// Source, priority and element types only for 'read and deliver'; the
// priority only for a source that does not exist yet.
function updateDeliverFields() {
  const deliver = $('#sk-role').value === 'deliver';
  document.querySelectorAll('.sk-deliver').forEach(el => { el.hidden = !deliver; });
  const src = $('#sk-source').value.trim();
  const known = Object.prototype.hasOwnProperty.call(sourcesForKey(), src);
  $('#sk-prio-wrap').hidden = !deliver || !src || known;
}

function showOnceKey(label, key) {
  const box = $('#sk-key');
  const copy = h('button', { type: 'button', class: 'ghost', text: t('ui.button.copy'), onclick: async () => {
    try { await navigator.clipboard.writeText(key); copy.textContent = t('ui.button.copied'); } catch (_) { copy.textContent = t('ui.button.copy_by_hand'); }
  } });
  box.replaceChildren(h('strong', { text: t('ui.text.token_once', { label }) + ' ' }), h('code', { text: key }), ' ', copy,
    h('span', { class: 'muted', text: ' ' + t('ui.text.token_once_note') }),
    ' ', h('button', { type: 'button', class: 'ghost', text: t('ui.button.hide'), onclick: () => { box.hidden = true; box.replaceChildren(); } }));
  box.hidden = false;
}

async function onCreateAccount() {
  setMsg('#sk-acc-msg', '');
  try {
    const r = await postJSON('/api/service-accounts', { username: $('#sk-acc-name').value, displayName: $('#sk-acc-display').value });
    setMsg('#sk-acc-msg', t('ui.text.account_created', { user: r.username }), 'ok');
    $('#sk-acc-name').value = ''; $('#sk-acc-display').value = '';
    await loadTokens();
    $('#sk-owner').value = r.id;
  } catch (err) {
    setMsg('#sk-acc-msg', err.message, 'err');
    if (err.field === 'username') $('#sk-acc-name').focus();
  }
}

async function onCreateToken() {
  setMsg('#sk-create-msg', '');
  const deliver = $('#sk-role').value === 'deliver';
  const body = {
    userId: $('#sk-owner').value, label: $('#sk-label').value, role: $('#sk-role').value, expires: $('#sk-expires').value,
    source: deliver ? $('#sk-source').value : '', priority: deliver ? Number($('#sk-prio').value) : 0,
    types: deliver ? [...document.querySelectorAll('#sk-types input:checked')].map(c => c.value) : [],
    tenant: Number($('#sk-tenant').value) || 0,
  };
  try {
    const r = await postJSON('/api/tokens', body);
    showOnceKey(r.label, r.key);
    // stored, but the priority of its new source not (the server says why)
    if (r.warning) setMsg('#sk-create-msg', r.warning, 'err');
    else setMsg('#sk-create-msg', t('ui.text.token_created', { label: r.label, prefix: r.prefix }), 'ok');
    $('#sk-label').value = '';
    document.querySelectorAll('#sk-types input:checked').forEach(c => { c.checked = false; });
  } catch (err) {
    setMsg('#sk-create-msg', err.message, 'err');
    const focus = { label: '#sk-label', source: '#sk-source', priority: '#sk-prio', expires: '#sk-expires', userId: '#sk-owner', tenant: '#sk-tenant' }[err.field];
    if (focus) $(focus).focus();
  }
  await loadTokens();
}

async function changeAccount(a, change, done) {
  setMsg('#sk-msg', '');
  try {
    await postJSON('/api/service-accounts/update', { id: a.id, ...change });
    setMsg('#sk-msg', done, 'ok');
  } catch (err) {
    setMsg('#sk-msg', err.message, 'err');
  }
  await loadTokens();
}

async function changeToken(k, change, done) {
  setMsg('#sk-msg', '');
  try {
    await postJSON('/api/tokens/update', { id: k.id, ...change });
    setMsg('#sk-msg', done, 'ok');
  } catch (err) {
    setMsg('#sk-msg', err.message, 'err');
  }
  await loadTokens();
}

// ---------------------------------------------------------------------------
// Audit log (administrators only): filter by period, account and kind,
// page by page from the server (GET /api/audit), newest entries first
// ---------------------------------------------------------------------------
// Two pages share the code: the audit log of the landscape (or of the
// chosen tenant, #au-…) and the system log of the multi-tenant mode
// (#sa-…, GET /api/system/audit, only the administrator of the program).
const AU = { page: 1, pre: '#au-', url: '/api/audit' };
const SA = { page: 1, pre: '#sa-', url: '/api/system/audit' };

async function loadAudit(page) { return loadLog(AU, page); }

async function loadLog(L, page) {
  if (page) L.page = page;
  const q = new URLSearchParams({ page: L.page });
  for (const k of ['from', 'to', 'user', 'action']) {
    if ($(L.pre + k).value) q.set(k, $(L.pre + k).value);
  }
  setMsg(L.pre + 'msg', '');
  try {
    renderAuditLog(L, await api(L.url + '?' + q));
  } catch (err) {
    setMsg(L.pre + 'msg', err.message, 'err');
  }
}

// Refill a choice list, keep the selected value
function fillSelect(sel, opts) {
  const el = $(sel), cur = el.value;
  el.replaceChildren(...opts.map(([v, label]) => h('option', { value: v, text: label, selected: v === cur })));
}

function renderAuditLog(L, r) {
  const userOpt = u => {
    const name = u.name !== u.username ? t('ui.text.name_paren', { name: u.name, extra: u.username }) : u.name;
    return u.active ? name : t('ui.option.user_locked', { name });
  };
  fillSelect(L.pre + 'user', [['', t('ui.option.all_accounts')], ['-', t('ui.option.no_account')], ...r.users.map(u => [u.id, userOpt(u)])]);
  fillSelect(L.pre + 'action', [['', t('ui.option.all_actions')], ...r.actions.map(a => [a.id, a.label])]);
  const time = iso => DATETIME_LONG_FMT.format(new Date(iso));
  $(L.pre + 'table').replaceChildren(r.entries.length
    ? stacked(h('table', { class: 'audit stack' },
      h('thead', null, h('tr', null, [t('ui.column.time'), t('ui.label.account'), t('ui.column.kind'), t('ui.column.object'), t('ui.column.detail'), t('ui.column.address')].map(x => h('th', { text: x })))),
      h('tbody', null, r.entries.map(e => h('tr', null,
        h('td', { class: 'nowrap', text: time(e.time) }),
        e.user ? h('td', { text: e.user, title: e.username }) : h('td', { class: 'muted', text: '–' }),
        h('td', { text: e.actionLabel }), h('td', { text: e.object }), h('td', { text: e.detail }),
        h('td', { class: 'muted', text: e.remote }))))))
    : h('p', { class: 'muted', text: t('ui.text.no_entries') }));
  L.page = r.page;
  $(L.pre + 'info').textContent = r.total ? t('ui.text.page_of', { page: r.page, pages: r.pages, total: r.total, n: r.total }) : '';
  $(L.pre + 'prev').disabled = r.page <= 1;
  $(L.pre + 'next').disabled = r.page >= r.pages;
}

async function onCreateUser() {
  setMsg('#us-create-msg', '');
  const body = { username: $('#us-name').value, displayName: $('#us-display').value, role: $('#us-role').value };
  try {
    const r = await postJSON('/api/users', body);
    showOncePassword(r.user.username, r.password);
    setMsg('#us-create-msg', t('ui.text.user_created', { user: r.user.username, role: r.user.roleLabel }), 'ok');
    $('#us-name').value = ''; $('#us-display').value = '';
  } catch (err) {
    setMsg('#us-create-msg', err.message, 'err');
    if (err.field === 'username') $('#us-name').focus();
  }
  await loadUsers();
}

// New start password in multi-tenant mode: the administrator of the
// program sees the tenants of the account and confirms with their own
// password; the server checks it and writes into the audit log of each of
// these tenants.
let RS = null;
function openResetDialog(u) {
  RS = u;
  const list = u.tenants || [];
  $('#rs-intro').textContent = t(list.length ? 'ui.text.reset_intro' : 'ui.text.reset_intro_none', { user: u.username });
  $('#rs-tenants').replaceChildren(...list.map(n => h('li', { text: n })));
  $('#rs-tenants').hidden = !list.length;
  $('#rs-pw').value = '';
  setMsg('#rs-msg', '');
  $('#rs-dialog').showModal();
  $('#rs-pw').focus();
}

async function onResetConfirm(ev) {
  ev.preventDefault();
  const u = RS;
  if (!u) return;
  try {
    const r = await postJSON('/api/users/update', { id: u.id, resetPassword: true, adminPassword: $('#rs-pw').value });
    $('#rs-pw').value = '';
    $('#rs-dialog').close();
    showOncePassword(u.username, r.password);
    setMsg('#us-msg', t('ui.text.new_password_done', { user: u.username }), 'ok');
  } catch (err) {
    setMsg('#rs-msg', err.message, 'err');
    $('#rs-pw').select();
    return;
  }
  await loadUsers();
}

// Note after signing in: the administration of the program set the start
// password; it stays until the person confirms it.
function renderResetNote() {
  const at = ME && ME.user && ME.user.passwordResetAt;
  $('#reset-note').hidden = !at;
  if (at) $('#reset-note-text').textContent = t('ui.text.reset_note', { time: fmtDateTime(at) });
}

async function confirmResetNote() {
  try {
    await postJSON('/api/auth/reset-note', {});
    ME.user.passwordResetAt = '';
    renderResetNote();
  } catch (err) {
    $('#reset-note-text').textContent = err.message;
  }
}

async function onLogout() {
  try { await postJSON('/api/auth/logout', {}); } catch (_) { /* already logged out */ }
  location.reload(); // leave nothing of the session behind in the browser
}

// Change password. forced: after login with an initial password; then
// there is no cancel, only logout, and Esc does not close the dialog.
let pwForced = false;
function openPasswordDialog(forced) {
  pwForced = forced === true;
  for (const id of ['#pw-old', '#pw-new', '#pw-new2']) $(id).value = '';
  $('#pw-msg').textContent = '';
  $('#pw-msg').className = 'msg';
  $('#pw-title').textContent = pwForced ? t('ui.heading.choose_password') : t('ui.heading.change_password');
  $('#pw-forced').hidden = !pwForced;
  $('#pw-old-label').textContent = pwForced ? t('ui.label.start_password') : t('ui.label.password_old');
  $('#pw-cancel').textContent = pwForced ? t('ui.button.logout') : t('ui.button.cancel');
  if (!$('#pw-dialog').open) $('#pw-dialog').showModal();
  $('#pw-old').focus();
}

async function onPasswordChange(ev) {
  ev.preventDefault();
  const msg = $('#pw-msg');
  msg.className = 'msg';
  if ($('#pw-new').value !== $('#pw-new2').value) {
    msg.textContent = t('ui.text.passwords_differ');
    $('#pw-new2').focus();
    return;
  }
  try {
    await postJSON('/api/auth/password', { oldPassword: $('#pw-old').value, newPassword: $('#pw-new').value });
    msg.className = 'msg ok';
    msg.textContent = t('ui.text.password_changed');
    if (pwForced) {
      pwForced = false;
      setTimeout(async () => { $('#pw-dialog').close(); await afterLogin(await api('/api/auth/status')); }, 1000);
    } else {
      setTimeout(() => $('#pw-dialog').close(), 1200);
    }
  } catch (err) {
    msg.textContent = err.message;
    const field = { oldPassword: '#pw-old', password: '#pw-new', newPassword: '#pw-new' }[err.field];
    if (field) $(field).focus();
  }
}

function showAuth(mode) {
  if (ME) browserTexts(); // session expired: login page again in the browser's language
  ME = null;
  $('#me').hidden = true;
  $('#reset-note').hidden = true;
  if ($('#rs-dialog').open) $('#rs-dialog').close();
  if ($('#pw-dialog').open) $('#pw-dialog').close();
  document.body.classList.add('auth-mode');
  $('#auth').hidden = false;
  $('#auth-login').hidden = mode !== 'login';
  $('#auth-setup').hidden = mode !== 'setup';
  $('#auth-tenant').hidden = true;
  TENANT = 0;
  if (!$('#panel').hidden) closePanel();
  const first = mode === 'setup' ? $('#setup-code') : ($('#auth-user').value ? $('#auth-pw') : $('#auth-user'));
  first.focus();
}

// Choice of the tenant (multi-tenant mode): after login without an active
// tenant, after 'Switch tenant' and when the server asks for it. A choice
// reloads the whole page, so that nothing of the previous tenant stays.
function showTenantChoice() {
  if ($('#pw-dialog').open) $('#pw-dialog').close();
  $('#tenant-stale').hidden = true; // the choice reloads the page anyway
  if (!$('#panel').hidden) closePanel();
  document.body.classList.remove('system-mode');
  document.body.classList.add('auth-mode');
  $('#auth').hidden = false;
  $('#auth-login').hidden = true;
  $('#auth-setup').hidden = true;
  $('#auth-tenant').hidden = false;
  $('#auth-tenant-msg').textContent = '';
  const list = ME.tenants || [];
  $('#tenant-intro').textContent = t(list.length ? 'ui.text.choose_tenant_intro' : 'ui.text.no_membership');
  const items = list.map(c => h('button', { type: 'button', class: 'tenant-pick ' + (c.id === (ME.tenant ? ME.tenant.id : ME.lastTenant) ? 'primary' : 'ghost'),
    onclick: () => chooseTenant(c.id) }, h('span', { class: 'tenant-name', text: c.name }), h('span', { class: 'muted', text: c.roleLabel })));
  $('#tenant-list').replaceChildren(...items);
  $('#tenant-accounts').hidden = !can(R.users);
  const first = $('#tenant-list .primary') || $('#tenant-list button') || $('#tenant-logout');
  first.focus();
}
async function refreshTenantChoice() {
  try {
    ME = await api('/api/auth/status');
    TENANT = 0;
    if (ME.user) showTenantChoice();
  } catch (_) { /* login page is shown by api */ }
}
async function chooseTenant(id) {
  $('#auth-tenant-msg').textContent = '';
  try {
    TENANT = 0; // the choice itself carries no check value
    await postJSON('/api/auth/tenant', { tenant: id });
    location.reload();
  } catch (err) {
    $('#auth-tenant-msg').textContent = err.message;
  }
}
// Account management without a tenant (administrator of the whole
// program): only the tab Accounts, no landscape.
function enterSystemMode() {
  document.body.classList.remove('auth-mode');
  document.body.classList.add('system-mode');
  $('#auth').hidden = true;
  applyRights();
  showView('users');
}

// Language switch in the header bar: stored on the account; empty =
// language of the browser. Incomplete languages with a suffix.
function renderLangPick(st) {
  LANGS = st.languages || [];
  const opts = [h('option', { value: '', text: t('ui.option.language_auto') })];
  for (const l of LANGS) {
    opts.push(h('option', { value: l.code, text: l.complete ? l.name : t('ui.option.language_incomplete', { name: l.name }) }));
  }
  $('#me-lang').replaceChildren(...opts);
  $('#me-lang').value = st.accountLanguage || '';
}
async function onLangPick(ev) {
  try {
    await postJSON('/api/auth/language', { language: ev.target.value });
    location.reload(); // all texts and display texts of the server in the new language
  } catch (err) {
    alert(err.message);
  }
}

// Without a session the browser's language applies (status without account).
async function browserTexts() {
  try {
    const st = await api('/api/auth/status');
    if (!st.user && st.language !== LANG) await loadTexts(st.language);
  } catch (_) { /* server not reachable: texts stay */ }
}

// st: response of login, setup or status, with the language of the
// account (authStatusOf); applies at once, without reload.
async function afterLogin(st) {
  ME = st;
  TENANT = st.tenant ? checkValueOf(st.tenant) : 0;
  if (st.language && st.language !== LANG) await loadTexts(st.language); // account with its own language
  renderLangPick(st);
  document.body.classList.remove('auth-mode');
  $('#auth').hidden = true;
  for (const id of ['#auth-pw', '#setup-code', '#setup-pw', '#setup-pw2']) $(id).value = '';
  for (const id of ['#auth-login-msg', '#auth-setup-msg']) $(id).textContent = '';
  applyRights();
  renderResetNote();
  if ((!can(R.users) && !$('#view-users').hidden) || (!can(R.audit) && !$('#view-audit').hidden)) showView('map');
  // Initial password: choose your own first; otherwise the server allows nothing
  if (st.user.mustChangePassword) { openPasswordDialog(true); return; }
  if (st.multiTenant && !st.tenant) { showTenantChoice(); return; }
  try {
    await load();
  } catch (err) {
    // the file of the tenant is locked (503): back to the choice with the
    // general text of the server, the other tenants stay reachable
    if (!(st.multiTenant && err.status === 503)) throw err;
    showTenantChoice();
    $('#auth-tenant-msg').textContent = err.message;
  }
}

async function onLogin(ev) {
  ev.preventDefault();
  const msg = $('#auth-login-msg');
  const btn = ev.submitter || $('#auth-login button');
  msg.textContent = '';
  btn.disabled = true;
  try {
    const st = await postJSON('/api/auth/login', { username: $('#auth-user').value, password: $('#auth-pw').value });
    await afterLogin(st);
  } catch (err) {
    msg.textContent = err.message;
    $('#auth-pw').select();
  } finally {
    btn.disabled = false;
  }
}

async function onSetup(ev) {
  ev.preventDefault();
  const msg = $('#auth-setup-msg');
  msg.textContent = '';
  if ($('#setup-pw').value !== $('#setup-pw2').value) {
    msg.textContent = t('ui.text.setup_passwords_differ');
    $('#setup-pw2').focus();
    return;
  }
  const btn = ev.submitter || $('#auth-setup button');
  btn.disabled = true;
  try {
    const st = await postJSON('/api/auth/setup', {
      code: $('#setup-code').value, username: $('#setup-user').value,
      displayName: $('#setup-name').value, password: $('#setup-pw').value,
    });
    await afterLogin(st);
  } catch (err) {
    msg.textContent = err.message;
    const field = { code: '#setup-code', username: '#setup-user', password: '#setup-pw' }[err.field];
    if (field) $(field).focus();
  } finally {
    btn.disabled = false;
  }
}

// ---------------------------------------------------------------------------
// Start
// ---------------------------------------------------------------------------
document.addEventListener('DOMContentLoaded', async () => {
  window.addEventListener('resize', () => { syncTopHeight(); highlight(hoverKey || sel); });
  for (const b of document.querySelectorAll('.top nav button')) b.addEventListener('click', () => showView(b.dataset.view));
  bindFilters();
  $('#r-resp').addEventListener('change', e => { RM.resp = e.target.value; renderRoadmap(); });
  $('#r-goal').addEventListener('change', e => { RM.goal = e.target.value; renderRoadmap(); });
  $('#r-group').value = RM.group;
  $('#r-group').addEventListener('change', e => setRoadmapGroup(e.target.value));
  $('#r-plans').checked = RM.plans;
  $('#r-plans').addEventListener('change', e => setRoadmapPlans(e.target.checked));
  $('#r-adm').addEventListener('change', e => { RM.adm = e.target.value; renderRoadmap(); });
  $('#r-q').addEventListener('input', e => { RM.q = e.target.value; renderRoadmap(); });
  for (const id of ['#r-from', '#r-to']) for (const ev of ['input', 'change']) $(id).addEventListener(ev, () => {
    // An invalid or half-typed date counts as empty (period 'all')
    if (RM.from === $('#r-from').value && RM.to === $('#r-to').value) return;
    RM.from = $('#r-from').value; RM.to = $('#r-to').value; renderRoadmap();
  });
  $('#g-lead').addEventListener('change', e => {
    F.lead = Math.max(1, Math.min(60, parseInt(e.target.value, 10) || 12));
    e.target.value = F.lead;
    $('#f-lead').value = F.lead;
    reloadPanel(sel); // map and gap analysis with the new lead time from the server
  });
  $('#f-new').addEventListener('click', () => openCreate());
  $('#r-new').addEventListener('click', () => { NEW.type = K.type.initiative; openCreate(); });
  $('#dd-form').addEventListener('submit', saveDates);
  $('#dd-cancel').addEventListener('click', () => { DD = null; $('#dates-dialog').close(); });
  $('#cd-save').addEventListener('click', () => { if (CD && CD.answer) closeCons({ expect: CD.answer.expect }); });
  $('#cd-cancel').addEventListener('click', () => closeCons(null));
  $('#cons-dialog').addEventListener('cancel', ev => { ev.preventDefault(); closeCons(null); }); // Esc
  bindGraph();
  bindPortfolio();
  $('#src-save').addEventListener('click', onManualPriority);
  $('#im-file').addEventListener('change', onFile);
  $('#im-sheet').addEventListener('change', onSheet);
  $('#im-target').addEventListener('change', loadMapping);
  $('#im-key').addEventListener('change', e => { IM.key = e.target.value; delete IM.mapping[IM.key]; renderMapping(); invalidate(); });
  $('#im-source').addEventListener('input', e => { e.target.dataset.auto = '0'; if (IM.preview) invalidate('source'); });
  $('#im-prio').addEventListener('input', () => { if (IM.preview) invalidate('priority'); });
  $('#im-atomic').addEventListener('change', commitState);
  $('#im-batomic').addEventListener('change', batchCommitState);
  $('#im-preview').addEventListener('click', onPreview);
  $('#im-commit').addEventListener('click', onCommit);
  $('#im-reset').addEventListener('click', onReset);
  $('#im-backup').addEventListener('click', onBackup);
  $('#im-export-btn').addEventListener('click', onExport);
  $('#im-bpreview').addEventListener('click', onBatchPreview);
  $('#im-bcommit').addEventListener('click', onBatchCommit);
  $('#im-bsource').addEventListener('input', e => { e.target.dataset.auto = '0'; batchInvalidate(); });
  $('#im-bprio').addEventListener('input', batchInvalidate);
  // expired session: the login page appears, the error needs no further message
  window.addEventListener('unhandledrejection', ev => { if (ev.reason && ev.reason.auth) ev.preventDefault(); });
  $('#auth-login').addEventListener('submit', onLogin);
  $('#auth-setup').addEventListener('submit', onSetup);
  $('#me-logout').addEventListener('click', onLogout);
  $('#me-switch').addEventListener('click', refreshTenantChoice);
  $('#tenant-logout').addEventListener('click', onLogout);
  $('#tenant-accounts').addEventListener('click', enterSystemMode);
  $('#tenant-reload').addEventListener('click', () => location.reload());
  $('#sk-tenant').addEventListener('change', () => { renderSourceList(); updateDeliverFields(); });
  $('#us-create').addEventListener('click', onCreateUser);
  $('#tn-create').addEventListener('click', createTenant);
  $('#tm-add').addEventListener('click', addMember);
  $('#tm-close').addEventListener('click', closeMembers);
  $('#tb-close').addEventListener('click', closeBackups);
  $('#ex-all').addEventListener('click', exportAll);
  $('#bk-preview').addEventListener('click', bulkPreview);
  $('#bk-run').addEventListener('click', bulkRun);
  $('#bk-file').addEventListener('change', () => { clearBulkPlan(); setMsg('#bk-msg', ''); });
  $('#bk-all').addEventListener('change', updateBulkRun);
  $('#sk-acc-create').addEventListener('click', onCreateAccount);
  $('#sk-create').addEventListener('click', onCreateToken);
  $('#sk-role').addEventListener('change', updateDeliverFields);
  $('#sk-source').addEventListener('input', updateDeliverFields);
  for (const L of [AU, SA]) {
    for (const k of ['from', 'to', 'user', 'action']) $(L.pre + k).addEventListener('change', () => loadLog(L, 1));
    $(L.pre + 'prev').addEventListener('click', () => loadLog(L, L.page - 1));
    $(L.pre + 'next').addEventListener('click', () => loadLog(L, L.page + 1));
  }
  $('#sa-reset').addEventListener('click', () => {
    for (const k of ['from', 'to', 'user', 'action']) $('#sa-' + k).value = '';
    loadLog(SA, 1);
  });
  for (const b of document.querySelectorAll('#view-tenants .subtabs button')) b.addEventListener('click', () => showTenantSub(b.dataset.sub));
  $('#tr-form').addEventListener('submit', onTenantReset);
  $('#ta-form').addEventListener('submit', onTenantStep);
  $('#ta-cancel').addEventListener('click', closeTenantStep);
  $('#rb-form').addEventListener('submit', onRestore);
  $('#rb-cancel').addEventListener('click', closeRestore);
  $('#ta-dialog').addEventListener('close', () => { $('#ta-pw').value = ''; $('#ta-name').value = ''; });
  $('#tr-cancel').addEventListener('click', () => { $('#tr-pw').value = ''; $('#tr-dialog').close(); });
  $('#tp-make').addEventListener('click', makeTemplate);
  $('#au-reset').addEventListener('click', () => {
    for (const id of ['#au-from', '#au-to', '#au-user', '#au-action']) $(id).value = '';
    loadAudit(1);
  });

  $('#us-name').addEventListener('keydown', ev => { if (ev.key === 'Enter') onCreateUser(); });
  $('#me-pw').addEventListener('click', openPasswordDialog);
  $('#pw-form').addEventListener('submit', onPasswordChange);
  $('#rs-form').addEventListener('submit', onResetConfirm);
  $('#rs-cancel').addEventListener('click', () => $('#rs-dialog').close());
  $('#reset-note-ok').addEventListener('click', confirmResetNote);
  $('#pw-cancel').addEventListener('click', () => { if (pwForced) onLogout(); else $('#pw-dialog').close(); });
  $('#pw-dialog').addEventListener('cancel', ev => { if (pwForced) ev.preventDefault(); }); // Esc
  $('#im-source').addEventListener('input', () => updatePrioLock('#im-source', '#im-prio', '#im-prio-hint'));
  $('#im-bsource').addEventListener('input', () => updatePrioLock('#im-bsource', '#im-bprio', '#im-bprio-hint'));
  $('#me-lang').addEventListener('change', onLangPick);
  try {
    const st = await api('/api/auth/status');
    await loadTexts(st.language);
    if (st.setup) showAuth('setup');
    else if (!st.user) showAuth('login');
    else await afterLogin(st);
  } catch (err) {
    if (!document.body.classList.contains('auth-mode')) $('#summary').textContent = t('ui.text.server_unreachable', { error: err.message });
  }
  document.addEventListener('keydown', ev => {
    if (ev.key === 'Escape' && !$('#panel').hidden) closePanel();
  });
});


// ---------------------------------------------------------------------------
// Dependency graph: the chain is computed by the server (graph.go),
// here only the display in columns by level.
// ---------------------------------------------------------------------------
const G = { start: '', dir: 'up', depth: 3, res: null, picking: false };
let graphSeq = 0;

// Entry from the side panel and the gap analysis ("Show impact")
function showGraph(k, dir) {
  G.start = k; G.picking = false;
  G.dir = dir || 'up';
  closePanel();
  showView('graph');
}

// Copy the map filters into the graph controls
function syncGraphControls() {
  $('#gr-mode').value = picMode(); // the graph shows the target state in the difference view
  $('#gr-date').value = F.date;
  $('#gr-date-wrap').hidden = picMode() !== K.mode.target;
  renderTimeCtl('gr');
  $('#gr-color').value = F.color;
  $('#gr-resp').value = F.resp;
  $('#gr-depth').value = G.depth;
  for (const r of document.querySelectorAll('input[name="gr-dir"]')) r.checked = r.value === G.dir;
  for (const cb of document.querySelectorAll('#gr-lc input, #f-lc input')) cb.checked = F.lc.has(cb.dataset.lc);
  if (!byKey[G.start]) { G.start = ''; G.picking = false; }
  renderGraphStart();
}

// Start element: the
// element search of the relationship dialog instead of a select with every
// element. Offered are all elements from /api/state, as before; the server
// accepts any of them as start (BuildGraph). With a start element it stands
// as text with 'Other element'; the other ways in stay (showGraph from the
// side panel and the gap analysis, double click on a tile, the start kept
// when changing tabs). Built again only when the start or the data change,
// so that typing is not lost when the graph redraws.
function renderGraphStart() {
  const box = $('#gr-start');
  if (box.dataset.start === G.start && box.dataset.picking === String(G.picking) && G.startData === S) return;
  box.dataset.start = G.start; box.dataset.picking = String(G.picking); G.startData = S;
  const e = byKey[G.start];
  if (e && !G.picking) {
    box.replaceChildren(h('span', { class: 'gr-start-label', text: t('ui.label.start_element') }),
      h('strong', { id: 'gr-start-name', text: t('ui.text.name_paren', { name: val(e, K.attr.name) || e.key, extra: e.key }) }),
      h('button', { type: 'button', id: 'gr-start-change', class: 'ghost small', text: t('ui.button.rel_change_element'),
        onclick: () => { G.picking = true; renderGraphStart(); const q = $('#gr-search-q'); if (q) q.focus(); } }));
    return;
  }
  const back = () => { G.picking = false; renderGraphStart(); const b = $('#gr-start-change'); if (b) b.focus(); };
  box.replaceChildren(h('fieldset', { class: 'gr-start-pick' }, h('legend', { text: t('ui.label.start_element') }),
    elementSearch({ id: 'gr-search', elements: S.elements,
      onPick: x => { G.start = x.key; G.picking = false; renderGraph(); const b = $('#gr-start-change'); if (b) b.focus(); } }),
    e ? h('button', { type: 'button', class: 'ghost small', text: t('ui.button.cancel'), onclick: back }) : null));
}

function graphParams() {
  const p = new URLSearchParams({ key: G.start, dir: G.dir, depth: G.depth, mode: picMode(), date: F.date, today: TODAY });
  if (F.resp) p.set('resp', F.resp);
  if (F.area) p.set('area', F.area);
  if (F.area && !F.areaSub) p.set('areaSub', '0');
  for (const l of F.lc) p.append('lc', l);
  return p;
}

async function renderGraph() {
  if (!S || $('#view-graph').hidden) return;
  const seq = ++graphSeq;
  syncGraphControls();
  renderLegend('#gr-legend');
  const empty = $('#gr-empty');
  const wrap = $('#gr-wrap');
  const summary = $('#gr-summary');
  if (!S.elements.length || !G.start) {
    wrap.hidden = true; summary.replaceChildren();
    empty.hidden = false;
    empty.textContent = S.elements.length ? t('ui.text.graph_pick_start', { button: t('ui.button.show_impact') }) : t('ui.text.empty_data');
    return;
  }
  let res;
  try {
    res = await api('/api/graph?' + graphParams());
  } catch (err) {
    if (seq !== graphSeq) return;
    wrap.hidden = true; empty.hidden = false; empty.textContent = err.message;
    return;
  }
  if (seq !== graphSeq) return;
  G.res = res;
  empty.hidden = true; wrap.hidden = false;

  // Summary and notes
  const name = nameOf(res.start);
  const main = res.summaryText
    ? t(res.dir === 'up' ? 'ui.text.graph_up' : 'ui.text.graph_down', { name, summary: res.summaryText })
    : t(res.dir === 'up' ? 'ui.text.graph_up_none' : 'ui.text.graph_down_none', { name });
  const kids = [h('div', { class: 'gr-main', text: main })];
  if (res.initiatives.length) {
    kids.push(h('div', { class: 'chips' }, h('span', { class: 'muted', text: t('ui.text.graph_initiatives') }),
      res.initiatives.map(p => h('button', { type: 'button', class: 'chip', text: nameOf(p), onclick: () => select(p) }))));
  }
  if (res.beyondDepth) {
    kids.push(h('div', { class: 'gr-hint' },
      t('ui.text.graph_beyond', { n: res.beyondDepth, depth: res.depth }) + ' ',
      res.depth < 10 ? h('button', { type: 'button', class: 'inline', text: t('ui.button.more_depth'), onclick: () => { G.depth = Math.min(10, G.depth + 1); renderGraph(); } }) : null));
  }
  if (res.filtered) {
    kids.push(h('div', { class: 'gr-hint', text: t('ui.text.graph_filtered', { n: res.filtered }) }));
  }
  summary.replaceChildren(...kids);

  // Columns by level, within them by layer
  const maxStage = Math.max(...res.nodes.map(n => n.stage));
  const cols = [];
  for (let st = 0; st <= maxStage; st++) {
    const nodes = res.nodes.filter(n => n.stage === st);
    const col = h('div', { class: 'gr-col', 'data-stage': st },
      h('div', { class: 'gr-head', text: st === 0 ? t('ui.heading.graph_start') : t('ui.heading.graph_stage', { stage: st }) }));
    let lastType = '';
    for (const n of nodes) {
      if (n.type !== lastType && st > 0) { col.append(h('div', { class: 'gr-type', text: tShort('type.' + n.type), title: typeDef[n.type].label })); lastType = n.type; }
      const e = byKey[n.key];
      if (!e) continue;
      const el = tile(e);
      if (n.key === res.start) el.classList.add('start');
      el.addEventListener('dblclick', () => { G.start = n.key; G.picking = false; renderGraph(); });
      el.addEventListener('mouseenter', () => markGraphLinks(n.key));
      el.addEventListener('mouseleave', () => markGraphLinks(null));
      el.addEventListener('focus', () => markGraphLinks(n.key));
      el.addEventListener('blur', () => markGraphLinks(null));
      el.title += '\n' + t('ui.hint.graph_dblclick');
      col.append(el);
    }
    if (nodes.length) cols.push(col);
  }
  $('#graph').replaceChildren(...cols);
  requestAnimationFrame(drawGraphLinks);
}

// Lines with an arrow in the direction of the relationship, line style as on the map
function drawGraphLinks() {
  const g = $('#gr-links-g');
  g.replaceChildren();
  if (!G.res || $('#gr-wrap').hidden) return;
  const graph = $('#graph');
  const svg = $('#gr-links');
  const base = graph.getBoundingClientRect();
  svg.setAttribute('width', graph.scrollWidth);
  svg.setAttribute('height', graph.scrollHeight);
  svg.style.left = graph.offsetLeft + 'px';
  svg.style.top = graph.offsetTop + 'px';
  const box = key => {
    const el = graph.querySelector(`.tile[data-key="${CSS.escape(key)}"]`);
    if (!el || !el.getClientRects().length) return null;
    const r = el.getBoundingClientRect();
    return { l: r.left - base.left, r: r.right - base.left, h: r.height, cy: (r.top + r.bottom) / 2 - base.top, cx: (r.left + r.right) / 2 - base.left };
  };
  const NS = 'http://www.w3.org/2000/svg';
  const lines = [];
  for (const e of G.res.edges) {
    const a = box(e.from), b = box(e.to);
    if (!a || !b) continue;
    // from the side of the tile facing the other one
    const right = a.cx < b.cx;
    lines.push({ e, a, b, right, both: bothWays(relById[e.id]),
      x1: right ? a.r + LINK.gap : a.l - LINK.gap, x2: right ? b.l - LINK.gap : b.r + LINK.gap,
      aEdge: e.from + (right ? '|r' : '|l'), bEdge: e.to + (right ? '|l' : '|r'),
      aLen: a.h, bLen: b.h, aPos: a.cy, bPos: b.cy, aOff: 0, bOff: 0 });
  }
  linkEnds(lines);
  for (const l of lines) {
    const y1 = l.a.cy + l.aOff, y2 = l.b.cy + l.bOff;
    const dir = l.right ? 1 : -1, s = linkStub((l.x2 - l.x1) * dir);
    const xs1 = l.x1 + dir * s, xs2 = l.x2 - dir * s, m = (xs1 + xs2) / 2;
    const d = `M${l.x1},${y1} L${xs1},${y1} C${m},${y1} ${m},${y2} ${xs2},${y2} L${l.x2},${y2}`;
    const { halo, p } = linkPath(NS, d, l.e, linkKind(l.e.type));
    p.dataset.from = l.e.from; p.dataset.to = l.e.to;
    p.setAttribute('marker-end', 'url(#gr-arr)');
    if (l.both) p.setAttribute('marker-start', 'url(#gr-arr)');
    g.append(halo, p);
  }
}

function markGraphLinks(k) {
  $('#gr-links').classList.toggle('dimmed', !!k);
  for (const p of document.querySelectorAll('#gr-links path.ln')) {
    p.classList.toggle('hl', !!k && (p.dataset.from === k || p.dataset.to === k));
  }
}

function bindGraph() {
  for (const r of document.querySelectorAll('input[name="gr-dir"]')) {
    r.addEventListener('change', () => { if (r.checked) { G.dir = r.value; renderGraph(); } });
  }
  $('#gr-depth').addEventListener('change', e => {
    G.depth = Math.max(1, Math.min(10, parseInt(e.target.value, 10) || 3));
    renderGraph();
  });
  // same filters as the map: values in F, redraw both views
  const both = () => { syncMapControls(); renderMap(); renderGraph(); };
  const bothPic = () => { syncMapControls(); pictureChanged(); };
  $('#gr-mode').addEventListener('change', e => { F.mode = e.target.value; bothPic(); });
  $('#gr-date').addEventListener('change', e => { F.date = e.target.value || TODAY; F.pick = ''; bothPic(); });
  $('#gr-color').addEventListener('change', e => setColor(e.target.value));
  $('#gr-resp').addEventListener('change', e => { F.resp = e.target.value; both(); });
  $('#gr-area').addEventListener('change', e => { F.area = e.target.value; refreshAreas(); both(); });
  $('#gr-area-sub').addEventListener('change', e => { F.areaSub = e.target.checked; refreshAreas(); both(); });
  window.addEventListener('resize', () => { if (!$('#view-graph').hidden) drawGraphLinks(); });
}

// ---------------------------------------------------------------------------
// Portfolio: matrix and list of the applications. What belongs in which
// field, the hints and what implements a decision come from the server
// (/api/portfolio, portfolioFields in /api/state); here only filtering,
// sorting and display.
// ---------------------------------------------------------------------------
const PM = { show: '', sort: 'name', down: false };
const PM_MAX = 12; // tiles per step of the matrix, the rest stands in the list
const pfColor = d => (d ? `var(--pf-${d})` : GREY);
const decisionText = d => (d ? tEnum(K.attr.portfolio_decision, d) : '');
const pfAccepted = it => it.deviates && !!(it.note || '').trim();
const pfIsOpen = it => !!it.implementation && it.implementation.open;
const PM_SHOW = {
  '': () => true,
  unrated: it => !it.suggestion,
  undecided: it => !it.decision,
  hints: it => it.hints.length > 0,
  gaps: it => it.gaps.length > 0,
};
// Columns of the list: header, value to sort by ('' or 0 always at the end), cell
const PM_COLS = {
  name: { head: () => tAttr(K.attr.name), by: it => it.name, cell: it => [h('button', { type: 'button', class: 'link', text: it.name, onclick: ev => { ev.stopPropagation(); selectFromPortfolio(it.key); } }), h('span', { class: 'muted', text: ' ' + it.key })] },
  value: { head: () => tAttr(K.attr.business_value), by: it => it.businessValue || 0, cell: it => (it.businessValue ? levelText(K.attr.business_value, String(it.businessValue)) : '–') },
  quality: { head: () => tAttr(K.attr.technical_quality), by: it => it.technicalQuality || 0, cell: it => (it.technicalQuality ? levelText(K.attr.technical_quality, String(it.technicalQuality)) : '–') },
  decision: { head: () => t('ui.column.pf_decision'), by: it => decisionText(it.decision), cell: it => (it.decision ? h('span', { class: 'pm-dec', style: '--stripe:' + pfColor(it.decision), text: decisionText(it.decision) }) : '–') },
  suggestion: { head: () => t('ui.column.pf_suggestion'), by: it => decisionText(it.suggestion), cell: it => decisionText(it.suggestion) || '–' },
  by: { head: () => t('ui.text.pf_implemented_by'), by: it => (it.implementation ? [...it.implementation.initiatives.map(x => x.initiative), ...it.implementation.successors.map(x => x.key)].join(' ') : ''),
    cell: it => { const by = implementedBy(it); return by.length ? by.map(x => h('div', null, x)) : '–'; } },
  hints: { head: () => t('ui.column.pf_hints'), by: it => portfolioNotes(it).reduce((n, x) => n + (x.gap && x.gap.severity === K.severity.medium ? 100 : 2), 0) + (pfIsOpen(it) ? 1 : 0), // by severity, then number
    cell: it => [...portfolioNotes(it).map(x => (x.gap ? h('div', null, sevBadge(x.gap.severity), ' ' + x.text) : h('div', { text: '⚠ ' + x.text }))), pfAccepted(it) ? h('div', { class: 'muted', text: t('ui.text.pf_deviates_noted') }) : null,
      pfIsOpen(it) && !pfOpenGap(it) ? h('div', { text: t('ui.text.pf_no_initiative') }) : null] },
};

function selectFromPortfolio(k) {
  PS.fromPortfolio = true;
  if (PS.key === k && $('#panel').hidden) PS.key = '';
  select(k);
  PS.fromPortfolio = false;
}
function markPortfolioSel() {
  for (const el of document.querySelectorAll('#view-portfolio [data-key]')) el.classList.toggle('sel', el.dataset.key === sel);
}

function syncPortfolioControls() {
  $('#pm-mode').value = picMode(); // the target state in the difference view, like the graph
  $('#pm-date').value = F.date;
  $('#pm-date-wrap').hidden = picMode() !== K.mode.target;
  renderTimeCtl('pm');
  $('#pm-resp').value = F.resp;
  $('#pm-show').value = PM.show;
  $('#pm-lead').value = F.lead;
  $('#pm-mine').checked = F.mine;
}

function renderPortfolio() {
  if (!S || $('#view-portfolio').hidden) return;
  syncPortfolioControls();
  const msg = $('#pm-empty'), parts = ['#pm-legend', '#pm-matrix', '#pm-unrated', '#pm-list'];
  const only = text => { // nothing to show but this sentence
    for (const id of parts) { $(id).replaceChildren(); $(id).hidden = true; }
    $('#pm-count').textContent = ''; msg.textContent = text; msg.hidden = false;
  };
  if (!pfFresh()) { only(t('ui.text.pf_loading')); wantPortfolio(); return; }
  if (PF.err) { only(t('ui.text.pf_failed', { error: PF.err })); return; }
  const all = PF.report.items, inFilter = all.filter(it => byKey[it.key] && shownBy(byKey[it.key]));
  if (!all.length) { only(t(S.elements.length ? 'ui.text.pf_none' : 'ui.text.empty_data')); return; }
  const items = inFilter.filter(PM_SHOW[PM.show]);
  for (const id of parts) $(id).hidden = false;
  msg.hidden = items.length > 0; msg.textContent = t('ui.text.pf_none_filtered');
  $('#pm-count').textContent = t('ui.text.pf_count', { n: all.length, shown: fmtNum(items.length) });
  const unrated = inFilter.filter(PM_SHOW.unrated).length;
  $('#pm-unrated').replaceChildren(t('ui.text.pf_unrated', { n: unrated }) + ' ',
    unrated && PM.show !== 'unrated' ? h('button', { type: 'button', class: 'link', id: 'pm-unrated-show', text: t('ui.button.pf_show'), onclick: () => { PM.show = 'unrated'; renderPortfolio(); $('#pm-show').focus(); } }) : '');
  renderPortfolioLegend();
  renderPortfolioMatrix(items);
  renderPortfolioList(items);
}

function renderPortfolioLegend() {
  $('#pm-legend').replaceChildren(
    ...S.portfolioFields.map(f => h('span', { class: 'item' }, h('span', { class: 'sw', style: 'background:' + pfColor(f.decision) }), decisionText(f.decision))),
    h('span', { class: 'sep' }),
    h('span', { class: 'item' }, h('span', { class: 'pm-sample decided' }), t('ui.legend.pf_decided')),
    h('span', { class: 'item' }, h('span', { class: 'pm-sample' }), t('ui.legend.pf_suggested')),
    h('span', { class: 'item' }, h('span', { class: 'badge warn', text: '⚠' }), t('ui.legend.pf_hint')));
}

function portfolioTile(it) {
  const title = [t('ui.text.name_paren', { name: it.name, extra: it.key }),
    t('ui.text.pf_ratings', { value: it.businessValue, quality: it.technicalQuality }),
    it.decision ? t('ui.text.pf_decision', { decision: decisionText(it.decision) }) : t('ui.text.pf_suggestion', { decision: decisionText(it.suggestion) }),
    ...portfolioNotes(it).map(x => '⚠ ' + x.text), pfAccepted(it) ? t('ui.text.pf_deviates_noted') : '', pfIsOpen(it) && !pfOpenGap(it) ? t('ui.text.pf_open') : ''].filter(Boolean).join('\n');
  return h('button', { type: 'button', class: 'pm-tile' + (it.decision ? ' decided' : '') + (it.key === sel ? ' sel' : ''), 'data-key': it.key, title, 'aria-label': title,
    style: '--stripe:' + pfColor(it.decision || it.suggestion), onclick: () => selectFromPortfolio(it.key) },
  h('span', { class: 'name', text: it.name }),
  it.deviates ? h('span', { class: 'pm-dev', text: decisionText(it.decision) }) : null,
  h('span', { class: 'pm-steps', text: it.businessValue + '/' + it.technicalQuality }),
  portfolioNotes(it).length ? h('span', { class: 'badge warn', text: '⚠' }) : null);
}

// Four fields with two by two steps each; the steps line up across the
// fields (subgrid). On narrow screens only the four fields remain.
function renderPortfolioMatrix(items) {
  const box = $('#pm-matrix');
  box.hidden = PM.show === 'unrated'; // nothing to place
  const cells = {};
  for (const it of items) if (it.suggestion) (cells[it.businessValue + '/' + it.technicalQuality] = cells[it.businessValue + '/' + it.technicalQuality] || []).push(it);
  const steps = (attr, list, cls) => h('div', { class: cls }, list.map(v => h('div', { class: 'pm-step', title: levelText(attr, String(v)) }, h('b', { text: String(v) }), h('span', { text: ' ' + t('level.' + attr + '.' + v) }))));
  const kids = [h('div', { class: 'pm-corner' })];
  let row = null;
  for (const f of S.portfolioFields) {
    if (!row || row.join() !== f.values.join()) { row = f.values; kids.push(steps(K.attr.business_value, f.values, 'pm-values')); }
    const n = f.values.reduce((a, v) => a + f.qualities.reduce((b, q) => b + (cells[v + '/' + q] || []).length, 0), 0);
    kids.push(h('section', { class: 'pm-field', 'aria-label': t('ui.text.pf_field', { n, decision: decisionText(f.decision) }) },
      h('h3', { style: '--stripe:' + pfColor(f.decision) }, decisionText(f.decision) + ' ', h('span', { class: 'muted', text: fmtNum(n) })),
      f.values.flatMap(v => f.qualities.map(q => {
        const list = (cells[v + '/' + q] || []).sort((a, b) => cmp(a.name, b.name));
        return h('div', { class: 'pm-cell', role: 'group', 'aria-label': t('ui.text.pf_ratings', { value: v, quality: q }) }, list.slice(0, PM_MAX).map(portfolioTile),
          list.length > PM_MAX ? h('button', { type: 'button', class: 'link pm-more', text: t('ui.button.pf_more', { count: fmtNum(list.length - PM_MAX) }),
            onclick: () => showInPortfolioList(items, list[PM_MAX].key) }) : null);
      }))));
  }
  const axis = S.portfolioFields.filter(f => f.values.join() === S.portfolioFields[0].values.join()).flatMap(f => f.qualities);
  kids.push(h('div', { class: 'pm-axis-v', text: tAttr(K.attr.business_value) }), steps(K.attr.technical_quality, axis, 'pm-qualities'), h('div', { class: 'pm-axis-q', text: tAttr(K.attr.technical_quality) }));
  box.replaceChildren(...kids);
}

function showInPortfolioList(items, key) {
  PM.sort = 'value'; PM.down = true;
  renderPortfolioList(items);
  const tr = [...document.querySelectorAll('#pm-list tbody tr')].find(x => x.dataset.key === key);
  if (tr) { tr.scrollIntoView({ block: 'center' }); tr.querySelector('button').focus(); }
}

function renderPortfolioList(items) {
  const by = PM_COLS[PM.sort].by, dir = PM.down ? -1 : 1;
  const rows = items.map(it => [by(it), it]).sort(([a, x], [b, y]) => (!a - !b) || dir * (typeof a === 'number' ? a - b : cmp(a, b))
    || (PM.sort === 'value' ? (x.technicalQuality || 9) - (y.technicalQuality || 9) : 0) || cmp(x.name, y.name));
  const heads = Object.entries(PM_COLS).map(([id, c]) => h('th', { 'aria-sort': id === PM.sort ? (PM.down ? 'descending' : 'ascending') : 'none' },
    h('button', { type: 'button', id: 'pm-sort-' + id, title: t('ui.hint.pf_sort'), text: c.head(), onclick: () => {
      PM.down = PM.sort === id ? !PM.down : id === 'hints'; PM.sort = id; // most hints first
      renderPortfolioList(items); $('#pm-sort-' + id).focus();
    } })));
  const box = $('#pm-list');
  box.hidden = !items.length;
  box.replaceChildren(stacked(h('table', { class: 'g-table pm-table stack' }, h('thead', null, h('tr', null, heads)),
    h('tbody', null, rows.map(([, it]) => h('tr', { 'data-key': it.key, class: it.key === sel ? 'sel' : '', onclick: () => selectFromPortfolio(it.key) },
      Object.values(PM_COLS).map(c => h('td', null, c.cell(it)))))))));
}

function bindPortfolio() {
  // same filters as the map and the graph: values in F, redraw both views
  const both = () => { syncMapControls(); renderMap(); renderPortfolio(); };
  const bothPic = () => { syncMapControls(); pictureChanged(); };
  $('#pm-mode').addEventListener('change', e => { F.mode = e.target.value; bothPic(); });
  $('#pm-date').addEventListener('change', e => { F.date = e.target.value || TODAY; F.pick = ''; bothPic(); });
  $('#pm-resp').addEventListener('change', e => { F.resp = e.target.value; both(); });
  $('#pm-area').addEventListener('change', e => { F.area = e.target.value; both(); });
  $('#pm-area-sub').addEventListener('change', e => { F.areaSub = e.target.checked; both(); });
  $('#pm-show').addEventListener('change', e => { PM.show = e.target.value; renderPortfolio(); });
  $('#pm-lead').addEventListener('change', e => {
    F.lead = Math.max(1, Math.min(60, parseInt(e.target.value, 10) || 12));
    reloadPanel(sel);
  });
}

function syncMapControls() {
  $('#f-mode').value = F.mode;
  $('#f-date').value = F.date;
  $('#f-date-wrap').hidden = F.mode === K.mode.current;
  $('#f-only-wrap').hidden = F.mode !== K.mode.compare;
  $('#f-only').checked = F.only;
  renderFromCtl();
  renderTimeCtl('f');
  $('#f-color').value = F.color;
  $('#f-resp').value = F.resp;
  refreshAreas();
}

// ---------------------------------------------------------------------------
// Gap analysis: rules and severities are computed by the server
// (gaps.go), here only the display.
// ---------------------------------------------------------------------------
let gapSeq = 0;

function sevBadge(s) {
  return h('span', { class: 'sev sev-' + s, text: t('severity.' + s) });
}

async function renderGaps() {
  if (!S) return;
  const seq = ++gapSeq;
  $('#g-lead').value = F.lead;
  const empty = S.elements.length === 0;
  $('#g-empty').hidden = !empty;
  $('#g-summary').hidden = empty;
  $('#gaps').hidden = empty;
  if (empty) { $('#g-info').textContent = ''; return; }
  let rep;
  try {
    rep = await api(`/api/gaps?lead=${F.lead}&date=${TODAY}`);
  } catch (err) {
    $('#g-info').textContent = t('ui.text.gaps_failed', { error: err.message });
    return;
  }
  if (seq !== gapSeq) return; // requested again in the meantime
  const bs = rep.bySeverity;
  $('#g-info').textContent = t('ui.text.gaps_info', { date: fmtDate(rep.date), n: rep.total, list: SEVERITIES.map(s => t('ui.text.count_severity', { n: bs[s] || 0, severity: t('severity.' + s) })).join(t('ui.text.list_sep')) });

  // Show kinds (8) and (9) only when there are business units; a ring
  // (for example for capabilities from old data) always stays visible.
  const noAreas = !S.elements.some(e => e.type === K.type.business_unit);
  // Kind (14) only when there are drivers, like (8) and (9)
  const noDrivers = !S.elements.some(e => e.type === K.type.strategy && val(e, K.attr.kind) === K.kind.driver);
  // Kind (15) only once there is a concern: the server marks it
  // inactive, the page does not repeat the rule
  let kinds = rep.kinds.filter(k => !k.inactive && !(noAreas && AREA_GAPS.includes(k.id) && !k.items.length) && !(noDrivers && DRIVER_GAPS.includes(k.id) && !k.items.length));
  // 'My elements only' (maintainer): entries for the server's own elements
  if (F.mine) {
    kinds = kinds.map(k => {
      const items = k.items.filter(g => mineOf(g.key));
      const bySeverity = {};
      for (const g of items) bySeverity[g.severity] = (bySeverity[g.severity] || 0) + 1;
      return { ...k, items, bySeverity };
    });
    const n = kinds.reduce((a, k) => a + k.items.length, 0);
    $('#g-info').textContent += ' · ' + t('ui.text.mine_gaps', { n });
  }

  // Count per kind
  $('#g-summary').replaceChildren(...kinds.map(k => h('a', {
    class: 'g-count' + (k.items.length ? '' : ' none'), href: '#gap-' + k.id,
    onclick: ev => { ev.preventDefault(); $('#gap-' + k.id).scrollIntoView({ behavior: 'smooth', block: 'start' }); },
  },
  h('b', { text: String(k.items.length) }),
  h('span', { class: 'g-title', text: t('ui.text.gap_kind', { no: k.no, title: k.title }) }),
  h('span', { class: 'g-sevs' }, SEVERITIES.filter(s => k.bySeverity[s]).map(s => h('span', { class: 'sev sev-' + s, text: t('ui.text.count_severity', { n: k.bySeverity[s], severity: t('severity.' + s) }) }))))));

  // Lists per kind
  $('#gaps').replaceChildren(...kinds.map(k => {
    const card = h('section', { class: 'card g-kind', id: 'gap-' + k.id, 'aria-labelledby': 'gap-h-' + k.id },
      h('h2', { id: 'gap-h-' + k.id }, t('ui.text.gap_kind', { no: k.no, title: k.title }) + ' ', h('span', { class: 'muted', text: '· ' + fmtNum(k.items.length) })),
      h('p', { class: 'muted g-rule', text: k.rule }));
    if (!k.items.length) {
      card.append(h('p', { class: 'g-none', text: t('ui.text.no_gaps_of_kind') }));
      return card;
    }
    card.append(h('div', { class: 'table-wrap' }, h('table', { class: 'g-table' },
      h('thead', null, h('tr', null, [t('ui.column.severity'), t('ui.column.element'), t('ui.column.type'), t('ui.column.note'), ''].map(x => h('th', { text: x })))),
      h('tbody', null, k.items.map(g => h('tr', { 'data-key': g.key, onclick: () => select(g.key) },
        h('td', null, sevBadge(g.severity)),
        h('td', null, h('button', { type: 'button', class: 'link', text: g.name, onclick: ev => { ev.stopPropagation(); select(g.key); } }),
          h('span', { class: 'muted', text: ' ' + g.key }),
          // In the left part of the row, so the side panel does not cover it
          // not at initiatives (types from the server), so neither for kinds 10 to 13;
          // nor for the kinds the server lists (kind 14, driver without goal)
          can(R.create) && S.gapInitiativeTypes.includes(g.type) && !S.gapKindsWithoutInitiative.includes(k.id) ? h('div', null, h('button', { type: 'button', class: 'small g-new', text: t('ui.button.initiative_for_gap'),
            'aria-label': t('ui.label.initiative_for_gap', { name: g.name }), onclick: ev => { ev.stopPropagation(); NEW.type = K.type.initiative; openCreate(g.key, g.effect || null); } })) : null),
        h('td', { text: typeDef[g.type] ? typeDef[g.type].label : g.type }),
        h('td', { text: g.text }),
        h('td', null, h('button', { type: 'button', class: 'small', text: t('ui.button.show_impact'),
          'aria-label': t('ui.label.show_impact_for', { name: g.name }), onclick: ev => { ev.stopPropagation(); showGraph(g.key, 'up'); } }))))))));
    return card;
  }));
}

// ---------------------------------------------------------------------------
// Roadmap: initiatives on the time axis
// ---------------------------------------------------------------------------
// undo: answer of the last date change (once, until the next change);
// note: result of the last undo
// q, goal, adm, from, to: filters of the roadmap, shared with nothing else
const RM = { status: new Set(), resp: '', q: '', goal: '', adm: '', from: '', to: '', undo: null, note: null, barMsg: null, stale: false };
const RM_NONE = '\u0001none'; // option 'without' in the goal and ADM phase filters
// Grouping: '' (none), 'by_goal', 'by_status', 'by_resp' or 'by_phase';
// remembered per browser. collapsed: groups folded in, as 'grouping:id'.
const RM_GROUP_KEY = 'ea.roadmap.group';
const RM_GROUPS = ['by_goal', 'by_status', 'by_resp', 'by_phase'];
RM.group = (() => { try { const g = localStorage.getItem(RM_GROUP_KEY) || ''; return RM_GROUPS.includes(g) ? g : ''; } catch (_) { return ''; } })();
RM.collapsed = new Set();
function setRoadmapGroup(g) {
  RM.group = RM_GROUPS.includes(g) ? g : '';
  try { RM.group ? localStorage.setItem(RM_GROUP_KEY, RM.group) : localStorage.removeItem(RM_GROUP_KEY); } catch (_) { /* storage blocked: only for this visit */ }
  renderRoadmap();
}

// Plan states in the roadmap: a dashed line at the reference date of each plan
// state, the names in a strip below the time axis. Who may change plan
// states (R.plan) drags a line with one plan state
// (dragPlanLine); a line with several plan states on one day is not dragged.
// The list comes from /api/v1/plans (refreshPlans when the roadmap is
// opened; S.plans from /api/state in between); the UI only looks up name and
// date. 'Show plan states' is remembered per browser.
const RM_PLANS_KEY = 'ea.roadmap.plans';
RM.plans = (() => { try { return localStorage.getItem(RM_PLANS_KEY) !== '0'; } catch (_) { return true; } })();
function setRoadmapPlans(on) {
  RM.plans = !!on;
  try { RM.plans ? localStorage.removeItem(RM_PLANS_KEY) : localStorage.setItem(RM_PLANS_KEY, '0'); } catch (_) { /* storage blocked: only for this visit */ }
  renderRoadmap();
}
// Plan states inside the shown period [start, end), one entry per reference
// date (in the order of the list: by date, then name). The line stands at
// the end of the day, where the diamonds of initiatives ending that day
// stand: the target state at the date includes them.
function planGroups(start, end) {
  const by = new Map();
  for (const p of plansOf()) {
    const day = utc(p.date);
    if (!(day >= start && day < end)) continue;
    if (!by.has(p.date)) by.set(p.date, { date: p.date, at: day + DAY, plans: [] });
    by.get(p.date).plans.push(p);
  }
  return [...by.values()];
}
const planTitle = g => g.plans.map(p => [t('ui.text.plan_line_title', { name: p.name, date: fmtDate(p.date) }), p.description].filter(Boolean).join('\n')).join('\n\n');
// Tooltip of a line: for who may change plan states also how to move it
const planLineTitle = g => !can(R.plan) ? planTitle(g)
  : planTitle(g) + '\n\n' + t(g.plans.length > 1 ? 'ui.text.plan_drag_same_day' : 'ui.text.plan_drag_hint');
// Click on a line or a name: the map in the target state with this plan
// state chosen, as under 'Target state after …' (several on one day: the
// first, the picture is the same).
function openPlanTarget(p) {
  F.mode = K.mode.target; F.pick = PLAN_PICK + p.id; F.date = p.date;
  showView('map');
  syncMapControls(); syncGraphControls(); pictureChanged();
}
// Names in the strip: each starts at its line; names that would overlap go
// to the next row, a name at the right edge moves left so it stays inside.
function layoutPlanStrip(root) {
  const strip = root.querySelector('.rm-plan-strip');
  if (!strip || !root.offsetParent) return;
  const width = strip.clientWidth, gap = 6, rows = []; // per row: right edge and height
  const names = [...strip.querySelectorAll('.rm-plan-name')];
  for (const b of names) {
    b.style.top = '0px';
    if (b.offsetLeft + b.offsetWidth > width) b.style.left = Math.max(0, width - b.offsetWidth) + 'px';
    const x = b.offsetLeft;
    let row = rows.findIndex(r => x >= r.right + gap);
    if (row < 0) { row = rows.length; rows.push({ right: 0, height: 0 }); }
    rows[row].right = x + b.offsetWidth;
    rows[row].height = Math.max(rows[row].height, b.offsetHeight);
    b.dataset.row = row;
  }
  const tops = [];
  rows.reduce((y, r, i) => { tops[i] = y; return y + r.height + 4; }, 4);
  for (const b of names) b.style.top = tops[+b.dataset.row] + 'px';
  strip.style.minHeight = (rows.reduce((y, r) => y + r.height + 4, 4) + 4) + 'px';
}

// Groups of the shown initiatives, read from stored fields and the 'serves'
// relationships only. An initiative with two goals stands in both groups;
// 'without …' comes last, statuses in their usual order, the rest by name.
function roadmapGroups(list) {
  const ids = e => {
    if (RM.group === 'by_goal') { const g = goalsOf(e); return g.length ? g : [RM_NONE]; }
    if (RM.group === 'by_status') return [val(e, K.attr.status) || K.status.planned];
    const v = val(e, RM.group === 'by_resp' ? K.attr.responsible : K.attr.adm_phase);
    return [v || RM_NONE];
  };
  const none = { by_goal: 'ui.option.without_goal', by_resp: 'ui.option.without_responsible', by_phase: 'ui.option.without_adm_phase' }[RM.group];
  const label = id => id === RM_NONE ? t(none) : RM.group === 'by_goal' ? nameOf(id) : RM.group === 'by_status' ? tEnum(K.attr.status, id) : id;
  const groups = new Map();
  for (const e of list) for (const id of ids(e)) {
    if (!groups.has(id)) groups.set(id, { id, label: label(id), items: [] });
    groups.get(id).items.push(e);
  }
  const rank = g => g.id === RM_NONE ? 1 : 0;
  return [...groups.values()].sort((a, b) => rank(a) - rank(b) ||
    (RM.group === 'by_status' ? PSTATUS.indexOf(a.id) - PSTATUS.indexOf(b.id) : cmp(a.label, b.label)));
}

// Goals of an initiative: the 'serves' relationships as they are stored
const goalsOf = p => (outR[p.key] || []).filter(r => r.type === K.rel.serves).map(r => r.to);

// Filters of the roadmap. Only stored fields and relationships, no rule of
// their own: the period keeps an initiative whose dates touch it
// (start ≤ to and end ≥ from); without dates it is left out as soon as a
// period is set. The count above says how many are shown.
function roadmapFilter(all, span) {
  const q = RM.q.trim().toLocaleLowerCase();
  return all.filter(e => {
    if (!RM.status.has(val(e, K.attr.status) || K.status.planned)) return false;
    if (RM.resp && val(e, K.attr.responsible) !== RM.resp) return false;
    if (q && !(val(e, K.attr.name).toLocaleLowerCase().includes(q) || e.key.toLocaleLowerCase().includes(q))) return false;
    if (RM.goal) {
      const g = goalsOf(e);
      if (RM.goal === RM_NONE ? g.length : !g.includes(RM.goal)) return false;
    }
    if (RM.adm && (RM.adm === RM_NONE ? val(e, K.attr.adm_phase) : val(e, K.attr.adm_phase) !== RM.adm)) return false;
    if (RM.from || RM.to) {
      if (!(val(e, K.attr.start_date) && val(e, K.attr.end_date))) return false;
      const [s, en] = span(e);
      if ((RM.to && s > RM.to) || (RM.from && en < RM.from)) return false;
    }
    return true;
  });
}

// Options of a filter list; a value no longer there falls back to 'all'
function fillFilter(sel, cur, values, noneText) {
  sel.replaceChildren(h('option', { value: '', text: t('ui.option.all') }),
    ...(noneText ? [h('option', { value: RM_NONE, text: noneText })] : []),
    ...values.map(([v, label]) => h('option', { value: v, text: label })));
  sel.value = cur === RM_NONE || values.some(([v]) => v === cur) ? cur : '';
  return sel.value;
} // status is set by initModel
const utc = iso => Date.parse(iso + 'T00:00:00Z');

// Lock (computed by the server): a source with higher priority than
// 'manual' delivers the date, a manual value would not apply.
const lockText = (p, a) => t('ui.text.date_locked', { field: tAttr(a), source: p.locked[a].source, priority: String(p.locked[a].priority) });
const lockedAttrs = p => [K.attr.start_date, K.attr.end_date].filter(a => p.locked && p.locked[a]);

// Show the map in the target state at the end of the initiative
function targetAtEnd(p) {
  const end = val(p, K.attr.end_date);
  F.mode = K.mode.target; F.date = end; F.pick = end;
  showView('map');
  syncMapControls(); syncGraphControls(); pictureChanged();
}

// Dialog 'Plan states' (right plan_edit): list, create, change, delete.
// The server checks name and date (POST /api/plans…); its errors appear at
// the field. Deleting asks first; the server does not ask.
let PD = null; // plan state in the form: null = no form, without id = new
function openPlans() {
  setMsg('#pd-msg', '');
  renderPlansList();
  showPlanForm(null);
  $('#plans-dialog').showModal();
  $('#pd-remember').focus();
}

function renderPlansList() {
  const ps = plansOf();
  $('#pd-list').replaceChildren(ps.length
    ? h('ul', { class: 'pd-list' }, ps.map(p => h('li', null,
      h('div', { class: 'pd-head' }, h('strong', { text: p.name }), h('span', { class: 'muted', text: fmtDate(p.date) })),
      p.description ? h('p', { class: 'pd-desc', text: p.description }) : null,
      h('div', { class: 'pd-row-actions' },
        h('button', { type: 'button', class: 'ghost', text: t('ui.button.plan_change'), 'aria-label': t('ui.hint.plan_change', { name: p.name }), onclick: () => showPlanForm(p) }),
        h('button', { type: 'button', class: 'ghost danger', text: t('ui.button.plan_delete'), 'aria-label': t('ui.hint.plan_delete', { name: p.name }), onclick: () => deletePlan(p) })))))
    : h('p', { class: 'muted', text: t('ui.text.plans_empty') }));
}

function showPlanForm(p) {
  PD = p;
  $('#pd-form').hidden = !p;
  $('#pd-actions').hidden = !!p;
  for (const f of ['name', 'date']) $('#pd-err-' + f).hidden = true;
  if (!p) return;
  $('#pd-form-title').textContent = p.id ? t('ui.heading.plan_change', { name: p.name }) : t('ui.heading.plan_new');
  $('#pd-name').value = p.name;
  $('#pd-date').value = p.date;
  $('#pd-desc').value = p.description || '';
  $('#pd-name').focus();
}

// 'Remember the current reference date as a plan state': the form with the
// reference date of the map and a suggested name
function rememberPlan() {
  setMsg('#pd-msg', '');
  showPlanForm({ name: t('ui.text.plan_default_name', { date: fmtDate(F.date) }), date: F.date, description: '' });
  $('#pd-name').select();
}

function planFieldError(field, text) {
  const box = $('#pd-err-' + field);
  box.textContent = text;
  box.hidden = false;
  $(field === 'date' ? '#pd-date' : '#pd-name').focus();
}

async function savePlan(ev) {
  ev.preventDefault();
  const p = PD;
  if (!p) return;
  for (const f of ['name', 'date']) $('#pd-err-' + f).hidden = true;
  setMsg('#pd-msg', '');
  // the browser turns an impossible date (31.09.) into an empty value
  if ($('#pd-date').validity.badInput) { planFieldError('date', t('ui.text.date_invalid')); return; }
  if (!$('#pd-date').value) { planFieldError('date', t('ui.text.plan_date_required')); return; }
  const body = { name: $('#pd-name').value, date: $('#pd-date').value, description: $('#pd-desc').value };
  try {
    if (p.id) await postJSON('/api/plans/update', { id: p.id, ...body });
    else F.pick = PLAN_PICK + (await postJSON('/api/plans', body)).id; // a remembered plan state is chosen
  } catch (ex) {
    if (ex.auth) return;
    if (ex.status !== 404) {
      if (ex.field === 'name' || ex.field === 'date') planFieldError(ex.field, ex.message); else setMsg('#pd-msg', ex.message);
      return;
    }
    setMsg('#pd-msg', t('ui.text.plan_gone')); // deleted elsewhere in the meantime; the list is loaded again
  }
  showPlanForm(null);
  await load();
  renderPlansList();
  $('#pd-remember').focus();
}

async function deletePlan(p) {
  if (!confirm(t('ui.text.confirm_delete_plan', { name: p.name, date: fmtDate(p.date) }))) return;
  setMsg('#pd-msg', '');
  try {
    await postJSON('/api/plans/delete', { id: p.id });
  } catch (ex) {
    if (ex.auth) return;
    if (ex.status !== 404) { setMsg('#pd-msg', ex.message); return; } // 404: already gone
  }
  if (PD && PD.id === p.id) showPlanForm(null);
  await load(); // a chosen plan state that is gone falls back to the freely chosen date
  renderPlansList();
  $('#pd-remember').focus();
}

// Dialog 'Dates': start and end in one step (POST /api/manual/dates)
let DD = null; // initiative in the dialog
function openDates(p) {
  DD = p;
  $('#dd-name').textContent = t('ui.text.dates_of', { name: val(p, K.attr.name) || p.key, key: p.key });
  $('#dd-start').value = val(p, K.attr.start_date);
  $('#dd-end').value = val(p, K.attr.end_date);
  const locks = lockedAttrs(p);
  $('#dd-lock').hidden = !locks.length;
  $('#dd-lock').textContent = locks.map(a => '🔒 ' + lockText(p, a)).join(' ');
  for (const a of [K.attr.start_date, K.attr.end_date]) $('#dd-err-' + a).hidden = true;
  setMsg('#dd-msg', '');
  $('#dates-dialog').showModal();
  $('#dd-start').focus();
}

async function saveDates(ev) {
  ev.preventDefault();
  if (!DD) return;
  const p = DD;
  for (const a of [K.attr.start_date, K.attr.end_date]) $('#dd-err-' + a).hidden = true;
  setMsg('#dd-msg', '');
  // Check the fields before sending: the browser turns an invalid
  // date (31.09.) into an empty value, which the server would store as an
  // emptied date. An invalid date and emptying a date that was set are
  // rejected at the field; a field that was empty may stay empty.
  const fields = { [K.attr.start_date]: $('#dd-start'), [K.attr.end_date]: $('#dd-end') };
  let bad = false;
  for (const [a, input] of Object.entries(fields)) {
    const key = input.validity.badInput ? 'ui.text.date_invalid' : (!input.value && val(p, a) ? 'ui.text.date_required' : '');
    if (!key) continue;
    const box = $('#dd-err-' + a);
    box.textContent = t(key);
    box.hidden = false;
    if (!bad) input.focus();
    bad = true;
  }
  if (bad) return;
  const name = val(p, K.attr.name) || p.key;
  const body = { key: p.key, start: fields[K.attr.start_date].value, end: fields[K.attr.end_date].value };
  try {
    // first the consequences; Cancel there goes back to this dialog
    const ok = await confirmChange('/api/manual/dates', body, t('ui.text.cons_what_dates', { name, from: orEmpty(body.start), to: orEmpty(body.end) }));
    if (!ok) return;
    if (ok.error) throw ok.error;
    const r = await postJSON('/api/manual/dates', { ...body, expect: ok.expect });
    RM.undo = { undo: r.undo, name, message: r.message || '' };
    RM.note = null;
    RM.barMsg = null;
    $('#dates-dialog').close();
    DD = null;
    await load();
    if (sel === p.key) select(p.key);
  } catch (ex) {
    if (ex.auth) return;
    if (ex.status === 409) { // changed since the preview: nothing saved
      $('#dates-dialog').close();
      DD = null;
      consStale(name);
      return;
    }
    const box = ex.field && $('#dd-err-' + ex.field);
    if (box) { box.textContent = ex.message; box.hidden = false; } else setMsg('#dd-msg', ex.message);
  }
}

// The dates or the status changed since the preview (409, for instance by
// an import): nothing saved; the note says so and the data are loaded again.
async function consStale(name) {
  RM.undo = null;
  RM.barMsg = null;
  RM.note = { text: t('ui.text.cons_stale', { name }), cls: 'warn' };
  await load();
  if (sel && byKey[sel]) select(sel);
}

async function undoDates() {
  const u = RM.undo;
  if (!u) return;
  RM.undo = null;
  RM.barMsg = null;
  try {
    await postJSON('/api/manual/dates/undo', u.undo);
    RM.note = { text: t('ui.text.dates_undone', { name: u.name }), cls: 'ok' };
  } catch (ex) {
    if (ex.auth) return;
    // 409: changed in between (for instance by an import); the server changed nothing
    RM.note = { text: ex.status === 409 ? t('ui.text.dates_undo_stale', { name: u.name }) : ex.message, cls: 'warn' };
  }
  await load();
  if (sel && byKey[sel]) select(sel);
}

// Bar above the roadmap: undo once after a date change, or the result of the undo
function renderUndoBar() {
  const bar = $('#rm-undo');
  const u = RM.undo, n = RM.note;
  bar.hidden = !u && !n;
  if (u && u.plan) { // a moved plan state
    bar.className = 'rm-undo';
    bar.replaceChildren(
      h('span', { text: t('ui.text.plan_date_changed', { name: u.name, from: fmtDate(u.old), to: fmtDate(u.date) }) }),
      h('button', { type: 'button', class: 'primary', text: t('ui.button.undo'), onclick: undoPlanDate }),
      h('button', { type: 'button', class: 'ghost', 'aria-label': t('ui.label.close'), text: '×', onclick: () => { RM.undo = null; renderUndoBar(); } }));
  } else if (u) {
    bar.className = 'rm-undo' + (u.message ? ' warn' : '');
    bar.replaceChildren(
      h('span', { text: t('ui.text.dates_changed', { name: u.name }) + (u.message ? ' ' + u.message : '') }),
      h('button', { type: 'button', class: 'primary', text: t('ui.button.undo'), onclick: undoDates }),
      h('button', { type: 'button', class: 'ghost', 'aria-label': t('ui.label.close'), text: '×', onclick: () => { RM.undo = null; renderUndoBar(); } }));
  } else if (n) {
    bar.className = 'rm-undo ' + n.cls;
    bar.replaceChildren(h('span', { text: n.text }),
      h('button', { type: 'button', class: 'ghost', 'aria-label': t('ui.label.close'), text: '×', onclick: () => { RM.note = null; renderUndoBar(); } }));
  } else bar.replaceChildren();
}

// Preview of consequences: before a
// change of start, end or status of an initiative is saved, the server
// calculates what it does (same request with preview: true, nothing
// saved). The dialog opens at once with 'calculating …'; Cancel aborts the
// request at any time. The UI computes nothing here; it only shows the
// answer. Resolves with { expect } (Save), null (Cancel) or { error } (the
// server refused the change, shown by the caller as before).
let CD = null; // { ctrl, resolve, answer }
function confirmChange(path, body, what) {
  if (CD) closeCons(null);
  return new Promise(resolve => {
    const ctrl = new AbortController();
    CD = { ctrl, resolve, answer: null };
    $('#cd-what').textContent = what;
    $('#cd-body').replaceChildren(h('p', { class: 'muted', text: t('ui.text.cons_calculating') }));
    $('#cd-save').disabled = true;
    setMsg('#cd-msg', '');
    $('#cons-dialog').showModal();
    $('#cd-cancel').focus();
    api(path, {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, signal: ctrl.signal,
      body: JSON.stringify({ ...body, preview: true, lead: F.lead }),
    }).then(a => {
      if (!CD || CD.ctrl !== ctrl) return;
      CD.answer = a;
      renderCons(a);
      $('#cd-save').disabled = false;
      $('#cd-save').focus();
    }).catch(ex => {
      if (!CD || CD.ctrl !== ctrl || ex.name === 'AbortError') return;
      closeCons(ex.auth ? null : { error: ex });
    });
  });
}
function closeCons(result) {
  const c = CD;
  if (!c) return;
  CD = null;
  c.ctrl.abort(); // a running calculation ends with the request
  if ($('#cons-dialog').open) $('#cons-dialog').close();
  c.resolve(result);
}
const consDate = d => (d ? t('ui.text.cons_from', { date: fmtDate(d) }) : t('ui.text.cons_never'));
const orEmpty = d => (d ? fmtDate(d) : t('ui.option.empty'));
const consNext = m => (m ? t('ui.text.cons_next_item', { date: fmtDate(m.date), label: m.label || m.text }) : t('ui.text.cons_next_none'));
const CONS_ICON = { gone: '−', new: '+', changed: '↻' };
const CONS_ELEM = { gone: 'ui.text.cons_elem_gone', new: 'ui.text.cons_elem_new', changed: 'ui.text.cons_elem_changed' };
// postponed (from the server): the effect comes only later now, or never
const CONS_LATER = { gone: 'ui.text.cons_elem_gone_postponed', new: 'ui.text.cons_elem_new_postponed', changed: 'ui.text.cons_elem_changed_postponed' };
// one line per element: sign, name, key and the reason from the server
function consElems(d) {
  const items = [];
  for (const kind of ['gone', 'new', 'changed']) {
    for (const x of d[kind]) {
      const by = x.effects.length
        ? x.effects.map(ef => t('ui.text.cons_effect_of', { effect: tEnum(K.relattr.effect, ef.effect), initiative: ef.initiative })).join(t('ui.text.list_sep'))
        : x.reason;
      items.push(h('li', null, t(x.postponed ? CONS_LATER[kind] : CONS_ELEM[kind], { sign: CONS_ICON[kind], name: x.name, key: x.key, by })));
    }
  }
  return items;
}
// one line per gap: closed, new (with the cause from the server), other severity
function consGaps(g) {
  const items = [];
  const line = (key, x, extra) => h('li', null,
    t(key, { title: t('gap.' + x.kind + '.title'), name: x.gap.name, text: x.gap.text, ...extra }),
    x.cause ? h('span', { class: 'cd-cause', text: ' – ' + x.cause }) : null);
  for (const x of g.new) items.push(line('ui.text.cons_gap_new', x));
  for (const x of g.closed) items.push(line('ui.text.cons_gap_closed', x));
  for (const x of g.changed) items.push(line('ui.text.cons_gap_severity', x, { before: t('severity.' + x.before), after: t('severity.' + x.gap.severity) }));
  return items;
}
const consList = items => (items.length ? h('ul', { class: 'cd-list' }, items) : null);
function renderCons(a) {
  const body = $('#cd-body');
  if (a.unchanged) { body.replaceChildren(h('p', { text: t('ui.text.cons_unchanged') })); return; }
  if (a.none) { body.replaceChildren(h('p', { text: t('ui.text.cons_none') })); return; }
  const secs = [h('p', { class: 'muted', text: t('ui.text.cons_effect', { before: consDate(a.effectBefore), after: consDate(a.effectAfter) }) })];
  const sec = (title, ...kids) => h('section', { class: 'cd-sec' }, h('h3', { text: title }), ...kids);
  const today = consGaps(a.today);
  secs.push(sec(t('ui.heading.cons_today'), today.length ? consList(today) : h('p', { class: 'muted', text: t('ui.text.cons_today_same') })));
  if (a.target) {
    const period = a.until ? t('ui.text.cons_period', { from: fmtDate(a.from), until: fmtDate(a.until) }) : t('ui.text.cons_period_open', { from: fmtDate(a.from) });
    const items = [...consElems(a.target), ...(a.target.gaps ? consGaps(a.target.gaps) : [])];
    secs.push(sec(t('ui.heading.cons_target', { date: fmtDate(a.target.date) }), h('p', { text: period }),
      items.length ? consList(items) : h('p', { class: 'muted', text: t('ui.text.cons_target_same') })));
    if (a.plans.length) {
      const items = a.plans.map(p => {
        const n = p.gone.length + p.new.length + p.changed.length;
        const head = t('ui.text.cons_plan', { name: p.name, date: fmtDate(p.date), count: n });
        return h('li', null, head, consList([...consElems(p), ...(p.gaps ? consGaps(p.gaps) : [])]));
      });
      secs.push(sec(t('ui.heading.cons_plans'), consList(items),
        a.plans.some(p => !p.gaps) ? h('p', { class: 'muted', text: t('ui.text.cons_plan_no_gaps') }) : null));
    }
  } else secs.push(sec(t('ui.heading.cons_target_any'), h('p', { class: 'muted', text: t('ui.text.cons_target_never') })));
  secs.push(sec(t('ui.heading.cons_next'), h('p', { text: t('ui.text.cons_next', { before: consNext(a.nextBefore), after: consNext(a.nextAfter) }) })));
  body.replaceChildren(...secs);
}

// Dragging a bar (mouse only). The middle
// moves start and end together, the grips at the edges change one of them;
// whole days. Nothing is saved while dragging; releasing saves through
// POST /api/manual/dates like the dialog 'Dates' and feeds the undo bar.
// Escape cancels. The conflict rule is not computed here: the lock comes from /api/state.
const DAY = 86400000;
const isoOf = ms => new Date(ms).toISOString().slice(0, 10);
const barStyle = (pct, a, b) => `left:${pct(a)}%;width:${Math.max(0.8, pct(b) - pct(a))}%`;
let DRAG = null; // the drag under way

function dragBar(bar, diamond, p, axis, drag) {
  const s0 = utc(val(p, K.attr.start_date)), e0 = utc(val(p, K.attr.end_date));
  let suppressClick = false;
  // A drag must not trigger the click that opens the side panel
  bar.addEventListener('click', ev => {
    if (!suppressClick || ev.detail === 0) return; // detail 0: Enter or Space, not the mouse
    suppressClick = false;
    ev.stopImmediatePropagation();
    ev.preventDefault();
  }, true);
  const place = (s, e) => {
    bar.style.cssText = barStyle(axis.pct, s, e + DAY);
    if (diamond) diamond.style.left = axis.pct(e + DAY) + '%';
  };
  const finish = () => {
    window.removeEventListener('keydown', onKey, true);
    bar.classList.remove('dragging');
    bar.parentElement.querySelector('.rm-drag-dates')?.remove();
    DRAG = null;
    if (RM.stale) { RM.stale = false; queueMicrotask(renderRoadmap); }
  };
  const cancel = () => {
    if (!DRAG) return;
    if (DRAG.moved) suppressClick = true;
    if (bar.hasPointerCapture(DRAG.id)) bar.releasePointerCapture(DRAG.id);
    place(s0, e0);
    finish();
  };
  const onKey = ev => {
    if (ev.key !== 'Escape' || !DRAG) return;
    ev.preventDefault();
    ev.stopImmediatePropagation(); // Escape here does not close the side panel
    suppressClick = true; // releasing the mouse afterwards is no click either
    cancel();
  };

  const begin = (ev, mode) => {
    suppressClick = false;
    // Touch and pen do not drag: a tap stays a click
    if (ev.pointerType !== 'mouse' || ev.button !== 0 || DRAG) return;
    const width = bar.parentElement.getBoundingClientRect().width;
    DRAG = { id: ev.pointerId, x: ev.clientX, moved: false, s: s0, e: e0, mode, perDay: width / ((axis.end - axis.start) / DAY) };
    bar.setPointerCapture(ev.pointerId);
    window.addEventListener('keydown', onKey, true);
    ev.preventDefault(); // no text selection; the focus is set by hand
    bar.focus();
  };
  bar.addEventListener('pointerdown', ev => begin(ev,
    ev.target.classList.contains('rm-grip') ? (ev.target.classList.contains('start') ? 'start' : 'end') : 'move'));
  // The diamond lies over the end grip; it is a grip for the end as well
  if (diamond && drag) {
    diamond.classList.add('grip');
    diamond.addEventListener('pointerdown', ev => begin(ev, 'end'));
  }
  bar.addEventListener('pointermove', ev => {
    if (!DRAG || ev.pointerId !== DRAG.id) return;
    const dx = ev.clientX - DRAG.x;
    if (!DRAG.moved) {
      if (Math.abs(dx) < 4) return; // a click with a shaky hand
      DRAG.moved = true;
      if (!drag) { // locked: the bar stays, the lock says why
        cancel();
        RM.barMsg = { key: p.key, cls: 'warn', text: t('ui.text.drag_locked', { reason: lockedAttrs(p).map(a => lockText(p, a)).join(' ') }) };
        renderRoadmap();
        return;
      }
      if (RM.barMsg) { RM.barMsg = null; document.querySelectorAll('.rm-barmsg').forEach(n => n.remove()); }
      bar.classList.add('dragging');
      bar.after(h('span', { class: 'rm-drag-dates', 'aria-hidden': 'true' }));
    }
    const d = Math.round(dx / DRAG.perDay);
    // Start never after end and the other way round: the drag stops there
    // (same day allowed); the server checks it again.
    if (DRAG.mode === 'move') { DRAG.s = s0 + d * DAY; DRAG.e = e0 + d * DAY; }
    else if (DRAG.mode === 'start') DRAG.s = Math.min(s0 + d * DAY, e0);
    else DRAG.e = Math.max(e0 + d * DAY, s0);
    place(DRAG.s, DRAG.e);
    const label = bar.parentElement.querySelector('.rm-drag-dates');
    label.style.left = axis.pct(DRAG.s) + '%';
    label.textContent = t('ui.text.date_range', { from: fmtDate(isoOf(DRAG.s)), to: fmtDate(isoOf(DRAG.e)) });
  });
  bar.addEventListener('pointercancel', cancel);
  bar.addEventListener('lostpointercapture', () => { if (DRAG && !DRAG.saving) cancel(); });
  bar.addEventListener('pointerup', async ev => {
    if (!DRAG || ev.pointerId !== DRAG.id) return;
    const g = DRAG;
    if (!g.moved) { // a plain click: the click event opens the side panel
      bar.releasePointerCapture(g.id);
      finish();
      return;
    }
    suppressClick = true;
    g.saving = true;
    bar.releasePointerCapture(g.id);
    finish();
    if (g.s === s0 && g.e === e0) { place(s0, e0); return; }
    const name = val(p, K.attr.name) || p.key;
    const body = { key: p.key, start: isoOf(g.s), end: isoOf(g.e) };
    try {
      // first the consequences; Cancel puts the bar back
      const ok = await confirmChange('/api/manual/dates', body, t('ui.text.cons_what_dates', { name, from: fmtDate(body.start), to: fmtDate(body.end) }));
      if (!ok) { place(s0, e0); return; }
      if (ok.error) throw ok.error;
      const r = await postJSON('/api/manual/dates', { ...body, expect: ok.expect });
      RM.undo = { undo: r.undo, name, message: r.message || '' };
      RM.note = null;
      RM.barMsg = null;
    } catch (ex) {
      if (ex.auth) { place(s0, e0); return; }
      if (ex.status === 409) { consStale(name); return; }
      // 400 start after end, 403 rights, 409 and others: the server changed
      // nothing; the bar jumps back and the message stands at the bar.
      RM.barMsg = { key: p.key, cls: 'error', text: t('ui.text.drag_failed', { name, error: ex.message }) };
    }
    await load();
    if (sel === p.key) select(p.key);
  });
}

// Move a plan state to a new reference date: mouse only, one day per step, Escape cancels; on release
// /api/plans/update with the new date, no preview (a plan state changes no
// data). Name and description are read fresh first, so that only the date
// changes. The undo bar keeps the old date; Undo writes it back (last
// writer wins). A plan state deleted in the meantime: a note, the list is
// loaded again and the line is gone.
function dragPlanLine(line, p, axis) {
  line.classList.add('grip');
  const at0 = utc(p.date) + DAY;
  const parts = () => document.querySelectorAll(`#roadmap [data-date="${p.date}"]`);
  const place = at => { parts().forEach(n => { n.style.left = axis.pct(at) + '%'; }); layoutPlanStrip($('#roadmap')); };
  let suppressClick = false;
  line.addEventListener('click', ev => {
    if (!suppressClick) return;
    suppressClick = false;
    ev.stopImmediatePropagation();
    ev.preventDefault();
  }, true);
  const finish = () => {
    window.removeEventListener('keydown', onKey, true);
    parts().forEach(n => n.classList.remove('dragging'));
    for (const [n, title] of DRAG.titles || []) n.title = title; // the tooltip is back after the drag
    document.querySelector('#roadmap .rm-plan-date')?.remove();
    DRAG = null;
    if (RM.stale) { RM.stale = false; queueMicrotask(renderRoadmap); }
  };
  const cancel = () => {
    if (!DRAG) return;
    if (DRAG.moved) suppressClick = true;
    if (line.hasPointerCapture(DRAG.id)) line.releasePointerCapture(DRAG.id);
    place(at0);
    finish();
  };
  const onKey = ev => {
    if (ev.key !== 'Escape' || !DRAG) return;
    ev.preventDefault();
    ev.stopImmediatePropagation();
    suppressClick = true;
    cancel();
  };
  line.addEventListener('pointerdown', ev => {
    suppressClick = false;
    if (ev.pointerType !== 'mouse' || ev.button !== 0 || DRAG) return;
    const width = line.parentElement.getBoundingClientRect().width;
    DRAG = { id: ev.pointerId, x: ev.clientX, moved: false, at: at0, perDay: width / ((axis.end - axis.start) / DAY) };
    line.setPointerCapture(ev.pointerId);
    window.addEventListener('keydown', onKey, true);
    ev.preventDefault();
  });
  line.addEventListener('pointermove', ev => {
    if (!DRAG || ev.pointerId !== DRAG.id) return;
    const dx = ev.clientX - DRAG.x;
    if (!DRAG.moved) {
      if (Math.abs(dx) < 4) return; // a click with a shaky hand
      DRAG.moved = true;
      // no tooltip with the old date while dragging; the hint shows the new one
      DRAG.titles = [...parts()].map(n => [n, n.title]);
      parts().forEach(n => { n.classList.add('dragging'); n.title = ''; });
      document.querySelector('#roadmap .rm-row.head .rm-track')?.append(h('span', { class: 'rm-drag-dates rm-plan-date', 'aria-hidden': 'true' }));
    }
    DRAG.at = at0 + Math.round(dx / DRAG.perDay) * DAY;
    place(DRAG.at);
    const label = document.querySelector('#roadmap .rm-plan-date');
    if (label) {
      label.style.left = axis.pct(DRAG.at) + '%';
      label.textContent = t('ui.text.plan_drag_date', { name: p.name, date: fmtDate(isoOf(DRAG.at - DAY)) });
    }
  });
  line.addEventListener('pointercancel', cancel);
  line.addEventListener('lostpointercapture', () => { if (DRAG && !DRAG.saving) cancel(); });
  line.addEventListener('pointerup', async ev => {
    if (!DRAG || ev.pointerId !== DRAG.id) return;
    const g = DRAG;
    if (!g.moved) { line.releasePointerCapture(g.id); finish(); return; } // a click opens the target state
    suppressClick = true;
    g.saving = true;
    line.releasePointerCapture(g.id);
    finish();
    const date = isoOf(g.at - DAY);
    if (date === p.date) { place(at0); return; }
    if (await movePlan(p.id, date, p.name)) RM.undo = { plan: p.id, name: p.name, old: p.date, date };
    renderRoadmap();
  });
}

// Writes date as the reference date of plan state id with its current name
// and description; true when saved. A plan state that is gone or a refusal
// becomes the note above the roadmap; the list is loaded again either way.
async function movePlan(id, date, name) {
  RM.note = null;
  RM.barMsg = null;
  await refreshPlans();
  const cur = plansOf().find(x => x.id === id);
  let ok = false;
  try {
    if (!cur) { const gone = new Error(); gone.status = 404; throw gone; }
    await postJSON('/api/plans/update', { id, name: cur.name, date, description: cur.description || '' });
    ok = true;
  } catch (ex) {
    if (ex.auth) return false;
    RM.undo = null;
    RM.note = { text: ex.status === 404 ? t('ui.text.plan_gone') : t('ui.text.plan_move_failed', { name, error: ex.message }), cls: 'warn' };
  }
  await load(); // S.plans, a chosen plan state brings its new date (resolvePlanPick)
  return ok;
}

async function undoPlanDate() {
  const u = RM.undo;
  if (!u || !u.plan) return;
  RM.undo = null;
  if (await movePlan(u.plan, u.old, u.name)) RM.note = { text: t('ui.text.plan_date_undone', { name: u.name, date: fmtDate(u.old) }), cls: 'ok' };
  renderRoadmap();
}

function renderRoadmap() {
  if (!S) return;
  if (DRAG) { RM.stale = true; return; } // no rebuild under the mouse; again when the drag ends
  // The fields show what filters: after logout the page reloads, and a
  // browser restoring old field values must not filter by something else.
  for (const [id, v] of [['#r-q', RM.q], ['#r-from', RM.from], ['#r-to', RM.to]]) if ($(id).value !== v && !$(id).validity.badInput) $(id).value = v;
  renderUndoBar();
  const all = S.elements.filter(e => e.type === K.type.initiative);
  $('#r-empty').hidden = all.length > 0;
  $('#roadmap').hidden = all.length === 0;
  $('#r-status').replaceChildren(...PSTATUS.map(st => {
    const cb = h('input', { type: 'checkbox', checked: RM.status.has(st) });
    cb.addEventListener('change', () => { cb.checked ? RM.status.add(st) : RM.status.delete(st); renderRoadmap(); });
    return h('label', null, cb, tEnum(K.attr.status, st));
  }));
  const resp = [...new Set(all.map(e => val(e, K.attr.responsible)).filter(Boolean))].sort(cmp);
  const rs = $('#r-resp');
  rs.replaceChildren(h('option', { value: '', text: t('ui.option.all') }), ...resp.map(r => h('option', { value: r, text: r })));
  rs.value = resp.includes(RM.resp) ? RM.resp : '';
  RM.resp = rs.value;
  const goals = [...new Set(all.flatMap(goalsOf))].map(k => [k, nameOf(k)]).sort((a, b) => cmp(a[1], b[1]));
  RM.goal = fillFilter($('#r-goal'), RM.goal, goals, t('ui.option.without_goal'));
  const phases = [...new Set(all.map(e => val(e, K.attr.adm_phase)).filter(Boolean))].sort(cmp).map(v => [v, v]);
  RM.adm = fillFilter($('#r-adm'), RM.adm, phases, t('ui.option.without_adm_phase'));
  if (!all.length) { $('#r-count').textContent = ''; return; }

  // Start after end (old data or a changed priority, flag from the server):
  // the bar runs from the earlier to the later date and carries a note.
  const span = p => {
    const s0 = val(p, K.attr.start_date), e0 = val(p, K.attr.end_date);
    return p.datesSwapped && s0 > e0 ? [e0, s0] : [s0, e0];
  };
  const list = roadmapFilter(all, span);
  $('#r-count').textContent = t('ui.text.initiatives_shown', { shown: list.length, n: all.length });
  const dated = list.filter(e => val(e, K.attr.start_date) && val(e, K.attr.end_date)).sort((a, b) => span(a)[0].localeCompare(span(b)[0]));
  const undated = list.filter(e => !(val(e, K.attr.start_date) && val(e, K.attr.end_date)));
  const root = $('#roadmap');

  const effects = p => {
    const g = {};
    for (const r of projRels(p.key)) (g[(r.attrs[K.relattr.effect] && r.attrs[K.relattr.effect].v) || ''] ||= []).push(nameOf(r.to));
    const parts = Object.entries(g).map(([w, n]) => t('ui.text.field_value', { field: w ? tEnum(K.relattr.effect, w) : tRel(K.rel.affects), value: n.join(t('ui.text.list_sep')) }));
    const goals = goalsOf(p).map(nameOf);
    if (goals.length) parts.push(t('ui.text.field_value', { field: tRel(K.rel.serves), value: goals.join(t('ui.text.list_sep')) }));
    return parts.join(' · ');
  };
  // '+ affects' and '+ serves': only architects and administrators,
  // never maintainers (RelTypesNever); '+ serves' only when there is a goal.
  const relBtns = can(R.edit) ? [K.rel.affects, ...(S.elements.some(o => relTypeOK(K.rel.serves, K.type.initiative, o.type)) ? [K.rel.serves] : [])] : [];
  const nm = p => val(p, K.attr.name) || p.key;
  const otherInit = all.length > 1;
  // Dependencies between initiatives, only as text, no arrows: stored
  // relationships looked up, nothing calculated.
  const isInit = k => byKey[k] && byKey[k].type === K.type.initiative;
  const deps = p => {
    const on = (outR[p.key] || []).filter(r => r.type === K.rel.depends_on && isInit(r.to)).map(r => nameOf(r.to));
    const req = (inR[p.key] || []).filter(r => r.type === K.rel.depends_on && isInit(r.from)).map(r => nameOf(r.from));
    return [on.length ? h('div', { class: 'rm-dep', text: t('ui.text.rm_depends_on', { names: on.join(t('ui.text.list_sep')) }) }) : null,
      req.length ? h('div', { class: 'rm-dep', text: t('ui.text.rm_prerequisite_for', { names: req.join(t('ui.text.list_sep')) }) }) : null];
  };
  const acts = p => {
    const dated = val(p, K.attr.start_date) && val(p, K.attr.end_date);
    const b = [];
    if (canEdit(p.key)) b.push(h('button', { type: 'button', class: 'small', text: t(dated ? 'ui.button.dates' : 'ui.button.set_date'),
      'aria-label': t(dated ? 'ui.label.dates_for' : 'ui.label.set_date_for', { name: nm(p) }), onclick: () => openDates(p) }));
    if (val(p, K.attr.end_date)) b.push(h('button', { type: 'button', class: 'small', text: t('ui.button.target_at_end'),
      title: t('ui.hint.target_at_end', { date: fmtDate(val(p, K.attr.end_date)) }),
      'aria-label': t('ui.label.target_at_end_for', { name: nm(p) }), onclick: () => targetAtEnd(p) }));
    for (const rel of relBtns) b.push(h('button', { type: 'button', class: 'small', text: t('ui.button.add_rel', { rel: tRel(rel) }),
      'aria-label': t('ui.label.add_rel_for', { rel: tRel(rel), name: nm(p) }), onclick: () => openRelation(p.key, rel) }));
    // '+ depends on': also maintainers at their own initiative (canRel),
    // the target field offers only initiatives
    if (otherInit && canRel({ from: p.key, type: K.rel.depends_on })) b.push(h('button', { type: 'button', class: 'small rm-dep-add', text: t('ui.button.add_rel', { rel: tRel(K.rel.depends_on) }),
      'aria-label': t('ui.label.add_rel_for', { rel: tRel(K.rel.depends_on), name: nm(p) }), onclick: () => openRelation(p.key, K.rel.depends_on, K.type.initiative) }));
    return b.length ? h('div', { class: 'rm-acts' }, b) : null;
  };
  const labelCell = p => {
    const locks = lockedAttrs(p);
    return h('div', { class: 'rm-label' },
      h('button', { type: 'button', class: 'nm', text: nm(p), onclick: () => select(p.key) }),
      h('div', { class: 'meta' },
        [tEnum(K.attr.status, val(p, K.attr.status)), t('ui.text.date_range', { from: fmtDate(val(p, K.attr.start_date)), to: fmtDate(val(p, K.attr.end_date)) }), val(p, K.attr.responsible)].filter(Boolean).join(' · '),
        locks.length ? h('span', { class: 'rm-lock', role: 'img', title: locks.map(a => lockText(p, a)).join('\n'), 'aria-label': locks.map(a => lockText(p, a)).join(' '), text: ' 🔒' }) : null),
      p.datesSwapped ? h('div', { class: 'rm-swapped', text: '⚠ ' + t('ui.text.dates_swapped') }) : null,
      h('div', { class: 'eff', text: effects(p) }),
      ...deps(p),
      ...planGapsOf(p).map(g => h('div', { class: 'rm-gap', text: '⚠ ' + g })),
      acts(p));
  };
  const undatedRow = p => h('div', { class: 'rm-row', 'data-key': p.key }, labelCell(p), h('div', { class: 'rm-nodate', text: t('ui.text.no_date') }));

  if (!dated.length) {
    root.replaceChildren(h('p', { class: 'rm-nodate', text: list.length ? t('ui.text.roadmap_no_dates') : t('ui.text.roadmap_filtered') }),
      ...(list.length ? [h('div', { class: 'rm' }, undated.map(undatedRow))] : []));
    return;
  }

  // Period: whole months around all dates, today included
  let lo = Math.min(...dated.map(e => utc(span(e)[0])), utc(TODAY));
  let hi = Math.max(...dated.map(e => utc(span(e)[1])), utc(TODAY));
  const d0 = new Date(lo), d1 = new Date(hi);
  const start = Date.UTC(d0.getUTCFullYear(), d0.getUTCMonth(), 1);
  const end = Date.UTC(d1.getUTCFullYear(), d1.getUTCMonth() + 1, 1);
  const months = [];
  for (let el = start; el < end; ) {
    const d = new Date(el);
    months.push({ y: d.getUTCFullYear(), m: d.getUTCMonth() });
    el = Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + 1, 1);
  }
  const pct = el => ((el - start) / (end - start)) * 100;
  // Axis labels: months up to 18, quarters up to 72 months, years
  // beyond; a quarter or year label spans its months. If a label still does
  // not fit (narrow window, long texts), the axis gets coarser after drawing.
  // Short names from Intl, full ones in the tooltip.
  const UNITS = ['month', 'quarter', 'year'];
  let unit = months.length > 72 ? 'year' : months.length > 18 ? 'quarter' : 'month';
  const segmentsOf = unit => {
    const segments = [];
    months.forEach((mo, i) => {
      const id = unit === 'year' ? mo.y : unit === 'quarter' ? mo.y * 4 + Math.floor(mo.m / 3) : i;
      const last = segments[segments.length - 1];
      if (last && last.id === id) { last.n++; return; }
      const d = new Date(Date.UTC(mo.y, mo.m, 1));
      const text = unit === 'year' ? String(mo.y)
        : unit === 'quarter' ? t('ui.text.quarter', { q: String(Math.floor(mo.m / 3) + 1), year: String(mo.y).slice(2) })
          : mo.m === 0 || i === 0 ? MONTH_YEAR_FMT.format(d) : MONTH_FMT.format(d);
      segments.push({ id, n: 1, text, title: unit === 'month' ? MONTH_LONG_FMT.format(d) : text });
    });
    return segments;
  };
  const todayLine = () => h('div', { class: 'rm-today', 'data-label': t('ui.label.today'), style: `left:${pct(utc(TODAY))}%` });
  const pgs = RM.plans ? planGroups(start, end) : [];
  const planLines = () => pgs.map(g => {
    const line = h('div', { class: 'rm-plan', 'aria-hidden': 'true', 'data-date': g.date, style: `left:${pct(g.at)}%`,
      title: planLineTitle(g), onclick: () => openPlanTarget(g.plans[0]) });
    if (can(R.plan) && g.plans.length === 1) dragPlanLine(line, g.plans[0], { start, end, pct });
    return line;
  });
  const planName = g => g.plans.length > 1 ? t('ui.text.plan_line_more', { name: g.plans[0].name, more: g.plans.length - 1 }) : g.plans[0].name;
  const planStrip = () => h('div', { class: 'rm-row rm-plans' }, h('div', { class: 'rm-label muted', text: t('ui.label.plan_states') }),
    h('div', { class: 'rm-track rm-plan-strip' }, planLines(), pgs.map(g => h('button', {
      type: 'button', class: 'rm-plan-name', 'data-date': g.date, style: `left:${pct(g.at)}%`, title: planTitle(g), text: planName(g),
      'aria-label': t('ui.label.plan_line', { name: planName(g), date: fmtDate(g.date) }), onclick: () => openPlanTarget(g.plans[0]),
    }))));
  const grid = () => h('div', { class: 'rm-grid' }, months.map(() => h('i')));

  const headRow = unit => h('div', { class: 'rm-row head' }, h('div', { class: 'rm-label muted', text: t('ui.column.initiative') }),
    h('div', { class: 'rm-track', style: 'min-height:42px' }, h('div', { class: 'rm-months' }, segmentsOf(unit).map(g => h('span', { text: g.text, title: g.title, style: `flex-grow:${g.n}` }))), planLines(), todayLine()));
  const rows = [headRow(unit)];
  if (pgs.length) rows.push(planStrip());

  const datedRow = p => {
    const [from, to] = span(p);
    const a = utc(from), b = utc(to) + 86400000;
    const st = val(p, K.attr.status) || K.status.planned;
    const range = t('ui.text.date_range', { from: fmtDate(val(p, K.attr.start_date)), to: fmtDate(val(p, K.attr.end_date)) });
    // Dragging (mouse only): who may change the dates, not for swapped
    // dates; with a lock (stronger source) the bar does not move, it shows the lock.
    const mayEdit = canEdit(p.key) && !p.datesSwapped;
    const drag = mayEdit && !lockedAttrs(p).length;
    const bar = h('button', {
      type: 'button', class: 'rm-bar pb-' + st + (p.datesSwapped ? ' swapped' : '') + (sel === p.key ? ' sel' : '') + (drag ? ' drag' : ''),
      style: barStyle(pct, a, b),
      title: [nm(p), range, tEnum(K.attr.status, st), p.datesSwapped ? t('ui.text.dates_swapped') : '', drag ? t('ui.hint.drag_bar') : ''].filter(Boolean).join('\n'),
      text: nm(p), onclick: () => select(p.key),
    });
    // Diamond at the end: from here the initiative takes effect in the target
    // state; on hold it never does (picture.go).
    const endAt = utc(val(p, K.attr.end_date)) + 86400000;
    const onHold = st === K.status.on_hold;
    const diamond = p.datesSwapped ? null : h('span', { class: 'rm-end' + (onHold ? ' off' : ''), 'aria-hidden': 'true', style: `left:${pct(endAt)}%`,
      title: t(onHold ? 'ui.hint.end_on_hold' : 'ui.hint.end_effect', { date: fmtDate(val(p, K.attr.end_date)) }), text: onHold ? '◇' : '◆' });
    if (drag) bar.append(h('span', { class: 'rm-grip start', 'aria-hidden': 'true' }), h('span', { class: 'rm-grip end', 'aria-hidden': 'true' }));
    if (mayEdit) dragBar(bar, diamond, p, { start, end, pct }, drag);
    const msg = RM.barMsg && RM.barMsg.key === p.key ? RM.barMsg : null;
    const note = msg ? h('div', { class: 'rm-barmsg ' + msg.cls, role: 'status' },
      h('span', { text: msg.text }),
      h('button', { type: 'button', class: 'ghost', 'aria-label': t('ui.label.close'), text: '×', onclick: () => { RM.barMsg = null; renderRoadmap(); } })) : null;
    return h('div', { class: 'rm-row', 'data-key': p.key }, labelCell(p), h('div', { class: 'rm-track' }, grid(), planLines(), todayLine(), bar, diamond, note));
  };
  // Without grouping: dated by start, then those without dates. With
  // grouping: the same order inside each group.
  const hasDates = new Set(dated);
  const rowsOf = ps => [...ps.filter(e => hasDates.has(e)).map(datedRow), ...ps.filter(e => !hasDates.has(e)).map(undatedRow)];
  if (!RM.group) rows.push(...rowsOf([...dated, ...undated]));
  else for (const g of roadmapGroups([...dated, ...undated])) {
    const id = RM.group + ':' + g.id, open = !RM.collapsed.has(id);
    rows.push(h('div', { class: 'rm-row rm-group' }, h('button', {
      type: 'button', class: 'rm-group-btn', 'aria-expanded': String(open),
      onclick: () => { open ? RM.collapsed.add(id) : RM.collapsed.delete(id); renderRoadmap(); },
    }, h('span', { 'aria-hidden': 'true', text: open ? '▾ ' : '▸ ' }), h('span', { class: 'rm-group-name', text: g.label }),
    h('span', { class: 'muted', text: '\u00a0· ' + t('ui.text.initiative_count', { n: g.items.length }) }))));
    if (open) rows.push(...rowsOf(g.items));
  }
  root.replaceChildren(h('div', { class: 'rm' }, rows));
  const cut = () => [...root.querySelectorAll('.rm-row.head .rm-months span')].some(e => e.scrollWidth > e.clientWidth + 1);
  while (unit !== 'year' && root.offsetParent && cut()) {
    unit = UNITS[UNITS.indexOf(unit) + 1];
    root.querySelector('.rm-row.head').replaceWith(headRow(unit));
  }
  layoutPlanStrip(root);
}
