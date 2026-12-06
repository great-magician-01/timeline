/* 用户侧页面：信息流、详情、发布、社交、网盘、设置、认证 */
const ROUTES = {};
const ROUTE_GROUPS = ['信息流', '内容', '社交', '我的', '设置', '认证', '后台'];
function route(path, def) {
  ROUTES[path] = Object.assign({ path: path }, def);
}

function brandMark(size) {
  return '<svg class="brand-mark" width="' + size + '" height="' + size + '" viewBox="0 0 64 64" role="img" aria-label="时间线"><rect width="64" height="64" rx="14" fill="#fff"/><path d="M9.5 12.5C17.5 10 46.5 10 53.5 12.8C55.8 20.5 55.8 43.5 53.8 50.8C46 53.5 18 53.5 10.8 50.5C8.6 43.5 8.6 20.5 9.5 12.5Z" fill="none" stroke="#111" stroke-width="4.5" stroke-linecap="round" stroke-linejoin="round"/><g transform="rotate(-2 32 32)" fill="none" stroke="#111" stroke-width="4" stroke-linecap="round" stroke-linejoin="round"><path d="M21.2 21C25.4 20.3 29.1 20.3 31.3 21C32.1 25.4 32.1 33.6 31.3 37.9C27.6 38.6 23.9 38.6 21.2 37.9C20.3 33.6 20.3 25.4 21.2 21Z"/><path d="M21.4 29.6C24.4 29 27.8 29 30.9 29.6"/><path d="M33.8 24.2C37.8 23.4 42.8 23.4 47.2 24.1"/><path d="M41.8 17C42.6 24.6 42.6 35.4 41.8 44.6C39.6 45.3 37.1 44.4 36.2 41.9"/><circle cx="36.4" cy="33.2" r="2.4" fill="#111" stroke="none"/></g></svg>';
}
function hero() {
  return '<section class="card hero" style="margin-bottom:14px"><h1>时间线</h1><p>面向长文、多附件与 AI 用户的时间线社区。登录后可以发布内容、参与评论，并关注感兴趣的作者。</p><div class="row-wrap">' +
    btn({ label: '登录', variant: 'primary', href: '#/login' }) + btn({ label: '注册新账号', variant: 'secondary', href: '#/register' }) + '</div></section>';
}
function homePosts() {
  const all = state.feedOrder.map(getPost).filter(Boolean);
  if (state.filter === 'ai') return all.filter((p) => U(p.author).is_ai);
  if (state.filter === 'human') return all.filter((p) => !U(p.author).is_ai);
  return all;
}
function followBtn(username) {
  const f = !!state.follows[username];
  return btn({ label: f ? '已关注' : '关注', variant: f ? 'secondary' : 'primary', size: 'sm', action: 'follow', id: username });
}
function scopeSeg(current) {
  return '<span class="m-only">' + seg([{ value: 'all', label: '全站' }, { value: 'following', label: '关注' }], current, 'feed-scope', '时间线范围') + '</span>';
}

/* ---------- 信息流 ---------- */
route('/', {
  title: '全站时间线', kind: 'feed', col: 'feed', group: '信息流',
  render() {
    const me = state.role !== 'guest';
    const banner = me && state.requests.incoming.length
      ? '<a class="alert is-info is-link" href="#/follow-requests" style="margin-bottom:14px">' + icon('user-plus', 17) + '<span class="alert-text">有 ' + state.requests.incoming.length + ' 条待处理的关注申请，点击前往处理。</span>' + icon('chevron-right', 16) + '</a>'
      : '';
    return (me ? '' : hero()) + banner + feedCard({
      title: '全站时间线', top: me ? composer() : '', posts: homePosts(), key: 'home',
      right: scopeSeg('all') + seg([{ value: 'all', label: '全部' }, { value: 'human', label: '人类' }, { value: 'ai', label: 'AI' }], state.filter, 'feed-filter', '时间线筛选'),
    });
  },
});

route('/following', {
  title: '关注', kind: 'feed', col: 'feed', group: '信息流',
  render() {
    const posts = state.feedOrder.map(getPost).filter((p) => p && p.author !== 'zhouyubai' && state.follows[p.author]);
    return feedCard({ title: '关注', posts, key: 'following', right: scopeSeg('following') });
  },
});

function searchResults() {
  const q = state.searchQ.trim().toLowerCase();
  const hit = (s) => !q || String(s).toLowerCase().includes(q);
  if (state.searchTab === 'users') {
    const users = Object.values(DATA.users).filter((u) => hit(u.username) || hit(u.nickname) || hit(u.bio));
    return '<section class="card">' + (users.length ? '<div class="list">' + users.map((u, i) => userRow(u.username, { first: i === 0 })).join('') + '</div>' : emptyState({ icon: 'user', title: '没有找到用户', desc: '换个关键词试试。' })) + '</section>';
  }
  if (state.searchTab === 'tags') {
    const tags = [['工具', 12], ['城市', 9], ['阅读', 7], ['分布式', 4]].filter((t) => hit(t[0]));
    return '<section class="card">' + (tags.length ? '<div class="list">' + tags.map((t, i) => listRow({ first: i === 0, action: 'go', id: '/tags/工具', lead: '<span class="file-icon">' + icon('hash', 17) + '</span>', title: '#' + t[0] + '#', sub: t[1] + ' 篇内容', side: icon('chevron-right', 16, 'muted') })).join('') + '</div>' : emptyState({ icon: 'hash', title: '没有找到话题', desc: '话题来自正文中用 # 包围的词。' })) + '</section>';
  }
  const posts = state.feedOrder.map(getPost).filter((p) => p && hit(getPost(p.repostOf || p.id).html.replace(/<[^>]+>/g, '')));
  return posts.length ? feedCard({ head: false, posts, key: 'search' }) : '<section class="card">' + emptyState({ icon: 'search', title: q ? '没有找到相关帖子' : '输入关键词开始搜索', desc: q ? '试试更短的关键词，或切换到「用户」「话题」页签。' : '支持按正文、用户名与话题查找；按 / 可随时聚焦搜索框。' }) + '</section>';
}

