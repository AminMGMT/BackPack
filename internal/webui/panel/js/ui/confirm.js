/* The questions the panel has to ask, in the panel.
 *
 * The browser's own confirm() is a grey system box with the hostname in it; it
 * cannot show what is about to be removed and cannot look destructive when it
 * is. The wording stays exactly what it was. Markup follows the approved
 * preview: .cfZ / .boxZ.
 */

import { el, esc } from '../lib/dom.js';
import { svg, paintIcons } from '../lib/icons.js';

/* defaultNo puts the safe answer under the cursor and under Enter.
 *
 * The default here is to confirm, which is right for a question somebody
 * opened on purpose. It is wrong for one the panel raises on its own — a second
 * question, about a second machine, that the operator did not go looking for.
 * There the reflex to press Enter has to mean "no". */
export function confirmBox({ title, body, lines = [], go = 'Confirm', danger = false, icon,
                             defaultNo = false }) {
  return new Promise(resolve => {
    const scrim = el('div', { class: 'cfZ' }, el('div', { class: 'veilZ' }));
    const box = el('div', { class: 'boxZ' + (danger ? ' danger' : '') }, [
      el('div', { class: 'icZ', html: svg(icon || (danger ? 'warn' : 'check')) }),
      /* title and lines both land in innerHTML, so both are escaped here.
       *
       * They were not, and the callers were left to remember. Every one of them
       * did remember for the title — `<q>${esc(name)}</q>` — and none of them
       * did for the lines, which is what a convention that lives in the callers
       * rather than the sink always ends up looking like.
       *
       * It stopped being only untidy once a line could hold a name from another
       * machine. The panel lists a managed server's tunnels by reading its
       * config directory, and those names are filenames: on Linux anything but
       * "/" and NUL is legal in one, and nothing between that directory and
       * this element filtered them. A server in the fleet could put markup in a
       * filename and have it run here, in the operator's session, on the origin
       * that holds every other server's root password.
       *
       * title takes markup on purpose — the callers wrap the variable and pass
       * the tags — so it is escaped one level down, around the value, not here.
       * A line is a value and nothing else, so it is escaped whole. */
      el('h2', { html: title }),
      el('p', { text: body }),
      lines.length
        ? el('div', { class: 'listZ' },
            lines.map(l => el('div', { html: svg(l.icon || 'logs') + `<code>${esc(l.text)}</code>` })))
        : null,
      el('div', { class: 'actZ' }, [
        el('button', { on: { click: () => done(false) } }, 'Cancel'),
        el('button', { class: 'go', on: { click: () => done(true) } }, go),
      ]),
      el('div', { class: 'escZ', html: defaultNo
        ? '<kbd>Esc</kbd> and <kbd>Enter</kbd> both leave it alone'
        : '<kbd>Esc</kbd> cancels · <kbd>Enter</kbd> confirms' }),
    ]);
    scrim.append(box);
    document.body.append(scrim);
    paintIcons(scrim);
    scrim.classList.add('on');
    requestAnimationFrame(() =>
      box.querySelector(defaultNo ? '.actZ button' : '.go').focus());

    const key = ev => {
      if (ev.key === 'Escape') done(false);
      if (ev.key === 'Enter') done(!defaultNo);
    };
    function done(answer) {
      document.removeEventListener('keydown', key);
      scrim.classList.remove('on');
      setTimeout(() => scrim.remove(), 280);
      resolve(answer);
    }
    document.addEventListener('keydown', key);
    scrim.addEventListener('click', ev => { if (ev.target === scrim) done(false); });
  });
}

/* A question with a typed answer: the same box as confirmBox, with one field.
 *
 * check(text) returns the sentence to show under the field when the answer
 * cannot be used, or nothing when it can. The box stays open on a refusal, so
 * what was typed is still there to fix rather than typed again. Resolves to the
 * text, or null when it was cancelled. */
