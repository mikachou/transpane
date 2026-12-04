// transpane settings window. Every change is saved and applied at once
// (main.App.SetSettings, which tells the main window too). Every visible
// string comes from the locale files.
import { Call, Events, Window } from "/wails/runtime.js";
import { $, applyI18n, describeError, formatInt, languageName, setUI, t } from "./common.js";

let ui = null; // UIState
let settings = null; // Settings, as saved
let deeplLangs = null; // {source, target} from DeepL, null while unknown
let glossaries = null; // [] from DeepL, null while unknown
let ocrLangs = null; // installed Tesseract packs, null while unknown
let listsError = null; // why the DeepL lists are missing
let ocrError = null; // why the Tesseract languages are missing

const FORMALITIES = ["default", "prefer_more", "prefer_less"];
const SERVERS = ["auto", "free", "pro"];
const HIDE_MODES = ["auto", "always", "never"];
// A Pro account without a cap reports an astronomical limit.
const UNLIMITED = 1e12;

const collator = () => new Intl.Collator(ui.lang);
const base = (code) => (code || "").split("-")[0].toLowerCase();

// Fills a select with [value, label] pairs and selects value. A value that
// is not among the options (a list not loaded yet, a pack uninstalled) is
// kept as an extra option, labelled by missingLabel.
function fill(select, options, value, missingLabel = (v) => v) {
  select.replaceChildren();
  for (const [v, label] of options) select.add(new Option(label, v));
  if (value !== undefined && !options.some(([v]) => v === value)) {
    select.add(new Option(missingLabel(value), value));
  }
  select.value = value;
}

const byLabel = (a, b) => collator().compare(a[1], b[1]);

function hint(id, text, kind = "") {
  const el = $(id);
  el.textContent = text ?? "";
  el.hidden = !text;
  el.classList.toggle("error", kind === "error");
  el.classList.toggle("ok", kind === "ok");
}

function showStatus(err, fallbackKey) {
  const box = $("status");
  if (!err) {
    box.hidden = true;
    return;
  }
  const { message, details } = describeError(err, fallbackKey);
  box.replaceChildren(message);
  const d = document.createElement("span");
  d.className = "details";
  d.textContent = t("error.details", { details });
  box.append(d);
  box.hidden = false;
}

// ---- Rendering --------------------------------------------------------

function render() {
  applyI18n();
  document.title = t("settings.window_title");
  const d = settings.deepl;

  if (document.activeElement !== $("api-key")) $("api-key").value = d.api_key;

  // Languages: DeepL's lists, named in the UI language.
  const named = (list) => list.map((l) => [l.language.toUpperCase(), languageName(l.language)]).sort(byLabel);
  fill($("source-lang"), [["auto", t("settings.source_auto")], ...(deeplLangs ? named(deeplLangs.source) : [])],
    d.source_lang === "auto" ? "auto" : d.source_lang.toUpperCase(), languageName);
  fill($("target-lang"), deeplLangs ? named(deeplLangs.target) : [], d.target_lang.toUpperCase(), languageName);
  if (listsError) hint("lists-status", listsError.message, listsError.code === "deepl_no_key" ? "" : "error");
  else hint("lists-status", deeplLangs ? "" : t("settings.loading"));

  // Formality, disabled for a target without it.
  const target = deeplLangs?.target.find((l) => l.language.toUpperCase() === d.target_lang.toUpperCase());
  const formal = d.formality.replace(/^(more|less)$/, "prefer_$1");
  fill($("formality"), FORMALITIES.map((f) => [f, t(`settings.formality.${f}`)]), formal);
  const noFormality = target && !target.supports_formality;
  $("formality").disabled = !!noFormality;
  hint("formality-hint", noFormality ? t("settings.formality_unsupported", { lang: languageName(d.target_lang) }) : "");

  // Glossaries: those of the language pair; they need an explicit source.
  const auto = d.source_lang === "auto";
  const pair = (glossaries ?? []).filter((g) =>
    base(g.source_lang) === base(d.source_lang) && base(g.target_lang) === base(d.target_lang));
  fill($("glossary"), [["", t("settings.glossary_none")], ...pair.map((g) => [g.glossary_id, g.name]).sort(byLabel)],
    d.glossary_id);
  $("glossary").disabled = auto;
  if (auto) hint("glossary-hint", t("settings.glossary_needs_source"));
  else if (glossaries && pair.length === 0) {
    hint("glossary-hint", t("settings.glossary_none_for_pair", {
      source: languageName(d.source_lang), target: languageName(d.target_lang),
    }));
  } else hint("glossary-hint", "");

  fill($("server"), SERVERS.map((s) => [s, t(`settings.server.${s}`)]), d.server);

  // OCR.
  const ocrName = (code) => {
    const names = code.split("+").map((c) => (c.length === 3 ? languageName(c) : c));
    return t("settings.ocr_lang_name", { name: names.join(" + "), code });
  };
  fill($("ocr-lang"),
    [["", t("settings.ocr_lang_follow")], ...(ocrLangs ?? []).map((c) => [c, ocrName(c)]).sort(byLabel)],
    settings.ocr.lang,
    (v) => (ocrLangs ? t("settings.ocr_lang_missing", { lang: ocrName(v) }) : ocrName(v)));
  hint("ocr-lang-hint", ocrError ? ocrError.message : "", "error");
  fill($("ocr-mode"), ui.ocrModes.map((m) => [m, t(`ocr.mode.${m}`)]), settings.ocr.mode);
  if (document.activeElement !== $("tesseract-path")) $("tesseract-path").value = settings.ocr.tesseract_path;

  // Window.
  renderHotkey();
  $("always-on-top").checked = settings.window.always_on_top;
  fill($("hide-on-capture"), HIDE_MODES.map((m) => [m, t(`settings.hide.${m}`)]), settings.window.hide_on_capture);
  fill($("ui-language"), [["auto", t("settings.ui_language_auto", { lang: languageName(ui.osLang) })],
    ...ui.supported.map((c) => [c, languageName(c)])], settings.language);
}

