import { h, icon, langPicker } from '../ui.js';
import { post } from '../api.js';

/** Aviso para quien espera un correo: casi siempre cae en Spam la primera vez. */
const spamNote = () => h('div', { class: 'callout', role: 'note' }, h('b', null, '📬 ¿No te llega el correo?'),
  ' Búscalo en la carpeta de ', h('b', null, 'Spam / Correo no deseado'), ' o ', h('b', null, 'Promociones'), ' y márcalo como «No es spam». Puede tardar un par de minutos. Remitente: Yomikaze.');

const LOGO = () => h('img', { src: '/icons/yk-icon.svg', alt: '', width: 26, height: 26 });
export { LOGO };

/** Renders the login / first-run setup screen into root. */
export function renderAuth(root, mode, onDone, note) {
  const setup = mode === 'setup';
  const register = mode === 'register';
  const forgot = mode === 'forgot';
  if (mode === 'support') return renderSupport(root);
  if (forgot) return renderForgot(root);
  const newAccount = setup || register;
  const err = h('div', { class: 'error small', role: 'alert' });
  const user = h('input', { type: 'text', name: 'username', autocomplete: 'username', required: true, autofocus: true, minLength: 3 });
  const pass = h('input', { type: 'password', name: 'password', autocomplete: newAccount ? 'new-password' : 'current-password', required: true, minLength: newAccount ? 8 : 1 });
  const pass2 = newAccount && h('input', { type: 'password', autocomplete: 'new-password', required: true, minLength: 8 });
  // ojito para ver/ocultar la contraseña
  const withEye = (input) => {
    const b = h('button', { type: 'button', class: 'eye', title: 'Mostrar contraseña', 'aria-label': 'Mostrar u ocultar la contraseña', onClick: () => {
      const show = input.type === 'password'; input.type = show ? 'text' : 'password'; b.textContent = show ? '🙈' : '👁'; b.title = show ? 'Ocultar contraseña' : 'Mostrar contraseña';
    } }, '👁');
    return h('div', { class: 'pw' }, input, b);
  };
  const language = register && langPicker();
  if (register) { // preselecciona según el idioma del navegador/sistema (se puede cambiar)
    const nav = (navigator.languages && navigator.languages[0] || navigator.language || 'es').toLowerCase();
    const guess = nav.startsWith('pt-br') ? 'pt-br' : ['es', 'pt', 'fr', 'it', 'ja', 'en'].find((c) => nav.startsWith(c)) || 'es';
    const idx = ['es', 'es-la', 'en', 'pt-br', 'pt', 'fr', 'it', 'ja'].indexOf(guess);
    queueMicrotask(() => language.children[idx] && language.children[idx].click());
  }
  const email = register && h('input', { type: 'email', name: 'email', autocomplete: 'email', maxLength: 200 });
  const emailField = register && h('label', { class: 'field', hidden: true }, h('span', null, 'Correo electrónico (te enviaremos un enlace para activar la cuenta)'), email);
  let verify = false;
  if (register) fetch('/api/status').then((r) => r.json()).then((st) => { if (st.emailVerification) { verify = true; email.required = true; emailField.hidden = false; note2.textContent = 'Te enviaremos un correo para confirmar tu cuenta; al abrir el enlace queda activada al instante.'; } }).catch(() => {});
  const note2 = register && h('p', { class: 'muted small' }, 'Un administrador revisará tu solicitud antes de que puedas entrar.');
  // protección anti-bot invisible: el navegador resuelve una prueba de trabajo en segundo plano mientras escribes
  let captcha = null, captchaAt = 0;
  const hp = register && h('input', { type: 'text', name: 'website', tabIndex: -1, autocomplete: 'off', 'aria-hidden': 'true', style: 'position:absolute;left:-9999px;width:1px;height:1px;opacity:0' });
  const prepare = () => solveCaptcha().then((c) => { captcha = c; captchaAt = Date.now(); }).catch(() => {});
  let pre = register ? prepare() : null;
  const btn = h('button', { class: 'btn primary', type: 'submit' }, setup ? 'Crear administrador' : register ? 'Enviar solicitud' : 'Entrar');
  const form = h('form', {
    class: 'stack',
    onSubmit: async (e) => {
      e.preventDefault();
      err.textContent = '';
      if (register && !language.value) { err.textContent = 'Selecciona tu idioma de lectura'; return; }
      if (newAccount && pass.value !== pass2.value) { err.textContent = 'Las contraseñas no coinciden'; return; }
      btn.disabled = true;
      try {
        if (register) { await pre; if (!captcha || Date.now() - captchaAt > 480000) { captcha = null; await prepare(); } if (!captcha) throw new Error('No se pudo completar la verificación de seguridad, recarga e inténtalo de nuevo'); }
        const result = await post(setup ? '/setup' : register ? '/register' : '/login', { username: user.value, password: pass.value, ...(register ? { language: language.value, email: email.value, website: hp.value, captcha } : {}) });
        if (register) {
          form.replaceWith(h('div', { class: 'stack', role: 'status' },
            h('p', null, verify ? `Te enviamos un correo a ${email.value}. Abre el enlace para activar tu cuenta y luego inicia sesión.` : 'Solicitud enviada. Podrás iniciar sesión cuando un administrador apruebe tu cuenta.'),
            verify && spamNote(),
            verify && h('button', { class: 'btn', type: 'button', onClick: async (ev) => { ev.target.disabled = true; try { await post('/register/resend', { username: user.value, password: pass.value }); ev.target.textContent = 'Correo reenviado'; } catch (ex) { ev.target.textContent = ex.message; } } }, 'Reenviar correo'),
            h('a', { class: 'btn primary', href: '#/login' }, 'Ir al inicio de sesión')));
        } else {
          onDone(result);
        }
      } catch (ex) {
        err.textContent = ex.message;
        btn.disabled = false;
        if (register) { captcha = null; pre = prepare(); } // el desafío es de un solo uso
      }
    },
  },
  h('label', { class: 'field' }, h('span', null, 'Usuario'), user),
  h('label', { class: 'field' }, h('span', null, 'Contraseña'), withEye(pass)),
  newAccount && h('label', { class: 'field' }, h('span', null, 'Repite la contraseña'), withEye(pass2)),
  register && emailField,
  register && h('div', { class: 'field' }, h('span', { class: 'field-label' }, 'Idioma de lectura (solo verás mangas en este idioma)'), language),
  register && hp,
  err, btn);
  root.replaceChildren(h('div', { class: 'login' }, h('div', { class: 'card' },
    h('div', { class: 'brand' }, LOGO(), 'Yomikaze'),
    setup && h('p', { class: 'muted' }, 'Bienvenido. Crea la cuenta de administrador para empezar (mínimo 8 caracteres).'),
    note && h('p', { class: 'muted small' }, note),
    !setup && h('h1', { class: 'auth-heading' }, register ? 'Solicitar una cuenta' : 'Iniciar sesión'),
    register && note2,
    register && spamNote(),
    form,
    !setup && h('div', { class: 'auth-links' },
      h('a', { href: register ? '#/login' : '#/register' }, register ? 'Ya tengo cuenta' : 'Registrarme'),
      !register && h('a', { href: '#/forgot' }, '¿Olvidaste tu contraseña?'),
      h('a', { href: '#/support' }, 'Necesito ayuda'),
      h('a', { href: '#/' }, 'Volver a la portada')))));
}

