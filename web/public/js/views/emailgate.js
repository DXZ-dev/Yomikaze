import { h, toast } from '../ui.js';
import { post } from '../api.js';
import { LOGO } from './auth.js';

// Pantalla que bloquea la app hasta que la cuenta tiene un correo verificado.
export function renderEmailGate(root, user, onLogout) {
  let email = user.email || '';
  const input = h('input', { type: 'email', autocomplete: 'email', maxLength: 200, placeholder: 'tucorreo@ejemplo.com', value: email });
  const pass = h('input', { type: 'password', autocomplete: 'current-password', placeholder: 'Tu contraseña actual' });
  const msg = h('p', { class: 'muted small', role: 'status' });
  const err = h('p', { class: 'error', role: 'alert' });
  const sentBox = h('div', { class: 'stack', hidden: true });

  const sent = (to) => {
    email = to;
    sentBox.hidden = false;
    sentBox.replaceChildren(
      h('p', null, `Te enviamos un correo a ${to}. Abre el enlace para verificarlo (vale 24 horas). Si no lo ves, revisa Spam.`),
      h('div', { class: 'row wrap' },
        h('button', { class: 'btn primary', type: 'button', onClick: () => location.reload() }, 'Ya lo verifiqué'),
        h('button', { class: 'btn', type: 'button', onClick: async (ev) => {
          ev.target.disabled = true;
          try { await post('/me/email/resend'); toast('Correo reenviado', 'ok'); } catch (e) { toast(e.message, 'error'); }
          setTimeout(() => { ev.target.disabled = false; }, 30000);
        } }, 'Reenviar correo')));
  };

  const form = h('form', { class: 'stack', onSubmit: async (e) => {
    e.preventDefault(); err.textContent = '';
    const btn = form.querySelector('button[type=submit]'); btn.disabled = true;
    try { const r = await post('/me/email', { email: input.value, password: pass.value }); pass.value = ''; sent(r.sentTo || input.value); }
    catch (ex) { err.textContent = ex.message; } finally { btn.disabled = false; }
  } },
  h('label', { class: 'field' }, h('span', null, 'Correo electrónico'), input),
  h('label', { class: 'field' }, h('span', null, 'Contraseña (para confirmar que eres tú)'), pass),
  err, h('button', { class: 'btn primary', type: 'submit' }, user.email ? 'Cambiar y enviar enlace' : 'Enviar enlace de verificación'));

  root.replaceChildren(h('div', { class: 'login' }, h('div', { class: 'card stack' },
    h('div', { class: 'brand' }, LOGO(), 'Yomikaze'),
    h('h2', null, 'Verifica tu correo'),
    h('p', { class: 'muted' }, 'Para seguir usando tu cuenta necesitas un correo verificado. Así podrás recuperar tu contraseña y proteger tu cuenta.'),
    user.email && h('div', { class: 'stack' }, h('p', null, 'Tu correo actual: ', h('b', null, user.email), ' (sin verificar)'),
      h('button', { class: 'btn', type: 'button', onClick: async (ev) => { ev.target.disabled = true; try { await post('/me/email/resend'); sent(user.email); } catch (ex) { err.textContent = ex.message; ev.target.disabled = false; } } }, 'Reenviar enlace a ese correo')),
    form, sentBox, msg,
    h('button', { class: 'btn ghost sm', type: 'button', onClick: onLogout }, 'Cerrar sesión'))));
}
