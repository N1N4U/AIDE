export function toast(message: string, kind: 'info' | 'error' = 'info') {
  let host = document.getElementById('toast-host');
  if (!host) {
    host = document.createElement('div');
    host.id = 'toast-host';
    host.setAttribute('aria-live', 'polite');
    document.body.append(host);
  }
  const item = document.createElement('div');
  item.className = 'toast toast-' + kind;
  item.textContent = message;
  host.append(item);
  window.setTimeout(() => item.remove(), 5000);
}

export function installOverlayKeys(close: () => boolean) {
  document.addEventListener('keydown', event => {
    if (event.key !== 'Escape') return;
    const menu = document.querySelector<HTMLDetailsElement>('details.themed-select[open]');
    if (menu) {
      menu.open = false;
      menu.querySelector('summary')?.focus();
    } else if (!close()) return;
    event.preventDefault();
    event.stopPropagation();
  }, true);
  document.addEventListener('pointerdown', event => {
    document.querySelectorAll<HTMLDetailsElement>('details.themed-select[open]').forEach(menu => {
      if (event.target instanceof Node && !menu.contains(event.target)) menu.open = false;
    });
  });
}

export function enhanceSelects(root: ParentNode) {
  root.querySelectorAll<HTMLSelectElement>('select.composer-select').forEach(select => {
    const menu = document.createElement('details');
    menu.className = 'themed-select';
    const summary = document.createElement('summary');
    summary.textContent = select.selectedOptions[0]?.textContent || 'Choose';
    summary.title = select.title;
    const options = document.createElement('div');
    options.className = 'themed-select-options';
    for (const option of select.options) {
      const button = document.createElement('button');
      button.type = 'button';
      button.dataset.selectOption = option.value;
      button.textContent = option.textContent;
      button.disabled = option.disabled;
      options.append(button);
    }
    select.replaceWith(menu);
    select.hidden = true;
    menu.append(summary, options, select);
  });
}