export function offlineGate(root, onRetry) {
  root.replaceChildren(h('div', { class: 'login' }, h('div', { class: 'card stack' },
    h('div', { class: 'brand' }, LOGO(), 'Yomikaze'),
    h('div', { class: 'center' }, h('div', { class: 'big' }, '📡'),
      h('h3', null, 'No se puede conectar con el servidor'),
      h('p', { class: 'muted' }, 'Comprueba que el servidor está encendido y que estás en la misma red. Cuando hayas iniciado sesión una vez en este dispositivo, podrás leer aquí lo que hayas guardado aunque el servidor no esté disponible.')),
    h('button', { class: 'btn primary', onClick: onRetry }, icon('refresh'), 'Reintentar'))));
}

/** Pide un desafío al servidor y busca un nonce con 16 bits de ceros en SHA-256(token:nonce). */
export async function solveCaptcha() {
  const c = await (await fetch('/api/captcha')).json();
  if (!c.token) throw new Error('captcha');
  await new Promise((r) => setTimeout(r, 2200)); // el servidor exige que el desafío tenga >2 s
  const enc = new TextEncoder();
  for (let n = 0; n < 5_000_000; n++) {
    const d = new Uint8Array(await crypto.subtle.digest('SHA-256', enc.encode(c.token + ':' + n)));
    let z = 0;
    for (const b of d) { if (b === 0) { z += 8; continue; } z += Math.clz32(b) - 24; break; }
    if (z >= c.bits) return { token: c.token, nonce: String(n) };
  }
  throw new Error('captcha');
}