export function askBox({ title, body, label, placeholder = '', go = 'OK', icon = 'plus', check }) {
  return new Promise(resolve => {
    const scrim = el('div', { class: 'cfZ' }, el('div', { class: 'veilZ' }));
    const input = el('input', { type: 'text', class: 'inZ', placeholder, autocomplete: 'off',
                                spellcheck: 'false', 'aria-label': label || title });
    const error = el('div', { class: 'erZ' });
    const box = el('div', { class: 'boxZ' }, [
      el('div', { class: 'icZ', html: svg(icon) }),
      el('h2', { html: title }),
      body ? el('p', { text: body }) : null,
      el('div', { class: 'inpZ' }, [label ? el('label', { text: label }) : null, input, error]),
      el('div', { class: 'actZ' }, [
        el('button', { on: { click: () => done(null) } }, 'Cancel'),
        el('button', { class: 'go', on: { click: submit } }, go),
      ]),
      el('div', { class: 'escZ', html: '<kbd>Esc</kbd> cancels · <kbd>Enter</kbd> adds' }),
    ]);
    scrim.append(box);
    document.body.append(scrim);
    paintIcons(scrim);
    scrim.classList.add('on');
    requestAnimationFrame(() => input.focus());

    function submit() {
      const text = input.value.trim();
      const why = check ? check(text) : '';
      if (why) { error.textContent = why; input.focus(); return; }
      done(text);
    }
    const key = ev => {
      if (ev.key === 'Escape') done(null);
      if (ev.key === 'Enter') submit();
    };
    input.addEventListener('input', () => { error.textContent = ''; });
    function done(answer) {
      document.removeEventListener('keydown', key);
      scrim.classList.remove('on');
      setTimeout(() => scrim.remove(), 280);
      resolve(answer);
    }
    document.addEventListener('keydown', key);
    scrim.addEventListener('click', ev => { if (ev.target === scrim) done(null); });
  });
}

/* A question with several answers: the same box as askBox, with a field for each.
 *
 * fields are { key, label, value, placeholder, hint, type }, type being 'text'
 * (the default), 'number', 'check' or 'select' (then with options of
 * { value, label }). check(values) returns the sentence to show when the answers
 * cannot be used, or nothing when they can; the box stays open on a refusal.
 * Resolves to { key: value }, or null when it was cancelled. */
export function formBox({ title, body, fields, go = 'OK', icon = 'plus', check }) {
  return new Promise(resolve => {
    const scrim = el('div', { class: 'cfZ' }, el('div', { class: 'veilZ' }));
    const error = el('div', { class: 'erZ' });
    const inputs = {};
    const rows = fields.map(f => {
      let input;
      if (f.type === 'select') {
        input = el('select', { class: 'inZ', 'aria-label': f.label },
          (f.options || []).map(o => el('option', { value: o.value, text: o.label })));
        input.value = f.value ?? (f.options && f.options[0] ? f.options[0].value : '');
      } else if (f.type === 'check') {
        input = el('input', { type: 'checkbox', 'aria-label': f.label });
        input.checked = !!f.value;
      } else {
        input = el('input', { type: f.type === 'number' ? 'number' : 'text', class: 'inZ',
                              placeholder: f.placeholder || '', autocomplete: 'off', spellcheck: 'false',
                              'aria-label': f.label });
        input.value = f.value ?? '';
      }
      inputs[f.key] = input;
      return el('div', { class: 'inpZ' + (f.type === 'check' ? ' chkZ' : '') }, [
        f.type === 'check' ? null : el('label', { text: f.label }),
        input,
        f.type === 'check' ? el('label', { text: f.label }) : null,
        f.hint ? el('div', { class: 'hiZ', text: f.hint }) : null,
      ]);
    });
    const box = el('div', { class: 'boxZ wideZ' }, [
      el('div', { class: 'icZ', html: svg(icon) }),
      el('h2', { html: title }),
      body ? el('p', { text: body }) : null,
      ...rows,
      error,
      el('div', { class: 'actZ' }, [
        el('button', { on: { click: () => done(null) } }, 'Cancel'),
        el('button', { class: 'go', on: { click: submit } }, go),
      ]),
      el('div', { class: 'escZ', html: '<kbd>Esc</kbd> cancels' }),
    ]);
    scrim.append(box);
    document.body.append(scrim);
    paintIcons(scrim);
    scrim.classList.add('on');
    requestAnimationFrame(() => { const first = rows.length && Object.values(inputs)[0]; if (first) first.focus(); });

    const read = () => Object.fromEntries(fields.map(f => {
      const i = inputs[f.key];
      return [f.key, f.type === 'check' ? i.checked : i.value.trim()];
    }));
    function submit() {
      const values = read();
      const why = check ? check(values) : '';
      if (why) { error.textContent = why; return; }
      done(values);
    }
    const key = ev => {
      if (ev.key === 'Escape') done(null);
      if (ev.key === 'Enter' && ev.target.tagName !== 'SELECT') submit();
    };
    box.addEventListener('input', () => { error.textContent = ''; });
    function done(answer) {
      document.removeEventListener('keydown', key);
      scrim.classList.remove('on');
      setTimeout(() => scrim.remove(), 280);
      resolve(answer);
    }
    document.addEventListener('keydown', key);
    scrim.addEventListener('click', ev => { if (ev.target === scrim) done(null); });
  });
}
