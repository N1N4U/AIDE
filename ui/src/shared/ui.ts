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
    if (event.key !== 'Escape' || document.querySelector('.aide-dialog[open]')) return;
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

type DialogOptions = {
  title: string;
  description?: string;
  initial?: string;
  label?: string;
  preview?: string;
  submit: string;
  destructive?: boolean;
};

/** An AIDE-themed dialog. Its lifetime is independent of workbench renders. */
export function requestDialog(options: DialogOptions): Promise<string | null> {
  return new Promise(resolve => {
    const previous = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const dialog = document.createElement('dialog');
    dialog.className = options.preview !== undefined ? 'aide-dialog aide-dialog-wide' : 'aide-dialog';
    dialog.setAttribute('aria-label', options.title);
    const form = document.createElement('form');
    form.method = 'dialog';
    form.className = 'ds-tile';
    const title = document.createElement('h3');
    title.textContent = options.title;
    form.append(title);
    if (options.description) {
      const description = document.createElement('p');
      description.textContent = options.description;
      form.append(description);
    }
    if (options.preview !== undefined) {
      const preview = document.createElement('textarea');
      preview.className = 'ds-input aide-dialog-preview';
      preview.readOnly = true;
      preview.rows = 18;
      preview.value = options.preview;
      preview.setAttribute('aria-label', options.title + ' preview');
      form.append(preview);
    }
    let input: HTMLInputElement | undefined;
    if (options.label) {
      input = document.createElement('input');
      input.className = 'ds-input';
      input.required = true;
      input.value = options.initial || '';
      input.setAttribute('aria-label', options.label);
      form.append(input);
    }
    const row = document.createElement('div');
    row.className = 'row aide-dialog-actions';
    const cancel = document.createElement('button');
    cancel.type = 'button';
    cancel.className = 'ds-btn';
    cancel.textContent = 'Cancel';
    cancel.onclick = () => dialog.close('cancel');
    const accept = document.createElement('button');
    accept.className = options.destructive ? 'ds-btn danger' : 'ds-btn ds-btn-primary';
    accept.value = 'accept';
    accept.textContent = options.submit;
    row.append(cancel, accept);
    form.append(row);
    dialog.append(form);
    dialog.addEventListener('close', () => {
      const result = dialog.returnValue === 'accept' ? input?.value.trim() ?? '' : null;
      dialog.remove();
      if (previous?.isConnected) previous.focus();
      resolve(result);
    }, { once: true });
    document.body.append(dialog);
    dialog.showModal();
    if (input) { input.focus(); input.select(); }
    else (options.destructive ? cancel : accept).focus();
  });
}
