/* 共享渲染函数：全部返回 HTML 字符串，供 pages-*.js 组合页面 */
const esc = (s) => String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]);
const U = (username) => DATA.users[username];
const uname = (u) => u.nickname || u.username;
const isMe = (u) => u.username === 'zhouyubai';
const getPost = (id) => state.posts[id];
const VIS = { public: '公开', followers: '仅关注者', private: '仅自己' };
const VIS_ICON = { public: 'globe', followers: 'users', private: 'lock' };

function avatar(u, size, cls) {
  const tint = u.is_ai ? '' : u.tint ? 'av-' + u.tint : '';
  return '<span class="avatar avatar-' + (size || 'md') + ' ' + tint + (u.is_ai ? ' avatar-ai' : '') + (cls ? ' ' + cls : '') + '">' + esc(uname(u).slice(0, 1)) + '</span>';
}
function badge(text, tone, ic) {
  return '<span class="badge' + (tone ? ' badge-' + tone : '') + '">' + (ic ? icon(ic, 12) : '') + esc(text) + '</span>';
}
function userBadges(u) {
  return (u.is_ai ? badge('AI', 'ai') : '') + (u.suspended ? badge('已停用') : '');
}
function statusBadge(s) {
  const map = {
    active: ['正常', 'success'], published: ['已发布', 'success'], succeeded: ['成功', 'success'], ok: ['成功', 'success'],
    running: ['运行中', 'primary'], queued: ['排队中', ''], pending: ['待处理', 'warning'], paused: ['已暂停', 'warning'],
    suspended: ['已停用', 'danger'], deleted: ['已删除', 'danger'], failed: ['失败', 'danger'], error: ['失败', 'danger'],
    disabled: ['已停用', ''], draft: ['草稿', ''], ai: ['AI', 'ai'], admin: ['管理员', 'primary'], user: ['普通用户', ''],
  };
  const m = map[s] || [s, ''];
  return badge(m[0], m[1]);
}

function btn(o) {
  const cls = ['btn', 'btn-' + (o.variant || 'secondary'), o.size ? 'btn-' + o.size : '', o.block ? 'btn-block' : '', o.loading ? 'is-loading' : '', o.cls || ''].filter(Boolean).join(' ');
  const act = o.action ? ' data-action="' + o.action + '"' : '';
  const id = o.id ? ' data-id="' + o.id + '"' : '';
  const title = o.title ? ' title="' + esc(o.title) + '"' : '';
  const inner = (o.loading ? '<span class="spinner" aria-hidden="true"></span>' : o.icon ? icon(o.icon, o.size === 'sm' ? 15 : 17) : '') + '<span>' + esc(o.label) + '</span>';
  if (o.href) return '<a class="' + cls + '" href="' + o.href + '"' + act + id + title + '>' + inner + '</a>';
  return '<button type="' + (o.type || 'button') + '" class="' + cls + '"' + act + id + title + (o.disabled ? ' disabled' : '') + '>' + inner + '</button>';
}
function iconBtn(ic, label, action, id, cls) {
  return '<button type="button" class="icon-btn' + (cls ? ' ' + cls : '') + '" data-action="' + action + '"' + (id ? ' data-id="' + id + '"' : '') + ' title="' + esc(label) + '" aria-label="' + esc(label) + '">' + icon(ic, 18) + '</button>';
}
function seg(options, current, action, label) {
  return '<div class="seg" role="group"' + (label ? ' aria-label="' + esc(label) + '"' : '') + '>' + options.map((o) => '<button type="button" class="seg-btn' + (o.value === current ? ' is-active' : '') + '" data-action="' + action + '" data-value="' + o.value + '">' + esc(o.label) + '</button>').join('') + '</div>';
}
function tabs(items, current, action) {
  return '<div class="tabs" role="tablist">' + items.map((t) => '<button type="button" role="tab" class="tab' + (t.value === current ? ' is-active' : '') + '" aria-selected="' + (t.value === current) + '" data-action="' + action + '" data-value="' + t.value + '">' + esc(t.label) + (t.count != null ? '<span class="tab-count">' + t.count + '</span>' : '') + '</button>').join('') + '</div>';
}
function chips(items, current, action) {
  return '<div class="row-wrap">' + items.map((c) => '<button type="button" class="chip' + (c.value === current ? ' is-active' : '') + '" data-action="' + action + '" data-value="' + c.value + '">' + (c.icon ? icon(c.icon, 14) : '') + esc(c.label) + (c.count != null ? '<span class="chip-count">' + c.count + '</span>' : '') + '</button>').join('') + '</div>';
}
function kv(pairs) {
  return '<dl class="kv">' + pairs.map((p) => '<dt>' + esc(p[0]) + '</dt><dd>' + p[1] + '</dd>').join('') + '</dl>';
}
function userCell(username) {
  const u = U(username);
  if (!u) return '<span class="cell-id">' + esc(username) + '</span>';
  return '<a class="cell-user" href="#/users/' + u.username + '">' + avatar(u, 'xs') + '<span>' + esc(uname(u)) + '</span><span class="muted">@' + u.username + '</span></a>';
}
function alertBox(kind, text, ic) {
  return '<div class="alert is-' + kind + '">' + icon(ic || (kind === 'error' ? 'alert' : kind === 'success' ? 'check-circle' : kind === 'warning' ? 'alert' : 'info'), 17) + '<span class="alert-text">' + text + '</span></div>';
}
function pageHead(o) {
  return (o.crumb ? '<nav class="crumb">' + o.crumb + '</nav>' : '') +
    '<header class="page-head"><div><h1 class="page-title">' + esc(o.title) + '</h1>' + (o.desc ? '<p class="page-desc">' + esc(o.desc) + '</p>' : '') + '</div>' + (o.actions ? '<div class="actions">' + o.actions + '</div>' : '') + '</header>';
}