/** Formulario de ayuda: llega por correo a los administradores, que responden directamente al usuario. */
function renderSupport(root) {
  const err = h('div', { class: 'error small', role: 'alert' });
  const name = h('input', { type: 'text', name: 'name', maxLength: 60, autocomplete: 'name' });
  const email = h('input', { type: 'email', name: 'email', required: true, maxLength: 200, autocomplete: 'email' });
  const msg = h('textarea', { name: 'message', required: true, minLength: 10, maxLength: 3000, rows: 5, placeholder: 'Cuéntanos qué pasó o qué necesitas…' });
  const hp = h('input', { type: 'text', name: 'website', tabIndex: -1, autocomplete: 'off', 'aria-hidden': 'true', style: 'position:absolute;left:-9999px;width:1px;height:1px;opacity:0' });
  let captcha = null;
  const prepare = () => solveCaptcha().then((c) => { captcha = c; }).catch(() => {});
  let pre = prepare();
  const btn = h('button', { class: 'btn primary', type: 'submit' }, 'Enviar mensaje');
  const form = h('form', { class: 'stack', onSubmit: async (e) => {
    e.preventDefault(); err.textContent = ''; btn.disabled = true;
    try {
      await pre; if (!captcha) { await prepare(); if (!captcha) throw new Error('No se pudo completar la verificación de seguridad, recarga e inténtalo de nuevo'); }
      await post('/support', { name: name.value, email: email.value, message: msg.value, website: hp.value, captcha });
      form.replaceWith(h('div', { class: 'stack', role: 'status' }, h('p', null, '¡Listo! Recibimos tu mensaje y te responderemos al correo que escribiste.'),
        h('div', { class: 'callout' }, h('b', null, '📬 Ojo: '), 'la respuesta puede llegar a tu carpeta de Spam / Correo no deseado. Revísala.'),
        h('a', { class: 'btn primary', href: '#/login' }, 'Volver')));
    } catch (ex) { err.textContent = ex.message; btn.disabled = false; captcha = null; pre = prepare(); }
  } }, h('label', { class: 'field' }, h('span', null, 'Tu nombre (opcional)'), name),
    h('label', { class: 'field' }, h('span', null, 'Tu correo (para responderte)'), email),
    h('label', { class: 'field' }, h('span', null, '¿En qué podemos ayudarte?'), msg), hp, err, btn);
  root.replaceChildren(h('div', { class: 'login' }, h('div', { class: 'card' },
    h('div', { class: 'brand' }, LOGO(), 'Yomikaze'), h('h1', { class: 'auth-heading' }, 'Ayuda y soporte'),
    h('p', { class: 'muted small' }, 'Escríbenos y un administrador te responderá por correo.'), form,
    h('div', { class: 'auth-links' }, h('a', { href: '#/login' }, 'Volver'), h('a', { href: '#/' }, 'Volver a la portada')))));
}

/** Pantalla «¿Olvidaste tu contraseña?»: pide el correo (o usuario) y envía un enlace de un solo uso. */
function renderForgot(root) {
  const err = h('div', { class: 'error small', role: 'alert' });
  const who = h('input', { type: 'text', name: 'identifier', autocomplete: 'username', required: true, autofocus: true, placeholder: 'Correo o usuario' });
  const hp = h('input', { type: 'text', name: 'website', tabIndex: -1, autocomplete: 'off', 'aria-hidden': 'true', style: 'position:absolute;left:-9999px;width:1px;height:1px;opacity:0' });
  let captcha = null;
  const prepare = () => solveCaptcha().then((c) => { captcha = c; }).catch(() => {});
  let pre = prepare();
  const btn = h('button', { class: 'btn primary', type: 'submit' }, 'Enviar enlace');
  const form = h('form', { class: 'stack', onSubmit: async (e) => {
    e.preventDefault(); err.textContent = ''; btn.disabled = true;
    try {
      await pre; if (!captcha) { await prepare(); if (!captcha) throw new Error('No se pudo completar la verificación de seguridad, recarga e inténtalo de nuevo'); }
      await post('/password/forgot', { identifier: who.value, website: hp.value, captcha });
      form.replaceWith(h('div', { class: 'stack', role: 'status' },
        h('p', null, 'Si existe una cuenta con ese dato, te enviamos un correo con el enlace para cambiar la contraseña (vale 1 hora).'),
        spamNote(),
        h('a', { class: 'btn primary', href: '#/login' }, 'Volver al inicio de sesión')));
    } catch (ex) { err.textContent = ex.message; btn.disabled = false; captcha = null; pre = prepare(); }
  } }, h('label', { class: 'field' }, h('span', null, 'Correo electrónico o usuario'), who), hp, err, btn);
  root.replaceChildren(h('div', { class: 'login' }, h('div', { class: 'card' },
    h('div', { class: 'brand' }, LOGO(), 'Yomikaze'),
    h('h1', { class: 'auth-heading' }, 'Recuperar contraseña'),
    h('p', { class: 'muted small' }, 'Escribe el correo con el que te registraste y te enviaremos un enlace para elegir una nueva contraseña.'),
    form, h('div', { class: 'auth-links' }, h('a', { href: '#/login' }, 'Volver'), h('a', { href: '#/' }, 'Volver a la portada')))));
}
