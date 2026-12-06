import { h } from '../ui.js';
import { post } from '../api.js';
import { state } from '../state.js';
import { solveCaptcha } from './auth.js';

export async function view(box) {
  const err = h('div', { class: 'error small', role: 'alert' });
  const email = h('input', { type: 'email', required: true, maxLength: 200, autocomplete: 'email', value: state.user?.email || '' });
  const msg = h('textarea', { required: true, minLength: 10, maxLength: 3000, rows: 6, placeholder: 'Cuéntanos qué pasó o qué necesitas…' });
  const hp = h('input', { type: 'text', tabIndex: -1, autocomplete: 'off', 'aria-hidden': 'true', style: 'position:absolute;left:-9999px;width:1px;height:1px;opacity:0' });
  let captcha = null;
  const prepare = () => solveCaptcha().then((c) => { captcha = c; }).catch(() => {});
  let pre = prepare();
  const btn = h('button', { class: 'btn primary', type: 'submit' }, 'Enviar mensaje');
  const form = h('form', { class: 'card stack', onSubmit: async (e) => {
    e.preventDefault(); err.textContent = ''; btn.disabled = true;
    try {
      await pre; if (!captcha) { await prepare(); if (!captcha) throw new Error('No se pudo completar la verificación de seguridad'); }
      const u = state.user?.username || '';
      await post('/support', { name: u, username: u, email: email.value, message: msg.value, website: hp.value, captcha });
      form.replaceWith(h('div', { class: 'card stack', role: 'status' }, h('p', null, '¡Listo! Recibimos tu mensaje y te responderemos al correo que escribiste.'),
        h('div', { class: 'callout' }, h('b', null, '📬 Ojo: '), 'la respuesta puede llegar a tu carpeta de Spam / Correo no deseado. Revísala.')));
    } catch (ex) { err.textContent = ex.message; btn.disabled = false; captcha = null; pre = prepare(); }
  } }, h('label', { class: 'field' }, h('span', null, 'Tu correo (para responderte)'), email),
    h('label', { class: 'field' }, h('span', null, '¿En qué podemos ayudarte?'), msg), hp, err, btn);
  box.replaceChildren(h('h1', null, 'Ayuda y soporte'), h('p', { class: 'muted' }, 'Escríbenos y un administrador te responderá por correo.'), form);
}
