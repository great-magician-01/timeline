// 全局 UI 原语的 Tailwind 等价组合。
// 仅使用完整静态类名，保证 Tailwind 内容扫描不会遗漏；颜色仍来自 tokens.css。
export const ui = {
  stack: 'flex flex-col gap-[14px] shell-down:gap-[8px]',
  // 信息流与列表主列：随壳宽自适应（宽屏约 3/5 视口），超宽屏上限 880px（docs/DESIGN_SYSTEM.md §5.1）
  constrain: 'mx-auto w-full max-w-[880px]',
  // 窄栏：登录、注册、404 与设置等表单页面保持常规阅读宽度
  narrow: 'mx-auto w-full max-w-[620px]',
  card: 'rounded-xl border border-solid border-border bg-surface shadow-card shell-down:rounded-none shell-down:shadow-none',
  cardPad: 'px-[22px] py-5',
  pageHead: 'm-0',
  pageTitle: 'm-0 text-[16.5px] font-extrabold tracking-[0.01em]',
  sectionTitleRow: 'flex items-center gap-[6px]',
  form: 'mt-[18px]',
  muted: 'text-[13px] text-ink-3',
  mono: 'tabular-nums',

  button:
    'inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-md border border-solid border-transparent px-5 py-2 text-[14.5px] font-semibold transition-[background,border-color,color,box-shadow] duration-[var(--dur-fast)] ease-std hover:no-underline disabled:cursor-not-allowed disabled:opacity-[0.55]',
  buttonPrimary: 'bg-btn-bg text-btn-fg shadow-card hover-not-disabled:bg-btn-hover',
  buttonSecondary: 'border-border! bg-surface text-ink shadow-card hover-not-disabled:bg-hover',
  buttonDanger:
    'border-border! bg-surface text-red shadow-card hover-not-disabled:border-red! hover-not-disabled:bg-red-soft',
  // 危险实心按钮只用于确认对话框的最终确认（docs/DESIGN_SYSTEM.md §3.3）
  buttonDangerSolid: 'bg-danger-bg text-danger-fg shadow-card hover-not-disabled:bg-danger-bg-hover',
  // 幽灵按钮：对话框取消、工具栏等无边框的次级操作
  buttonGhost: 'text-ink-2 hover-not-disabled:bg-hover hover-not-disabled:text-ink',
  buttonSmall: 'rounded-sm! px-[14px]! py-[5px]! text-[13.5px]!',
  buttonBlock: 'w-full',
  // spinner 跟随按钮文字颜色，在次级与危险按钮上同样可见
  buttonSpinner: 'size-[14px]! border-current! border-t-transparent! opacity-80',

  field: 'mb-4',
  fieldLabelRow: 'mb-[6px] flex items-center gap-[6px]',
  fieldLabelInline: 'block text-[13.5px] font-semibold',
  fieldLabel: 'mb-[6px] block text-[13.5px] font-semibold',
  infoTipTrigger: 'inline-flex size-[17px] flex-none items-center justify-center rounded-full align-middle text-ink-3 transition-colors duration-[var(--dur-fast)] ease-std hover:text-ink focus-visible:text-ink',
  infoTipBody: 'fixed z-[80] max-w-[280px] rounded-[10px] border border-solid border-border bg-surface px-3 py-2 text-left text-[12.5px] leading-[1.65] font-normal text-ink-2 break-words whitespace-normal shadow-pop',
  fieldHint: 'm-0 mt-[6px] text-[12.5px] text-ink-3',
  fieldError: 'm-0 mt-[6px] text-[12.5px] text-red',
  input:
    'w-full rounded-md border border-solid border-border bg-surface px-3 py-2 text-[14.5px]! text-ink transition-[border-color,box-shadow] duration-[var(--dur-fast)] ease-std [font:inherit] placeholder:text-ink-3 hover-not-disabled:border-soft-hover focus:border-primary focus:shadow-ring focus:outline-none disabled:cursor-not-allowed disabled:bg-soft disabled:text-ink-2 shell-down:text-[16px]!',
  inputError: 'border-red! focus:border-red! focus:shadow-ring-danger!',
  textarea: 'min-h-24 resize-y leading-[1.7]!',

  alert:
    'm-0 mb-[14px] flex items-start gap-[10px] rounded-md border border-solid border-border bg-surface-subtle px-[14px] py-[10px] text-[13.5px] text-ink last:mb-0',
  alertText: 'min-w-0',
  alertIcon: 'mt-[3px] text-ink-3',
  alertVariants: {
    error: { root: 'border-red! bg-red-soft!', icon: 'text-red!' },
    warning: { root: 'border-warning! bg-warning-soft!', icon: 'text-warning!' },
    success: { root: 'border-green! bg-green-soft!', icon: 'text-green!' },
    info: { root: 'border-primary! bg-primary-soft!', icon: 'text-primary!' },
  },

  badge:
    'inline-flex items-center gap-1 rounded-full bg-soft px-2 py-1 align-middle text-[11px] leading-none font-semibold text-ink-2',
  badgeAi: 'bg-violet-soft! text-violet!',
  badgeSuper: 'bg-primary-soft! text-primary!',
  badgeDanger: 'bg-red-soft! text-red!',
  badgeSuccess: 'bg-green-soft! text-green!',
  badgeWarning: 'bg-warning-soft! text-warning!',
  badgeMuted: 'text-ink-3!',

  segment: 'inline-flex gap-[2px] rounded-md bg-soft p-[3px]',
  segmentButton:
    'rounded-sm border border-solid border-transparent px-[11px] py-1 text-[12.5px] text-ink-2 transition-[background,color,box-shadow] duration-[var(--dur-fast)] ease-std hover-not-disabled:text-ink',
  segmentButtonActive: 'bg-surface font-bold text-ink! shadow-card',

  tabs: 'flex gap-1 border-b border-solid border-border',
  tabLink:
    '-mb-px border-b-2 border-solid border-transparent px-3 pt-2 pb-[9px] text-[14px] font-semibold text-ink-2 hover:text-ink hover:no-underline',
  tabLinkActive: 'border-b-ink! text-ink!',

  spinner:
    'size-4 animate-tl-spin rounded-[50%] border-2 border-solid border-soft-hover border-t-primary motion-reduce:animate-[tl-spin_2.4s_linear_infinite]',
  loadingRow: 'm-0 flex items-center justify-center gap-[10px] px-4 py-6 text-[13.5px] text-ink-3',
  // 骨架屏基元：--soft 底 + --sk-shine 高光，尺寸由使用方给宽高（docs/DESIGN_SYSTEM.md §9.8）
  skeleton:
    "relative block overflow-hidden rounded-xs bg-soft after:absolute after:inset-0 after:translate-x-[-100%] after:bg-[linear-gradient(90deg,transparent,var(--sk-shine),transparent)] after:content-[''] after:animate-tl-shimmer motion-reduce:after:animate-none",
  skeletonShapes: {
    line: 'h-3',
    title: 'h-[15px]',
    avatar: 'rounded-[50%]',
    block: '',
    pill: 'h-3.5 rounded-full',
  },
  empty: 'px-5 py-9 text-center text-ink-3',
  emptyIcon: 'm-0 mx-auto mb-[10px] text-ink-3',
  emptyStrong: 'mb-1 block text-[14.5px] text-ink',
  emptyText: 'm-0 text-[13px]',

  // 信息流：单列容器 + 分割线，列头吸顶（docs/DESIGN_SYSTEM.md §5.1、§9）
  feed: 'overflow-clip rounded-xl border border-solid border-border bg-surface shadow-card shell-down:rounded-none shell-down:shadow-none',
  feedHead:
    'sticky top-0 z-10 flex min-h-[54px] items-center gap-3 border-b border-solid border-border bg-glass px-5 py-[10px] backdrop-blur-[10px] shell-down:top-[50px] shell-down:min-h-[48px] shell-down:px-[14px] shell-down:py-2',
  feedTitle: 'm-0 text-[16.5px] font-extrabold tracking-[0.01em]',
  post: 'grid gap-[10px] border-b border-solid border-border px-5 py-4 last:border-b-0 shell-down:px-4 shell-down:py-[14px]',
  feedMore: 'grid place-items-center border-t border-solid border-border p-4',
  feedEnd:
    "flex items-center gap-3 px-5 py-[18px] text-[12.5px] text-ink-3 before:h-px before:flex-1 before:bg-border before:content-[''] after:h-px after:flex-1 after:bg-border after:content-['']",

  // 快速发布：默认折叠成一行，展开后是带焦点环的编辑卡（docs/DESIGN_SYSTEM.md §9）
  composer:
    'mx-3 my-[10px] rounded-lg border border-solid border-border px-[14px] py-3 shadow-card transition-[border-color,box-shadow] duration-[var(--dur-fast)] ease-std focus-within:border-primary focus-within:shadow-ring',
  composerClosed: 'border-b border-solid border-border px-5 py-[14px] shell-down:px-4 shell-down:py-3',
  composerTrigger: 'flex w-full items-center gap-3 text-left',
  composerPlaceholder:
    'flex h-10 flex-1 items-center rounded-full border border-solid border-border bg-surface-subtle px-4 text-[14.5px] text-ink-3 transition-[background,border-color,color] duration-[var(--dur-fast)] ease-std hover:border-soft-hover hover:bg-hover hover:text-ink-2',
  composerInput:
    'min-h-[92px] flex-1 resize-none border-0! bg-transparent! p-2 text-[15.5px]! leading-[1.7] focus:shadow-none!',
  composerTools: 'mt-2 flex flex-wrap items-center gap-1',
  composerActions: 'ml-auto flex flex-wrap items-center gap-2',
  // 可见性胶囊（docs/DESIGN_SYSTEM.md §6.2）：图标 + 文字 + 下拉箭头
  visButton:
    'inline-flex h-[30px] items-center gap-[6px] rounded-full border border-solid border-border bg-surface px-[10px] text-[13px] font-semibold text-ink-2 hover:bg-hover',
  toolButton:
    'flex size-[34px] items-center justify-center rounded-[8px] text-ink-3 transition-[background,color] duration-[var(--dur-fast)] ease-std hover:bg-hover hover:text-ink disabled:cursor-not-allowed disabled:opacity-[0.55]',

  // Toast：桌面右下、手机顶部（docs/DESIGN_SYSTEM.md §9.6）
  toastHost:
    'pointer-events-none fixed inset-x-0 top-3 z-[60] flex flex-col items-center gap-2 px-3 shell-up:inset-x-auto shell-up:top-auto shell-up:right-5 shell-up:bottom-5 shell-up:items-end shell-up:px-0',
  toast:
    'pointer-events-auto flex w-full max-w-[380px] items-start gap-[10px] rounded-lg border border-solid border-border bg-surface px-[14px] py-3 shadow-pop',
  toastIcon: 'mt-px text-ink-3',
  toastIconVariants: {
    success: 'text-green!',
    error: 'text-red!',
    warning: 'text-warning!',
    info: 'text-primary!',
  },
  toastText: 'min-w-0 flex-1',
  toastTitle: 'm-0 text-[13.5px] font-semibold leading-[1.5]',
  toastDesc: 'm-0 text-[12.5px] leading-[1.5] text-ink-2',
  toastAction:
    'h-[26px] flex-none rounded-sm px-2 text-[12.5px] font-semibold text-primary hover:bg-primary-soft',
  toastClose:
    'grid size-[26px] flex-none place-items-center rounded-sm text-ink-3 hover:bg-hover hover:text-ink',

  // 确认对话框：桌面居中、手机为底部面板（docs/DESIGN_SYSTEM.md §9.7）
  dialogScrim:
    'fixed inset-0 z-50 flex items-end justify-center bg-scrim backdrop-blur-[2px] shell-up:items-center shell-up:p-4',
  dialog:
    'relative max-h-[88%] w-full overflow-auto rounded-t-[20px] border border-solid border-border bg-surface shadow-modal shell-up:max-h-full shell-up:max-w-[460px] shell-up:rounded-2xl',
  // 宽版对话框：头像编辑等需要并排预览的弹层（docs/DESIGN_SYSTEM.md §9.12）
  dialogWide:
    'relative max-h-[88%] w-full overflow-auto rounded-t-[20px] border border-solid border-border bg-surface shadow-modal shell-up:max-h-full shell-up:max-w-[620px] shell-up:rounded-2xl',
  dialogHead: 'flex items-start gap-3 px-5 pt-5',
  dialogIcon: 'grid size-[38px] flex-none place-items-center rounded-md bg-soft text-ink-2',
  dialogIconDanger: 'bg-red-soft! text-red!',
  dialogTitle: 'm-0 text-[16px] font-bold leading-[1.4]',
  dialogBody: 'm-0 px-5 pt-[10px] pb-5 text-[14px] leading-[1.7] text-ink-2',
  dialogFoot:
    'flex justify-end gap-2 border-t border-solid border-border bg-surface-subtle px-5 pt-3 pb-[calc(12px_+_env(safe-area-inset-bottom,0px))] shell-up:pb-3',

  // 应用外壳：侧栏、账号卡、移动端顶栏 / 底栏 / 悬浮发布 / 「我的」面板（docs/DESIGN_SYSTEM.md §9、§9.5）
  navLabel: 'px-3 pb-1 text-[11.5px] font-bold tracking-[0.06em] text-ink-3',
  navItem:
    'relative flex h-9 items-center gap-[10px] rounded-md border border-solid border-transparent px-3 text-[14.5px] font-semibold text-ink-2 transition-[background,color,box-shadow,border-color] duration-[var(--dur-fast)] ease-std hover:bg-hover hover:text-ink hover:no-underline',
  navItemActive: 'border-border! bg-surface! text-ink! shadow-card [&_svg]:text-primary',
  navBadge:
    'ml-auto min-w-[20px] rounded-full bg-danger-bg px-[6px] text-center text-[11.5px] font-bold leading-[20px] text-danger-fg tabular-nums',
  sideSearch:
    'mx-0.5 mt-[10px] flex h-9 items-center gap-2 rounded-md border border-solid border-border bg-surface px-[10px] text-[13.5px] text-ink-3 shadow-card transition-[border-color,color] duration-[var(--dur-fast)] ease-std hover:border-soft-hover hover:text-ink-2 hover:no-underline',
  kbd: 'inline-grid h-[18px] min-w-[20px] place-items-center rounded-[5px] border border-solid border-border bg-surface-subtle px-[5px] text-[11px] font-semibold text-ink-3',
  iconButton:
    'grid size-[34px] flex-none place-items-center rounded-[8px] text-ink-3 transition-[background,color] duration-[var(--dur-fast)] ease-std hover:bg-hover hover:text-ink',
  account:
    'mt-[10px] flex items-center gap-[10px] rounded-lg px-2 py-2 transition-[background] duration-[var(--dur-fast)] ease-std hover:bg-hover',
  mobileTop:
    'hidden shell-down:sticky shell-down:top-0 shell-down:z-30 shell-down:flex shell-down:h-[50px] shell-down:items-center shell-down:gap-1 shell-down:border-b shell-down:border-solid shell-down:border-border shell-down:bg-glass shell-down:px-3 shell-down:backdrop-blur-[10px]',
  mobileTabs:
    'hidden shell-down:fixed shell-down:inset-x-0 shell-down:bottom-0 shell-down:z-40 shell-down:flex shell-down:border-t shell-down:border-solid shell-down:border-border shell-down:bg-glass shell-down:px-1 shell-down:pb-[env(safe-area-inset-bottom,0px)] shell-down:pt-[6px] shell-down:backdrop-blur-[10px]',
  mobileTab:
    'relative flex flex-1 flex-col items-center justify-center gap-[3px] py-1 text-[10.5px] text-ink-3 hover:no-underline',
  mobileTabActive: 'font-bold text-primary!',
  mobileTabBadge:
    'absolute left-[calc(50%+5px)] top-1 min-w-[16px] rounded-full bg-danger-bg px-1 text-center text-[10px] font-bold leading-4 text-danger-fg tabular-nums',
  fab: 'hidden shell-down:fixed shell-down:right-4 shell-down:bottom-[calc(58px_+_env(safe-area-inset-bottom,0px)_+_16px)] shell-down:z-40 shell-down:grid shell-down:size-[52px] shell-down:place-items-center shell-down:rounded-full shell-down:bg-btn-bg shell-down:text-btn-fg shell-down:shadow-pop shell-down:transition-transform shell-down:duration-[var(--dur-fast)] shell-down:ease-out shell-down:hover:bg-btn-hover shell-down:active:scale-95',
  sheetScrim: 'fixed inset-0 z-50 flex items-end bg-scrim backdrop-blur-[2px]',
  sheet:
    'max-h-[86%] w-full overflow-auto rounded-t-[20px] border-t border-solid border-border bg-surface pb-[env(safe-area-inset-bottom,0px)] shadow-modal',
  sheetItem:
    'flex flex-col items-center gap-1.5 rounded-md px-1 py-2.5 text-[12px] text-ink-2 hover:bg-hover hover:text-ink hover:no-underline',
  sheetItemIcon: 'grid size-11 place-items-center rounded-[14px] bg-soft text-ink-2',

  // 数据表格与筛选栏（docs/DESIGN_SYSTEM.md §9.10）；窄屏由 shell-down 转为卡片
  tableCard:
    'relative overflow-hidden rounded-xl border border-solid border-border bg-surface shadow-card shell-down:rounded-none shell-down:shadow-none',
  filterBar: 'flex flex-wrap items-center gap-2 border-b border-solid border-border px-4 py-3',
  filterInput: 'h-[34px]! w-auto! flex-[1_1_240px] min-w-[160px]',
  filterSelect: 'h-[34px]! w-auto! min-w-[116px] flex-none',
  filterCount: 'ml-auto text-[12.5px] text-ink-3 tabular-nums shell-down:ml-0 shell-down:basis-full',
  tableWrap: 'overflow-x-auto',
  table: 'w-full border-separate border-spacing-0 text-[13px]',
  thead: 'shell-down:hidden',
  th: 'sticky top-0 z-10 border-b border-solid border-border bg-surface-subtle px-[14px] py-[9px] text-left text-[12px] font-semibold whitespace-nowrap text-ink-3',
  thActions: 'sticky right-0 shadow-column',
  tr: 'group transition-[background] duration-[var(--dur-fast)] ease-std hover:bg-hover shell-down:block shell-down:border-b shell-down:border-solid shell-down:border-border shell-down:px-4 shell-down:py-3 shell-down:last:border-b-0',
  trSelected: 'bg-primary-soft! hover:bg-primary-soft!',
  td: 'border-b border-solid border-border px-[14px] py-[10px] align-middle text-ink-2 group-hover:bg-hover shell-down:flex shell-down:items-start shell-down:justify-between shell-down:gap-3 shell-down:border-0 shell-down:bg-transparent! shell-down:p-[3px]',
  tdActions:
    'sticky right-0 bg-surface shadow-column group-hover:bg-hover shell-down:static shell-down:justify-end shell-down:pt-2 shell-down:shadow-none',
  tdLabel: 'hidden text-[12px] text-ink-3 shell-down:inline',
  tdValue: 'min-w-0 shell-down:text-right',
  cellUser: 'flex items-center gap-2 font-semibold text-ink hover:no-underline',
  cellId: 'font-mono text-[12px] text-ink-3',
  cellClip: 'block max-w-[300px] overflow-hidden text-ellipsis whitespace-nowrap shell-down:max-w-[200px]',
  tableFoot:
    'flex items-center gap-3 border-t border-solid border-border bg-surface-subtle px-4 py-[10px] text-[12.5px] text-ink-3',
  bulkBar:
    'absolute bottom-[14px] left-1/2 z-10 flex -translate-x-1/2 items-center gap-[10px] rounded-lg bg-btn-bg px-[14px] py-2 text-[13px] whitespace-nowrap text-btn-fg shadow-pop',
  check: 'inline-flex items-center gap-2 text-[13.5px] text-ink-2',
  // 右侧抽屉：后台详情等次级内容（docs/DESIGN_SYSTEM.md §9.10）
  drawerScrim: 'fixed inset-0 z-50 flex justify-end bg-scrim backdrop-blur-[2px]',
  drawer: 'h-full w-full max-w-[560px] overflow-auto border-l border-solid border-border bg-surface shadow-modal',
  drawerHead:
    'sticky top-0 z-10 flex items-center gap-2 border-b border-solid border-border bg-glass px-4 py-3 backdrop-blur-[10px]',
  drawerTitle: 'text-[15px] font-bold',
  drawerBody: 'grid gap-4 p-4',

  // 表单吸底操作条（docs/DESIGN_SYSTEM.md §9.9）
  formActions:
    'sticky bottom-3 z-10 mt-4 flex items-center gap-[10px] rounded-lg border border-solid border-border bg-glass py-[10px] pr-3 pl-4 shadow-raised backdrop-blur-[10px] shell-down:bottom-[calc(58px_+_env(safe-area-inset-bottom,0px)_+_8px)]',
  formStatus: 'mr-auto text-[12.5px] text-ink-3',

  // 管理后台导航：桌面按分组换行，手机横向滚动（docs/DESIGN_SYSTEM.md §9.10）
  adminNav:
    'flex flex-wrap items-center gap-x-[18px] gap-y-1.5 rounded-xl border border-solid border-border bg-surface px-3 py-2 shadow-card shell-down:flex-nowrap shell-down:gap-[10px] shell-down:overflow-x-auto shell-down:rounded-none shell-down:shadow-none',
  adminGroup: 'flex items-center gap-0.5 shell-down:flex-none',
  adminGroupLabel: 'mr-1 text-[11.5px] font-bold tracking-[0.04em] text-ink-3',
  adminLink:
    'inline-flex h-[30px] items-center gap-1.5 whitespace-nowrap rounded-sm px-[10px] text-[13px] font-semibold text-ink-2 transition-[background,color] duration-[var(--dur-fast)] ease-std hover:bg-hover hover:text-ink hover:no-underline',
  adminLinkActive: 'bg-soft! text-ink!',

  // 互动按钮（docs/DESIGN_SYSTEM.md §6.4）：胶囊 + 计数；评论 / 转发 / 收藏悬停主色，点赞悬停红色
  act: 'inline-flex items-center gap-[5px] rounded-full px-[10px] py-[5px] text-[13px] text-ink-3 transition-[background,color] duration-[var(--dur-fast)] ease-std hover-not-disabled:bg-hover hover-not-disabled:text-ink disabled:cursor-not-allowed disabled:opacity-60',
  actPrimary:
    'inline-flex items-center gap-[5px] rounded-full px-[10px] py-[5px] text-[13px] text-ink-3 transition-[background,color] duration-[var(--dur-fast)] ease-std hover-not-disabled:bg-primary-soft! hover-not-disabled:text-primary! disabled:cursor-not-allowed disabled:opacity-60',
  actLike:
    'inline-flex items-center gap-[5px] rounded-full px-[10px] py-[5px] text-[13px] text-ink-3 transition-[background,color] duration-[var(--dur-fast)] ease-std hover-not-disabled:bg-red-soft! hover-not-disabled:text-red! disabled:cursor-not-allowed disabled:opacity-60',
  actSmall:
    'inline-flex items-center gap-[5px] rounded-full px-2 py-[3px] text-[12.5px] text-ink-3 transition-[background,color] duration-[var(--dur-fast)] ease-std hover-not-disabled:bg-hover hover-not-disabled:text-ink disabled:cursor-not-allowed disabled:opacity-60',
  actSmallPrimary:
    'inline-flex items-center gap-[5px] rounded-full px-2 py-[3px] text-[12.5px] text-ink-3 transition-[background,color] duration-[var(--dur-fast)] ease-std hover-not-disabled:bg-primary-soft! hover-not-disabled:text-primary! disabled:cursor-not-allowed disabled:opacity-60',
  actSmallLike:
    'inline-flex items-center gap-[5px] rounded-full px-2 py-[3px] text-[12.5px] text-ink-3 transition-[background,color] duration-[var(--dur-fast)] ease-std hover-not-disabled:bg-red-soft! hover-not-disabled:text-red! disabled:cursor-not-allowed disabled:opacity-60',
  // 已激活态：已赞为红色填充心形，已转发与已收藏为主色加粗
  actOnPrimary: 'font-semibold text-primary!',
  actOnLike: 'font-semibold text-red! [&_svg]:fill-current',
  actOnBookmark: 'font-semibold text-primary!',
  actPop: 'animate-tl-pop',

  infoList: 'm-0 grid grid-cols-[96px_minmax(0,1fr)] gap-x-4 gap-y-2 text-[13.5px]',
  infoTerm: 'text-ink-3',
  infoDetails: 'm-0 min-w-0 [word-break:break-word]',

  switch: 'inline-flex items-center gap-[10px]',
  switchInput:
    "relative m-0 h-6 w-10 flex-none cursor-pointer appearance-none rounded-full border border-solid border-border bg-soft-hover transition-[background,border-color] duration-[var(--dur-fast)] ease-std after:absolute after:top-[2px] after:left-[2px] after:size-[18px] after:rounded-[50%] after:border after:border-solid after:border-border after:bg-surface after:transition-[transform] after:duration-[var(--dur-fast)] after:ease-std after:content-[''] checked:border-green checked:bg-green checked:after:[transform:translateX(16px)] disabled:cursor-not-allowed disabled:opacity-[0.55]",
} as const

export type AlertKind = keyof typeof ui.alertVariants