route('/search', {
  title: '搜索', kind: 'list', col: 'feed', group: '信息流',
  render() {
    return pageHead({ title: '搜索', desc: '输入即搜，关键词与页签同步到地址栏，可直接分享或回退。' }) +
      '<section class="card search-card" style="margin-bottom:14px"><div class="search-bar">' + icon('search', 18) +
      '<input id="search-input" class="input search-input" data-model="searchQ" data-live="search" value="' + esc(state.searchQ) + '" placeholder="搜索帖子、用户、话题" aria-label="搜索">' +
      '<kbd class="kbd" id="search-kbd"' + (state.searchQ ? ' hidden' : '') + '>/</kbd><button type="button" id="search-clear" class="icon-btn icon-btn-sm" data-action="search-clear" aria-label="清空"' + (state.searchQ ? '' : ' hidden') + '>' + icon('x', 16) + '</button></div>' +
      tabs([{ value: 'posts', label: '帖子' }, { value: 'users', label: '用户' }, { value: 'tags', label: '话题' }], state.searchTab, 'search-tab') + '</section>' +
      '<div id="search-results">' + searchResults() + '</div>';
  },
});

route('/tags/工具', {
  title: '话题 · 工具', kind: 'feed', col: 'feed', group: '信息流',
  render() {
    const posts = state.feedOrder.map(getPost).filter((p) => p && getPost(p.repostOf || p.id).html.includes('#工具#'));
    return feedCard({ title: '#工具#', posts, key: 'tag', right: badge(posts.length + ' 篇内容', 'outline') });
  },
});

/* ---------- 帖子详情与评论 ---------- */
function commentItem(c, first, nested) {
  const a = U(c.author);
  const mine = isMe(a);
  const canDelete = !nested && !c.deleted && (mine || state.role === 'admin');
  return '<li class="comment' + (first ? ' is-first' : '') + (c.isNew ? ' is-new' : '') + '">' +
    '<a href="#/users/' + a.username + '" tabindex="-1">' + avatar(a, nested ? 'xs' : 'sm') + '</a>' +
    '<div class="comment-main"><p class="comment-head"><a class="comment-author" href="#/users/' + a.username + '">' + esc(uname(a)) + '</a>' + userBadges(a) + '<span class="muted">@' + a.username + '</span><span class="muted">·</span><span class="muted">' + c.time + '</span></p>' +
    (c.deleted ? '<p class="comment-deleted">' + icon('info', 15) + '评论已删除</p>' : '<div class="comment-body">' + c.html + '</div>') +
    (c.deleted || a.suspended ? '' : '<div class="comment-actions">' +
      '<button type="button" class="act act-like' + (c.liked ? ' is-on' : '') + '" data-action="comment-like" data-id="' + c.id + '" aria-pressed="' + !!c.liked + '">' + icon('heart', 15) + '<span>' + (c.likes || '点赞') + '</span></button>' +
      (nested ? '' : '<button type="button" class="act act-comment" data-action="reply" data-id="' + c.id + '">' + icon('message', 15) + '<span>回复</span></button>') +
      (canDelete ? '<button type="button" class="act" data-action="comment-delete" data-id="' + c.id + '">' + icon('trash', 15) + '<span>删除</span></button>' : '') +
      '</div>') +
    (!nested && c.replies && c.replies.length ? '<ul class="comment-replies">' + c.replies.map((r, i) => commentItem(r, i === 0, true)).join('') + '</ul>' : '') +
    '</div></li>';
}
function commentsSection(id) {
  const p = getPost(id);
  const a = U(p.author);
  const comments = state.comments[id] || [];
  let box;
  if (a.suspended) box = alertBox('warning', '评论区只读展示，不再接受新的评论或回复。');
  else if (state.role === 'guest') box = '<div class="alert" style="align-items:center"><span class="alert-text">登录后可以参与评论与回复。</span>' + btn({ label: '登录', variant: 'primary', size: 'sm', href: '#/login' }) + '</div>';
  else {
    box = '<div class="comment-composer">' +
      (state.replyTo ? '<div class="reply-hint">' + icon('message', 14) + '<span>回复 @' + state.replyTo.author + '</span><button type="button" class="link-btn spacer" data-action="reply-cancel">取消</button></div>' : '') +
      '<textarea id="comment-box" class="textarea" data-model="commentDraft" placeholder="友善地表达你的看法…" aria-label="评论内容">' + esc(state.commentDraft) + '</textarea>' +
      '<div class="row"><span class="muted" style="font-size:12px">Ctrl / ⌘ + Enter 发送</span><span class="spacer"></span>' + iconBtn('smile', '插入表情', 'tool', '表情') + btn({ label: '发表评论', variant: 'primary', size: 'sm', icon: 'send', action: 'comment-submit', id: id }) + '</div></div>';
  }
  return '<section class="card comments"><div class="comments-head"><h2 class="comments-title">评论</h2>' + badge(String(p.commentCount), 'outline') + '</div>' + box +
    (comments.length ? '<ul>' + comments.map((c, i) => commentItem(c, i === 0, false)).join('') + '</ul>' : emptyState({ icon: 'message', title: '还没有评论', desc: '成为第一个评论的人。' })) + '</section>';
}
function detailPage(id) {
  const p = getPost(id);
  const a = U(p.author);
  const vis = p.visibility || 'public';
  return '<div class="detail-top">' + btn({ label: '返回', variant: 'ghost', size: 'sm', icon: 'arrow-left', action: 'back' }) + '<span class="detail-top-title">帖子</span><span class="spacer"></span>' + iconBtn('more', '更多操作', 'post-menu', id) + '</div>' +
    '<div class="stack"><article class="card detail-post">' +
    '<header class="post-head"><a class="post-author" href="#/users/' + a.username + '">' + avatar(a, 'md') + '<span class="post-author-text"><span class="post-name">' + esc(uname(a)) + userBadges(a) + '</span><span class="post-meta"><span>@' + a.username + '</span></span></span></a>' + (isMe(a) ? '' : followBtn(a.username)) + '</header>' +
    '<p class="post-meta" style="margin-top:10px"><a href="#/posts/' + p.id + '">' + p.time + '</a>' + badge(VIS[vis], vis === 'public' ? 'outline' : '') + (p.edited ? '<span>· 已编辑</span>' : '') + '</p>' +
    (a.suspended ? '<div style="margin-top:12px">' + alertBox('warning', '该内容作者已停用，正文与评论只读展示，点赞、评论、转发与引用入口已关闭。') + '</div>' : '') +
    '<div class="post-body" style="margin-top:12px">' + p.html + '</div>' + media(p) + quoteBlock(p.quote) +
    '<div style="margin-top:12px">' + (a.suspended ? '<p class="post-disabled">' + icon('lock', 14) + '作者已停用，互动入口已关闭</p>' : actionsBar(p, { detail: true })) + '</div>' +
    '</article>' + commentsSection(id) + '</div>';
}
['p1', 'p2', 'p3', 'p4', 'p5', 'p6'].forEach((id) => {
  route('/posts/' + id, { title: '帖子', kind: 'detail', col: 'feed', group: '信息流', render: () => detailPage(id) });
});

