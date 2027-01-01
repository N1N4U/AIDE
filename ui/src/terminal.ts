import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import '@xterm/xterm/css/xterm.css';

type RPC = <T>(method: string, ...args: unknown[]) => Promise<T>;
type View = { container: HTMLElement; terminal: Terminal; fit: FitAddon; observer: ResizeObserver; close: () => void };
const views = new Map<string, View>();

export function mountTerminal(host: HTMLElement, key: string, dir: string, call: RPC, folder = ".", worktree = "") {
  let view = views.get(key);
  if (!view) {
    const container = document.createElement('div');
    container.className = 'native-terminal';
    const terminal = new Terminal({ cursorBlink: true, fontSize: 13, scrollback: 5000 });
    const fit = new FitAddon();
    terminal.loadAddon(fit);
    host.replaceChildren(container);
    terminal.open(container);
    const observer = new ResizeObserver(() => {
      if (container.isConnected && container.clientHeight > 0) fit.fit();
    });
    observer.observe(container);
    let closed = false;
    let timer: number | undefined;
    let writes = Promise.resolve<unknown>(undefined);
    const connection = call<string>('OpenWorkspaceTerminal', dir, folder, worktree);
    const report = (error: unknown) => { if (!closed) terminal.writeln('\r\n' + String(error)); };
    terminal.onData(data => {
      writes = writes.then(async () => {
        if (closed) return;
        const id = await connection;
        for (let start = 0; start < data.length; start += 16000) {
          await call('WriteTerminal', id, data.slice(start, start + 16000));
        }
      }).catch(report);
    });
    terminal.onResize(({ cols, rows }) => {
      if (!closed) void connection.then(id => call('ResizeTerminal', id, cols, rows)).catch(report);
    });
    const read = async (id: string) => {
      if (closed) return;
      try {
        const output = await call<{ data: string | null; exited: boolean }>('ReadTerminal', id);
        if (closed) return;
        if (output.data) terminal.write(Uint8Array.from(atob(output.data), char => char.charCodeAt(0)));
        if (!output.exited) timer = window.setTimeout(() => void read(id), 85);
        else terminal.writeln('\r\n[Shell exited]');
      } catch (error) { report(error); }
    };
    void connection.then(id => {
      if (closed) return;
      void call('ResizeTerminal', id, terminal.cols, terminal.rows).catch(report);
      void read(id);
    }).catch(report);
    view = { container, terminal, fit, observer, close() {
      closed = true;
      window.clearTimeout(timer);
      observer.disconnect();
      terminal.dispose();
      container.remove();
      void connection.then(id => call('CloseTerminal', id)).catch(() => {});
    } };
    views.set(key, view);
  }
  if (view.container.parentElement !== host) host.replaceChildren(view.container);
  view.fit.fit();
}

export function closeTerminal(key: string) {
  views.get(key)?.close();
  views.delete(key);
}

export function clearTerminal(key: string) { views.get(key)?.terminal.clear(); }
