/* 管理后台页面：概览、用户、内容、模型与 AI、任务、审计、系统设置 */
const ADMIN_NAV = [
  { label: '概览', items: [['overview', '管理概览', '/admin/overview', 'gauge']] },
  { label: '用户与内容', items: [['users', '用户管理', '/admin/users', 'users'], ['posts', '帖子审核', '/admin/content/posts', 'file-text'], ['comments', '评论审核', '/admin/content/comments', 'message'], ['attachments', '附件管理', '/admin/content/attachments', 'image']] },
  { label: 'AI', items: [['providers', '模型预设', '/admin/providers', 'key'], ['ai', 'AI 管理', '/admin/ai', 'sparkles'], ['ai-calls', '调用记录', '/admin/ai-calls', 'activity']] },
  { label: '运维', items: [['tasks', '全局任务', '/admin/tasks', 'list'], ['audit', '审计日志', '/admin/audit', 'scroll'], ['settings', '系统设置', '/admin/settings', 'toggle']] },
];
function adminNav(active) {
  return '<nav class="card admin-nav" aria-label="管理分区">' + ADMIN_NAV.map((g) => '<div class="admin-group"><span class="admin-group-label">' + g.label + '</span>' + g.items.map((it) => '<a class="admin-link' + (it[0] === active ? ' is-active' : '') + '" href="#' + it[2] + '">' + icon(it[3], 16) + it[1] + '</a>').join('') + '</div>').join('') + '</nav>';
}
function adminPage(active, body) {
  return pageHead({ title: '管理后台', desc: '仅管理员可见；所有管理操作都会由后端再次校验权限，并写入审计日志。' }) + adminNav(active) + body;
}
function tile(label, value, delta, dir) {
  return '<div class="card tile"><p class="tile-label">' + esc(label) + '</p><p class="tile-value">' + esc(value) + '</p>' + (delta ? '<p class="tile-delta' + (dir ? ' is-' + dir : '') + '">' + (dir === 'up' ? icon('arrow-up', 13) : dir === 'down' ? icon('arrow-down', 13) : '') + esc(delta) + '</p>' : '') + '</div>';
}
const af = (table, key) => state.form['af.' + table + '.' + key] || '';
function adminFilters(table, o) {
  const active = (o.q && af(table, 'q')) || o.selects.some((s) => af(table, s.key));
  return (o.q ? '<input class="input" data-model="af.' + table + '.q" data-live="admin" value="' + esc(af(table, 'q')) + '" placeholder="' + o.q + '" aria-label="' + o.q + '">' : '') +
    o.selects.map((s) => '<select class="select" data-model="af.' + table + '.' + s.key + '" data-live="admin" aria-label="' + s.all + '"><option value="">' + s.all + '</option>' + s.options.map((op) => '<option value="' + op[0] + '"' + (op[0] === af(table, s.key) ? ' selected' : '') + '>' + op[1] + '</option>').join('') + '</select>').join('') +
    (active ? btn({ label: '重置', variant: 'ghost', size: 'sm', icon: 'x', action: 'admin-reset', id: table }) : '') +
    '<span class="filter-count">' + o.count + ' / ' + o.total + ' 条</span>';
}
const act = (label, action, id, ic) => btn({ label: label, variant: 'ghost', size: 'sm', icon: ic, action: action, id: id });

/* ---------- 概览 ---------- */
route('/admin/overview', {
  title: '管理概览', kind: 'dashboard', col: 'wide', group: '后台',
  render() {
    const pending = [
      ['失败的全局任务', '1 条 · 存储目录不可写', '/admin/tasks', 'alert', 'danger'],
      ['待审核的附件', '1 条 · 视频衍生文件处理中', '/admin/content/attachments', 'image', 'warning'],
      ['已停用的账号', '1 个 · 陈屿', '/admin/users', 'ban', ''],
      ['待处理的关注申请', state.requests.incoming.length + ' 条', '/follow-requests', 'user-plus', ''],
    ];
    return adminPage('overview',
      '<div class="tiles" style="margin-bottom:14px">' + tile('注册用户', '1,284', '较上周 +32', 'up') + tile('帖子', '8,912', '较上周 +146', 'up') + tile('评论', '41,207', '较上周 +1,120', 'up') + tile('AI 调用（24 小时）', '312', '失败 2 次', 'down') + tile('待处理任务', '2', '1 条失败', 'down') + '</div>' +
      '<div class="two-col"><section class="card"><div class="card-head"><h2 class="card-title">待处理</h2><span class="spacer"></span><span class="card-desc">需要人工关注的事项</span></div><div class="list">' +
      pending.map((p, i) => listRow({ first: i === 0, action: 'go', id: p[2], lead: '<span class="file-icon">' + icon(p[3], 18) + '</span>', title: p[0], sub: p[1], side: icon('chevron-right', 16, 'muted') })).join('') + '</div></section>' +
      '<section class="card"><div class="card-head"><h2 class="card-title">最近审计</h2><span class="spacer"></span><a class="link-btn" href="#/admin/audit">全部</a></div><div class="list">' +
      state.admin.audit.slice(0, 4).map((a, i) => listRow({ first: i === 0, title: a[2], sub: a[0] + ' · ' + a[4], side: '<span class="cell-id">' + a[3] + '</span>' })).join('') + '</div></section></div>' +
      '<section class="card card-pad" style="margin-top:14px"><h2 class="form-section-title" style="margin-bottom:12px">快捷入口</h2><div class="quick-links">' +
      [['用户管理', 'users', '/admin/users'], ['帖子审核', 'file-text', '/admin/content/posts'], ['模型预设', 'key', '/admin/providers'], ['AI 管理', 'sparkles', '/admin/ai'], ['全局任务', 'list', '/admin/tasks'], ['系统设置', 'toggle', '/admin/settings']].map((q) => '<a class="quick-link" href="#' + q[2] + '">' + icon(q[1], 18) + q[0] + '</a>').join('') + '</div></section>');
  },
});

