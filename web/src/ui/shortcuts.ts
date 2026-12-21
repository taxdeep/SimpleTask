// 全局快捷键基础设施（UI-KEY-004/005/007）。所有 useShortcut 共用模块级
// 注册表与单个 document keydown 监听；按 scope 分层，Dialog 只执行本层 handler。

import { useEffect, useRef } from 'react';

export interface ShortcutOptions {
  enabled?: boolean;
  allowInInput?: boolean;
}

interface ParsedCombo {
  ctrl: boolean;
  shift: boolean;
  alt: boolean;
  meta: boolean;
  key: string;
  canonical: string;
}

interface Registration {
  canonical: string;
  combo: ParsedCombo;
  handler: (e: KeyboardEvent) => void;
  allowInInput: boolean;
  scope: number;
}

// UI-KEY-005：Dialog 打开时只有这三类按键仍生效（Ctrl+Enter 的 e.key 即 Enter）。
const DIALOG_ALLOWED_KEYS = new Set(['escape', 'enter', 'tab']);

const registrations: Registration[] = [];
let scopeDepth = 0;
let listenerAttached = false;

// tsconfig 未引入 vite/client 类型，用带类型的断言避免 any（AI-RULE-033）。
const isDev = (import.meta as ImportMeta & { env?: { DEV?: boolean } }).env?.DEV === true;

function normalizeKey(key: string): string {
  const k = key.toLowerCase();
  if (k === 'esc') return 'escape';
  if (k === 'del') return 'delete';
  return k;
}

function parseCombo(combo: string): ParsedCombo | null {
  const parts = combo.split('+').map((s) => s.trim()).filter(Boolean);
  if (!parts.length) return null;
  let ctrl = false, shift = false, alt = false, meta = false;
  let keyPart: string | undefined;
  for (const part of parts) {
    const lower = part.toLowerCase();
    if (lower === 'ctrl' || lower === 'control') ctrl = true;
    else if (lower === 'shift') shift = true;
    else if (lower === 'alt') alt = true;
    else if (lower === 'meta' || lower === 'cmd') meta = true;
    else if (keyPart === undefined) keyPart = part;
    else return null; // 一个组合只能有一个主键
  }
  if (keyPart === undefined) return null;
  const key = normalizeKey(keyPart);
  const mods = [ctrl && 'Ctrl', alt && 'Alt', shift && 'Shift', meta && 'Meta'].filter(Boolean);
  return { ctrl, shift, alt, meta, key, canonical: [...mods, key].join('+') };
}

function matches(e: KeyboardEvent, c: ParsedCombo): boolean {
  return normalizeKey(e.key) === c.key
    && e.ctrlKey === c.ctrl
    && e.shiftKey === c.shift
    && e.altKey === c.alt
    && e.metaKey === c.meta;
}

function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  const tag = target.tagName;
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable;
}

function handleKeyDown(e: KeyboardEvent): void {
  // 输入法组字期间一律不处理（UI-KEY-004）。
  if (e.isComposing || e.keyCode === 229) return;
  // Dialog 屏蔽非白名单按键（UI-KEY-005）。
  if (scopeDepth > 0 && !DIALOG_ALLOWED_KEYS.has(normalizeKey(e.key))) return;

  const inInput = isEditableTarget(e.target);
  // 只执行当前 scope 层的注册：Dialog 打开时页面层快捷键整体失效。
  for (const reg of [...registrations]) {
    if (reg.scope !== scopeDepth) continue;
    if (inInput && !reg.allowInInput) continue;
    if (!matches(e, reg.combo)) continue;
    e.preventDefault();
    reg.handler(e);
  }
}

function attachListener(): void {
  if (listenerAttached || typeof document === 'undefined') return;
  document.addEventListener('keydown', handleKeyDown);
  listenerAttached = true;
}

function detachListenerIfEmpty(): void {
  if (registrations.length === 0 && listenerAttached && typeof document !== 'undefined') {
    document.removeEventListener('keydown', handleKeyDown);
    listenerAttached = false;
  }
}

// Dialog / ConfirmDialog 打开与关闭时调用，切换快捷键屏蔽层（UI-KEY-005）。
export function pushShortcutScope(): void {
  scopeDepth += 1;
}

export function popShortcutScope(): void {
  scopeDepth = Math.max(0, scopeDepth - 1);
}

export function useShortcut(
  combo: string,
  handler: (e: KeyboardEvent) => void,
  options: ShortcutOptions = {},
): void {
  const { enabled = true, allowInInput = false } = options;
  // handler 用 ref 保持最新，避免每次渲染都重新注册。
  const handlerRef = useRef(handler);
  handlerRef.current = handler;

  useEffect(() => {
    if (!enabled) return;
    const parsed = parseCombo(combo);
    if (!parsed) {
      if (isDev) console.error(`[useShortcut] invalid combo: "${combo}"`);
      return;
    }
    const scope = scopeDepth;
    if (isDev && registrations.some((r) => r.canonical === parsed.canonical && r.scope === scope)) {
      console.error(`[useShortcut] duplicate registration for "${combo}"`);
    }
    const reg: Registration = {
      canonical: parsed.canonical,
      combo: parsed,
      handler: (e) => handlerRef.current(e),
      allowInInput,
      scope,
    };
    registrations.push(reg);
    attachListener();
    return () => {
      const i = registrations.indexOf(reg);
      if (i >= 0) registrations.splice(i, 1);
      detachListenerIfEmpty();
    };
  }, [combo, enabled, allowInInput]);
}