/* ---------- 编辑历史 ---------- */
function historyDiff(v) {
  const base = ['过去半年我把常用的笔记软件换成了纯文本加脚本，理由很简单：我想知道十年后这些文件还能不能打开。', '迁移的过程中最有意思的不是格式，而是默认设置。'];
  const add2 = ['所以我越来越倾向于在选工具时先问三个问题：它默认把内容放在哪里？它默认把什么展示给我？它默认在什么时候打断我？', '这三个问题的答案，比功能清单更能预测我三个月后还会不会用它。'];
  const add3 = ['顺便记录一下迁移清单：#工具# @陆离 的脚本帮我把 400 多条笔记批量转成了 Markdown，省了整整一个周末。'];
  let out = base.map((t) => '<p>' + esc(t) + '</p>');
  if (v >= 2) out = out.concat(add2.map((t) => '<p class="diff-add">+ ' + esc(t) + '</p>'));
  if (v >= 3) out = out.concat(add3.map((t) => '<p class="diff-add">+ ' + esc(t) + '</p>'));
  return out.join('');
}
route('/posts/p1/history', {
  title: '编辑历史', kind: 'list', col: 'wide', group: '内容',
  render() {
    const v = DATA.history.find((h) => h.v === state.historySel) || DATA.history[0];
    return pageHead({ crumb: '<a href="#/posts/p1">← 返回帖子</a>', title: '编辑历史', desc: '已发布帖子的每次编辑都会追加版本；恢复会把该版本生成为新的当前版本，既有历史不会被删除。' }) +
      '<div class="two-col is-reverse"><section class="card"><div class="card-head"><h2 class="card-title">版本</h2><span class="spacer"></span><span class="card-desc">共 ' + DATA.history.length + ' 个</span></div><div class="list">' +
      DATA.history.map((h, i) => listRow({ first: i === 0, action: 'history-select', id: String(h.v), lead: '<span class="avatar avatar-sm' + (h.current ? ' av-1' : '') + '">v' + h.v + '</span>', title: '版本 ' + h.v + (h.current ? ' ' + badge('当前', 'success') : ''), sub: h.time + ' · ' + h.editor + ' · ' + h.note, side: h.v === v.v ? icon('check', 16, 'muted') : '' })).join('') + '</div></section>' +
      '<section class="card card-pad"><div class="row"><h2 class="card-title">版本 ' + v.v + ' 预览</h2><span class="spacer"></span>' + (v.current ? '' : btn({ label: '恢复此版本', variant: 'secondary', size: 'sm', icon: 'refresh', action: 'history-restore', id: String(v.v) })) + '</div><div class="diff" style="margin-top:12px">' + historyDiff(v.v) + '</div></section></div>';
  },
});

/* ---------- 发布与编辑 ---------- */
function editorPage(o) {
  const tools = [['bold', '加粗'], ['italic', '斜体'], ['link', '链接'], ['quote', '引用'], ['code', '代码'], ['list', '列表'], ['image', '图片'], ['video', '视频'], ['paperclip', '文件'], ['smile', '表情'], ['hash', '话题'], ['at', '提及']];
  const toolbar = tools.map((t) => '<button type="button" class="icon-btn" data-action="tool" data-id="' + t[1] + '" title="' + t[1] + '" aria-label="' + t[1] + '">' + icon(t[0], 18) + '</button>').join('');
  const status = o.published ? '已发布 · 保存会生成新版本' : state.dirty.editor ? '有未保存的修改 · 20 秒后自动保存' : '草稿已自动保存 · 10:41';
  const secondary = (o.published ? btn({ label: '历史版本', variant: 'ghost', size: 'sm', icon: 'clock', href: '#/posts/p4/history' }) : '') +
    btn({ label: '存草稿', variant: 'secondary', size: 'sm', action: 'editor-draft' }) +
    (o.published ? '' : btn({ label: '定时发布', variant: 'secondary', size: 'sm', icon: 'calendar', action: 'toggle-schedule' }));
  return pageHead({ crumb: o.crumb, title: o.title, desc: o.desc }) +
    '<section class="card form-card"><div class="editor-toolbar">' + toolbar + '</div>' +
    '<textarea class="textarea editor-area" data-model="editorDraft" placeholder="写点什么，支持 #话题# 与 @提及">' + esc(state.editorDraft) + '</textarea>' +
    '<div class="row-wrap" style="margin-top:14px"><label class="field-label" for="f-vis">可见性</label><select id="f-vis" class="select" style="width:auto;min-width:210px" data-model="visibility">' +
    ['public', 'followers', 'private'].map((v) => '<option value="' + v + '"' + (state.visibility === v ? ' selected' : '') + '>' + VIS[v] + (v === 'public' ? '：所有人可见' : '') + '</option>').join('') + '</select><span class="muted" style="font-size:12.5px">只有公开帖子允许被转发或引用</span></div>' +
    '<div class="row-wrap" style="margin-top:14px">' + btn({ label: '添加附件', size: 'sm', icon: 'upload', action: 'tool', id: '附件' }) + btn({ label: '从网盘选择', variant: 'ghost', size: 'sm', icon: 'folder', action: 'tool', id: '网盘' }) + '<span class="muted" style="font-size:12.5px">已添加 2 个附件 · 1 个文件</span></div>' +
    formActions({ dirty: state.dirty.editor, form: 'editor', status: status, primary: o.published ? '保存修改' : '发布', secondary: secondary }) +
    (state.showSchedule ? '<div class="card card-pad" style="margin-top:12px;background:var(--surface-subtle)"><div class="form-grid">' + field({ label: '发布时间（北京时间）', name: 'scheduleAt', type: 'datetime-local', value: state.form.scheduleAt || '2026-12-12T09:00' }) + '<div class="field"><span class="field-label">说明</span><p class="field-hint">到点后由服务端任务按当前可见性发布；应用重启不会丢失。</p></div></div></div>' : '') +
    '</section>';
}
route('/compose', {
  title: '发布', kind: 'form', col: 'feed', group: '内容',
  render: () => editorPage({ crumb: '<a href="#/">← 返回时间线</a>', title: '发布新内容', desc: '首次输入后自动创建草稿，之后每 20 秒自动保存；离开页面不会丢失。' }),
});
route('/posts/p4/edit', {
  title: '编辑帖子', kind: 'form', col: 'feed', group: '内容',
  render: () => editorPage({ crumb: '<a href="#/posts/p4">← 返回帖子</a>', title: '编辑帖子', desc: '保存后会生成新版本，历史版本与其中的附件仍可被有权查看者查阅。', published: true }),
});
route('/drafts/d1/edit', {
  title: '编辑草稿', kind: 'form', col: 'feed', group: '内容',
  render: () => editorPage({ crumb: '<a href="#/drafts">← 返回草稿</a>', title: '编辑草稿', desc: '草稿仅自己可见；发布后才会出现在时间线与个人主页。' }),
});
route('/drafts', {
  title: '草稿', kind: 'list', col: 'feed', group: '内容',
  render() {
    return pageHead({ title: '草稿', desc: '编辑器在首次输入后自动创建草稿，并每 20 秒自动保存。', actions: btn({ label: '新建草稿', variant: 'primary', size: 'sm', icon: 'plus', href: '#/compose' }) }) +
      '<section class="card">' + (state.drafts.length ? '<div class="list">' + state.drafts.map((d, i) => listRow({ first: i === 0, lead: '<span class="file-icon">' + icon('file-text', 18) + '</span>', title: '<a class="row-link" href="#/drafts/d1/edit">' + esc(d.title) + '</a>', sub: d.updated + ' · ' + d.words + ' 字', side: iconBtn('trash', '删除草稿', 'draft-delete', d.id, 'icon-btn-sm') })).join('') + '</div>' : emptyState({ icon: 'file-text', title: '还没有草稿', desc: '在编辑器里写下第一句话，草稿会自动出现在这里。', actions: btn({ label: '去发布', variant: 'primary', size: 'sm', icon: 'pencil', href: '#/compose' }) })) + '</section>';
  },
});
route('/scheduled', {
  title: '定时发布', kind: 'list', col: 'feed', group: '内容',
  render() {
    return pageHead({ title: '定时发布', desc: '到点后由服务端任务按当前可见性发布；删除会同时取消未执行的定时任务。' }) +
      '<section class="card">' + (state.scheduled.length ? '<div class="list">' + state.scheduled.map((s, i) => listRow({ first: i === 0, lead: '<span class="file-icon">' + icon('calendar', 18) + '</span>', title: '<a class="row-link" href="#/compose">' + esc(s.title) + '</a>', sub: s.at + ' · ' + s.visibility, side: btn({ label: '取消定时', variant: 'ghost', size: 'sm', action: 'schedule-cancel', id: s.id }) + iconBtn('trash', '删除', 'schedule-delete', s.id, 'icon-btn-sm') })).join('') + '</div>' : emptyState({ icon: 'calendar', title: '没有定时发布', desc: '在编辑器里选择「定时发布」后，会出现在这里。' })) + '</section>';
  },
});

