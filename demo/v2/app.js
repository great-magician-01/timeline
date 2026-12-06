/* 应用外壳、路由、交互与浮层 */
const state = {
  route: '/',
  role: 'admin', // admin | user | guest
  viewport: 'desktop', // desktop | mobile
  pageState: 'normal', // normal | loading | empty | error
  theme: 'light',
  sideOpen: false,
  filter: 'all',
  posts: {},
  feedOrder: [],
  extra: {},
  comments: {},
  composeOpen: false,
  draft: '',
  visibility: 'public',
  more: {},
  loadingMore: null,
  pop: null,
  follows: {},
  searchQ: '',
  searchTab: 'posts',
  historySel: 3,
  editorDraft: '',
  showSchedule: false,
  commentDraft: '',
  replyTo: null,
  bookmarkFolder: '',
  driveQ: '',
  driveKind: '',
  fileView: 'grid',
  selectedFiles: [],
  requestTab: 'incoming',
  requests: null,
  notifFilter: 'all',
  notifUnread: [],
  threads: {},
  convUnread: {},
  groupThreads: {},
  groupUnread: {},
  threadDraft: '',
  newMsg: null,
  scrollBottom: false,
  profileTab: 'posts',
  drafts: [],
  scheduled: [],
  files: [],
  admin: null,
  groups: [],
  conversations: [],
  form: {},
  dirty: {},
  saving: null,
  switches: {},
  selected: {},
  tableIds: {},
  drawer: null,
  dialog: null,
  dialogBusy: false,
  menu: null,
  sheet: false,
  shortcuts: false,
  loginError: '',
  repostDraft: '',
};
let uid = 100;
let lastRoute = null;
let searchTimer = null;
let liveTimer = null;
let lastTrigger = null;

const THEMES = [
  ['light', '浅色', '#f6f7f8', '#2b63f2'],
  ['dark', '深色', '#0d1117', '#4493f8'],
  ['eva-01', 'EVA 初号机', '#131019', '#8b63e8'],
  ['eva-rei', 'EVA 凌波丽', '#eef3f7', '#4d7fa3'],
  ['eva-asuka', 'EVA 明日香', '#faf4ee', '#d8433c'],
];

function initState() {
  DATA.posts.forEach((p) => { state.posts[p.id] = JSON.parse(JSON.stringify(p)); });
  state.feedOrder = ['p2', 'p1', 'p7', 'p3', 'p4', 'p5', 'p6', 'p8'];
  state.comments = JSON.parse(JSON.stringify(DATA.comments));
  state.requests = JSON.parse(JSON.stringify(DATA.followRequests));
  state.drafts = JSON.parse(JSON.stringify(DATA.drafts));
  state.scheduled = JSON.parse(JSON.stringify(DATA.scheduled));
  state.files = JSON.parse(JSON.stringify(DATA.files));
  state.admin = JSON.parse(JSON.stringify(DATA.admin));
  state.groups = JSON.parse(JSON.stringify(DATA.groups));
  state.conversations = JSON.parse(JSON.stringify(DATA.conversations));
  state.notifUnread = DATA.notifications.filter((n) => n.unread).map((n) => n.id);
  state.conversations.forEach((c) => { state.threads[c.id] = JSON.parse(JSON.stringify(c.messages)); });
  state.convUnread = { m1: 2 };
  state.groups.forEach((g) => { state.groupThreads[g.id] = JSON.parse(JSON.stringify(g.messages)); });
  state.groupUnread = { g1: 1 };
  state.follows = { shenzhiyao: true, luli: true, linwan: true, observer: false, chenyu: false };
  state.switches = { aiPost: true, aiReply: true, aiLike: false, aiRepost: false, aiFollow: false, aiSearch: true, regOpen: true, aiGlobal: true };
  state.form = { nickname: '周与白', bio: DATA.users.zhouyubai.bio, scheduleAt: '2026-12-12T09:00' };
  state.editorDraft = '这是一份草稿示例：首次输入后会自动创建草稿，之后每 20 秒自动保存一次。\n\n支持加粗、#话题# 与 @提及。';
}

const dmUnread = () => Object.values(state.convUnread).reduce((a, b) => a + b, 0);
const groupUnreadTotal = () => Object.values(state.groupUnread).reduce((a, b) => a + b, 0);
const stripHtml = (s) => String(s || '').replace(/<[^>]+>/g, '');
const isActive = (path) => {
  if (path === '/') return state.route === '/';
  if (path === '/users/zhouyubai') return state.route === '/users/zhouyubai';
  return state.route === path || state.route.indexOf(path + '/') === 0;
};

