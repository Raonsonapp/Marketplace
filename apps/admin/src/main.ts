/// <reference types="vite/client" />
import './style.css';

type Staff = { id: string; full_name?: string; email?: string; role: string };
type Cargo = {
  id: string; description: string; destination: string; track_code?: string;
  product_link?: string; weight_kg: number; cost: string; status: string;
  note?: string; created_at: string; updated_at: string;
};
type Tariff = {
  destination: string; rate_per_kg: string; warehouse_address: string;
  contact_phone: string; estimated_days_min?: number; estimated_days_max?: number; is_active: boolean;
};
type ApiError = { error?: { message?: string; code?: string } };

const API_BASE = (import.meta.env.VITE_API_BASE_URL || 'http://localhost:8080').replace(/\/$/, '');
const API = `${API_BASE}/api/v1`;
const ACCESS_KEY = 'youshop_admin_access';
const REFRESH_KEY = 'youshop_admin_refresh';
const root = document.querySelector<HTMLDivElement>('#app')!;

let staff: Staff | null = null;
let cargoRows: Cargo[] = [];
let tariffs: Tariff[] = [];
let activePage = 'overview';
let statusFilter = '';
let searchTerm = '';
let busy = false;
let notice = '';
let noticeKind: 'success' | 'error' = 'success';

const statusLabels: Record<string, string> = {
  new: 'Нав',
  received: 'Қабул шуд',
  shipped: 'Фиристода шуд',
  arrived: 'Расид',
  delivered: 'Супорида шуд',
  cancelled: 'Бекор',
};
const statusOrder = ['new', 'received', 'shipped', 'arrived', 'delivered', 'cancelled'];

