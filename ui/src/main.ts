// Thin bridge to Wails v3 bound Go service (window.aideCall fallback supported).
type RPCResult<T> = { ok: true; data: T } | { ok: false; error: string };

async function call<T>(method: string, ...args: unknown[]): Promise<T> {
  const w = window as unknown as {
    wails?: { Call?: (name: string, ...a: unknown[]) => Promise<T> };
  };
  if (w.wails?.Call) {
    return w.wails.Call(`github.com/N1N4U/AIDE/internal/app.Service.${method}`, ...args);
  }
  const res = await fetch(`/api/${method}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ args })
  });
  const payload = (await res.json()) as RPCResult<T>;
  if (!payload.ok) throw new Error(payload.error);
  return payload.data;
}

type CodespaceEntry = { id: string; name: string; path: string; updated_at: string };
type GraphNode = { id: string; status: string; files?: string[]; edges_out?: string[]; last_checkpoint?: string; body: string };
type CommitRecord = { id: string; message: string; git_sha?: string; created_at: string; modified?: string[]; added?: string[]; deleted?: string[] };
type ThreadMeta = { id: string; title: string; active_nodes?: string[] };
type ProviderInfo = { id: string; name: string; binary: string; installed: boolean; version?: string };
type RoleConfig = { role: string; provider: string; model?: string; notes?: string };
type StatusResp = {
  codespace: { id: string; name: string };
  drift: { added?: string[]; modified?: string[]; deleted?: string[]; stale_nodes?: string[]; has_git: boolean; git_sha?: string };
  nodes: GraphNode[];
  index_toon: string;
  rules: { workflow: string; strict: boolean; pipeline?: string[]; body: string };
};

const state = {
  tab: 'graph' as 'graph' | 'files' | 'threads' | 'rules' | 'providers',
  codespaces: [] as CodespaceEntry[],
  activeDir: '',
  status: null as StatusResp | null,
  commits: [] as CommitRecord[],
  threads: [] as ThreadMeta[],
  files: [] as string[],
  selectedFile: '',
  fileContent: '',
  snapshot: '',
  rulesRaw: '',
  providers: [] as ProviderInfo[],
  roles: [] as RoleConfig[],
  version: '0.2.0',
  message: 'Ready',
  promptOut: ''
};

function esc(s: string): string {
  return s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c] || c));
}

async function refreshAll() {
  try {
    const info = await call<{ version: string }>('GetAppInfo');
    state.version = info.version;
    state.codespaces = (await call<CodespaceEntry[]>('ListCodespaces')) || [];
    state.providers = (await call<ProviderInfo[]>('DetectProviders')) || [];
    if (!state.activeDir && state.codespaces.length > 0) {
      state.activeDir = state.codespaces[0].path;
    }
    if (state.activeDir) {
      state.status = await call<StatusResp>('GetStatus', state.activeDir);
      state.commits = (await call<CommitRecord[]>('ListCommits', state.activeDir)) || [];
      state.threads = (await call<ThreadMeta[]>('ListThreads', state.activeDir)) || [];
      state.files = (await call<string[]>('ListFiles', state.activeDir)) || [];
      state.rulesRaw = await call<string>('ReadCodespaceRulesRaw', state.activeDir);
      state.roles = (await call<RoleConfig[]>('LoadRoles', state.activeDir)) || [];
    }
  } catch (e) {
    state.message = String(e);
  }
  render();
}

function renderMainPane(): string {
  if (!state.activeDir) {
    return `<div class="card"><b>Welcome to AIDE</b><p style="color:var(--muted)">Initialize or open a codespace folder from the top bar to start managing Context Git, rules, threads, and local AI CLIs.</p></div>`;
  }
  if (state.tab === 'graph') {
    const nodes = state.status?.nodes || [];
    return `
      <div class="row">
        <input id="node-id" placeholder="node id (e.g. auth)" />
        <input id="node-files" placeholder="files (comma-separated relative paths)" />
        <button class="primary" id="btn-add-node">Save Node</button>
        <button id="btn-snapshot">Build Snapshot</button>
      </div>
      <div class="row">
        <input id="node-body" placeholder="Concise intent, invariants, decisions..." />
      </div>
      <h3>Index (TOON)</h3>
      <pre class="code">${esc(state.status?.index_toon || 'nodes[0]{id,status,files,deps,checkpoint}:')}</pre>
      ${nodes.map((n) => `
        <div class="card">
          <div class="row"><b>${esc(n.id)}</b><span class="badge ${esc(n.status)}">${esc(n.status)}</span><span class="spacer"></span><span style="color:var(--muted)">${esc(n.last_checkpoint || '-')}</span></div>
          <div style="color:var(--muted);margin-bottom:6px">${esc((n.files || []).join(', ') || 'no files')}</div>
          <pre class="code">${esc(n.body || '')}</pre>
        </div>
      `).join('')}
      ${state.snapshot ? `<h3>Snapshot (.ai/snapshot.md)</h3><pre class="code">${esc(state.snapshot)}</pre>` : ''}
    `;
  }
  if (state.tab === 'files') {
    return `
      <div class="row">
        <span style="color:var(--muted)">${esc(state.selectedFile || 'Select a file from the left sidebar')}</span>
        <span class="spacer"></span>
        ${state.selectedFile ? `<button class="primary" id="btn-save-file">Save File</button>` : ''}
      </div>
      <textarea id="file-editor" rows="24">${esc(state.fileContent)}</textarea>
    `;
  }
  if (state.tab === 'threads') {
    return `
      <div class="row">
        <input id="thread-id" placeholder="thread-id (e.g. auth-jwt)" />
        <input id="thread-title" placeholder="Thread title" />
        <button class="primary" id="btn-add-thread">Create Thread</button>
      </div>
      ${(state.threads || []).map((t) => `
        <div class="card">
          <div class="row"><b>${esc(t.title || t.id)}</b><span class="badge">${esc(t.id)}</span><span class="spacer"></span>
            <button data-handoff="${esc(t.id)}">Generate Handoff</button>
          </div>
        </div>
      `).join('')}
      <div class="card">
        <h3>Run Local AI Provider Prompt</h3>
        <div class="row">
          <select id="run-provider">${state.providers.map((p) => `<option value="${esc(p.id)}">${esc(p.name)} (${p.installed ? 'ready' : 'missing'})</option>`).join('')}</select>
          <select id="run-role">${state.roles.map((r) => `<option value="${esc(r.role)}">${esc(r.role)}</option>`).join('')}</select>
        </div>
        <textarea id="run-prompt" rows="4" placeholder="Enter task prompt (backend auto-checkpoints on completion)..."></textarea>
        <div class="row" style="margin-top:8px"><button class="primary" id="btn-run-prompt">Run Prompt</button></div>
        ${state.promptOut ? `<pre class="code">${esc(state.promptOut)}</pre>` : ''}
      </div>
    `;
  }
  if (state.tab === 'rules') {
    return `
      <div class="row">
        <span>Workflow: <b>${esc(state.status?.rules.workflow || 'default')}</b></span>
        <span class="badge ${state.status?.rules.strict ? 'stale' : ''}">${state.status?.rules.strict ? 'strict: true' : 'warn mode'}</span>
        <span class="spacer"></span>
        <button class="primary" id="btn-save-rules">Save .ai/rules.md</button>
      </div>
      <textarea id="rules-editor" rows="20">${esc(state.rulesRaw)}</textarea>
    `;
  }
  return `
    <h3>Detected Official Local CLIs (BYOS)</h3>
    ${state.providers.map((p) => `
      <div class="card row">
        <b>${esc(p.name)}</b><span style="color:var(--muted)">(${esc(p.binary)})</span>
        <span class="spacer"></span>
        <span class="badge ${p.installed ? 'fresh' : 'missing'}">${p.installed ? esc(p.version || 'installed') : 'not found'}</span>
      </div>
    `).join('')}
    <h3>Role Routing Presets</h3>
    ${state.roles.map((r) => `
      <div class="card row">
        <b>${esc(r.role)}</b><span class="badge">${esc(r.provider)} / ${esc(r.model || 'default')}</span>
        <span class="spacer"></span><span style="color:var(--muted)">${esc(r.notes || '')}</span>
      </div>
    `).join('')}
  `;
}

function render() {
  const root = document.getElementById('app')!;
  const drift = state.status?.drift;
  const changed = (drift?.added?.length || 0) + (drift?.modified?.length || 0) + (drift?.deleted?.length || 0);

  root.innerHTML = `
    <div class="shell">
      <header class="topbar">
        <span class="brand">AIDE</span>
        <input id="cs-path" style="width:280px" value="${esc(state.activeDir)}" placeholder="Codespace path (e.g. D:\\Project\\AIDE)" />
        <button id="btn-init-cs" class="primary">Open / Init</button>
        <button id="btn-relocate-cs">Relocate</button>
        <span class="spacer"></span>
        <button id="btn-checkpoint">Checkpoint (${changed})</button>
        <span class="badge">v${esc(state.version)}</span>
      </header>
      <div class="workspace">
        <aside class="sidebar">
          <h3>Codespaces</h3>
          ${state.codespaces.map((c) => `
            <div class="list-item ${c.path === state.activeDir ? 'active' : ''}" data-cs="${esc(c.path)}">
              <span>${esc(c.name)}</span>
            </div>
          `).join('') || '<div style="color:var(--muted)">None registered</div>'}
          <h3>Files</h3>
          ${state.files.slice(0, 60).map((f) => `
            <div class="list-item ${f === state.selectedFile ? 'active' : ''}" data-file="${esc(f)}">
              <span style="overflow:hidden;text-overflow:ellipsis">${esc(f)}</span>
            </div>
          `).join('')}
        </aside>
        <main class="main">
          <nav class="tabs">
            ${(['graph', 'files', 'threads', 'rules', 'providers'] as const).map((t) =>
              `<button class="tab ${state.tab === t ? 'active' : ''}" data-tab="${t}">${t.toUpperCase()}</button>`
            ).join('')}
          </nav>
          <section class="pane">${renderMainPane()}</section>
        </main>
        <aside class="inspector">
          <h3>Context Git Checkpoints</h3>
          ${state.commits.slice().reverse().slice(0, 12).map((c) => `
            <div class="card">
              <div class="row"><b>${esc(c.id)}</b>${c.git_sha ? `<span class="badge">${esc(c.git_sha)}</span>` : ''}</div>
              <div style="color:var(--muted)">${esc(c.message)}</div>
            </div>
          `).join('') || '<div style="color:var(--muted)">No checkpoints yet</div>'}
          <h3>Drift Status</h3>
          <div class="card">
            <div>Git: <b>${drift?.has_git ? esc(drift.git_sha || 'yes') : 'hash-only mode'}</b></div>
            <div>Changed: <b>${changed}</b> file(s)</div>
            <div>Stale nodes: <b>${drift?.stale_nodes?.length || 0}</b></div>
          </div>
        </aside>
      </div>
      <footer class="statusbar">
        <span>${esc(state.message)}</span>
        <span class="spacer"></span>
        <span>${esc(state.status?.codespace.id || '')}</span>
      </footer>
    </div>
  `;

  root.querySelectorAll<HTMLElement>('[data-tab]').forEach((el) =>
    el.addEventListener('click', () => { state.tab = el.dataset.tab as typeof state.tab; render(); })
  );
  root.querySelectorAll<HTMLElement>('[data-cs]').forEach((el) =>
    el.addEventListener('click', async () => { state.activeDir = el.dataset.cs || ''; await refreshAll(); })
  );
  root.querySelectorAll<HTMLElement>('[data-file]').forEach((el) =>
    el.addEventListener('click', async () => {
      const rel = el.dataset.file || '';
      state.selectedFile = rel;
      state.fileContent = await call<string>('ReadFile', state.activeDir, rel);
      state.tab = 'files';
      render();
    })
  );
  root.querySelector('#btn-init-cs')?.addEventListener('click', async () => {
    const dir = (root.querySelector('#cs-path') as HTMLInputElement).value.trim();
    if (!dir) return;
    await call('InitCodespace', dir, '');
    state.activeDir = dir;
    state.message = `Opened codespace ${dir}`;
    await refreshAll();
  });
  root.querySelector('#btn-relocate-cs')?.addEventListener('click', async () => {
    const dir = (root.querySelector('#cs-path') as HTMLInputElement).value.trim();
    if (!dir) return;
    await call('RelocateCodespace', dir);
    state.activeDir = dir;
    state.message = `Relocated codespace to ${dir}`;
    await refreshAll();
  });
  root.querySelector('#btn-checkpoint')?.addEventListener('click', async () => {
    if (!state.activeDir) return;
    const cp = await call<CommitRecord>('Checkpoint', state.activeDir, 'manual UI checkpoint', []);
    state.message = `Recorded ${cp.id}`;
    await refreshAll();
  });
  root.querySelector('#btn-add-node')?.addEventListener('click', async () => {
    const id = (root.querySelector('#node-id') as HTMLInputElement).value.trim();
    const files = (root.querySelector('#node-files') as HTMLInputElement).value.split(',').map((s) => s.trim()).filter(Boolean);
    const body = (root.querySelector('#node-body') as HTMLInputElement).value;
    if (!id) return;
    await call('SaveNode', state.activeDir, id, files, [], body);
    state.message = `Saved node ${id}`;
    await refreshAll();
  });
  root.querySelector('#btn-snapshot')?.addEventListener('click', async () => {
    state.snapshot = await call<string>('BuildSnapshot', state.activeDir, 'code');
    state.message = 'Rebuilt .ai/snapshot.md';
    render();
  });
  root.querySelector('#btn-save-file')?.addEventListener('click', async () => {
    const content = (root.querySelector('#file-editor') as HTMLTextAreaElement).value;
    await call('WriteFile', state.activeDir, state.selectedFile, content);
    state.message = `Saved ${state.selectedFile}`;
    await refreshAll();
  });
  root.querySelector('#btn-save-rules')?.addEventListener('click', async () => {
    const content = (root.querySelector('#rules-editor') as HTMLTextAreaElement).value;
    await call('SaveCodespaceRulesRaw', state.activeDir, content);
    state.message = 'Saved .ai/rules.md';
    await refreshAll();
  });
  root.querySelector('#btn-add-thread')?.addEventListener('click', async () => {
    const id = (root.querySelector('#thread-id') as HTMLInputElement).value.trim();
    const title = (root.querySelector('#thread-title') as HTMLInputElement).value.trim();
    if (!id) return;
    await call('CreateThread', state.activeDir, id, title || id, []);
    state.message = `Created thread ${id}`;
    await refreshAll();
  });
  root.querySelectorAll<HTMLElement>('[data-handoff]').forEach((el) =>
    el.addEventListener('click', async () => {
      const tid = el.dataset.handoff || '';
      const md = await call<string>('BuildHandoff', state.activeDir, tid, 'Resume task cleanly', 'code', 'Continue from pending diff', []);
      state.promptOut = md;
      state.message = `Generated handoff.md for ${tid}`;
      render();
    })
  );
  root.querySelector('#btn-run-prompt')?.addEventListener('click', async () => {
    const provider = (root.querySelector('#run-provider') as HTMLSelectElement).value;
    const role = (root.querySelector('#run-role') as HTMLSelectElement).value;
    const prompt = (root.querySelector('#run-prompt') as HTMLTextAreaElement).value.trim();
    if (!prompt) return;
    state.message = `Running ${provider} (${role})...`;
    render();
    try {
      state.promptOut = await call<string>('RunProviderPrompt', state.activeDir, provider, role, prompt);
      state.message = `Completed ${provider} (${role}) + auto-checkpoint`;
    } catch (e) {
      state.promptOut = String(e);
      state.message = `Provider error: ${e}`;
    }
    await refreshAll();
  });
}

void refreshAll();