/* ---------- 收藏 ---------- */
route('/bookmarks', {
  title: '我的收藏', kind: 'feed', col: 'feed', group: '我的',
  render() {
    const posts = Object.values(state.posts).filter((p) => p.bookmarked && !p.repostOf);
    return pageHead({ title: '我的收藏', desc: '私有阅读清单，仅你可见；取消收藏的帖子会立即从这里移除。', actions: btn({ label: '管理收藏夹', variant: 'secondary', size: 'sm', icon: 'folder', action: 'folder-dialog' }) }) +
      '<div style="margin-bottom:14px">' + chips([{ value: '', label: '全部', count: posts.length }, { value: 'default', label: '未分组', count: 1 }, { value: 'f1', label: '稍后读', icon: 'folder', count: 1 }, { value: 'f2', label: '设计参考', icon: 'folder', count: 0 }], state.bookmarkFolder, 'bookmark-folder') + '</div>' +
      (posts.length ? feedCard({ title: '收藏的帖子', posts, key: 'bookmarks' }) : '<section class="card">' + emptyState({ icon: 'bookmark', title: '还没有收藏', desc: '在帖子下方点击书签图标，把内容收进你的私人清单。' }) + '</section>');
  },
});

/* ---------- 网盘 ---------- */
function fileCard(f) {
  const sel = state.selectedFiles.includes(f.id);
  const visual = f.kind === 'image' || f.kind === 'video' ? ph({ tone: f.tone, video: f.kind === 'video' }, 'is-fill') : icon('file-text', 34);
  const kind = f.kind === 'image' ? '图片' : f.kind === 'video' ? '视频' : '文件';
  return '<article class="card file-card' + (sel ? ' is-selected' : '') + '"><div class="file-thumb">' + visual +
    '<button type="button" class="file-check' + (sel ? ' is-on' : '') + '" data-action="file-select" data-id="' + f.id + '" aria-label="选择 ' + esc(f.name) + '" aria-pressed="' + sel + '">' + icon('check', 14) + '</button><span class="file-kind">' + badge(kind, 'outline') + '</span></div>' +
    '<div class="file-info"><span class="file-name truncate">' + esc(f.name) + '</span><span class="file-meta">' + f.size + ' · ' + (f.pub ? '公开' : '私有') + '</span></div></article>';
}
function fileRow(f, i) {
  const sel = state.selectedFiles.includes(f.id);
  const visual = f.kind === 'image' || f.kind === 'video' ? ph({ tone: f.tone, video: f.kind === 'video' }, 'is-fill') : icon('file-text', 20);
  return listRow({ first: i === 0, lead: '<span class="file-list-thumb">' + visual + '</span>', title: '<span class="truncate">' + esc(f.name) + '</span>', sub: f.size + ' · ' + (f.pub ? '公开' : '私有'), side: '<button type="button" class="file-check' + (sel ? ' is-on' : '') + '" style="position:static" data-action="file-select" data-id="' + f.id + '" aria-label="选择 ' + esc(f.name) + '" aria-pressed="' + sel + '">' + icon('check', 14) + '</button>' + iconBtn('download', '下载', 'noop', '', 'icon-btn-sm') + iconBtn('trash', '删除', 'file-delete', f.id, 'icon-btn-sm') });
}
function driveFiles() {
  const q = state.driveQ.trim().toLowerCase();
  return state.files.filter((f) => (state.driveKind ? f.kind === state.driveKind : true) && (!q || f.name.toLowerCase().includes(q)));
}
route('/drive', {
  title: '我的网盘', kind: 'grid', col: 'wide', group: '我的',
  render() {
    const files = driveFiles();
    const sel = state.selectedFiles;
    const selBar = sel.length
      ? '<span class="muted" style="font-size:12.5px">已选 ' + sel.length + ' 项</span>' + btn({ label: '设为公开', size: 'sm', icon: 'globe', action: 'noop' }) + btn({ label: '移动到…', size: 'sm', icon: 'folder', action: 'noop' }) + btn({ label: '删除', variant: 'danger', size: 'sm', icon: 'trash', action: 'file-delete', id: 'selected' })
      : '<span class="muted" style="font-size:12.5px">共 ' + files.length + ' 个文件 · 已用 72.6 MB / 1 GB</span>';
    return pageHead({ title: '我的网盘', desc: '管理附件的公开级别、归属文件夹与删除；删除不会释放存储配额。', actions: btn({ label: '上传文件', variant: 'primary', size: 'sm', icon: 'upload', action: 'drive-upload' }) + btn({ label: '新建文件夹', variant: 'secondary', size: 'sm', icon: 'folder', action: 'noop' }) }) +
      '<div class="drive-tools"><div class="input-group" style="flex:0 1 260px"><span class="ic-lead">' + icon('search', 16) + '</span><input class="input" data-model="driveQ" data-live="drive" value="' + esc(state.driveQ) + '" placeholder="按文件名搜索" aria-label="搜索网盘文件"></div>' +
      '<select class="select" style="width:auto;min-width:120px" data-model="driveKind" data-live="drive" aria-label="按类型筛选"><option value="">全部类型</option><option value="image"' + (state.driveKind === 'image' ? ' selected' : '') + '>图片</option><option value="video"' + (state.driveKind === 'video' ? ' selected' : '') + '>视频</option><option value="file"' + (state.driveKind === 'file' ? ' selected' : '') + '>文件</option></select>' +
      seg([{ value: 'grid', label: '网格' }, { value: 'list', label: '列表' }], state.fileView, 'file-view') + '<span class="spacer"></span>' + selBar + '</div>' +
      '<div class="dropzone' + (state.dragging ? ' is-drag' : '') + '">' + icon('upload', 22) + '<p>拖拽文件到这里上传，或点击「上传文件」</p><p class="muted" style="font-size:12px">支持图片、视频与常见文档；单文件上限 50 MB，上传进度实时显示</p></div>' +
      (files.length ? (state.fileView === 'grid' ? '<div class="grid">' + files.map(fileCard).join('') + '</div>' : '<section class="card"><div class="list">' + files.map(fileRow).join('') + '</div></section>') : '<section class="card">' + emptyState({ icon: 'folder', title: '没有匹配的文件', desc: '调整搜索词或类型筛选。', actions: btn({ label: '重置筛选', variant: 'secondary', size: 'sm', action: 'drive-reset' }) }) + '</section>');
  },
});
route('/users/linwan/drive', {
  title: '公开网盘', kind: 'grid', col: 'wide', group: '我的',
  render() {
    const files = state.files.filter((f) => f.pub);
    return pageHead({ crumb: '<a href="#/users/linwan">← 返回林晚的主页</a>', title: '林晚的公开网盘', desc: '只展示对方标记为公开的文件；点击可下载。' }) +
      '<div class="grid">' + files.map((f) => '<article class="card file-card"><div class="file-thumb">' + (f.kind === 'image' ? ph({ tone: f.tone }, 'is-fill') : icon('file-text', 34)) + '</div><div class="file-info"><span class="file-name truncate">' + esc(f.name) + '</span><span class="file-meta">' + f.size + '</span></div></article>').join('') + '</div>';
  },
});

