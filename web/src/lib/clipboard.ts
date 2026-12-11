/**
 * Copies text. The Clipboard API exists only on HTTPS and on this computer,
 * so on the home network (http://192.168.…) the selection is copied
 * instead, from a hidden field inside the open dialog: outside a modal
 * dialog the page is inert and nothing could be selected.
 */
export async function copyText(text: string): Promise<void> {
  if (window.isSecureContext && navigator.clipboard) {
    await navigator.clipboard.writeText(text);
    return;
  }
  const field = document.createElement('textarea');
  field.value = text;
  field.readOnly = true;
  field.style.position = 'fixed';
  field.style.opacity = '0';
  const host = document.activeElement?.closest('dialog') ?? document.body;
  host.append(field);
  field.select();
  // execCommand is the only way left without the Clipboard API.
  const ok = document.execCommand('copy');
  field.remove();
  if (!ok) throw new Error('copy refused');
}