// ---- Saving -----------------------------------------------------------

// Saves settings with edit applied (a function changing a copy).
async function save(edit) {
  const next = structuredClone(settings);
  edit(next);
  try {
    settings = await Call.ByName("main.App.SetSettings", next);
    showStatus(null);
  } catch (err) {
    showStatus(err, "error.config_save");
    settings = await Call.ByName("main.App.Settings");
  }
  render();
}

// The glossary must match the language pair: drop it when the pair changes
// to one it does not cover.
function keepGlossary(s) {
  const g = (glossaries ?? []).find((x) => x.glossary_id === s.deepl.glossary_id);
  if (g && (base(g.source_lang) !== base(s.deepl.source_lang) || base(g.target_lang) !== base(s.deepl.target_lang))) {
    s.deepl.glossary_id = "";
  }
}

// ---- Lists ------------------------------------------------------------

async function loadDeepL() {
  deeplLangs = glossaries = listsError = null;
  render();
  try {
    deeplLangs = await Call.ByName("main.App.DeepLLanguages");
  } catch (err) {
    listsError = describeError(err, "error.deepl_lists_failed");
    if (listsError.code === "deepl_no_key") listsError.message = t("settings.lists_need_key");
  }
  if (deeplLangs) {
    try {
      glossaries = await Call.ByName("main.App.Glossaries");
    } catch {
      glossaries = null; // the list stays as it is: the saved one only
    }
  }
  render();
}

async function loadOCR() {
  ocrLangs = ocrError = null;
  try {
    ocrLangs = await Call.ByName("main.App.OCRLanguages", settings.ocr.tesseract_path);
  } catch (err) {
    ocrError = describeError(err, "error.ocr_list_failed");
  }
  render();
}

async function testKey() {
  const btn = $("api-key-test");
  btn.disabled = true;
  btn.textContent = t("settings.testing");
  try {
    const u = await Call.ByName("main.App.TestDeepL", $("api-key").value, settings.deepl.server);
    const count = formatInt(u.character_count);
    hint("api-key-status", u.character_limit >= UNLIMITED || !u.character_limit
      ? t("settings.test_ok_unlimited", { count })
      : t("settings.test_ok", { count, limit: formatInt(u.character_limit) }), "ok");
  } catch (err) {
    const { message } = describeError(err, "error.deepl_test_failed");
    hint("api-key-status", message, "error");
  } finally {
    btn.disabled = false;
    btn.textContent = t("settings.test");
  }
}

// ---- Shortcut recorder ------------------------------------------------

