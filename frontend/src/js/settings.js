// Settings shell + official settings pages.
import { store, updateSettings } from "./state.js";
import { on, navigate } from "./router.js";
import { t, languageOptions, LOCALES, normalizeLang } from "./i18n.js";

function $(id) {
  return document.getElementById(id);
}
function escapeHtml(s) {
  return String(s ?? "").replace(
    /[&<>"']/g,
    (c) =>
      ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[
        c
      ],
  );
}

let settingsSearchValue = "";
let lastPluginTab = "plugins";
let shortcutSearchValue = "";
let archivedSearchValue = "";
let providerEditor = null;

const PROTOCOL_OPTIONS = [
  { value: "openai_chat", label: "OpenAI Chat Completions" },
  { value: "openai_responses", label: "OpenAI Responses" },
  { value: "anthropic", label: "Anthropic Messages" },
  { value: "ollama", label: "Ollama" },
];

const PROTOCOL_HINTS = {
  openai_chat: "POST {base}/chat/completions",
  openai_responses: "POST {base}/responses",
  anthropic: "POST {base}/v1/messages",
  ollama: "POST {base}/api/chat",
};

function sectionsDef() {
  return [
    {
      id: "personal",
      labelKey: "settings.group.personal",
      children: [
        { id: "general", labelKey: "settings.general", icon: "general" },
        { id: "language", labelKey: "settings.language", icon: "language" },
        {
          id: "appearance",
          labelKey: "settings.appearance",
          icon: "appearance",
        },
        { id: "voice", labelKey: "settings.voice", icon: "voice" },
        {
          id: "configuration",
          labelKey: "settings.configuration",
          icon: "configuration",
        },
        {
          id: "personalization",
          labelKey: "settings.personalization",
          icon: "personalization",
        },
        { id: "pets", labelKey: "settings.pets", icon: "pets" },
        { id: "shortcuts", labelKey: "settings.shortcuts", icon: "shortcuts" },
        { id: "account", labelKey: "settings.account", icon: "account" },
      ],
    },
    {
      id: "integrations",
      labelKey: "settings.group.integrations",
      children: [
        { id: "plugins", labelKey: "settings.plugins", icon: "plugins" },
        { id: "browser", labelKey: "settings.browser", icon: "browser" },
        { id: "computer-use", labelKey: "settings.computer", icon: "computer" },
      ],
    },
    {
      id: "coding",
      labelKey: "settings.group.coding",
      children: [
        { id: "hooks", labelKey: "settings.hooks", icon: "hooks" },
        {
          id: "connections",
          labelKey: "settings.connections",
          icon: "connections",
        },
        { id: "git", labelKey: "settings.git", icon: "git" },
        {
          id: "environments",
          labelKey: "settings.environments",
          icon: "environments",
        },
        { id: "worktrees", labelKey: "settings.worktrees", icon: "worktrees" },
      ],
    },
    {
      id: "archived",
      labelKey: "settings.group.archived",
      children: [
        {
          id: "archived-tasks",
          labelKey: "settings.archived",
          icon: "archived",
        },
      ],
    },
  ];
}

function pageLabel(id) {
  for (const g of sectionsDef()) {
    for (const c of g.children) {
      if (c.id === id) return t(c.labelKey);
    }
  }
  return id;
}

function iconSvg(name) {
  const ico = {
    general: `<path d="M9 4v10M4 9h10"/><circle cx="9" cy="9" r="6"/>`,
    appearance: `<circle cx="9" cy="9" r="6"/><path d="M9 3a6 6 0 0 1 0 12V3Z"/>`,
    voice: `<path d="M9 3v6M6 8v1a3 3 0 0 0 6 0V8M9 12v3M6.5 15h5"/>`,
    configuration: `<path d="M4 4h10v3H4zM4 11h10v3H4z"/>`,
    personalization: `<path d="M9 3l1.4 4.2L15 9l-4.6 1.8L9 15l-1.4-4.2L3 9l4.6-1.8Z"/>`,
    pets: `<path d="M6 10a3 3 0 0 0 6 0"/><circle cx="6.5" cy="6.5" r="1"/><circle cx="11.5" cy="6.5" r="1"/>`,
    shortcuts: `<path d="M4 5h10M4 9h10M4 13h10"/>`,
    account: `<circle cx="9" cy="7" r="2.5"/><path d="M4.5 15c.7-2.2 2.4-3.5 4.5-3.5s3.8 1.3 4.5 3.5"/>`,
    plugins: `<path d="M9 2v4M9 12v4M2 9h4M12 9h4M4.5 4.5l2.8 2.8M10.7 10.7l2.8 2.8M13.5 4.5l-2.8 2.8M7.3 10.7l-2.8 2.8"/>`,
    browser: `<circle cx="9" cy="9" r="6"/><path d="M3 9h12M9 3c2 1.8 2 10.2 0 12M9 3c-2 1.8-2 10.2 0 12"/>`,
    computer: `<path d="M3 4h12v9H3zM7 16h4"/>`,
    hooks: `<path d="M8 4a3 3 0 0 0 0 6h2a3 3 0 0 1 0 6M8 10v6"/>`,
    connections: `<circle cx="5" cy="6" r="2.5"/><circle cx="13" cy="12" r="2.5"/><path d="M7.2 7.2 10.8 10.8"/>`,
    git: `<path d="M9 3v12M6 6l3-3 3 3M6 12l3 3 3-3"/>`,
    environments: `<path d="M3 6h12M3 10h12M3 14h12"/>`,
    worktrees: `<path d="M4 4h10M4 9h10M4 14h10"/><path d="M6 4v10"/>`,
    archived: `<path d="M3 5h12v2H3zM4 7h10v8H4zM7 11h4"/>`,
    language: `<path d="M3 5h12M9 5v10M6 15h6M5 8.5h8"/><path d="M12.5 11.5c1.2 0 2.2.9 2.2 2s-1 2-2.2 2c-.7 0-1.3-.3-1.7-.8"/>`,
  };
  return `<svg viewBox="0 0 18 18" aria-hidden="true">${ico[name] || ""}</svg>`;
}

function renderSettingsShell() {
  const app = $("app");
  if ($("view-settings")) return;
  app.insertAdjacentHTML(
    "beforeend",
    `
    <section class="view view-settings" id="view-settings" hidden>
      <aside class="settings-sidebar">
        <div class="settings-sidebar-head">
          <button class="settings-back" id="settings-back" type="button">${escapeHtml(t("settings.back"))}</button>
          <label class="settings-search">
            <svg viewBox="0 0 18 18"><circle cx="7.7" cy="7.7" r="4.45"/><path d="m11 11 3.45 3.45"/></svg>
            <input id="settings-search-input" placeholder="${escapeHtml(t("settings.search"))}" />
          </label>
        </div>
        <div class="settings-links" id="settings-links"></div>
      </aside>
      <div class="settings-main" id="settings-main"></div>
    </section>`,
  );
  $("settings-back")?.addEventListener("click", () => navigate("home"));
  $("settings-search-input")?.addEventListener("input", (e) => {
    settingsSearchValue = e.target.value;
    filterSettings(settingsSearchValue);
  });
  relabelSettingsSidebar();
}

function groupShellHtml(g) {
  return `<div class="settings-group" data-group="${escapeHtml(g.id)}">
    <div class="settings-group-label">${escapeHtml(t(g.labelKey))}</div>
    ${g.children
      .map(
        (c) => `<button class="settings-link" data-link="${c.id}" type="button">
      <span class="ico">${iconSvg(c.icon)}</span>
      <span>${escapeHtml(t(c.labelKey))}</span>
      <span class="chev">${c.external ? "->" : ">"}</span>
    </button>`,
      )
      .join("")}
  </div>`;
}

function relabelSettingsSidebar() {
  const links = $("settings-links");
  if (!links) return;
  links.innerHTML = sectionsDef().map(groupShellHtml).join("");
  links.querySelectorAll(".settings-link").forEach((el) => {
    el.addEventListener("click", () => {
      openSettingsPage(el.dataset.link).catch((e) => console.error(e));
    });
  });
  const active = store._settingsPage || "general";
  links.querySelectorAll(".settings-link").forEach((el) => {
    el.classList.toggle("is-active", el.dataset.link === active);
  });
  const back = $("settings-back");
  if (back) back.textContent = t("settings.back");
  const search = $("settings-search-input");
  if (search) search.placeholder = t("settings.search");
  if (settingsSearchValue) filterSettings(settingsSearchValue);
}

function filterSettings(q) {
  const needle = q.trim().toLowerCase();
  document.querySelectorAll(".settings-link").forEach((el) => {
    const label = el.textContent.toLowerCase();
    el.style.display = needle === "" || label.includes(needle) ? "" : "none";
  });
  document.querySelectorAll(".settings-group").forEach((group) => {
    const visible = Array.from(group.querySelectorAll(".settings-link")).some(
      (el) => el.style.display !== "none",
    );
    group.style.display = visible ? "" : "none";
  });
}

export async function mountSettings() {
  if (!$("view-settings")) renderSettingsShell();
  on("settings", (subpage) => {
    document
      .querySelectorAll("#main > .view")
      .forEach((v) => (v.hidden = true));
    $("view-settings").hidden = false;
    openSettingsPage(subpage || "general");
  });
  document.addEventListener("codex:language-applied", () => {
    relabelSettingsSidebar();
    const page = store._settingsPage || "general";
    openSettingsPage(page).catch((e) => console.error(e));
  });
}

async function openSettingsPage(id) {
  store._settingsPage = id;
  document.querySelectorAll(".settings-link").forEach((el) => {
    el.classList.toggle("is-active", el.dataset.link === id);
  });
  const root = $("settings-main");
  root.innerHTML = `<div class="settings-content" id="settings-content"></div>`;
  const content = $("settings-content");
  await loadPageRuntimeState(id);
  const render = RENDERERS[id] || renderGeneral;
  render(content);
  if (settingsSearchValue) filterSettings(settingsSearchValue);
}

async function loadPageRuntimeState(id) {
  try {
    if (id === "browser")
      store.browserStatus = await api()?.GetBrowserStatus?.();
    if (id === "computer-use")
      store.computerUseStatus = await api()?.GetComputerUseStatus?.();
    if (id === "git") store.gitStatus = await api()?.GetGitStatus?.();
    if (id === "configuration" && !(store.dependencies || []).length)
      store.dependencies = (await api()?.ListDependencyChecks?.()) || [];
    if (id === "hooks")
      store.hooks = (await api()?.ListHooks?.()) || store.hooks || [];
    if (id === "plugins")
      store.mcpServers =
        (await api()?.ListMCPServers?.()) || store.mcpServers || [];
    if (id === "account")
      store.providers =
        (await api()?.ListProviders?.()) || store.providers || [];
    if (id === "voice")
      store.audioDevices = (await api()?.ListAudioInputDevices?.()) || [
        t("common.default"),
      ];
    if (id === "personalization")
      store.memory = (await api()?.ListMemoryItems?.()) || store.memory || [];
  } catch (e) {
    console.error(e);
  }
}

function pref(section, fallback = {}) {
  store.preferences[section] = {
    ...fallback,
    ...(store.preferences[section] || {}),
  };
  return store.preferences[section];
}

function pageHead(title, desc = "", compact = false) {
  return `<div class="settings-page-head ${compact ? "compact" : ""}"><h1>${escapeHtml(title)}</h1>${desc ? `<p>${desc}</p>` : ""}</div>`;
}

function block(title, rows, extra = "") {
  return `<section class="settings-block">${title ? `<div class="settings-section-heading"><h2>${escapeHtml(title)}</h2>${extra}</div>` : ""}<div class="settings-card">${rows.join("")}</div></section>`;
}

function blockCustom(title, html, extra = "") {
  return `<section class="settings-block">${title ? `<div class="settings-section-heading"><h2>${escapeHtml(title)}</h2>${extra}</div>` : ""}${html}</section>`;
}

function row(label, desc, control, cls = "") {
  return `<div class="settings-row ${cls}"><div class="settings-row-text"><div class="settings-row-label">${escapeHtml(label)}</div>${desc ? `<div class="settings-row-desc">${escapeHtml(desc)}</div>` : ""}</div><div class="settings-row-control">${control}</div></div>`;
}

function button(label, action, kind = "") {
  return `<button class="settings-button ${kind}" type="button" data-action="${action}">${escapeHtml(label)}</button>`;
}

function inputEl(name, value, placeholder = "") {
  return `<input type="text" class="settings-input" data-input="${name}" value="${escapeHtml(value)}" placeholder="${escapeHtml(placeholder)}" />`;
}

function numberEl(name, value, min, max) {
  return `<input type="number" class="settings-input" data-input="${name}" value="${escapeHtml(String(value))}" min="${min}" max="${max}" />`;
}

function selectEl(name, value, options, cls = "") {
  const opts = options
    .map(
      (o) =>
        `<option value="${escapeHtml(o.value)}" ${o.value === value ? "selected" : ""}>${escapeHtml(o.label)}</option>`,
    )
    .join("");
  return `<select class="settings-select ${cls}" data-select="${name}">${opts}</select>`;
}

function switchEl(name, on) {
  return `<label class="settings-switch"><input type="checkbox" data-switch="${name}" ${on ? "checked" : ""} /><span></span></label>`;
}

function rangeEl(name, value, min, max) {
  return `<div class="settings-range"><input type="range" data-range="${name}" min="${min}" max="${max}" value="${value}" /><span class="range-value">${value}</span></div>`;
}

function segmented(name, value, options) {
  const btns = options
    .map(
      (o) =>
        `<button type="button" class="${o.value === value ? "is-active" : ""}" data-value="${escapeHtml(o.value)}">${escapeHtml(o.label)}</button>`,
    )
    .join("");
  return `<div class="settings-segmented" data-segmented="${name}">${btns}</div>`;
}

function api() {
  return window.go?.main?.App;
}

function requireApi(method) {
  const app = api();
  if (!app || typeof app[method] !== "function") {
    throw new Error(`${method} is unavailable. Rebuild the app bindings.`);
  }
  return app[method].bind(app);
}

async function callAction(label, fn) {
  if (typeof fn !== "function") throw new Error("Backend action unavailable.");
  const result = await fn();
  toast(label);
  return result;
}

function toast(message) {
  const el = document.createElement("div");
  el.className = "toast";
  el.textContent = message;
  document.body.appendChild(el);
  setTimeout(() => el.remove(), 2500);
}

function wireInputs(root, save) {
  root.querySelectorAll("[data-switch]").forEach((el) =>
    el.addEventListener("change", async () => {
      if (el.dataset.switch === "mcpServer") {
        await callAction(
          el.checked ? t("toast.mcpEnabled") : t("toast.mcpDisabled"),
          () => requireApi("SetMCPServerEnabled").then((fn) => fn(el.checked)),
        );
        await refreshStore();
        return;
      }
      save({ [el.dataset.switch]: el.checked });
    }),
  );
  root
    .querySelectorAll("[data-select]")
    .forEach((el) =>
      el.addEventListener("change", () =>
        save({ [el.dataset.select]: el.value }),
      ),
    );
  root.querySelectorAll("[data-input]").forEach((el) =>
    el.addEventListener("change", () =>
      save({
        [el.dataset.input]: el.type === "number" ? Number(el.value) : el.value,
      }),
    ),
  );
  root.querySelectorAll("[data-range]").forEach((el) => {
    el.addEventListener("input", () => {
      const v = el.parentElement?.querySelector(".range-value");
      if (v) v.textContent = el.value;
    });
    el.addEventListener("change", () =>
      save({ [el.dataset.range]: Number(el.value) }),
    );
  });
  root.querySelectorAll("[data-segmented]").forEach((group) => {
    group.querySelectorAll("button").forEach((btn) =>
      btn.addEventListener("click", () => {
        group
          .querySelectorAll("button")
          .forEach((b) => b.classList.toggle("is-active", b === btn));
        save({ [group.dataset.segmented]: btn.dataset.value });
      }),
    );
  });
}

async function savePreferences(section, patch) {
  store.preferences[section] = {
    ...(store.preferences[section] || {}),
    ...patch,
  };
  const app = api();
  if (app?.SavePreferences) {
    await callAction(t("toast.saved"), () =>
      app.SavePreferences(store.preferences),
    );
  }
  emitPreferencesEffects(section, patch);
}

async function saveSettings(patch) {
  updateSettings(patch);
  const app = api();
  if (app?.SaveSettings) {
    await callAction(t("toast.saved"), () => app.SaveSettings(store.settings));
  }
  emitSettingsEffects(patch);
}

async function refreshStore() {
  if (store.onRefresh) await store.onRefresh();
}

function openExternal(path) {
  window.runtime?.BrowserOpenURL?.(path);
}

function emitSettingsEffects(patch) {
  if (patch.language)
    document.dispatchEvent(new CustomEvent("codex:language-applied"));
  if (patch.theme) applyTheme();
}

function emitPreferencesEffects(section, patch) {
  if (
    section === "appearance" &&
    (patch.theme || patch.uiFontSize || patch.codeFontSize)
  ) {
    document.dispatchEvent(new CustomEvent("codex:appearance-applied"));
  }
  if (section === "voice" && patch.dictionary) {
    document.dispatchEvent(new CustomEvent("codex:voice-dictionary-changed"));
  }
}

function applyTheme() {
  document.documentElement.classList.toggle(
    "theme-dark",
    store.settings.theme === "dark",
  );
  document.documentElement.classList.toggle(
    "theme-light",
    store.settings.theme === "light",
  );
}

const RENDERERS = {
  general: renderGeneral,
  language: renderLanguage,
  account: renderAccount,
  appearance: renderAppearance,
  voice: renderVoice,
  configuration: renderConfiguration,
  personalization: renderPersonalization,
  pets: renderPets,
  shortcuts: renderShortcuts,
  plugins: renderPlugins,
  browser: renderBrowser,
  "computer-use": renderComputerUse,
  hooks: renderHooks,
  connections: renderConnections,
  git: renderGit,
  environments: renderEnvironments,
  worktrees: renderWorktrees,
  "archived-tasks": renderArchived,
};

function renderGeneral(root) {
  const s = store.settings;
  root.innerHTML = `
    ${pageHead(t("general.title"))}
    ${block(t("general.mcp"), [
      row(
        t("general.mcp"),
        t("general.mcpDesc"),
        switchEl("mcpServer", !!s.mcpServer),
      ),
      row(
        t("general.mcpPort"),
        t("general.mcpPortDesc"),
        numberEl("mcpServerPort", s.mcpServerPort || 1455, 1, 65535),
      ),
    ])}
    ${block(t("general.appBehavior"), [
      row(
        t("general.fileOpen"),
        t("general.fileOpenDesc"),
        selectEl(
          "fileOpenDestination",
          s.fileOpenDestination || "editor",
          [
            { value: "editor", label: t("label.editor") },
            { value: "current-window", label: t("label.currentWindow") },
            { value: "new-window", label: t("label.newWindow") },
          ],
          "wide",
        ),
      ),
      row(
        t("general.terminalShell"),
        t("general.terminalShellDesc"),
        selectEl(
          "terminalShell",
          s.terminalShell || s.shell || "powershell",
          [
            { value: "powershell", label: t("label.powershell") },
            { value: "cmd", label: t("label.cmd") },
            { value: "bash", label: t("label.bash") },
          ],
          "wide",
        ),
      ),
      row(
        t("general.language"),
        t("general.languageDesc"),
        selectEl(
          "language",
          normalizeLang(s.language || "en"),
          languageOptions(),
          "wide",
        ),
      ),
      row(
        t("general.bottomPanel"),
        t("general.bottomPanelDesc"),
        switchEl("bottomPanel", s.bottomPanel !== false),
      ),
      row(
        t("general.import"),
        t("general.importDesc"),
        button(t("action.import"), "import-settings"),
      ),
      row(
        t("general.export"),
        t("general.exportDesc"),
        button(t("action.export"), "export-settings"),
      ),
      row(
        t("general.licenses"),
        t("general.licensesDesc"),
        button(t("action.view"), "licenses"),
      ),
      row(
        t("general.testNotify"),
        t("general.testNotifyDesc"),
        button(t("action.send"), "test-notification"),
      ),
    ])}
    ${block(t("general.followUp"), [
      row(
        t("general.followUpMode"),
        t("general.followUpModeDesc"),
        segmented("followUpMode", s.followUpMode || "ask", [
          { value: "ask", label: t("label.ask") },
          { value: "auto", label: t("label.auto") },
          { value: "off", label: t("label.off") },
        ]),
      ),
      row(
        t("general.suggested"),
        t("general.suggestedDesc"),
        switchEl("suggestedPrompts", s.suggestedPrompts !== false),
      ),
    ])}
    ${block(t("general.notifications"), [
      row(
        t("general.taskUpdates"),
        t("general.taskUpdatesDesc"),
        switchEl("notifyTaskUpdates", s.notifyTaskUpdates !== false),
      ),
      row(
        t("general.scheduledRuns"),
        t("general.scheduledRunsDesc"),
        switchEl("notifyScheduled", s.notifyScheduled !== false),
      ),
    ])}`;
  wireInputs(root, saveSettings);
  root
    .querySelector("[data-action='import-settings']")
    ?.addEventListener("click", async () => {
      const snap = await callAction(t("toast.imported"), () =>
        requireApi("ImportSettingsFromFile").then((fn) => fn()),
      );
      if (snap) await refreshStore();
    });
  root
    .querySelector("[data-action='export-settings']")
    ?.addEventListener("click", () => {
      callAction(t("toast.exported"), () =>
        requireApi("ExportSettingsToFile").then((fn) => fn()),
      );
    });
  root
    .querySelector("[data-action='licenses']")
    ?.addEventListener("click", () => openExternal("assets/LICENSES.md"));
  root
    .querySelector("[data-action='test-notification']")
    ?.addEventListener("click", () => {
      callAction(t("toast.notified"), () =>
        requireApi("SendTestNotification").then((fn) => fn()),
      );
    });
}

function renderLanguage(root) {
  const opts = languageOptions()
    .map(
      (o) =>
        `<label class="language-option"><input type="radio" name="language" value="${escapeHtml(o.value)}" ${normalizeLang(store.settings.language || "en") === o.value ? "checked" : ""} /><span>${escapeHtml(o.label)}</span></label>`,
    )
    .join("");
  root.innerHTML = `
    ${pageHead(t("language.title"))}
    ${block(t("language.select"), [`<div class="language-list">${opts}</div>`])}`;
  root.querySelectorAll("input[name='language']").forEach((el) =>
    el.addEventListener("change", () => {
      saveSettings({ language: el.value });
    }),
  );
}

function renderAppearance(root) {
  const a = pref("appearance", {});
  const themeOptions = () => {
    const themes = [
      { id: "light", label: t("appearance.light"), cls: "light" },
      { id: "dark", label: t("appearance.dark"), cls: "dark" },
      { id: "system", label: t("appearance.system"), cls: "system" },
    ];
    const current = a.theme || "system";
    return `<div class="theme-options">${themes.map((t) => `<button class="theme-option ${current === t.id ? "is-active" : ""}" data-theme="${t.id}" type="button"><div class="theme-option-preview ${t.cls}"></div><div>${escapeHtml(t.label)}</div></button>`).join("")}</div>`;
  };
  const sidebarStyleOptions = () => {
    const styles = [
      { id: "default", label: t("appearance.styleDefault") },
      { id: "classic", label: t("appearance.styleClassic") },
    ];
    const current = a.sidebarStyle || "default";
    return `<div class="sidebar-style-options">${styles.map((s) => `<button class="sidebar-style-option ${current === s.id ? "is-active" : ""}" data-sidebar-style="${s.id}" type="button"><div class="sidebar-style-preview style-${s.id}"></div><span>${escapeHtml(s.label)}</span></button>`).join("")}</div>`;
  };
  const diffPreview = `<div class="diff-preview"><div class="diff-pane"><div class="diff-line del"><span class="line-no">1</span><code>function greeting() {</code></div><div class="diff-line del"><span class="line-no">2</span><code>  return "hello"</code></div></div><div class="diff-pane"><div class="diff-line add"><span class="line-no">1</span><code>function greeting() {</code></div><div class="diff-line add"><span class="line-no">2</span><code>  return "hi"</code></div></div></div>`;
  root.innerHTML = `
    ${pageHead(t("appearance.title"))}
    ${block(t("appearance.theme"), [themeOptions()])}
    ${block(t("appearance.sidebarStyle"), [`<p class="sidebar-style-hint">${escapeHtml(t("appearance.sidebarStyleHint"))}</p>`, sidebarStyleOptions()])}
    ${block(t("appearance.colors"), [
      row(
        t("appearance.accent"),
        t("appearance.accentDesc"),
        `<div class="color-field ${a.theme === "dark" ? "dark" : "light"}>${escapeHtml(a.accent || "blue")}</div>`,
      ),
    ])}
    ${block(t("appearance.diffPreview"), [diffPreview])}
    ${block(t("appearance.prefs"), [
      row(
        t("appearance.pointer"),
        t("appearance.pointerDesc"),
        switchEl("pointerCursors", a.pointerCursors !== false),
      ),
      row(
        t("appearance.reduceMotion"),
        t("appearance.reduceMotionDesc"),
        switchEl("reduceMotion", !!a.reduceMotion),
      ),
      row(
        t("appearance.uiFontSize"),
        t("appearance.uiFontSizeDesc"),
        rangeEl("uiFontSize", a.uiFontSize || 15, 12, 18),
      ),
      row(
        t("appearance.codeFontSize"),
        t("appearance.codeFontSizeDesc"),
        rangeEl("codeFontSize", a.codeFontSize || 13, 10, 16),
      ),
      row(
        t("appearance.diffMarkers"),
        t("appearance.diffMarkersDesc"),
        switchEl("diffMarkers", a.diffMarkers !== false),
      ),
    ])}`;
  root.querySelectorAll("[data-theme]").forEach((btn) =>
    btn.addEventListener("click", async () => {
      root
        .querySelectorAll("[data-theme]")
        .forEach((b) => b.classList.toggle("is-active", b === btn));
      await savePreferences("appearance", { theme: btn.dataset.theme });
      updateSettings({ theme: btn.dataset.theme });
      applyTheme();
    }),
  );
  root.querySelectorAll("[data-sidebar-style]").forEach((btn) =>
    btn.addEventListener("click", async () => {
      root
        .querySelectorAll("[data-sidebar-style]")
        .forEach((b) => b.classList.toggle("is-active", b === btn));
      await savePreferences("appearance", {
        sidebarStyle: btn.dataset.sidebarStyle,
      });
    }),
  );
  wireInputs(root, (patch) => savePreferences("appearance", patch));
}

function renderVoice(root) {
  const v = pref("voice", {});
  root.innerHTML = `
    ${pageHead(t("voice.title"))}
    ${block(t("voice.input"), [
      row(
        t("voice.microphone"),
        t("voice.microphoneDesc"),
        selectEl(
          "microphone",
          v.microphone || t("common.default"),
          (store.audioDevices || [t("common.default")]).map((d) => ({
            value: d,
            label: d,
          })),
          "wide",
        ),
      ),
      row(
        t("voice.hotkey"),
        t("voice.hotkeyDesc"),
        inputEl("hotkey", v.hotkey || "Ctrl+Shift+Space"),
      ),
      row(
        t("voice.keepBar"),
        t("voice.keepBarDesc"),
        switchEl("keepBar", v.keepBar !== false),
      ),
      row(t("voice.tts"), t("voice.ttsDesc"), switchEl("tts", !!v.tts)),
      row(
        t("voice.dictionary"),
        t("voice.dictionaryDesc"),
        `<textarea class="settings-input" data-input="dictionary" rows="4">${escapeHtml(v.dictionary || "")}</textarea>`,
      ),
    ])}`;
  wireInputs(root, (patch) => savePreferences("voice", patch));
}

function renderAccount(root) {
  const providers = store.providers || [];
  const active = providers.find(
    (p) => p.id === store.settings.activeProviderId,
  );
  const rows = providers
    .map((p) => providerRow(p, active?.id === p.id))
    .join("");
  root.innerHTML = `
    ${pageHead(t("account.title"))}
    ${block(t("account.activeProvider"), [
      `
      <div class="provider-active">${active ? escapeHtml(active.name + " (" + active.protocol + ")") : escapeHtml(t("account.none"))}</div>
      ${selectEl("activeProviderId", active?.id || "", providers.map((p) => ({ value: p.id, label: `${p.name}${p.hasApiKey ? " ? key" : ""}` })).concat([{ value: "", label: t("account.none") }]), "wide")}
    `,
    ])}
    ${block(t("account.providers"), [
      `
      <div class="provider-list">${rows || `<div class="settings-card site-empty">${escapeHtml(t("account.noProviders"))}</div>`}</div>
      ${button(t("account.addProvider"), "add-provider", "primary")}
    `,
    ])}`;
  wireInputs(root, (patch) => {
    if (patch.activeProviderId !== undefined) {
      updateSettings({ activeProviderId: patch.activeProviderId || "" });
      api()?.SaveSettings?.(store.settings);
    }
  });
  root
    .querySelector("[data-action='add-provider']")
    ?.addEventListener("click", () => openProviderEditor(root));
  root
    .querySelectorAll("[data-edit-provider]")
    .forEach((btn) =>
      btn.addEventListener("click", () =>
        openProviderEditor(root, btn.dataset.editProvider),
      ),
    );
  root.querySelectorAll("[data-delete-provider]").forEach((btn) =>
    btn.addEventListener("click", async () => {
      if (!confirm(t("account.deleteConfirm"))) return;
      await callAction(t("account.deleted"), () =>
        requireApi("DeleteProvider").then((fn) =>
          fn(btn.dataset.deleteProvider),
        ),
      );
      await refreshStore();
      renderAccount(root);
    }),
  );
  root.querySelectorAll("[data-set-active]").forEach((btn) =>
    btn.addEventListener("click", async () => {
      updateSettings({ activeProviderId: btn.dataset.setActive });
      await api()?.SaveSettings?.(store.settings);
      await refreshStore();
      renderAccount(root);
    }),
  );
}

function providerRow(p, isActive) {
  const models = (p.models || []).slice(0, 3).join(", ");
  return `
    <div class="provider-row ${isActive ? "is-active" : ""}">
      <div class="plugin-icon">${escapeHtml((p.name || "P").slice(0, 1).toUpperCase())}</div>
      <div class="provider-row-meta">
        <div class="provider-row-name">${escapeHtml(p.name)}${isActive ? `<span class="provider-pill">${escapeHtml(t("account.active"))}</span>` : ""}</div>
        <div class="provider-row-desc">${escapeHtml(p.protocol)} ? ${escapeHtml(p.baseUrl || "")}${p.hasApiKey ? " ? key saved" : ""}${models ? " ? " + escapeHtml(models) : ""}</div>
      </div>
      <div class="provider-row-actions">
        <button type="button" data-set-active="${p.id}" ${isActive ? "disabled" : ""}>${escapeHtml(t("account.use"))}</button>
        <button type="button" data-edit-provider="${p.id}">${escapeHtml(t("action.edit"))}</button>
        <button type="button" data-delete-provider="${p.id}" class="danger">${escapeHtml(t("action.delete"))}</button>
      </div>
    </div>`;
}

function openProviderEditor(root, providerId) {
  const existing = providerId
    ? (store.providers || []).find((p) => p.id === providerId)
    : null;
  const d = {
    id: existing?.id || "",
    name: existing?.name || "",
    protocol: existing?.protocol || "openai_chat",
    baseUrl: existing?.baseUrl || "",
    apiKey: existing?.apiKey || "",
    defaultModel: existing?.defaultModel || "",
    models: existing?.models || [],
    contextWindow: existing?.contextWindow || 128000,
    maxOutputTokens: existing?.maxOutputTokens || existing?.maxOutput || 8192,
    hasApiKey: !!existing?.hasApiKey,
  };
  const modelChips = d.models
    .map(
      (m) =>
        `<label class="provider-model-chip ${d.models.includes(m) ? "is-on" : ""}"><input type="checkbox" value="${escapeHtml(m)}" checked /> ${escapeHtml(m)}</label>`,
    )
    .join("");
  showModal(
    existing ? t("account.editProvider") : t("account.addProvider"),
    t("account.providerDesc"),
    `
    ${row(t("account.providerName"), "", inputEl("name", d.name, "My Provider"))}
    <div class="provider-url-row">
      ${selectEl("protocol", d.protocol, PROTOCOL_OPTIONS)}
      ${inputEl("baseUrl", d.baseUrl, "https://api.openai.com/v1")}
    </div>
    <div class="provider-hint">${escapeHtml(PROTOCOL_HINTS[d.protocol] || "")}</div>
    ${row(t("account.apiKey"), d.hasApiKey ? t("account.apiKeyKeep") : t("account.apiKeyNew"), inputEl("apiKey", d.apiKey, d.hasApiKey ? "???????? (unchanged if blank)" : "sk-..."))}
    ${row(t("account.model"), "", inputEl("defaultModel", d.defaultModel, "gpt-4o"))}
    ${blockCustom(t("account.models"), `<div class="provider-models">${modelChips}<input type="text" class="settings-input" data-model-add placeholder="${escapeHtml(t("account.addModel"))}" /></div>`)}
    ${row(t("account.contextWindow"), "", numberEl("contextWindow", d.contextWindow, 1, 10000000))}
    ${row(t("account.maxOutputTokens"), "", numberEl("maxOutputTokens", d.maxOutputTokens, 1, 10000000))}
    <div class="probe-card">
      <div class="probe-head"><strong>${escapeHtml(t("account.probe"))}</strong><span class="probe-meta">stream ? tools ? vision</span></div>
      <div class="probe-pills"><span class="probe-pill" data-pill-stream>stream</span><span class="probe-pill" data-pill-tools>tools</span><span class="probe-pill" data-pill-vision>vision</span></div>
      <div class="probe-error" hidden></div>
      <div class="probe-details" hidden></div>
      <button type="button" data-probe class="settings-button">${escapeHtml(t("account.probeRun"))}</button>
    </div>
  `,
    [
      { label: t("action.cancel") },
      {
        label: t("action.save"),
        primary: true,
        action: async (modal) => {
          const get = (k) =>
            modal
              .querySelector(`[data-input='${k}'],[data-select='${k}']`)
              ?.value?.trim() || "";
          const checkedModels = Array.from(
            modal.querySelectorAll(".provider-model-chip input:checked"),
          ).map((cb) => cb.value);
          const provider = {
            id: d.id || undefined,
            name: get("name") || "Provider",
            protocol: get("protocol") || "openai_chat",
            baseUrl: get("baseUrl"),
            apiKey: get("apiKey"),
            defaultModel: get("defaultModel"),
            models: checkedModels.length
              ? checkedModels
              : get("defaultModel")
                ? [get("defaultModel")]
                : [],
            contextWindow: Number(get("contextWindow")) || 128000,
            maxOutputTokens: Number(get("maxOutputTokens")) || 8192,
            hasApiKey: !!(d.hasApiKey || get("apiKey")),
          };
          await callAction(t("account.saved"), () =>
            requireApi("SaveProvider").then((fn) => fn(provider)),
          );
          await refreshStore();
          renderAccount(root);
        },
      },
    ],
  );
  const modal = document.querySelector(".settings-modal");
  const modelAdd = modal.querySelector("[data-model-add]");
  modelAdd?.addEventListener("change", () => {
    const val = modelAdd.value.trim();
    if (!val) return;
    const container = modal.querySelector(".provider-models");
    container.insertAdjacentHTML(
      "beforeend",
      `<label class="provider-model-chip is-on"><input type="checkbox" value="${escapeHtml(val)}" checked /> ${escapeHtml(val)}</label>`,
    );
    modelAdd.value = "";
  });
  const probeBtn = modal.querySelector("[data-probe]");
  probeBtn?.addEventListener("click", async () => {
    const errorEl = modal.querySelector(".probe-error");
    const detailsEl = modal.querySelector(".probe-details");
    const get = (k) =>
      modal
        .querySelector(`[data-input='${k}'],[data-select='${k}']`)
        ?.value?.trim() || "";
    errorEl.hidden = true;
    detailsEl.hidden = true;
    probeBtn.textContent = t("account.probing");
    try {
      const result = await api()?.ProbeProvider?.(
        d.id || "",
        get("baseUrl"),
        get("protocol"),
        get("apiKey"),
        get("defaultModel"),
        true,
        true,
        false,
      );
      modal.querySelector("[data-pill-stream]").className =
        "probe-pill " + (result?.streamOk ? "ok" : "bad");
      modal.querySelector("[data-pill-tools]").className =
        "probe-pill " + (result?.toolsOk ? "ok" : "bad");
      modal.querySelector("[data-pill-vision]").className =
        "probe-pill " + (result?.visionOk ? "ok" : "bad");
      if (!result?.ok) {
        errorEl.textContent = result?.error || t("account.probeFail");
        errorEl.hidden = false;
      }
      detailsEl.innerHTML = `
        <div><span>models</span>${escapeHtml((result?.models || []).join(", ") || "-")}</div>
        <div><span>latency</span>${result?.latencyMs || "-"} ms</div>
      `;
      detailsEl.hidden = false;
    } catch (e) {
      errorEl.textContent = String(e.message || e);
      errorEl.hidden = false;
    } finally {
      probeBtn.textContent = t("account.probeRun");
    }
  });
}

function showModal(title, desc, body, actions) {
  document.querySelector(".settings-modal-backdrop")?.remove();
  const wrap = document.createElement("div");
  wrap.className = "settings-modal-backdrop";
  wrap.innerHTML = `<div class="settings-modal"><h2>${escapeHtml(title)}</h2><p>${escapeHtml(desc)}</p><div class="settings-modal-body">${body}</div><div class="settings-modal-actions"></div></div>`;
  const modal = wrap.querySelector(".settings-modal");
  const actionsEl = wrap.querySelector(".settings-modal-actions");
  for (const action of actions) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = `settings-button ${action.primary ? "primary" : ""}`;
    b.textContent = action.label;
    b.addEventListener("click", async () => {
      await action.action?.(modal);
      wrap.remove();
    });
    actionsEl.appendChild(b);
  }
  wrap.addEventListener("click", (e) => {
    if (e.target === wrap) wrap.remove();
  });
  document.body.appendChild(wrap);
}

function renderConfiguration(root) {
  const deps = store.dependencies || [];
  root.innerHTML = `
    ${pageHead(t("configuration.title"))}
    ${block(t("configuration.checks"), [
      `
      <div class="dependency-list">${
        deps
          .map(
            (d) => `
        <div class="plugin-row">
          <div class="plugin-icon">${d.ok ? "?" : "?"}</div>
          <div><div class="plugin-name">${escapeHtml(d.name)}</div><div class="plugin-desc">${escapeHtml(d.message || "")}</div></div>
        </div>`,
          )
          .join("") ||
        `<div class="settings-card site-empty">${escapeHtml(t("configuration.empty"))}</div>`
      }</div>
      ${button(t("configuration.refresh"), "refresh-deps")}
    `,
    ])}`;
  root
    .querySelector("[data-action='refresh-deps']")
    ?.addEventListener("click", async () => {
      store.dependencies = (await api()?.ListDependencyChecks?.()) || [];
      renderConfiguration(root);
    });
}

function renderPersonalization(root) {
  const p = pref("personalization", {});
  const memories = store.memory || [];
  const memoryRows = memories
    .map(
      (m) => `
    <div class="plugin-row">
      <div class="plugin-icon">M</div>
      <div><div class="plugin-name">${escapeHtml(m.title || m.key || "Memory")}</div><div class="plugin-desc">${escapeHtml((m.content || "").substring(0, 80))}</div></div>
      <button type="button" data-delete-memory="${m.id}" class="danger">${escapeHtml(t("action.delete"))}</button>
    </div>`,
    )
    .join("");
  root.innerHTML = `
    ${pageHead(t("personalization.title"))}
    ${block(t("personalization.personality"), [
      row(
        t("personalization.personality"),
        t("personalization.personalityDesc"),
        selectEl(
          "personality",
          p.personality || "friendly",
          [
            { value: "friendly", label: t("personality.friendly") },
            { value: "concise", label: t("personality.concise") },
            { value: "thorough", label: t("personality.thorough") },
          ],
          "wide",
        ),
      ),
      row(
        t("personalization.instructions"),
        t("personalization.instructionsDesc"),
        `<textarea class="settings-input" data-input="customInstructions" rows="4">${escapeHtml(p.customInstructions || "")}</textarea>`,
      ),
      row(
        t("personalization.memory"),
        t("personalization.memoryDesc"),
        switchEl("memoryEnabled", p.memoryEnabled !== false),
      ),
    ])}
    ${block(t("personalization.memories"), [
      `
      <div class="plugin-list">${memoryRows || `<div class="settings-card site-empty">${escapeHtml(t("personalization.noMemories"))}</div>`}</div>
      ${button(t("personalization.addMemory"), "add-memory", "primary")}
    `,
    ])}`;
  wireInputs(root, (patch) => savePreferences("personalization", patch));
  root
    .querySelector("[data-action='add-memory']")
    ?.addEventListener("click", () => showMemoryForm(root));
  root.querySelectorAll("[data-delete-memory]").forEach((b) =>
    b.addEventListener("click", async () => {
      await api()?.DeleteMemoryItem?.(b.dataset.deleteMemory);
      await refreshStore();
      renderPersonalization(root);
    }),
  );
}

function showMemoryForm(root) {
  showModal(
    t("personalization.addMemory"),
    t("personalization.memoryDesc"),
    `
    ${row(t("personalization.memoryTitle"), "", inputEl("title", ""))}
    ${row(t("personalization.memoryContent"), "", `<textarea class="settings-input" data-input="content" rows="4"></textarea>`)}
  `,
    [
      { label: t("action.cancel") },
      {
        label: t("action.save"),
        primary: true,
        action: async (modal) => {
          const get = (k) =>
            modal.querySelector(`[data-input='${k}']`)?.value?.trim() || "";
          const item = {
            title: get("title") || "Memory",
            content: get("content"),
          };
          await callAction(t("personalization.memorySaved"), () =>
            requireApi("SaveMemoryItem").then((fn) => fn(item)),
          );
          await refreshStore();
          renderPersonalization(root);
        },
      },
    ],
  );
}

function renderPets(root) {
  const p = pref("pets", {});
  const petOptions = [
    { value: "codex", label: "Codex" },
    { value: "dewey", label: "Dewey" },
    { value: "hoots", label: "Hoots" },
    { value: "fireball", label: "Fireball" },
    { value: "rocky", label: "Rocky" },
    { value: "none", label: t("pets.none") },
  ];
  root.innerHTML = `
    ${pageHead(t("pets.title"))}
    ${block(t("pets.settings"), [
      row(
        t("pets.selected"),
        "",
        selectEl("selected", p.selected || "codex", petOptions, "wide"),
      ),
      row(
        t("pets.size"),
        t("pets.sizeDesc"),
        rangeEl("size", p.size || 100, 50, 200),
      ),
      row(
        t("pets.asleep"),
        t("pets.asleepDesc"),
        switchEl("asleep", !!p.asleep),
      ),
    ])}`;
  wireInputs(root, (patch) => savePreferences("pets", patch));
}

function renderShortcuts(root) {
  const list = store.shortcuts || [];
  const rows = list
    .map(
      (s) => `
    <div class="shortcut-row">
      <div>
        <div class="shortcut-name">${escapeHtml(s.label)}</div>
        <div class="shortcut-description">${escapeHtml(s.id)}</div>
      </div>
      <div class="shortcut-bindings">${(s.keys || []).map((k) => `<kbd class="key">${escapeHtml(k)}</kbd>`).join("")}</div>
      <button class="shortcut-edit" data-edit-shortcut="${s.id}" type="button">?</button>
    </div>`,
    )
    .join("");
  root.innerHTML = `
    ${pageHead(t("shortcuts.title"))}
    ${block(t("shortcuts.list"), [
      `
      <div class="shortcuts-list">${rows || `<div class="settings-card site-empty">${escapeHtml(t("shortcuts.empty"))}</div>`}</div>
    `,
    ])}`;
}

function renderPlugins(root) {
  const servers = store.mcpServers || [];
  const rows = servers
    .map(
      (s) => `
    <div class="plugin-row">
      <div class="plugin-icon">M</div>
      <div>
        <div class="plugin-name">${escapeHtml(s.name)}</div>
        <div class="plugin-desc">${escapeHtml(s.transport)}${s.command ? " ? " + escapeHtml(s.command) : ""}${s.enabled ? "" : " ? " + t("plugins.disabled")}</div>
      </div>
      <div class="provider-row-actions">
        <button type="button" data-edit-mcp="${s.id}">${escapeHtml(t("action.edit"))}</button>
        <button type="button" data-delete-mcp="${s.id}" class="danger">${escapeHtml(t("action.delete"))}</button>
      </div>
    </div>`,
    )
    .join("");
  root.innerHTML = `
    ${pageHead(t("plugins.title"))}
    ${block(t("plugins.mcpServers"), [
      `
      <div class="plugin-list">${rows || `<div class="settings-card site-empty">${escapeHtml(t("plugins.empty"))}</div>`}</div>
      ${button(t("plugins.addMcp"), "add-mcp", "primary")}
    `,
    ])}`;
  root
    .querySelector("[data-action='add-mcp']")
    ?.addEventListener("click", () => showMcpForm(root));
  root
    .querySelectorAll("[data-edit-mcp]")
    .forEach((b) =>
      b.addEventListener("click", () => showMcpForm(root, b.dataset.editMcp)),
    );
  root.querySelectorAll("[data-delete-mcp]").forEach((b) =>
    b.addEventListener("click", async () => {
      if (!confirm(t("plugins.deleteConfirm"))) return;
      await api()?.DeleteMCPServer?.(b.dataset.deleteMcp);
      await refreshStore();
      renderPlugins(root);
    }),
  );
}

function showMcpForm(root, id) {
  const existing = id
    ? (store.mcpServers || []).find((s) => s.id === id)
    : null;
  showModal(
    existing ? t("plugins.editMcp") : t("plugins.addMcpTitle"),
    t("plugins.addMcpDesc"),
    `
    ${row(t("plugins.mcpName"), "", inputEl("name", existing?.name || "", t("plugins.mcpName")))}
    ${row(
      t("plugins.mcpTransport"),
      "",
      selectEl(
        "transport",
        existing?.transport || "stdio",
        [
          { value: "stdio", label: "stdio" },
          { value: "http", label: "http" },
          { value: "sse", label: "sse" },
        ],
        "wide",
      ),
    )}
    ${row(t("plugins.mcpCommand"), "", inputEl("command", existing?.command || ""))}
    ${row(t("plugins.mcpUrl"), "", inputEl("serverUrl", existing?.serverUrl || ""))}
  `,
    [
      { label: t("action.cancel") },
      {
        label: t("action.save"),
        primary: true,
        action: async (modal) => {
          const get = (k) =>
            modal
              .querySelector(`[data-input='${k}'],[data-select='${k}']`)
              ?.value?.trim() || "";
          const entry = {
            id: existing?.id || undefined,
            name: get("name") || "MCP server",
            transport: get("transport") || "stdio",
            command: get("command"),
            serverUrl: get("serverUrl"),
            enabled: true,
          };
          await callAction(t("plugins.mcpSaved"), () =>
            requireApi("SaveMCPServer").then((fn) => fn(entry)),
          );
          await refreshStore();
          renderPlugins(root);
        },
      },
    ],
  );
}

function renderBrowser(root) {
  const b = pref("browser", {});
  const status = store.browserStatus || {
    sitePermissions: store.sitePermissions || [],
  };
  const siteRows = (status.sitePermissions || [])
    .map(
      (s) => `
    <div class="plugin-row">
      <div class="plugin-icon">B</div>
      <div><div class="plugin-name">${escapeHtml(s.origin)}</div><div class="plugin-desc">${escapeHtml(s.permission)}</div></div>
      <button type="button" data-remove-site="${s.origin}">${escapeHtml(t("action.remove"))}</button>
    </div>`,
    )
    .join("");
  root.innerHTML = `
    ${pageHead(t("browser.title"))}
    ${block(t("browser.general"), [
      row(
        t("browser.enabled"),
        t("browser.enabledDesc"),
        switchEl("enabled", b.enabled !== false),
      ),
      row(
        t("browser.openLinks"),
        t("browser.openLinksDesc"),
        selectEl(
          "openTarget",
          b.openTarget || "embedded",
          [
            { value: "embedded", label: t("browser.embedded") },
            { value: "system", label: t("browser.system") },
          ],
          "wide",
        ),
      ),
      row(
        t("browser.screenshots"),
        t("browser.screenshotsDesc"),
        selectEl(
          "screenshots",
          b.screenshots || "ask",
          [
            { value: "always", label: t("browser.always") },
            { value: "ask", label: t("browser.ask") },
            { value: "never", label: t("browser.never") },
          ],
          "wide",
        ),
      ),
      row(
        t("browser.downloads"),
        t("browser.downloadsDesc"),
        `<span>${escapeHtml(b.downloads || t("browser.notSet"))}</span>${button(t("browser.change"), "downloads-folder")}`,
      ),
      row(
        t("browser.clear"),
        t("browser.clearDesc"),
        button(t("browser.clearBtn"), "browser-clear", "danger"),
      ),
    ])}
    ${block(t("browser.permissions"), [
      `
      <div class="plugin-list">${siteRows || `<div class="settings-card site-empty">${escapeHtml(t("browser.noSites"))}</div>`}</div>
      ${button(t("browser.addSite"), "add-site")}
    `,
    ])}
    ${blockCustom(t("browser.devMode"), `<div class="risk-label">${escapeHtml(t("browser.elevated"))}</div><div class="settings-card">${row(t("browser.devMode"), t("browser.devModeDesc"), switchEl("developerMode", !!b.developerMode))}${row(t("browser.fullCdp"), t("browser.fullCdpDesc"), switchEl("fullCdpAccess", !!b.fullCdpAccess))}</div>`)}`;
  wireInputs(root, (patch) => savePreferences("browser", patch));
  root
    .querySelector("[data-action='downloads-folder']")
    ?.addEventListener("click", async () => {
      const folder = await api()?.PickDownloadsFolder?.();
      if (folder) await savePreferences("browser", { downloads: folder });
      renderBrowser(root);
    });
  root
    .querySelector("[data-action='browser-clear']")
    ?.addEventListener("click", async () => {
      if (!confirm(t("browser.clearConfirm"))) return;
      await callAction(t("browser.cleared"), () =>
        requireApi("ClearBrowserData").then((fn) => fn()),
      );
    });
  root
    .querySelector("[data-action='add-site']")
    ?.addEventListener("click", async () => {
      const origin = prompt(t("browser.originPrompt"));
      if (!origin) return;
      store.sitePermissions =
        (await api()?.AddSitePermission?.(origin, "allow")) || [];
      store.browserStatus = await api()?.GetBrowserStatus?.();
      renderBrowser(root);
    });
  root.querySelectorAll("[data-remove-site]").forEach((btn) =>
    btn.addEventListener("click", async () => {
      store.sitePermissions =
        (await api()?.RemoveSitePermission?.(btn.dataset.removeSite)) || [];
      store.browserStatus = await api()?.GetBrowserStatus?.();
      renderBrowser(root);
    }),
  );
}

function renderComputerUse(root) {
  const c = pref("computerUse", {});
  const status = store.computerUseStatus || {};
  const apps = (status.allowedApps || c.allowlist || [])
    .map(
      (a) => `
    <div class="plugin-row">
      <div class="plugin-icon">A</div>
      <div><div class="plugin-name">${escapeHtml(a)}</div></div>
      <button type="button" data-remove-app="${a}">${escapeHtml(t("action.remove"))}</button>
    </div>`,
    )
    .join("");
  root.innerHTML = `
    ${pageHead(t("computerUse.title"))}
    ${block(t("computerUse.status"), [
      `
      <div class="plugin-row"><div class="plugin-icon">C</div><div><div class="plugin-name">${status.ok ? escapeHtml(t("computerUse.ready")) : escapeHtml(t("computerUse.notReady"))}</div><div class="plugin-desc">${escapeHtml(status.message || "")}</div></div></div>
    `,
    ])}
    ${block(t("computerUse.permissions"), [
      row(
        t("computerUse.anyApp"),
        t("computerUse.anyAppDesc"),
        switchEl("anyApp", !!c.anyApp),
      ),
    ])}
    ${block(t("computerUse.allowlist"), [
      `
      <div class="plugin-list">${apps || `<div class="settings-card site-empty">${escapeHtml(t("computerUse.empty"))}</div>`}</div>
      ${button(t("computerUse.addApp"), "add-app")}
    `,
    ])}`;
  wireInputs(root, (patch) => savePreferences("computerUse", patch));
  root
    .querySelector("[data-action='add-app']")
    ?.addEventListener("click", async () => {
      const app = await api()?.PickAllowedApp?.();
      if (!app) return;
      const list = new Set(c.allowlist || []);
      list.add(app);
      await savePreferences("computerUse", { allowlist: Array.from(list) });
      renderComputerUse(root);
    });
  root.querySelectorAll("[data-remove-app]").forEach((b) =>
    b.addEventListener("click", async () => {
      const list = (c.allowlist || []).filter((x) => x !== b.dataset.removeApp);
      await savePreferences("computerUse", { allowlist: list });
      renderComputerUse(root);
    }),
  );
}

function renderHooks(root) {
  const hooks = store.hooks || [];
  const rows = hooks
    .map(
      (h) => `
    <div class="plugin-row">
      <div class="plugin-icon">H</div>
      <div><div class="plugin-name">${escapeHtml(h.name || h.event)}</div><div class="plugin-desc">${escapeHtml(h.command || "")}</div></div>
      <div class="provider-row-actions">
        <button type="button" data-edit-hook="${h.id}">${escapeHtml(t("action.edit"))}</button>
        <button type="button" data-delete-hook="${h.id}" class="danger">${escapeHtml(t("action.delete"))}</button>
      </div>
    </div>`,
    )
    .join("");
  root.innerHTML = `
    ${pageHead(t("hooks.title"))}
    ${block(t("hooks.list"), [
      `
      <div class="plugin-list">${rows || `<div class="settings-card site-empty">${escapeHtml(t("hooks.empty"))}</div>`}</div>
      ${button(t("hooks.add"), "add-hook", "primary")}
    `,
    ])}`;
  root
    .querySelector("[data-action='add-hook']")
    ?.addEventListener("click", () => showHookForm(root));
  root
    .querySelectorAll("[data-edit-hook]")
    .forEach((b) =>
      b.addEventListener("click", () => showHookForm(root, b.dataset.editHook)),
    );
  root.querySelectorAll("[data-delete-hook]").forEach((b) =>
    b.addEventListener("click", async () => {
      if (!confirm(t("hooks.deleteConfirm"))) return;
      await api()?.DeleteHook?.(b.dataset.deleteHook);
      await refreshStore();
      renderHooks(root);
    }),
  );
}

function showHookForm(root, id) {
  const existing = id ? (store.hooks || []).find((h) => h.id === id) : null;
  showModal(
    existing ? t("hooks.edit") : t("hooks.add"),
    t("hooks.formDesc"),
    `
    ${row(t("hooks.name"), "", inputEl("name", existing?.name || ""))}
    ${row(
      t("hooks.event"),
      "",
      selectEl(
        "event",
        existing?.event || "before-turn",
        [
          { value: "before-turn", label: t("hooks.beforeTurn") },
          { value: "after-turn", label: t("hooks.afterTurn") },
        ],
        "wide",
      ),
    )}
    ${row(t("hooks.command"), "", inputEl("command", existing?.command || ""))}
  `,
    [
      { label: t("action.cancel") },
      {
        label: t("action.save"),
        primary: true,
        action: async (modal) => {
          const get = (k) =>
            modal
              .querySelector(`[data-input='${k}'],[data-select='${k}']`)
              ?.value?.trim() || "";
          const entry = {
            id: existing?.id || undefined,
            name: get("name") || "Hook",
            event: get("event") || "before-turn",
            command: get("command"),
          };
          await callAction(t("hooks.saved"), () =>
            requireApi("SaveHook").then((fn) => fn(entry)),
          );
          await refreshStore();
          renderHooks(root);
        },
      },
    ],
  );
}

function showConnectionForm(root, id) {
  const existing = id
    ? (store.connections || []).find((c) => c.id === id)
    : null;
  showModal(
    existing ? t("connections.edit") : t("connections.add"),
    t("connections.formDesc"),
    `
    ${row(t("connections.name"), "", inputEl("name", existing?.name || ""))}
    ${row(t("connections.host"), "", inputEl("host", existing?.host || ""))}
    ${row(t("connections.user"), "", inputEl("user", existing?.user || ""))}
    ${row(t("connections.keyPath"), "", inputEl("keyPath", existing?.keyPath || ""))}
  `,
    [
      { label: t("action.cancel") },
      {
        label: t("action.save"),
        primary: true,
        action: async (modal) => {
          const get = (k) =>
            modal.querySelector(`[data-input='${k}']`)?.value?.trim() || "";
          const entry = {
            id: existing?.id || undefined,
            name: get("name") || "Connection",
            host: get("host"),
            user: get("user"),
            keyPath: get("keyPath"),
          };
          await callAction(t("connections.saved"), () =>
            requireApi("SaveConnections").then((fn) =>
              fn([
                ...(store.connections || []).filter((c) => c.id !== entry.id),
                entry,
              ]),
            ),
          );
          await refreshStore();
          renderConnections(root);
        },
      },
    ],
  );
}

function renderConnections(root) {
  const conns = store.connections || [];
  const rows = conns
    .map(
      (c) => `
    <div class="plugin-row">
      <div class="plugin-icon">C</div>
      <div><div class="plugin-name">${escapeHtml(c.name || c.host)}</div><div class="plugin-desc">${escapeHtml(c.user || "")}@${escapeHtml(c.host || "")}</div></div>
      <div class="provider-row-actions">
        <button type="button" data-edit-conn="${c.id}">${escapeHtml(t("action.edit"))}</button>
        <button type="button" data-delete-conn="${c.id}" class="danger">${escapeHtml(t("action.delete"))}</button>
      </div>
    </div>`,
    )
    .join("");
  root.innerHTML = `
    ${pageHead(t("connections.title"))}
    ${block(t("connections.list"), [
      `
      <div class="plugin-list">${rows || `<div class="settings-card site-empty">${escapeHtml(t("connections.empty"))}</div>`}</div>
      ${button(t("connections.add"), "add-conn", "primary")}
    `,
    ])}`;
  root
    .querySelector("[data-action='add-conn']")
    ?.addEventListener("click", () => showConnectionForm(root));
  root
    .querySelectorAll("[data-edit-conn]")
    .forEach((b) =>
      b.addEventListener("click", () =>
        showConnectionForm(root, b.dataset.editConn),
      ),
    );
  root.querySelectorAll("[data-delete-conn]").forEach((b) =>
    b.addEventListener("click", async () => {
      if (!confirm(t("connections.deleteConfirm"))) return;
      await api()?.DeleteConnection?.(b.dataset.deleteConn);
      await refreshStore();
      renderConnections(root);
    }),
  );
}

function renderGit(root) {
  const g = pref("git", {});
  const status = store.gitStatus || {};
  root.innerHTML = `
    ${pageHead(t("git.title"))}
    ${block(t("git.status"), [
      `
      <div class="plugin-row"><div class="plugin-icon">G</div><div><div class="plugin-name">${escapeHtml(status.branch || "main")}</div><div class="plugin-desc">${escapeHtml(status.path || "")}</div></div></div>
    `,
    ])}
    ${block(t("git.prefs"), [
      row(
        t("git.branchPrefix"),
        "",
        inputEl("branchPrefix", g.branchPrefix || ""),
      ),
      row(
        t("git.mergeMethod"),
        "",
        selectEl(
          "mergeMethod",
          g.mergeMethod || "squash",
          [
            { value: "squash", label: "squash" },
            { value: "merge", label: "merge" },
            { value: "rebase", label: "rebase" },
          ],
          "wide",
        ),
      ),
      row(
        t("git.forcePush"),
        t("git.forcePushDesc"),
        switchEl("forcePush", !!g.forcePush),
      ),
      row(
        t("git.draftPR"),
        t("git.draftPRDesc"),
        switchEl("draftPR", !!g.draftPR),
      ),
      row(
        t("git.commitInstructions"),
        t("git.commitInstructionsDesc"),
        `<textarea class="settings-input" data-input="commitInstructions" rows="3">${escapeHtml(g.commitInstructions || "")}</textarea>`,
      ),
    ])}`;
  wireInputs(root, (patch) => savePreferences("git", patch));
}

function renderEnvironments(root) {
  const env = pref("environments", { projects: [] });
  const rows = (env.projects || [])
    .map(
      (p) => `
    <div class="plugin-row">
      <div class="plugin-icon">E</div>
      <div><div class="plugin-name">${escapeHtml(p.name)}</div><div class="plugin-desc">${escapeHtml(p.path || "")}</div></div>
      <div class="provider-row-actions">
        <button type="button" data-edit-env="${p.id}">${escapeHtml(t("action.edit"))}</button>
        <button type="button" data-delete-env="${p.id}" class="danger">${escapeHtml(t("action.delete"))}</button>
      </div>
    </div>`,
    )
    .join("");
  root.innerHTML = `
    ${pageHead(t("environments.title"))}
    ${block(t("environments.projects"), [
      `
      <div class="plugin-list">${rows || `<div class="settings-card site-empty">${escapeHtml(t("environments.empty"))}</div>`}</div>
      ${button(t("environments.add"), "add-env", "primary")}
    `,
    ])}`;
  root
    .querySelector("[data-action='add-env']")
    ?.addEventListener("click", async () => {
      const name = prompt(t("environments.namePrompt"));
      if (!name) return;
      const folder = await api()?.PickProjectFolder?.();
      if (!folder) return;
      const projects = [
        ...(env.projects || []),
        { id: crypto.randomUUID(), name, path: folder.path },
      ];
      await savePreferences("environments", { projects });
      renderEnvironments(root);
    });
  root.querySelectorAll("[data-delete-env]").forEach((b) =>
    b.addEventListener("click", async () => {
      const projects = (env.projects || []).filter(
        (p) => p.id !== b.dataset.deleteEnv,
      );
      await savePreferences("environments", { projects });
      renderEnvironments(root);
    }),
  );
}

function renderWorktrees(root) {
  const w = pref("worktrees", {});
  const rows = (store.worktrees || [])
    .map(
      (w) => `
    <div class="plugin-row">
      <div class="plugin-icon">W</div>
      <div><div class="plugin-name">${escapeHtml(w.branch || w.status || "worktree")}</div><div class="plugin-desc">${escapeHtml(w.path)}</div></div>
      <span class="plugin-desc">${escapeHtml(w.status || "active")}</span>
    </div>`,
    )
    .join("");
  root.innerHTML = `
    ${pageHead(t("worktrees.title"))}
    ${block(t("worktrees.root"), [
      `
      <div class="worktree-root">${escapeHtml(w.root || t("worktrees.notSet"))}</div>
      ${button(t("worktrees.pickRoot"), "pick-root")}
      ${button(t("worktrees.refresh"), "refresh-worktrees")}
    `,
    ])}
    ${block(t("worktrees.list"), [
      `
      <div class="plugin-list">${rows || `<div class="settings-card site-empty">${escapeHtml(t("worktrees.empty"))}</div>`}</div>
    `,
    ])}`;
  root
    .querySelector("[data-action='pick-root']")
    ?.addEventListener("click", async () => {
      const folder = await api()?.PickWorktreeRoot?.();
      if (folder) await savePreferences("worktrees", { root: folder });
      renderWorktrees(root);
    });
  root
    .querySelector("[data-action='refresh-worktrees']")
    ?.addEventListener("click", async () => {
      store.worktrees = (await api()?.RefreshWorktrees?.(w.root || "")) || [];
      renderWorktrees(root);
    });
}

function renderArchived(root) {
  const list = store.archived || [];
  const q = archivedSearchValue.toLowerCase();
  const filtered = list.filter(
    (s) => !q || (s.title || "").toLowerCase().includes(q),
  );
  const rows = filtered
    .map(
      (s) => `
    <div class="archived-item">
      <div>
        <div class="archived-item-title">${escapeHtml(s.title || t("archived.untitled"))}</div>
        <div class="archived-item-date">${escapeHtml(s.projectName || "")}</div>
      </div>
      <div class="provider-row-actions">
        <button type="button" data-unarchive="${s.id}">${escapeHtml(t("archived.unarchive"))}</button>
        <button type="button" data-delete-archived="${s.id}" class="danger">${escapeHtml(t("action.delete"))}</button>
      </div>
    </div>`,
    )
    .join("");
  root.innerHTML = `
    ${pageHead(t("archived.title"))}
    ${block(t("archived.list"), [
      `
      <label class="archived-search">
        <svg viewBox="0 0 18 18"><circle cx="7.7" cy="7.7" r="4.45"/><path d="m11 11 3.45 3.45"/></svg>
        <input id="archived-search" placeholder="${escapeHtml(t("archived.search"))}" value="${escapeHtml(archivedSearchValue)}" />
      </label>
      <div class="archived-list">${rows || `<div class="settings-card site-empty">${escapeHtml(t("archived.empty"))}</div>`}</div>
      ${button(t("archived.deleteAll"), "delete-all-archived", "danger")}
    `,
    ])}`;
  root.querySelector("#archived-search")?.addEventListener("input", (e) => {
    archivedSearchValue = e.target.value;
    renderArchived(root);
  });
  root
    .querySelector("[data-action='delete-all-archived']")
    ?.addEventListener("click", async () => {
      if (!confirm(t("archived.deleteAllConfirm"))) return;
      await api()?.DeleteArchivedSessions?.();
      await refreshStore();
      renderArchived(root);
    });
  root.querySelectorAll("[data-delete-archived]").forEach((b) =>
    b.addEventListener("click", async () => {
      if (!confirm(t("archived.deleteOneConfirm"))) return;
      await api()?.DeleteArchivedSession?.(b.dataset.deleteArchived);
      await refreshStore();
      renderArchived(root);
    }),
  );
  root.querySelectorAll("[data-unarchive]").forEach((b) =>
    b.addEventListener("click", async () => {
      await api()?.UnarchiveSession?.(b.dataset.unarchive);
      await refreshStore();
      renderArchived(root);
    }),
  );
}
