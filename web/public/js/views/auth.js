import { h, icon, LANGS } from '../ui.js';
import { post } from '../api.js';

const LOGO = () => h('img', { src: '/icons/yk-icon.svg', alt: '', width: 26, height: 26 });
export { LOGO };

/** Renders the login / first-run setup screen into root. */
export function renderAuth(root, mode, onDone, note) {
  const setup = mode === 'setup';
  const register = mode === 'register';
  const newAccount = setup || register;
  const err = h('div', { class: 'error small', role: 'alert' });
  const user = h('input', { type: 'text', name: 'username', autocomplete: 'username', required: true, autofocus: true, minLength: 3 });
  const pass = h('input', { type: 'password', name: 'password', autocomplete: newAccount ? 'new-password' : 'current-password', required: true, minLength: newAccount ? 8 : 1 });
  const pass2 = newAccount && h('input', { type: 'password', autocomplete: 'new-password', required: true, minLength: 8 });
  const language = register && h('select', { name: 'language', required: true },
    h('option', { value: '', selected: true, disabled: true }, 'Selecciona tu idioma'),
    LANGS.map(([code, name]) => h('option', { value: code }, name)));
  const email = register && h('input', { type: 'email', name: 'email', autocomplete: 'email', maxLength: 200 });
  const emailField = register && h('label', { class: 'field', hidden: true }, h('span', null, 'Correo electrónico (te enviaremos un enlace para activar la cuenta)'), email);
  let verify = false;
  if (register) fetch('/api/status').then((r) => r.json()).then((st) => { if (st.emailVerification) { verify = true; email.required = true; emailField.hidden = false; note2.textContent = 'Te enviaremos un correo para confirmar tu cuenta; al abrir el enlace queda activada al instante.'; } }).catch(() => {});
  const note2 = register && h('p', { class: 'muted small' }, 'Un administrador revisará tu solicitud antes de que puedas entrar.');
  // "No soy un robot": prueba de trabajo invisible (SHA-256) que se resuelve al marcar la casilla
  let captcha = null;
  const hp = register && h('input', { type: 'text', name: 'website', tabIndex: -1, autocomplete: 'off', 'aria-hidden': 'true', style: 'position:absolute;left:-9999px;width:1px;height:1px;opacity:0' });
  const humanState = register && h('span', { class: 'muted small' }, '');
  const human = register && h('input', { type: 'checkbox', onChange: async (ev) => {
    if (!ev.target.checked) { captcha = null; humanState.textContent = ''; return; }
    ev.target.disabled = true; humanState.textContent = 'Verificando…';
    try { captcha = await solveCaptcha(); humanState.textContent = '✓ Verificado'; }
    catch { ev.target.checked = false; humanState.textContent = 'No se pudo verificar, inténtalo de nuevo'; }
    ev.target.disabled = false;
  } });
  const humanRow = register && h('label', { class: 'field', style: 'display:flex;flex-direction:row;align-items:center;gap:10px' }, human, h('span', { style: 'margin:0' }, 'No soy un robot'), humanState);
  const btn = h('button', { class: 'btn primary', type: 'submit' }, setup ? 'Crear administrador' : register ? 'Enviar solicitud' : 'Entrar');
  const form = h('form', {
    class: 'stack',
    onSubmit: async (e) => {
      e.preventDefault();
      err.textContent = '';
      if (register && !captcha) { err.textContent = 'Marca «No soy un robot» para continuar'; return; }
      if (newAccount && pass.value !== pass2.value) { err.textContent = 'Las contraseñas no coinciden'; return; }
      btn.disabled = true;
      try {
        const result = await post(setup ? '/setup' : register ? '/register' : '/login', { username: user.value, password: pass.value, ...(register ? { language: language.value, email: email.value, website: hp.value, captcha } : {}) });
        if (register) {
          form.replaceWith(h('div', { class: 'stack', role: 'status' },
            h('p', null, verify ? `Te enviamos un correo a ${email.value}. Abre el enlace para activar tu cuenta y luego inicia sesión. Revisa también la carpeta de spam.` : 'Solicitud enviada. Podrás iniciar sesión cuando un administrador apruebe tu cuenta.'),
            verify && h('button', { class: 'btn', type: 'button', onClick: async (ev) => { ev.target.disabled = true; try { await post('/register/resend', { username: user.value, password: pass.value }); ev.target.textContent = 'Correo reenviado'; } catch (ex) { ev.target.textContent = ex.message; } } }, 'Reenviar correo'),
            h('a', { class: 'btn primary', href: '#/login' }, 'Ir al inicio de sesión')));
        } else {
          onDone(result);
        }
      } catch (ex) {
        err.textContent = ex.message;
        btn.disabled = false;
      }
    },
  },
  h('label', { class: 'field' }, h('span', null, 'Usuario'), user),
  h('label', { class: 'field' }, h('span', null, 'Contraseña'), pass),
  newAccount && h('label', { class: 'field' }, h('span', null, 'Repite la contraseña'), pass2),
  register && emailField,
  register && h('label', { class: 'field' }, h('span', null, 'Idioma de lectura'), language),
  register && humanRow, register && hp,
  err, btn);
  root.replaceChildren(h('div', { class: 'login' }, h('div', { class: 'card' },
    h('div', { class: 'brand' }, LOGO(), 'Yomikaze'),
    setup && h('p', { class: 'muted' }, 'Bienvenido. Crea la cuenta de administrador para empezar (mínimo 8 caracteres).'),
    note && h('p', { class: 'muted small' }, note),
    !setup && h('h1', { class: 'auth-heading' }, register ? 'Solicitar una cuenta' : 'Iniciar sesión'),
    register && note2,
    form,
    !setup && h('div', { class: 'auth-links' },
      h('a', { href: register ? '#/login' : '#/register' }, register ? 'Ya tengo cuenta' : 'Registrarme'),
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
async function solveCaptcha() {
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
