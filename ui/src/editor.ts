import { basicSetup, EditorView } from 'codemirror';
import { javascript } from '@codemirror/lang-javascript';
import { json } from '@codemirror/lang-json';
import { css } from '@codemirror/lang-css';
import { html } from '@codemirror/lang-html';
import { markdown } from '@codemirror/lang-markdown';

let current: { host: HTMLElement; key: string; view: EditorView } | undefined;
const workbench = EditorView.theme({
  '&': { height: '100%', backgroundColor: 'var(--theme-bg-base)', color: 'var(--theme-text)' },
  '.cm-gutters': { backgroundColor: 'var(--theme-bg-panel)', color: 'var(--theme-text-secondary)', borderColor: 'var(--theme-border)' },
  '.cm-activeLine, .cm-activeLineGutter': { backgroundColor: 'var(--theme-bg-hover)' },
  '.cm-content': { caretColor: 'var(--theme-accent)' },
  '.cm-cursor': { borderLeftColor: 'var(--theme-accent)' },
  '.cm-panels': { backgroundColor: 'var(--theme-bg-surface)', color: 'var(--theme-text)' },
}, { dark: true });

function language(path: string) {
  const extension = path.split('.').pop()?.toLowerCase();
  switch (extension) {
    case 'ts': case 'tsx': case 'js': case 'jsx':
      return javascript({ typescript: extension.startsWith('ts'), jsx: extension.endsWith('x') });
    case 'json': return json();
    case 'css': return css();
    case 'html': return html();
    case 'md': return markdown();
    default: return [];
  }
}

export function mountEditor(host: HTMLElement | null, key: string, file?: { path: string; content: string }) {
  if (current && current.host === host && current.key === key) return;
  current?.view.destroy();
  current = undefined;
  if (!host || !file) return;
  const view = new EditorView({
    parent: host,
    doc: file.content,
    extensions: [basicSetup, workbench, language(file.path), EditorView.updateListener.of(update => {
      if (update.docChanged) file.content = update.state.doc.toString();
    })],
  });
  current = { host, key, view };
}
