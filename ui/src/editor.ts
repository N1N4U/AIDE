import { basicSetup, EditorView } from 'codemirror';
import { javascript } from '@codemirror/lang-javascript';
import { json } from '@codemirror/lang-json';
import { css } from '@codemirror/lang-css';
import { html } from '@codemirror/lang-html';
import { markdown } from '@codemirror/lang-markdown';
import { tags } from '@lezer/highlight';
import { HighlightStyle, syntaxHighlighting, StreamLanguage } from '@codemirror/language';
import { cpp, java, csharp } from '@codemirror/legacy-modes/mode/clike';
import { go } from '@codemirror/legacy-modes/mode/go';
import { python } from '@codemirror/legacy-modes/mode/python';
import { rust } from '@codemirror/legacy-modes/mode/rust';
import { yaml } from '@codemirror/legacy-modes/mode/yaml';
import { toml } from '@codemirror/legacy-modes/mode/toml';
import { shell } from '@codemirror/legacy-modes/mode/shell';
import { standardSQL } from '@codemirror/legacy-modes/mode/sql';

const extraLanguages = {
  go, py: python, rs: rust, yaml, yml: yaml, toml, sh: shell, bash: shell,
  sql: standardSQL, c: cpp, cpp, h: cpp, hpp: cpp, java, cs: csharp,
};

let current: { host: HTMLElement; key: string; view: EditorView } | undefined;
const workbench = EditorView.theme({
  '&': { height: '100%', backgroundColor: 'var(--theme-bg-base)', color: 'var(--theme-text)' },
  '.cm-gutters': { backgroundColor: 'var(--theme-bg-panel)', color: 'var(--theme-text-secondary)', borderColor: 'var(--theme-border)' },
  '.cm-activeLine, .cm-activeLineGutter': { backgroundColor: 'var(--theme-bg-hover)' },
  '.cm-content': { caretColor: 'var(--theme-accent)' },
  '.cm-cursor': { borderLeftColor: 'var(--theme-accent)' },
  '.cm-panels': { backgroundColor: 'var(--theme-bg-surface)', color: 'var(--theme-text)' },
}, { dark: true });

const darkSyntax = HighlightStyle.define([
  { tag: [tags.keyword, tags.controlKeyword, tags.moduleKeyword], color: '#c586c0' },
  { tag: [tags.string, tags.special(tags.string), tags.regexp], color: '#ce9178' },
  { tag: [tags.comment, tags.lineComment, tags.blockComment], color: '#8ba66d' },
  { tag: [tags.number, tags.bool, tags.null], color: '#b5cea8' },
  { tag: [tags.variableName, tags.propertyName], color: '#9cdcfe' },
  { tag: [tags.function(tags.variableName), tags.function(tags.propertyName)], color: '#dcdcaa' },
  { tag: [tags.typeName, tags.className, tags.namespace], color: '#4ec9b0' },
  { tag: [tags.operator, tags.punctuation], color: '#d4d4d4' },
]);

function language(path: string) {
  const extension = path.split('.').pop()?.toLowerCase();
  switch (extension) {
    case 'ts': case 'tsx': case 'js': case 'jsx':
      return javascript({ typescript: extension.startsWith('ts'), jsx: extension.endsWith('x') });
    case 'json': return json();
    case 'css': return css();
    case 'html': return html();
    case 'md': return markdown();
    default: {
      const parser = extension && Object.hasOwn(extraLanguages, extension)
        ? extraLanguages[extension as keyof typeof extraLanguages] : undefined;
      return parser ? StreamLanguage.define(parser) : [];
    }
  }
}

export function mountEditor(host: HTMLElement | null, key: string, file?: { path: string; content: string }, onChange?: () => void) {
  if (current && current.host === host && current.key === key) return;
  current?.view.destroy();
  current = undefined;
  if (!host || !file) return;
  const view = new EditorView({
    parent: host,
    doc: file.content,
    extensions: [basicSetup, workbench, syntaxHighlighting(darkSyntax), language(file.path), EditorView.updateListener.of(update => {
      if (update.docChanged) {
        file.content = update.state.doc.toString();
        onChange?.();
      }
    })],
  });
  current = { host, key, view };
}