/* ---------- 状态：骨架屏 / 空态 / 错误 ---------- */
function sk(w, h, cls) {
  return '<span class="sk' + (cls ? ' ' + cls : '') + '" style="width:' + w + ';height:' + h + 'px"></span>';
}
function skeletonPost() {
  return '<div class="sk-post"><div class="sk-head">' + sk('40px', 40, 'sk-round') + '<div class="sk-text">' + sk('32%', 13) + sk('22%', 11) + '</div></div>' + sk('100%', 12) + sk('92%', 12) + sk('64%', 12) + '<div class="sk-actions">' + sk('48px', 14) + sk('48px', 14) + sk('48px', 14) + sk('24px', 14) + '</div></div>';
}
function skeletonRow() {
  return '<div class="sk-row">' + sk('40px', 40, 'sk-round') + '<div class="sk-text">' + sk('34%', 13) + sk('58%', 11) + '</div>' + sk('36px', 12) + '</div>';
}
function skeletonView(kind) {
  if (kind === 'feed' || kind === 'detail') return '<section class="feed card">' + skeletonPost().repeat(kind === 'feed' ? 4 : 1) + '</section>' + (kind === 'detail' ? '<section class="card">' + skeletonRow().repeat(3) + '</section>' : '');
  if (kind === 'list') return '<section class="card"><div class="sk-row">' + sk('26%', 16) + '</div>' + skeletonRow().repeat(6) + '</section>';
  if (kind === 'thread') return '<section class="card thread"><div class="sk-row">' + sk('36px', 36, 'sk-round') + sk('30%', 14) + '</div><div class="thread-body">' + sk('46%', 40) + sk('38%', 40) + '<span class="sk sk-bubble is-me"></span>' + sk('52%', 40) + '</div></section>';
  if (kind === 'grid') return '<div class="grid">' + Array.from({ length: 6 }, () => '<div class="card file-card"><span class="sk" style="aspect-ratio:16/10;border-radius:0"></span><div class="file-info">' + sk('72%', 13) + sk('42%', 11) + '</div></div>').join('') + '</div>';
  if (kind === 'profile') return '<section class="card profile"><div class="profile-banner" style="background:var(--soft)"></div><div class="profile-head"><div class="profile-top">' + sk('88px', 88, 'sk-round') + '</div>' + '<div style="display:grid;gap:8px;margin-top:14px">' + sk('30%', 18) + sk('18%', 12) + sk('60%', 12) + '</div></div></section><section class="feed card">' + skeletonPost().repeat(2) + '</section>';
  if (kind === 'form') return '<section class="card form-card"><div class="form-grid">' + Array.from({ length: 6 }, () => '<div class="sk-field">' + sk('28%', 12) + sk('100%', 38) + '</div>').join('') + '</div></section>';
  if (kind === 'dashboard') return '<div class="tiles">' + Array.from({ length: 4 }, () => '<div class="card sk-tile">' + sk('46%', 12) + sk('38%', 26) + sk('30%', 11) + '</div>').join('') + '</div><section class="card">' + skeletonRow().repeat(4) + '</section>';
  if (kind === 'table') {
    const widths = [22, 120, 80, 80, 220, 96, 80];
    return '<section class="card table-card"><div class="filter-bar">' + sk('220px', 34) + sk('120px', 34) + sk('120px', 34) + '</div><div class="table-wrap"><table class="table"><tbody>' +
      Array.from({ length: 7 }, () => '<tr>' + widths.map((w) => '<td><span class="sk" style="display:block;width:' + w + 'px;height:12px"></span></td>').join('') + '</tr>').join('') + '</tbody></table></div></section>';
  }
  return '<section class="card">' + skeletonRow().repeat(5) + '</section>';
}
function emptyState(o) {
  return '<div class="state"><span class="state-icon">' + icon(o.icon || 'info', 26) + '</span><p class="state-title">' + esc(o.title) + '</p>' + (o.desc ? '<p class="state-desc">' + esc(o.desc) + '</p>' : '') + (o.actions ? '<div class="state-actions">' + o.actions + '</div>' : '') + '</div>';
}
function errorState(o) {
  o = o || {};
  return '<div class="state is-error"><span class="state-icon">' + icon('alert', 26) + '</span><p class="state-title">' + esc(o.title || '内容加载失败') + '</p><p class="state-desc">' + esc(o.desc || '服务暂时不可用，可能是网络波动或后端正在重启。你刚才的操作记录已保留。') + '</p><div class="state-actions">' + btn({ label: '重试', variant: 'secondary', size: 'sm', icon: 'refresh', action: 'retry' }) + btn({ label: '回到首页', variant: 'ghost', size: 'sm', href: '#/' }) + '</div><p class="state-code">请求编号 req_8f3a2c · HTTP 503</p></div>';
}
const EMPTY_COPY = {
  feed: ['这里还没有内容', '关注一些作者，或者发布你的第一条内容。', 'home'],
  detail: ['还没有评论', '成为第一个评论的人。', 'message'],
  list: ['暂无记录', '这里还没有任何条目。', 'list'],
  thread: ['还没有消息', '发送第一条消息开始对话。', 'message'],
  grid: ['这里还没有文件', '上传文件，或在文章编辑器中上传附件。', 'folder'],
  profile: ['还没有发布内容', '发布第一条内容后会显示在这里。', 'user'],
  form: ['没有可编辑的内容', '当前没有需要处理的配置项。', 'sliders'],
  dashboard: ['暂无统计数据', '等待第一批数据入库。', 'gauge'],
  table: ['没有匹配的记录', '调整筛选条件，或点击「重置」查看全部。', 'filter'],
};
function stateView(kind, mode) {
  if (mode === 'loading') return skeletonView(kind);
  if (mode === 'error') return errorState();
  const c = EMPTY_COPY[kind] || EMPTY_COPY.list;
  return '<section class="card">' + emptyState({ icon: c[2], title: c[0], desc: c[1], actions: kind === 'feed' ? btn({ label: '去发布', variant: 'primary', size: 'sm', icon: 'pencil', href: '#/compose' }) : kind === 'table' ? btn({ label: '重置筛选', variant: 'secondary', size: 'sm', action: 'reset-filter' }) : '' }) + '</section>';
}