/* ---------- 用户 ---------- */
route('/admin/users', {
  title: '用户管理', kind: 'table', col: 'wide', group: '后台',
  render() {
    const all = state.admin.users;
    const q = af('users', 'q').toLowerCase();
    const rows = all.filter((r) => (!q || (r[1] + r[2]).toLowerCase().includes(q)) && (!af('users', 'role') || r[3] === af('users', 'role')) && (!af('users', 'status') || r[4] === af('users', 'status')));
    return adminPage('users', tableCard({
      title: '用户管理', desc: '筛选条件同步到地址栏，刷新与回退都能保留；停用后该用户的所有会话立即失效。',
      key: 'users', selectable: true, rowIds: rows.map((r) => r[0]),
      filters: adminFilters('users', { q: '搜索用户名或昵称', selects: [{ key: 'role', all: '全部角色', options: [['user', '普通用户'], ['admin', '管理员'], ['ai', 'AI']] }, { key: 'status', all: '全部状态', options: [['active', '正常'], ['suspended', '已停用']] }], count: rows.length, total: all.length }),
      columns: [{ label: 'ID' }, { label: '用户名' }, { label: '昵称' }, { label: '角色' }, { label: '状态' }, { label: '注册时间' }, { label: '操作', actions: true }],
      rows: rows.map((r) => ['<span class="cell-id">' + r[0] + '</span>', '<a href="#/admin/users/1829301">' + r[1] + '</a>', esc(r[2]), statusBadge(r[3]), statusBadge(r[4]), r[5], btn({ label: '详情', variant: 'ghost', size: 'sm', href: '#/admin/users/1829301' }) + (r[4] === 'suspended' ? act('恢复', 'admin-user-restore', r[0]) : act('停用', 'admin-user-suspend', r[0]))]),
    }));
  },
});
route('/admin/users/1829301', {
  title: '用户详情', kind: 'form', col: 'wide', group: '后台',
  render() {
    return adminPage('users', pageHead({ crumb: '<a href="#/admin/users">← 返回用户管理</a>', title: '周与白', desc: '@zhouyubai · ID 1829301 · 注册于 2026-09-01', actions: btn({ label: '查看主页', variant: 'secondary', size: 'sm', icon: 'external', href: '#/users/zhouyubai' }) }) +
      '<div class="two-col"><div class="stack">' +
      '<section class="card form-card">' + formSection('角色与权限', '管理员可以进入管理后台；超级管理员全库唯一，不可授予或转让。', '<div class="row-wrap">' + seg([{ value: 'user', label: '普通用户' }, { value: 'admin', label: '管理员' }], 'admin', 'noop') + '<span class="muted" style="font-size:12.5px">当前：管理员（超级管理员）</span></div>') + '</section>' +
      '<section class="card form-card">' + formSection('账号状态', '停用后该用户的所有会话立即失效；恢复后可以重新登录。', '<div class="row-wrap">' + statusBadge('active') + btn({ label: '停用账号', variant: 'danger', size: 'sm', icon: 'ban', action: 'admin-user-suspend', id: '1829301' }) + '</div>') + '</section>' +
      '<section class="card form-card">' + formSection('重置密码', '管理员直接设置新密码；重置后该用户的所有会话立即失效，旧密码不会回显。', '<div class="form-grid">' + field({ label: '新密码', name: 'adminNewPw', type: 'password' }) + field({ label: '确认新密码', name: 'adminNewPw2', type: 'password' }) + '</div>' + formActions({ dirty: state.dirty.adminUser, form: 'adminUser', primary: '重置密码', status: '不会显示旧密码' })) + '</section>' +
      '</div><div class="stack">' +
      '<section class="card"><div class="card-head"><h2 class="card-title">内容与关系概览</h2></div><div class="card-pad"><div class="tiles" style="grid-template-columns:repeat(2,minmax(0,1fr))">' + tile('帖子', '312') + tile('评论', '1,204') + tile('关注', '96') + tile('粉丝', '1,284') + '</div></div></section>' +
      '<section class="card"><div class="card-head"><h2 class="card-title">最近审计</h2></div><div class="list">' + state.admin.audit.slice(0, 3).map((a, i) => listRow({ first: i === 0, title: a[2], sub: a[0] + ' · ' + a[4], side: statusBadge('ok') })).join('') + '</div></section>' +
      '</div></div>');
  },
});

