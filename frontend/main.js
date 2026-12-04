// transpane front end: no framework, no bundler. Every visible string comes
// from the Go-side locale files (main.App.UI); nothing is hard-coded here.
import { Application, Call, Clipboard, Events, Window } from "/wails/runtime.js";

const $ = (id) => document.getElementById(id);

let ui = null; // UIState from Go
let statusTimer = 0;
let busy = false;
let lastResult = null; // TranslateResult shown in the panel

// Gap between the frame and the result panel, in CSS px (see style.css).
const PANEL_GAP = 4;

const t = (key, args) => format(ui?.messages[key] ?? key, args);

function format(msg, args = {}) {
  return msg.replace(/\{([A-Za-z0-9_]+)\}/g, (m, name) => (name in args ? String(args[name]) : m));
}

// DeepL code → BCP 47 tag: "EN-GB" → "en-GB", "ZH-HANS" → "zh-Hans".
function bcp47(code) {
  const [lang, ...rest] = code.split("-");
  return [lang.toLowerCase(), ...rest.map((p) =>
    p.length === 4 ? p[0].toUpperCase() + p.slice(1).toLowerCase() : p.toUpperCase())].join("-");
}

// Language name in the UI language, capitalised ("français" → "Français").
function languageName(code, inLang = ui.lang) {
  try {
    const name = new Intl.DisplayNames([inLang], { type: "language" }).of(bcp47(code)) ?? code;
    return name.charAt(0).toLocaleUpperCase(inLang) + name.slice(1);
  } catch {
    return code;
  }
}

const formatInt = (n) => new Intl.NumberFormat(ui.lang).format(n);

function applyUI(state) {
  ui = state;
  document.documentElement.lang = ui.lang;
  document.title = t("app.title");
  for (const el of document.querySelectorAll("[data-i18n]")) {
    el.textContent = t(el.dataset.i18n);
  }
  for (const el of document.querySelectorAll("[data-i18n-title]")) {
    const text = t(el.dataset.i18nTitle);
    el.title = text;
    el.setAttribute("aria-label", text);
  }
  for (const el of document.querySelectorAll("[data-i18n-label]")) {
    el.setAttribute("aria-label", t(el.dataset.i18nLabel));
  }
  const source = ui.sourceLang === "auto" ? t("lang.auto") : ui.sourceLang.toUpperCase();
  $("chip").textContent = t("titlebar.lang_chip", { source, target: ui.targetLang.toUpperCase() });
  renderLanguageSelect();
  renderOCRSelect();
  if (lastResult) renderResult(lastResult);
}

function renderLanguageSelect() {
  const select = $("ui-language");
  select.replaceChildren();
  select.add(new Option(t("settings.ui_language_auto", { lang: languageName(ui.osLang) }), "auto"));
  for (const code of ui.supported) {
    select.add(new Option(languageName(code), code));
  }
  select.value = ui.setting;
}

function renderOCRSelect() {
  const select = $("ocr-mode");
  select.replaceChildren();
  for (const mode of ui.ocrModes) {
    select.add(new Option(t(`ocr.mode.${mode}`), mode));
  }
  select.value = ui.ocrMode;
}

function showStatus(message, { error = false, details = "", timeout = 6000 } = {}) {
  const box = $("status");
  $("status-msg").textContent = message;
  $("status-details").textContent = details ? t("error.details", { details }) : "";
  box.classList.toggle("error", error);
  box.title = details ? `${message} ${details}` : message;
  box.hidden = false;
  clearTimeout(statusTimer);
  if (timeout) statusTimer = setTimeout(() => (box.hidden = true), timeout);
}

// Placeholders the error messages may use.
const errorArgs = () => ({
  hotkey: ui.hotkey,
  mode: t(`ocr.mode.${ui.ocrMode}`),
});

// Shows a rejected Go call: a uiError carries a code in err.cause, turned
// into the "error.<code>" message; anything else gets fallbackKey.
function showError(err, fallbackKey) {
  const code = err?.cause?.code;
  const key = code && ui.messages[`error.${code}`] !== undefined ? `error.${code}` : fallbackKey;
  const details = err?.cause?.details ?? err?.message ?? String(err);
  if (code === "no_text") {
    // Not a failure: a hint, without the Go text.
    showStatus(t(key, errorArgs()), { timeout: 12000 });
    return;
  }
  showStatus(t(key, errorArgs()), { error: true, details, timeout: 0 });
}

// The global shortcut could not be bound (taken by another app…).
function showHotkeyStatus() {
  const st = ui.hotkeyStatus;
  if (!st || st.ok) return;
  showStatus(t(`error.${st.code}`, errorArgs()), { error: true, details: st.details, timeout: 0 });
}

function hideOverlays() {
  clearTimeout(statusTimer);
  $("status").hidden = true;
  $("settings").hidden = true;
}

const nextFrame = () => new Promise((r) => requestAnimationFrame(() => r()));

function setBusy(on) {
  busy = on;
  const btn = $("btn-translate");
  const label = $("translate-label");
  label.dataset.i18n = on ? "titlebar.translating" : "titlebar.translate";
  label.textContent = t(label.dataset.i18n);
  if (on) btn.setAttribute("aria-busy", "true");
  else btn.removeAttribute("aria-busy");
}

