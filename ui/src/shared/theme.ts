import { toast } from './ui';
﻿const key = 'aide.appearance.v1';
const defaults = {
  'bg-base': '#09090b', 'bg-panel': '#0c0c0e', 'bg-sidebar': '#0f0f11',
  'bg-surface': '#121214', 'bg-field': '#0a0a0c', 'text': '#f4f4f5',
  'text-secondary': '#a1a1aa', 'accent': '#f4f4f5', 'accent-contrast': '#09090b',
  'border': '#27272a', 'red': '#ef4444', 'green': '#22c55e', 'blue': '#3b82f6',
};
type Token = keyof typeof defaults;
const tokens = Object.keys(defaults) as Token[];
const vscodeKeys: Record<Token, string> = {
  'bg-base': 'editor.background', 'bg-panel': 'panel.background',
  'bg-sidebar': 'sideBar.background', 'bg-surface': 'dropdown.background',
  'bg-field': 'input.background', text: 'foreground', 'text-secondary': 'descriptionForeground',
  accent: 'button.background', 'accent-contrast': 'button.foreground',
  border: 'panel.border', red: 'errorForeground', green: 'gitDecoration.addedResourceForeground',
  blue: 'textLink.foreground',
};
function load(): Partial<Record<Token, string>> {
  try { return JSON.parse(localStorage.getItem(key) || '{}') || {}; }
  catch { return {}; }
}
export function applyTheme() {
  document.documentElement.dataset.fileIcons = localStorage.getItem("aide.file-icons") === "language" ? "language" : "outline";
  const colors = load();
  for (const token of tokens) {
    const color = colors[token];
    if (typeof color === 'string' && /^#[0-9a-f]{6}$/i.test(color)) {
      document.documentElement.style.setProperty('--theme-' + token, color);
    } else document.documentElement.style.removeProperty('--theme-' + token);
  }
}
export function appearanceMarkup() {
  const colors = load();
  return '<label class="theme-row">File icons <select id="file-icons" class="composer-select" title="File icons"><option value="outline">Outline</option><option value="language"' +
    (localStorage.getItem('aide.file-icons') === 'language' ? ' selected' : '') +
    '>Language colors</option></select></label><div class="row"><h3>Workbench colors</h3><span class="spacer"></span><button class="ds-btn" id="reset-theme">Reset colors</button></div>' + tokens.map(token => {
    const saved = colors[token] || '';
    const value = /^#[0-9a-f]{6}$/i.test(saved) ? saved : defaults[token];
    return '<label class="theme-row">' + token.replaceAll('-', ' ') +
      '<input type="color" data-theme-color="' + token + '" value="' + value + '"></label>';
  }).join('') + '<div class="row"><label class="theme-import">Import VS Code color theme <input id="import-theme" type="file" accept=".json,application/json"></label></div>';
}
export function bindAppearance(root: ParentNode, signal: AbortSignal) {
  root.querySelectorAll<HTMLInputElement>('[data-theme-color]').forEach(input => {
    input.addEventListener('input', () => {
      localStorage.setItem(key, JSON.stringify({ ...load(), [input.dataset.themeColor!]: input.value }));
      applyTheme();
    }, { signal });
  });
  root.querySelector<HTMLSelectElement>('#file-icons')?.addEventListener('change', event => {
    localStorage.setItem('aide.file-icons', (event.currentTarget as HTMLSelectElement).value);
    applyTheme();
  }, { signal });
  const importPicker = root.querySelector<HTMLInputElement>('#import-theme');
  importPicker?.addEventListener('change', async () => {
    const file = importPicker.files?.[0];
    if (!file) return;
    try {
      if (file.size > 1024 * 1024) throw new Error('Theme exceeds 1 MB');
      const theme = JSON.parse(await file.text());
      const overrides: Partial<Record<Token, string>> = {};
      for (const token of tokens) {
        const value = theme.colors?.[vscodeKeys[token]];
        if (typeof value === 'string' && /^#[0-9a-f]{6}$/i.test(value)) overrides[token] = value;
      }
      if (!Object.keys(overrides).length) throw new Error('No supported workbench colors found');
      localStorage.setItem(key, JSON.stringify(overrides));
      applyTheme();
      root.querySelectorAll<HTMLInputElement>('[data-theme-color]').forEach(input => {
        const token = input.dataset.themeColor as Token;
        input.value = overrides[token] || defaults[token];
      });
      toast('Theme colors imported');
    } catch (error) {
      toast(String(error), 'error');
    } finally {
      importPicker.value = '';
    }
  }, { signal });
  root.querySelector('#reset-theme')?.addEventListener('click', () => {
    localStorage.removeItem(key);
    applyTheme();
    root.querySelectorAll<HTMLInputElement>('[data-theme-color]').forEach(input => {
      input.value = defaults[input.dataset.themeColor as Token];
    });
  }, { signal });
}