/* ---------- 外壳 ---------- */
function navGroups() {
  const me = state.role !== 'guest';
  const groups = [{ label: '浏览', items: [['/', '首页', 'home', 0]] }];
  if (me) {
    groups[0].items.push(['/following', '关注', 'users', 0], ['/notifications', '通知', 'bell', state.notifUnread.length], ['/messages', '私信', 'message', dmUnread()], ['/groups', '群聊', 'users', groupUnreadTotal()]);
    groups.push({ label: '创作', items: [['/compose', '发布', 'pencil', 0], ['/drafts', '草稿', 'file-text', state.drafts.length, 'muted'], ['/scheduled', '定时发布', 'calendar', state.scheduled.length, 'muted']] });
    groups.push({ label: '我的', items: [['/bookmarks', '我的收藏', 'bookmark', 0], ['/drive', '我的网盘', 'folder', 0], ['/follow-requests', '关注申请', 'user-plus', state.requests.incoming.length], ['/users/zhouyubai', '我的主页', 'user', 0]] });
    if (state.role === 'admin') groups.push({ label: '管理', items: [['/admin/overview', '管理后台', 'shield', 0]] });
  }
  return groups;
}
function navItem(it) {
  return '<a class="nav-item' + (isActive(it[0]) ? ' is-active' : '') + '" href="#' + it[0] + '" title="' + it[1] + '">' + icon(it[2], 20) + '<span>' + it[1] + '</span>' + (it[3] ? (it[4] === 'muted' ? '<span class="nav-count">' + it[3] + '</span>' : '<span class="nav-badge">' + (it[3] > 99 ? '99+' : it[3]) + '</span>') : '') + '</a>';
}
function sidebar() {
  const me = state.role !== 'guest';
  const u = U('zhouyubai');
  const adminRoute = state.route.indexOf('/admin') === 0;
  const account = me
    ? '<div class="account"><a href="#/users/zhouyubai" style="display:flex;align-items:center;gap:10px;min-width:0;flex:1;color:inherit">' + avatar(u, 'sm') + '<span class="account-text"><span class="account-name">' + esc(uname(u)) + '</span><span class="account-handle">@' + u.username + '</span></span></a><a class="icon-btn' + (state.route.indexOf('/settings') === 0 ? ' is-active' : '') + '" href="#/settings/profile" title="设置" aria-label="设置">' + icon('sliders', 18) + '</a></div>'
    : '<div class="account"><span class="account-text"><span class="account-handle">浏览公开内容无需登录</span></span>' + btn({ label: '登录', variant: 'primary', size: 'sm', href: '#/login' }) + '</div>';
  return '<aside class="side"><div class="brand"><a href="#/" aria-label="时间线首页" style="display:flex;align-items:center;gap:10px;min-width:0">' + brandMark(30) + '<span class="brand-name">时间线</span></a>' +
    (adminRoute ? iconBtn('menu', '展开或收起导航', 'side-toggle', '', 'side-rail-toggle') : iconBtn('palette', '切换主题', 'theme-menu')) + '</div>' +
    '<a class="side-search" href="#/search">' + icon('search', 16) + '<span>搜索</span><kbd class="kbd">/</kbd></a>' +
    '<nav class="nav" aria-label="主导航">' + navGroups().map((g) => '<div class="nav-group"><p class="nav-label">' + g.label + '</p>' + g.items.map(navItem).join('') + '</div>').join('') + '</nav>' + account + '</aside>';
}
function mobileTop() {
  const me = state.role !== 'guest';
  return '<header class="m-top"><a href="#/" style="display:flex;align-items:center;gap:8px;color:inherit">' + brandMark(26) + '<span class="brand-name">时间线</span></a><span class="spacer"></span>' +
    iconBtn('search', '搜索', 'go', '/search') + iconBtn('palette', '切换主题', 'theme-menu') +
    (me ? '<button type="button" class="icon-btn" data-action="me-sheet" aria-label="我的">' + avatar(U('zhouyubai'), 'sm') + '</button>' : btn({ label: '登录', variant: 'primary', size: 'sm', href: '#/login' })) + '</header>';
}
function mobileTabs() {
  const me = state.role !== 'guest';
  const items = me
    ? [['/', '首页', 'home', 0], ['/search', '搜索', 'search', 0], ['/notifications', '通知', 'bell', state.notifUnread.length], ['/messages', '私信', 'message', dmUnread()], ['#', '我的', 'user', 0]]
    : [['/', '首页', 'home', 0], ['/search', '搜索', 'search', 0], ['/login', '登录', 'user', 0]];
  return '<nav class="m-tabs" aria-label="底部导航">' + items.map((it) => {
    const mine = it[0] === '#';
    const active = mine ? state.route.indexOf('/users/zhouyubai') === 0 || state.route.indexOf('/settings') === 0 || state.route.indexOf('/drive') === 0 || state.route.indexOf('/bookmarks') === 0 : isActive(it[0]);
    return '<a class="m-tab' + (active ? ' is-active' : '') + '" href="#' + (mine ? '/users/zhouyubai' : it[0]) + '"' + (mine ? ' data-action="me-sheet"' : '') + '>' + icon(it[2], 22) + '<span>' + it[1] + '</span>' + (it[3] ? '<span class="m-tab-badge">' + it[3] + '</span>' : '') + '</a>';
  }).join('') + '</nav>';
}
function renderPage() {
  const r = ROUTES[state.route] || ROUTES['/404'];
  const enter = state.route !== lastRoute;
  lastRoute = state.route;
  const body = state.pageState === 'normal' ? r.render() : stateView(r.kind, state.pageState);
  return '<div class="page col-' + r.col + (enter ? ' is-enter' : '') + '">' + body + '</div>';
}
function render() {
  const app = document.getElementById('app');
  const stage = document.getElementById('stage');
  const r = ROUTES[state.route] || ROUTES['/404'];
  const adminRoute = state.route.indexOf('/admin') === 0;
  const me = state.role !== 'guest';
  const activeEl = document.activeElement;
  const focusModel = activeEl && activeEl.dataset ? activeEl.dataset.model : null;
  const caret = focusModel && activeEl.setSelectionRange && activeEl.type !== 'number' ? activeEl.selectionStart : null;
  // 复选框在重绘后恢复焦点，保证键盘可以连续勾选
  const focusCheck = activeEl && activeEl.type === 'checkbox' && activeEl.dataset.action ? activeEl.dataset.action + '|' + activeEl.dataset.id : null;
  stage.dataset.viewport = state.viewport;
  stage.dataset.page = r.kind;
  stage.dataset.admin = adminRoute ? '1' : '';
  app.innerHTML = mobileTop() + '<div class="shell' + (adminRoute ? ' is-admin' : '') + (state.sideOpen ? ' is-side-open' : '') + '">' + sidebar() + '<main class="main">' + renderPage() + '</main></div>' + mobileTabs() +
    (me ? '<a class="fab" href="#/compose" aria-label="发布">' + icon('pencil', 22) + '</a>' : '');
  renderToolbar();
  renderMenus();
  renderDialogs();
  if (focusModel) {
    const el = app.querySelector('[data-model="' + focusModel + '"]');
    if (el) {
      el.focus();
      if (caret != null) { try { el.setSelectionRange(caret, caret); } catch (err) { /* 非文本控件 */ } }
    }
  }
  if (focusCheck) {
    const parts = focusCheck.split('|');
    const el = app.querySelector('[data-action="' + parts[0] + '"][data-id="' + parts[1] + '"]');
    if (el) el.focus();
  }
  if (r.kind === 'thread' && state.scrollBottom) { state.scrollBottom = false; scrollThreadBottom(); }
}
function scrollThreadBottom() {
  const el = document.getElementById('thread-body');
  if (el) el.scrollTop = el.scrollHeight;
}

/* ---------- 原型控制条 ---------- */
function renderToolbar() {
  const bar = document.getElementById('pt-bar');
  const groups = ROUTE_GROUPS.map((g) => '<optgroup label="' + g + '">' + Object.values(ROUTES).filter((r) => r.group === g).map((r) => '<option value="' + r.path + '"' + (r.path === state.route ? ' selected' : '') + '>' + esc(r.title) + ' · ' + r.path + '</option>').join('') + '</optgroup>').join('');
  const segHtml = (action, items, current) => '<span class="pt-seg">' + items.map((s) => '<button type="button" data-action="' + action + '" data-id="' + s[0] + '"' + (s[0] === current ? ' class="is-active"' : '') + '>' + s[1] + '</button>').join('') + '</span>';
  bar.innerHTML = '<span class="pt-title">Timeline 前端优化设计稿<span class="pt-tag">v2 提案</span></span>' +
    '<span class="pt-group"><span class="pt-label">页面</span><select class="pt-select" data-action="pt-route" aria-label="选择页面">' + groups + '</select></span>' +
    '<span class="pt-group"><span class="pt-label">状态</span>' + segHtml('pt-state', [['normal', '正常'], ['loading', '加载'], ['empty', '空'], ['error', '错误']], state.pageState) + '</span>' +
    '<span class="pt-group"><span class="pt-label">视口</span>' + segHtml('pt-viewport', [['desktop', '桌面'], ['mobile', '手机 390']], state.viewport) + '</span>' +
    '<span class="pt-group"><span class="pt-label">身份</span>' + segHtml('pt-role', [['admin', '管理员'], ['user', '用户'], ['guest', '游客']], state.role) + '</span>' +
    '<span class="pt-group"><span class="pt-label">主题</span><select class="pt-select" data-action="pt-theme" aria-label="选择主题">' + THEMES.map((t) => '<option value="' + t[0] + '"' + (t[0] === state.theme ? ' selected' : '') + '>' + t[1] + '</option>').join('') + '</select></span>' +
    '<span class="pt-group"><span class="pt-label">演示</span><button type="button" class="pt-btn" data-action="toast-demo">Toast</button><button type="button" class="pt-btn" data-action="confirm-demo">确认框</button><button type="button" class="pt-btn" data-action="new-msg">新消息</button><button type="button" class="pt-btn" data-action="shortcuts">快捷键</button></span>' +
    '<span class="pt-spacer"></span><a class="pt-btn" href="README.md" target="_blank" rel="noopener" style="text-decoration:none;display:inline-flex;align-items:center">设计说明</a>';
}