/* ---------- 帖子与信息流 ---------- */
function ph(img, cls) {
  return '<div class="ph ph-' + (img.tone || 1) + (img.video ? ' is-video' : '') + (cls ? ' ' + cls : '') + '" style="height:' + (img.h || 180) + 'px"><span>' + esc(img.label || '演示图') + '</span></div>';
}
function media(p) {
  let out = '';
  const imgs = p.images || [];
  if (imgs.length === 1) out += '<div class="media-single">' + ph(imgs[0]) + '</div>';
  else if (imgs.length > 1) {
    const odd = imgs.length % 2 === 1;
    out += '<div class="media-grid">' + imgs.map((im, i) => '<div class="media-item' + (odd && i === imgs.length - 1 ? ' is-wide' : '') + '">' + ph(im, odd && i === imgs.length - 1 ? 'is-wide' : '') + (im.more ? '<span class="media-more">+' + im.more + '</span>' : '') + '</div>').join('') + '</div>';
  }
  if (p.file) {
    out += '<a class="file-row" href="#/drive"><span class="file-icon">' + icon('file-text', 18) + '</span><span class="row-main"><span class="file-name">' + esc(p.file.name) + '</span><span class="file-meta">' + esc(p.file.size) + ' · 点击下载</span></span>' + icon('download', 17, 'muted') + '</a>';
  }
  return out;
}
function quoteBlock(q) {
  if (!q) return '';
  const a = U(q.author);
  return '<blockquote class="quote"><a class="quote-head" href="#/users/' + a.username + '">' + avatar(a, 'xs') + '<strong>' + esc(uname(a)) + '</strong><span class="muted">@' + a.username + '</span></a><div class="quote-body">' + q.html + '</div></blockquote>';
}
function actionsBar(p, o) {
  o = o || {};
  const size = o.detail ? 18 : 17;
  const pop = state.pop === p.id;
  return '<footer class="post-actions">' +
    '<button type="button" class="act act-comment" data-action="go" data-id="/posts/' + p.id + '" aria-label="评论">' + icon('message', size) + '<span>' + p.commentCount + '</span></button>' +
    (p.visibility === 'followers' || p.visibility === 'private' ? '' : '<button type="button" class="act act-repost' + (p.reposted ? ' is-on' : '') + '" data-action="repost" data-id="' + p.id + '" aria-label="转发">' + icon('repeat', size) + '<span>' + p.repostCount + '</span></button>') +
    '<button type="button" class="act act-like' + (p.liked ? ' is-on' : '') + (pop ? ' is-pop' : '') + '" data-action="like" data-id="' + p.id + '" aria-pressed="' + !!p.liked + '" aria-label="点赞">' + icon('heart', size) + '<span>' + p.likeCount + '</span></button>' +
    '<button type="button" class="act act-bookmark' + (p.bookmarked ? ' is-on' : '') + '" data-action="bookmark" data-id="' + p.id + '" aria-pressed="' + !!p.bookmarked + '" aria-label="收藏">' + icon('bookmark', size) + (o.detail ? '<span>' + (p.bookmarked ? '已收藏' : '收藏') + '</span>' : '') + '</button>' +
    '</footer>';
}
function postRow(p, o) {
  o = o || {};
  const a = U(p.author);
  const target = p.repostOf ? getPost(p.repostOf) : p;
  const ta = U(target.author);
  const vis = target.visibility === 'followers' ? badge('仅关注者') : target.visibility === 'private' ? badge('仅自己') : '';
  const clamped = target.long && !o.detail;
  const showMenu = o.detail || isMe(ta);
  return '<article class="post' + (o.cls ? ' ' + o.cls : '') + '" data-post="' + p.id + '">' +
    (p.repostOf ? '<div class="post-repost">' + icon('repeat', 14) + '<b>' + esc(uname(a)) + '</b> 转发了</div>' : '') +
    '<header class="post-head"><div class="post-author"><a class="post-avatar" href="#/users/' + a.username + '" tabindex="-1" aria-label="' + esc(uname(a)) + '">' + avatar(a, 'md') + '</a>' +
      '<span class="post-author-text"><span class="post-name"><a href="#/users/' + a.username + '">' + esc(uname(a)) + '</a>' + userBadges(a) + '</span>' +
      '<span class="post-meta"><span>@' + a.username + '</span><span>·</span><a href="#/posts/' + target.id + '">' + p.time + '</a>' + (target.edited ? '<span>· 已编辑</span>' : '') + vis + '</span></span></div>' +
      (target.pinned ? badge('置顶', '', 'pin') : '') +
      (showMenu ? '<button type="button" class="icon-btn" data-action="post-menu" data-id="' + p.id + '" aria-label="更多操作" aria-haspopup="menu">' + icon('more', 18) + '</button>' : '') +
    '</header>' +
    (target.html ? '<div class="post-body-wrap' + (clamped ? ' is-clamped' : '') + '"><div class="post-body' + (clamped ? ' is-clamped' : '') + '">' + target.html + '</div></div>' : '') +
    (clamped ? '<button type="button" class="link-btn" data-action="go" data-id="/posts/' + target.id + '">查看全文</button>' : '') +
    media(target) + quoteBlock(target.quote) +
    (ta.suspended ? '<p class="post-disabled">' + icon('lock', 14) + '作者已停用，互动入口已关闭</p>' : actionsBar(target, o)) +
    '</article>';
}
function composer() {
  const me = U('zhouyubai');
  if (!state.composeOpen) {
    return '<section class="composer"><button type="button" class="composer-closed" data-action="compose-open">' + avatar(me, 'md') + '<span class="composer-placeholder">分享点什么…</span></button></section>';
  }
  const tool = (ic, label) => '<button type="button" class="icon-btn" data-action="tool" data-id="' + label + '" title="' + label + '" aria-label="' + label + '">' + icon(ic, 19) + '</button>';
  return '<section class="composer is-open"><div class="composer-main">' + avatar(me, 'md') +
    '<textarea class="textarea composer-input" data-model="draft" placeholder="分享点什么…（纯文本，将按段落发布）" aria-label="快速发布内容">' + esc(state.draft) + '</textarea></div>' +
    '<div class="composer-tools"><span class="row">' + tool('image', '图片') + tool('video', '视频') + tool('paperclip', '文件') + tool('hash', '话题') + tool('calendar', '定时') + tool('smile', '表情') + '</span>' +
    '<span class="composer-right"><button type="button" class="vis-btn" data-action="vis-menu" aria-haspopup="menu">' + icon(VIS_ICON[state.visibility], 15) + esc(VIS[state.visibility]) + icon('chevron-down', 13) + '</button>' +
    btn({ label: '存草稿', variant: 'ghost', size: 'sm', action: 'save-draft' }) +
    btn({ label: '发布', variant: 'primary', size: 'sm', icon: 'send', action: 'publish' }) + '</span></div></section>';
}
function feedCard(o) {
  const key = o.key || state.route;
  const extra = state.more[key] || 0;
  const loading = state.loadingMore === key;
  const posts = o.posts.concat((state.extra[key] || []).map(getPost).filter(Boolean));
  let foot;
  if (loading) foot = skeletonPost().repeat(2);
  else if (extra >= 2 || posts.length === 0) foot = '<div class="feed-end">已经到底了</div>';
  else foot = '<div class="feed-more">' + btn({ label: '加载更多', variant: 'ghost', size: 'sm', icon: 'chevron-down', action: 'load-more', id: key }) + '</div>';
  return '<section class="feed card">' +
    (o.head === false ? '' : '<div class="feed-head"><h1 class="feed-title">' + esc(o.title) + '</h1>' + (o.right || '') + '</div>') +
    (o.top || '') +
    posts.map((p) => postRow(p)).join('') +
    (posts.length ? foot : '') +
    '</section>';
}