function escapeHtml(value: unknown): string {
  return String(value ?? '').replace(/[&<>"']/g, (char) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  })[char]!);
}
function getToken(key: string): string { return sessionStorage.getItem(key) || ''; }
function clearSession(): void {
  sessionStorage.removeItem(ACCESS_KEY);
  sessionStorage.removeItem(REFRESH_KEY);
  staff = null;
}
function unwrap<T>(body: unknown): T {
  if (body && typeof body === 'object' && 'data' in body) {
    const value = (body as { data: unknown }).data;
    if (value && typeof value === 'object' && 'data' in value) {
      return (value as { data: T }).data;
    }
    return value as T;
  }
  return body as T;
}
async function rawRequest(path: string, init: RequestInit = {}, token = getToken(ACCESS_KEY)) {
  const headers = new Headers(init.headers);
  headers.set('Accept', 'application/json');
  if (init.body) headers.set('Content-Type', 'application/json');
  if (token) headers.set('Authorization', `Bearer ${token}`);
  headers.set('Accept-Language', 'tj');
  return fetch(`${API}${path}`, { ...init, headers });
}
let refreshInFlight: Promise<boolean> | null = null;

function refreshSession(): Promise<boolean> {
  // Refresh tokens rotate on use. Parallel 401 responses must share one
  // refresh request or one request can invalidate the other's token.
  if (refreshInFlight) return refreshInFlight;
  refreshInFlight = (async (): Promise<boolean> => {
    const refreshToken = getToken(REFRESH_KEY);
    if (!refreshToken) return false;
    try {
      const response = await rawRequest('/auth/refresh', {
        method: 'POST', body: JSON.stringify({ refresh_token: refreshToken }),
      }, '');
      if (!response.ok) return false;
      const result = unwrap<{ access_token: string; refresh_token: string }>(await response.json());
      if (!result.access_token || !result.refresh_token) return false;
      sessionStorage.setItem(ACCESS_KEY, result.access_token);
      sessionStorage.setItem(REFRESH_KEY, result.refresh_token);
      return true;
    } catch { return false; }
  })().finally(() => { refreshInFlight = null; });
  return refreshInFlight;
}
async function api<T>(path: string, init: RequestInit = {}, retry = true): Promise<T> {
  let response: Response;
  try { response = await rawRequest(path, init); }
  catch { throw new Error('Пайвастшавӣ ба сервер имкон нашуд. URL-и API ва интернетро санҷед.'); }
  if (response.status === 401 && retry && await refreshSession()) {
    return api<T>(path, init, false);
  }
  const text = await response.text();
  let body: unknown = {};
  try { body = text ? JSON.parse(text) : {}; } catch { body = {}; }
  if (!response.ok) {
    const message = (body as ApiError)?.error?.message || `Хатои сервер (${response.status})`;
    throw new Error(message);
  }
  return unwrap<T>(body);
}
function setNotice(message: string, kind: 'success' | 'error' = 'success'): void {
  notice = message; noticeKind = kind; render();
}
function money(value: string | number): string {
  const number = Number(value);
  return Number.isFinite(number) ? new Intl.NumberFormat('tg-TJ', { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(number) + ' TJS' : String(value);
}
function date(value: string): string {
  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime()) ? '—' : new Intl.DateTimeFormat('tg-TJ', { day: '2-digit', month: 'short', year: 'numeric' }).format(parsed);
}
function initials(name?: string): string {
  return (name || 'YS').trim().split(/\s+/).slice(0, 2).map((part) => part[0] || '').join('').toUpperCase();
}
function statusPill(status: string): string {
  return `<span class="status status-${escapeHtml(status)}"><i></i>${escapeHtml(statusLabels[status] || status)}</span>`;
}

function loginView(): string {
  return `
    <main class="auth-shell">
      <section class="auth-card">
        <div class="brand-mark"><span class="brand-basket">Y</span></div>
        <p class="eyebrow">YОUSHOP · STAFF CONSOLE</p>
        <h1>Хуш омадед</h1>
        <p class="muted auth-copy">Барои идоракунии хизматрасонии YouShop ворид шавед.</p>
        <form id="login-form" class="form-stack">
          <label>Почтаи электронии корӣ
            <input name="email" type="email" placeholder="name@youshop.tj" autocomplete="email" required />
          </label>
          <button class="btn btn-primary" type="submit" ${busy ? 'disabled' : ''}>Гирифтани рамз <span>→</span></button>
        </form>
        <p class="auth-foot">Дастрасӣ танҳо барои кормандони ваколатдор.</p>
        ${notice ? `<div class="notice ${noticeKind}">${escapeHtml(notice)}</div>` : ''}
      </section>
    </main>`;
}
function otpView(email: string): string {
  return `
    <main class="auth-shell">
      <section class="auth-card">
        <div class="brand-mark"><span class="brand-basket">Y</span></div>
        <p class="eyebrow">ТАСДИҚИ ВОРИДШАВӢ</p>
        <h1>Рамзи тасдиқ</h1>
        <p class="muted auth-copy">Рамзи якдафъаина ба <strong>${escapeHtml(email)}</strong> фиристода шуд.</p>
        <form id="otp-form" class="form-stack">
          <input type="hidden" name="email" value="${escapeHtml(email)}" />
          <label>Рамзи 6-рақама
            <input name="code" inputmode="numeric" pattern="[0-9]{6}" maxlength="6" placeholder="••••••" autocomplete="one-time-code" required />
          </label>
          <button class="btn btn-primary" type="submit" ${busy ? 'disabled' : ''}>Ворид шудан <span>→</span></button>
        </form>
        <button class="text-button" data-action="back-login">← Иваз кардани почта</button>
        ${notice ? `<div class="notice ${noticeKind}">${escapeHtml(notice)}</div>` : ''}
      </section>
    </main>`;
}

function shell(content: string): string {
  const nav = [
    ['overview', '▦', 'Шарҳи умумӣ'],
    ['cargo', '⇄', 'Карго'],
    ['tariffs', '⌁', 'Тарифҳо'],
  ];
  return `
    <div class="app-shell">
      <aside class="sidebar">
        <a class="brand" href="#" data-action="page" data-page="overview">
          <span class="brand-mark small"><span class="brand-basket">Y</span></span>
          <span><b>YouShop</b><small>ADMIN PANEL</small></span>
        </a>
        <div class="side-caption">АСОСӢ</div>
        <nav class="side-nav">
          ${nav.map(([page, icon, label]) => `
            <button class="nav-item ${activePage === page ? 'active' : ''}" data-action="page" data-page="${page}">
              <span class="nav-icon">${icon}</span><span>${label}</span>${activePage === page ? '<i></i>' : ''}
            </button>`).join('')}
        </nav>
        <div class="sidebar-bottom">
          <div class="secure-label"><span class="secure-dot"></span> Пайвасти муҳофизатшуда</div>
          <button class="nav-item logout" data-action="logout"><span class="nav-icon">↪</span><span>Баромадан</span></button>
        </div>
      </aside>
      <main class="main-area">
        <header class="topbar">
          <div class="mobile-brand"><span class="brand-mark small"><span class="brand-basket">Y</span></span><b>YouShop</b></div>
          <div class="breadcrumb">Панели идоракунӣ <span>/</span> <b>${activePage === 'overview' ? 'Шарҳи умумӣ' : activePage === 'cargo' ? 'Карго' : 'Тарифҳо'}</b></div>
          <div class="top-user">
            <div class="avatar">${escapeHtml(initials(staff?.full_name))}</div>
            <div class="user-meta"><b>${escapeHtml(staff?.full_name || staff?.email || 'Корманд')}</b><small>${staff?.role === 'admin' ? 'Administrator' : 'Store manager'}</small></div>
            <span class="user-chevron">⌄</span>
          </div>
        </header>
        <section class="page-content">
          ${notice ? `<div class="notice global-notice ${noticeKind}">${escapeHtml(notice)}<button data-action="clear-notice" aria-label="Пӯшидан">×</button></div>` : ''}
          ${content}
        </section>
      </main>
    </div>`;
}

function overviewPage(): string {
  const total = cargoRows.length;
  const pending = cargoRows.filter((x) => x.status === 'new').length;
  const moving = cargoRows.filter((x) => ['received', 'shipped', 'arrived'].includes(x.status)).length;
  const delivered = cargoRows.filter((x) => x.status === 'delivered').length;
  const recent = cargoRows.slice(0, 5);
  return `
    <div class="page-heading">
      <div><p class="eyebrow">ПАНЕЛИ ИДОРАКУНӢ</p><h1>Шарҳи умумӣ</h1><p class="muted">Вазъи хизматрасонии карго ва амалиётҳои охирин.</p></div>
      <button class="btn btn-secondary" data-action="refresh">↻ Навсозӣ</button>
    </div>
    <div class="stat-grid">
      <article class="stat-card"><div class="stat-top"><span>Ҳамаи дархостҳо</span><span class="stat-icon">▦</span></div><strong>${total}</strong><small>Дар рӯйхати боршуда</small></article>
      <article class="stat-card"><div class="stat-top"><span>Интизори қабул</span><span class="stat-icon amber">◷</span></div><strong>${pending}</strong><small>Нав</small></article>
      <article class="stat-card"><div class="stat-top"><span>Дар роҳ</span><span class="stat-icon blue">⇢</span></div><strong>${moving}</strong><small>Қабул, фиристода ё расида</small></article>
      <article class="stat-card"><div class="stat-top"><span>Супоридашуда</span><span class="stat-icon green">✓</span></div><strong>${delivered}</strong><small>Анҷом ёфтааст</small></article>
    </div>
    <section class="panel">
      <div class="panel-heading"><div><h2>Дархостҳои навбат</h2><p class="muted">То 5 дархост аз навбати корӣ</p></div><button class="text-button" data-action="page" data-page="cargo">Ҳамаашро дидан →</button></div>
      ${recent.length ? cargoTable(recent, true) : emptyState('Ҳоло дархости карго нест', 'Пас аз сабти дархости нав он дар ин ҷо пайдо мешавад.')}
    </section>`;
}
function cargoTable(rows: Cargo[], compact = false): string {
  return `
    <div class="table-wrap"><table>
      <thead><tr><th>МАЪЛУМОТ</th><th>МАСИР</th><th>ВАЗН</th><th>АРЗИШ</th><th>ҲОЛАТ</th><th>САНА</th>${compact ? '' : '<th></th>'}</tr></thead>
      <tbody>${rows.map((row) => `
        <tr>
          <td><b>${escapeHtml(row.description)}</b><small class="subline">${escapeHtml(row.track_code || 'Рақами пайгирӣ нест')}</small></td>
          <td><span class="country-tag">${row.destination === 'TJ' ? '🇹🇯 Тоҷикистон' : '🇷🇺 Россия'}</span></td>
          <td>${row.weight_kg ? `${row.weight_kg} кг` : '—'}</td>
          <td class="amount">${money(row.cost)}</td>
          <td>${statusPill(row.status)}</td>
          <td>${date(row.created_at)}</td>
          ${compact ? '' : `<td><button class="icon-button" title="Таҳрир" data-action="edit-cargo" data-id="${escapeHtml(row.id)}">↗</button></td>`}
        </tr>`).join('')}</tbody>
    </table></div>`;
}
function emptyState(title: string, description: string): string {
  return `<div class="empty-state"><div class="empty-icon">⌁</div><b>${title}</b><p>${description}</p></div>`;
}
function cargoPage(): string {
  const filtered = cargoRows.filter((row) => {
    const text = `${row.description} ${row.track_code || ''} ${row.id}`.toLowerCase();
    return (!statusFilter || row.status === statusFilter) && (!searchTerm || text.includes(searchTerm.toLowerCase()));
  });
  return `
    <div class="page-heading">
      <div><p class="eyebrow">АМАЛИЁТҲО</p><h1>Идоракунии карго</h1><p class="muted">Қабули бастаҳо, вазнкунӣ ва пайгирии интиқол аз Чин.</p></div>
      <button class="btn btn-secondary" data-action="refresh">↻ Навсозӣ</button>
    </div>
    <section class="panel">
      <div class="toolbar">
        <div class="search-box"><span>⌕</span><input id="cargo-search" value="${escapeHtml(searchTerm)}" placeholder="Ҷустуҷӯи тавсиф ё трек-код..." /></div>
        <select id="status-filter" aria-label="Филтр аз рӯи ҳолат">
          <option value="">Ҳамаи ҳолатҳо</option>
          ${statusOrder.map((s) => `<option value="${s}" ${statusFilter === s ? 'selected' : ''}>${statusLabels[s]}</option>`).join('')}
        </select>
        <span class="result-count">${filtered.length} натиҷа</span>
      </div>
      ${filtered.length ? cargoTable(filtered) : emptyState('Натиҷа ёфт нашуд', 'Филтр ё калимаи ҷустуҷӯро тағйир диҳед.')}
    </section>
    <div id="edit-slot"></div>`;
}
function tariffCard(code: string, title: string): string {
  const tariff = tariffs.find((item) => item.destination === code);
  return `
    <form class="panel tariff-card" data-form="tariff" data-destination="${code}">
      <div class="tariff-title"><div class="country-flag">${code === 'TJ' ? '🇹🇯' : '🇷🇺'}</div><div><h2>${title}</h2><p class="muted">Самти интиқол · ${code}</p></div><span class="tariff-state ${tariff?.is_active ? 'enabled' : ''}">${tariff?.is_active ? 'Фаъол' : 'Ғайрифаъол'}</span></div>
      <div class="form-grid">
        <label>Нарх барои 1 кг (TJS)<input name="rate_per_kg" type="number" min="0" step="0.01" value="${escapeHtml(tariff?.rate_per_kg || '')}" placeholder="0.00" required /></label>
        <label>Телефони тамос<input name="contact_phone" value="${escapeHtml(tariff?.contact_phone || '')}" placeholder="+992 ..." /></label>
        <label class="full">Суроғаи анбор дар Чин<textarea name="warehouse_address" rows="3" placeholder="Суроғаи пурраи анбор..." required>${escapeHtml(tariff?.warehouse_address || '')}</textarea></label>
        <label>Муҳлати ҳадди ақал (рӯз)<input name="estimated_days_min" type="number" min="1" value="${tariff?.estimated_days_min ?? ''}" placeholder="10" /></label>
        <label>Муҳлати ҳадди аксар (рӯз)<input name="estimated_days_max" type="number" min="1" value="${tariff?.estimated_days_max ?? ''}" placeholder="20" /></label>
      </div>
      <label class="toggle-row"><span><b>Фаъол кардани ин самт</b><small>Танҳо баъди пур кардани нарх ва суроға фаъол кунед.</small></span><input name="is_active" type="checkbox"  ${tariff?.is_active ? 'checked' : ''} /></label>
      <div class="panel-actions"><button class="btn btn-primary" type="submit">Захира кардани тариф <span>→</span></button></div>
    </form>`;
}
function tariffsPage(): string {
  return `
    <div class="page-heading">
      <div><p class="eyebrow">ТАНЗИМОТИ ХИЗМАТРАСОНӢ</p><h1>Тарифҳои карго</h1><p class="muted">Нарх, суроғаи анбор ва муҳлати интиқол барои ҳар самт.</p></div>
      <button class="btn btn-secondary" data-action="refresh">↻ Навсозӣ</button>
    </div>
    <div class="info-banner"><span>ⓘ</span><p>Нархи ниҳоии баста дар сервер аз рӯи вазни ченшуда × тариф ҳисоб мешавад. Дар ин панел арзиши фармоиш дастӣ тағйир дода намешавад.</p></div>
    <div class="tariff-grid">
      ${tariffCard('TJ', 'Тоҷикистон')}
      ${tariffCard('RU', 'Россия')}
    </div>`;
}

function render(): void {
  if (!getToken(ACCESS_KEY) || !staff) {
    const otpEmail = sessionStorage.getItem('youshop_admin_otp_email');
    root.innerHTML = otpEmail ? otpView(otpEmail) : loginView();
    return;
  }
  const content = activePage === 'cargo' ? cargoPage() : activePage === 'tariffs' ? tariffsPage() : overviewPage();
  root.innerHTML = shell(content);
}
async function loadData(): Promise<void> {
  const [cargoResult, tariffResult] = await Promise.all([
    api<Cargo[]>('/admin/cargo?limit=100&offset=0'),
    api<Tariff[]>('/admin/cargo/tariffs'),
  ]);
  cargoRows = Array.isArray(cargoResult) ? cargoResult : [];
  tariffs = Array.isArray(tariffResult) ? tariffResult : [];
}
async function boot(): Promise<void> {
  if (!getToken(ACCESS_KEY)) { render(); return; }
  try {
    const profile = await api<Staff>('/profile');
    if (!['admin', 'store_manager'].includes(profile.role)) {
      clearSession();
      sessionStorage.removeItem('youshop_admin_otp_email');
      setNotice('Ин ҳисоб ҳуқуқи дастрасӣ ба панели кормандонро надорад.', 'error');
      return;
    }
    staff = profile;
    await loadData();
    render();
  } catch (error) {
    clearSession();
    setNotice(error instanceof Error ? error.message : 'Сессияро тасдиқ кардан нашуд.', 'error');
  }
}

root.addEventListener('submit', async (event) => {
  const form = event.target;
  if (!(form instanceof HTMLFormElement)) return;
  event.preventDefault();
  const data = new FormData(form);
  if (form.id === 'login-form') {
    const email = String(data.get('email') || '').trim();
    if (!email) return;
    busy = true; render();
    try {
      await api('/auth/send-otp', { method: 'POST', body: JSON.stringify({ email }) });
      sessionStorage.setItem('youshop_admin_otp_email', email);
      notice = 'Рамзи тасдиқ фиристода шуд.'; noticeKind = 'success';
      render();
    } catch (error) { notice = error instanceof Error ? error.message : 'Хатои воридшавӣ'; noticeKind = 'error'; render(); }
    finally { busy = false; render(); }
    return;
  }
  if (form.id === 'otp-form') {
    const email = String(data.get('email') || '');
    const code = String(data.get('code') || '').trim();
    busy = true; render();
    try {
      const session = await api<{ access_token: string; refresh_token: string; user: Staff }>('/auth/verify-otp', {
        method: 'POST', body: JSON.stringify({ email, code }),
      }, false);
      sessionStorage.setItem(ACCESS_KEY, session.access_token);
      sessionStorage.setItem(REFRESH_KEY, session.refresh_token);
      sessionStorage.removeItem('youshop_admin_otp_email');
      await boot();
    } catch (error) { notice = error instanceof Error ? error.message : 'Рамз нодуруст аст'; noticeKind = 'error'; render(); }
    finally { busy = false; render(); }
    return;
  }
  if (form.dataset.form === 'tariff') {
    const destination = form.dataset.destination!;
    const min = String(data.get('estimated_days_min') || '');
    const max = String(data.get('estimated_days_max') || '');
    const payload = {
      rate_per_kg: String(data.get('rate_per_kg') || '0'),
      warehouse_address: String(data.get('warehouse_address') || '').trim(),
      contact_phone: String(data.get('contact_phone') || '').trim(),
      estimated_days_min: min ? Number(min) : null,
      estimated_days_max: max ? Number(max) : null,
      is_active: data.get('is_active') === 'on',
    };
    if (payload.estimated_days_min && payload.estimated_days_max && payload.estimated_days_min > payload.estimated_days_max) {
      setNotice('Муҳлати ҳадди ақал аз ҳадди аксар зиёд буда наметавонад.', 'error'); return;
    }
    busy = true;
    const button = form.querySelector<HTMLButtonElement>('button[type="submit"]');
    if (button) { button.disabled = true; button.textContent = 'Сабт шуда истодааст…'; }
    try {
      await api(`/admin/cargo/tariffs/${destination}`, { method: 'PUT', body: JSON.stringify(payload) });
      await loadData();
      setNotice(`Тарифи ${destination} бомуваффақият захира шуд.`);
    } catch (error) { setNotice(error instanceof Error ? error.message : 'Тариф захира нашуд.', 'error'); }
    finally { busy = false; }
  }
  if (form.dataset.form === 'cargo-edit') {
    const id = form.dataset.id!;
    const weight = String(data.get('weight_kg') || '');
    const patch = {
      track_code: String(data.get('track_code') || '').trim() || null,
      weight_kg: weight === '' ? null : Number(weight),
      status: String(data.get('status') || ''),
      note: String(data.get('note') || '').trim() || null,
    };
    try {
      await api(`/admin/cargo/${id}`, { method: 'PATCH', body: JSON.stringify(patch) });
      await loadData();
      setNotice('Маълумоти баста нав карда шуд.');
      activePage = 'cargo'; render();
    } catch (error) { setNotice(error instanceof Error ? error.message : 'Навсозӣ нашуд.', 'error'); }
  }
});

root.addEventListener('click', async (event) => {
  const target = (event.target as HTMLElement).closest<HTMLElement>('[data-action]');
  if (!target) return;
  const action = target.dataset.action;
  if (action === 'page') {
    activePage = target.dataset.page || 'overview'; notice = ''; render();
  }
  if (action === 'back-login') {
    sessionStorage.removeItem('youshop_admin_otp_email'); notice = ''; render();
  }
  if (action === 'clear-notice') { notice = ''; render(); }
  if (action === 'refresh') {
    target.classList.add('spinning');
    try { await loadData(); notice = 'Маълумот нав карда шуд.'; noticeKind = 'success'; }
    catch (error) { notice = error instanceof Error ? error.message : 'Навсозӣ нашуд.'; noticeKind = 'error'; }
    render();
  }
  if (action === 'edit-cargo') {
    const row = cargoRows.find((item) => item.id === target.dataset.id);
    const slot = document.querySelector<HTMLDivElement>('#edit-slot');
    if (!row || !slot) { activePage = 'cargo'; render(); return; }
    slot.innerHTML = `
      <div class="modal-backdrop" data-action="close-edit">
        <form class="edit-modal" data-form="cargo-edit" data-id="${escapeHtml(row.id)}">
          <div class="panel-heading"><div><p class="eyebrow">ТАҲРИРИ БАСТА</p><h2>${escapeHtml(row.description)}</h2></div><button type="button" class="icon-button" data-action="close-edit">×</button></div>
          <div class="form-grid">
            <label>Рақами пайгирӣ<input name="track_code" value="${escapeHtml(row.track_code || '')}" /></label>
            <label>Вазни ченшуда (кг)<input name="weight_kg" type="number" min="0" step="0.001" value="${row.weight_kg || ''}" placeholder="0.000" /></label>
            <label class="full">Ҳолати баста<select name="status">${statusOrder.map((s) => `<option value="${s}" ${row.status === s ? 'selected' : ''}>${statusLabels[s]}</option>`).join('')}</select></label>
            <label class="full">Шарҳи корманд<textarea name="note" rows="3">${escapeHtml(row.note || '')}</textarea></label>
          </div>
          <div class="info-banner"><span>ⓘ</span><p>Арзиши баста аз рӯи вазни нав ва тарифи ҷорӣ дар сервер ҳисоб мешавад.</p></div>
          <div class="panel-actions"><button type="button" class="btn btn-secondary" data-action="close-edit">Бекор кардан</button><button type="submit" class="btn btn-primary">Захира кардан →</button></div>
        </form>
      </div>`;
  }
  if (action === 'close-edit') {
    if (target.classList.contains('modal-backdrop') && event.target !== target) return;
    document.querySelector('#edit-slot')?.replaceChildren();
  }
  if (action === 'logout') {
    const refresh = getToken(REFRESH_KEY);
    try { if (refresh) await api('/auth/logout', { method: 'POST', body: JSON.stringify({ refresh_token: refresh }) }, false); } catch { /* local sign-out still proceeds */ }
    clearSession(); notice = ''; render();
  }
});
root.addEventListener('input', (event) => {
  const target = event.target;
  if (target instanceof HTMLInputElement && target.id === 'cargo-search') {
    searchTerm = target.value;
    const cursor = target.selectionStart ?? target.value.length;
    const page = document.querySelector('.page-content');
    if (page && activePage === 'cargo') {
      const next = cargoPage();
      const panel = page.querySelector('.panel');
      if (panel) {
        const temp = document.createElement('div'); temp.innerHTML = next;
        const newPanel = temp.querySelector('.panel');
        if (newPanel) panel.replaceWith(newPanel);
      }
      const input = document.querySelector<HTMLInputElement>('#cargo-search');
      input?.focus(); input?.setSelectionRange(cursor, cursor);
    }
  }
});
root.addEventListener('change', (event) => {
  const target = event.target;
  if (target instanceof HTMLSelectElement && target.id === 'status-filter') {
    statusFilter = target.value; render();
  }
});

render();
void boot();