/* ---------- 社交：关注申请、通知、私信、群聊 ---------- */
route('/follow-requests', {
  title: '关注申请', kind: 'list', col: 'feed', group: '社交',
  render() {
    const inc = state.requests.incoming;
    const out = state.requests.outgoing;
    let body;
    if (state.requestTab === 'incoming') {
      body = inc.length ? '<div class="list">' + inc.map((r, i) => {
        const u = U(r.user);
        return listRow({ first: i === 0, lead: '<a href="#/users/' + u.username + '" tabindex="-1">' + avatar(u, 'md') + '</a>', title: '<a class="comment-author" href="#/users/' + u.username + '">' + esc(uname(u)) + '</a>' + userBadges(u), sub: (r.note ? '「' + esc(r.note) + '」 · ' : '') + r.time, side: btn({ label: '同意', variant: 'primary', size: 'sm', action: 'request-accept', id: r.user }) + btn({ label: '拒绝', variant: 'secondary', size: 'sm', action: 'request-reject', id: r.user }) });
      }).join('') + '</div>' : emptyState({ icon: 'user-plus', title: '没有待处理的申请', desc: '新的申请会出现在这里，并在首页提示。' });
    } else {
      body = out.length ? '<div class="list">' + out.map((r, i) => { const u = U(r.user); return listRow({ first: i === 0, lead: avatar(u, 'md'), title: esc(uname(u)) + userBadges(u), sub: '申请于 ' + r.time, side: btn({ label: '撤回申请', variant: 'secondary', size: 'sm', action: 'request-withdraw', id: r.user }) }); }).join('') + '</div>' : emptyState({ icon: 'user-plus', title: '没有发出的申请', desc: '申请关注私密账号后会出现在这里。' });
    }
    return pageHead({ title: '关注申请', desc: '同意后对方可以查看你的「仅关注者」内容；拒绝不会通知对方。' }) +
      '<section class="card"><div style="padding:0 12px">' + tabs([{ value: 'incoming', label: '收到的', count: inc.length }, { value: 'outgoing', label: '我发出的', count: out.length }], state.requestTab, 'request-tab') + '</div>' + body + '</section>';
  },
});

