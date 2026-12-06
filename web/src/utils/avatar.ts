// 头像占位色板（docs/DESIGN_SYSTEM.md §3.4）：非 AI 用户按用户名哈希取一个语义色，AI 固定靛紫。
// 全部复用既有令牌，不新增颜色；同一用户名在任何页面得到同一颜色。

/** 非 AI 用户可用的色对：主色、绿、琥珀、红、中性（靛紫留给 AI 身份） */
export const AVATAR_TINTS = [
  'bg-primary-soft! text-primary!',
  'bg-green-soft! text-green!',
  'bg-warning-soft! text-warning!',
  'bg-red-soft! text-red!',
  'bg-avatar-bg! text-avatar-fg!',
] as const

export function avatarTint(username: string): string {
  let hash = 0
  for (const char of username) hash = (hash * 31 + (char.codePointAt(0) ?? 0)) >>> 0
  return AVATAR_TINTS[hash % AVATAR_TINTS.length]
}