// fromShortcut: pressed with the shortcut, which toggles the panel: if it
// is open and the area still shows the same text, Go skips DeepL and the
// panel closes.
async function translate({ fromShortcut = false } = {}) {
  if (busy) return;
  const shown = fromShortcut && !$("result").hidden && lastResult ? lastResult.text : "";
  setBusy(true);
  // Nothing of ours may be painted over the area while it is captured.
  hideOverlays();
  await nextFrame();
  await nextFrame();
  // The area's rectangle and the viewport size, both in CSS pixels: Go maps
  // one onto the other with the window's physical bounds (HiDPI, zoom).
  const r = $("area").getBoundingClientRect();
  try {
    const res = await Call.ByName("main.App.Translate",
      r.x, r.y, r.width, r.height, window.innerWidth, window.innerHeight, shown);
    if (res.same) await hideResult();
    else await showResult(res);
  } catch (err) {
    if (err?.cause?.code !== "busy") showError(err, "error.translate_failed");
  } finally {
    setBusy(false);
  }
}

function renderResult(res) {
  const source = res.sourceLang === "auto"
    ? (res.detectedSource ? t("result.detected", { lang: languageName(res.detectedSource) }) : t("lang.auto"))
    : languageName(res.sourceLang);
  $("result-langs").textContent = t("result.languages", { source, target: languageName(res.targetLang) });
  $("result-timings").textContent = t("result.timings", {
    ocr: formatInt(res.ocrMs),
    deepl: formatInt(res.deeplMs),
  });
  $("result-source").textContent = res.text;
  $("result-text").textContent = res.translation;
  $("result-text").lang = bcp47(res.targetLang);
  $("result-source").lang = bcp47(res.detectedSource || res.sourceLang || "und");
}

// Fills the panel, asks Go to make room for it (the area stays where it
// is), then shows it below the area or above the title bar.
async function showResult(res) {
  lastResult = res;
  renderResult(res);
  const panel = $("result");
  let height;
  if (panel.hidden) {
    panel.classList.add("measuring");
    panel.hidden = false;
    height = panel.offsetHeight;
    panel.hidden = true;
    panel.classList.remove("measuring");
  } else {
    height = panel.offsetHeight;
  }
  const placement = await Call.ByName("main.App.ShowPanel", Math.ceil(height + PANEL_GAP));
  document.body.classList.toggle("result-above", placement === "above");
  panel.hidden = false;
}

async function hideResult() {
  $("result").hidden = true;
  document.body.classList.remove("result-above");
  await Call.ByName("main.App.HidePanel");
}

async function copyResult() {
  if (!lastResult) return;
  try {
    await Clipboard.SetText(lastResult.translation);
    showStatus(t("result.copied"), { timeout: 2000 });
  } catch (err) {
    showError(err, "error.translate_failed");
  }
}

function toggleSettings(open = $("settings").hidden) {
  $("settings").hidden = !open;
  if (open) $("ui-language").focus();
}

async function changeSetting(method, value) {
  try {
    applyUI(await Call.ByName(method, value));
  } catch (err) {
    showError(err, "error.config_save");
    applyUI(await Call.ByName("main.App.UI"));
  }
  // The panel's text changed language: fit the window to its new height.
  if (lastResult && !$("result").hidden) await showResult(lastResult);
}

// Whether a keydown is the Translate shortcut ("Ctrl+Shift+T"): used when
// our window has the focus and the system-wide shortcut is not bound.
function matchesHotkey(e, accel) {
  if (!accel) return false;
  const parts = accel.split("+").map((p) => p.trim().toLowerCase());
  const key = parts.pop();
  const want = { ctrl: false, shift: false, alt: false, meta: false };
  for (const p of parts) {
    if (["ctrl", "control", "cmdorctrl", "commandorcontrol"].includes(p)) want.ctrl = true;
    else if (p === "shift") want.shift = true;
    else if (["alt", "option", "optionoralt"].includes(p)) want.alt = true;
    else if (["super", "win", "cmd", "command", "meta"].includes(p)) want.meta = true;
  }
  // WebKitGTK may report Super as metaKey or only as the "OS"/"Super" state.
  const superKey = e.metaKey || e.getModifierState("OS") || e.getModifierState("Super");
  if (e.ctrlKey !== want.ctrl || e.shiftKey !== want.shift || e.altKey !== want.alt || superKey !== want.meta) {
    return false;
  }
  const code = e.code.toLowerCase();
  return e.key.toLowerCase() === key || code === `key${key}` || code === `digit${key}` || code === key;
}

$("btn-translate").addEventListener("click", translate);
$("btn-settings").addEventListener("click", () => toggleSettings());
$("chip").addEventListener("click", () => toggleSettings());
$("settings-close").addEventListener("click", () => toggleSettings(false));
$("ui-language").addEventListener("change", (e) => changeSetting("main.App.SetLanguage", e.target.value));
$("ocr-mode").addEventListener("change", (e) => changeSetting("main.App.SetOCRMode", e.target.value));
$("result-copy").addEventListener("click", copyResult);
$("result-hide").addEventListener("click", hideResult);
$("btn-minimise").addEventListener("click", () => Window.Minimise());
$("btn-close").addEventListener("click", () => Application.Quit());
$("status").addEventListener("click", () => ($("status").hidden = true));
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") {
    hideOverlays();
    if (!$("result").hidden) hideResult();
  } else if (!e.repeat && matchesHotkey(e, ui?.hotkey)) {
    e.preventDefault();
    translate({ fromShortcut: true });
  }
});

// The system-wide shortcut (Go binds it at startup and tells us).
Events.On("transpane:translate", () => translate({ fromShortcut: true }));
Events.On("transpane:hotkey", (ev) => {
  if (!ui) return;
  ui.hotkeyStatus = ev.data;
  showHotkeyStatus();
});

// The panel's text may take at most ~40 % of the screen; it scrolls beyond.
document.documentElement.style.setProperty("--result-max", `${Math.round(screen.availHeight * 0.4)}px`);

applyUI(await Call.ByName("main.App.UI"));
showHotkeyStatus();