/* ---------- 列表行 ---------- */
function listRow(o) {
  const cls = ['list-row', o.first ? 'is-first' : '', o.unread ? 'is-unread' : '', o.action ? 'is-clickable' : ''].filter(Boolean).join(' ');
  const attrs = o.action ? ' data-action="' + o.action + '" data-id="' + (o.id || '') + '"' : '';
  const tag = o.action ? 'button type="button"' : 'div';
  const inner = (o.lead || '') + '<span class="row-main"><span class="row-title">' + o.title + '</span>' + (o.sub ? '<span class="row-sub">' + o.sub + '</span>' : '') + '</span>' + (o.side ? '<span class="row-side">' + o.side + '</span>' : '');
  return '<' + tag + ' class="' + cls + '"' + attrs + '>' + inner + '</' + (o.action ? 'button' : 'div') + '>';
}
function userRow(username, o) {
  o = o || {};
  const u = U(username);
  const followed = state.follows[u.username] !== false && state.follows[u.username] !== undefined ? state.follows[u.username] : o.following !== false;
  const side = o.side != null ? o.side : isMe(u) ? '' : btn({ label: followed ? '已关注' : '关注', variant: followed ? 'secondary' : 'primary', size: 'sm', action: 'follow', id: u.username });
  return listRow({
    first: o.first, lead: '<a href="#/users/' + u.username + '" tabindex="-1">' + avatar(u, 'md') + '</a>',
    title: '<a class="comment-author" href="#/users/' + u.username + '">' + esc(uname(u)) + '</a>' + userBadges(u),
    sub: '@' + u.username + (u.bio ? ' · ' + esc(u.bio) : ''),
    side: side,
  });
}