/* ---------- 浮层：菜单、对话框、面板、抽屉、Toast ---------- */
function menuHtml() {
  const m = state.menu;
  if (!m) return '';
  return '<div class="menu" role="menu" style="left:' + m.x + 'px;top:' + m.y + 'px" data-stop="1">' + m.items.map((it) => {
    if (it.sep) return '<div class="menu-sep"></div>';
    const dots = it.dot ? '<span class="theme-dots"><i style="background:' + it.dot.split('|')[0] + '"></i><i style="background:' + it.dot.split('|')[1] + '"></i></span>' : it.icon ? icon(it.icon, 16) : '';
    return '<button type="button" role="menuitem" class="menu-item' + (it.danger ? ' is-danger' : '') + (it.selected ? ' is-selected' : '') + '" data-action="menu-item" data-id="' + it.id + '">' + dots + '<span>' + esc(it.text) + '</span>' + (it.selected ? icon('check', 15, 'spacer') : '') + '</button>';
  }).join('') + '</div>';
}
function renderMenus() {
  document.getElementById('ov-menus').innerHTML = menuHtml();
}
function showMenu(trigger, items) {
  const host = document.getElementById('ov-menus');
  const r = trigger.getBoundingClientRect();
  const h = host.getBoundingClientRect();
  const width = 204;
  let x = r.right - h.left - width;
  if (x < 8) x = 8;
  let y = r.bottom - h.top + 6;
  const est = items.length * 38 + 16;
  if (y + est > h.height - 8 && r.top - h.top - est > 8) y = r.top - h.top - est - 6;
  state.menu = { items: items, x: Math.round(x), y: Math.round(y) };
  renderMenus();
}
function closeMenu() {
  if (!state.menu) return;
  state.menu = null;
  renderMenus();
}
function dialogHtml() {
  const d = state.dialog;
  if (!d) return '';
  const body = typeof d.body === 'function' ? d.body() : d.body || '';
  return '<div class="scrim" data-action="dialog-close"><div class="dialog' + (d.danger ? ' is-danger' : '') + (d.icon ? ' has-icon' : '') + (d.large ? ' dialog-lg' : '') + '" role="alertdialog" aria-modal="true" aria-label="' + esc(d.title) + '" data-stop="1">' +
    '<div class="dialog-head">' + (d.icon ? '<span class="dialog-icon">' + icon(d.icon, 20) + '</span>' : '') + '<div class="dialog-title-wrap"><h2 class="dialog-title">' + esc(d.title) + '</h2>' + (d.sub ? '<p class="dialog-sub">' + esc(d.sub) + '</p>' : '') + '</div>' + iconBtn('x', '关闭', 'dialog-close', '', 'icon-btn-sm') + '</div>' +
    (body ? '<div class="dialog-body">' + body + '</div>' : '') +
    '<div class="dialog-foot">' + (d.extra || '') + btn({ label: d.cancelText || '取消', variant: 'ghost', action: 'dialog-cancel' }) + btn({ label: d.confirmText || '确认', variant: d.danger ? 'danger-solid' : 'primary', action: 'dialog-confirm', loading: state.dialogBusy }) + '</div></div></div>';
}
function openDialog(o) {
  lastTrigger = document.activeElement;
  state.dialog = o;
  state.dialogBusy = false;
  renderDialogs();
  const el = document.querySelector('#ov-dialogs .dialog [data-action="dialog-confirm"]');
  if (el) el.focus();
}
function closeDialog() {
  const d = state.dialog;
  state.dialog = null;
  state.dialogBusy = false;
  renderDialogs();
  if (lastTrigger && lastTrigger.focus) lastTrigger.focus();
  if (d && d.onCancel) d.onCancel();
}
function meSheetHtml() {
  if (!state.sheet) return '';
  const u = U('zhouyubai');
  const items = [['群聊', 'users', '/groups'], ['我的收藏', 'bookmark', '/bookmarks'], ['我的网盘', 'folder', '/drive'], ['草稿', 'file-text', '/drafts'], ['定时发布', 'calendar', '/scheduled'], ['关注申请', 'user-plus', '/follow-requests'], ['设置', 'sliders', '/settings/profile']];
  if (state.role === 'admin') items.push(['管理后台', 'shield', '/admin/overview']);
  return '<div class="scrim" data-action="sheet-close" style="place-items:end stretch"><div class="sheet" role="dialog" aria-modal="true" aria-label="我的" data-stop="1"><div class="sheet-grab"></div><div class="sheet-head">' + avatar(u, 'md') +
    '<span class="row-main"><span class="row-title">' + esc(uname(u)) + '</span><span class="row-sub">@' + u.username + '</span></span>' + btn({ label: '我的主页', variant: 'secondary', size: 'sm', href: '#/users/zhouyubai', action: 'sheet-nav', id: '/users/zhouyubai' }) + '</div>' +
    '<div class="sheet-body"><div class="sheet-grid">' + items.map((it) => '<a class="sheet-item" href="#' + it[2] + '" data-action="sheet-nav" data-id="' + it[2] + '"><span class="ic-tile">' + icon(it[1], 20) + '</span>' + it[0] + '</a>').join('') + '</div></div></div></div>';
}
function shortcutsHtml() {
  if (!state.shortcuts) return '';
  const rows = [['/', '聚焦搜索'], ['n', '发布新内容'], ['Esc', '关闭菜单、弹窗、面板或抽屉'], ['Ctrl / ⌘ + Enter', '发送评论'], ['Enter', '发送私信（Shift + Enter 换行）'], ['?', '打开快捷键面板']];
  return '<div class="scrim" data-action="shortcuts-close"><div class="dialog" role="dialog" aria-modal="true" aria-label="快捷键" data-stop="1"><div class="dialog-head"><div class="dialog-title-wrap"><h2 class="dialog-title">快捷键</h2><p class="dialog-sub">在输入框外生效</p></div>' + iconBtn('x', '关闭', 'shortcuts-close', '', 'icon-btn-sm') + '</div><div class="dialog-body"><div class="shortcuts">' + rows.map((r) => '<kbd class="kbd">' + r[0] + '</kbd><span>' + r[1] + '</span>').join('') + '</div></div></div></div>';
}
function renderDialogs() {
  document.getElementById('ov-dialogs').innerHTML = dialogHtml() + meSheetHtml() + drawerHtml() + shortcutsHtml();
}
function toast(o) {
  let host = document.querySelector('#ov-toasts .toast-host');
  if (!host) {
    host = document.createElement('div');
    host.className = 'toast-host';
    document.getElementById('ov-toasts').appendChild(host);
  }
  const el = document.createElement('div');
  const kind = o.kind || 'info';
  el.className = 'toast is-' + kind;
  el.setAttribute('role', 'status');
  // 同一操作的新提示替换旧提示，避免连续操作时旧动作仍然可点
  if (o.key) {
    const old = host.querySelector('[data-key="' + o.key + '"]');
    if (old) old.remove();
    el.dataset.key = o.key;
  }
  const ic = { success: 'check-circle', error: 'alert', warning: 'alert', info: 'info' }[kind];
  el.innerHTML = icon(ic, 18, 'toast-icon') + '<div class="toast-text"><p class="toast-title">' + esc(o.title) + '</p>' + (o.desc ? '<p class="toast-desc">' + esc(o.desc) + '</p>' : '') + '</div>' +
    (o.action ? '<button type="button" class="toast-action">' + esc(o.action) + '</button>' : '') + '<button type="button" class="icon-btn icon-btn-sm toast-close" aria-label="关闭">' + icon('x', 15) + '</button>';
  host.appendChild(el);
  let timer = setTimeout(dismiss, o.duration || 3600);
  function dismiss() {
    clearTimeout(timer);
    el.classList.add('is-out');
    setTimeout(() => el.remove(), 170);
  }
  el.addEventListener('mouseenter', () => clearTimeout(timer));
  el.addEventListener('mouseleave', () => { timer = setTimeout(dismiss, 1600); });
  el.querySelector('.toast-close').addEventListener('click', dismiss);
  if (o.action) el.querySelector('.toast-action').addEventListener('click', () => { dismiss(); if (o.onAction) o.onAction(); });
  while (host.children.length > 4) host.firstElementChild.remove();
}