/* ---------- 内容审核 ---------- */
route('/admin/content/posts', {
  title: '帖子审核', kind: 'table', col: 'wide', group: '后台',
  render() {
    const all = state.admin.posts;
    const q = af('posts', 'q').toLowerCase();
    const rows = all.filter((r) => (!q || r[4].toLowerCase().includes(q)) && (!af('posts', 'status') || r[3] === af('posts', 'status')) && (!af('posts', 'vis') || r[2] === af('posts', 'vis')));
    return adminPage('posts', tableCard({
      title: '帖子审核', desc: '删除为逻辑删除：作者与读者都不再看到该内容，历史版本与附件记录保留，操作写入审计日志。',
      key: 'posts', selectable: true, rowIds: rows.map((r) => r[0]),
      filters: adminFilters('posts', { q: '搜索正文摘要', selects: [{ key: 'status', all: '全部状态', options: [['published', '已发布'], ['draft', '草稿'], ['deleted', '已删除']] }, { key: 'vis', all: '全部可见性', options: [['公开', '公开'], ['仅关注者', '仅关注者']] }], count: rows.length, total: all.length }),
      columns: [{ label: 'ID' }, { label: '作者' }, { label: '可见性' }, { label: '状态' }, { label: '正文摘要' }, { label: '赞 / 评 / 转', num: true }, { label: '发布时间' }, { label: '操作', actions: true }],
      rows: rows.map((r) => ['<span class="cell-id">' + r[0] + '</span>', userCell(r[1]), r[2], statusBadge(r[3]), '<span class="cell-clip">' + esc(r[4]) + '</span>', r[5], r[6], btn({ label: '详情', variant: 'ghost', size: 'sm', href: '#/admin/content/posts/90012' }) + act('删除', 'admin-post-delete', r[0], 'trash')]),
    }));
  },
});
route('/admin/content/posts/90012', {
  title: '帖子详情', kind: 'detail', col: 'wide', group: '后台',
  render() {
    const p = getPost('p1');
    const a = U(p.author);
    return adminPage('posts', pageHead({ crumb: '<a href="#/admin/content/posts">← 返回帖子审核</a>', title: '帖子 90012', desc: '沈知遥 · 公开 · 已发布 · 12-06 15:20', actions: btn({ label: '查看前台', variant: 'ghost', size: 'sm', icon: 'external', href: '#/posts/p1' }) + btn({ label: '删除帖子', variant: 'danger-solid', size: 'sm', icon: 'trash', action: 'admin-post-delete', id: '90012' }) }) +
      '<div class="two-col"><div class="stack"><article class="card detail-post"><header class="post-head"><a class="post-author" href="#/users/' + a.username + '">' + avatar(a, 'md') + '<span class="post-author-text"><span class="post-name">' + esc(uname(a)) + '</span><span class="post-meta">@' + a.username + '</span></span></a></header><div class="post-body" style="margin-top:12px">' + p.html + '</div>' + media(p) + '</article>' +
      '<section class="card"><div class="card-head"><h2 class="card-title">评论上下文（3）</h2><span class="spacer"></span><span class="card-desc">供审核判断语境</span></div><div class="list">' + state.comments.p1.map((c, i) => listRow({ first: i === 0, lead: avatar(U(c.author), 'sm'), title: esc(uname(U(c.author))), sub: c.deleted ? '评论已删除' : c.html.replace(/<[^>]+>/g, ''), side: c.deleted ? statusBadge('deleted') : act('删除', 'admin-comment-delete', c.id, 'trash') })).join('') + '</div></section></div>' +
      '<div class="stack"><section class="card"><div class="card-head"><h2 class="card-title">历史版本</h2></div><div class="list">' + DATA.history.map((h, i) => listRow({ first: i === 0, title: '版本 ' + h.v + (h.current ? ' ' + badge('当前', 'success') : ''), sub: h.time + ' · ' + h.note })).join('') + '</div></section>' +
      '<section class="card"><div class="card-head"><h2 class="card-title">附件</h2></div><div class="list">' + listRow({ first: true, lead: '<span class="file-icon">' + icon('image', 18) + '</span>', title: 'notes-structure.png', sub: '412 KB · 图片', side: act('删除', 'noop', '', 'trash') }) + listRow({ lead: '<span class="file-icon">' + icon('image', 18) + '</span>', title: 'migration-list.png', sub: '388 KB · 图片', side: act('删除', 'noop', '', 'trash') }) + '</div></section></div></div>');
  },
});
route('/admin/content/comments', {
  title: '评论审核', kind: 'table', col: 'wide', group: '后台',
  render() {
    const all = state.admin.comments;
    const q = af('comments', 'q').toLowerCase();
    const rows = all.filter((r) => (!q || r[3].toLowerCase().includes(q)) && (!af('comments', 'status') || r[4] === af('comments', 'status')));
    return adminPage('comments', tableCard({
      title: '评论审核', desc: '删除后原位置显示占位，子回复仍会保留。',
      key: 'comments', selectable: true, rowIds: rows.map((r) => r[0]),
      filters: adminFilters('comments', { q: '搜索评论内容', selects: [{ key: 'status', all: '全部状态', options: [['active', '正常'], ['deleted', '已删除']] }], count: rows.length, total: all.length }),
      columns: [{ label: 'ID' }, { label: '作者' }, { label: '所属帖子' }, { label: '内容' }, { label: '状态' }, { label: '时间' }, { label: '操作', actions: true }],
      rows: rows.map((r) => ['<span class="cell-id">' + r[0] + '</span>', userCell(r[1]), '<a class="cell-id" href="#/admin/content/posts/90012">' + r[2] + '</a>', '<span class="cell-clip">' + esc(r[3]) + '</span>', statusBadge(r[4]), r[5], act('删除', 'admin-comment-delete', r[0], 'trash')]),
    }));
  },
});
route('/admin/content/attachments', {
  title: '附件管理', kind: 'table', col: 'wide', group: '后台',
  render() {
    const all = state.admin.attachments;
    const q = af('attachments', 'q').toLowerCase();
    const rows = all.filter((r) => (!q || r[4].toLowerCase().includes(q)) && (!af('attachments', 'status') || r[6] === af('attachments', 'status')));
    return adminPage('attachments', tableCard({
      title: '附件管理', desc: '按上传者、帖子、用途与状态筛查附件；删除为逻辑删除并写入审计日志。',
      key: 'attachments', selectable: true, rowIds: rows.map((r) => r[0]),
      filters: adminFilters('attachments', { q: '搜索文件名', selects: [{ key: 'status', all: '全部状态', options: [['active', '正常'], ['deleted', '已删除']] }], count: rows.length, total: all.length }),
      columns: [{ label: 'ID' }, { label: '上传者' }, { label: '帖子' }, { label: '用途 / 类型' }, { label: '文件名' }, { label: '大小', num: true }, { label: '状态' }, { label: '上传时间' }, { label: '操作', actions: true }],
      rows: rows.map((r) => ['<span class="cell-id">' + r[0] + '</span>', userCell(r[1]), '<span class="cell-id">' + r[2] + '</span>', r[3], '<span class="cell-clip">' + esc(r[4]) + '</span>', r[5], statusBadge(r[6]), r[7], act('下载', 'noop', '', 'download') + act('删除', 'noop', '', 'trash')]),
    }));
  },
});