// While recording, the global shortcut is released (SuspendHotkey), so
// that pressing the current one reaches this page. Letters come from
// e.key, the active layout's (as internal/hotkey matches them: bépo's T is
// not where QWERTY's is); digits, F-keys and Space from e.code.
let rec = null; // {timer, superDown, sawModifier}

const MODIFIER_KEYS = new Set(["Shift", "Control", "Alt", "AltGraph", "Meta", "OS", "Super", "Hyper"]);
const SUPER_KEYS = new Set(["Meta", "OS", "Super", "Hyper"]);
const NOTHING_TIMEOUT = 5000;

function renderHotkey() {
  const btn = $("hotkey");
  btn.classList.toggle("recording", !!rec);
  if (rec) {
    btn.textContent = t("settings.hotkey_recording");
  } else {
    btn.textContent = ui.hotkey || t("settings.hotkey_none");
    btn.title = t("settings.hotkey_change");
  }
  $("hotkey-default").disabled = !!rec || ui.hotkey === ui.defaultHotkey;
  $("hotkey-off").disabled = !!rec || !ui.hotkey;
  const st = ui.hotkeyStatus;
  if (!rec && st && !st.ok && ui.hotkey) {
    hint("hotkey-hint", t(`error.${st.code}`, { hotkey: ui.hotkey }), "error");
  } else if (!rec && $("hotkey-hint").classList.contains("error") && st?.ok) {
    hint("hotkey-hint", "");
  }
}

function superHeld(e) {
  return e.metaKey || ["Meta", "OS", "Super", "Hyper"].some((m) => e.getModifierState(m)) || !!rec?.superDown;
}

function armNothingTimer() {
  clearTimeout(rec.timer);
  rec.timer = setTimeout(() => rec && hint("hotkey-hint", t("settings.hotkey_nothing")), NOTHING_TIMEOUT);
}

async function startRecording() {
  if (rec) return;
  rec = { timer: 0, superDown: false, sawModifier: false };
  await Call.ByName("main.App.SuspendHotkey");
  hint("hotkey-hint", "");
  armNothingTimer();
  renderHotkey();
  $("hotkey").focus();
}

async function stopRecording({ resume = true } = {}) {
  if (!rec) return;
  clearTimeout(rec.timer);
  rec = null;
  if (resume) await Call.ByName("main.App.ResumeHotkey");
  renderHotkey();
}

async function setHotkey(accel) {
  await stopRecording({ resume: false });
  try {
    ui = setUI(await Call.ByName("main.App.SetHotkey", accel));
    hint("hotkey-hint", accel ? t("settings.hotkey_saved", { hotkey: ui.hotkey }) : t("settings.hotkey_disabled"), "ok");
  } catch (err) {
    const { code, message } = describeError(err, "error.hotkey_unavailable");
    ui = setUI(await Call.ByName("main.App.UI"));
    // The message names the refused shortcut, not the one kept.
    const known = code?.startsWith("hotkey_") && ui.messages[`error.${code}`] !== undefined;
    hint("hotkey-hint", known ? t(`error.${code}`, { hotkey: accel }) : message, "error");
  }
  renderHotkey();
}

// The key of a keydown as internal/hotkey spells it, or "" if unsupported.
function keyName(e) {
  if (/^[a-z]$/i.test(e.key)) return e.key.toUpperCase();
  let m = /^Digit(\d)$/.exec(e.code);
  if (m) return m[1];
  m = /^F(\d{1,2})$/.exec(e.key) || /^F(\d{1,2})$/.exec(e.code);
  if (m && +m[1] >= 1 && +m[1] <= 24) return `F${m[1]}`;
  if (e.code === "Space") return "Space";
  return "";
}