/* ---------- 表格 ---------- */
function dataTable(o) {
  const cols = o.columns;
  const sel = state.selected[o.key] || [];
  const ids = o.rows.map((r, i) => (o.rowIds ? o.rowIds[i] : String(i)));
  state.tableIds[o.key] = ids;
  const allSel = o.rows.length > 0 && ids.every((id) => sel.includes(id));
  const head = '<thead><tr>' + (o.selectable ? '<th class="col-check"><label class="check"><input type="checkbox" data-action="select-all" data-id="' + o.key + '"' + (allSel ? ' checked' : '') + ' aria-label="全选本页"></label></th>' : '') +
    cols.map((c) => '<th' + (c.num ? ' class="is-num"' : '') + '>' + esc(c.label) + '</th>').join('') + '</tr></thead>';
  const body = '<tbody>' + o.rows.map((row, ri) => {
    const id = ids[ri];
    const isSel = sel.includes(id);
    return '<tr' + (isSel ? ' class="is-selected"' : '') + '>' + (o.selectable ? '<td class="col-check" data-label="选择"><label class="check"><input type="checkbox" data-action="select-row" data-id="' + o.key + '|' + id + '"' + (isSel ? ' checked' : '') + ' aria-label="选择该行"></label></td>' : '') +
      cols.map((c, ci) => '<td data-label="' + esc(c.label) + '" class="' + [c.num ? 'is-num' : '', c.actions ? 'col-actions' : '', c.strong ? 'is-strong' : ''].filter(Boolean).join(' ') + '">' + (row[ci] == null ? '' : row[ci]) + '</td>').join('') + '</tr>';
  }).join('') + '</tbody>';
  const bulk = o.selectable && sel.length ? '<div class="bulk-bar"><span>已选 ' + sel.length + ' 项</span>' + (o.bulkActions || btn({ label: '批量删除', variant: 'danger-solid', size: 'sm', icon: 'trash', action: 'bulk-delete', id: o.key })) + btn({ label: '取消选择', variant: 'secondary', size: 'sm', action: 'clear-selection', id: o.key }) + '</div>' : '';
  const foot = '<div class="table-foot"><span>显示 ' + o.rows.length + ' 条' + (o.total ? ' · 共 ' + o.total + ' 条' : '') + ' · 游标分页</span><span class="spacer"></span>' + btn({ label: '加载更多', variant: 'ghost', size: 'sm', icon: 'chevron-down', action: 'table-more', id: o.key }) + '</div>';
  return '<section class="card table-card">' + (o.filters ? '<div class="filter-bar">' + o.filters + '</div>' : '') + '<div class="table-wrap"><table class="table">' + head + body + '</table></div>' + foot + bulk + '</section>';
}
function tableCard(o) {
  return pageHead({ title: o.title, desc: o.desc, actions: o.actions, crumb: o.crumb }) + dataTable(o);
}