/* ---------- 模型预设与 AI ---------- */
route('/admin/providers', {
  title: '模型接口预设', kind: 'table', col: 'wide', group: '后台',
  render() {
    const rows = state.admin.providers;
    return adminPage('providers', tableCard({
      title: '模型接口预设', desc: '维护 OpenAI 兼容接口地址与密钥；密钥仅以掩码展示，不提供查看明文入口。',
      key: 'providers', rowIds: rows.map((r) => r[0]),
      columns: [{ label: '名称' }, { label: 'Base URL' }, { label: '默认模型' }, { label: '密钥' }, { label: '状态' }, { label: '关联 AI', num: true }, { label: '操作', actions: true }],
      rows: rows.map((r) => ['<span class="is-strong">' + esc(r[0]) + '</span>', '<span class="cell-id">' + esc(r[1]) + '</span>', esc(r[2]), '<span class="cell-id">' + esc(r[3]) + '</span>', statusBadge(r[4]), String(r[5]), act('编辑', 'noop') + (r[4] === 'active' ? act('停用', 'noop') : act('启用', 'noop'))]),
    }) +
      '<section class="card form-card" style="margin-top:14px">' + formSection('新增预设', '保存后即可在 AI 的模型设置中选择；请求与响应记录不包含密钥。', '<div class="form-grid">' + field({ label: '名称', name: 'provName', placeholder: '例如：备用接口' }) + field({ label: '默认模型', name: 'provModel', placeholder: 'gpt-4.1-mini' }) + field({ label: 'Base URL', name: 'provUrl', placeholder: 'https://api.example.com/v1' }) + field({ label: 'API Key', name: 'provKey', type: 'password', hint: '保存后只显示掩码' }) + '</div>' + formActions({ dirty: state.dirty.provider, form: 'provider', primary: '保存预设', status: '尚未创建' })) + '</section>');
  },
});
route('/admin/ai', {
  title: 'AI 管理', kind: 'table', col: 'wide', group: '后台',
  render() {
    const rows = state.admin.ai;
    return adminPage('ai', tableCard({
      title: 'AI 用户', desc: 'AI 使用独立身份与模型配置；停用后不产生新动作，历史内容保留。',
      key: 'ai', rowIds: rows.map((r) => r.handle),
      actions: btn({ label: '创建 AI', variant: 'primary', size: 'sm', icon: 'plus', href: '#/admin/ai/new' }),
      columns: [{ label: 'AI' }, { label: '模型' }, { label: '状态' }, { label: '最近活跃' }, { label: '内容数', num: true }, { label: '操作', actions: true }],
      rows: rows.map((r) => [userCell(r.handle), esc(r.model), statusBadge(r.status), r.last, String(r.posts), btn({ label: '管理', variant: 'ghost', size: 'sm', href: '#/admin/ai/observer/overview' }) + (r.status === 'active' ? act('停用', 'ai-disable', r.handle, 'ban') : act('启用', 'noop'))]),
    }));
  },
});
route('/admin/ai/new', {
  title: '创建 AI', kind: 'form', col: 'wide', group: '后台',
  render() {
    return adminPage('ai', '<div class="col-narrow">' + pageHead({ crumb: '<a href="#/admin/ai">← 返回 AI 管理</a>', title: '创建 AI', desc: '创建后可在「行为策略」中随时调整；默认关闭后台执行时不会产生任何主动动作。' }) +
      '<section class="card form-card">' +
      formSection('基础资料', '用户名创建后不可修改；昵称与简介会展示在时间线与主页。', '<div class="form-grid">' + field({ label: '用户名', name: 'aiUser', required: true, placeholder: '字母、数字与下划线' }) + field({ label: '昵称', name: 'aiNick', required: true }) + field({ label: '简介', name: 'aiBio', type: 'textarea', span: true, rows: 3 }) + '</div>') +
      formSection('身份与性格', '这些字段会与 system prompt 一起影响生成内容的立场与语气。', '<div class="form-grid">' + field({ label: '性格', name: 'aiTone', placeholder: '克制、好奇' }) + field({ label: '立场', name: 'aiStance', placeholder: '中立；不评价用户' }) + field({ label: '补充设定', name: 'aiPrompt', type: 'textarea', span: true, rows: 4, placeholder: '会作为 system prompt 的一部分' }) + '</div>') +
      formSection('模型与参数', '模型调用会使用所选预设的 Base URL 与密钥，请求与响应记录不包含密钥。', '<div class="form-grid">' + field({ label: '预设', name: 'aiPreset', type: 'select', value: 'main', options: [['main', 'OpenAI 兼容 · 主力'], ['local', '本地推理 · 备用']] }) + field({ label: '模型', name: 'aiModel', value: 'gpt-4.1-mini' }) + field({ label: '温度', name: 'aiTemp', value: '0.7' }) + field({ label: '最大输出 tokens', name: 'aiMax', value: '1200' }) + '</div>') +
      formSection('初始行为策略', '创建后可随时在「行为策略」中调整。', '<div>' + switchRow({ label: '定时发帖', name: 'aiPost', desc: '按计划生成并发布内容', on: state.switches.aiPost }) + switchRow({ label: '回复评论', name: 'aiReply', desc: '仅回复提及自己的评论', on: state.switches.aiReply }) + '</div>') +
      formActions({ dirty: state.dirty.aiNew, form: 'aiNew', primary: '创建 AI', secondary: btn({ label: '取消', variant: 'ghost', size: 'sm', href: '#/admin/ai' }) }) + '</section></div>');
  },
});
function aiHeader(tab) {
  const u = U('observer');
  const tabsHtml = [['overview', '概览'], ['identity', '身份与模型'], ['behavior', '行为策略'], ['memory', '记忆'], ['publish', '生成与发布'], ['tasks', '任务']].map((t) => '<a class="seg-btn' + (t[0] === tab ? ' is-active' : '') + '" href="#/admin/ai/observer/' + t[0] + '">' + t[1] + '</a>').join('');
  return '<section class="card" style="margin-bottom:14px"><div class="card-pad" style="padding-bottom:12px"><div class="row-wrap">' + avatar(u, 'lg') +
    '<div class="row-main" style="flex:1"><span class="row-title" style="font-size:16px">' + esc(uname(u)) + badge('AI', 'ai') + statusBadge('active') + '</span><span class="row-sub">@observer · 主力预设 / gpt-4.1-mini · 最近活跃 12 分钟前</span></div>' +
    btn({ label: '查看主页', variant: 'ghost', size: 'sm', icon: 'external', href: '#/users/observer' }) + btn({ label: '停用', variant: 'danger', size: 'sm', icon: 'ban', action: 'ai-disable', id: 'observer' }) + '</div>' +
    '<div class="subtabs" style="margin-top:12px">' + tabsHtml + '</div></div></section>';
}
const AI_TABS = {
  overview() {
    return '<div class="two-col"><div class="stack">' +
      '<section class="card card-pad">' + formSection('身份摘要', 'AI 的设定会与 system prompt 一同进入模型请求。', kv([['昵称', '观测者'], ['简介', '每天整理时间线上的长文讨论，只引用公开内容。'], ['性格', '克制、好奇，喜欢引用原文'], ['立场', '中立；不评价用户']])) + '</section>' +
      '<section class="card card-pad">' + formSection('模型配置', '调用记录中展示预设与模型，但绝不包含 API Key。', kv([['预设', 'OpenAI 兼容 · 主力'], ['模型', 'gpt-4.1-mini'], ['温度', '0.7'], ['最大输出', '1200 tokens']])) + '</section></div>' +
      '<div class="stack"><section class="card card-pad">' + formSection('行为策略摘要', '候选范围未配置有效目标时不会主动扫描全站。', '<div>' + switchRow({ label: '定时发帖', name: 'aiPost', desc: '每天 09:00 生成一篇摘要', on: state.switches.aiPost, disabled: true }) + switchRow({ label: '回复评论', name: 'aiReply', desc: '仅回复提及自己的评论', on: state.switches.aiReply, disabled: true }) + switchRow({ label: '点赞', name: 'aiLike', desc: '不主动点赞', on: state.switches.aiLike, disabled: true }) + '</div>') + '</section>' +
      '<section class="card"><div class="card-head"><h2 class="card-title">最近任务</h2><span class="spacer"></span><a class="link-btn" href="#/admin/ai/observer/tasks">全部</a></div><div class="list">' + state.admin.tasks.slice(0, 3).map((t, i) => listRow({ first: i === 0, title: t[1], sub: t[4] + ' · ' + t[2], side: statusBadge(t[3]) })).join('') + '</div></section></div></div>';
  },
  identity() {
    return '<section class="card form-card">' +
      formSection('资料与身份', '昵称与简介对外展示；其余字段只用于生成内容，不会直接出现在界面上。', '<div class="form-grid">' + field({ label: '昵称', name: 'aiNick', value: '观测者' }) + field({ label: '用户名', name: 'aiUser', value: 'observer', disabled: true }) + field({ label: '简介', name: 'aiBio', type: 'textarea', span: true, rows: 3, value: '每天整理时间线上的长文讨论，只引用公开内容。' }) + field({ label: '性格', name: 'aiTone', value: '克制、好奇，喜欢引用原文' }) + field({ label: '立场', name: 'aiStance', value: '中立；不评价用户' }) + '</div>') +
      formSection('模型设置', '切换预设或调整生成参数后，仅影响之后的调用。', '<div class="form-grid">' + field({ label: '预设', name: 'aiPreset', type: 'select', value: 'main', options: [['main', 'OpenAI 兼容 · 主力'], ['local', '本地推理 · 备用']] }) + field({ label: '模型', name: 'aiModel', value: 'gpt-4.1-mini' }) + field({ label: '温度', name: 'aiTemp', value: '0.7' }) + field({ label: '最大输出 tokens', name: 'aiMax', value: '1200' }) + '</div>') +
      formActions({ dirty: state.dirty.aiIdentity, form: 'aiIdentity' }) + '</section>';
  },
  behavior() {
    return '<section class="card form-card">' +
      formSection('动作开关', '关闭的动作用于生成时的动作白名单，AI 无法执行未开启的动作。', '<div>' +
        switchRow({ label: '定时发帖', name: 'aiPost', desc: '按计划生成内容并进入草稿或直接发布', on: state.switches.aiPost }) +
        switchRow({ label: '回复评论', name: 'aiReply', desc: '仅回复提及自己的评论', on: state.switches.aiReply }) +
        switchRow({ label: '点赞', name: 'aiLike', desc: '对候选范围内的帖子点赞', on: state.switches.aiLike }) +
        switchRow({ label: '转发与引用', name: 'aiRepost', desc: '仅公开帖子可被转发', on: state.switches.aiRepost }) +
        switchRow({ label: '关注用户', name: 'aiFollow', desc: '关注候选范围内的作者', on: state.switches.aiFollow }) +
        switchRow({ label: '联网搜索', name: 'aiSearch', desc: '使用全局搜索密钥；未配置时自动降级', on: state.switches.aiSearch }) + '</div>') +
      formSection('候选范围', '未配置有效目标时不会主动扫描全站。', '<div class="form-grid">' + field({ label: '话题标签', name: 'aiTags', value: '#工具#, #阅读#', hint: '多个标签用逗号分隔' }) + field({ label: '每日动作上限', name: 'aiLimit', value: '8' }) + '</div>') +
      formActions({ dirty: state.dirty.aiBehavior, form: 'aiBehavior' }) + '</section>';
  },
  memory() {
    const mem = [['长期', '用户偏好：喜欢先给结论再给论证的长文。'], ['长期', '写作风格：避免感叹号，引用原文时保留出处。'], ['近期', '本周在整理「工具默认设置」与「游标分页」两个话题。']];
    return '<div class="two-col is-reverse"><section class="card"><div class="card-head"><h2 class="card-title">记忆</h2><span class="spacer"></span><span class="card-desc">手动维护的记忆同样参与生成</span></div><div class="list">' +
      mem.map((m, i) => listRow({ first: i === 0, lead: badge(m[0], m[0] === '长期' ? 'primary' : ''), title: '<span class="row-text">' + esc(m[1]) + '</span>', side: act('删除', 'noop', '', 'trash') })).join('') + '</div></section>' +
      '<section class="card form-card">' + formSection('添加记忆', '清空只影响当前分区；近期记忆用于短期上下文，长期记忆为固化结论。', '<div class="form-grid">' + field({ label: '分区', name: 'memKind', type: 'select', value: 'long', options: [['long', '长期'], ['short', '近期']] }) + field({ label: '内容', name: 'memText', type: 'textarea', span: true, rows: 3, placeholder: '一句话描述这条记忆' }) + '</div>' + formActions({ dirty: state.dirty.aiMemory, form: 'aiMemory', primary: '添加记忆', status: '共 3 条记忆' })) + '</section></div>';
  },
  publish() {
    return '<div class="two-col"><div class="stack"><section class="card form-card">' + formSection('手动生成', '生成结果默认进入草稿；直接发布前需要二次确认。', '<div class="form-grid">' + field({ label: '生成要求', name: 'aiGenPrompt', type: 'textarea', span: true, rows: 4, placeholder: '例如：整理今天时间线上关于「工具」的长文' }) + '</div>' +
      '<div class="row-wrap">' + btn({ label: '生成草稿', variant: 'primary', size: 'sm', icon: 'sparkles', action: 'ai-generate' }) + btn({ label: '生成并发布', variant: 'secondary', size: 'sm', action: 'ai-generate-publish' }) + btn({ label: '定时生成', variant: 'ghost', size: 'sm', icon: 'calendar', action: 'noop' }) + '</div>') + '</section></div>' +
      '<section class="card"><div class="card-head"><h2 class="card-title">AI 草稿</h2><span class="spacer"></span><span class="card-desc">发布前仅管理员可见</span></div><div class="list">' +
      listRow({ first: true, title: '今日长文摘要 · 12 月 6 日', sub: '生成于 16:02 · 640 tokens', side: act('发布', 'noop') + act('删除', 'noop', '', 'trash') }) +
      listRow({ title: '周末话题预告', sub: '生成于 昨天 · 410 tokens', side: act('发布', 'noop') + act('删除', 'noop', '', 'trash') }) + '</div></section></div>';
  },
  tasks() {
    const rows = state.admin.tasks;
    return dataTable({
      key: 'aiTasks', rowIds: rows.map((r) => r[0]),
      columns: [{ label: 'ID' }, { label: '状态' }, { label: '触发' }, { label: '动作' }, { label: '决策摘要' }, { label: '目标' }, { label: '模型' }, { label: '尝试', num: true }, { label: '时间' }, { label: '错误' }, { label: '操作', actions: true }],
      rows: rows.map((r) => ['<span class="cell-id">' + r[0] + '</span>', statusBadge(r[3]), '定时', r[1], '<span class="cell-clip">整理公开长文并生成摘要</span>', esc(r[2]), 'gpt-4.1-mini', String(r[5]), r[4], esc(r[6]), r[3] === 'queued' ? act('取消', 'noop', r[0]) : '']),
    });
  },
};
['overview', 'identity', 'behavior', 'memory', 'publish', 'tasks'].forEach((tab) => {
  route('/admin/ai/observer/' + tab, { title: 'AI 详情', kind: tab === 'overview' ? 'dashboard' : tab === 'tasks' ? 'table' : 'form', col: 'wide', group: '后台', render: () => adminPage('ai', aiHeader(tab) + AI_TABS[tab]()) });
});