function onRecordKeyDown(e) {
  e.preventDefault();
  e.stopPropagation();
  // To check what WebKitGTK reports for Super (web inspector, dev build).
  console.debug("hotkey keydown", {
    key: e.key, code: e.code, meta: e.metaKey, ctrl: e.ctrlKey, alt: e.altKey, shift: e.shiftKey,
    stateMeta: e.getModifierState("Meta"), stateOS: e.getModifierState("OS"), stateSuper: e.getModifierState("Super"),
  });
  if (e.repeat) return;
  if (e.key === "Escape" && !e.ctrlKey && !e.altKey && !e.shiftKey && !superHeld(e)) {
    hint("hotkey-hint", "");
    stopRecording();
    return;
  }
  armNothingTimer();
  if (MODIFIER_KEYS.has(e.key) || /^(Meta|OS|Super)(Left|Right)$/.test(e.code)) {
    rec.sawModifier = true;
    if (SUPER_KEYS.has(e.key) || /^(Meta|OS|Super)/.test(e.code)) rec.superDown = true;
    hint("hotkey-hint", "");
    return;
  }
  const mods = [];
  if (e.ctrlKey) mods.push("Ctrl");
  if (e.altKey) mods.push("Alt");
  if (superHeld(e)) mods.push("Super");
  if (e.shiftKey) mods.push("Shift");
  if (mods.length === 0) {
    hint("hotkey-hint", t("settings.hotkey_needs_modifier"));
    return;
  }
  const key = keyName(e);
  if (!key) {
    hint("hotkey-hint", t("settings.hotkey_unsupported_key"));
    return;
  }
  setHotkey([...mods, key].join("+"));
}

function onRecordKeyUp(e) {
  if (SUPER_KEYS.has(e.key) || /^(Meta|OS|Super)/.test(e.code)) rec.superDown = false;
  // Modifiers pressed and released with no key in between: the key went to
  // the window manager (xfwm4 keeps some Super combinations).
  const held = e.ctrlKey || e.altKey || e.shiftKey || superHeld(e);
  if (rec.sawModifier && !held) hint("hotkey-hint", t("settings.hotkey_nothing"));
}

// ---- Events -----------------------------------------------------------

function on(id, event, fn) {
  $(id).addEventListener(event, fn);
}

on("api-key", "change", async (e) => {
  hint("api-key-status", t("settings.api_key_hint"));
  await save((s) => (s.deepl.api_key = e.target.value));
  loadDeepL();
});
on("api-key-toggle", "click", () => {
  const input = $("api-key");
  const show = input.type === "password";
  input.type = show ? "text" : "password";
  const btn = $("api-key-toggle");
  btn.dataset.i18nTitle = show ? "settings.api_key_hide" : "settings.api_key_show";
  applyI18n(btn.parentElement);
});
on("api-key-test", "click", testKey);
on("source-lang", "change", (e) => save((s) => {
  s.deepl.source_lang = e.target.value;
  keepGlossary(s);
}));
on("target-lang", "change", (e) => save((s) => {
  s.deepl.target_lang = e.target.value;
  keepGlossary(s);
}));
on("formality", "change", (e) => save((s) => (s.deepl.formality = e.target.value)));
on("glossary", "change", (e) => save((s) => (s.deepl.glossary_id = e.target.value)));
on("server", "change", async (e) => {
  await save((s) => (s.deepl.server = e.target.value));
  loadDeepL();
});
on("ocr-lang", "change", (e) => save((s) => (s.ocr.lang = e.target.value)));
on("ocr-mode", "change", (e) => save((s) => (s.ocr.mode = e.target.value)));
on("tesseract-path", "change", async (e) => {
  await save((s) => (s.ocr.tesseract_path = e.target.value));
  loadOCR();
});
on("always-on-top", "change", (e) => save((s) => (s.window.always_on_top = e.target.checked)));
on("hide-on-capture", "change", (e) => save((s) => (s.window.hide_on_capture = e.target.value)));
on("ui-language", "change", (e) => save((s) => (s.language = e.target.value)));

on("hotkey", "click", startRecording);
on("hotkey-default", "click", () => setHotkey(ui.defaultHotkey));
on("hotkey-off", "click", () => setHotkey(""));

document.addEventListener("keydown", (e) => {
  if (rec) onRecordKeyDown(e);
  else if (e.key === "Escape" && !e.target.matches("select")) Window.Close();
}, true);
document.addEventListener("keyup", (e) => rec && onRecordKeyUp(e), true);
// Leaving the window while recording: give the old shortcut back. (Go does
// it too when the window is closed.)
window.addEventListener("blur", () => rec && stopRecording());

Events.On("transpane:ui", (ev) => {
  ui = setUI(ev.data);
  render();
});
Events.On("transpane:hotkey", (ev) => {
  if (!ui) return;
  ui.hotkeyStatus = ev.data;
  renderHotkey();
});

ui = setUI(await Call.ByName("main.App.UI"));
settings = await Call.ByName("main.App.Settings");
render();
loadDeepL();
loadOCR();
