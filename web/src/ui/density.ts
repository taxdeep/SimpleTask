// 密度状态：默认 Compact（UI-DENSITY-001）；视口过矮时强制 Compact
// （UI-DENSITY-004）。强制逻辑不覆盖用户偏好，视口恢复后自动还原。

export type Density = 'compact' | 'comfortable';

const STORAGE_KEY = 'citus.ui.density';
const FORCE_COMPACT_BELOW_PX = 720; // UI-DENSITY-004 / UI-RESP-010

// 供 TASK-030 的用户菜单判断 Comfortable 是否可选（禁用时提示 ui.density.forcedCompact）。
export function isComfortableAvailable(): boolean {
  return window.innerHeight >= FORCE_COMPACT_BELOW_PX;
}

export function readDensity(): Density {
  try {
    return localStorage.getItem(STORAGE_KEY) === 'comfortable' ? 'comfortable' : 'compact';
  } catch {
    return 'compact';
  }
}

export function writeDensity(density: Density): void {
  try {
    localStorage.setItem(STORAGE_KEY, density);
  } catch {
    // 存储不可用时只影响持久化，本次会话的密度仍生效。
  }
  applyDensity();
}

// 生效密度：视口高度不足时无论偏好如何都用 Compact。
export function effectiveDensity(): Density {
  return isComfortableAvailable() ? readDensity() : 'compact';
}

export function applyDensity(): void {
  document.documentElement.setAttribute('data-density', effectiveDensity());
}

let initialized = false;
let frame = 0;

function scheduleApply(): void {
  if (frame) return;
  frame = requestAnimationFrame(() => {
    frame = 0;
    applyDensity();
  });
}

// 启动时写入 data-density，并在视口高度跨越阈值时重算（UI-DENSITY-004）。
export function initDensity(): void {
  if (initialized) return;
  initialized = true;
  applyDensity();
  window.addEventListener('resize', scheduleApply);
}
