// 视口断点（10 §1）：只按 CSS 像素的 window.innerWidth/innerHeight 判断，
// 不读取 devicePixelRatio（显示缩放与浏览器缩放已折算进 CSS px）。

type ViewportWidth = 'wide' | 'standard' | 'narrow';
type ViewportHeight = 'tall' | 'short';

interface Viewport {
  width: ViewportWidth;
  height: ViewportHeight;
}

const WIDE_MIN = 1600;
const STANDARD_MIN = 1280;
const TALL_MIN = 720;

function measure(): Viewport {
  const w = window.innerWidth;
  const h = window.innerHeight;
  // < 1024 属 below-min（UI-RESP-004），由 #root 最小尺寸兜底；data-vw
  // 仍取三档中的最窄档，不新增规范之外的取值。
  const width: ViewportWidth = w >= WIDE_MIN ? 'wide' : w >= STANDARD_MIN ? 'standard' : 'narrow';
  const height: ViewportHeight = h >= TALL_MIN ? 'tall' : 'short';
  return { width, height };
}

function write(v: Viewport): void {
  const el = document.documentElement;
  el.setAttribute('data-vw', v.width);
  el.setAttribute('data-vh', v.height);
}

// 挂载前写一次，保证首屏即有断点属性。
export function initViewport(): void {
  write(measure());
}