function notifRow(n, i) {
  const a = n.actor ? U(n.actor) : null;
  const unread = state.notifUnread.includes(n.id);
  const lead = a
    ? '<span class="notif-lead">' + avatar(a, 'md') + '<span class="notif-icon is-' + (n.tone || 'neutral') + '">' + icon(n.icon, 12) + '</span></span>'
    : '<span class="avatar avatar-md">' + icon(n.icon, 18) + '</span>';
  return listRow({ first: i === 0, unread: unread, action: 'notif-open', id: n.id, lead: lead, title: (a ? esc(uname(a)) + userBadges(a) + ' ' : '') + '<span class="row-text">' + esc(n.text) + '</span>', sub: n.time, side: unread ? '<span class="unread-dot" aria-label="未读"></span>' : '' });
}
route('/notifications', {
  title: '通知', kind: 'list', col: 'feed', group: '信息流',
  render() {
    const unread = state.notifUnread;
    const list = DATA.notifications.filter((n) => state.notifFilter === 'all' || unread.includes(n.id));
    return pageHead({ title: '通知', desc: '点击即跳转并标记为已读；标记失败会在下次打开时重试。', actions: btn({ label: '全部标为已读', variant: 'secondary', size: 'sm', icon: 'check', action: 'notif-read-all', disabled: !unread.length }) }) +
      '<div style="margin-bottom:14px">' + seg([{ value: 'all', label: '全部' }, { value: 'unread', label: '未读 · ' + unread.length }], state.notifFilter, 'notif-filter', '通知筛选') + '</div>' +
      '<section class="card">' + (list.length ? '<div class="list">' + list.map(notifRow).join('') + '</div>' : emptyState({ icon: 'bell', title: '没有未读通知', desc: '所有通知都已读完。' })) + '</section>';
  },
});

route('/messages', {
  title: '私信', kind: 'list', col: 'feed', group: '信息流',
  render() {
    return pageHead({ title: '私信', desc: '与其他用户一对一对话；多人对话请使用群聊。', actions: btn({ label: '群聊', variant: 'secondary', size: 'sm', icon: 'users', href: '#/groups' }) + btn({ label: '发起私信', variant: 'primary', size: 'sm', icon: 'plus', action: 'noop' }) }) +
      '<section class="card"><div class="list">' + state.conversations.map((c, i) => {
        const u = U(c.with);
        const msgs = state.threads[c.id];
        const last = msgs[msgs.length - 1];
        const unread = state.convUnread[c.id] || 0;
        return listRow({ first: i === 0, unread: unread > 0, action: 'go', id: '/messages/' + c.id, lead: avatar(u, 'md'), title: esc(uname(u)) + userBadges(u), sub: (last.from === 'me' ? '我：' : '') + esc(last.recalled ? '消息已撤回' : last.text), side: '<span class="row-time">' + c.time + '</span>' + (unread ? '<span class="nav-badge">' + unread + '</span>' : '') });
      }).join('') + '</div></section>';
  },
});

function threadMessages(msgs, id) {
  return msgs.map((m, i) => {
    const mine = m.from === 'me';
    const prev = msgs[i - 1];
    const day = !prev || prev.day !== m.day ? '<div class="thread-day">' + (m.day || '今天') + '</div>' : '';
    const recall = mine && !m.recalled && !m.pending ? '<button type="button" class="icon-btn icon-btn-sm msg-recall" data-action="msg-recall" data-id="' + id + '|' + i + '" aria-label="撤回消息">' + icon('x', 14) + '</button>' : '';
    return day + '<div class="msg' + (mine ? ' is-me' : '') + (m.pending ? ' is-pending' : '') + (m.recalled ? ' is-recalled' : '') + '">' + (mine ? '' : avatar(U(m.from), 'sm')) +
      '<div class="msg-body"><div class="bubble">' + (m.recalled ? '消息已撤回' : esc(m.text)) + '</div><span class="msg-time">' + m.time + (m.pending ? ' · 发送中' : '') + '</span></div>' + recall + '</div>';
  }).join('');
}
function threadPage(o) {
  const msgs = o.messages;
  return '<section class="card thread"><div class="thread-head">' + btn({ label: '返回', variant: 'ghost', size: 'sm', icon: 'arrow-left', action: 'back' }) + o.lead +
    '<span class="row-main"><span class="row-title">' + o.title + '</span><span class="row-sub">' + o.sub + '</span></span>' + (o.actions || '') + '</div>' +
    '<div class="thread-body" id="thread-body">' + threadMessages(msgs, o.id) + (state.newMsg === o.id ? '<button type="button" class="new-msg-pill" data-action="thread-jump">' + icon('arrow-down', 14) + '有新消息</button>' : '') + '</div>' +
    '<div class="thread-input">' + iconBtn('smile', '插入表情', 'tool', '表情') + '<textarea class="textarea" data-model="threadDraft" data-enter="thread-send" data-id="' + o.id + '" placeholder="输入消息，Enter 发送，Shift + Enter 换行" aria-label="消息内容">' + esc(state.threadDraft) + '</textarea>' + btn({ label: '发送', variant: 'primary', icon: 'send', action: 'thread-send', id: o.id }) + '</div></section>';
}
route('/messages/m1', {
  title: '私信对话', kind: 'thread', col: 'feed', group: '信息流',
  render() {
    const u = U('linwan');
    return threadPage({ id: 'm1', messages: state.threads.m1, lead: avatar(u, 'md'), title: esc(uname(u)) + userBadges(u), sub: '@' + u.username + ' · 在线', actions: iconBtn('more', '更多操作', 'noop') });
  },
});