/* ---------- 表单 ---------- */
function field(o) {
  const id = 'f-' + o.name;
  let control;
  if (o.type === 'textarea') {
    control = '<textarea class="textarea' + (o.error ? ' is-error' : '') + '" id="' + id + '" data-model="' + o.name + '"' + (o.rows ? ' rows="' + o.rows + '"' : '') + (o.placeholder ? ' placeholder="' + esc(o.placeholder) + '"' : '') + '>' + esc(o.value || '') + '</textarea>';
  } else if (o.type === 'select') {
    control = '<select class="select" id="' + id + '" data-model="' + o.name + '">' + o.options.map((op) => '<option value="' + esc(op[0]) + '"' + (op[0] === o.value ? ' selected' : '') + '>' + esc(op[1]) + '</option>').join('') + '</select>';
  } else if (o.type === 'password') {
    control = '<div class="input-group"><input class="input" id="' + id + '" type="password" data-model="' + o.name + '" value="' + esc(o.value || '') + '" autocomplete="off">' + '<button type="button" class="icon-btn icon-btn-sm input-group-btn" data-action="toggle-pw" data-id="' + id + '" aria-label="显示密码">' + icon('eye', 16) + '</button></div>';
  } else {
    control = '<input class="input' + (o.error ? ' is-error' : '') + '" id="' + id + '" type="' + (o.type || 'text') + '" data-model="' + o.name + '" value="' + esc(o.value || '') + '"' + (o.placeholder ? ' placeholder="' + esc(o.placeholder) + '"' : '') + (o.disabled ? ' disabled' : '') + '>';
  }
  return '<div class="field' + (o.span ? ' span-2' : '') + '"><label class="field-label" for="' + id + '">' + esc(o.label) + (o.required ? ' <span class="req">*</span>' : '') + '</label>' + control +
    (o.hint ? '<p class="field-hint">' + esc(o.hint) + '</p>' : '') + (o.error ? '<p class="field-error">' + icon('alert', 13) + esc(o.error) + '</p>' : '') + '</div>';
}
function switchRow(o) {
  return '<div class="switch-row"><button type="button" class="switch' + (o.on ? ' is-on' : '') + '" role="switch" aria-checked="' + !!o.on + '" data-action="toggle-switch" data-id="' + o.name + '" aria-label="' + esc(o.label) + '"' + (o.disabled ? ' disabled' : '') + '></button><div class="switch-row-text"><p class="switch-row-title">' + esc(o.label) + '</p>' + (o.desc ? '<p class="switch-row-desc">' + esc(o.desc) + '</p>' : '') + '</div></div>';
}
function formSection(title, desc, body, cls) {
  return '<section class="form-section' + (cls ? ' ' + cls : '') + '"><div><h2 class="form-section-title">' + esc(title) + '</h2>' + (desc ? '<p class="form-section-desc">' + esc(desc) + '</p>' : '') + '</div>' + body + '</section>';
}
function formActions(o) {
  return '<div class="form-actions"><span class="status' + (o.dirty ? ' is-dirty' : '') + '">' + (o.dirty ? '有未保存的修改' : o.status || '所有修改已保存') + '</span>' + (o.secondary || '') + btn({ label: o.primary || '保存修改', variant: 'primary', action: 'form-save', id: o.form || '', loading: state.saving === (o.form || 'form') }) + '</div>';
}