/* ---------- 路由 ---------- */
function go(path) {
  let current = '';
  try { current = decodeURIComponent(location.hash); } catch (err) { current = location.hash; }
  if (current === '#' + path) onRoute();
  else location.hash = path;
}
function onRoute() {
  const raw = location.hash.replace(/^#/, '') || '/';
  try { state.route = decodeURIComponent(raw); } catch (err) { state.route = raw; }
  state.menu = null;
  state.sheet = false;
  state.scrollBottom = true;
  document.getElementById('app').scrollTop = 0;
  render();
}
function setTheme(id) {
  state.theme = id;
  document.documentElement.dataset.theme = id;
  render();
}
function requireLogin(what) {
  if (state.role !== 'guest') return true;
  toast({ kind: 'info', title: '登录后可以' + what, action: '去登录', onAction: () => go('/login') });
  return false;
}
function findComment(id) {
  for (const pid of Object.keys(state.comments)) {
    for (const c of state.comments[pid]) {
      if (c.id === id) return c;
      const r = (c.replies || []).find((x) => x.id === id);
      if (r) return r;
    }
  }
  return null;
}
function removePost(id) {
  delete state.posts[id];
  state.feedOrder = state.feedOrder.filter((x) => x !== id && getPost(x).repostOf !== id);
}
function setDirty(form) {
  if (state.dirty[form]) return;
  state.dirty[form] = true;
  document.querySelectorAll('.form-actions .status').forEach((el) => { el.classList.add('is-dirty'); el.textContent = '有未保存的修改'; });
}
function formOf(model) {
  if (model === 'nickname' || model === 'bio') return 'profile';
  if (model.indexOf('pw') === 0) return 'account';
  if (model.indexOf('adminNewPw') === 0) return 'adminUser';
  if (model.indexOf('prov') === 0) return 'provider';
  if (model === 'memKind' || model === 'memText') return 'aiMemory';
  if (model === 'aiTags' || model === 'aiLimit') return 'aiBehavior';
  if (model.indexOf('ai') === 0) return state.route === '/admin/ai/new' ? 'aiNew' : 'aiIdentity';
  if (state.route === '/admin/settings') return 'adminSettings';
  if (model === 'scheduleAt') return 'editor';
  return '';
}

/* ---------- 交互 ---------- */
const actions = {
  noop() {},
  go(t) { go(t.dataset.id); },
  back() { if (window.history.length > 1) window.history.back(); else go('/'); },
  'pt-state'(t) { state.pageState = t.dataset.id; render(); },
  'pt-viewport'(t) { state.viewport = t.dataset.id; render(); },
  'pt-role'(t) { state.role = t.dataset.id; render(); },
  'side-toggle'() { state.sideOpen = !state.sideOpen; render(); },
  'feed-filter'(t) { state.filter = t.dataset.value; render(); },
  'feed-scope'(t) { go(t.dataset.value === 'following' ? '/following' : '/'); },
  'search-tab'(t) { state.searchTab = t.dataset.value; render(); },
  'search-clear'() { state.searchQ = ''; render(); const el = document.getElementById('search-input'); if (el) el.focus(); },
  'theme-menu'(t) { showMenu(t, THEMES.map((th) => ({ text: th[1], id: 'theme:' + th[0], selected: state.theme === th[0], dot: th[2] + '|' + th[3], run: () => setTheme(th[0]) }))); },
  'menu-item'(t) { const m = state.menu; if (!m) return; const it = m.items.find((x) => x.id === t.dataset.id); closeMenu(); if (it && it.run) it.run(); },
  'dialog-close'() { closeDialog(); },
  'dialog-cancel'() { closeDialog(); },
  'dialog-confirm'() {
    const d = state.dialog;
    if (!d || !d.onConfirm) return closeDialog();
    if (d.async) {
      state.dialogBusy = true;
      renderDialogs();
      setTimeout(() => { state.dialog = null; state.dialogBusy = false; renderDialogs(); d.onConfirm(); }, 480);
    } else {
      state.dialog = null;
      renderDialogs();
      d.onConfirm();
    }
  },
  'shortcuts-close'() { state.shortcuts = false; renderDialogs(); },
  'drawer-close'() { state.drawer = null; renderDialogs(); },
  'me-sheet'() { state.sheet = true; renderDialogs(); },
  'sheet-close'() { state.sheet = false; renderDialogs(); },
  'sheet-nav'(t) { state.sheet = false; go(t.dataset.id); },
  'toast-demo'() {
    toast({ kind: 'success', title: '已收藏', desc: '可在「我的收藏」查看。' });
    setTimeout(() => toast({ kind: 'error', title: '发布失败', desc: '操作过于频繁，请稍后再试（429）' }), 260);
    setTimeout(() => toast({ kind: 'info', title: '已取消收藏', action: '撤销', onAction: () => toast({ kind: 'success', title: '已恢复收藏' }) }), 520);
  },
  'confirm-demo'() { openDialog({ icon: 'trash', danger: true, title: '删除这条内容？', body: '删除后内容不再通过普通页面展示，历史版本与附件记录仍会保留。此操作会写入审计日志。', confirmText: '删除', async: true, onConfirm: () => toast({ kind: 'success', title: '已删除' }) }); },
  shortcuts() { state.shortcuts = true; renderDialogs(); },
  'new-msg'() {
    const r = ROUTES[state.route];
    if (!r || r.kind !== 'thread') return toast({ kind: 'info', title: '演示：新消息', desc: '在私信或群聊对话页点击，会模拟收到一条新消息并出现「有新消息」提示。' });
    const id = state.route.split('/')[2];
    const isGroup = state.route.indexOf('/groups') === 0;
    const list = isGroup ? state.groupThreads[id] : state.threads[id];
    list.push({ from: isGroup ? 'luli' : U(state.conversations.find((c) => c.id === id).with).username, text: '刚看到你的消息，我稍后回复。', time: '刚刚' });
    state.newMsg = id;
    state.scrollBottom = false;
    render();
  },
  'thread-jump'() { state.newMsg = null; state.scrollBottom = true; render(); },

  'compose-open'() { state.composeOpen = true; render(); const el = document.querySelector('.composer-input'); if (el) el.focus(); },
  'vis-menu'(t) { showMenu(t, ['public', 'followers', 'private'].map((v) => ({ icon: VIS_ICON[v], text: VIS[v], id: 'vis:' + v, selected: state.visibility === v, run: () => { state.visibility = v; render(); } }))); },
  tool(t) { toast({ kind: 'info', title: '原型演示：' + t.dataset.id, desc: '实现中这里会打开对应的面板（文件选择、话题、表情或定时）。', key: 'tool' }); },
  'save-draft'() {
    if (!state.draft.trim()) return toast({ kind: 'warning', title: '请输入内容后再保存' });
    state.draft = '';
    state.composeOpen = false;
    render();
    toast({ kind: 'success', title: '草稿已保存', desc: '可在「草稿」中继续编辑。', action: '查看', onAction: () => go('/drafts') });
  },
  publish() {
    const text = state.draft.trim();
    if (!text) return toast({ kind: 'warning', title: '请输入内容后再发布' });
    const id = 'p' + ++uid;
    state.posts[id] = { id: id, author: 'zhouyubai', time: '刚刚', liked: false, likeCount: 0, commentCount: 0, repostCount: 0, bookmarked: false, mine: true, visibility: state.visibility, html: text.split(/\n{2,}/).map((p) => '<p>' + esc(p).replace(/\n/g, '<br>') + '</p>').join('') };
    state.feedOrder.unshift(id);
    state.draft = '';
    state.composeOpen = false;
    state.filter = 'all';
    render();
    toast({ kind: 'success', title: '已发布', desc: '内容已出现在时间线顶部。' });
  },
  like(t) {
    if (!requireLogin('点赞')) return;
    const p = getPost(t.dataset.id);
    p.liked = !p.liked;
    p.likeCount += p.liked ? 1 : -1;
    state.pop = p.liked ? p.id : null;
    render();
    setTimeout(() => { if (state.pop === p.id) state.pop = null; }, 420);
  },
  bookmark(t) {
    if (!requireLogin('收藏')) return;
    const p = getPost(t.dataset.id);
    p.bookmarked = !p.bookmarked;
    render();
    if (p.bookmarked) toast({ kind: 'success', title: '已收藏', desc: '可在「我的收藏」查看。', action: '查看', onAction: () => go('/bookmarks'), key: 'bookmark:' + p.id });
    else toast({ kind: 'info', title: '已取消收藏', action: '撤销', onAction: () => actions.bookmark(t), key: 'bookmark:' + p.id });
  },
  repost(t) {
    if (!requireLogin('转发')) return;
    const p = getPost(t.dataset.id);
    const a = U(p.author);
    openDialog({
      icon: 'repeat', title: p.reposted ? '已转发' : '转发到我的主页', sub: uname(a) + '：' + stripHtml(p.html).slice(0, 34) + '…',
      body: () => '<textarea class="textarea" data-model="repostDraft" placeholder="留空为纯转发；填写内容则作为引用转发发布">' + esc(state.repostDraft) + '</textarea>' + (p.reposted ? '' : '<p class="field-hint" style="margin-top:8px">纯转发会立刻出现在你的主页与全站时间线。</p>'),
      confirmText: p.reposted ? '取消转发' : '转发', danger: !!p.reposted,
      extra: p.reposted ? '' : btn({ label: '去完整编辑器', variant: 'ghost', size: 'sm', action: 'repost-editor', id: p.id }),
      onConfirm() {
        state.repostDraft = '';
        if (p.reposted) {
          p.reposted = false;
          p.repostCount -= 1;
          render();
          toast({ kind: 'info', title: '已取消转发' });
          return;
        }
        p.reposted = true;
        p.repostCount += 1;
        const text = (state.repostDraft || '').trim();
        const id = 'p' + ++uid;
        if (text) state.posts[id] = { id: id, author: 'zhouyubai', time: '刚刚', liked: false, likeCount: 0, commentCount: 0, repostCount: 0, bookmarked: false, mine: true, html: '<p>' + esc(text) + '</p>', quote: { author: p.author, html: p.html } };
        else state.posts[id] = { id: id, author: 'zhouyubai', time: '刚刚', repostOf: p.id, liked: false, likeCount: p.likeCount, commentCount: p.commentCount, repostCount: p.repostCount, bookmarked: false, html: '' };
        state.feedOrder.unshift(id);
        render();
        toast({ kind: 'success', title: text ? '引用转发已发布' : '已转发到你的主页', desc: '可在个人主页查看。' });
      },
    });
  },
  'repost-editor'(t) { state.dialog = null; renderDialogs(); go('/compose'); },
  'post-menu'(t, id) {
    const p = getPost(id);
    const target = getPost(p.repostOf || id);
    const mine = isMe(U(target.author));
    const items = [];
    if (mine) {
      items.push({ icon: 'pencil', text: '编辑', id: 'edit', run: () => go('/posts/p4/edit') });
      items.push({ icon: 'clock', text: '历史版本', id: 'history', run: () => go('/posts/p1/history') });
      items.push({ icon: 'pin', text: target.pinned ? '取消置顶' : '置顶到主页', id: 'pin', run: () => { target.pinned = !target.pinned; render(); toast({ kind: 'success', title: target.pinned ? '已置顶到个人主页' : '已取消置顶' }); } });
      items.push({ sep: true });
      items.push({ icon: 'trash', text: '删除', id: 'delete', danger: true, run: () => actions['post-delete'](t, id) });
    } else {
      items.push({ icon: 'clock', text: '历史版本', id: 'history', run: () => go('/posts/p1/history') });
    }
    showMenu(t, items);
  },
  'post-delete'(t, id) {
    openDialog({ icon: 'trash', danger: true, title: '删除这条内容？', body: '删除后内容不再通过普通页面展示，历史版本与附件记录仍会保留。此操作会写入审计日志。', confirmText: '删除', onConfirm() { removePost(id); render(); toast({ kind: 'success', title: '已删除' }); if (state.route.indexOf('/posts/') === 0) go('/'); } });
  },
  follow(t) {
    if (!requireLogin('关注')) return;
    const username = t.dataset.id;
    const u = U(username);
    if (state.follows[username]) {
      openDialog({ icon: 'user', danger: true, title: '取消关注 @' + username + '？', body: '取消后对方将无法查看你的「仅关注者」内容。', confirmText: '取消关注', onConfirm() { state.follows[username] = false; u.followers -= 1; render(); toast({ kind: 'info', title: '已取消关注' }); } });
    } else {
      state.follows[username] = true;
      u.followers += 1;
      render();
      toast({ kind: 'success', title: '已关注 @' + username, action: '撤销', key: 'follow:' + username, onAction() { state.follows[username] = false; u.followers -= 1; render(); } });
    }
  },
  'load-more'(t) {
    const key = t.dataset.id;
    state.loadingMore = key;
    render();
    setTimeout(() => {
      const n = (state.more[key] = (state.more[key] || 0) + 1);
      const src = getPost(['p1', 'p3', 'p5', 'p2'][n % 4]);
      const id = src.id + '-x' + n;
      state.posts[id] = Object.assign({}, src, { id: id, time: n + 2 + ' 天前', long: false, images: undefined, file: undefined, quote: undefined, repostOf: undefined, liked: false, likeCount: src.likeCount + n * 7, isClone: true });
      state.extra[key] = (state.extra[key] || []).concat([id]);
      state.loadingMore = null;
      render();
    }, 650);
  },

  'comment-submit'(t) { submitComment(t.dataset.id); },
  reply(t) {
    const c = findComment(t.dataset.id);
    if (!c || !requireLogin('回复')) return;
    state.replyTo = { id: c.id, author: c.author };
    render();
    const box = document.getElementById('comment-box');
    if (box) { box.scrollIntoView({ block: 'center' }); box.focus(); }
  },
  'reply-cancel'() { state.replyTo = null; render(); },
  'comment-like'(t) {
    if (!requireLogin('点赞')) return;
    const c = findComment(t.dataset.id);
    if (!c) return;
    c.liked = !c.liked;
    c.likes = (c.likes || 0) + (c.liked ? 1 : -1);
    render();
  },
  'comment-delete'(t) {
    const c = findComment(t.dataset.id);
    if (!c) return;
    openDialog({ icon: 'trash', danger: true, title: '删除这条评论？', body: '删除后原位置会显示占位，子回复仍会保留。', confirmText: '删除', onConfirm() { c.deleted = true; render(); toast({ kind: 'success', title: '评论已删除' }); } });
  },

  'history-select'(t) { state.historySel = Number(t.dataset.id); render(); },
  'history-restore'(t) {
    const v = t.dataset.id;
    openDialog({ icon: 'refresh', title: '恢复到版本 ' + v + '？', body: '恢复后会把该版本内容生成为新的当前版本，既有历史版本不会被删除。', confirmText: '恢复', onConfirm() { state.historySel = 3; render(); toast({ kind: 'success', title: '已恢复为新的当前版本' }); } });
  },
  'editor-draft'() { state.dirty.editor = false; render(); toast({ kind: 'success', title: '草稿已保存' }); },
  'editor-publish'() {
    openDialog({ icon: 'send', title: '发布这条内容？', body: '发布后内容立即对可见范围内的读者展示。', confirmText: '发布', onConfirm() { state.dirty.editor = false; go('/'); toast({ kind: 'success', title: '已发布', desc: '内容已出现在时间线顶部。' }); } });
  },
  'toggle-schedule'() { state.showSchedule = !state.showSchedule; render(); },
  'draft-delete'(t) {
    const d = state.drafts.find((x) => x.id === t.dataset.id);
    openDialog({ icon: 'trash', danger: true, title: '删除草稿「' + d.title + '」？', body: '删除后草稿不再出现在列表中，其中附件的历史记录仍会保留。', confirmText: '删除', onConfirm() { state.drafts = state.drafts.filter((x) => x.id !== d.id); render(); toast({ kind: 'success', title: '草稿已删除' }); } });
  },
  'schedule-delete'(t) {
    const s = state.scheduled.find((x) => x.id === t.dataset.id);
    openDialog({ icon: 'trash', danger: true, title: '删除定时帖「' + s.title + '」？', body: '删除后帖子不再出现在列表中，未执行的定时发布任务会同时取消。', confirmText: '删除', onConfirm() { state.scheduled = state.scheduled.filter((x) => x.id !== s.id); render(); toast({ kind: 'success', title: '已删除' }); } });
  },
  'schedule-cancel'(t) {
    const s = state.scheduled.find((x) => x.id === t.dataset.id);
    openDialog({ icon: 'calendar', title: '取消定时？', body: '取消后帖子会回到草稿，原定时间 ' + s.at + ' 不再执行。', confirmText: '取消定时', onConfirm() { state.scheduled = state.scheduled.filter((x) => x.id !== s.id); state.drafts.unshift({ id: 'd' + ++uid, title: s.title, updated: '刚刚', words: 860 }); render(); toast({ kind: 'info', title: '已取消定时，帖子回到草稿' }); } });
  },

  'bookmark-folder'(t) { state.bookmarkFolder = t.dataset.value; render(); },
  'folder-dialog'() {
    openDialog({ icon: 'folder', title: '管理收藏夹', body: '<div class="list" style="margin:0 -20px">' + [['未分组', '1'], ['稍后读', '1'], ['设计参考', '0']].map((f, i) => listRow({ first: i === 0, lead: '<span class="file-icon">' + icon('folder', 17) + '</span>', title: f[0], sub: f[1] + ' 篇内容', side: act('重命名', 'noop') + act('删除', 'noop', '', 'trash') })).join('') + '</div><div class="row" style="margin-top:12px"><input class="input" placeholder="新收藏夹名称" aria-label="新收藏夹名称">' + btn({ label: '新建', variant: 'secondary', size: 'sm', action: 'noop' }) + '</div>', confirmText: '完成', cancelText: '关闭' });
  },

  'file-select'(t) {
    const id = t.dataset.id;
    state.selectedFiles = state.selectedFiles.includes(id) ? state.selectedFiles.filter((x) => x !== id) : state.selectedFiles.concat([id]);
    render();
  },
  'file-view'(t) { state.fileView = t.dataset.value; render(); },
  'drive-reset'() { state.driveQ = ''; state.driveKind = ''; render(); },
  'drive-upload'() {
    toast({ kind: 'info', title: '正在上传 demo.zip', desc: '42% · 剩余约 12 秒', duration: 1500 });
    setTimeout(() => { state.files.unshift({ id: 'f' + ++uid, name: 'demo.zip', kind: 'file', size: '6.4 MB', pub: false }); render(); toast({ kind: 'success', title: '上传完成', desc: 'demo.zip 已加入网盘。' }); }, 1600);
  },
  'file-delete'(t) {
    const ids = t.dataset.id === 'selected' ? state.selectedFiles.slice() : [t.dataset.id];
    const name = ids.length === 1 ? '「' + state.files.find((f) => f.id === ids[0]).name + '」' : ids.length + ' 个文件';
    openDialog({ icon: 'trash', danger: true, title: '从网盘删除 ' + name + '？', body: '文章中的引用仍可用，删除不会释放存储配额。', confirmText: '删除', onConfirm() { state.files = state.files.filter((f) => !ids.includes(f.id)); state.selectedFiles = []; render(); toast({ kind: 'success', title: '已删除 ' + ids.length + ' 个文件' }); } });
  },

  'request-tab'(t) { state.requestTab = t.dataset.value; render(); },
  'request-accept'(t) {
    const user = t.dataset.id;
    const r = state.requests.incoming.find((x) => x.user === user);
    state.requests.incoming = state.requests.incoming.filter((x) => x.user !== user);
    state.follows[user] = true;
    render();
    toast({ kind: 'success', title: '已同意 @' + user + ' 的关注申请', action: '撤销', onAction() { state.requests.incoming.unshift(r); state.follows[user] = false; render(); } });
  },
  'request-reject'(t) {
    const user = t.dataset.id;
    const r = state.requests.incoming.find((x) => x.user === user);
    state.requests.incoming = state.requests.incoming.filter((x) => x.user !== user);
    render();
    toast({ kind: 'info', title: '已拒绝 @' + user + ' 的申请', desc: '对方不会收到通知。', action: '撤销', onAction() { state.requests.incoming.unshift(r); render(); } });
  },
  'request-withdraw'() { state.requests.outgoing = []; render(); toast({ kind: 'info', title: '已撤回关注申请' }); },

  'notif-open'(t) {
    const n = DATA.notifications.find((x) => x.id === t.dataset.id);
    state.notifUnread = state.notifUnread.filter((x) => x !== n.id);
    go(n.target);
  },
  'notif-read-all'() {
    const prev = state.notifUnread.slice();
    state.notifUnread = [];
    render();
    toast({ kind: 'success', title: '已全部标为已读', action: '撤销', onAction() { state.notifUnread = prev; render(); } });
  },
  'notif-filter'(t) { state.notifFilter = t.dataset.value; render(); },

  'thread-send'(t) { sendThread(t.dataset.id); },
  'msg-recall'(t) {
    const parts = t.dataset.id.split('|');
    const list = parts[0].indexOf('g') === 0 ? state.groupThreads[parts[0]] : state.threads[parts[0]];
    openDialog({ icon: 'x', title: '撤回这条消息？', body: '撤回后对方会看到「已撤回」占位。', confirmText: '撤回', onConfirm() { list[Number(parts[1])].recalled = true; render(); toast({ kind: 'info', title: '消息已撤回' }); } });
  },
  'group-create'() {
    openDialog({
      icon: 'users', title: '新建群聊', body: '<div class="stack" style="gap:12px">' + field({ label: '群名称', name: 'newGroupName', placeholder: '例如：读书会' }) + field({ label: '拉人（按用户名）', name: 'newGroupMembers', placeholder: '多个用户名用空格分隔，一次 1–20 人', hint: '错误会逐人由后端文案提示' }) + '</div>', confirmText: '创建',
      onConfirm() {
        const name = (state.form.newGroupName || '').trim() || '新群聊';
        const id = 'g' + ++uid;
        state.groups.unshift({ id: id, name: name, members: 1, time: '刚刚', unread: 0, messages: [] });
        state.groupThreads[id] = [];
        render();
        toast({ kind: 'success', title: '群聊已创建', desc: '「' + name + '」' });
      },
    });
  },
  'member-remove'(t) {
    const u = U(t.dataset.id);
    openDialog({ icon: 'user', danger: true, title: '把 ' + uname(u) + ' 移出群聊？', body: '移出后对方不再接收新消息，历史消息仍可查看。', confirmText: '移出', onConfirm() { DATA.groupMembers = DATA.groupMembers.filter((m) => m.user !== u.username); render(); toast({ kind: 'info', title: '已移出 ' + uname(u) }); } });
  },
  'member-transfer'(t) {
    const u = U(t.dataset.id);
    openDialog({ icon: 'shield', danger: true, title: '把群主转让给 ' + uname(u) + '？', body: '转让后你将变为普通成员，且无法再解散群聊。', confirmText: '转让群主', onConfirm() { DATA.groupMembers.forEach((m) => { m.role = m.user === u.username ? 'owner' : 'member'; }); render(); toast({ kind: 'success', title: '已转让群主' }); } });
  },
  'group-leave'() { openDialog({ icon: 'logout', danger: true, title: '退出这个群？', body: '退出后不再接收新消息。', confirmText: '退出群聊', onConfirm() { go('/groups'); toast({ kind: 'info', title: '已退出群聊' }); } }); },
  'group-dissolve'() { openDialog({ icon: 'ban', danger: true, title: '解散这个群？', body: '群将变为只读，全部成员都会看到「已解散」。此操作不可撤销。', confirmText: '解散群聊', onConfirm() { state.groups[0].dissolved = true; go('/groups'); toast({ kind: 'info', title: '群已解散' }); } }); },

  'profile-tab'(t) { state.profileTab = t.dataset.value; render(); },
  'settings-tab'(t) { go('/settings/' + t.dataset.value); },
  'form-save'(t) {
    const f = t.dataset.id;
    state.saving = f;
    render();
    setTimeout(() => { state.saving = null; state.dirty[f] = false; render(); toast({ kind: 'success', title: '修改已保存' }); }, 520);
  },
  'form-reset'(t) { state.dirty[t.dataset.id] = false; render(); toast({ kind: 'info', title: '已重置为上次保存的内容' }); },
  'toggle-switch'(t) {
    const k = t.dataset.id;
    state.switches[k] = !state.switches[k];
    const form = state.route === '/admin/ai/new' ? 'aiNew' : state.route.indexOf('/behavior') > 0 ? 'aiBehavior' : state.route === '/admin/settings' ? 'adminSettings' : '';
    if (form) state.dirty[form] = true;
    render();
  },
  'toggle-pw'(t) { const el = document.getElementById(t.dataset.id); if (el) el.type = el.type === 'password' ? 'text' : 'password'; },
  'login-submit'() {
    if (!state.form.loginUser || !state.form.loginPass) { state.loginError = '请输入用户名和密码。'; render(); return; }
    state.loginError = '';
    state.saving = 'login';
    render();
    setTimeout(() => { state.saving = null; state.role = 'admin'; go('/'); toast({ kind: 'success', title: '欢迎回来，周与白' }); }, 560);
  },
  'register-submit'() {
    if (!state.form.regUser || !state.form.regPass) { toast({ kind: 'warning', title: '请填写用户名与密码' }); return; }
    if (state.form.regPass !== state.form.regPass2) { toast({ kind: 'error', title: '两次输入的密码不一致' }); return; }
    state.saving = 'register';
    render();
    setTimeout(() => { state.saving = null; state.role = 'user'; go('/'); toast({ kind: 'success', title: '账号已创建', desc: '欢迎加入时间线。' }); }, 560);
  },
  'account-disable'() { openDialog({ icon: 'ban', danger: true, title: '停用账号？', body: '停用后账号内容不再公开展示，所有会话立即失效；恢复需要联系管理员。', confirmText: '停用账号', onConfirm: () => toast({ kind: 'info', title: '已提交停用申请' }) }); },

  'select-row'(t) {
    const parts = t.dataset.id.split('|');
    const sel = state.selected[parts[0]] || [];
    state.selected[parts[0]] = sel.includes(parts[1]) ? sel.filter((x) => x !== parts[1]) : sel.concat([parts[1]]);
    render();
  },
  'select-all'(t) {
    const key = t.dataset.id;
    const ids = state.tableIds[key] || [];
    const sel = state.selected[key] || [];
    state.selected[key] = ids.every((id) => sel.includes(id)) ? [] : ids.slice();
    render();
  },
  'clear-selection'(t) { state.selected[t.dataset.id] = []; render(); },
  'bulk-delete'(t) {
    const key = t.dataset.id;
    const ids = (state.selected[key] || []).slice();
    openDialog({ icon: 'trash', danger: true, title: '批量删除选中的 ' + ids.length + ' 条记录？', body: '删除为逻辑删除，会逐条写入审计日志。', confirmText: '批量删除', async: true, onConfirm() { markDeleted(key, ids); state.selected[key] = []; render(); toast({ kind: 'success', title: '已删除 ' + ids.length + ' 条记录' }); } });
  },
  'admin-reset'(t) {
    Object.keys(state.form).forEach((k) => { if (k.indexOf('af.' + t.dataset.id + '.') === 0) delete state.form[k]; });
    render();
  },
  'reset-filter'() { Object.keys(state.form).forEach((k) => { if (k.indexOf('af.') === 0) delete state.form[k]; }); state.pageState = 'normal'; render(); },
  retry() { state.pageState = 'normal'; render(); toast({ kind: 'info', title: '正在重新加载…', duration: 1200 }); },
  'table-more'() { toast({ kind: 'info', title: '原型演示：加载下一页', desc: '实现中使用游标分页，加载中显示行骨架。' }); },
  'admin-user-suspend'(t) {
    openDialog({ icon: 'ban', danger: true, title: '停用该账号？', body: '停用后该用户的所有会话立即失效，内容不再公开展示。', confirmText: '停用', onConfirm() { setUserStatus(t.dataset.id, 'suspended'); render(); toast({ kind: 'success', title: '账号已停用' }); } });
  },
  'admin-user-restore'(t) { setUserStatus(t.dataset.id, 'active'); render(); toast({ kind: 'success', title: '账号已恢复' }); },
  'admin-post-delete'(t) {
    openDialog({ icon: 'trash', danger: true, title: '删除帖子 ' + t.dataset.id + '？', body: '逻辑删除后作者与读者都不再看到该内容，历史版本与附件记录保留，操作会写入审计日志。', confirmText: '删除', async: true, onConfirm() { markDeleted('posts', [t.dataset.id]); if (state.route.indexOf('/admin/content/posts/') === 0) go('/admin/content/posts'); else render(); toast({ kind: 'success', title: '帖子已删除' }); } });
  },
  'admin-comment-delete'(t) {
    openDialog({ icon: 'trash', danger: true, title: '删除这条评论？', body: '删除后原位置显示占位，子回复仍会保留。', confirmText: '删除', onConfirm() { markDeleted('comments', [t.dataset.id]); const c = findComment(t.dataset.id); if (c) c.deleted = true; render(); toast({ kind: 'success', title: '评论已删除' }); } });
  },
  'admin-task-cancel'(t) { openDialog({ icon: 'ban', danger: true, title: '取消该作业？', body: '取消后不会再执行，已完成的业务数据保持不变。', confirmText: '取消作业', onConfirm() { const row = state.admin.tasks.find((r) => r[0] === t.dataset.id); if (row) row[3] = 'failed'; row[6] = '已由管理员取消'; render(); toast({ kind: 'info', title: '作业已取消' }); } }); },
  'ai-disable'(t) {
    const name = t.dataset.id === 'observer' ? '观测者' : t.dataset.id;
    openDialog({ icon: 'ban', danger: true, title: '停用「' + name + '」？', body: '停用后该 AI 不再产生新动作，未开始的任务会被取消；历史内容保留。', confirmText: '停用', onConfirm() { const row = state.admin.ai.find((r) => r.handle === t.dataset.id); if (row) row.status = 'paused'; render(); toast({ kind: 'success', title: '已停用「' + name + '」' }); } });
  },
  'ai-generate'() { toast({ kind: 'info', title: '正在生成草稿…', desc: '模型调用通常需要 5–20 秒', duration: 1400 }); setTimeout(() => toast({ kind: 'success', title: '草稿已生成', desc: '可在「AI 草稿」中预览与发布。' }), 1500); },
  'ai-generate-publish'() { openDialog({ icon: 'send', danger: true, title: '确认直接生成并发布？', body: '生成完成后内容会立即按可见性对读者展示，不再经过草稿审核。', confirmText: '生成并发布', onConfirm: () => toast({ kind: 'info', title: '已提交生成任务', desc: '完成后会出现在时间线。' }) }); },
  'admin-ai-stop'() { openDialog({ icon: 'ban', danger: true, title: '全局停止 AI 自动行为？', body: '全局停止会取消所有待执行的 AI 任务，所有 AI 立即停止产生新动作。', confirmText: '全局停止', onConfirm() { state.switches.aiGlobal = false; render(); toast({ kind: 'warning', title: '已全局停止 AI 自动行为' }); } }); },
  'admin-search-clear'() { openDialog({ icon: 'trash', danger: true, title: '清除全局网页搜索密钥？', body: '所有开启联网搜索的 AI 将立即降级为普通决策。', confirmText: '清除密钥', onConfirm() { state.form.searchKey = ''; render(); toast({ kind: 'info', title: '已清除网页搜索密钥' }); } }); },
  'call-detail'(t) { state.drawer = 'call:' + t.dataset.id; renderDialogs(); },
};

function submitComment(postId) {
  const text = state.commentDraft.trim();
  if (!text) return toast({ kind: 'warning', title: '请输入评论内容' });
  if (!requireLogin('评论')) return;
  const list = state.comments[postId] || (state.comments[postId] = []);
  const html = '<p>' + esc(text) + '</p>';
  if (state.replyTo) {
    const parent = list.find((x) => x.id === state.replyTo.id);
    if (parent) { parent.replies.push({ id: 'c' + ++uid, author: 'zhouyubai', time: '刚刚', likes: 0, html: html }); parent.replyCount += 1; }
  } else {
    list.unshift({ id: 'c' + ++uid, author: 'zhouyubai', time: '刚刚', likes: 0, liked: false, replyCount: 0, isNew: true, html: html, replies: [] });
  }
  getPost(postId).commentCount += 1;
  state.commentDraft = '';
  state.replyTo = null;
  render();
}
function sendThread(id) {
  const text = state.threadDraft.trim();
  if (!text) return;
  const list = id.indexOf('g') === 0 ? state.groupThreads[id] : state.threads[id];
  const msg = { from: 'me', text: text, time: '刚刚', pending: true };
  list.push(msg);
  state.threadDraft = '';
  state.newMsg = null;
  state.scrollBottom = true;
  render();
  setTimeout(() => { msg.pending = false; render(); }, 520);
}
function setUserStatus(id, status) {
  const row = state.admin.users.find((r) => r[0] === id);
  if (row) row[4] = status;
}
function markDeleted(key, ids) {
  const col = key === 'posts' ? 3 : key === 'comments' ? 4 : 6;
  state.admin[key].forEach((r) => { if (ids.includes(r[0])) r[col] = 'deleted'; });
}

/* ---------- 表单输入 ---------- */
function onField(t) {
  const model = t.dataset.model;
  if (!model) return;
  const live = t.dataset.live;
  if (live === 'search') { state.searchQ = t.value; clearTimeout(searchTimer); searchTimer = setTimeout(updateSearchResults, 200); return; }
  if (live === 'drive') { if (model === 'driveKind') state.driveKind = t.value; else state.driveQ = t.value; clearTimeout(liveTimer); liveTimer = setTimeout(render, 180); return; }
  if (live === 'admin') { state.form[model] = t.value; clearTimeout(liveTimer); liveTimer = setTimeout(render, 180); return; }
  if (model === 'draft') { state.draft = t.value; return; }
  if (model === 'commentDraft') { state.commentDraft = t.value; return; }
  if (model === 'threadDraft') { state.threadDraft = t.value; return; }
  if (model === 'repostDraft') { state.repostDraft = t.value; return; }
  if (model === 'editorDraft') { state.editorDraft = t.value; setDirty('editor'); return; }
  if (model === 'visibility') { state.visibility = t.value; return; }
  state.form[model] = t.value;
  const f = formOf(model);
  if (f) setDirty(f);
}
function updateSearchResults() {
  const box = document.getElementById('search-results');
  if (box) box.innerHTML = searchResults();
  const kbd = document.getElementById('search-kbd');
  const clr = document.getElementById('search-clear');
  if (kbd) kbd.hidden = !!state.searchQ;
  if (clr) clr.hidden = !state.searchQ;
}

/* ---------- 事件绑定 ---------- */
document.addEventListener('click', (e) => {
  const t = e.target.closest('[data-action]');
  if (!t) {
    if (state.menu && !e.target.closest('.menu')) closeMenu();
    return;
  }
  const stop = e.target.closest('[data-stop]');
  if (stop && t !== stop && t.contains(stop)) return;
  const fn = actions[t.dataset.action];
  if (!fn) return;
  if (t.tagName !== 'SELECT' && t.tagName !== 'INPUT') e.preventDefault();
  if (t.dataset.action !== 'menu-item' && t.dataset.action !== 'theme-menu' && t.dataset.action !== 'vis-menu' && t.dataset.action !== 'post-menu' && t.dataset.action !== 'side-toggle' && !t.closest('.menu')) closeMenu();
  fn(t, t.dataset.id);
});
document.addEventListener('input', (e) => { if (!e.isComposing) onField(e.target); });
document.addEventListener('compositionend', (e) => onField(e.target));
document.addEventListener('change', (e) => {
  const t = e.target;
  if (t.dataset.action === 'pt-route') { go(t.value); return; }
  if (t.dataset.action === 'pt-theme') { setTheme(t.value); return; }
  onField(t);
});
document.addEventListener('submit', (e) => {
  e.preventDefault();
  const f = e.target.dataset.form;
  if (f && actions[f + '-submit']) actions[f + '-submit']();
});
document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape') {
    if (state.menu) return closeMenu();
    if (state.dialog) return closeDialog();
    if (state.sheet) { state.sheet = false; renderDialogs(); return; }
    if (state.drawer) { state.drawer = null; renderDialogs(); return; }
    if (state.shortcuts) { state.shortcuts = false; renderDialogs(); }
    return;
  }
  const t = e.target;
  if ((e.ctrlKey || e.metaKey) && e.key === 'Enter' && t.id === 'comment-box') { e.preventDefault(); submitComment(state.route.split('/')[2]); return; }
  if (e.key === 'Enter' && !e.shiftKey && t.dataset && t.dataset.enter === 'thread-send') { e.preventDefault(); sendThread(t.dataset.id); return; }
  const tag = (t.tagName || '').toLowerCase();
  if (tag === 'input' || tag === 'textarea' || tag === 'select' || t.isContentEditable || e.ctrlKey || e.metaKey || e.altKey) return;
  if (e.key === '/') {
    e.preventDefault();
    const el = document.getElementById('search-input');
    if (el) el.focus();
    else go('/search');
  } else if (e.key === 'n') { e.preventDefault(); go('/compose'); }
  else if (e.key === '?') { e.preventDefault(); state.shortcuts = true; renderDialogs(); }
});
window.addEventListener('hashchange', onRoute);

initState();
if (!location.hash) location.hash = '/';
onRoute();