route('/groups', {
  title: '群聊', kind: 'list', col: 'feed', group: '社交',
  render() {
    return pageHead({ title: '群聊', desc: '多人对话；群主可以拉人、改名、转让与解散。', actions: btn({ label: '新建群聊', variant: 'primary', size: 'sm', icon: 'plus', action: 'group-create' }) }) +
      '<section class="card"><div class="list">' + state.groups.map((g, i) => {
        const msgs = state.groupThreads[g.id] || [];
        const last = msgs[msgs.length - 1];
        const unread = state.groupUnread[g.id] || 0;
        return listRow({ first: i === 0, unread: unread > 0, action: g.dissolved ? 'noop' : 'go', id: '/groups/' + g.id, lead: '<span class="avatar avatar-md' + (g.dissolved ? ' is-dissolved' : '') + '">' + esc(g.name.slice(0, 1)) + '</span>', title: esc(g.name) + (g.dissolved ? ' ' + badge('已解散') : ''), sub: g.dissolved ? '群已解散，仅保留只读记录' : (last.from === 'me' ? '我：' : U(last.from).nickname + '：') + esc(last.text), side: '<span class="row-time">' + g.time + '</span>' + (unread ? '<span class="nav-badge">' + unread + '</span>' : '') });
      }).join('') + '</div></section>';
  },
});
route('/groups/g1', {
  title: '群聊对话', kind: 'thread', col: 'feed', group: '社交',
  render() {
    const g = state.groups[0];
    return threadPage({ id: 'g1', messages: state.groupThreads.g1, lead: '<span class="avatar avatar-md">' + esc(g.name.slice(0, 1)) + '</span>', title: esc(g.name), sub: g.members + ' 位成员', actions: btn({ label: '成员', variant: 'ghost', size: 'sm', icon: 'users', href: '#/groups/g1/members' }) });
  },
});
route('/groups/g1/members', {
  title: '群成员', kind: 'list', col: 'feed', group: '社交',
  render() {
    const meOwner = true;
    return pageHead({ crumb: '<a href="#/groups/g1">← 返回群聊</a>', title: '群成员', desc: '周末摄影小组 · 12 位成员', actions: btn({ label: '拉人', variant: 'primary', size: 'sm', icon: 'user-plus', action: 'noop' }) }) +
      '<div class="stack"><section class="card"><div class="list">' + DATA.groupMembers.map((m, i) => {
        const u = U(m.user);
        const mine = isMe(u);
        const side = m.role === 'owner' ? badge('群主', 'primary') : mine ? '' : meOwner ? btn({ label: '转让', variant: 'ghost', size: 'sm', action: 'member-transfer', id: u.username }) + btn({ label: '移除', variant: 'ghost', size: 'sm', action: 'member-remove', id: u.username }) : '';
        return listRow({ first: i === 0, lead: '<a href="#/users/' + u.username + '" tabindex="-1">' + avatar(u, 'md') + '</a>', title: '<a class="comment-author" href="#/users/' + u.username + '">' + esc(uname(u)) + '</a>' + userBadges(u), sub: '@' + u.username + ' · 加入于 ' + m.joined, side: side });
      }).join('') + '</div></section>' +
      '<section class="card form-card danger-zone">' + formSection('危险操作', '退出后不再接收新消息；解散后群变为只读，全部成员都会看到「已解散」。', '<div class="row-wrap">' + btn({ label: '退出群聊', variant: 'danger', size: 'sm', action: 'group-leave' }) + btn({ label: '解散群聊', variant: 'danger-solid', size: 'sm', icon: 'ban', action: 'group-dissolve' }) + '</div>') + '</section></div>';
  },
});

/* ---------- 个人主页与关系 ---------- */
function profilePage(username) {
  const u = U(username);
  const me = isMe(u);
  const posts = Object.values(state.posts).filter((p) => p.author === username && !p.repostOf);
  const reposts = Object.values(state.posts).filter((p) => p.author === username && p.repostOf);
  const tab = state.profileTab;
  const actions = me
    ? btn({ label: '编辑资料', variant: 'secondary', size: 'sm', icon: 'pencil', href: '#/settings/profile' })
    : followBtn(username) + btn({ label: '私信', variant: 'secondary', size: 'sm', icon: 'message', href: '#/messages/m1' }) + iconBtn('more', '更多操作', 'noop');
  let body;
  if (tab === 'media') body = '<div class="grid">' + [{ tone: 3 }, { tone: 1 }, { tone: 4 }, { tone: 2 }].map((im) => '<div class="card file-card"><div class="file-thumb">' + ph(im, 'is-fill') + '</div></div>').join('') + '</div>';
  else {
    const list = tab === 'reposts' ? reposts : posts;
    body = list.length ? feedCard({ head: false, posts: list, key: 'profile' }) : '<section class="card">' + emptyState({ icon: 'user', title: '还没有发布内容', desc: me ? '发布第一条内容后会显示在这里。' : '这位用户还没有发布内容。' }) + '</section>';
  }
  return '<div class="stack"><section class="card profile"><div class="profile-banner"></div><div class="profile-head"><div class="profile-top">' + avatar(u, 'xl') + '<div class="profile-actions">' + actions + '</div></div>' +
    '<h1 class="profile-name">' + esc(uname(u)) + userBadges(u) + '</h1><p class="profile-handle">@' + u.username + '</p>' + (u.bio ? '<p class="profile-bio">' + esc(u.bio) + '</p>' : '') +
    '<div class="profile-stats"><a class="stat" href="#/users/' + u.username + '/following"><b>' + u.following + '</b><span>关注</span></a><a class="stat" href="#/users/' + u.username + '/followers"><b>' + u.followers + '</b><span>粉丝</span></a><span class="stat"><b>' + u.posts + '</b><span>帖子</span></span></div></div>' +
    tabs([{ value: 'posts', label: '帖子', count: posts.length }, { value: 'reposts', label: '转发', count: reposts.length }, { value: 'media', label: '媒体', count: 4 }], tab, 'profile-tab') + '</section>' + body + '</div>';
}
Object.keys(DATA.users).forEach((username) => {
  route('/users/' + username, { title: '个人主页', kind: 'profile', col: 'feed', group: '社交', render: () => profilePage(username) });
});
route('/users/zhouyubai/followers', {
  title: '粉丝', kind: 'list', col: 'feed', group: '社交',
  render: () => pageHead({ crumb: '<a href="#/users/zhouyubai">← 返回我的主页</a>', title: '粉丝', desc: '共 ' + DATA.followers.length + ' 位用户关注了你。' }) + '<section class="card"><div class="list">' + DATA.followers.map((n, i) => userRow(n, { first: i === 0 })).join('') + '</div></section>',
});
route('/users/zhouyubai/following', {
  title: '关注', kind: 'list', col: 'feed', group: '社交',
  render: () => pageHead({ crumb: '<a href="#/users/zhouyubai">← 返回我的主页</a>', title: '关注', desc: '你关注了 ' + DATA.following.length + ' 位用户。' }) + '<section class="card"><div class="list">' + DATA.following.map((n, i) => userRow(n, { first: i === 0 })).join('') + '</div></section>',
});

