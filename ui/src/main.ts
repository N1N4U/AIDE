import { marked } from 'marked';
import DOMPurify from 'dompurify';
import morphdom from 'morphdom';
import { enhanceSelects, toast, installOverlayKeys, requestDialog } from './shared/ui';
import { appearanceMarkup, applyTheme, bindAppearance } from './shared/theme';
const desktopRuntime = '/wails/runtime.js';
void import(/* @vite-ignore */ desktopRuntime).catch(() => {});
// AIDE — 1:1 Hex Panel UI with Chat & Code modes

type RPCResult<T> = { ok: true; data: T } | { ok: false; error: string };

async function call<T>(method: string, ...args: unknown[]): Promise<T> {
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
type ThreadMeta = { pinned?: boolean; unread?: boolean; archived?: boolean; deleted?: boolean; retitle?: boolean; id: string; title: string; parent_id?: string; active_nodes?: string[] };
type ProviderInfo = { id: string; name: string; binary: string; installed: boolean; version?: string; supports_resume?: boolean; supports_approvals?: boolean; supports_catalog?: boolean; supports_effort?: boolean; supports_permissions?: boolean };
type ProviderEnvVar = { name: string; value: string; sensitive?: boolean };
type ProviderInstance = {
  id: string;
  driver: string;
  display_name: string;
  enabled: boolean;
  usage_access: boolean;
  binary_path?: string;
  home_dir?: string;
  server_url?: string;
  server_password?: string;
  sign_in_method?: string;
  env?: ProviderEnvVar[];
  custom_models?: string[];
  accent_color?: string;
};
type ProviderInstanceView = ProviderInstance & {
  binary: string;
  protocol: string;
  installed: boolean;
  resolved_path?: string;
  version?: string;
  supports_resume?: boolean;
  supports_approvals?: boolean;
  supports_catalog?: boolean;
  supports_effort?: boolean;
  supports_permissions?: boolean;
  model_count: number;
  account?: string;
  is_default: boolean;
};
type ProviderInstancesResp = { instances: ProviderInstanceView[]; checked_at: string; environment: string };
type CachedCatalogsResp = { updated_at: string; catalogs: Record<string, ProviderCatalog> };
type UsageWindow = { id: string; group?: string; kind: string; label: string; used_percent: number; left_percent: number; window_duration_mins?: number; resets_at?: string };
type ProviderUsage = { instance_id: string; driver: string; display_name: string; available: boolean; plan?: string; message?: string; checked_at: string; windows?: UsageWindow[] };
type StageState = { stage: string; role?: string; provider?: string; status: string; summary?: string; tokens_est?: number };
type PipelineResult = { workflow: string; strict: boolean; passed: boolean; stopped_at?: string; stages: StageState[]; checkpoint_id?: string; raw_tokens_est: number; lean_tokens_est: number };
type RoleConfig = { role: string; provider: string; model?: string; notes?: string };
type ShellResult = { command: string; exit_code: number; output: string; fts_ref?: string };
type UpdateResult = { current_version: string; latest_version: string; update_available: boolean; download_url?: string; notes?: string };
type StatusResp = {
  codespace: { id: string; name: string };
  drift: { added?: string[]; modified?: string[]; deleted?: string[]; stale_nodes?: string[]; has_git: boolean; git_sha?: string };
  nodes: GraphNode[];
  index_toon: string;
  rules: { workflow: string; strict: boolean; pipeline?: string[]; body: string };
};

type ChatMsg = { activity?: string[]; thinking?: string; attachments?: string[]; id: string; role: 'user' | 'assistant'; text: string; provider?: string; agentRole?: string; time: string };
type OpenTab = { untitled?: boolean; path: string; content: string; original: string };
type TreeNode = { name: string; path: string; isDir: boolean; children: TreeNode[] };
type LayoutSettings = { sidebar_width: number; side_width: number; explorer_width: number; chat_ratio: number; editor_ratio: number };
type PanelSettings = { show_terminal: boolean; show_editor: boolean; show_explorer: boolean };
type PermissionMode = 'supervised' | 'auto_accept_edits' | 'auto' | 'full_access';
type GlobalSettings = { mode: 'chat' | 'code'; permission_mode: PermissionMode; auto_update?: boolean; sidebar_collapsed: boolean; side_tab: 'terminal' | 'graph' | 'checkpoints' | 'rules'; panels: PanelSettings; layout: LayoutSettings };

const DEFAULT_PANELS: PanelSettings = { show_terminal: true, show_editor: true, show_explorer: true };

const PERM_MODES: { id: PermissionMode; label: string; desc: string; icon: string }[] = [
  { id: 'supervised', label: 'Supervised', desc: 'Ask before commands and file changes.', icon: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/></svg>` },
  { id: 'auto_accept_edits', label: 'Auto-accept edits', desc: 'Auto-approve edits, ask before other actions.', icon: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z"/></svg>` },
  { id: 'auto', label: 'Auto', desc: 'Supported providers approve routine actions; others still ask.', icon: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><path d="m9 12 2 2 4-4"/></svg>` },
  { id: 'full_access', label: 'Full access', desc: 'Allow commands and edits without prompts.', icon: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><line x1="4" y1="4" x2="20" y2="20"/></svg>` },
];

const DEFAULT_LAYOUT: LayoutSettings = {
  sidebar_width: 244,
  side_width: 390,
  explorer_width: 236,
  chat_ratio: 0.44,
  editor_ratio: 0.68
};

const icons = {
  panelClose: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="3"/><line x1="9" y1="3" x2="9" y2="21"/><path d="m16 15-3-3 3-3"/></svg>`,
  plus: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>`,
  search: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><circle cx="11" cy="11" r="7"/><line x1="20" y1="20" x2="16.2" y2="16.2"/></svg>`,
  settings: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h.01a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51h.01a1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v.01a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>`,
  chevron: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 18 15 12 9 6"/></svg>`,
  chevronDown: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9"/></svg>`,
  folder: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>`,
  file: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/></svg>`,
  send: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><line x1="12" y1="19" x2="12" y2="5"/><polyline points="5 12 12 5 19 12"/></svg>`,
  thread: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg>`,
  close: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>`
};

const state = {
  mode: 'chat' as 'chat' | 'code',
  permissionMode: 'supervised' as PermissionMode,
  autoUpdate: true,
  permMenuOpen: false,
  panels: { ...DEFAULT_PANELS } as PanelSettings,
  explorerClip: null as null | { path: string; mode: 'cut' | 'copy' },
  sidebarCollapsed: false,
  sideTab: 'terminal' as 'terminal' | 'graph' | 'checkpoints' | 'rules',
  layout: { ...DEFAULT_LAYOUT } as LayoutSettings,
  settingsLoaded: false,
  globalDir: '',
  codespaces: [] as CodespaceEntry[],
  threadsByDir: {} as Record<string, ThreadMeta[]>,
  expandedDirs: new Set<string>(),
  expandedFolders: new Set<string>(['src', 'internal', 'ui', 'cmd']),
  activeDir: '',
  activeThreadId: '',
  showArchived: false,
  sidebarQuery: '',
  fileQuery: '',
  status: null as StatusResp | null,
  commits: [] as CommitRecord[],
  worktrees: [] as {path: string; branch: string}[],
  files: [] as string[],
  openTabs: [] as OpenTab[],
  activeFile: '',
  rulesRaw: '',
  workflowStages: [] as StageState[],
  pipelineRunning: false,
  pipelineGoal: '',
  pipelineTokens: null as null | { raw: number; lean: number },
  snapshot: '',
  providers: [] as ProviderInfo[],
  roles: [] as RoleConfig[],
  selectedProvider: 'claude',
  selectedRole: 'coder',
  promptDraft: '',
  promptRunning: false,
  messages: {} as Record<string, ChatMsg[]>,
  version: '0.2.0',
  statusText: 'Ready',
  modal: null as null | 'codespace' | 'thread' | 'settings' | 'usage',
  settingsTab: 'general' as 'general' | 'about' | 'environments' | 'console' | 'notifications' | 'keybindings' | 'appearance' | 'providers' | 'rules' | 'plugins' | 'updates',
  updating: '',
  updateInfo: null as UpdateResult | null,
  ctxMenu: null as null | { x: number; y: number; path: string; isDir: boolean; codespace?: boolean; thread?: string; dir?: string; root?: boolean; tab?: string }
};

function esc(s: string): string {
  return (s || '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c] || c));
}

function nowTime(): string {
  return new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
}

function rememberedThread(dir: string) {
  return localStorage.getItem('aide.last-thread:' + dir) || '';
}
function threadKey(): string {
  return `${state.activeDir}::${state.activeThreadId || 'default'}`;
}

function currentMessages(): ChatMsg[] {
  return state.messages[threadKey()] || [];
}

function pushMsg(m: ChatMsg) {
  const k = threadKey();
  if (!state.messages[k]) state.messages[k] = [];
  state.messages[k].push(m);
}

function buildTree(paths: string[], query: string): TreeNode[] {
  const q = query.trim().toLowerCase();
  const filtered = q ? paths.filter((p) => p.toLowerCase().includes(q)) : paths;
  const root: TreeNode = { name: '', path: '', isDir: true, children: [] };
  for (const p of filtered) {
    const parts = p.split('/').filter(Boolean);
    let curr = root;
    for (let i = 0; i < parts.length; i++) {
      const part = parts[i];
      const isDir = p.endsWith('/') || i < parts.length - 1;
      const fullPath = parts.slice(0, i + 1).join('/');
      let child = curr.children.find((c) => c.name === part && c.isDir === isDir);
      if (!child) {
        child = { name: part, path: fullPath, isDir, children: [] };
        curr.children.push(child);
      }
      curr = child;
    }
  }
  const sortTree = (nodes: TreeNode[]) => {
    nodes.sort((a, b) => (a.isDir === b.isDir ? a.name.localeCompare(b.name) : a.isDir ? -1 : 1));
    for (const n of nodes) if (n.isDir) sortTree(n.children);
  };
  sortTree(root.children);
  return root.children;
}

function renderTreeNodes(nodes: TreeNode[], depth = 0): string {
  const forceOpen = state.fileQuery.trim().length > 0;
  return nodes.map((n) => {
    const pad = 8 + depth * 12;
    if (n.isDir) {
      const open = forceOpen || state.expandedFolders.has(n.path);
      return `
        <div class="tree-row" draggable="true" data-drag-path="${esc(n.path)}" data-drop-dir="${esc(n.path)}" data-folder="${esc(n.path)}" data-ctx-dir="${esc(n.path)}" style="padding-left:${pad}px">
          <span class="faint" style="display:flex">${open ? icons.chevronDown : icons.chevron}</span>
          <span class="muted" style="display:flex">${icons.folder}</span>
          <span class="tree-label">${esc(n.name)}</span>
        </div>
        ${open ? renderTreeNodes(n.children, depth + 1) : ''}
      `;
    }
    const active = n.path === state.activeFile;
    return `
      <div class="tree-row ${active ? 'is-active' : ''}" draggable="true" data-drag-path="${esc(n.path)}" data-open-file="${esc(n.path)}" data-ctx-file="${esc(n.path)}" style="padding-left:${pad + 14}px">
        <span class="file-icon" data-extension="${esc(n.name.split('.').pop()?.toLowerCase() || '')}">${icons.file}</span>
        <span class="tree-label">${esc(n.name)}</span>
      </div>
    `;
  }).join('');
}

async function persistSettings() {
  try {
    const saved = await call<GlobalSettings>('SaveSettings', {
      mode: state.mode,
      permission_mode: state.permissionMode,
      auto_update: state.autoUpdate,
      sidebar_collapsed: state.sidebarCollapsed,
      side_tab: state.sideTab,
      panels: state.panels,
      layout: state.layout
    });
    if (saved?.layout) state.layout = saved.layout;
    if (saved?.permission_mode) state.permissionMode = saved.permission_mode;
    if (saved?.panels) state.panels = saved.panels;
  } catch {
    // non-fatal
  }
}

let providerScan: Promise<void> | undefined;
let providerInstances: ProviderInstanceView[] = [];
let providerEnvName = 'Local';
let providerCheckedAt = '';
let startupUpdateRan = false;
let forceScrollBottom = false;
let lastScrolledThreadKey = '';
let lastScrolledMsgCount = 0;
let addMenuOpen = false;
let catalogsRefreshing = false;
let usageData: ProviderUsage[] = [];
let usageLoading = false;
let usageFilter = 'all';
const panelsByDir: Record<string, boolean> = (() => {
  try { return JSON.parse(localStorage.getItem('aide.termByDir') || '{}'); } catch { return {}; }
})();
function isTerminalOpen(dir = state.activeDir): boolean {
  if (!dir) return state.panels.show_terminal;
  return Object.prototype.hasOwnProperty.call(panelsByDir, dir) ? panelsByDir[dir] : state.panels.show_terminal;
}
function toggleTerminalForActiveCodespace() {
  if (!state.activeDir) {
    state.panels.show_terminal = !state.panels.show_terminal;
    void persistSettings();
    return;
  }
  panelsByDir[state.activeDir] = !isTerminalOpen(state.activeDir);
  localStorage.setItem('aide.termByDir', JSON.stringify(panelsByDir));
}
async function loadUsageLimits() {
  if (usageLoading) return;
  usageLoading = true;
  render();
  try {
    usageData = (await call<ProviderUsage[]>('GetUsageLimits')) || [];
  } catch (err) {
    toast(String(err), 'error');
  } finally {
    usageLoading = false;
    render();
  }
}
function formatResetCountdown(iso?: string): string {
  if (!iso) return '';
  const ms = Date.parse(iso) - Date.now();
  if (!Number.isFinite(ms) || ms <= 0) return 'now';
  const totalMins = Math.floor(ms / 60000);
  const days = Math.floor(totalMins / (60 * 24));
  const hrs = Math.floor((totalMins % (60 * 24)) / 60);
  const mins = totalMins % 60;
  if (days > 0) return `${days}d ${hrs}h`;
  if (hrs > 0) return `${hrs}h ${mins}m`;
  return `${mins}m`;
}
function pacePercent(w: UsageWindow): number | null {
  if (!w.resets_at || !w.window_duration_mins) return null;
  const totalMs = w.window_duration_mins * 60000;
  const remainMs = Date.parse(w.resets_at) - Date.now();
  if (!Number.isFinite(remainMs) || totalMs <= 0) return null;
  const elapsed = Math.max(0, Math.min(1, 1 - remainMs / totalMs));
  return Math.round(elapsed * 100);
}
let turnJustFinished = false;
let turnDoneTimer: number | undefined;

function renderActivityLine(item: string): string {
  const escaped = esc(item);
  return escaped
    .replace(/^((?:Run|Ran|Bash|Shell|Exec|Failed:)\s+)/, '<span class="act-cmd">$1</span>')
    .replace(/\(([^()]*)\)$/, (_full, inner: string) => {
      const styled = inner
        .replace(/\+(\d+)/g, '<span class="act-add">+$1</span>')
        .replace(/-(\d+)/g, '<span class="act-del">-$1</span>');
      return `(${styled})`;
    });
}

function driverCatalogKey(id: string): string {
  const inst = providerInstances.find(p => p.id === id);
  return inst?.driver || id;
}

function driverBadgeText(driver: string): string {
  switch (driver) {
    case 'antigravity': return 'AN';
    case 'codex': return 'CX';
    case 'claude': return 'CL';
    case 'opencode': return 'OC';
    case 'gemini': return 'GM';
    default: return driver.slice(0, 2).toUpperCase();
  }
}

function formatRelativeTime(iso: string): string {
  if (!iso) return 'never';
  const diff = Math.max(0, Math.floor((Date.now() - Date.parse(iso)) / 1000));
  if (diff < 45) return 'just now';
  if (diff < 3600) return `${Math.floor(diff / 60)}m ago`;
  return `${Math.floor(diff / 3600)}h ago`;
}

function applyCachedCatalogs(resp: CachedCatalogsResp | null | undefined) {
  if (!resp?.catalogs) return;
  for (const [k, v] of Object.entries(resp.catalogs)) {
    if (v?.models?.length) catalogs[k] = v;
  }
}

async function runStartupAutoUpdateCheck() {
  if (startupUpdateRan || !state.autoUpdate) return;
  startupUpdateRan = true;
  try {
    const info = await call<UpdateResult>('CheckUpdate', 'stable');
    state.updateInfo = info;
    if (info.update_available && info.download_url && !state.updating) {
      state.updating = `Updating AIDE to ${info.latest_version}...`;
      render();
      const res = await call<UpdateResult>('ApplyUpdate', 'stable');
      if (res.update_available) {
        state.updating = 'Update verified. Restarting AIDE...';
        render();
        window.setTimeout(() => {
          if (state.updating) {
            state.updating = '';
            render();
            toast('Update applied. Please reopen AIDE if it did not restart automatically.', 'error');
          }
        }, 12000);
      } else {
        state.updating = '';
        render();
      }
    }
  } catch (e) {
    state.statusText = `Auto-update check skipped: ${e}`;
  }
}

function loadProviders(force = false) {
  if (force) providerScan = undefined;
  providerScan ??= Promise.all([
    call<ProviderInfo[]>('DetectProviders'),
    call<ProviderInstancesResp>('ListProviderInstances').catch(() => null),
    call<CachedCatalogsResp>('GetCachedCatalogs').catch(() => null),
  ]).then(([providers, instResp, cachedResp]) => {
    state.providers = providers || [];
    applyCachedCatalogs(cachedResp);
    if (instResp?.instances?.length) {
      providerInstances = instResp.instances;
      providerEnvName = instResp.environment || 'Local';
      providerCheckedAt = instResp.checked_at || '';
      // Sync localStorage set with persisted enabled instances for backwards compat.
      for (const inst of providerInstances) {
        if (inst.enabled) configuredProviders.add(inst.id);
        else configuredProviders.delete(inst.id);
      }
      // If user had legacy localStorage configured providers on first run, migrate them.
      if (providerInstances.every(i => !i.enabled) && configuredProviders.size > 0) {
        for (const inst of providerInstances) {
          if (configuredProviders.has(inst.id) && inst.installed) {
            inst.enabled = true;
            void saveProviderInstance(inst, false);
          }
        }
      }
    }
    const ready = readyProviders();
    if (!ready.some(provider => provider.id === state.selectedProvider)) state.selectedProvider = ready[0]?.id || '';
    render();
  }).catch(() => { providerScan = undefined; });
}

async function saveProviderInstance(inst: ProviderInstanceView, shouldRender = true) {
  try {
    await call('SaveProviderInstance', {
      id: inst.id,
      driver: inst.driver,
      display_name: inst.display_name,
      enabled: inst.enabled,
      usage_access: inst.usage_access,
      binary_path: inst.binary_path || '',
      home_dir: inst.home_dir || '',
      server_url: inst.server_url || '',
      server_password: inst.server_password || '',
      sign_in_method: inst.sign_in_method || '',
      env: inst.env || [],
      custom_models: inst.custom_models || [],
      accent_color: inst.accent_color || '',
    });
    if (inst.enabled) configuredProviders.add(inst.id);
    else configuredProviders.delete(inst.id);
    localStorage.setItem('aide.providers', JSON.stringify([...configuredProviders]));
    if (!readyProviders().some(p => p.id === state.selectedProvider)) {
      state.selectedProvider = readyProviders()[0]?.id || '';
    }
    if (shouldRender) render();
  } catch (err) {
    toast(String(err), 'error');
  }
}
async function refreshAll() {
  try {
    const info = await call<{ version: string; global_dir: string }>('GetAppInfo');
    state.version = info.version;
    state.globalDir = info.global_dir;
    if (!state.settingsLoaded) {
      try {
        const s = await call<GlobalSettings>('LoadSettings');
        if (s) {
          state.mode = s.mode === 'code' ? 'code' : 'chat';
          state.permissionMode = s.permission_mode || 'supervised';
          state.autoUpdate = s.auto_update !== false;
          state.sidebarCollapsed = !!s.sidebar_collapsed;
          state.sideTab = s.side_tab || 'terminal';
          if (s.panels) state.panels = { ...DEFAULT_PANELS, ...s.panels };
          if (s.layout) state.layout = { ...DEFAULT_LAYOUT, ...s.layout };
        }
      } catch {
        // use defaults
      }
      state.settingsLoaded = true;
      void runStartupAutoUpdateCheck();
    }
    state.codespaces = (await call<CodespaceEntry[]>('ListCodespaces')) || [];
    loadProviders();

    if (!state.activeDir && state.codespaces.length > 0) {
      state.activeDir = (state.codespaces.find(entry => entry.path === localStorage.getItem('aide.last-workspace')) || state.codespaces[0]).path;
      state.activeThreadId = rememberedThread(state.activeDir);
      state.expandedDirs.add(state.activeDir);
    }
    void Promise.all(state.codespaces.filter(cs => cs.path !== state.activeDir).map(async cs => {
      if (!state.threadsByDir[cs.path]) state.threadsByDir[cs.path] = await call<ThreadMeta[]>('ListThreads', cs.path).catch(() => []) || [];
    })).then(render);
    if (state.activeDir) {
      state.expandedDirs.add(state.activeDir);
      const dir = state.activeDir;
      const requested = state.activeThreadId;
      const threads = await call<ThreadMeta[]>('ListThreads', dir) || [];
      state.threadsByDir[dir] = threads;
      if (state.activeDir !== dir || state.activeThreadId !== requested) return;
      const selected = requested || 'default';
      const available = threads.filter(item => {
        const seen = new Set<string>();
        let current: ThreadMeta | undefined = item;
        while (current) {
          if (current.archived || current.deleted || seen.has(current.id)) return false;
          seen.add(current.id);
          current = threads.find(parent => parent.id === current?.parent_id);
        }
        return true;
      });
      if (!available.some(thread => thread.id === selected) && !(state.showArchived && threads.some(thread => thread.id === selected))) {
        state.activeThreadId = available[0]?.id || '';
      }
      const thread = state.activeThreadId || 'default';
      if (available.some(item => item.id === thread)) localStorage.setItem('aide.last-thread:' + dir, thread);
      const key = threadKey();
      void call<StatusResp>('GetStatus', dir).then(status => {
        if (state.activeDir === dir) { state.status = status; render(); }
      }).catch(error => { if (state.activeDir === dir) toast(String(error), 'error'); });
      const [commits, files, rules, roles, messages, worktrees] = await Promise.all([
        call<CommitRecord[]>('ListCommits', dir),
        call<string[]>('ListFiles', dir), call<string>('ReadCodespaceRulesRaw', dir),
        call<RoleConfig[]>('LoadRoles', dir), call<ChatMsg[]>('LoadThreadMessages', dir, thread),
        call<typeof state.worktrees>('ListWorktrees', dir).catch(() => []),
      ]);
      if (threadKey() !== key) return;
      Object.assign(state, { commits: commits || [], worktrees: worktrees || [], files: files || [], rulesRaw: rules, roles: roles || [] });
      state.messages[key] = messages || [];

    }
  } catch (e) {
    state.statusText = String(e);
  }
  render();
}

async function openFile(relPath: string) {
  if (!state.activeDir) return;
  const dir = state.activeDir;
  const existing = state.openTabs.find((t) => t.path === relPath);
  if (existing) {
    state.activeFile = relPath;
    state.mode = 'code';
    void persistSettings();
    render();
    return;
  }
  try {
    const content = await call<string>('ReadFile', dir, relPath);
    if (state.activeDir !== dir) return;
    state.openTabs.push({ path: relPath, content, original: content });
    state.activeFile = relPath;
    state.mode = 'code';
    void persistSettings();
    state.statusText = `Opened ${relPath}`;
  } catch (e) {
    state.statusText = String(e);
  }
  render();
}

function renderSidebar(): string {
  const c = state.sidebarCollapsed;
  const q = state.sidebarQuery.trim().toLowerCase();
  const matchingThreads = (dir: string) => {
    const threads = (state.threadsByDir[dir] || []).filter(thread => state.showArchived || (!thread.archived && !thread.deleted));
    const matches = new Set<string>();
    for (const thread of threads) {
      if (!(thread.title || thread.id).toLowerCase().includes(q)) continue;
      let cursor: ThreadMeta | undefined = thread;
      while (cursor && !matches.has(cursor.id)) {
        matches.add(cursor.id);
        cursor = threads.find(item => item.id === cursor?.parent_id);
      }
    }
    return threads.filter(thread => matches.has(thread.id));
  };
  const nameMatches = (cs: CodespaceEntry) => cs.name.toLowerCase().includes(q);
  const list = state.codespaces.filter(cs => nameMatches(cs) || matchingThreads(cs.path).length > 0);

  return `
    <aside class="frame frame-sidebar ${c ? 'is-collapsed' : ''}">
      <div class="frame-header">
        <span class="crumb-current">${c ? `<button class="icon-btn" id="expand-codespaces" aria-label="Expand codespaces">${icons.folder}</button>` : `Codespaces`}</span>
        ${c ? '' : `<button class="icon-btn" id="btn-collapse-sidebar" title="Collapse sidebar">${icons.panelClose}</button>`}
      </div>

      ${c ? '' : `
        <div class="sidebar-search">
          <div style="position:relative;flex:1;display:flex;align-items:center">
            <input class="ds-input" id="sidebar-search" value="${esc(state.sidebarQuery)}" placeholder="Search..." style="padding-left:28px" />
            <span class="faint" style="position:absolute;left:9px;top:50%;transform:translateY(-50%);pointer-events:none;display:flex">${icons.search}</span>
          </div>
          <button class="icon-btn ${state.showArchived ? 'is-active' : ''}" id="toggle-archived" aria-pressed="${state.showArchived}" aria-label="Archived and deleted threads" title="Show archived and deleted threads"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true"><path d="M4 8h16v12H4zM3 4h18v4H3zM9 12h6"/></svg></button>
          <button class="icon-btn" id="btn-open-cs-modal" title="Open / Init Codespace">${icons.plus}</button>
        </div>
      `}

      <div class="sidebar-scroll">
        ${c ? list.map((cs) => `
          <button class="icon-btn" data-select-cs="${esc(cs.path)}" title="${esc(cs.name)}" style="margin:0 auto;width:36px;height:36px;${cs.path === state.activeDir ? 'background:var(--ds-subtle);border-color:var(--ds-border-strong);color:var(--ds-text)' : ''}">
            <span style="font-size:11px;font-weight:700">${esc(cs.name.slice(0, 2).toUpperCase())}</span>
          </button>
        `).join('') : `
          ${list.length === 0 ? `
            <div class="ds-tile" style="margin:4px 2px">
              <div class="muted" style="font-size:12px">No codespaces yet.</div>
              <button class="ds-btn ds-btn-primary ds-btn-sm" id="btn-empty-add-cs">Add Codespace</button>
            </div>
          ` : list.map((cs) => {
            const isActive = cs.path === state.activeDir;
            const expanded = !!q || state.expandedDirs.has(cs.path);
            const threads = nameMatches(cs) ? state.threadsByDir[cs.path] || [] : matchingThreads(cs.path);
            return `
              <div class="cs-block">
                <div class="cs-row ${isActive ? 'is-active' : ''}" data-select-cs="${esc(cs.path)}">
                  <span class="faint" data-toggle-cs="${esc(cs.path)}" style="display:flex">${expanded ? icons.chevronDown : icons.chevron}</span>
                  <span class="cs-name">${esc(cs.name)}</span>
                  <button class="icon-btn sm" data-new-thread="${esc(cs.path)}" title="New thread">${icons.plus}</button>
                </div>
                ${expanded ? `
                  <div class="cs-threads">
                    ${renderThreadTree(cs.path, threads, isActive)}
                  </div>
                ` : ''}
              </div>
            `;
          }).join('')}
        `}
      </div>

      <div class="sidebar-footer" style="${c ? 'justify-content:center' : ''}">
        <button class="user-btn" id="btn-open-settings" title="Settings & Plugins">
          <div class="user-avatar">${esc(profileName.slice(0, 2).toUpperCase())}</div>
          ${c ? '' : `
            <div class="user-meta">
              <span class="user-name">${esc(profileName)}</span>
            </div>
          `}
        </button>
        ${c ? '' : `<button class="icon-btn" id="btn-open-settings-gear" title="Settings">${icons.settings}</button>`}
      </div>
    </aside>
  `;
}

type ProviderCatalog = { models: { id: string; name: string; efforts?: string[] }[]; account?: string };
const catalogs: Record<string, ProviderCatalog> = {};
const catalogState: Record<string, string> = {};
const configuredProviders = new Set<string>();
try {
  for (const id of JSON.parse(localStorage.getItem('aide.providers') || '[]')) configuredProviders.add(id);
} catch { /* use empty setup */ }
const providerModels: Record<string, string> = {};
const customModels: Record<string, string[]> = {};
try { Object.assign(customModels, JSON.parse(localStorage.getItem('aide.customModels') || '{}')); } catch { /* no custom models */ }
let addingProviders = false;
let providerPackageBusy = "";
const installedByAide = new Set<string>();
try { for (const id of JSON.parse(localStorage.getItem("aide.installedProviders") || "[]")) installedByAide.add(id); } catch { /* empty history */ }
function readyProviders() {
  if (providerInstances.length > 0) {
    return providerInstances
      .filter(inst => inst.installed && inst.enabled)
      .map(inst => ({
        id: inst.id,
        name: inst.display_name || inst.id,
        binary: inst.binary,
        installed: inst.installed,
        version: inst.version,
        supports_resume: inst.supports_resume,
        supports_approvals: inst.supports_approvals,
        supports_catalog: inst.supports_catalog,
        supports_effort: inst.supports_effort,
        supports_permissions: inst.supports_permissions,
      }));
  }
  return state.providers.filter(provider => provider.installed && configuredProviders.has(provider.id));
}
function loadCatalog(id: string, force = false) {
  const key = driverCatalogKey(id);
  if (!id || (!force && (catalogs[id]?.models?.length || catalogs[key]?.models?.length))) return;
  if (catalogState[id] === 'Loading models...') return;
  catalogState[id] = 'Loading models...';
  void call<ProviderCatalog>('DiscoverProviderModels', key).then(catalog => {
    catalogs[key] = catalog;
    catalogs[id] = catalog;
    catalogState[id] = '';
  }).catch(error => { catalogState[id] = String(error); }).finally(render);
}
let attachmentMenu = false;
const attachmentDrafts = new Map<string, string[]>();
function currentAttachments() { return attachmentDrafts.get(threadKey()) || []; }
async function chooseAttachments(folder: boolean) {
  if (!state.activeDir) return;
  const key = threadKey();
  const dir = state.activeDir;
  attachmentMenu = false;
  render();
  try {
    const response = await fetch(folder ? '/desktop/attach-folder' : '/desktop/attach-files', {
      method: 'POST', body: JSON.stringify({ dir }),
    });
    const result = await response.json();
    if (!result.ok) throw new Error(result.error);
    attachmentDrafts.set(key, [...new Set([...(attachmentDrafts.get(key) || []), ...(result.data || [])])].slice(0,20));
    render();
  } catch (error) { toast(String(error), 'error'); }
}

let inspectedProvider = "";
let updatingAntigravity = false;
let pickerOpen = false;
let codexEffort = '';
type ProviderPreference = {provider: string; model: string; effort: string};
let preferenceThread: string | undefined;
function preferenceKey() {
  const space = state.codespaces.find(entry => entry.path === state.activeDir)?.id || state.activeDir;
  return 'aide.provider.thread:' + space + ':' + (state.activeThreadId || 'default');
}
function restoreProviderPreference() {
  const key = preferenceKey();
  if (key === preferenceThread) return;
  preferenceThread = key;
  try {
    const pref = JSON.parse(localStorage.getItem(key) || localStorage.getItem('aide.provider.default') || 'null') as ProviderPreference | null;
    if (!pref) return;
    state.selectedProvider = pref.provider;
    providerModels[pref.provider] = pref.model;
    codexEffort = pref.effort;
    const ready = readyProviders();
    if (ready.length && !ready.some(item => item.id === pref.provider)) {
      state.selectedProvider = ready[0].id;
      codexEffort = '';
    }
  } catch { /* ignore invalid persisted preferences */ }
}
function saveProviderPreference() {
  if (!state.selectedProvider) return;
  const value = JSON.stringify({provider:state.selectedProvider, model:providerModels[state.selectedProvider] || '', effort:codexEffort});
  localStorage.setItem(preferenceKey(), value);
  localStorage.setItem('aide.provider.default', value);
}

async function createThread(dir: string, parent: string) {
  const id = 'thread-' + crypto.randomUUID();
  try {
    await call('CreateWorkspaceThread', dir, id, parent);
    state.activeDir = dir;
    state.activeThreadId = id;
    await refreshAll();
    document.getElementById('composer-input')?.focus();
  } catch (error) { toast(String(error), 'error'); }
}
function renderThreadTree(dir: string, threads: ThreadMeta[], current: boolean, parent = '', depth = 0): string {
  if (depth > 12) return '';
  return threads.filter(thread => ((!thread.deleted && !thread.archived) || state.showArchived) && (thread.parent_id || '') === parent).sort((a,b) => Number(!!b.pinned) - Number(!!a.pinned)).map(thread => {
    const active = current && (state.activeThreadId || 'default') === thread.id;
    return `<div class="thread-row ${active ? 'is-active' : ''}" style="margin-left:${depth * 14}px" data-select-thread="${esc(dir)}::${esc(thread.id)}"><span class="thread-branch" aria-hidden="true">${icons.thread}</span><span class="cs-name">${thread.pinned ? '&#9733; ' : ''}${esc(thread.title || thread.id)}${thread.deleted ? ' (deleted)' : thread.archived ? ' (archived)' : ''}${thread.unread ? ' &bull;' : ''}</span><button class="icon-btn sm" data-new-thread="${esc(dir)}" data-parent-thread="${esc(thread.id)}" aria-label="New subthread">+</button></div>${renderThreadTree(dir, threads, current, thread.id, depth + 1)}`;
  }).join('');
}
function renderProviderPicker() {
  const available = readyProviders();
  const provider = available.find(item => item.id === state.selectedProvider) || state.providers.find(item => item.id === state.selectedProvider);
  const inst = providerInstances.find(p => p.id === state.selectedProvider);
  const driver = inst?.driver || state.selectedProvider;
  const selection = providerModels[state.selectedProvider] || '';
  const codex = driver === 'codex';
  const antigravity = driver === 'antigravity';
  if (!available.length) return '<button class="ds-btn" id="setup-chat-provider">Set up a provider</button>';
  const catalog = catalogs[state.selectedProvider] || catalogs[driver];
  const discovered = catalog?.models || [];
  const customSource = inst?.custom_models?.length ? inst.custom_models : (customModels[driver] || customModels[state.selectedProvider] || []);
  const custom = customSource.filter(id => !discovered.some(model => model.id === id));
  const models = [{ id: '', name: 'Provider default' }, ...discovered, ...custom.map(id => ({ id, name: id }))];
  const efforts = catalog?.models.find(model => model.id === selection)?.efforts || [];
  const reasoning = efforts.length ? efforts : codex ? ['low', 'medium', 'high', 'xhigh'] : [];
  return `<div class="provider-picker">
    <button class="ds-btn" id="provider-picker-trigger" aria-expanded="${pickerOpen}">${esc(provider?.name || state.selectedProvider)} &middot; ${esc(models.find(model => model.id === selection)?.name || selection || 'Default')}${(codex || antigravity) && codexEffort ? ' &middot; ' + esc(codexEffort) : ''}</button>
    ${pickerOpen ? `<div class="provider-popover" aria-label="Provider and model selection">
      <nav class="provider-picker-rail" aria-label="Providers">
        ${available.map(item => `<button class="tab-btn ${item.id === state.selectedProvider ? 'is-active' : ''}" title="${esc(item.name)}" data-pick-provider="${esc(item.id)}" ${item.installed ? '' : 'disabled'}>${esc(item.name)}</button>`).join('')}

      </nav>
      <section class="provider-picker-models"><input id="model-search" class="ds-input" placeholder="Search models" aria-label="Search models">
        ${catalogState[state.selectedProvider] ? `<small class="muted">${esc(catalogState[state.selectedProvider])}</small>` : ''}
        ${models.map(model => `<button class="tab-btn ${model.id === selection ? 'is-active' : ''}" data-pick-model="${esc(model.id)}">${esc(model.name)}</button>`).join('')}
      </section>
      ${reasoning.length ? `<section class="provider-picker-effort"><b>Reasoning</b>
        ${['', ...reasoning].map(effort => `<button class="tab-btn ${effort === codexEffort ? 'is-active' : ''}" data-pick-effort="${esc(effort)}">${effort === 'xhigh' ? 'Extra high' : esc(effort || 'Default')}</button>`).join('')}
      </section>` : ''}
    </div>` : ''}
  </div>`;
}
function renderChatPane(): string {
  const drift = state.status?.drift;
  const changed = (drift?.added?.length || 0) + (drift?.modified?.length || 0) + (drift?.deleted?.length || 0);
  const csName = state.status?.codespace.name || 'No Codespace';
  const activeThread = (state.threadsByDir[state.activeDir] || []).find((t) => t.id === (state.activeThreadId || 'default'));
  const threadLabel = activeThread?.title || 'Thread';
  const msgs = currentMessages();

  return `
    <section class="frame frame-chat">
      <header class="frame-header">
        <div class="breadcrumb">
          <span class="crumb-section">${esc(csName)}</span>
          <span class="crumb-sep">›</span>
          <span class="crumb-current">${esc(threadLabel)}</span>
        </div>
        <div class="row">

          ${state.activeDir ? `<button class="ds-btn ds-btn-sm" id="btn-checkpoint" title="Record deterministic Context Git checkpoint">Checkpoint (${changed})</button>` : ''}
        </div>
      </header>

      <div class="chat-scroll" id="chat-scroll">
        ${msgs.length === 0 ? `
          <div class="chat-welcome ib-frame anim-slide">
            <span class="ib-c ib-c-tl"></span><span class="ib-c ib-c-tr"></span>
            <span class="ib-c ib-c-bl"></span><span class="ib-c ib-c-br"></span>
            <img src="./logo.svg" alt="AIDE" class="chat-welcome-logo" />
            <h2>${state.activeDir ? esc(csName) : 'Welcome to AIDE'}</h2>
            <p>${state.activeDir
              ? 'Ask me to plan, edit, or audit code'
              : 'Open or initialize a project folder from the left sidebar to start working with Context Git, rules, and local AI CLIs.'}</p>
            <div class="row" style="justify-content:center;flex-wrap:wrap;margin-top:4px">
              ${state.activeDir ? `
                <button class="ds-btn ds-btn-sm" data-quick-prompt="Inspect .ai/index.toon and summarize the codebase architecture">Summarize repo</button>
                <button class="ds-btn ds-btn-sm" data-quick-prompt="Review pending git/hash changes and list potential bugs">Review changes</button>
                <button class="ds-btn ds-btn-sm" id="btn-welcome-snapshot">Build snapshot.md</button>
              ` : `
                <button class="ds-btn ds-btn-primary" id="btn-welcome-add-cs">Open / Init Codespace</button>
              `}
            </div>
          </div>
        ` : msgs.map((m) => m.role === 'user' ? `
          <div class="msg msg-user anim-slide">
            <div class="msg-bubble">${esc(m.text)}${m.attachments?.length ? `<div class="message-attachments">${m.attachments.map(path => `<code>${esc(path)}</code>`).join('')}</div>` : ''}</div>
            <div class="faint" style="font-size:10.5px">${esc(m.time)}</div>
          </div>
        ` : `
          <div class="msg msg-ai anim-slide">
            <div class="msg-head">
              <span class="ds-badge">${esc(m.provider || 'ai')}</span>
              <span class="ds-badge">${esc(m.agentRole || 'coder')}</span>
              <span>${esc(m.time)}</span>
            </div>
            ${m.thinking ? `<details class="turn-thinking"><summary>Thinking</summary><div class="turn-thinking-body">${esc(m.thinking)}</div></details>` : ''}
            ${m.activity?.length ? `<details class="turn-activity"><summary>Activity (${m.activity.length})</summary><div class="turn-activity-list">${m.activity.map(item => `<div class="turn-activity-item">${renderActivityLine(item)}</div>`).join('')}</div></details>` : ''}
            <div class="msg-bubble markdown">${m.provider === 'codex' && /Current user request|Reading additional input from stdin/.test(m.text) && /approval request failed|tokens used/.test(m.text) ? `<details><summary>Older Codex CLI transcript</summary>${renderMarkdown(m.text)}</details>` : renderMarkdown(m.text)}</div>
          </div>
        `).join('')}
        ${activeTurn?.key === threadKey() && activeTurn.permission ? `<section class="ds-tile permission-card" aria-label="Agent request"><b>${activeTurn.permission.question ? 'Agent question' : 'Permission requested'}</b><p>${esc(activeTurn.permission.title || 'Antigravity requests permission')}</p><div class="row">${activeTurn.permission.options.map(option => `<button class="ds-btn" data-permission-option="${esc(option.optionId)}">${esc(option.name)}</button>`).join('')}<button class="ds-btn" data-permission-option="">Cancel</button></div></section>` : ''}
        ${activeTurn?.key === threadKey() ? `<div class="msg msg-ai"><div class="msg-head">${esc(activeTurn.activity?.at(-1) || 'Running')}</div><div class="msg-bubble" id="turn-progress">${esc(activeTurn.text)}</div></div>` : ''}
      </div>

      <div class="composer-wrap">
        <div class="composer-card ${state.promptRunning ? 'is-working' : turnJustFinished ? 'is-done' : ''}">
          <div id="composer-suggestions" class="composer-suggestions" hidden></div><textarea class="composer-input" id="composer-input" placeholder="Ask anything. @ files, $ nodes, / commands">${esc(state.promptDraft)}</textarea>
          <div class="attachment-chips">${currentAttachments().map(path => `<button class="ds-btn ds-btn-sm" data-remove-attachment="${esc(path)}" title="Remove attachment">${esc(path)} &times;</button>`).join('')}</div>
          <div class="composer-bar">
            <div class="attachment-picker"><button class="icon-btn" id="attach-chat" aria-label="Add attachments" title="Add attachments" aria-expanded="${attachmentMenu}"><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true"><path d="M8 13.5l6.5-6.5a2 2 0 012.8 2.8l-8 8a4 4 0 01-5.6-5.6l8-8a5.5 5.5 0 017.8 7.8l-8.2 8.2"/></svg></button>
            ${attachmentMenu ? '<div class="composer-attachment-menu"><button class="ctx-item" data-attach="files">Files...</button><button class="ctx-item" data-attach="folder">Folder...</button></div>' : ''}</div>

            ${renderProviderPicker()}
            <select class="composer-select" id="composer-role" title="Agent role preset">
              ${(state.roles.length ? state.roles : [{ role: 'coder', provider: 'codex' }]).map((r) => `<option value="${esc(r.role)}" ${r.role === state.selectedRole ? 'selected' : ''}>${esc(r.role)}</option>`).join('')}
            </select>
            <button class="ds-btn ds-btn-sm" id="btn-handoff" title="Generate structured handoff.md">Handoff</button>
            <span class="spacer"></span>
            ${(() => {
              const activePerm = PERM_MODES.find(m => m.id === state.permissionMode) || PERM_MODES[0];
              return `<div class="perm-picker">
                <button class="perm-trigger" id="btn-perm-trigger" title="Global permission mode (shared across all codespaces)">${activePerm.icon}<span>${esc(activePerm.label)}</span></button>
                ${state.permMenuOpen ? `<div class="perm-popover">
                  <div class="perm-title">Permissions (Global)</div>
                  <div class="perm-seg">
                    ${PERM_MODES.map(m => `<button class="perm-seg-btn ${m.id === state.permissionMode ? 'is-active' : ''}" data-perm-mode="${m.id}" title="${esc(m.label)}">${m.icon}</button>`).join('')}
                  </div>
                  <div class="perm-desc-title">${esc(activePerm.label)}</div>
                  <div class="perm-desc-text">${esc(activePerm.desc)}</div>
                </div>` : ''}
              </div>`;
            })()}
            ${activeTurn?.key === threadKey() ? `<button class="ds-btn" id="btn-stop-turn">Stop</button>` : `<button class="send-btn" id="btn-send-prompt" title="Send prompt">${icons.send}</button>`}
          </div>
        </div>
      </div>
    </section>
  `;
}

let terminalModule: Promise<typeof import('./terminal')> | undefined;
const terminalKey = (dir: string, id: number) => JSON.stringify([dir, state.activeThreadId || 'default', id]);
const terminals = new Map<string, { selected: number; next: number; sessions: { id: number; folder?: string; worktree?: string }[] }>();
function terminalGroup() {
  const scope = threadKey();
  let group = terminals.get(scope);
  if (!group) {
    const session = { id: 1 };
    group = { selected: session.id, next: 2, sessions: [session] };
    terminals.set(scope, group);
  }
  return group;
}
function renderMarkdown(input: string) {
  const clean = input.replace(/\x1b\[[0-?]*[ -/]*[@-~]/g, '');
  return DOMPurify.sanitize(marked.parse(clean, { async: false }), { FORBID_TAGS: ['img', 'style', 'form', 'input'] });
}
function renderTerminalInner(): string {
  const group = terminalGroup();

  return `
    <div class="terminal-wrap">
      <div class="terminal-tabs">${group.sessions.map(item => `<span class="terminal-tab ${item.id === group.selected ? 'is-active' : ''}"><button class="tab-btn" data-terminal="${item.id}">Terminal ${item.id}</button><button class="icon-btn terminal-close" data-close-terminal="${item.id}" aria-label="Close Terminal ${item.id}">${icons.close}</button></span>`).join('')}<button class="icon-btn" id="add-terminal" aria-label="New terminal">+</button></div>
      ${state.activeDir && group.selected ? '<div id="native-terminal-host"></div>' : '<p class="muted terminal-empty">' + (state.activeDir ? 'Use + to open a terminal.' : 'Open a codespace to start a shell.') + '</p>'}
    </div>
  `;
}

function openTerminalTab(folder = '.', worktree = '') {
  if (!state.activeDir) return;
  const group = terminalGroup();
  const id = group.next++;
  group.sessions.push({ id, folder, worktree });
  group.selected = id;
  state.sideTab = 'terminal';
  render();
}
function renderChatSidePane(code = false): string {
  const nodes = state.status?.nodes || [];
  const drift = state.status?.drift;
  const changed = (drift?.added?.length || 0) + (drift?.modified?.length || 0) + (drift?.deleted?.length || 0);

  let body = '';
  if (state.sideTab === 'terminal') {
    body = renderTerminalInner();
  } else if (state.sideTab === 'graph') {
    body = `
      <div class="pane-body">
        <div class="row">
          <input class="ds-input" id="node-id" placeholder="node id (e.g. auth)" />
          <button class="ds-btn ds-btn-primary ds-btn-sm" id="btn-save-node">Save</button>
        </div>
        <input class="ds-input" id="node-files" placeholder="files (comma-separated relative paths)" />
        <input class="ds-input" id="node-body" placeholder="Intent, invariants, decisions…" />
        <div class="row">
          <span class="faint" style="font-size:10.5px;text-transform:uppercase;letter-spacing:.05em">index.toon</span>
          <span class="spacer"></span>
          <button class="ds-btn ds-btn-sm" id="btn-auto-index">Auto-Index</button>
          <button class="ds-btn ds-btn-sm" id="btn-build-snapshot">Snapshot</button>
        </div>
        <pre class="code-block">${esc(state.status?.index_toon || 'nodes[0]{id,status,files,deps,checkpoint}:')}</pre>
        ${nodes.map((n) => `
          <div class="ds-tile">
            <div class="row">
              <b>${esc(n.id)}</b>
              <span class="ds-badge ${n.status === 'fresh' ? 'ds-badge-green' : 'ds-badge-amber'}">${esc(n.status)}</span>
              <span class="spacer"></span>
              <span class="faint mono" style="font-size:10.5px">${esc(n.last_checkpoint || '-')}</span>
            </div>
            <div class="muted mono" style="font-size:11px">${esc((n.files || []).join(', ') || 'no files linked')}</div>
            ${n.body ? `<div class="code-block">${esc(n.body)}</div>` : ''}
          </div>
        `).join('')}
        ${state.snapshot ? `<pre class="code-block">${esc(state.snapshot)}</pre>` : ''}
      </div>
    `;
  } else if (state.sideTab === 'checkpoints') {
    const worktree = state.worktrees.find(tree => tree.branch === 'aide/' + (state.activeThreadId || 'default'));
    body = `
      <div class="pane-body">
        <div class="ds-tile">
          <div class="row"><b>Drift Status</b><span class="spacer"></span><span class="ds-badge ${drift?.has_git ? 'ds-badge-green' : 'ds-badge-neutral'}">${drift?.has_git ? esc(drift.git_sha || 'git') : 'hash-only'}</span></div>
          <div class="muted" style="font-size:12px">${changed} pending file change(s) · ${drift?.stale_nodes?.length || 0} stale node(s)</div>
        </div>
        ${drift?.has_git ? `<section class="ds-tile"><div class="row"><b>Thread worktree</b><span class="spacer"></span>${worktree ? '<button class="ds-btn" id="open-worktree-terminal">Open terminal</button>' : '<button class="ds-btn" id="create-thread-worktree">Create worktree</button>'}</div>${worktree ? `<code>${esc(worktree.path)}</code>` : '<p class="muted">Create an isolated Git checkout for this thread.</p>'}</section>` : ''}
        ${state.commits.slice().reverse().slice(0, 20).map((c) => `
          <div class="ds-tile">
            <div class="row"><b class="mono" style="font-size:12px">${esc(c.id)}</b>${c.git_sha ? `<span class="ds-badge">${esc(c.git_sha)}</span>` : ''}<span class="spacer"></span><span class="faint" style="font-size:10px">${esc((c.created_at || '').slice(11, 16))}</span></div>
            <div class="muted" style="font-size:12px">${esc(c.message.startsWith('auto:') ? 'Workspace changes collected at the end of a turn' : c.message)}</div><details><summary>Changed files</summary><pre class="code-block">${esc([...(c.added || []).map(path => "+ " + path), ...(c.modified || []).map(path => "~ " + path), ...(c.deleted || []).map(path => "- " + path)].join("\n") || "No recorded changes")}</pre></details>
          </div>
        `).join('') || '<div class="muted" style="font-size:12px;padding:8px">No checkpoints yet.</div>'}
      </div>
    `;
  } else {
    body = `
      <div class="pane-body">
        <div class="row">
          <span class="ds-badge ${state.status?.rules.strict ? 'ds-badge-amber' : 'ds-badge-neutral'}">${state.status?.rules.strict ? 'strict: true' : 'warn mode'}</span>
          <span class="muted" style="font-size:11.5px">${esc(state.status?.rules.workflow || 'default')}</span>
          <span class="spacer"></span>
          <button class="ds-btn ds-btn-primary ds-btn-sm" id="btn-save-rules">Save</button>
        </div>
        <textarea class="code-block" id="rules-editor" style="flex:1;min-height:180px;resize:none">${esc(state.rulesRaw)}</textarea>
        <div class="ds-tile">
          <div class="row"><b>Role Pipeline</b><span class="spacer"></span>${state.pipelineTokens ? `<span class="ds-badge ds-badge-green">lean ${state.pipelineTokens.lean} / ~${state.pipelineTokens.raw} tok</span>` : ''}</div>
          <div class="row">
            <input class="ds-input" id="pipeline-goal" value="${esc(state.pipelineGoal)}" placeholder="Goal for research → plan → code → build…" />
            <button class="ds-btn ds-btn-primary ds-btn-sm" id="btn-run-pipeline" ${state.pipelineRunning ? 'disabled' : ''}>${state.pipelineRunning ? 'Running…' : 'Run'}</button>
          </div>
          ${state.workflowStages.map(st => `
            <div class="row" style="font-size:11.5px;border-top:1px solid var(--ds-divider);padding-top:5px">
              <span class="ds-badge ${st.status === 'pass' ? 'ds-badge-green' : st.status === 'fail' ? 'ds-badge-red' : st.status === 'warn' ? 'ds-badge-amber' : ''}">${esc(st.status)}</span>
              <b>${esc(st.stage)}</b>
              <span class="faint">${esc(st.provider || st.role || '')}</span>
              <span class="spacer"></span>
              ${st.tokens_est ? `<span class="faint mono">${st.tokens_est}t</span>` : ''}
            </div>
            ${st.summary ? `<div class="muted" style="font-size:11px;padding-left:2px">${esc(st.summary.slice(0, 140))}</div>` : ''}
          `).join('')}
        </div>
      </div>
    `;
  }

  return `
    <aside class="frame ${code ? 'frame-terminal-bottom' : 'frame-side'}">
      <div class="tab-strip">
        ${(['terminal', 'graph', 'checkpoints', 'rules'] as const).map((t) => `
          <button class="tab-btn ${state.sideTab === t ? 'is-active' : ''}" data-side-tab="${t}">${t === 'checkpoints' ? 'Git' : t[0].toUpperCase() + t.slice(1)}</button>
        `).join('')}
        <span class="spacer"></span>
      </div>
      ${body}
    </aside>
  `;
}

function renderCodeEditorStack(): string {
  const active = state.openTabs.find((t) => t.path === state.activeFile);
  const showEd = state.panels.show_editor;
  const showTerm = isTerminalOpen();

  return `
    <div class="frame-editor-stack">
      ${showEd ? `<section class="frame frame-editor" style="${showTerm ? '' : 'flex:1 1 0'}">
        <div class="editor-tabs">
          ${state.openTabs.map((t) => {
            const name = t.path.split('/').pop() || t.path;
            const dirty = t.content !== t.original;
            return `
              <div class="editor-tab ${t.path === state.activeFile ? 'is-active' : ''}" data-switch-tab="${esc(t.path)}" data-ctx-tab="${esc(t.path)}">
                <span>${esc(name)}${dirty ? ' •' : ''}</span>
                <button class="icon-btn sm" data-close-tab="${esc(t.path)}" style="width:16px;height:16px">${icons.close}</button>
              </div>
            `;
          }).join('') || `<span class="faint" style="padding:0 10px;font-size:11.5px">Select a file from the explorer →</span>`}
          <span class="spacer editor-tab-gap"></span>
          ${active ? `<button class="ds-btn ds-btn-primary ds-btn-sm" id="btn-save-active-file" style="margin-right:4px">Save</button>` : ''}
        </div>
        ${active ? `
          <div class="editor-surface">
            <div id="code-editor"></div>
          </div>
        ` : `
          <div style="flex:1;display:flex;align-items:center;justify-content:center;color:var(--ds-text-faint);background:var(--theme-bg-base)">
          </div>
        `}
      </section>` : ''}

      ${showEd && showTerm ? `<div class="splitter splitter-h" data-resize="editor"></div>` : ''}

      ${showTerm ? renderChatSidePane(true).replace('frame-terminal-bottom"', `frame-terminal-bottom" style="${showEd ? '' : 'flex:1 1 0'}"`) : ''}
    </div>
  `;
}

function renderExplorer(): string {
  const tree = buildTree(state.files, state.fileQuery);
  return `
    <aside class="frame frame-explorer" data-ctx-root>
      <div class="frame-head-sm">
        <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${esc(state.status?.codespace.name || 'Explorer')}</span>
      </div>
      <div style="padding:8px 8px 4px">
        <input class="ds-input" id="file-search" value="${esc(state.fileQuery)}" placeholder="Search files" style="height:28px;font-size:12px" />
      </div>
      <div class="pane-body" style="padding:4px 6px 10px;gap:1px">
        ${tree.length ? renderTreeNodes(tree) : '<div class="faint" style="padding:8px;font-size:12px">No files</div>'}
      </div>
    </aside>
  `;
}

function renderModal(): string {
  if (!state.modal) return '';
  if (state.modal === 'codespace') {
    return `
      <div class="modal-backdrop" id="modal-backdrop">
        <div class="modal-card" style="width:460px">
          <div class="frame-header"><span class="crumb-current">Open / Init Codespace</span><button class="icon-btn" id="btn-close-modal">${icons.close}</button></div>
          <div class="pane-body">
            <label class="muted" style="font-size:11.5px">Project Folder Path</label>
            <input class="ds-input" id="modal-cs-path" value="${esc(state.activeDir)}" placeholder="D:\\Project\\MyApp" />
            <label class="muted" style="font-size:11.5px">Display Name (optional)</label>
            <input class="ds-input" id="modal-cs-name" placeholder="MyApp" />
            <div class="row" style="margin-top:8px;justify-content:flex-end">
              <button class="ds-btn" id="btn-modal-relocate">Relocate Moved Folder</button>
              <button class="ds-btn ds-btn-primary" id="btn-modal-init-cs">Open / Init</button>
            </div>
          </div>
        </div>
      </div>
    `;
  }
  if (state.modal === 'usage') {
    const filtered = usageFilter === 'all' ? usageData : usageData.filter(u => u.instance_id === usageFilter);
    return `
      <div class="modal-backdrop" id="modal-backdrop">
        <div class="modal-card usage-dialog-card">
          <div class="usage-topbar">
            <div class="usage-topbar-left">
              <span class="crumb-section">Usage</span>
              <span class="crumb-sep">/</span>
              <select class="composer-select" id="usage-provider-filter">
                <option value="all" ${usageFilter === 'all' ? 'selected' : ''}>All providers</option>
                ${usageData.map(u => `<option value="${esc(u.instance_id)}" ${usageFilter === u.instance_id ? 'selected' : ''}>${esc(u.display_name || u.instance_id)}</option>`).join('')}
              </select>
            </div>
            <div class="row" style="gap:6px">
              <span class="ds-badge">Limits</span>
              <button class="icon-btn" id="btn-refresh-usage" title="Refresh limits" ${usageLoading ? 'disabled' : ''}>&#8635;</button>
              <button class="icon-btn" id="btn-close-modal" title="Close">${icons.close}</button>
            </div>
          </div>
          <div class="usage-body">
            ${usageLoading && !usageData.length ? '<div class="usage-note">Checking official provider usage limits...</div>' : ''}
            ${!usageLoading && !filtered.length ? '<div class="usage-note">Enable a provider with Usage access turned on in Settings &rarr; Providers to view live limits.</div>' : ''}
            ${filtered.map(u => `
              <div class="usage-group">
                <div class="usage-group-head">
                  <span class="t3-prov-badge">${esc(driverBadgeText(u.driver))}</span>
                  <span>${esc(u.display_name || u.driver)}</span>
                  ${u.plan ? `<span class="ds-badge">${esc(u.plan)}</span>` : ''}
                </div>
                ${u.available && u.windows?.length ? u.windows.map(w => {
                  const pace = pacePercent(w);
                  const fillCls = w.left_percent <= 15 ? 'is-low' : u.driver === 'antigravity' ? 'is-antigravity' : u.driver === 'claude' ? 'is-claude' : '';
                  const resetTxt = formatResetCountdown(w.resets_at);
                  return `<div class="usage-card">
                    <div class="usage-card-meta">
                      <span class="usage-card-label">${esc(w.label)}</span>
                      <div class="usage-card-pct"><b>${Math.round(w.left_percent)}%</b><span>left</span></div>
                    </div>
                    <div class="usage-track">
                      <div class="usage-fill ${fillCls}" style="width:${Math.max(0, Math.min(100, w.left_percent))}%"></div>
                      ${pace !== null ? `<div class="usage-pace" style="left:${pace}%" title="Expected elapsed time"></div>` : ''}
                      ${resetTxt ? `<span class="usage-reset">&#8635; ${esc(resetTxt)}</span>` : ''}
                    </div>
                  </div>`;
                }).join('') : `<div class="usage-note">${esc(u.message || 'Live quota windows are not available for this provider.')}</div>`}
              </div>
            `).join('')}
          </div>
        </div>
      </div>
    `;
  }
  if (state.modal === 'thread') {
    return `
      <div class="modal-backdrop" id="modal-backdrop">
        <div class="modal-card" style="width:420px">
          <div class="frame-header"><span class="crumb-current">New Thread</span><button class="icon-btn" id="btn-close-modal">${icons.close}</button></div>
          <div class="pane-body">
            <label class="muted" style="font-size:11.5px">Thread ID</label>
            <input class="ds-input" id="modal-thread-id" placeholder="auth-jwt" />
            <label class="muted" style="font-size:11.5px">Title</label>
            <input class="ds-input" id="modal-thread-title" placeholder="Implement JWT Auth" />
            <div class="row" style="margin-top:8px;justify-content:flex-end">
              <button class="ds-btn" id="btn-close-modal-2">Cancel</button>
              <button class="ds-btn ds-btn-primary" id="btn-modal-create-thread">Create Thread</button>
            </div>
          </div>
        </div>
      </div>
    `;
  }
  // Settings modal (Providers, Rules, Plugins preview, Updates)
  let sBody = '';
  if (state.settingsTab === 'providers') {
    const list = providerInstances.length > 0 ? providerInstances : state.providers.map(p => ({
      id: p.id, driver: p.id, display_name: p.name, enabled: configuredProviders.has(p.id), usage_access: true,
      binary: p.binary, protocol: p.id === 'antigravity' ? 'acp' : 'cli', installed: p.installed, version: p.version,
      supports_resume: p.supports_resume, supports_approvals: p.supports_approvals, supports_catalog: p.supports_catalog,
      supports_effort: p.supports_effort, supports_permissions: p.supports_permissions,
      model_count: catalogs[p.id]?.models?.length || 0, is_default: true, env: [], custom_models: customModels[p.id] || [],
    } as ProviderInstanceView));
    const selected = list.find(p => p.id === inspectedProvider) || list[0];
    const selCat = selected ? (catalogs[selected.id] || catalogs[selected.driver]) : undefined;
    const selModelCount = selCat?.models?.length || selected?.model_count || 0;
    const selStatusText = !selected ? '' : !selected.enabled ? 'Disabled' : !selected.installed ? 'Not installed' : selModelCount > 0 ? `Authenticated · ${selModelCount} models` : 'Runtime detected';
    const signInHint = !selected ? '' : selected.driver === 'antigravity'
      ? 'Antigravity uses the official local agy ACP runtime. Sign in with agy login.'
      : selected.driver === 'codex' ? 'Sign in with codex login on this machine.'
      : selected.driver === 'opencode' ? 'Uses the local OpenCode CLI or an optional running server URL.'
      : `Sign in with ${selected.binary} before enabling it.`;
    sBody = `
      <div class="t3-prov-wrap">
        <div class="t3-prov-topbar">
          <div class="t3-prov-topbar-title">Providers <button class="t3-prov-icon-btn" id="t3-add-toggle" title="Add provider account">+</button></div>
          <div class="t3-prov-topbar-actions">
            <button class="ds-btn ds-btn-sm" id="t3-refresh-catalogs" ${catalogsRefreshing ? 'disabled' : ''}>${catalogsRefreshing ? 'Refreshing...' : 'Refresh models'}</button>
            <span class="muted">Checked ${esc(formatRelativeTime(providerCheckedAt))}</span>
            <button class="t3-prov-icon-btn" id="rescan-providers" title="Refresh runtimes">&#8635;</button>
          </div>
        </div>
        <div class="t3-prov-shell">
          <nav class="t3-prov-rail" aria-label="Provider instances">
            ${list.map(p => {
              const pCat = catalogs[p.id] || catalogs[p.driver];
              const mCount = pCat?.models?.length || p.model_count || 0;
              const dotCls = !p.enabled ? 'is-off' : p.installed ? 'is-ok' : 'is-warn';
              const sub = !p.enabled ? 'Disabled' : !p.installed ? 'Not installed' : p.account ? p.account : mCount > 0 ? `Ready · ${mCount} models` : 'Runtime detected';
              return `<div class="t3-prov-row ${p === selected ? 'is-active' : ''} ${!p.enabled ? 'is-disabled' : ''}" data-inspect-provider="${esc(p.id)}">
                <span class="t3-prov-badge">${esc(driverBadgeText(p.driver))}</span>
                <div class="t3-prov-row-meta">
                  <div class="t3-prov-row-top">
                    <span class="t3-prov-row-name">${esc(p.display_name || p.id)}</span>
                    ${p.version ? `<span class="t3-prov-ver">v${esc(p.version.replace(/^v/i, ''))}</span>` : ''}
                  </div>
                  <div class="t3-prov-row-sub"><span class="t3-dot ${dotCls}"></span><span>${esc(sub)}</span></div>
                </div>
                <button type="button" role="switch" aria-checked="${p.enabled}" aria-label="Toggle ${esc(p.display_name)}" class="t3-switch ${p.enabled ? 'is-on' : ''}" data-inst-toggle="${esc(p.id)}"></button>
              </div>`;
            }).join('')}
            <button type="button" class="t3-prov-add" id="t3-add-provider-btn">+ Add provider</button>
            ${addMenuOpen ? `<div class="t3-add-menu">
              ${state.providers.map(d => `<button type="button" class="ds-btn ds-btn-sm" data-add-driver="${esc(d.id)}">+ ${esc(d.name)}</button>`).join('')}
            </div>` : ''}
          </nav>
          <section class="t3-prov-detail">
            ${selected ? `
              <div class="t3-prov-dhead">
                <div class="t3-prov-dhead-left">
                  <span class="t3-prov-badge">${esc(driverBadgeText(selected.driver))}</span>
                  <h3>${esc(selected.display_name || selected.id)}</h3>
                </div>
                <div class="row" style="gap:6px">
                  ${selected.version ? `<span class="t3-prov-ver">v${esc(selected.version.replace(/^v/i, ''))}</span>` : ''}
                  ${!selected.is_default ? `<button type="button" class="t3-prov-icon-btn is-danger" data-delete-inst="${esc(selected.id)}" title="Remove this provider account">&#128465;</button>` : ''}
                </div>
              </div>

              <div class="t3-prov-sec-title">Status</div>
              <div class="t3-prov-field">
                <div class="t3-prov-field-info">
                  <div class="row" style="gap:6px"><span class="t3-dot ${!selected.enabled ? 'is-off' : selected.installed ? 'is-ok' : 'is-warn'}"></span><b>${esc(selStatusText)}</b></div>
                  <small>${esc(signInHint)}</small>
                  ${catalogState[selected.id] ? `<small>${esc(catalogState[selected.id])}</small>` : ''}
                </div>
                <div class="t3-prov-field-ctrl">
                  ${selected.driver === 'antigravity' && selected.installed ? `<button class="ds-btn ds-btn-sm" id="update-antigravity" ${updatingAntigravity ? 'disabled' : ''}>${updatingAntigravity ? 'Updating...' : 'Update Antigravity (agy ACP)'}</button>` : ''}
                  ${selected.driver !== 'antigravity' && (!selected.installed || installedByAide.has(selected.driver)) ? `<button class="ds-btn ds-btn-sm" data-install-provider="${esc(selected.driver)}" ${providerPackageBusy ? 'disabled' : ''}>${providerPackageBusy === selected.driver ? 'Working...' : selected.installed ? 'Update via npm' : 'Install via npm'}</button>` : ''}
                </div>
              </div>

              <div class="t3-prov-field">
                <div class="t3-prov-field-info"><b>Display name</b><small>Custom label shown in the sidebar and model picker.</small></div>
                <div class="t3-prov-field-ctrl"><input class="ds-input" id="inst-display-name" value="${esc(selected.display_name || '')}" placeholder="${esc(selected.driver)}" /></div>
              </div>

              <div class="t3-prov-field">
                <div class="t3-prov-field-info"><b>Usage access</b><small>Reads local session metadata where supported by the CLI.</small></div>
                <div class="t3-prov-field-ctrl"><button type="button" role="switch" aria-checked="${selected.usage_access}" class="t3-switch ${selected.usage_access ? 'is-on' : ''}" id="inst-usage-toggle"></button></div>
              </div>

              <div class="t3-prov-sec-title">Setup</div>
              <div class="t3-prov-field">
                <div class="t3-prov-field-info"><b>Environment</b><small>Device that runs this provider.</small></div>
                <div class="t3-prov-field-ctrl"><span class="muted">${esc(providerEnvName)}</span></div>
              </div>
              <div class="t3-prov-field">
                <div class="t3-prov-field-info">
                  <b>Runtime</b>
                  <small>${selected.installed ? esc(selected.resolved_path || selected.binary) : 'Not installed on PATH.'}</small>
                  <div class="row" style="flex-wrap:wrap;gap:4px;margin-top:4px">
                    ${selected.supports_resume ? '<span class="ds-badge ds-badge-green">Resume</span>' : ''}
                    ${selected.supports_approvals ? '<span class="ds-badge ds-badge-green">Live Approvals</span>' : ''}
                    ${selected.supports_catalog ? '<span class="ds-badge ds-badge-green">Catalog</span>' : ''}
                    ${selected.supports_effort ? '<span class="ds-badge ds-badge-green">Effort</span>' : ''}
                    ${selected.supports_permissions ? '<span class="ds-badge ds-badge-green">Permissions</span>' : ''}
                  </div>
                </div>
                <div class="t3-prov-field-ctrl">
                  <span class="muted">${selected.installed ? 'Installed.' : 'Missing'}</span>
                  <button class="ds-btn ds-btn-sm" data-reload-models="${esc(selected.id)}">Check catalog</button>
                </div>
              </div>
              <div class="t3-prov-field">
                <div class="t3-prov-field-info"><b>Account</b><small>${!selected.is_default ? 'Set a separate profile/home folder below to run another account.' : 'Uses your local official CLI login.'}</small></div>
                <div class="t3-prov-field-ctrl"><span class="muted">${esc(selected.account || 'Provider default')}</span></div>
              </div>

              <div class="t3-prov-sec-title">Runtime</div>
              <div class="t3-prov-field">
                <div class="t3-prov-field-info"><b>Binary path</b><small>Optional override path to the ${esc(selected.binary)} executable.</small></div>
                <div class="t3-prov-field-ctrl"><input class="ds-input" id="inst-binary-path" value="${esc(selected.binary_path || '')}" placeholder="${esc(selected.binary)}" /></div>
              </div>
              ${selected.driver === 'antigravity' ? `<div class="t3-prov-field">
                <div class="t3-prov-field-info"><b>Sign-in method</b><small>Official authentication mode for agy ACP.</small></div>
                <div class="t3-prov-field-ctrl"><select class="composer-select" id="inst-signin-method">
                  <option value="google_account" ${(selected.sign_in_method || 'google_account') === 'google_account' ? 'selected' : ''}>Google account</option>
                  <option value="gemini_enterprise" ${selected.sign_in_method === 'gemini_enterprise' ? 'selected' : ''}>Gemini Enterprise</option>
                  <option value="api_key" ${selected.sign_in_method === 'api_key' ? 'selected' : ''}>Gemini API key</option>
                </select></div>
              </div>` : ''}
              ${selected.driver === 'opencode' ? `<div class="t3-prov-field">
                <div class="t3-prov-field-info"><b>Server URL</b><small>Leave blank to spawn OpenCode locally when needed.</small></div>
                <div class="t3-prov-field-ctrl"><input class="ds-input" id="inst-server-url" value="${esc(selected.server_url || '')}" placeholder="http://127.0.0.1:4096" /></div>
              </div>
              <div class="t3-prov-field">
                <div class="t3-prov-field-info"><b>Server password</b><small>Stored locally in %AppData%\\AIDE\\providers.json.</small></div>
                <div class="t3-prov-field-ctrl"><input type="password" class="ds-input" id="inst-server-password" value="${esc(selected.server_password || '')}" placeholder="Not set" /></div>
              </div>` : ''}
              <div class="t3-prov-field">
                <div class="t3-prov-field-info"><b>${selected.driver === 'codex' ? 'CODEX_HOME path' : 'Profile / Home folder'}</b><small>Optional isolated folder for multi-account sign-in.</small></div>
                <div class="t3-prov-field-ctrl"><input class="ds-input" id="inst-home-dir" value="${esc(selected.home_dir || '')}" placeholder="Provider default" /></div>
              </div>
              ${['claude', 'gemini'].includes(selected.driver) ? `<div class="t3-prov-field">
                <div class="t3-prov-field-info"><b>Custom model IDs</b><small>Comma-separated extra model IDs.</small></div>
                <div class="t3-prov-field-ctrl"><input class="ds-input" id="inst-custom-models" value="${esc((selected.custom_models || []).join(', '))}" placeholder="model-a, model-b" /></div>
              </div>` : ''}

              <div class="t3-prov-sec-title">Environment</div>
              <div class="t3-prov-field" style="align-items:flex-start">
                <div class="t3-prov-field-info"><b>Variables</b><small>API keys, base URLs, and other per-instance CLI settings.</small></div>
                <div class="t3-prov-field-ctrl"><button type="button" class="ds-btn ds-btn-sm" id="inst-add-env">+ Add variable</button></div>
              </div>
              <div class="t3-env-list">
                ${(selected.env || []).map((ev, idx) => `<div class="t3-env-row" data-env-idx="${idx}">
                  <input class="ds-input" data-env-name="${idx}" value="${esc(ev.name)}" placeholder="NAME" />
                  <input class="ds-input" data-env-val="${idx}" type="${ev.sensitive ? 'password' : 'text'}" value="${esc(ev.value)}" placeholder="value" />
                  <button type="button" class="ds-btn ds-btn-sm" data-env-secret="${idx}">${ev.sensitive ? 'Show' : 'Hide'}</button>
                  <button type="button" class="t3-prov-icon-btn is-danger" data-env-del="${idx}" title="Remove variable">&times;</button>
                </div>`).join('')}
              </div>
            ` : '<p class="muted">Select a provider on the left.</p>'}
          </section>
        </div>
      </div>`;
  } else if (state.settingsTab === 'rules') {
    sBody = `
      <div class="ds-tile">
        <div class="row"><b>Active Workflow</b><span class="ds-badge ${state.status?.rules.strict ? 'ds-badge-amber' : ''}">${state.status?.rules.strict ? 'strict: true' : 'warn mode'}</span></div>
        <div class="muted mono" style="font-size:11.5px">${esc((state.status?.rules.pipeline || []).join(' → '))}</div>
      </div>
      <div class="muted" style="font-size:12px">Edit per-codespace rules in the <b>Rules</b> tab or <code>.ai/rules.md</code>.</div>
    `;
  } else if (state.settingsTab === 'plugins') {
    sBody = `
      <div class="ds-tile"><b>AIDE integrations</b><p class="muted">Connect external agents to project context through MCP.</p></div>
      <input class="ds-input" id="plugin-search" placeholder="Search integrations" aria-label="Search integrations" />
      <div class="plugin-filters"><button class="tab-btn is-active" data-plugin-filter="available">Available</button><button class="tab-btn" data-plugin-filter="installed">Installed</button></div>
      <div class="plugin-grid"><article class="ds-tile" id="plugin-mcp"><b>MCP Server</b><p class="muted">Expose AIDE context, rules, and lean search over stdio.</p><code>aide-cli mcp</code></article></div>
      <p class="muted" id="plugin-empty" hidden>No matching installed extensions.</p>
    `;
  } else {
    sBody = `
      <div class="ds-tile">
        <div class="row">
          <b>AIDE v${esc(state.version)}</b>
          <span class="spacer"></span>
          <button class="ds-btn ds-btn-sm" id="btn-check-update">Check Updates</button>
          ${state.updateInfo?.update_available ? `<button class="ds-btn ds-btn-primary ds-btn-sm" id="btn-apply-update">Update &amp; Restart</button>` : ''}
        </div>
        ${state.updateInfo ? `
          <div class="muted" style="font-size:12px">Latest: <b>${esc(state.updateInfo.latest_version)}</b> · ${state.updateInfo.update_available ? '<span style="color:var(--ds-green)">Update available</span>' : 'Up to date'}</div>
          ${state.updateInfo.notes ? `<pre class="code-block" style="max-height:140px">${esc(state.updateInfo.notes)}</pre>` : ''}
        ` : `<div class="faint" style="font-size:11.5px">Checks GitHub Releases latest.json, verifies SHA-256, replaces aide.exe, and auto-reopens AIDE.</div>`}
      </div>
      <div class="ds-tile">
        <div class="row"><b>Global Settings File</b><span class="spacer"></span><button class="ds-btn ds-btn-sm" id="btn-reset-layout">Reset Layout</button></div>
        <div class="muted mono" style="font-size:11px;word-break:break-all">${esc(state.globalDir ? `${state.globalDir}\\settings.json` : '%AppData%\\AIDE\\settings.json')}</div>
      </div>
    `;
  }

  if (state.settingsTab === 'general') {
    sBody = `<h3>Workspace layout</h3><div class="ds-tile"><label class="row">Default view <span class="spacer"></span><select class="composer-select" id="default-view"><option value="chat">Chat</option><option value="code" ${state.mode === 'code' ? 'selected' : ''}>Code</option></select></label></div>
      <h3>Updates</h3><div class="ds-tile"><label class="row">Auto-check &amp; update on startup <span class="spacer"></span><button type="button" role="switch" aria-checked="${state.autoUpdate}" id="toggle-auto-update" class="t3-switch ${state.autoUpdate ? 'is-on' : ''}"></button></label></div>
      <h3>Local settings</h3><div class="ds-tile"><div class="row"><b>Global Settings File</b><span class="spacer"></span><button id="general-reset-layout" class="ds-btn">Reset Layout</button></div><code>${esc(state.globalDir)}&#92;settings.json</code></div>`;
  } else if (state.settingsTab === 'about') {
    sBody = `<h3>App</h3><div class="ds-tile"><b>AIDE</b><p>${esc(state.version)}</p><p class="muted">GPL-3.0</p></div>`;
  } else if (state.settingsTab === 'environments') {
    sBody = `<h3>Local environment</h3><div class="ds-tile"><b>${esc(profileName)}</b><p class="muted">Providers run on this device.</p></div>`;
  } else if (state.settingsTab === 'console') {
    sBody = `<h3>Current app status</h3><pre class="code-block">${esc(state.statusText || 'Ready')}</pre>`;
  } else if (state.settingsTab === 'notifications') {
    sBody = `<h3>Chat</h3><label class="ds-tile row">Notify when an agent replies <input type="checkbox" id="notify-reply" ${localStorage.getItem('aide.notify') === 'on' ? 'checked' : ''}></label>`;
  } else if (state.settingsTab === 'keybindings') {
    sBody = '<h3>Chat and navigation</h3><div class="ds-tile">Send prompt <kbd>Ctrl + Enter</kbd></div><div class="ds-tile">Close overlay <kbd>Esc</kbd></div>';
  }
  if (state.settingsTab === "appearance") sBody = appearanceMarkup();
  return `
    <div class="modal-backdrop" id="modal-backdrop">
      <div class="modal-card settings-card">
        <div class="settings-grid"><nav class="settings-nav" aria-label="Settings sections">
          ${(['general', 'appearance', 'keybindings', 'providers', 'rules', 'plugins', 'environments', 'notifications', 'console', 'updates', 'about'] as const).map((t) => `
            <button class="tab-btn ${state.settingsTab === t ? 'is-active' : ''}" data-settings-tab="${t}">${t[0].toUpperCase() + t.slice(1)}</button>
          `).join('')}
        </nav>
        <section class="settings-content"><div class="frame-header"><span class="crumb-section">Settings /</span><span class="crumb-current">${state.settingsTab[0].toUpperCase() + state.settingsTab.slice(1)}</span><span class="spacer"></span><button class="icon-btn" id="btn-close-modal" aria-label="Close settings">${icons.close}</button></div><div class="pane-body">${sBody}</div></section></div>
      </div>
    </div>
  `;
}

async function changeThread(dir: string, id: string, action: string, title = '') {
  try {
    await call('UpdateThread', dir, id, action, title);
    if ((action === 'trash' || action === 'archive') && state.activeDir === dir) {
      const threads = state.threadsByDir[dir] || [];
      let cursor = state.activeThreadId || 'default';
      const seen = new Set<string>();
      while (cursor && !seen.has(cursor)) {
        if (cursor === id) { state.activeThreadId = ''; break; }
        seen.add(cursor);
        cursor = threads.find(thread => thread.id === cursor)?.parent_id || '';
      }
    }
    await refreshAll();
  } catch (error) { toast(String(error), 'error'); render(); }
}
function renderContextMenu(): string {
  const m = state.ctxMenu;
  if (!m) return '';
  if (m.thread !== undefined) {
    const thread = state.threadsByDir[m.dir || '']?.find(item => item.id === m.thread);
    return `<div class="ctx-menu" style="left:${m.x}px;top:${m.y}px">
      ${thread?.deleted || thread?.archived ? '<button class="ctx-item" data-ctx-action="thread-restore">Restore</button>' : `<button class="ctx-item" data-ctx-action="branch-thread">New subthread</button>`}
      ${thread && !thread.deleted && !thread.archived ? `<button class="ctx-item" data-ctx-action="thread-pin">${thread.pinned ? 'Unpin' : 'Pin'}</button>
      <button class="ctx-item" data-ctx-action="thread-unread">Mark ${thread.unread ? 'read' : 'unread'}</button>
      <button class="ctx-item" data-ctx-action="thread-rename">Rename...</button>
      <button class="ctx-item" data-ctx-action="thread-retitle">Regenerate title on next reply</button>
      <button class="ctx-item" data-ctx-action="thread-copy">Copy thread reference</button>
      <button class="ctx-item" data-ctx-action="thread-${thread.archived ? 'restore' : 'archive'}">${thread.archived ? 'Restore' : 'Archive'}</button>
      <button class="ctx-item danger" data-ctx-action="thread-trash">Delete...</button>` : ''}
    </div>`;
  }
  if (m.codespace) return `<div class="ctx-menu" style="left:${m.x}px;top:${m.y}px"><button class="ctx-item" data-ctx-action="remove-codespace">Remove from AIDE</button></div>`;
  if (m.tab !== undefined) {
    const idx = state.openTabs.findIndex(t => t.path === m.tab);
    const hasRight = idx >= 0 && idx < state.openTabs.length - 1;
    return `<div class="ctx-menu" style="left:${m.x}px;top:${m.y}px" id="ctx-menu">
      <button class="ctx-item" data-ctx-action="tab-close">Close</button>
      <button class="ctx-item" data-ctx-action="tab-close-others">Close Others</button>
      <button class="ctx-item" data-ctx-action="tab-close-right" ${hasRight ? '' : 'disabled style="opacity:.4;pointer-events:none"'}>Close to the Right</button>
      <button class="ctx-item" data-ctx-action="tab-close-saved">Close Saved</button>
      <button class="ctx-item" data-ctx-action="tab-close-all">Close All</button>
      <div class="ctx-sep"></div>
      <button class="ctx-item" data-ctx-action="copy-abs-path">Copy Path</button>
      <button class="ctx-item" data-ctx-action="copypath">Copy Relative Path</button>
      <div class="ctx-sep"></div>
      <button class="ctx-item" data-ctx-action="mention">Add File to Chat</button>
      <button class="ctx-item" data-ctx-action="reveal">Reveal in File Explorer</button>
    </div>`;
  }
  const hasClip = !!state.explorerClip;
  return `
    <div class="ctx-menu" style="left:${m.x}px;top:${m.y}px" id="ctx-menu">
      ${m.isDir ? `<button class="ctx-item" data-ctx-action="newfile">New File...</button><button class="ctx-item" data-ctx-action="newfolder">New Folder...</button><button class="ctx-item" data-ctx-action="folder-terminal">Open in Terminal</button>` : `<button class="ctx-item" data-ctx-action="open">Open in Editor</button>`}
      <button class="ctx-item" data-ctx-action="reveal">Reveal in File Explorer</button>
      <div class="ctx-sep"></div>
      ${m.root ? '' : `<button class="ctx-item" data-ctx-action="cut-entry">Cut</button><button class="ctx-item" data-ctx-action="copy-entry">Copy</button>`}
      ${m.isDir ? `<button class="ctx-item" data-ctx-action="paste-entry" ${hasClip ? '' : 'disabled style="opacity:.4;pointer-events:none"'}>Paste${hasClip ? ` (${esc(state.explorerClip!.mode)})` : ''}</button>` : ''}
      <div class="ctx-sep"></div>
      <button class="ctx-item" data-ctx-action="copy-abs-path">Copy Path</button>
      <button class="ctx-item" data-ctx-action="copypath">Copy Relative Path</button>
      <button class="ctx-item" data-ctx-action="copy-tree-root">Copy File Tree</button>
      ${m.isDir ? `<button class="ctx-item" data-ctx-action="copy-tree-here">Copy File Tree From This Directory</button>` : ''}
      <button class="ctx-item" data-ctx-action="copy-dir-tree">Copy Directory Tree</button>
      <button class="ctx-item" data-ctx-action="mention">Add @${esc(m.path.split('/').pop() || m.path)} to Chat</button>
      ${m.root ? '' : `<div class="ctx-sep"></div><button class="ctx-item" data-ctx-action="rename-entry">Rename...</button><button class="ctx-item danger" data-ctx-action="delete-entry">Delete</button>`}
    </div>
  `;
}

let bindings: AbortController | undefined;
let profileName = "Local user";

let editorModule: Promise<typeof import("./editor")> | undefined;
type PermissionCard = { question: boolean; id: string; title: string; options: { optionId: string; name: string }[] };
let activeTurn: { dir: string; thread: string; key: string; text: string; permission?: PermissionCard; activity?: string[] } | undefined;
let dialogTrigger: HTMLElement | null = null;
let tabsDir = "";
function saveEditor() {
  if (!tabsDir) return;
  try {
    localStorage.setItem('aide.editor:' + tabsDir, JSON.stringify({ tabs: state.openTabs, active: state.activeFile }));
    localStorage.setItem('aide.last-workspace', tabsDir);
  } catch { /* Storage may be full. */ }
}
function render() {
  restoreProviderPreference();
  if (tabsDir !== state.activeDir) {
    tabsDir = state.activeDir;
    try {
      const saved = JSON.parse(localStorage.getItem('aide.editor:' + tabsDir) || '{}');
      state.openTabs = Array.isArray(saved.tabs) ? saved.tabs : [];
      state.activeFile = saved.active || '';
    } catch { state.openTabs = []; state.activeFile = ''; }
  }
  const root = document.getElementById('app')!;
  const previousModal = root.querySelector('.modal-card');
  if (state.modal && !previousModal) dialogTrigger = document.activeElement instanceof HTMLElement ? document.activeElement : null;
  const prevScroll = document.getElementById('chat-scroll')?.scrollTop;

  const l = state.layout;
  const styleVars = `--sidebar-w:${l.sidebar_width}px;--side-w:${l.side_width}px;--explorer-w:${l.explorer_width}px;--chat-ratio:${l.chat_ratio};--editor-ratio:${l.editor_ratio}`;

  const markup = `
    <header class="titlebar"><div class="titlebar-space"><button id="btn-brand" class="brand-btn" aria-label="Expand sidebar"><img src="./logo.svg" alt="" class="brand-logo" /><span class="brand-title">AIDE</span></button><nav class="titlebar-menu" aria-label="Workspace menu"><button id="menu-open">Open Folder</button><button id="menu-usage">Usage</button><button id="menu-settings">Settings</button></nav></div><button class="titlebar-project" id="titlebar-open">${esc(state.codespaces.find(entry => entry.path === state.activeDir)?.name || "Open Folder")}</button><div class="titlebar-actions">
          <div class="panel-toggles" aria-label="Toggle panels">
            ${state.mode === 'code' ? `<button class="panel-toggle-btn ${state.panels.show_editor ? 'is-on' : ''}" data-toggle-panel="editor" title="Toggle Code Editor"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><polyline points="8 8 4 12 8 16"/><polyline points="16 8 20 12 16 16"/></svg></button>` : ''}
            <button class="panel-toggle-btn ${isTerminalOpen() ? 'is-on' : ''}" data-toggle-panel="terminal" title="${state.mode === 'chat' ? 'Toggle Terminal panel (this codespace)' : 'Toggle bottom panel (this codespace)'}"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="3" y="4" width="18" height="16" rx="2"/><line x1="3" y1="14" x2="21" y2="14"/></svg></button>
            ${state.mode === 'code' ? `<button class="panel-toggle-btn ${state.panels.show_explorer ? 'is-on' : ''}" data-toggle-panel="explorer" title="Toggle File Explorer"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="3" y="4" width="18" height="16" rx="2"/><line x1="15" y1="4" x2="15" y2="20"/></svg></button>` : ''}
          </div>
          <div class="mode-switch" role="tablist" aria-label="Workspace mode">
            <button class="mode-btn ${state.mode === 'chat' ? 'is-active' : ''}" data-mode="chat">Chat</button>
            <button class="mode-btn ${state.mode === 'code' ? 'is-active' : ''}" data-mode="code">Code</button>
          </div><button data-window="minimize" aria-label="Minimize"><svg viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor" aria-hidden="true"><path d="M3 8h10"/></svg></button><button data-window="maximize" aria-label="Toggle maximize"><svg viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor" aria-hidden="true"><rect x="3.5" y="3.5" width="9" height="9"/></svg></button><button data-window="close" aria-label="Close"><svg viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor" aria-hidden="true"><path d="m4 4 8 8m0-8-8 8"/></svg></button></div></header>
    <div class="app-root mode-${state.mode}" id="app-root" style="${styleVars}">
      ${renderSidebar()}
      ${state.sidebarCollapsed ? `<div style="width:8px;flex-shrink:0"></div>` : `<div class="splitter splitter-v" data-resize="sidebar"></div>`}
      ${state.mode === 'chat'
        ? `${renderChatPane()}${isTerminalOpen() ? `<div class="splitter splitter-v" data-resize="side"></div>${renderChatSidePane()}` : ''}`
        : `<div class="frame-code-center" id="code-center">${renderChatPane()}${state.panels.show_editor || isTerminalOpen() ? `<div class="splitter splitter-v" data-resize="chat"></div>${renderCodeEditorStack()}` : ''}</div>${state.panels.show_explorer ? `<div class="splitter splitter-v" data-resize="explorer"></div>${renderExplorer()}` : ''}`
      }
    </div>
    ${renderModal()}
    ${state.updating ? `<div class="modal-backdrop update-overlay"><section class="modal-card ds-tile" role="alertdialog" aria-modal="true" aria-label="AIDE update"><b>AIDE update</b><progress aria-label="Update progress"></progress><p role="status">${esc(state.updating)}</p></section></div>` : ''}
    ${renderContextMenu()}
  `;

  const template = document.createElement('div');
  template.innerHTML = markup;
  enhanceSelects(template);
  bindings?.abort();
  bindings = new AbortController();
  morphdom(root, template, {
    childrenOnly: true,
    onBeforeElChildrenUpdated: element => element.id !== 'code-editor' && element.id !== 'native-terminal-host',
  });
  const editorHost = root.querySelector<HTMLElement>('#code-editor');
  if (editorHost || editorModule) {
    editorModule ??= import('./editor');
    void editorModule.then(editor => {
      if (editorHost !== root.querySelector('#code-editor')) return;
      editor.mountEditor(editorHost, state.activeDir + '::' + state.activeFile,
        state.openTabs.find(tab => tab.path === state.activeFile), saveEditor);
    }).catch(error => toast(String(error), 'error'));
  }
  const modal = root.querySelector<HTMLElement>('.modal-card');
  if (modal) {
    modal.setAttribute('role', 'dialog');
    modal.setAttribute('aria-modal', 'true');
    modal.setAttribute('aria-label', modal.querySelector('.crumb-current')?.textContent || 'AIDE');
    if (!previousModal) modal.querySelector<HTMLElement>('button, input')?.focus();
  } else if (previousModal) {
    dialogTrigger?.focus();
    dialogTrigger = null;
  }

  const curKey = threadKey();
  const curMsgCount = currentMessages().length;
  const threadChanged = curKey !== lastScrolledThreadKey || (curKey === lastScrolledThreadKey && lastScrolledMsgCount === 0 && curMsgCount > 0);
  if (forceScrollBottom || threadChanged) {
    const el = document.getElementById('chat-scroll');
    if (el) el.scrollTop = el.scrollHeight;
    forceScrollBottom = false;
    lastScrolledThreadKey = curKey;
    lastScrolledMsgCount = curMsgCount;
  } else if (prevScroll !== undefined) {
    const el = document.getElementById('chat-scroll');
    if (el) el.scrollTop = prevScroll;
    lastScrolledMsgCount = curMsgCount;
  }
  const terminalHost = root.querySelector<HTMLElement>('#native-terminal-host');
  if (terminalHost && state.activeDir) {
    const dir = state.activeDir;
    const group = terminalGroup();
    const id = group.selected;
    const session = group.sessions.find(item => item.id === id);
    const key = terminalKey(dir, id);
    terminalModule ??= import('./terminal');
    void terminalModule.then(module => {
      if (terminalHost.isConnected && state.activeDir === dir && terminalKey(dir, terminalGroup().selected) === key) {
        module.mountTerminal(terminalHost, key, dir, call, session?.folder, session?.worktree);
      }
    }).catch(error => toast(String(error), 'error'));
  }

  saveEditor();
  bindEvents(root);
  bindAppearance(root, bindings.signal);
}

async function sendPrompt() {
  const text = state.promptDraft.trim();
  const attachments = currentAttachments();
  if (!readyProviders().some(provider => provider.id === state.selectedProvider)) { toast("Set up a provider before sending", "error"); return; }
  if (!text || !state.activeDir || state.promptRunning) return;
  const key = threadKey();
  const thread = state.activeThreadId || 'default';
  state.promptDraft = '';
  pushMsg({ id: String(Date.now()), role: 'user', text, time: nowTime() });
  state.promptRunning = true;
  forceScrollBottom = true;
  const turn: NonNullable<typeof activeTurn> = { dir: state.activeDir, thread, key, text: '' };
  activeTurn = turn;
  render();
  let reading = false;
  const progress = window.setInterval(async () => {
    if (reading) return;
    reading = true;
    try {
      const [output, permission, activity] = await Promise.all([
        call<string>('ReadTurnProgress', turn.dir, turn.thread),
        call<PermissionCard | null>('ReadTurnPermission', turn.dir, turn.thread),
        call<string[] | null>('ReadTurnActivity', turn.dir, turn.thread),
      ]);
      if (activeTurn !== turn) return;
      if (permission?.id !== turn.permission?.id || activity?.length !== turn.activity?.length) {
        turn.activity = activity ?? undefined;
        turn.permission = permission ?? undefined;
        if (output) turn.text = output;
        render();
      }
      if (!output || output === turn.text) return;
      turn.text = output;
      const view = document.getElementById('turn-progress');
      if (view && threadKey() === turn.key) {
        view.textContent = output;
        const scroller = document.getElementById('chat-scroll');
        if (scroller && scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight < 140) {
          scroller.scrollTop = scroller.scrollHeight;
        }
      }
    } catch {
      // The final turn response reports provider failures.
    } finally {
      reading = false;
    }
  }, 350);
  try {
    const result = await call<{ messages: ChatMsg[]; warning?: string }>('RunThreadTurn', turn.dir, thread, state.selectedProvider, state.selectedRole, text, providerModels[state.selectedProvider] || '', ['codex', 'antigravity'].includes(state.selectedProvider) ? codexEffort : '', attachments);
    attachmentDrafts.delete(key);
    state.messages[key] = result.messages;
    state.statusText = result.warning || 'Turn complete';
    turnJustFinished = true;
    window.clearTimeout(turnDoneTimer);
    turnDoneTimer = window.setTimeout(() => { turnJustFinished = false; render(); }, 4000);
    if (localStorage.getItem('aide.notify') === 'on') toast('Agent reply received');
    if (result.warning) toast(result.warning, 'error');
  } catch (error) {
    state.statusText = String(error);
    toast(String(error), 'error');
  }
  window.clearInterval(progress);
  activeTurn = undefined;
  state.promptRunning = false;
  await refreshAll();
  const cs = document.getElementById('chat-scroll');
  if (cs) cs.scrollTop = cs.scrollHeight;
}

function bindEvents(root: HTMLElement) {
  root.querySelector('#update-antigravity')?.addEventListener('click', async () => {
    if (updatingAntigravity) return;
    updatingAntigravity = true;
    render();
    try {
      await call('UpdateAntigravity');
      providerScan = undefined;
      loadProviders();
      toast('Antigravity update check completed');
    } catch (error) { toast(String(error), 'error'); }
    finally { updatingAntigravity = false; render(); }
  }, { signal: bindings?.signal });

  root.querySelectorAll<HTMLElement>('[data-inspect-provider]').forEach(el => el.addEventListener('click', (e) => {
    if ((e.target as HTMLElement)?.closest('[data-inst-toggle]')) return;
    inspectedProvider = el.dataset.inspectProvider || '';
    render();
  }, { signal: bindings?.signal }));
  root.querySelectorAll<HTMLButtonElement>('[data-inst-toggle]').forEach(btn => btn.addEventListener('click', async (e) => {
    e.stopPropagation();
    const id = btn.dataset.instToggle!;
    const inst = providerInstances.find(p => p.id === id);
    if (!inst) return;
    inst.enabled = !inst.enabled;
    await saveProviderInstance(inst);
  }, { signal: bindings?.signal }));
  const toggleAddMenu = () => { addMenuOpen = !addMenuOpen; render(); };
  root.querySelector('#t3-add-toggle')?.addEventListener('click', toggleAddMenu, { signal: bindings?.signal });
  root.querySelector('#t3-add-provider-btn')?.addEventListener('click', toggleAddMenu, { signal: bindings?.signal });
  root.querySelectorAll<HTMLButtonElement>('[data-add-driver]').forEach(btn => btn.addEventListener('click', async () => {
    const driver = btn.dataset.addDriver!;
    try {
      const created = await call<ProviderInstance>('AddProviderInstance', driver, '');
      addMenuOpen = false;
      inspectedProvider = created.id;
      loadProviders(true);
      toast(`Added ${created.display_name}`);
    } catch (err) { toast(String(err), 'error'); }
  }, { signal: bindings?.signal }));
  root.querySelectorAll<HTMLButtonElement>('[data-delete-inst]').forEach(btn => btn.addEventListener('click', async () => {
    const id = btn.dataset.deleteInst!;
    try {
      await call('DeleteProviderInstance', id);
      inspectedProvider = '';
      loadProviders(true);
      toast('Provider instance removed');
    } catch (err) { toast(String(err), 'error'); }
  }, { signal: bindings?.signal }));
  root.querySelector('#t3-refresh-catalogs')?.addEventListener('click', async () => {
    if (catalogsRefreshing) return;
    catalogsRefreshing = true;
    render();
    try {
      const resp = await call<CachedCatalogsResp>('RefreshAllCatalogs');
      applyCachedCatalogs(resp);
      providerCheckedAt = resp.updated_at || new Date().toISOString();
      toast('Model catalogs refreshed');
    } catch (err) { toast(String(err), 'error'); }
    finally { catalogsRefreshing = false; render(); }
  }, { signal: bindings?.signal });
  const activeInst = () => {
    const targetId = inspectedProvider || providerInstances[0]?.id;
    return providerInstances.find(p => p.id === targetId);
  };
  root.querySelector<HTMLInputElement>('#inst-display-name')?.addEventListener('change', e => {
    const inst = activeInst(); if (!inst) return;
    inst.display_name = (e.currentTarget as HTMLInputElement).value.trim() || inst.driver;
    void saveProviderInstance(inst);
  }, { signal: bindings?.signal });
  root.querySelector('#inst-usage-toggle')?.addEventListener('click', () => {
    const inst = activeInst(); if (!inst) return;
    inst.usage_access = !inst.usage_access;
    void saveProviderInstance(inst);
  }, { signal: bindings?.signal });
  root.querySelector<HTMLInputElement>('#inst-binary-path')?.addEventListener('change', e => {
    const inst = activeInst(); if (!inst) return;
    inst.binary_path = (e.currentTarget as HTMLInputElement).value.trim();
    void saveProviderInstance(inst).then(() => loadProviders(true));
  }, { signal: bindings?.signal });
  root.querySelector<HTMLSelectElement>('#inst-signin-method')?.addEventListener('change', e => {
    const inst = activeInst(); if (!inst) return;
    inst.sign_in_method = (e.currentTarget as HTMLSelectElement).value;
    void saveProviderInstance(inst);
  }, { signal: bindings?.signal });
  root.querySelector<HTMLInputElement>('#inst-server-url')?.addEventListener('change', e => {
    const inst = activeInst(); if (!inst) return;
    inst.server_url = (e.currentTarget as HTMLInputElement).value.trim();
    void saveProviderInstance(inst);
  }, { signal: bindings?.signal });
  root.querySelector<HTMLInputElement>('#inst-server-password')?.addEventListener('change', e => {
    const inst = activeInst(); if (!inst) return;
    inst.server_password = (e.currentTarget as HTMLInputElement).value;
    void saveProviderInstance(inst);
  }, { signal: bindings?.signal });
  root.querySelector<HTMLInputElement>('#inst-home-dir')?.addEventListener('change', e => {
    const inst = activeInst(); if (!inst) return;
    inst.home_dir = (e.currentTarget as HTMLInputElement).value.trim();
    void saveProviderInstance(inst);
  }, { signal: bindings?.signal });
  root.querySelector<HTMLInputElement>('#inst-custom-models')?.addEventListener('change', e => {
    const inst = activeInst(); if (!inst) return;
    inst.custom_models = [...new Set((e.currentTarget as HTMLInputElement).value.split(',').map(m => m.trim()).filter(m => /^[a-zA-Z0-9][a-zA-Z0-9._:/@+-]{0,140}$/.test(m)))];
    customModels[inst.driver] = inst.custom_models;
    localStorage.setItem('aide.customModels', JSON.stringify(customModels));
    void saveProviderInstance(inst);
  }, { signal: bindings?.signal });
  root.querySelector('#inst-add-env')?.addEventListener('click', () => {
    const inst = activeInst(); if (!inst) return;
    inst.env = [...(inst.env || []), { name: '', value: '', sensitive: true }];
    render();
  }, { signal: bindings?.signal });
  root.querySelectorAll<HTMLInputElement>('[data-env-name]').forEach(inp => inp.addEventListener('change', () => {
    const inst = activeInst(); if (!inst || !inst.env) return;
    const idx = Number(inp.dataset.envName);
    inst.env[idx].name = inp.value.trim();
    void saveProviderInstance(inst, false);
  }, { signal: bindings?.signal }));
  root.querySelectorAll<HTMLInputElement>('[data-env-val]').forEach(inp => inp.addEventListener('change', () => {
    const inst = activeInst(); if (!inst || !inst.env) return;
    const idx = Number(inp.dataset.envVal);
    inst.env[idx].value = inp.value;
    void saveProviderInstance(inst, false);
  }, { signal: bindings?.signal }));
  root.querySelectorAll<HTMLButtonElement>('[data-env-secret]').forEach(btn => btn.addEventListener('click', () => {
    const inst = activeInst(); if (!inst || !inst.env) return;
    const idx = Number(btn.dataset.envSecret);
    inst.env[idx].sensitive = !inst.env[idx].sensitive;
    void saveProviderInstance(inst);
  }, { signal: bindings?.signal }));
  root.querySelectorAll<HTMLButtonElement>('[data-env-del]').forEach(btn => btn.addEventListener('click', () => {
    const inst = activeInst(); if (!inst || !inst.env) return;
    const idx = Number(btn.dataset.envDel);
    inst.env.splice(idx, 1);
    void saveProviderInstance(inst);
  }, { signal: bindings?.signal }));
  root.querySelector('#toggle-auto-update')?.addEventListener('click', () => {
    state.autoUpdate = !state.autoUpdate;
    void persistSettings();
    render();
  }, { signal: bindings?.signal });
  const pluginSearch = root.querySelector<HTMLInputElement>('#plugin-search');
  const pluginCard = root.querySelector<HTMLElement>('#plugin-mcp');
  const pluginEmpty = root.querySelector<HTMLElement>('#plugin-empty');
  if (pluginSearch && pluginCard && pluginEmpty) {
    let filter = 'available';
    const update = () => {
      pluginCard.hidden = filter !== 'available' || !pluginCard.textContent!.toLowerCase().includes(pluginSearch.value.trim().toLowerCase());
      pluginEmpty.hidden = !pluginCard.hidden;
    };
    pluginSearch.addEventListener('input', update, { signal: bindings?.signal });
    root.querySelectorAll<HTMLButtonElement>('[data-plugin-filter]').forEach(button => button.addEventListener('click', () => {
      filter = button.dataset.pluginFilter!;
      root.querySelectorAll('[data-plugin-filter]').forEach(item => item.classList.toggle('is-active', item === button));
      update();
    }, { signal: bindings?.signal }));
  }

  root.querySelector('#expand-codespaces')?.addEventListener('click', () => { state.sidebarCollapsed = false; void persistSettings(); render(); }, { signal: bindings?.signal });
  root.querySelector('#btn-brand')?.addEventListener('click', () => {
    if (state.sidebarCollapsed) { state.sidebarCollapsed = false; void persistSettings(); render(); }
  }, { signal: bindings?.signal });
  root.querySelector('#btn-collapse-sidebar')?.addEventListener('click', () => {
    state.sidebarCollapsed = true;
    void persistSettings();
    render();
  }, { signal: bindings?.signal });
  root.querySelector('#sidebar-search')?.addEventListener('input', (e) => {
    state.sidebarQuery = (e.target as HTMLInputElement).value;
    render();
    (document.getElementById('sidebar-search') as HTMLInputElement | null)?.focus();
  }, { signal: bindings?.signal });
  root.querySelector('#file-search')?.addEventListener('input', (e) => {
    state.fileQuery = (e.target as HTMLInputElement).value;
    render();
    (document.getElementById('file-search') as HTMLInputElement | null)?.focus();
  }, { signal: bindings?.signal });

  root.querySelectorAll<HTMLElement>('[data-mode]').forEach((el) =>
    el.addEventListener('click', () => {
      state.mode = el.dataset.mode as 'chat' | 'code';
      void persistSettings();
      render();
    }, { signal: bindings?.signal })
  );
  root.querySelectorAll<HTMLElement>('[data-side-tab]').forEach((el) =>
    el.addEventListener('click', () => {
      state.sideTab = el.dataset.sideTab as typeof state.sideTab;
      void persistSettings();
      render();
    }, { signal: bindings?.signal })
  );
  root.querySelector('#notify-reply')?.addEventListener('change', event => localStorage.setItem('aide.notify', (event.currentTarget as HTMLInputElement).checked ? 'on' : 'off'), { signal: bindings?.signal });
  root.querySelector('#default-view')?.addEventListener('change', event => {
    state.mode = (event.currentTarget as HTMLSelectElement).value === 'code' ? 'code' : 'chat';
    void persistSettings();
    render();
  }, { signal: bindings?.signal });
  (root.querySelector('#general-reset-layout') || root.querySelector('#btn-reset-layout'))?.addEventListener('click', () => {
    state.layout = { ...DEFAULT_LAYOUT };
    void persistSettings();
    render();
  }, { signal: bindings?.signal });

  // Draggable splitters — live 60fps CSS var updates + persist to settings.json on release
  root.querySelectorAll<HTMLElement>('[data-resize]').forEach((handle) => {
    handle.addEventListener('pointerdown', (e) => {
      e.preventDefault();
      const kind = handle.dataset.resize || '';
      const appRoot = document.getElementById('app-root');
      if (!appRoot) return;
      const startX = e.clientX;
      const startY = e.clientY;
      const startLayout = { ...state.layout };
      const codeCenterRect = document.getElementById('code-center')?.getBoundingClientRect();
      const stackRect = root.querySelector('.frame-editor-stack')?.getBoundingClientRect();

      handle.classList.add('is-dragging');
      appRoot.classList.add('is-resizing');
      handle.setPointerCapture(e.pointerId);

      const onMove = (mv: PointerEvent) => {
        const dx = mv.clientX - startX;
        const dy = mv.clientY - startY;
        if (kind === 'sidebar') {
          state.layout.sidebar_width = Math.round(Math.min(480, Math.max(180, startLayout.sidebar_width + dx)));
          appRoot.style.setProperty('--sidebar-w', `${state.layout.sidebar_width}px`);
        } else if (kind === 'side') {
          state.layout.side_width = Math.round(Math.min(760, Math.max(260, startLayout.side_width - dx)));
          appRoot.style.setProperty('--side-w', `${state.layout.side_width}px`);
        } else if (kind === 'explorer') {
          state.layout.explorer_width = Math.round(Math.min(480, Math.max(170, startLayout.explorer_width - dx)));
          appRoot.style.setProperty('--explorer-w', `${state.layout.explorer_width}px`);
        } else if (kind === 'chat' && codeCenterRect && codeCenterRect.width > 0) {
          const next = startLayout.chat_ratio + dx / codeCenterRect.width;
          state.layout.chat_ratio = Math.round(Math.min(0.7, Math.max(0.2, next)) * 1000) / 1000;
          appRoot.style.setProperty('--chat-ratio', String(state.layout.chat_ratio));
        } else if (kind === 'editor' && stackRect && stackRect.height > 0) {
          const next = startLayout.editor_ratio + dy / stackRect.height;
          state.layout.editor_ratio = Math.round(Math.min(0.85, Math.max(0.22, next)) * 1000) / 1000;
          appRoot.style.setProperty('--editor-ratio', String(state.layout.editor_ratio));
        }
      };
      const onUp = () => {
        handle.classList.remove('is-dragging');
        appRoot.classList.remove('is-resizing');
        handle.removeEventListener('pointermove', onMove);
        handle.removeEventListener('pointerup', onUp);
        void persistSettings();
      };
      handle.addEventListener('pointermove', onMove, { signal: bindings?.signal });
      handle.addEventListener('pointerup', onUp, { signal: bindings?.signal });
    }, { signal: bindings?.signal });
  });
  root.querySelectorAll<HTMLElement>('[data-settings-tab]').forEach((el) =>
    el.addEventListener('click', () => { state.settingsTab = el.dataset.settingsTab as typeof state.settingsTab; render(); }, { signal: bindings?.signal })
  );

  root.querySelectorAll<HTMLElement>('[data-toggle-cs]').forEach((el) =>
    el.addEventListener('click', (ev) => {
      ev.stopPropagation();
      const d = el.dataset.toggleCs || '';
      if (state.expandedDirs.has(d)) state.expandedDirs.delete(d);
      else state.expandedDirs.add(d);
      render();
    }, { signal: bindings?.signal })
  );
  root.querySelectorAll<HTMLElement>('[data-select-cs]').forEach((el) =>
    el.addEventListener('click', async () => {
      const d = el.dataset.selectCs || '';
      state.activeDir = d;
      state.expandedDirs.add(d);
      state.activeThreadId = rememberedThread(d);
      await refreshAll();
    }, { signal: bindings?.signal })
  );
  root.querySelectorAll<HTMLElement>('[data-select-thread]').forEach((el) =>
    el.addEventListener('click', async () => {
      const [dir, tid] = (el.dataset.selectThread || '').split('::');
      state.activeDir = dir;
      state.activeThreadId = tid === 'default' ? '' : tid;
      await refreshAll();
    }, { signal: bindings?.signal })
  );
  root.querySelectorAll<HTMLElement>('[data-new-thread]').forEach((el) =>
    el.addEventListener('click', (ev) => {
      ev.stopPropagation();
      void createThread(el.dataset.newThread || state.activeDir, el.dataset.parentThread || '');
    }, { signal: bindings?.signal })
  );

  for (const id of ['titlebar-open', 'menu-open', 'btn-open-cs-modal', 'btn-empty-add-cs', 'btn-welcome-add-cs']) {
    root.querySelector('#' + id)?.addEventListener('click', () => void openFolder(), { signal: bindings?.signal });
  }
  root.querySelectorAll<HTMLButtonElement>('[data-window]').forEach(button => {
    button.addEventListener('click', () => void fetch('/desktop/' + button.dataset.window, { method: 'POST' }), { signal: bindings?.signal });
  });
  root.querySelectorAll<HTMLButtonElement>('[data-select-option]').forEach(button => {
    button.addEventListener('click', () => {
      const details = button.closest('details')!;
      const select = details.querySelector('select')!;
      select.value = button.dataset.selectOption!;
      details.querySelector('summary')!.textContent = button.textContent;
      details.open = false;
      details.querySelector('summary')!.focus();
      select.dispatchEvent(new Event('change', { bubbles: true }));
    }, { signal: bindings?.signal });
  });
  root.querySelector('#menu-usage')?.addEventListener('click', () => { state.modal = 'usage'; render(); void loadUsageLimits(); }, { signal: bindings?.signal });
  root.querySelector('#btn-refresh-usage')?.addEventListener('click', () => void loadUsageLimits(), { signal: bindings?.signal });
  root.querySelector<HTMLSelectElement>('#usage-provider-filter')?.addEventListener('change', e => {
    usageFilter = (e.currentTarget as HTMLSelectElement).value;
    render();
  }, { signal: bindings?.signal });
  root.querySelector('#menu-settings')?.addEventListener('click', () => { state.modal = 'settings'; render(); }, { signal: bindings?.signal });
  root.querySelector('#btn-open-settings')?.addEventListener('click', () => { state.modal = 'settings'; render(); }, { signal: bindings?.signal });
  root.querySelector('#btn-open-settings-gear')?.addEventListener('click', () => { state.modal = 'settings'; render(); }, { signal: bindings?.signal });
  root.querySelector('#btn-close-modal')?.addEventListener('click', () => { state.modal = null; render(); }, { signal: bindings?.signal });
  root.querySelector('#btn-close-modal-2')?.addEventListener('click', () => { state.modal = null; render(); }, { signal: bindings?.signal });
  root.querySelector('#modal-backdrop')?.addEventListener('click', (e) => {
    if (e.target === e.currentTarget) { state.modal = null; render(); }
  }, { signal: bindings?.signal });

  root.querySelector('#btn-modal-init-cs')?.addEventListener('click', async () => {
    const dir = (document.getElementById('modal-cs-path') as HTMLInputElement).value.trim();
    const name = (document.getElementById('modal-cs-name') as HTMLInputElement).value.trim();
    if (!dir) return;
    await call('InitCodespace', dir, name);
    state.activeDir = dir;
    state.modal = null;
    await refreshAll();
  }, { signal: bindings?.signal });
  root.querySelector('#btn-modal-relocate')?.addEventListener('click', async () => {
    const dir = (document.getElementById('modal-cs-path') as HTMLInputElement).value.trim();
    if (!dir) return;
    await call('RelocateCodespace', dir);
    state.activeDir = dir;
    state.modal = null;
    await refreshAll();
  }, { signal: bindings?.signal });
  root.querySelector('#btn-modal-create-thread')?.addEventListener('click', async () => {
    const id = (document.getElementById('modal-thread-id') as HTMLInputElement).value.trim();
    const title = (document.getElementById('modal-thread-title') as HTMLInputElement).value.trim();
    if (!id || !state.activeDir) return;
    await call('CreateThread', state.activeDir, id, title || id, []);
    state.activeThreadId = id;
    state.modal = null;
    await refreshAll();
  }, { signal: bindings?.signal });

  root.querySelector('#btn-checkpoint')?.addEventListener('click', async () => {
    if (!state.activeDir) return;
    const cp = await call<CommitRecord>('Checkpoint', state.activeDir, 'manual checkpoint', []);
    state.statusText = `Recorded ${cp.id}`;
    await refreshAll();
  }, { signal: bindings?.signal });
  root.querySelector('#btn-welcome-snapshot')?.addEventListener('click', async () => {
    state.snapshot = await call<string>('BuildSnapshot', state.activeDir, 'code');
    state.sideTab = 'graph';
    render();
  }, { signal: bindings?.signal });
  root.querySelector('#btn-auto-index')?.addEventListener('click', async () => {
    if (!state.activeDir) return;
    try {
      const rep = await call<{ nodes_created: number; nodes_updated: number; edges_added: number; files_scanned: number }>('AutoIndexGraph', state.activeDir);
      toast(`Indexed ${rep.files_scanned} files → ${rep.nodes_created} new, ${rep.nodes_updated} updated, ${rep.edges_added} edges`);
      await refreshAll();
    } catch (error) { toast(String(error), 'error'); }
  }, { signal: bindings?.signal });
  root.querySelector('#pipeline-goal')?.addEventListener('input', (e) => {
    state.pipelineGoal = (e.target as HTMLInputElement).value;
  }, { signal: bindings?.signal });
  root.querySelector('#btn-run-pipeline')?.addEventListener('click', async () => {
    if (!state.activeDir || !state.pipelineGoal.trim() || state.pipelineRunning) return;
    state.pipelineRunning = true;
    render();
    try {
      const res = await call<PipelineResult>('RunWorkflowPipeline', state.activeDir, state.activeThreadId || 'default', state.pipelineGoal.trim(), state.selectedProvider);
      state.workflowStages = res.stages || [];
      state.pipelineTokens = { raw: res.raw_tokens_est, lean: res.lean_tokens_est };
      toast(res.passed ? `Pipeline passed (${res.stages.length} stages)` : `Pipeline halted at gate: ${res.stopped_at}`, res.passed ? 'info' : 'error');
      await refreshAll();
    } catch (error) { toast(String(error), 'error'); }
    finally { state.pipelineRunning = false; render(); }
  }, { signal: bindings?.signal });
  root.querySelector('#btn-build-snapshot')?.addEventListener('click', async () => {
    state.snapshot = await call<string>('BuildSnapshot', state.activeDir, 'code');
    render();
  }, { signal: bindings?.signal });
  root.querySelector('#btn-save-node')?.addEventListener('click', async () => {
    const id = (document.getElementById('node-id') as HTMLInputElement).value.trim();
    const files = (document.getElementById('node-files') as HTMLInputElement).value.split(',').map((s) => s.trim()).filter(Boolean);
    const body = (document.getElementById('node-body') as HTMLInputElement).value;
    if (!id || !state.activeDir) return;
    await call('SaveNode', state.activeDir, id, files, [], body);
    await refreshAll();
  }, { signal: bindings?.signal });
  root.querySelector('#btn-save-rules')?.addEventListener('click', async () => {
    const content = (document.getElementById('rules-editor') as HTMLTextAreaElement).value;
    await call('SaveCodespaceRulesRaw', state.activeDir, content);
    await refreshAll();
  }, { signal: bindings?.signal });
  root.querySelector('#btn-check-update')?.addEventListener('click', async () => {
    try {
      state.updateInfo = await call<UpdateResult>('CheckUpdate', 'stable');
      state.statusText = state.updateInfo.update_available ? `Update available: ${state.updateInfo.latest_version}` : 'Up to date';
    } catch (e) {
      state.statusText = `Update check failed: ${e}`;
    }
    render();
  }, { signal: bindings?.signal });
  root.querySelector('#btn-apply-update')?.addEventListener('click', async () => {
    if (state.updating) return;
    state.updating = 'Downloading and verifying the release. AIDE will restart automatically.';
    render();
    try {
      const result = await call<UpdateResult>('ApplyUpdate', 'stable');
      if (result.update_available) {
        state.updating = 'Update verified. Restarting AIDE?';
        render();
        window.setTimeout(() => { if (state.updating) { state.updating = ''; render(); toast('AIDE did not restart. Check the update status and try again.', 'error'); } }, 12000);
      } else { state.updating = ''; state.updateInfo = result; render(); }
    } catch (error) {
      state.updating = '';
      render();
      toast('Update failed: ' + String(error), 'error');
    }
  }, { signal: bindings?.signal });

  // Composer
  const composer = document.getElementById('composer-input') as HTMLTextAreaElement | null;
  const suggestions = root.querySelector<HTMLElement>('#composer-suggestions');
  composer?.addEventListener('input', () => {
    state.promptDraft = composer.value;
    if (!suggestions) return;
    const caret = composer.selectionStart;
    const trigger = /(?:^|\s)([@/])([^\s]*)$/.exec(composer.value.slice(0, caret));
    suggestions.replaceChildren();
    suggestions.hidden = true;
    if (!trigger) return;
    const [, prefix, query] = trigger;
    const commands = root.querySelector('#btn-build-snapshot, #btn-welcome-snapshot') ? ['/snapshot', '/handoff'] : ['/handoff'];
    const candidates = prefix === '@'
      ? [...new Set(state.files.flatMap(file => {
          const parts = file.split('/');
          return [file, ...parts.slice(0, -1).map((_, index) => parts.slice(0, index + 1).join('/') + '/')];
        }))]
      : commands;
    for (const candidate of candidates.filter(value => value.toLowerCase().includes(query.toLowerCase())).slice(0, 8)) {
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'ctx-item';
      button.textContent = candidate;
      button.addEventListener('click', () => {
        if (prefix === '/') {
          (root.querySelector(candidate === '/snapshot' ? '#btn-build-snapshot, #btn-welcome-snapshot' : '#btn-handoff') as HTMLElement | null)?.click();
          composer.setRangeText('', caret - query.length - 1, caret, 'end');
        } else {
          composer.setRangeText('@' + (candidate.includes(' ') ? JSON.stringify(candidate) : candidate) + ' ', caret - query.length - 1, caret, 'end');
        }
        state.promptDraft = composer.value;
        suggestions.hidden = true;
        composer.focus();
      });
      suggestions.append(button);
    }
    suggestions.hidden = !suggestions.childElementCount;
  }, { signal: bindings?.signal });
  composer?.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && suggestions && !suggestions.hidden) { suggestions.hidden = true; return; }
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) { e.preventDefault(); void sendPrompt(); }
  }, { signal: bindings?.signal });
  root.querySelector('#toggle-archived')?.addEventListener('click', () => { state.showArchived = !state.showArchived; render(); }, { signal: bindings?.signal });
  root.querySelector('#setup-chat-provider')?.addEventListener('click', () => { state.modal = 'settings'; state.settingsTab = 'providers'; addingProviders = true; render(); }, { signal: bindings?.signal });
  root.querySelector('#add-provider')?.addEventListener('click', () => { addingProviders = !addingProviders; render(); }, { signal: bindings?.signal });
  root.querySelectorAll<HTMLButtonElement>('[data-install-provider]').forEach(button => button.addEventListener('click', async () => {
    if (providerPackageBusy) return;
    const provider = button.dataset.installProvider!;
    providerPackageBusy = provider;
    render();
    try {
      await call('InstallProviderPackage', provider);
      installedByAide.add(provider);
      localStorage.setItem('aide.installedProviders', JSON.stringify([...installedByAide]));
      providerScan = undefined;
      loadProviders();
      toast('Runtime installed. Sign in before enabling it.');
    } catch (error) { toast(String(error), 'error'); }
    finally { providerPackageBusy = ''; render(); }
  }, { signal: bindings?.signal }));
  root.querySelector('#rescan-providers')?.addEventListener('click', () => { loadProviders(true); }, { signal: bindings?.signal });
  root.querySelectorAll<HTMLButtonElement>('[data-toggle-provider]').forEach(button => button.addEventListener('click', () => {
    const id = button.dataset.toggleProvider!;
    if (configuredProviders.has(id)) configuredProviders.delete(id);
    else { configuredProviders.add(id); state.selectedProvider = id; codexEffort = ''; saveProviderPreference(); addingProviders = false; }
    localStorage.setItem('aide.providers', JSON.stringify([...configuredProviders]));
    if (!readyProviders().some(provider => provider.id === state.selectedProvider)) state.selectedProvider = readyProviders()[0]?.id || '';
    render();
  }, { signal: bindings?.signal }));
  root.querySelector<HTMLInputElement>('#custom-provider-models')?.addEventListener('change', event => {
    const field = event.currentTarget as HTMLInputElement;
    customModels[field.dataset.provider!] = [...new Set(field.value.split(',').map(model => model.trim()).filter(model => /^[a-zA-Z0-9][a-zA-Z0-9._:/@+-]{0,140}$/.test(model)))];
    localStorage.setItem('aide.customModels', JSON.stringify(customModels));
    render();
  }, { signal: bindings?.signal });
  root.querySelectorAll<HTMLButtonElement>('[data-reload-models]').forEach(button => button.addEventListener('click', () => { loadCatalog(button.dataset.reloadModels!, true); render(); }, { signal: bindings?.signal }));
  root.querySelector('#attach-chat')?.addEventListener('click', () => {
    if (!state.activeDir) return;
    attachmentMenu = !attachmentMenu; render();
  }, { signal: bindings?.signal });
  root.querySelectorAll<HTMLButtonElement>('[data-attach]').forEach(button => button.addEventListener('click', () => void chooseAttachments(button.dataset.attach === 'folder'), { signal: bindings?.signal }));
  root.querySelectorAll<HTMLButtonElement>('[data-remove-attachment]').forEach(button => button.addEventListener('click', () => {
    attachmentDrafts.set(threadKey(), currentAttachments().filter(path => path !== button.dataset.removeAttachment));
    render();
  }, { signal: bindings?.signal }));
  root.querySelector('#provider-picker-trigger')?.addEventListener('click', () => {
    pickerOpen = !pickerOpen;
    if (pickerOpen) loadCatalog(state.selectedProvider);
    render();
  }, { signal: bindings?.signal });
  root.querySelectorAll<HTMLButtonElement>('[data-pick-provider], [data-pick-model], [data-pick-effort]').forEach(button => button.addEventListener('click', () => {
    if (button.dataset.pickProvider) { state.selectedProvider = button.dataset.pickProvider; codexEffort = ''; loadCatalog(state.selectedProvider); }
    if (button.dataset.pickModel !== undefined) { providerModels[state.selectedProvider] = button.dataset.pickModel; codexEffort = ''; pickerOpen = false; }
    if (button.dataset.pickEffort !== undefined) codexEffort = button.dataset.pickEffort;
    saveProviderPreference();
    render();
  }, { signal: bindings?.signal }));
  root.querySelector<HTMLInputElement>('#model-search')?.addEventListener('input', event => {
    const query = (event.currentTarget as HTMLInputElement).value.trim().toLowerCase();
    root.querySelectorAll<HTMLButtonElement>('[data-pick-model]').forEach(button => {
      button.hidden = !button.textContent!.toLowerCase().includes(query);
    });
  }, { signal: bindings?.signal });
  if (pickerOpen) document.addEventListener('pointerdown', event => {
    if (!(event.target as HTMLElement).closest('.provider-picker')) {
      pickerOpen = false;
      render();
    }
  }, { signal: bindings?.signal });
  root.querySelector('#composer-role')?.addEventListener('change', (e) => {
    state.selectedRole = (e.target as HTMLSelectElement).value;
  }, { signal: bindings?.signal });
  root.querySelectorAll<HTMLButtonElement>('[data-permission-option]').forEach(button => button.addEventListener('click', async () => {
    const turn = activeTurn;
    const request = turn?.permission;
    if (!turn || !request) return;
    button.disabled = true;
    try {
      await call('RespondTurnPermission', turn.dir, turn.thread, request.id, button.dataset.permissionOption || '');
      if (turn.permission?.id === request.id) turn.permission = undefined;
      render();
    } catch (error) { toast(String(error), 'error'); }
  }, { signal: bindings?.signal }));
  root.querySelector('#btn-stop-turn')?.addEventListener('click', () => {
    if (activeTurn) void call('CancelThreadTurn', activeTurn.dir, activeTurn.thread).catch(error => toast(String(error), 'error'));
  }, { signal: bindings?.signal });
  root.querySelector('#btn-send-prompt')?.addEventListener('click', () => void sendPrompt(), { signal: bindings?.signal });
  root.querySelector('#btn-handoff')?.addEventListener('click', async () => {
    if (!state.activeDir) return;
    const thread = state.activeThreadId || 'default';
    const meta = state.threadsByDir[state.activeDir]?.find(item => item.id === thread);
    const lastRequest = currentMessages().slice().reverse().find(message => message.role === 'user');
    const goal = state.promptDraft.trim() || lastRequest?.text || meta?.title || 'Continue task';
    try {
      const md = await call<string>('BuildHandoff', state.activeDir, thread, goal, 'code', '', meta?.active_nodes || []);
      await requestDialog({ title: 'Handoff saved', description: '.ai/threads/' + thread + '/handoff.md', preview: md, submit: 'Done' });
    } catch (error) { toast(String(error), 'error'); }
  }, { signal: bindings?.signal });
  root.querySelectorAll<HTMLElement>('[data-quick-prompt]').forEach((el) =>
    el.addEventListener('click', () => {
      state.promptDraft = el.dataset.quickPrompt || '';
      render();
      (document.getElementById('composer-input') as HTMLTextAreaElement | null)?.focus();
    }, { signal: bindings?.signal })
  );

  root.querySelectorAll<HTMLButtonElement>('[data-terminal]').forEach(button => button.addEventListener('click', () => {
    terminalGroup().selected = Number(button.dataset.terminal);
    render();
  }, { signal: bindings?.signal }));
  root.querySelectorAll<HTMLButtonElement>('[data-close-terminal]').forEach(button => button.addEventListener('click', () => {
    const group = terminalGroup();
    const id = Number(button.dataset.closeTerminal);
    const key = terminalKey(state.activeDir, id);
    void terminalModule?.then(module => module.closeTerminal(key));
    group.sessions = group.sessions.filter(session => session.id !== id);
    if (!group.sessions.length) { group.next = 1; group.selected = 0; }
    if (!group.sessions.some(session => session.id === group.selected)) group.selected = group.sessions[0]?.id || 0;
    render();
  }, { signal: bindings?.signal }));
  root.querySelector('#add-terminal')?.addEventListener('click', () => openTerminalTab(), { signal: bindings?.signal });
  root.querySelector('#open-worktree-terminal')?.addEventListener('click', () => openTerminalTab('.', state.activeThreadId || 'default'), { signal: bindings?.signal });
  root.querySelector('#create-thread-worktree')?.addEventListener('click', async event => {
    const button = event.currentTarget as HTMLButtonElement;
    button.disabled = true;
    try { await call('CreateWorktree', state.activeDir, state.activeThreadId || 'default', ''); await refreshAll(); }
    catch (error) { toast(String(error), 'error'); button.disabled = false; }
  }, { signal: bindings?.signal });

  // File Explorer & Code Editor
  root.querySelectorAll<HTMLElement>('[data-folder]').forEach((el) =>
    el.addEventListener('click', () => {
      const fp = el.dataset.folder || '';
      if (state.expandedFolders.has(fp)) state.expandedFolders.delete(fp);
      else state.expandedFolders.add(fp);
      render();
    }, { signal: bindings?.signal })
  );
  root.querySelectorAll<HTMLElement>('[data-open-file]').forEach((el) =>
    el.addEventListener('click', () => void openFile(el.dataset.openFile || ''), { signal: bindings?.signal })
  );
  root.querySelectorAll<HTMLElement>('[data-switch-tab]').forEach((el) =>
    el.addEventListener('click', () => {
      state.activeFile = el.dataset.switchTab || '';
      render();
    }, { signal: bindings?.signal })
  );
  root.querySelectorAll<HTMLElement>('[data-close-tab]').forEach((el) =>
    el.addEventListener('click', (e) => {
      e.stopPropagation();
      const p = el.dataset.closeTab || '';
      state.openTabs = state.openTabs.filter((t) => t.path !== p);
      if (state.activeFile === p) state.activeFile = state.openTabs[0]?.path || '';
      render();
    }, { signal: bindings?.signal })
  );
  root.querySelector('.editor-tabs')?.addEventListener('dblclick', event => {
    if ((event.target as HTMLElement).closest('button, .editor-tab')) return;
    if (!state.activeDir) return;
    let name = 'Untitled.md';
    for (let index = 2; state.openTabs.some(tab => tab.path === name); index++) name = 'Untitled-' + index + '.md';
    state.openTabs.push({ path: name, content: '', original: '', untitled: true });
    state.activeFile = name;
    render();
  }, { signal: bindings?.signal });
  root.querySelector('#btn-save-active-file')?.addEventListener('click', async () => {
    const tab = state.openTabs.find((t) => t.path === state.activeFile);
    if (!tab) return;
    const path = tab.untitled ? await requestDialog({ title: 'Save Markdown file', label: 'Workspace-relative path', initial: tab.path, submit: 'Save' }) : tab.path;
    if (!path) return;
    const content = tab.content;
    try {
      if (tab.untitled) await call('CreateEmptyFile', state.activeDir, path);
      await call('WriteFile', state.activeDir, path, content);
    } catch (error) { toast(String(error), 'error'); return; }
    if (tab.untitled) { tab.untitled = false; tab.path = path; state.activeFile = path; }
    tab.original = content;
    state.statusText = `Saved ${tab.path}`;
    await refreshAll();
  }, { signal: bindings?.signal });

  // Panel visibility toggles (left of Chat | Code)
  root.querySelectorAll<HTMLElement>('[data-toggle-panel]').forEach((btn) =>
    btn.addEventListener('click', () => {
      const p = btn.dataset.togglePanel;
      if (p === 'sidebar') state.sidebarCollapsed = !state.sidebarCollapsed;
      if (p === 'terminal') { toggleTerminalForActiveCodespace(); render(); return; }
      if (p === 'editor') state.panels.show_editor = !state.panels.show_editor;
      if (p === 'explorer') state.panels.show_explorer = !state.panels.show_explorer;
      void persistSettings();
      render();
    }, { signal: bindings?.signal })
  );

  // Global Permission Mode picker
  root.querySelector('#btn-perm-trigger')?.addEventListener('click', (e) => {
    e.stopPropagation();
    state.permMenuOpen = !state.permMenuOpen;
    render();
  }, { signal: bindings?.signal });
  root.querySelectorAll<HTMLElement>('[data-perm-mode]').forEach((btn) =>
    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      const mode = btn.dataset.permMode as PermissionMode;
      state.permissionMode = mode;
      state.permMenuOpen = false;
      void persistSettings();
      const info = PERM_MODES.find(m => m.id === mode);
      toast(`Permissions: ${info?.label || mode} (global)`);
      render();
    }, { signal: bindings?.signal })
  );

  // File Explorer drag-and-drop move
  root.querySelectorAll<HTMLElement>('[data-drag-path]').forEach((el) => {
    el.addEventListener('dragstart', (e) => {
      e.dataTransfer?.setData('text/aide-path', el.dataset.dragPath || '');
      if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move';
    }, { signal: bindings?.signal });
  });
  root.querySelectorAll<HTMLElement>('[data-drop-dir]').forEach((el) => {
    el.addEventListener('dragover', (e) => {
      if (e.dataTransfer?.types.includes('text/aide-path')) {
        e.preventDefault();
        el.classList.add('is-drop-target');
      }
    }, { signal: bindings?.signal });
    el.addEventListener('dragleave', () => el.classList.remove('is-drop-target'), { signal: bindings?.signal });
    el.addEventListener('drop', async (e) => {
      e.preventDefault();
      el.classList.remove('is-drop-target');
      const src = e.dataTransfer?.getData('text/aide-path') || '';
      const dst = el.dataset.dropDir || '.';
      if (!src || src === dst || !state.activeDir) return;
      try {
        await call('MoveWorkspaceEntry', state.activeDir, src, dst);
        await refreshAll();
        toast(`Moved ${src.split('/').pop()} → ${dst}`);
      } catch (error) { toast(String(error), 'error'); }
    }, { signal: bindings?.signal });
  });
  const explorerPane = root.querySelector<HTMLElement>('.frame-explorer');
  explorerPane?.addEventListener('dragover', (e) => {
    if (e.dataTransfer?.types.includes('text/aide-path')) e.preventDefault();
  }, { signal: bindings?.signal });
  explorerPane?.addEventListener('drop', async (e) => {
    if ((e.target as HTMLElement)?.closest('[data-drop-dir]')) return;
    e.preventDefault();
    const src = e.dataTransfer?.getData('text/aide-path') || '';
    if (!src || !src.includes('/') || !state.activeDir) return;
    try {
      await call('MoveWorkspaceEntry', state.activeDir, src, '.');
      await refreshAll();
      toast(`Moved ${src.split('/').pop()} → root`);
    } catch (error) { toast(String(error), 'error'); }
  }, { signal: bindings?.signal });

  const openContext = (event: MouseEvent) => {
    const target = (event.target as HTMLElement).closest<HTMLElement>('[data-ctx-tab], [data-ctx-file], [data-ctx-dir], [data-select-thread], [data-select-cs], [data-ctx-root]');
    if (!target) return;
    event.preventDefault();
    event.stopPropagation();
    const locator = target.dataset.selectThread;
    const separator = locator?.lastIndexOf('::') ?? -1;
    state.ctxMenu = {
      x: Math.max(0, Math.min(event.clientX, window.innerWidth - 200)),
      y: Math.max(0, Math.min(event.clientY, window.innerHeight - (target.dataset.ctxTab !== undefined ? 320 : (locator && !locator.endsWith("::default")) ? 290 : 200))),
      path: target.dataset.ctxTab ?? target.dataset.ctxDir ?? target.dataset.ctxFile ?? target.dataset.selectCs ?? '',
      isDir: target.dataset.ctxDir !== undefined || target.hasAttribute('data-ctx-root'),
      root: target.hasAttribute('data-ctx-root'),
      codespace: target.dataset.selectCs !== undefined,
      tab: target.dataset.ctxTab,
      thread: locator?.slice(separator + 2),
      dir: locator?.slice(0, separator),
    };
    render();
  };
  root.addEventListener('contextmenu', openContext, { capture: true, signal: bindings?.signal });
  root.addEventListener('pointerup', event => {
    if (event.button === 2) openContext(event);
  }, { capture: true, signal: bindings?.signal });
  if (state.ctxMenu) {
    window.addEventListener('pointerdown', event => {
      if (event.button !== 0 || (event.target as HTMLElement).closest('.ctx-menu')) return;
      state.ctxMenu = null; render();
    }, { signal: bindings?.signal });
    root.querySelectorAll<HTMLElement>('[data-ctx-action]').forEach((btn) =>
      btn.addEventListener('click', async () => {
        const act = btn.dataset.ctxAction;
        const target = state.ctxMenu;
        state.ctxMenu = null;
        if (!target) return;
        if (act?.startsWith('thread-') && target.thread && target.dir) {
          const action = act.slice(7);
          const thread = state.threadsByDir[target.dir]?.find(item => item.id === target.thread);
          if (thread) {
            if (action === 'trash' || action === 'rename') {
              render();
              const value = action === 'trash'
                ? await requestDialog({ title: 'Delete thread?', description: thread.title + ' and its subthreads will move out of the active list. You can restore them from the archive view.', submit: 'Delete thread', destructive: true })
                : await requestDialog({ title: 'Rename thread', label: 'Thread title', initial: thread.title, submit: 'Save title' });
              if (value !== null) await changeThread(target.dir, thread.id, action, value);
            } else if (action === 'copy') {
              try { await navigator.clipboard.writeText(target.dir + ' :: ' + thread.id); toast('Thread reference copied'); }
              catch (error) { toast(String(error), 'error'); }
            } else {
              await changeThread(target.dir, thread.id, action);
            }
          }
        }
        if (act === 'branch-thread' && target.dir) await createThread(target.dir, target.thread || '');
        if (act === 'tab-close' && target.tab !== undefined) {
          state.openTabs = state.openTabs.filter(t => t.path !== target.tab);
          if (state.activeFile === target.tab) state.activeFile = state.openTabs[0]?.path || '';
        }
        if (act === 'tab-close-others' && target.tab !== undefined) {
          state.openTabs = state.openTabs.filter(t => t.path === target.tab);
          state.activeFile = target.tab;
        }
        if (act === 'tab-close-right' && target.tab !== undefined) {
          const i = state.openTabs.findIndex(t => t.path === target.tab);
          if (i >= 0) {
            state.openTabs = state.openTabs.slice(0, i + 1);
            if (!state.openTabs.some(t => t.path === state.activeFile)) state.activeFile = target.tab;
          }
        }
        if (act === 'tab-close-saved') {
          state.openTabs = state.openTabs.filter(t => t.content !== t.original);
          if (!state.openTabs.some(t => t.path === state.activeFile)) state.activeFile = state.openTabs[0]?.path || '';
        }
        if (act === 'tab-close-all') {
          state.openTabs = [];
          state.activeFile = '';
        }
        if (act === 'open') await openFile(target.path);
        if (act === 'folder-terminal') openTerminalTab(target.path || '.');
        if (act === 'mention') {
          attachmentDrafts.set(threadKey(), [...new Set([...currentAttachments(), target.path || '.'])]);
        }
        if (act === 'copypath') await navigator.clipboard?.writeText(target.path || '.');
        if (act === 'copy-abs-path') {
          const sep = state.activeDir.includes('\\') ? '\\' : '/';
          const full = target.path ? `${state.activeDir}${sep}${target.path.replace(/\//g, sep)}` : state.activeDir;
          await navigator.clipboard?.writeText(full);
          toast('Copied path');
        }
        if (act === 'reveal') {
          try { await call('RevealInExplorer', state.activeDir, target.path || '.'); }
          catch (error) { toast(String(error), 'error'); }
        }
        if (act === 'cut-entry') {
          state.explorerClip = { path: target.path, mode: 'cut' };
          toast(`Cut ${target.path}`);
        }
        if (act === 'copy-entry') {
          state.explorerClip = { path: target.path, mode: 'copy' };
          toast(`Copied ${target.path}`);
        }
        if (act === 'paste-entry' && state.explorerClip) {
          const clip = state.explorerClip;
          const destDir = target.path || '.';
          try {
            if (clip.mode === 'cut') {
              await call('MoveWorkspaceEntry', state.activeDir, clip.path, destDir);
              state.explorerClip = null;
            } else {
              await call('CopyWorkspaceEntry', state.activeDir, clip.path, destDir);
            }
            await refreshAll();
            toast(clip.mode === 'cut' ? 'Moved item' : 'Copied item');
          } catch (error) { toast(String(error), 'error'); }
        }
        if (act === 'copy-tree-root' || act === 'copy-tree-here' || act === 'copy-dir-tree') {
          try {
            const start = act === 'copy-tree-root' ? '.' : (target.path || '.');
            const dirsOnly = act === 'copy-dir-tree';
            const treeText = await call<string>('CopyFileTree', state.activeDir, start, dirsOnly);
            await navigator.clipboard?.writeText(treeText);
            toast(dirsOnly ? 'Copied directory tree' : 'Copied file tree');
          } catch (error) { toast(String(error), 'error'); }
        }
        if (act === 'remove-codespace') {
          const entry = state.codespaces.find(item => item.path === target.path);
          if (entry) {
            try {
              await call('RemoveCodespace', entry.id);
              if (state.activeDir === entry.path) {
                state.activeDir = '';
                state.activeThreadId = '';
                state.status = null;
                state.files = [];
              }
              await refreshAll();
              toast('Codespace removed from AIDE');
            } catch (error) { toast(String(error), 'error'); }
          }
        }
        if (act === 'rename-entry' || act === 'delete-entry') {
          const dir = state.activeDir;
          try {
            if (act === 'rename-entry') {
              const name = await requestDialog({ title: 'Rename', label: 'New name', initial: target.path.split('/').pop(), submit: 'Rename' });
              if (!name) { render(); return; }
              await call('RenameWorkspaceEntry', dir, target.path, name);
              if (state.activeDir === dir) {
                const replacement = target.path.split('/').slice(0,-1).concat(name).join('/');
                for (const tab of state.openTabs) {
                  if (!tab.untitled && (tab.path === target.path || tab.path.startsWith(target.path + '/'))) {
                    const next = replacement + tab.path.slice(target.path.length);
                    if (state.activeFile === tab.path) state.activeFile = next;
                    tab.path = next;
                  }
                }
              }
            } else if (await requestDialog({ title: 'Delete item?', description: target.path, submit: 'Delete', destructive: true }) !== null) {
              await call('DeleteWorkspaceEntry', dir, target.path);
              if (state.activeDir === dir) {
                state.openTabs = state.openTabs.filter(tab => tab.untitled || tab.path !== target.path);
                if (!state.openTabs.some(tab => tab.path === state.activeFile)) state.activeFile = state.openTabs[0]?.path || '';
              }
            }
            await refreshAll();
          } catch (error) { toast(String(error), 'error'); }
        }
        if (act === 'newfolder') {
          const name = await requestDialog({ title: 'New folder', label: 'Folder name', submit: 'Create' });
          if (name) {
            try { await call('CreateWorkspaceFolder', state.activeDir, (target.path ? target.path + '/' : '') + name); await refreshAll(); }
            catch (error) { toast(String(error), 'error'); }
          }
        }
        if (act === 'newfile') {
          const name = await requestDialog({ title: 'New file', description: target.path || 'Workspace root', label: 'File name', submit: 'Create' });
          if (name) {
            try {
              await call('CreateEmptyFile', state.activeDir, (target.path ? target.path + '/' : '') + name);
              await refreshAll();
            } catch (error) { toast(String(error), 'error'); }
          }
        }
        render();
      }, { signal: bindings?.signal })
    );
  }
}

