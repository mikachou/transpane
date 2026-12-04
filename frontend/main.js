// transpane front end: no framework, no bundler. Every visible string comes
// from the Go-side locale files (main.App.UI); nothing is hard-coded here.
import { Application, Call, Window } from "/wails/runtime.js";

const $ = (id) => document.getElementById(id);

let ui = null; // UIState from Go
let statusTimer = 0;

const t = (key, args) => format(ui?.messages[key] ?? key, args);

function format(msg, args = {}) {
  return msg.replace(/\{([A-Za-z0-9_]+)\}/g, (m, name) => (name in args ? String(args[name]) : m));
}

// Language name in the UI language, capitalised ("français" → "Français").
function languageName(code, inLang) {
  try {
    const name = new Intl.DisplayNames([inLang], { type: "language" }).of(code) ?? code;
    return name.charAt(0).toLocaleUpperCase(inLang) + name.slice(1);
  } catch {
    return code;
  }
}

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
  const source = ui.sourceLang === "auto" ? t("lang.auto") : ui.sourceLang.toUpperCase();
  $("chip").textContent = t("titlebar.lang_chip", { source, target: ui.targetLang.toUpperCase() });
  renderLanguageSelect();
}

function renderLanguageSelect() {
  const select = $("ui-language");
  select.replaceChildren();
  const auto = new Option(
    t("settings.ui_language_auto", { lang: languageName(ui.osLang, ui.lang) }),
    "auto",
  );
  select.add(auto);
  for (const code of ui.supported) {
    select.add(new Option(languageName(code, ui.lang), code));
  }
  select.value = ui.setting;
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

// Shows a rejected Go call: a uiError carries a code in err.cause, turned
// into the "error.<code>" message; anything else gets fallbackKey.
function showError(err, fallbackKey) {
  const code = err?.cause?.code;
  const key = code && ui.messages[`error.${code}`] !== undefined ? `error.${code}` : fallbackKey;
  const details = err?.cause?.details ?? err?.message ?? String(err);
  showStatus(t(key), { error: true, details, timeout: 0 });
}

const formatInt = (n) => new Intl.NumberFormat(ui.lang).format(n);

function hideOverlays() {
  clearTimeout(statusTimer);
  $("status").hidden = true;
  $("settings").hidden = true;
}

const nextFrame = () => new Promise((r) => requestAnimationFrame(() => r()));

async function translate() {
  const btn = $("btn-translate");
  if (btn.getAttribute("aria-busy") === "true") return;
  btn.setAttribute("aria-busy", "true");
  // Nothing of ours may be painted over the area while it is captured.
  hideOverlays();
  await nextFrame();
  await nextFrame();
  // The area's rectangle and the viewport size, both in CSS pixels: Go maps
  // one onto the other with the window's physical bounds (HiDPI, zoom).
  const r = $("area").getBoundingClientRect();
  try {
    const res = await Call.ByName("main.App.Capture",
      r.x, r.y, r.width, r.height, window.innerWidth, window.innerHeight);
    showStatus(t("capture.saved", {
      width: formatInt(res.width),
      height: formatInt(res.height),
      path: res.path,
    }), { timeout: 10000 });
  } catch (err) {
    showError(err, "error.capture_failed");
  } finally {
    btn.removeAttribute("aria-busy");
  }
}

function toggleSettings(open = $("settings").hidden) {
  $("settings").hidden = !open;
  if (open) $("ui-language").focus();
}

async function changeLanguage(setting) {
  try {
    applyUI(await Call.ByName("main.App.SetLanguage", setting));
  } catch (err) {
    showError(err, "error.config_save");
    applyUI(await Call.ByName("main.App.UI"));
  }
}

$("btn-translate").addEventListener("click", translate);
$("btn-settings").addEventListener("click", () => toggleSettings());
$("chip").addEventListener("click", () => toggleSettings());
$("settings-close").addEventListener("click", () => toggleSettings(false));
$("ui-language").addEventListener("change", (e) => changeLanguage(e.target.value));
$("btn-minimise").addEventListener("click", () => Window.Minimise());
$("btn-close").addEventListener("click", () => Application.Quit());
$("status").addEventListener("click", () => ($("status").hidden = true));
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") hideOverlays();
});

applyUI(await Call.ByName("main.App.UI"));