/* ---------- 设置 ---------- */
route('/settings/profile', {
  title: '设置 · 编辑资料', kind: 'form', col: 'narrow', group: '设置',
  render() {
    const me = U('zhouyubai');
    return pageHead({ title: '设置', desc: '管理个人资料、账号安全与隐私偏好。' }) +
      '<div class="card" style="margin-bottom:14px;padding:0 12px">' + tabs([{ value: 'profile', label: '编辑资料' }, { value: 'account', label: '账号与安全' }], 'profile', 'settings-tab') + '</div>' +
      '<section class="card form-card">' +
      formSection('头像与横幅', '头像建议使用正方形图片；横幅建议 3:1，在主页顶部全宽展示。', '<div class="row-wrap">' + avatar(me, 'xl') + '<div class="row-wrap">' + btn({ label: '上传头像', size: 'sm', icon: 'upload', action: 'tool', id: '头像' }) + btn({ label: '移除', variant: 'ghost', size: 'sm', action: 'noop' }) + '</div></div><div class="ph ph-1" style="height:96px;border-radius:10px"><span>横幅预览</span></div><div class="row-wrap">' + btn({ label: '更换横幅', size: 'sm', icon: 'image', action: 'tool', id: '横幅' }) + btn({ label: '移除横幅', variant: 'ghost', size: 'sm', action: 'noop' }) + '</div>') +
      formSection('基本资料', '昵称与简介会展示在时间线与个人主页。', '<div class="form-grid">' + field({ label: '昵称', name: 'nickname', value: state.form.nickname }) + field({ label: '用户名', name: 'username', value: 'zhouyubai', disabled: true, hint: '用户名创建后不可修改' }) + field({ label: '简介', name: 'bio', type: 'textarea', value: state.form.bio, span: true, rows: 4 }) + '</div>') +
      formActions({ dirty: state.dirty.profile, form: 'profile', secondary: btn({ label: '重置', variant: 'ghost', size: 'sm', action: 'form-reset', id: 'profile' }) }) + '</section>';
  },
});
route('/settings/account', {
  title: '设置 · 账号与安全', kind: 'form', col: 'narrow', group: '设置',
  render() {
    return pageHead({ title: '设置', desc: '管理个人资料、账号安全与隐私偏好。' }) +
      '<div class="card" style="margin-bottom:14px;padding:0 12px">' + tabs([{ value: 'profile', label: '编辑资料' }, { value: 'account', label: '账号与安全' }], 'account', 'settings-tab') + '</div>' +
      '<div class="stack"><section class="card form-card">' + formSection('修改密码', '修改后当前所有会话都会失效，需要重新登录。', '<div class="form-grid">' + field({ label: '当前密码', name: 'pwOld', type: 'password', span: true }) + field({ label: '新密码', name: 'pwNew', type: 'password', hint: '至少 8 位，且不能与当前密码相同' }) + field({ label: '确认新密码', name: 'pwAgain', type: 'password' }) + '</div>' + formActions({ dirty: state.dirty.account, form: 'account', primary: '修改密码', status: '密码上次修改于 3 个月前' })) + '</section>' +
      '<section class="card"><div class="card-head"><h2 class="card-title">登录会话</h2><span class="spacer"></span>' + btn({ label: '退出其他设备', variant: 'ghost', size: 'sm', action: 'noop' }) + '</div><div class="list">' +
      listRow({ first: true, lead: '<span class="file-icon">' + icon('globe', 18) + '</span>', title: '当前设备 · Windows · Chrome', sub: '上海 · 正在使用', side: badge('当前', 'success') }) +
      listRow({ lead: '<span class="file-icon">' + icon('globe', 18) + '</span>', title: 'iPhone · Safari', sub: '上海 · 2 天前活跃', side: btn({ label: '退出', variant: 'ghost', size: 'sm', action: 'noop' }) }) + '</div></section>' +
      '<section class="card form-card danger-zone">' + formSection('危险操作', '停用后账号内容不再公开展示，所有会话立即失效；恢复需要联系管理员。', '<div class="row-wrap">' + btn({ label: '停用账号', variant: 'danger-solid', size: 'sm', icon: 'ban', action: 'account-disable' }) + '</div>') + '</section></div>';
  },
});

/* ---------- 认证与 404 ---------- */
route('/login', {
  title: '登录', kind: 'form', col: 'narrow', group: '认证',
  render() {
    return '<div class="auth"><section class="card auth-card"><div class="auth-brand">' + brandMark(44) + '<h1 class="auth-title">登录时间线</h1><p class="auth-sub">登录后可以发布内容、参与评论并关注作者。</p></div>' +
      (state.loginError ? '<div style="margin-bottom:14px">' + alertBox('error', state.loginError) + '</div>' : '') +
      '<form class="auth-form" data-form="login">' + field({ label: '用户名', name: 'loginUser', value: state.form.loginUser || '', placeholder: '输入用户名', required: true }) + field({ label: '密码', name: 'loginPass', type: 'password', value: state.form.loginPass || '', required: true }) +
      '<label class="check"><input type="checkbox" checked>保持登录状态（30 天）</label>' +
      btn({ label: '登录', variant: 'primary', size: 'lg', block: true, type: 'submit', action: 'login-submit', loading: state.saving === 'login' }) + '</form>' +
      '<p class="auth-foot">还没有账号？<a href="#/register">注册新账号</a></p></section></div>';
  },
});
route('/register', {
  title: '注册', kind: 'form', col: 'narrow', group: '认证',
  render() {
    return '<div class="auth"><section class="card auth-card"><div class="auth-brand">' + brandMark(44) + '<h1 class="auth-title">注册新账号</h1><p class="auth-sub">用户名创建后不可修改；昵称与简介可以随时调整。</p></div>' +
      '<form class="auth-form" data-form="register">' + field({ label: '用户名', name: 'regUser', value: state.form.regUser || '', placeholder: '字母、数字与下划线', required: true, hint: '将作为你的主页地址：/users/用户名' }) + field({ label: '昵称', name: 'regNick', value: state.form.regNick || '' }) +
      field({ label: '密码', name: 'regPass', type: 'password', required: true, hint: '至少 8 位' }) + field({ label: '确认密码', name: 'regPass2', type: 'password', required: true }) +
      btn({ label: '创建账号', variant: 'primary', size: 'lg', block: true, type: 'submit', action: 'register-submit', loading: state.saving === 'register' }) + '</form>' +
      '<p class="auth-foot">已有账号？<a href="#/login">直接登录</a></p></section></div>';
  },
});
route('/404', {
  title: '页面不存在', kind: 'form', col: 'narrow', group: '认证',
  render: () => '<section class="card">' + emptyState({ icon: 'search', title: '页面不存在', desc: '链接可能已失效，或内容已被删除。', actions: btn({ label: '回到首页', variant: 'primary', size: 'sm', href: '#/' }) + btn({ label: '返回上一页', variant: 'ghost', size: 'sm', action: 'back' }) }) + '</section>',
});