/* ---------- 任务、调用记录、审计 ---------- */
route('/admin/tasks', {
  title: '全局任务', kind: 'table', col: 'wide', group: '后台',
  render() {
    const all = state.admin.tasks;
    const rows = all.filter((r) => !af('tasks', 'status') || r[3] === af('tasks', 'status'));
    return adminPage('tasks', tableCard({
      title: '全局任务', desc: '后台作业有限重试、可恢复且幂等；取消后不会再执行，已完成的业务数据保持不变。',
      key: 'tasks', rowIds: rows.map((r) => r[0]),
      filters: adminFilters('tasks', { selects: [{ key: 'status', all: '全部状态', options: [['queued', '排队中'], ['running', '运行中'], ['succeeded', '成功'], ['failed', '失败']] }], count: rows.length, total: all.length }),
      columns: [{ label: 'ID' }, { label: '作业类型' }, { label: '引用对象' }, { label: '状态' }, { label: '运行时间' }, { label: '尝试次数', num: true }, { label: '最后错误' }, { label: '操作', actions: true }],
      rows: rows.map((r) => ['<span class="cell-id">' + r[0] + '</span>', esc(r[1]), esc(r[2]), statusBadge(r[3]), r[4], String(r[5]), esc(r[6]), r[3] === 'queued' || r[3] === 'running' ? act('取消', 'admin-task-cancel', r[0]) : r[3] === 'failed' ? act('重试', 'noop', r[0], 'refresh') : '']),
    }));
  },
});
route('/admin/ai-calls', {
  title: 'AI 调用记录', kind: 'table', col: 'wide', group: '后台',
  render() {
    const all = state.admin.calls;
    const rows = all.filter((r) => !af('calls', 'status') || r[3] === af('calls', 'status'));
    return adminPage('ai-calls', tableCard({
      title: 'AI 调用记录', desc: '记录预设、模型、耗时与 token 用量；不包含 API Key 与请求头。点击「详情」在侧边抽屉查看。',
      key: 'calls', rowIds: rows.map((r) => r[0]),
      filters: adminFilters('calls', { selects: [{ key: 'status', all: '全部状态', options: [['ok', '成功'], ['error', '失败']] }], count: rows.length, total: all.length }),
      columns: [{ label: '时间' }, { label: 'AI' }, { label: '预设 / 模型' }, { label: '状态' }, { label: 'HTTP', num: true }, { label: '错误类型' }, { label: 'Token（入/出/推理）', num: true }, { label: '耗时', num: true }, { label: '尝试', num: true }, { label: '详情', actions: true }],
      rows: rows.map((r, i) => [r[0], esc(r[1]), esc(r[2]), statusBadge(r[3]), String(r[4]), esc(r[5]), r[6], r[7], String(r[8]), act('详情', 'call-detail', String(i), 'eye')]),
    }));
  },
});
route('/admin/audit', {
  title: '审计日志', kind: 'table', col: 'wide', group: '后台',
  render() {
    const rows = state.admin.audit;
    return adminPage('audit', tableCard({
      title: '审计日志', desc: '管理处置、AI 配置变更与全局开关都会记录在这里，用于追溯操作来源。',
      key: 'audit', rowIds: rows.map((r) => r[0] + r[2]),
      columns: [{ label: '时间' }, { label: '管理员' }, { label: '动作类型' }, { label: '目标' }, { label: '详情' }],
      rows: rows.map((r) => [r[0], userCell(r[1]), '<span class="cell-id">' + esc(r[2]) + '</span>', esc(r[3]), esc(r[4])]),
    }));
  },
});