void refreshAll();

async function openFolder() {
  try {
    const result = await (await fetch('/desktop/folder', { method: 'POST' })).json();
    if (!result.ok) throw new Error(result.error);
    if (!result.data) return;
    const meta = await call<{id: string; name: string}>('InitCodespace', result.data, '');
    state.codespaces = [{ ...meta, path: result.data, updated_at: "" }, ...state.codespaces.filter(entry => entry.id !== meta.id)];
    state.status = null;
    state.files = [];
    state.activeDir = result.data;
    state.activeThreadId = rememberedThread(result.data);
    render();
    await refreshAll();
  } catch (error) {
    toast(String(error), 'error');
  }
}

installOverlayKeys(() => {
  if (state.permMenuOpen) state.permMenuOpen = false;
  else if (attachmentMenu) attachmentMenu = false;
  else if (pickerOpen) pickerOpen = false;
  else if (state.ctxMenu) state.ctxMenu = null;
  else if (state.modal) state.modal = null;
  else return false;
  render();
  return true;
});
applyTheme();
void fetch('/desktop/profile', { method: 'POST' })
  .then(response => response.json()).then(result => {
    if (typeof result.data === 'string' && result.data) {
      profileName = result.data;
      render();
    }
  }).catch(() => {});

window.setInterval(async () => {
  if (!state.activeDir || state.mode !== 'code' || document.hidden) return;
  const dir = state.activeDir;
  const files = await call<string[]>('ListFiles', dir).catch(() => null);
  if (state.activeDir === dir && files && JSON.stringify(files) !== JSON.stringify(state.files)) {
    state.files = files;
    render();
  }
}, 1800);
