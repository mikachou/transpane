// Shared by the main page and the settings page: translated messages
// (every visible string comes from the Go-side locale files, through
// main.App.UI), language names and number formatting.

export const $ = (id) => document.getElementById(id);

let ui = null; // UIState from Go

export const setUI = (state) => (ui = state);

export const t = (key, args) => format(ui?.messages[key] ?? key, args);

export function format(msg, args = {}) {
  return msg.replace(/\{([A-Za-z0-9_]+)\}/g, (m, name) => (name in args ? String(args[name]) : m));
}

// DeepL code → BCP 47 tag: "EN-GB" → "en-GB", "ZH-HANS" → "zh-Hans".
export function bcp47(code) {
  const [lang, ...rest] = code.split("-");
  return [lang.toLowerCase(), ...rest.map((p) =>
    p.length === 4 ? p[0].toUpperCase() + p.slice(1).toLowerCase() : p.toUpperCase())].join("-");
}

// Language name in the UI language, capitalised ("français" → "Français").
// Returns the code itself when the name is unknown.
export function languageName(code, inLang = ui.lang) {
  try {
    const name = new Intl.DisplayNames([inLang], { type: "language", fallback: "code" }).of(bcp47(code)) ?? code;
    return name.charAt(0).toLocaleUpperCase(inLang) + name.slice(1);
  } catch {
    return code;
  }
}

export const formatInt = (n) => new Intl.NumberFormat(ui.lang).format(n);

// Translates the data-i18n* attributes under root.
export function applyI18n(root = document) {
  document.documentElement.lang = ui.lang;
  for (const el of root.querySelectorAll("[data-i18n]")) {
    el.textContent = t(el.dataset.i18n);
  }
  for (const el of root.querySelectorAll("[data-i18n-title]")) {
    const text = t(el.dataset.i18nTitle);
    el.title = text;
    el.setAttribute("aria-label", text);
  }
  for (const el of root.querySelectorAll("[data-i18n-label]")) {
    el.setAttribute("aria-label", t(el.dataset.i18nLabel));
  }
  for (const el of root.querySelectorAll("[data-i18n-placeholder]")) {
    el.placeholder = t(el.dataset.i18nPlaceholder);
  }
}

// Placeholders the error messages may use.
export const errorArgs = () => ({
  hotkey: ui.hotkey,
  mode: t(`ocr.mode.${ui.ocrMode}`),
});

// A rejected Go call: a uiError carries a code in err.cause, turned into
// the "error.<code>" message; anything else gets fallbackKey. Returns the
// message, the Go text (details) and the code.
export function describeError(err, fallbackKey) {
  const code = err?.cause?.code;
  const key = code && ui.messages[`error.${code}`] !== undefined ? `error.${code}` : fallbackKey;
  const details = err?.cause?.details ?? err?.message ?? String(err);
  return { message: t(key, errorArgs()), details, code };
}