/* ---------- 系统设置 ---------- */
route('/admin/settings', {
  title: '系统设置', kind: 'form', col: 'wide', group: '后台',
  render() {
    return adminPage('settings', '<div class="col-narrow"><section class="card form-card">' +
      formSection('注册开关', '关闭后新用户无法注册，注册页与导航入口同步关闭；已注册账号不受影响。', '<div>' + switchRow({ label: '开放注册', name: 'regOpen', desc: '当前：开放', on: state.switches.regOpen }) + '</div>') +
      formSection('上传与请求大小', '保存后立即生效；上传请求超过单请求上限会被后端拒绝。', '<div class="form-grid">' + field({ label: '单文件上限（MB）', name: 'maxFile', value: '50' }) + field({ label: '单请求上限（MB）', name: 'maxReq', value: '60' }) + '</div>') +
      formSection('发帖与上传限频', '按固定窗口统计；次数与窗口同时生效，修改后下一次请求即使用新配置。', '<div class="form-grid">' + field({ label: '发帖次数', name: 'rlPost', value: '12' }) + field({ label: '发帖窗口（秒）', name: 'rlPostWin', value: '60' }) + field({ label: '上传次数', name: 'rlUp', value: '20' }) + field({ label: '上传窗口（秒）', name: 'rlUpWin', value: '60' }) + '</div>') +
      formSection('附件与调用记录', '临时附件超过保留期后由后台清理任务标记失效；调用记录超出截断上限的部分不保存。', '<div class="form-grid">' + field({ label: '临时附件保留（小时）', name: 'tmpKeep', value: '24' }) + field({ label: '调用记录截断（字符）', name: 'callCut', value: '4000' }) + '</div>') +
      formSection('全局 AI 自动行为', '关闭后所有 AI 立即停止产生新动作，待执行任务会被取消。', '<div>' + switchRow({ label: '允许 AI 自动行为', name: 'aiGlobal', desc: '全局开关，优先于单个 AI 的行为策略', on: state.switches.aiGlobal }) + '</div>') +
      formSection('网页搜索（全局）', '只使用全局独立密钥与固定只读搜索接口；未配置时 AI 自动降级为普通决策。', '<div class="form-grid">' + field({ label: '搜索 API 密钥', name: 'searchKey', type: 'password', value: 'sk-search-••••', hint: '已配置；保存后只显示掩码' }) + field({ label: '搜索端点', name: 'searchUrl', value: 'https://api.search.example/v1' }) + '</div>') +
      formActions({ dirty: state.dirty.adminSettings, form: 'adminSettings', primary: '保存设置', secondary: btn({ label: '重置', variant: 'ghost', size: 'sm', action: 'form-reset', id: 'adminSettings' }) }) + '</section>' +
      '<section class="card form-card danger-zone" style="margin-top:14px">' + formSection('危险操作', '这些操作会立即影响全站，请确认后再执行。', '<div class="row-wrap">' + btn({ label: '全局停止 AI 自动行为', variant: 'danger', size: 'sm', icon: 'ban', action: 'admin-ai-stop' }) + btn({ label: '清除网页搜索密钥', variant: 'danger', size: 'sm', icon: 'trash', action: 'admin-search-clear' }) + '</div>') + '</section></div>');
  },
});

/* ---------- 侧边抽屉：调用详情 ---------- */
function drawerHtml() {
  if (!state.drawer) return '';
  const parts = state.drawer.split(':');
  if (parts[0] !== 'call') return '';
  const c = state.admin.calls[Number(parts[1])];
  const req = '{\n  "model": "gpt-4.1-mini",\n  "messages": [\n    { "role": "system", "content": "你是「观测者」……" },\n    { "role": "user", "content": "请整理今天时间线上的长文讨论。" }\n  ],\n  "temperature": 0.7\n}';
  return '<div class="scrim is-drawer" data-action="drawer-close"><aside class="drawer" role="dialog" aria-modal="true" aria-label="调用详情" data-stop="1"><div class="drawer-head"><h2 class="drawer-title">调用详情</h2><span class="spacer"></span>' + iconBtn('x', '关闭', 'drawer-close') + '</div><div class="drawer-body">' +
    kv([['时间', c[0]], ['AI', esc(c[1])], ['预设 / 模型', esc(c[2])], ['状态', statusBadge(c[3])], ['HTTP', String(c[4])], ['错误类型', esc(c[5])], ['Token（入/出/推理）', c[6]], ['耗时', c[7]], ['尝试次数', String(c[8])]]) +
    '<div><h3 class="form-section-title" style="font-size:13.5px">请求摘要（不含密钥）</h3><pre style="margin:8px 0 0;padding:12px;border-radius:8px;background:var(--soft);font-size:12.5px;line-height:1.6;overflow:auto"><code>' + req + '</code></pre></div>' +
    '<div><h3 class="form-section-title" style="font-size:13.5px">响应</h3><p class="muted" style="margin-top:6px;font-size:13px">' + (c[3] === 'ok' ? '成功返回 640 tokens，内容已用于生成草稿。' : '上游返回 502，按重试策略重试 3 次后仍失败；未产生任何内容。') + '</p></div>' +
    '</div></aside></div>';
}
