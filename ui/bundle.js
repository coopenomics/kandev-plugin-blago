// kandev-plugin-blago UI bundle (no-build ES module).
// All components are built inside initialize() closing over `host`.
(function () {
  const PLUGIN_ID = "kandev-plugin-blago";
  const STYLE_ID = "kandev-plugin-blago-styles";

  const STYLES = `
.kpb-root {
  display: flex;
  height: 100%;
  width: 100%;
  min-height: 0;
  background: var(--background);
  color: var(--foreground);
  font-size: 0.875rem;
}
.kpb-sidebar {
  width: 300px;
  min-width: 260px;
  max-width: 340px;
  border-right: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  background: var(--card);
  overflow: hidden;
}
.kpb-sidebar-head {
  padding: 0.75rem;
  border-bottom: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}
.kpb-tree {
  flex: 1;
  overflow-y: auto;
  padding: 0.5rem;
}
.kpb-proj-group {
  margin-bottom: 0.5rem;
}
.kpb-proj-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0.375rem 0.5rem;
  font-weight: 600;
  font-size: 0.75rem;
  text-transform: uppercase;
  letter-spacing: 0.03em;
  color: var(--muted-foreground);
  cursor: pointer;
  border-radius: 0.375rem;
}
.kpb-proj-title:hover {
  background: var(--muted);
  color: var(--foreground);
}
.kpb-comp-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  padding: 0.45rem 0.625rem;
  margin-left: 0.5rem;
  border-radius: 0.375rem;
  cursor: pointer;
  color: var(--foreground);
  font-size: 0.8125rem;
}
.kpb-comp-item:hover {
  background: var(--muted);
}
.kpb-comp-item.active {
  background: var(--primary);
  color: var(--primary-foreground);
  font-weight: 500;
}
.kpb-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.kpb-topbar {
  padding: 0.75rem 1.25rem;
  border-bottom: 1px solid var(--border);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  flex-wrap: wrap;
  background: var(--card);
}
.kpb-tabs {
  display: flex;
  gap: 0.25rem;
  padding: 0 1.25rem;
  border-bottom: 1px solid var(--border);
  background: var(--card);
}
.kpb-tab {
  padding: 0.625rem 0.875rem;
  border: none;
  border-bottom: 2px solid transparent;
  background: transparent;
  color: var(--muted-foreground);
  cursor: pointer;
  font-size: 0.8125rem;
  font-weight: 500;
}
.kpb-tab:hover {
  color: var(--foreground);
}
.kpb-tab.active {
  color: var(--foreground);
  border-bottom-color: var(--primary);
}
.kpb-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 1.25rem;
}
.kpb-btn {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.375rem 0.75rem;
  border-radius: 0.375rem;
  border: 1px solid var(--border);
  background: var(--background);
  color: var(--foreground);
  font-size: 0.8125rem;
  font-weight: 500;
  cursor: pointer;
  white-space: nowrap;
}
.kpb-btn:hover:not(:disabled) {
  background: var(--muted);
}
.kpb-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}
.kpb-btn-primary {
  background: var(--primary);
  color: var(--primary-foreground);
  border-color: var(--primary);
}
.kpb-btn-primary:hover:not(:disabled) {
  opacity: 0.9;
  background: var(--primary);
}
.kpb-btn-sm {
  padding: 0.25rem 0.5rem;
  font-size: 0.75rem;
}
.kpb-input, .kpb-select, .kpb-textarea {
  width: 100%;
  padding: 0.4rem 0.625rem;
  border-radius: 0.375rem;
  border: 1px solid var(--border);
  background: var(--background);
  color: var(--foreground);
  font-size: 0.8125rem;
  outline: none;
  box-sizing: border-box;
}
.kpb-input:focus, .kpb-select:focus, .kpb-textarea:focus {
  border-color: var(--primary);
}
.kpb-badge {
  display: inline-flex;
  align-items: center;
  padding: 0.125rem 0.45rem;
  border-radius: 9999px;
  font-size: 0.7rem;
  font-weight: 500;
  background: var(--muted);
  color: var(--muted-foreground);
}
.kpb-badge-ok {
  background: rgba(16, 185, 129, 0.16);
  color: #10b981;
}
.kpb-badge-warn {
  background: rgba(245, 158, 11, 0.16);
  color: #f59e0b;
}
.kpb-badge-err {
  background: rgba(239, 68, 68, 0.16);
  color: #ef4444;
}
.kpb-badge-info {
  background: rgba(59, 130, 246, 0.16);
  color: #3b82f6;
}
.kpb-card {
  border: 1px solid var(--border);
  border-radius: 0.5rem;
  background: var(--card);
  padding: 1rem;
}
.kpb-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 0.8125rem;
}
.kpb-table th, .kpb-table td {
  text-align: left;
  padding: 0.55rem 0.75rem;
  border-bottom: 1px solid var(--border);
}
.kpb-table th {
  color: var(--muted-foreground);
  font-weight: 500;
  font-size: 0.75rem;
}
.kpb-split {
  display: grid;
  grid-template-columns: 280px 1fr;
  gap: 1rem;
  min-height: 420px;
}
.kpb-md {
  line-height: 1.6;
  white-space: normal;
  word-break: break-word;
}
.kpb-md h1, .kpb-md h2, .kpb-md h3 {
  margin: 0.9rem 0 0.4rem;
  font-weight: 600;
}
.kpb-md h1 { font-size: 1.25rem; }
.kpb-md h2 { font-size: 1.05rem; }
.kpb-md h3 { font-size: 0.95rem; }
.kpb-md p { margin: 0.45rem 0; }
.kpb-md ul { margin: 0.4rem 0; padding-left: 1.25rem; }
.kpb-md pre {
  background: var(--muted);
  padding: 0.75rem;
  border-radius: 0.375rem;
  overflow-x: auto;
  font-size: 0.78rem;
}
.kpb-md code {
  background: var(--muted);
  padding: 0.1rem 0.3rem;
  border-radius: 0.25rem;
  font-size: 0.8em;
}
.kpb-modal-backdrop {
  position: fixed;
  inset: 0;
  background: rgba(0,0,0,0.55);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 9999;
  padding: 1rem;
}
.kpb-modal {
  width: 100%;
  max-width: 520px;
  max-height: 85vh;
  overflow-y: auto;
  background: var(--card);
  border: 1px solid var(--border);
  border-radius: 0.625rem;
  padding: 1.25rem;
  display: flex;
  flex-direction: column;
  gap: 0.85rem;
}
.kpb-row {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  flex-wrap: wrap;
}
.kpb-chip {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.2rem 0.55rem;
  border-radius: 9999px;
  border: 1px solid var(--border);
  background: var(--card);
  color: var(--foreground);
  font-size: 0.75rem;
  cursor: pointer;
}
.kpb-chip:hover {
  background: var(--muted);
}
.kpb-chip-timer {
  border-color: rgba(16, 185, 129, 0.5);
  background: rgba(16, 185, 129, 0.12);
  color: #10b981;
}
.kpb-chip-warn {
  border-color: rgba(245, 158, 11, 0.5);
  background: rgba(245, 158, 11, 0.12);
  color: #f59e0b;
}
.kpb-chip-icon {
  padding: 0.2rem 0.45rem;
}
.kpb-sched-list {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
}
.kpb-sched-day {
  display: grid;
  grid-template-columns: 64px 1fr auto 1fr 56px;
  align-items: center;
  gap: 0.45rem;
  padding: 0.35rem 0.55rem;
  border: 1px solid var(--border);
  border-radius: 0.375rem;
  background: var(--background);
  font-size: 0.8rem;
}
.kpb-sched-day.off {
  opacity: 0.55;
}
.kpb-sched-banner {
  padding: 0.55rem 0.75rem;
  border-radius: 0.375rem;
  border: 1px solid var(--border);
  background: var(--muted);
  font-size: 0.78rem;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  flex-wrap: wrap;
}
.kpb-sep {
  width: 1px;
  height: 1.1rem;
  background: var(--border);
  margin: 0 0.1rem;
}
.kpb-timer-tip {
  display: flex;
  flex-direction: column;
  gap: 0.45rem;
  min-width: 240px;
  max-width: 340px;
  font-size: 0.75rem;
  line-height: 1.4;
}
.kpb-timer-tip-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  font-weight: 600;
  padding-bottom: 0.35rem;
  border-bottom: 1px solid var(--border);
}
.kpb-timer-tip-list {
  display: flex;
  flex-direction: column;
  gap: 0.3rem;
}
.kpb-timer-tip-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 0.75rem;
}
.kpb-timer-tip-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
  flex: 1;
}
.kpb-timer-tip-val {
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
  font-weight: 600;
  color: #10b981;
}
.kpb-timer-tip-meta {
  font-weight: 400;
  color: var(--muted-foreground);
  margin-left: 0.25rem;
}
.kpb-timer-tip-foot {
  padding-top: 0.3rem;
  border-top: 1px solid var(--border);
  color: var(--muted-foreground);
  font-size: 0.7rem;
}
.kpb-modal-tabs {
  display: flex;
  gap: 0.25rem;
  border-bottom: 1px solid var(--border);
  margin: -0.25rem 0 0.1rem;
}
.kpb-modal-tab {
  padding: 0.45rem 0.75rem;
  border: none;
  border-bottom: 2px solid transparent;
  background: transparent;
  color: var(--muted-foreground);
  cursor: pointer;
  font-size: 0.8125rem;
  font-weight: 500;
}
.kpb-modal-tab:hover {
  color: var(--foreground);
}
.kpb-modal-tab.active {
  color: var(--foreground);
  border-bottom-color: var(--primary);
}
.kpb-hist-kpi-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0.65rem;
}
.kpb-hist-kpi {
  border: 1px solid var(--border);
  border-radius: 0.5rem;
  background: var(--background);
  padding: 0.65rem 0.8rem;
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
}
.kpb-hist-kpi-label {
  font-size: 0.72rem;
  color: var(--muted-foreground);
}
.kpb-hist-kpi-val {
  font-size: 1rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
.kpb-hist-kpi-sub {
  font-size: 0.72rem;
  color: var(--muted-foreground);
}
.kpb-hist-day {
  border: 1px solid var(--border);
  border-radius: 0.5rem;
  background: var(--card);
  overflow: hidden;
}
.kpb-hist-day-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.65rem;
  flex-wrap: wrap;
  padding: 0.65rem 0.9rem;
  background: var(--muted);
  border-bottom: 1px solid var(--border);
}
.kpb-hist-bar {
  width: 64px;
  height: 5px;
  border-radius: 9999px;
  background: var(--muted);
  overflow: hidden;
  display: inline-block;
  vertical-align: middle;
}
.kpb-hist-bar-fill {
  height: 100%;
  background: #10b981;
  border-radius: 9999px;
}
.kpb-hist-shift {
  padding: 0.6rem 0.9rem;
  border-top: 1px solid var(--border);
  background: var(--background);
  display: flex;
  flex-direction: column;
  gap: 0.45rem;
}
.kpb-hist-shift-alloc {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.65rem;
  flex-wrap: wrap;
  padding: 0.28rem 0.45rem;
  border-radius: 0.375rem;
  background: var(--card);
  border: 1px solid var(--border);
  font-size: 0.78rem;
}
.kpb-hist-link {
  border: none;
  background: transparent;
  padding: 0;
  color: var(--foreground);
  font-weight: 500;
  cursor: pointer;
  text-align: left;
}
.kpb-hist-link:hover {
  text-decoration: underline;
  color: var(--primary);
}
.kpb-sidebar-nav-btn {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  padding: 0.45rem 0.65rem;
  border-radius: 0.375rem;
  border: 1px solid var(--border);
  background: var(--background);
  color: var(--foreground);
  font-size: 0.8125rem;
  font-weight: 500;
  cursor: pointer;
}
.kpb-sidebar-nav-btn:hover {
  background: var(--muted);
}
.kpb-sidebar-nav-btn.active {
  background: var(--primary);
  color: var(--primary-foreground);
  border-color: var(--primary);
}
@media (max-width: 640px) {
  .kpb-hist-kpi-grid {
    grid-template-columns: 1fr;
  }
}
`;

  function escapeHtml(str) {
    return String(str || "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;");
  }

  function stripFrontmatter(md) {
    const text = String(md || "");
    const m = text.match(/^---\r?\n([\s\S]*?)\r?\n---\r?\n?([\s\S]*)$/);
    if (!m) return { frontmatter: "", body: text };
    return { frontmatter: m[1].trim(), body: m[2].trim() };
  }

  function renderSimpleMarkdown(md) {
    const lines = String(md || "").split(/\r?\n/);
    let html = "";
    let inCode = false;
    let inList = false;
    for (let i = 0; i < lines.length; i++) {
      const line = lines[i];
      if (line.trim().startsWith("```")) {
        if (inList) { html += "</ul>"; inList = false; }
        if (!inCode) { html += "<pre><code>"; inCode = true; }
        else { html += "</code></pre>"; inCode = false; }
        continue;
      }
      if (inCode) {
        html += escapeHtml(line) + "\n";
        continue;
      }
      const trimmed = line.trim();
      if (!trimmed) {
        if (inList) { html += "</ul>"; inList = false; }
        continue;
      }
      if (trimmed.startsWith("### ")) {
        if (inList) { html += "</ul>"; inList = false; }
        html += "<h3>" + inlineMd(trimmed.slice(4)) + "</h3>";
      } else if (trimmed.startsWith("## ")) {
        if (inList) { html += "</ul>"; inList = false; }
        html += "<h2>" + inlineMd(trimmed.slice(3)) + "</h2>";
      } else if (trimmed.startsWith("# ")) {
        if (inList) { html += "</ul>"; inList = false; }
        html += "<h1>" + inlineMd(trimmed.slice(2)) + "</h1>";
      } else if (/^[-*]\s+/.test(trimmed)) {
        if (!inList) { html += "<ul>"; inList = true; }
        html += "<li>" + inlineMd(trimmed.replace(/^[-*]\s+/, "")) + "</li>";
      } else {
        if (inList) { html += "</ul>"; inList = false; }
        html += "<p>" + inlineMd(trimmed) + "</p>";
      }
    }
    if (inList) html += "</ul>";
    if (inCode) html += "</code></pre>";
    return html;
  }

  function inlineMd(text) {
    return escapeHtml(text)
      .replace(/`([^`]+)`/g, "<code>$1</code>")
      .replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>")
      .replace(/\*([^*]+)\*/g, "<em>$1</em>");
  }

  function elapsedMinutes(startedAt, capAt) {
    if (!startedAt) return 0;
    let endMs = Date.now();
    if (capAt) {
      const capMs = new Date(capAt).getTime();
      if (!Number.isNaN(capMs) && capMs < endMs) endMs = capMs;
    }
    const ms = endMs - new Date(startedAt).getTime();
    if (ms <= 0) return 0;
    const m = Math.round(ms / 60000);
    return m > 0 ? m : 1;
  }

  function minutesToFactHours(minutes) {
    if (!minutes || minutes <= 0) return 0;
    const hrs = Math.round((minutes / 60) * 100) / 100;
    return hrs <= 0 ? 0.02 : hrs;
  }

  function formatHours(minutes) {
    return `${minutesToFactHours(minutes).toFixed(2)} ч`;
  }

  function formatShortTime(iso) {
    if (!iso) return "";
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return "";
    const pad = (n) => String(n).padStart(2, "0");
    return `${pad(d.getDate())}.${pad(d.getMonth() + 1)} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
  }

  function formatDurationRU(minutes) {
    const m = Math.max(0, Math.round(Number(minutes) || 0));
    const hrs = Math.floor(m / 60);
    const rem = m % 60;
    if (hrs <= 0) return `${rem} мин`;
    if (rem === 0) return `${hrs} ч`;
    return `${hrs} ч ${rem} мин`;
  }

  function pluralizeRU(n, one, few, many) {
    const abs = Math.abs(Number(n) || 0) % 100;
    const last = abs % 10;
    if (abs >= 11 && abs <= 19) return `${n} ${many}`;
    if (last === 1) return `${n} ${one}`;
    if (last >= 2 && last <= 4) return `${n} ${few}`;
    return `${n} ${many}`;
  }

  function parseYMD(ymd) {
    const m = String(ymd || "").match(/^(\d{4})-(\d{2})-(\d{2})$/);
    if (!m) return null;
    return new Date(Date.UTC(parseInt(m[1], 10), parseInt(m[2], 10) - 1, parseInt(m[3], 10), 12, 0, 0));
  }

  function formatHistoryDayLabel(dateStr, todayDate) {
    const d = parseYMD(dateStr);
    if (!d) return String(dateStr || "");
    const today = parseYMD(todayDate);
    let prefix = "";
    if (today) {
      const diffDays = Math.round((today.getTime() - d.getTime()) / 86400000);
      if (diffDays === 0) prefix = "Сегодня";
      else if (diffDays === 1) prefix = "Вчера";
      else if (diffDays === 2) prefix = "Позавчера";
    }
    try {
      const sameYear = today && today.getUTCFullYear() === d.getUTCFullYear();
      const dateText = new Intl.DateTimeFormat("ru-RU", {
        day: "numeric",
        month: "long",
        year: sameYear ? undefined : "numeric",
        timeZone: "UTC",
      }).format(d);
      const wd = new Intl.DateTimeFormat("ru-RU", {
        weekday: "short",
        timeZone: "UTC",
      }).format(d).replace(/\.$/, "");
      return prefix ? `${prefix} · ${dateText} (${wd})` : `${dateText} (${wd})`;
    } catch (_) {
      return prefix ? `${prefix} · ${dateStr}` : dateStr;
    }
  }

  function formatDateInTZ(iso, tz) {
    if (!iso) return "";
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return "";
    try {
      return new Intl.DateTimeFormat("en-CA", {
        year: "numeric",
        month: "2-digit",
        day: "2-digit",
        timeZone: tz || undefined,
      }).format(d);
    } catch (_) {
      return iso.slice(0, 10);
    }
  }

  function formatDayMonthClock(iso, tz) {
    if (!iso) return "";
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return "";
    try {
      const dayPart = new Intl.DateTimeFormat("ru-RU", {
        day: "2-digit",
        month: "2-digit",
        timeZone: tz || undefined,
      }).format(d);
      return `${dayPart} ${formatClockTime(iso, tz)}`;
    } catch (_) {
      return formatShortTime(iso);
    }
  }

  function formatShiftRange(startedAt, stoppedAt, active, tz) {
    const startClock = formatClockTime(startedAt, tz);
    if (active || !stoppedAt) {
      return `${startClock} – сейчас`;
    }
    if (startedAt === stoppedAt) {
      return startClock;
    }
    const startDay = formatDateInTZ(startedAt, tz);
    const stopDay = formatDateInTZ(stoppedAt, tz);
    if (startDay && stopDay && startDay !== stopDay) {
      return `${formatDayMonthClock(startedAt, tz)} – ${formatDayMonthClock(stoppedAt, tz)}`;
    }
    return `${startClock} – ${formatClockTime(stoppedAt, tz)}`;
  }

  const WEEKDAYS = [
    { key: "mon", label: "Пн" },
    { key: "tue", label: "Вт" },
    { key: "wed", label: "Ср" },
    { key: "thu", label: "Чт" },
    { key: "fri", label: "Пт" },
    { key: "sat", label: "Сб" },
    { key: "sun", label: "Вс" },
  ];

  const COMMON_TIMEZONES = [
    "Europe/Moscow",
    "Europe/Kaliningrad",
    "Europe/Samara",
    "Asia/Yekaterinburg",
    "Asia/Omsk",
    "Asia/Krasnoyarsk",
    "Asia/Irkutsk",
    "Asia/Vladivostok",
    "Europe/Minsk",
    "Asia/Almaty",
    "Asia/Tbilisi",
    "Asia/Dubai",
    "Europe/Berlin",
    "UTC",
  ];

  function detectBrowserTimezone() {
    try {
      const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
      return tz || "Europe/Moscow";
    } catch (_) {
      return "Europe/Moscow";
    }
  }

  function formatClockTime(iso, tz) {
    if (!iso) return "";
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return "";
    try {
      return new Intl.DateTimeFormat("ru-RU", {
        hour: "2-digit",
        minute: "2-digit",
        hour12: false,
        timeZone: tz || undefined,
      }).format(d);
    } catch (_) {
      const pad = (n) => String(n).padStart(2, "0");
      return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
    }
  }

  function formatNextStartLabel(iso, tz) {
    if (!iso) return "";
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return "";
    const clock = formatClockTime(iso, tz);
    try {
      const dayFmt = new Intl.DateTimeFormat("en-CA", {
        year: "numeric",
        month: "2-digit",
        day: "2-digit",
        timeZone: tz || undefined,
      });
      const nowDay = dayFmt.format(new Date());
      const targetDay = dayFmt.format(d);
      if (nowDay === targetDay) return clock;
      const wd = new Intl.DateTimeFormat("ru-RU", {
        weekday: "short",
        timeZone: tz || undefined,
      }).format(d);
      const cap = wd ? wd.charAt(0).toUpperCase() + wd.slice(1).replace(/\.$/, "") : "";
      return cap ? `${cap} ${clock}` : clock;
    } catch (_) {
      return clock;
    }
  }

  function calcDayDurationLabel(day) {
    if (!day || !day.enabled) return "Вых.";
    const parse = (s) => {
      const m = String(s || "").match(/^(\d{1,2}):(\d{2})$/);
      if (!m) return null;
      return parseInt(m[1], 10) * 60 + parseInt(m[2], 10);
    };
    const st = parse(day.start);
    const en = parse(day.end);
    if (st === null || en === null || en <= st) return "Ошибка";
    const diff = en - st;
    const hrs = Math.round((diff / 60) * 10) / 10;
    return `${hrs} ч`;
  }

  function makeDefaultSchedule(tz) {
    return {
      enabled: true,
      timezone: tz || detectBrowserTimezone(),
      max_daily_minutes: 480,
      days: {
        mon: { enabled: true, start: "09:00", end: "18:00" },
        tue: { enabled: true, start: "09:00", end: "18:00" },
        wed: { enabled: true, start: "09:00", end: "18:00" },
        thu: { enabled: true, start: "09:00", end: "18:00" },
        fri: { enabled: true, start: "09:00", end: "18:00" },
        sat: { enabled: false, start: "10:00", end: "16:00" },
        sun: { enabled: false, start: "10:00", end: "16:00" },
      },
    };
  }

  function cloneSchedule(src) {
    const base = makeDefaultSchedule(src && src.timezone);
    const days = {};
    WEEKDAYS.forEach((w) => {
      const d = (src && src.days && src.days[w.key]) || base.days[w.key];
      days[w.key] = {
        enabled: !!d.enabled,
        start: d.start || "09:00",
        end: d.end || "18:00",
      };
    });
    return {
      enabled: src ? !!src.enabled : base.enabled,
      timezone: (src && src.timezone) || base.timezone,
      max_daily_minutes: src && typeof src.max_daily_minutes === "number" ? src.max_daily_minutes : base.max_daily_minutes,
      days,
    };
  }

  function computeShiftAllocations(totalMinutes, activities) {
    const acts = (activities || []).map((a) => Object.assign({}, a));
    if (acts.length === 0 || totalMinutes <= 0) return [];
    let totalEvents = 0;
    for (let i = 0; i < acts.length; i++) {
      if ((acts[i].events_count || 0) > 0) totalEvents += acts[i].events_count;
    }
    if (totalEvents === 0) totalEvents = acts.length;

    let allocated = 0;
    const rems = [];
    for (let i = 0; i < acts.length; i++) {
      const evCount = (acts[i].events_count || 0) > 0 ? acts[i].events_count : 1;
      const exact = (totalMinutes * evCount) / totalEvents;
      let mins = Math.floor(exact);
      if (mins === 0 && totalMinutes >= acts.length) mins = 1;
      acts[i].minutes = mins;
      acts[i].percent = Math.round((evCount / totalEvents) * 100);
      allocated += mins;
      rems.push({ idx: i, rem: exact - mins });
    }
    while (allocated < totalMinutes) {
      let best = 0;
      for (let i = 1; i < rems.length; i++) {
        if (rems[i].rem > rems[best].rem) best = i;
      }
      acts[rems[best].idx].minutes++;
      rems[best].rem = -1;
      allocated++;
    }
    while (allocated > totalMinutes) {
      let best = -1;
      for (let i = 0; i < acts.length; i++) {
        if (acts[i].minutes > 1 && (best === -1 || acts[i].minutes > acts[best].minutes)) {
          best = i;
        }
      }
      if (best === -1) break;
      acts[best].minutes--;
      allocated--;
    }
    return acts;
  }

  let activeTimerStoreCleanup = null;

  window.registerKandevPlugin(PLUGIN_ID, {
    initialize(registry, host) {
      if (activeTimerStoreCleanup) {
        activeTimerStoreCleanup();
        activeTimerStoreCleanup = null;
      }
      if (!document.getElementById(STYLE_ID)) {
        const styleEl = document.createElement("style");
        styleEl.id = STYLE_ID;
        styleEl.textContent = STYLES;
        document.head.appendChild(styleEl);
      }

      const React = host.React;
      const h = React.createElement;
      const { useState, useEffect, useCallback, useMemo, useRef } = React;
      const UI = host.ui || {};

      function getWsId() {
        return host.context.getActiveWorkspaceId() || host.context.getWorkspaceIds()[0] || "";
      }

      async function callAction(key, body) {
        const wsId = getWsId();
        return host.api.invokeAction(key, {
          workspaceId: wsId,
          body: body || {},
        });
      }

      function makeUUID() {
        try {
          if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
            return crypto.randomUUID();
          }
        } catch (_) {}
        return "xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx".replace(/[xy]/g, (c) => {
          const r = (Math.random() * 16) | 0;
          const v = c === "x" ? r : (r & 0x3) | 0x8;
          return v.toString(16);
        });
      }

      // Compatibility wrapper: when plugin binary/UI is hot-updated without restarting Kandev,
      // Kandev's in-memory action allowlist may not yet include newly added action keys;
      // fall back transparently to the existing `blago.time.manual` action with `op`.
      let useTimeManualFallback = false;
      async function callTimeAction(primaryKey, op, body) {
        if (useTimeManualFallback) {
          return callAction("blago.time.manual", Object.assign({ op }, body || {}));
        }
        try {
          return await callAction(primaryKey, body || {});
        } catch (err) {
          const msg = String((err && err.message) || err || "").toLowerCase();
          if ((err && err.status === 404) || msg.includes("not found") || msg.includes("404") || msg.includes("unknown action") || msg.includes("not registered")) {
            useTimeManualFallback = true;
            return callAction("blago.time.manual", Object.assign({ op }, body || {}));
          }
          throw err;
        }
      }

      // Shared Master Timer store so main-top-bar and /blago stay synchronized
      const timerStore = (() => {
        let state = {
          me: null,
          activeTimer: null,
          tick: 0,
          scheduleModalOpen: false,
          scheduleModalTab: "schedule",
          historyComponentFilter: "",
          modalHostId: "",
          pendingBlagoView: null,
        };
        let lastRefreshAt = 0;
        let pollId = null;
        let tickId = null;
        let nextHostSeq = 1;
        const modalHosts = [];
        const listeners = new Set();

        const emit = () => {
          listeners.forEach((fn) => {
            try { fn(state); } catch (_) {}
          });
        };

        const registerModalHost = () => {
          const id = `mh-${nextHostSeq++}`;
          modalHosts.push(id);
          if (!state.modalHostId || !modalHosts.includes(state.modalHostId)) {
            state = Object.assign({}, state, { modalHostId: modalHosts[modalHosts.length - 1] });
            emit();
          }
          return {
            id,
            unregister: () => {
              const idx = modalHosts.indexOf(id);
              if (idx >= 0) modalHosts.splice(idx, 1);
              if (state.modalHostId === id || !modalHosts.includes(state.modalHostId)) {
                const nextOwner = modalHosts[modalHosts.length - 1] || "";
                state = Object.assign({}, state, { modalHostId: nextOwner });
                emit();
              }
            },
          };
        };

        const refresh = async () => {
          lastRefreshAt = Date.now();
          try {
            const [m, t] = await Promise.all([
              callAction("blago.me"),
              callAction("blago.time.active"),
            ]);
            state = Object.assign({}, state, { me: m, activeTimer: t });
            emit();
          } catch (_) {
            // ignore transient poll errors
          }
        };

        const refreshIfStale = (maxAgeMs) => {
          if (Date.now() - lastRefreshAt >= maxAgeMs) {
            refresh();
          }
        };

        const setActiveTimer = (t) => {
          lastRefreshAt = Date.now();
          state = Object.assign({}, state, { activeTimer: t });
          emit();
        };

        const openModalWithTab = (tab, preferredHostId, componentId) => {
          const owner = (preferredHostId && modalHosts.includes(preferredHostId))
            ? preferredHostId
            : (modalHosts[modalHosts.length - 1] || state.modalHostId);
          state = Object.assign({}, state, {
            scheduleModalOpen: true,
            scheduleModalTab: tab || "schedule",
            historyComponentFilter: componentId || "",
            modalHostId: owner,
          });
          emit();
          refreshIfStale(3000);
        };

        const openScheduleModal = (preferredHostId) => {
          openModalWithTab("schedule", preferredHostId, "");
        };

        const openHistoryModal = (preferredHostId, componentId) => {
          openModalWithTab("history", preferredHostId, componentId || "");
        };

        const setScheduleModalTab = (tab) => {
          state = Object.assign({}, state, { scheduleModalTab: tab || "schedule" });
          emit();
        };

        const closeScheduleModal = () => {
          state = Object.assign({}, state, { scheduleModalOpen: false });
          emit();
        };

        const openFullHistoryPage = (componentId) => {
          state = Object.assign({}, state, {
            scheduleModalOpen: false,
            pendingBlagoView: { mode: "time_history", componentId: componentId || "", seq: Date.now() },
          });
          emit();
          host.navigate("/blago");
        };

        const openComponentPage = (componentId) => {
          state = Object.assign({}, state, {
            scheduleModalOpen: false,
            pendingBlagoView: { mode: "component", componentId: componentId || "", seq: Date.now() },
          });
          emit();
          host.navigate("/blago");
        };

        const consumePendingBlagoView = () => {
          const pending = state.pendingBlagoView;
          if (!pending) return null;
          state = Object.assign({}, state, { pendingBlagoView: null });
          emit();
          return pending;
        };

        const stopIntervals = () => {
          if (pollId) { clearInterval(pollId); pollId = null; }
          if (tickId) { clearInterval(tickId); tickId = null; }
        };

        const ensureIntervals = () => {
          if (!pollId) pollId = setInterval(refresh, 15000);
          if (!tickId) {
            tickId = setInterval(() => {
              state = Object.assign({}, state, { tick: state.tick + 1 });
              emit();
            }, 30000);
          }
        };

        const subscribe = (fn) => {
          listeners.add(fn);
          ensureIntervals();
          if (lastRefreshAt === 0 || Date.now() - lastRefreshAt > 5000) {
            refresh();
          }
          return () => {
            listeners.delete(fn);
            if (listeners.size === 0) stopIntervals();
          };
        };

        const destroy = () => {
          listeners.clear();
          modalHosts.length = 0;
          stopIntervals();
        };

        return {
          getState: () => state,
          subscribe,
          refresh,
          refreshIfStale,
          setActiveTimer,
          openScheduleModal,
          openHistoryModal,
          setScheduleModalTab,
          closeScheduleModal,
          openFullHistoryPage,
          openComponentPage,
          consumePendingBlagoView,
          registerModalHost,
          destroy,
        };
      })();
      activeTimerStoreCleanup = timerStore.destroy;

      function useMasterTimerState() {
        const [snap, setSnap] = useState(() => timerStore.getState());
        useEffect(() => {
          setSnap(timerStore.getState());
          return timerStore.subscribe(setSnap);
        }, []);
        return snap;
      }

      function renderTooltip(triggerEl, contentEl) {
        if (UI.Tooltip && UI.TooltipTrigger && UI.TooltipContent) {
          const tip = h(
            UI.Tooltip,
            null,
            h(UI.TooltipTrigger, { asChild: true }, triggerEl),
            h(
              UI.TooltipContent,
              {
                side: "bottom",
                align: "end",
                sideOffset: 6,
                style: { maxWidth: "360px", padding: "0.625rem 0.75rem", textAlign: "left" },
              },
              contentEl
            )
          );
          return UI.TooltipProvider
            ? h(UI.TooltipProvider, { delayDuration: 100 }, tip)
            : tip;
        }
        return triggerEl;
      }

      function MasterTimerControl(props) {
        const onStopped = props && props.onStopped;
        const snap = useMasterTimerState();
        const me = snap.me;
        const activeTimer = snap.activeTimer;
        const [busy, setBusy] = useState(false);
        const [hostId, setHostId] = useState("");

        useEffect(() => {
          const reg = timerStore.registerModalHost();
          setHostId(reg.id);
          return reg.unregister;
        }, []);

        const withModal = (el) => {
          if (!el) return null;
          if (hostId && snap.modalHostId === hostId) {
            return h(React.Fragment, null, el, h(MasterScheduleModal));
          }
          return el;
        };

        const sched = activeTimer && activeTimer.schedule;
        const tz = (sched && sched.timezone) || detectBrowserTimezone();
        const configured = !!(activeTimer && activeTimer.schedule_configured);
        const isPaused = !!(activeTimer && activeTimer.is_paused);
        const workedToday = (activeTimer && activeTimer.worked_today_minutes) || 0;
        const maxDaily = (sched && sched.max_daily_minutes) || 0;
        const dailyLimitReached = !!(activeTimer && activeTimer.daily_limit_reached);
        const nextAutoStart = (activeTimer && activeTimer.next_auto_start_at) || "";

        const openSchedule = (e) => {
          if (e) e.stopPropagation();
          timerStore.openScheduleModal(hostId);
        };

        const openHistory = (e) => {
          if (e) e.stopPropagation();
          timerStore.openHistoryModal(hostId, "");
        };

        const startGlobalShift = async (e) => {
          e.stopPropagation();
          if (busy) return;
          if (!configured) {
            timerStore.openScheduleModal(hostId);
            return;
          }
          setBusy(true);
          try {
            const res = await callAction("blago.time.start", { component_id: "__global__" });
            timerStore.setActiveTimer(res);
            const stopClock = res && res.active_shift && res.active_shift.auto_stop_at
              ? formatClockTime(res.active_shift.auto_stop_at, tz)
              : "";
            host.toast.success(
              stopClock
                ? `Смена Мастера запущена (автостоп в ${stopClock})`
                : "Смена Мастера запущена — время распределится автоматически"
            );
          } catch (err) {
            host.toast.error(err.message || "Не удалось запустить таймер");
          } finally {
            setBusy(false);
          }
        };

        const resumeShift = async (e) => {
          e.stopPropagation();
          if (busy) return;
          setBusy(true);
          try {
            const res = await callTimeAction("blago.time.resume", "resume", { start_now: true });
            timerStore.setActiveTimer(res);
            host.toast.success("Пауза снята — смена Мастера возобновлена");
          } catch (err) {
            host.toast.error(err.message || "Не удалось снять паузу");
          } finally {
            setBusy(false);
          }
        };

        const pauseOrStopActive = async (e) => {
          e.stopPropagation();
          if (busy) return;
          setBusy(true);
          if (activeTimer && activeTimer.active_shift) {
            try {
              const res = await callTimeAction("blago.time.pause", "pause", {
                mode: "today",
                note: "",
              });
              const stopRes = res && res.stop_result;
              const allocs = (stopRes && stopRes.allocations) || [];
              const wasPaused = !!(res && res.timer && res.timer.is_paused);
              const pauseClock = wasPaused && res.timer.schedule && res.timer.schedule.paused_until
                ? formatClockTime(res.timer.schedule.paused_until, tz)
                : "";
              const pauseSuffix = pauseClock ? ` · пауза до ${pauseClock}` : "";
              if (allocs.length === 0) {
                host.toast.info(
                  `${wasPaused ? "Смена на паузе" : "Смена остановлена"} (${(stopRes && stopRes.total_minutes) || 0} мин): активности по задачам не было${pauseSuffix}`
                );
              } else {
                const summary = allocs
                  .filter((a) => (a.minutes || 0) > 0)
                  .map((a) => {
                    const label = a.blago_issue_id
                      ? `${a.blago_issue_id}${a.blago_issue_title ? ` ${a.blago_issue_title}` : ""}`
                      : `#${a.component_blago_id}${a.component_title ? ` ${a.component_title}` : ""}`;
                    return `${label} (${a.minutes}м / ${formatHours(a.minutes)})`;
                  })
                  .join(", ");
                host.toast.success(`Смена ${stopRes.total_minutes} мин распределена: ${summary}${pauseSuffix}`);
              }
              if (res && res.timer) {
                timerStore.setActiveTimer(res.timer);
              } else {
                await timerStore.refresh();
              }
              if (onStopped) onStopped(stopRes);
            } catch (err) {
              host.toast.error(err.message || "Не удалось поставить смену на паузу");
            } finally {
              setBusy(false);
            }
            return;
          }
          if (!activeTimer || !activeTimer.active_log) {
            setBusy(false);
            return;
          }
          try {
            await callAction("blago.time.stop", {
              component_id: activeTimer.active_log.component_blago_id,
              note: "Остановлен из верхней панели",
            });
            host.toast.success("Время Мастера зафиксировано");
            await timerStore.refresh();
            if (onStopped) onStopped(null);
          } catch (err) {
            host.toast.error(err.message || "Не удалось остановить таймер");
          } finally {
            setBusy(false);
          }
        };

        const schedBtn = h(
          "button",
          {
            type: "button",
            className: "kpb-chip kpb-chip-icon",
            disabled: busy,
            title: "Настроить рабочий график Мастера",
            onClick: openSchedule,
          },
          "📅"
        );

        const histBtn = h(
          "button",
          {
            type: "button",
            className: "kpb-chip kpb-chip-icon",
            disabled: busy,
            title: "История распределения времени Мастера по дням и задачам",
            onClick: openHistory,
          },
          "📊"
        );

        const shift = activeTimer && activeTimer.active_shift;
        const activeLog = activeTimer && activeTimer.active_log;
        const autoMode = !!(sched && sched.enabled);

        useEffect(() => {
          if (!shift || !shift.auto_stop_at) return;
          const stopMs = new Date(shift.auto_stop_at).getTime();
          if (!Number.isNaN(stopMs) && Date.now() >= stopMs) {
            timerStore.refreshIfStale(3000);
          }
        }, [shift && shift.auto_stop_at, snap.tick]);

        if (shift) {
          const totalMins = elapsedMinutes(shift.started_at, shift.auto_stop_at);
          const shiftActs = (activeTimer && activeTimer.activities) || [];
          const allocs = computeShiftAllocations(totalMins, shiftActs);
          const totalEvents = shiftActs.reduce((acc, a) => acc + (a.events_count || 0), 0);
          const stopClock = shift.auto_stop_at ? formatClockTime(shift.auto_stop_at, tz) : "";
          const todayWithActive = workedToday + totalMins;
          const actionIcon = autoMode ? "⏸" : "■";

          const fallbackTitle = allocs.length > 0
            ? `Распределение (${totalMins} мин${stopClock ? `, автостоп в ${stopClock}` : ""}): ` +
              allocs.map((a) => {
                const label = a.blago_issue_id
                  ? `${a.blago_issue_id} ${a.blago_issue_title || ""}`.trim()
                  : `#${a.component_blago_id} ${a.component_title || ""}`.trim();
                return `${label} — ${a.minutes} мин (${formatHours(a.minutes)})`;
              }).join("; ")
            : `Смена Мастера (${totalMins} мин${stopClock ? `, автостоп в ${stopClock}` : ""}). Нажмите, чтобы ${autoMode ? "поставить на паузу" : "остановить"}.`;

          const chipLabel = stopClock
            ? `${actionIcon} ${totalMins}м · до ${stopClock}`
            : `${actionIcon} ${totalMins}м${shiftActs.length > 0 ? ` (${shiftActs.length} зад.)` : ""}`;

          const btn = h(
            "button",
            {
              type: "button",
              className: "kpb-chip kpb-chip-timer",
              disabled: busy,
              title: UI.Tooltip ? undefined : fallbackTitle,
              onMouseEnter: () => timerStore.refreshIfStale(3000),
              onClick: pauseOrStopActive,
            },
            chipLabel
          );

          const tipContent = h(
            "div",
            { className: "kpb-timer-tip" },
            h(
              "div",
              { className: "kpb-timer-tip-head" },
              h("span", null, shift.source === "auto" ? "Смена Мастера (авто)" : "Смена Мастера"),
              h("span", { style: { color: "#10b981", fontVariantNumeric: "tabular-nums" } }, `${totalMins} мин (${formatHours(totalMins)})`)
            ),
            h(
              "div",
              { style: { color: "var(--muted-foreground)", fontSize: "0.72rem" } },
              [
                stopClock ? `Автостоп в ${stopClock}` : null,
                maxDaily > 0 ? `Сегодня: ${todayWithActive} / ${maxDaily} мин` : `Сегодня: ${todayWithActive} мин`,
              ].filter(Boolean).join(" · ")
            ),
            allocs.length === 0
              ? h("div", { style: { color: "var(--muted-foreground)" } }, "Активности по задачам пока нет — при остановке время не будет списано.")
              : h(
                  "div",
                  { className: "kpb-timer-tip-list" },
                  allocs.map((a, idx) =>
                    h(
                      "div",
                      { key: a.blago_issue_id || a.activity_key || `${a.component_blago_id}-${idx}`, className: "kpb-timer-tip-row", style: { alignItems: "flex-start" } },
                      h(
                        "div",
                        { style: { minWidth: 0, flex: 1, display: "flex", flexDirection: "column", gap: "0.1rem" } },
                        a.blago_issue_id
                          ? h(
                              "span",
                              { className: "kpb-timer-tip-name" },
                              `${a.blago_issue_id}${a.blago_issue_title ? ` · ${a.blago_issue_title}` : ""}`
                            )
                          : h(
                              "span",
                              { className: "kpb-timer-tip-name", style: { color: "var(--muted-foreground)" } },
                              `Без привязанной задачи (#${a.component_blago_id})`
                            ),
                        h(
                          "span",
                          { style: { fontSize: "0.68rem", color: "var(--muted-foreground)", overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" } },
                          [
                            `#${a.component_blago_id}${a.component_title ? ` ${a.component_title}` : ""}`,
                            a.blago_issue_status || null,
                          ].filter(Boolean).join(" · ")
                        )
                      ),
                      h(
                        "span",
                        { className: "kpb-timer-tip-val" },
                        `${a.minutes} мин`,
                        h("span", { className: "kpb-timer-tip-meta" }, `(${formatHours(a.minutes)} · ${a.percent}%)`)
                      )
                    )
                  )
                ),
            h(
              "div",
              { className: "kpb-timer-tip-foot" },
              allocs.length > 0
                ? `По событиям: ${totalEvents} · Нажмите, чтобы ${autoMode ? "поставить на паузу" : "остановить"} и зафиксировать`
                : autoMode
                  ? "Нажмите, чтобы поставить смену на паузу"
                  : "Нажмите, чтобы остановить смену"
            )
          );

          return withModal(h(
            "div",
            { className: "kpb-row", style: { gap: "0.25rem", flexWrap: "nowrap" } },
            renderTooltip(btn, tipContent),
            histBtn,
            schedBtn
          ));
        }

        if (activeLog) {
          const mins = elapsedMinutes(activeLog.started_at);
          const compLabel = `#${activeLog.component_blago_id}${activeTimer.component_title ? ` ${activeTimer.component_title}` : ""}`;
          const btn = h(
            "button",
            {
              type: "button",
              className: "kpb-chip kpb-chip-timer",
              title: UI.Tooltip ? undefined : `Таймер на ${compLabel}: ${mins} мин. Нажмите, чтобы остановить.`,
              onMouseEnter: () => timerStore.refreshIfStale(3000),
              onClick: pauseOrStopActive,
            },
            `■ Стоп · #${activeLog.component_blago_id} · ${mins}м`
          );
          const tipContent = h(
            "div",
            { className: "kpb-timer-tip" },
            h(
              "div",
              { className: "kpb-timer-tip-head" },
              h("span", null, "Таймер компонента"),
              h("span", { style: { color: "#10b981", fontVariantNumeric: "tabular-nums" } }, `${mins} мин (${formatHours(mins)})`)
            ),
            h("div", null, compLabel),
            h("div", { className: "kpb-timer-tip-foot" }, "Нажмите, чтобы остановить и записать")
          );
          return withModal(h(
            "div",
            { className: "kpb-row", style: { gap: "0.25rem", flexWrap: "nowrap" } },
            renderTooltip(btn, tipContent),
            histBtn
          ));
        }

        if (me && me.linked) {
          if (!configured) {
            const btn = h(
              "button",
              {
                type: "button",
                className: "kpb-chip kpb-chip-warn",
                disabled: busy,
                title: UI.Tooltip ? undefined : "Настройте рабочий график Мастера для автоучёта времени",
                onClick: openSchedule,
              },
              "📅 Настроить график"
            );
            const tipContent = h(
              "div",
              { className: "kpb-timer-tip" },
              h("div", { style: { fontWeight: 600 } }, "Рабочий график не настроен"),
              h("div", { style: { color: "var(--muted-foreground)" } }, "Укажите рабочие дни, часы и дневной лимит — смена Мастера будет запускаться и останавливаться автоматически.")
            );
            return withModal(h(
              "div",
              { className: "kpb-row", style: { gap: "0.25rem", flexWrap: "nowrap" } },
              renderTooltip(btn, tipContent),
              histBtn
            ));
          }

          if (isPaused) {
            const pauseUntilClock = sched && sched.paused_until ? formatClockTime(sched.paused_until, tz) : "";
            const nextLabel = formatNextStartLabel(nextAutoStart, tz);
            const btn = h(
              "button",
              {
                type: "button",
                className: "kpb-chip kpb-chip-warn",
                disabled: busy,
                title: UI.Tooltip ? undefined : `Смена на паузе${pauseUntilClock ? ` до ${pauseUntilClock}` : ""}. Нажмите, чтобы продолжить.`,
                onClick: resumeShift,
              },
              "▶ Пауза · продолжить"
            );
            const tipContent = h(
              "div",
              { className: "kpb-timer-tip" },
              h("div", { style: { fontWeight: 600 } }, pauseUntilClock ? `Смена на паузе (до ${pauseUntilClock})` : "Смена на паузе"),
              h(
                "div",
                { style: { color: "var(--muted-foreground)" } },
                [
                  maxDaily > 0 ? `Сегодня учтено: ${workedToday} / ${maxDaily} мин` : `Сегодня учтено: ${workedToday} мин`,
                  nextLabel ? `Следующий автозапуск: ${nextLabel}` : null,
                ].filter(Boolean).join(" · ")
              ),
              h("div", { className: "kpb-timer-tip-foot" }, "Нажмите, чтобы возобновить смену сейчас")
            );
            return withModal(h(
              "div",
              { className: "kpb-row", style: { gap: "0.25rem", flexWrap: "nowrap" } },
              renderTooltip(btn, tipContent),
              histBtn,
              schedBtn
            ));
          }

          if (sched && sched.enabled) {
            const nextLabel = formatNextStartLabel(nextAutoStart, tz);
            const mainLabel = dailyLimitReached
              ? `✓ Лимит · ${formatHours(workedToday)}`
              : nextLabel
                ? `🕒 Авто · ${nextLabel}`
                : "🕒 Авто-график";
            const btn = h(
              "button",
              {
                type: "button",
                className: "kpb-chip",
                disabled: busy,
                title: UI.Tooltip ? undefined : `Авторежим по графику. ${nextLabel ? `Старт: ${nextLabel}` : ""}`,
                onClick: openSchedule,
              },
              mainLabel
            );
            const tipContent = h(
              "div",
              { className: "kpb-timer-tip" },
              h("div", { style: { fontWeight: 600 } }, dailyLimitReached ? "Дневной лимит выполнен" : "Авторежим по графику"),
              h(
                "div",
                { style: { color: "var(--muted-foreground)" } },
                [
                  maxDaily > 0 ? `Сегодня: ${workedToday} / ${maxDaily} мин` : `Сегодня: ${workedToday} мин`,
                  nextLabel ? `Следующий запуск: ${nextLabel}` : null,
                ].filter(Boolean).join(" · ")
              ),
              h("div", { className: "kpb-timer-tip-foot" }, "Нажмите, чтобы изменить график · 📊 — история распределения")
            );
            const manualBtn = !dailyLimitReached
              ? h(
                  "button",
                  {
                    type: "button",
                    className: "kpb-chip kpb-chip-icon",
                    disabled: busy,
                    title: "Запустить смену вручную сейчас (с автостопом по лимиту)",
                    onClick: startGlobalShift,
                  },
                  "▶"
                )
              : null;
            return withModal(h(
              "div",
              { className: "kpb-row", style: { gap: "0.25rem", flexWrap: "nowrap" } },
              renderTooltip(btn, tipContent),
              histBtn,
              manualBtn
            ));
          }

          const btn = h(
            "button",
            {
              type: "button",
              className: "kpb-chip",
              disabled: busy,
              title: UI.Tooltip ? undefined : (dailyLimitReached ? "Дневной лимит выполнен. Нажмите, чтобы изменить график." : "Запустить смену Мастера (с автостопом по графику/лимиту)"),
              onClick: dailyLimitReached ? openSchedule : startGlobalShift,
            },
            dailyLimitReached ? `✓ Лимит · ${formatHours(workedToday)}` : "▶ Старт"
          );
          const tipContent = h(
            "div",
            { className: "kpb-timer-tip" },
            h("div", { style: { fontWeight: 600 } }, dailyLimitReached ? "Дневной лимит выполнен" : "Таймер Мастера (ручной режим)"),
            h(
              "div",
              { style: { color: "var(--muted-foreground)" } },
              maxDaily > 0
                ? `Автозапуск выключен. Автостоп сработает по лимиту (${workedToday} / ${maxDaily} мин).`
                : "Автозапуск выключен. Время распределится по компонентам пропорционально активности."
            )
          );
          return withModal(h(
            "div",
            { className: "kpb-row", style: { gap: "0.25rem", flexWrap: "nowrap" } },
            renderTooltip(btn, tipContent),
            histBtn,
            schedBtn
          ));
        }

        return null;
      }

      function MasterTimeHistoryView(props) {
        const compact = !!(props && props.compact);
        const initialComponentId = (props && props.initialComponentId) || "";
        const onSelectComponent = props && props.onSelectComponent;
        const onOpenFullPage = props && props.onOpenFullPage;
        const onOpenSchedule = props && props.onOpenSchedule;
        const snap = useMasterTimerState();
        const activeTimer = snap.activeTimer;

        const [daysLimit, setDaysLimit] = useState(14);
        const [compFilter, setCompFilter] = useState(initialComponentId);
        const [history, setHistory] = useState(null);
        const [loading, setLoading] = useState(true);
        const [errMsg, setErrMsg] = useState("");
        const [retryingId, setRetryingId] = useState("");
        const [expandedDays, setExpandedDays] = useState({});
        const [assignIssueByLog, setAssignIssueByLog] = useState({});

        useEffect(() => {
          setCompFilter(initialComponentId || "");
        }, [initialComponentId]);

        const loadHistory = useCallback(async (targetDays) => {
          setLoading(true);
          setErrMsg("");
          try {
            const d = typeof targetDays === "number" ? targetDays : daysLimit;
            const res = await callTimeAction("blago.time.history", "history", { days: d });
            setHistory(res);
          } catch (err) {
            setErrMsg((err && err.message) || "Не удалось загрузить историю распределения времени");
          } finally {
            setLoading(false);
          }
        }, [daysLimit]);

        const refreshKey = activeTimer
          ? `${activeTimer.worked_today_minutes || 0}:${(activeTimer.active_shift && activeTimer.active_shift.id) || ""}:${(activeTimer.active_log && activeTimer.active_log.id) || ""}`
          : "";

        useEffect(() => {
          loadHistory(daysLimit);
        }, [daysLimit, refreshKey]);

        const handleRetrySync = async (logId, overrideIssueId) => {
          if (!logId || retryingId) return;
          setRetryingId(logId);
          try {
            const payload = { log_id: logId };
            if (overrideIssueId) payload.issue_id = overrideIssueId;
            await callTimeAction("blago.time.retry_sync", "retry_sync", payload);
            host.toast.success("Начисление отправлено в Благорост");
            await loadHistory(daysLimit);
          } catch (err) {
            host.toast.error((err && err.message) || "Не удалось отправить запись в Благорост");
          } finally {
            setRetryingId("");
          }
        };

        const tz = (history && history.timezone) || (activeTimer && activeTimer.schedule && activeTimer.schedule.timezone) || detectBrowserTimezone();
        const todayDate = (history && history.today_date) || formatDateInTZ(new Date().toISOString(), tz);
        const allComponents = (history && history.summary && history.summary.by_component) || [];
        const issueOptions = (history && history.issue_options) || [];

        const filteredView = useMemo(() => {
          if (!history) return null;
          const daysList = history.days || [];
          if (!compFilter) {
            return { summary: history.summary || {}, days: daysList };
          }
          const outDays = [];
          const summary = {
            total_days: 0,
            total_shifts: 0,
            total_manual: 0,
            total_minutes: 0,
            allocated_minutes: 0,
            synced_minutes: 0,
            unsynced_count: 0,
            by_component: [],
            by_issue: [],
          };
          const compAgg = {};
          const issueAgg = {};

          daysList.forEach((day) => {
            const matchedEntries = [];
            let dayTotal = 0;
            let dayAlloc = 0;
            let daySynced = 0;
            let dayUnsynced = 0;
            let dayShifts = 0;
            let dayManual = 0;
            let dayHasActive = false;

            (day.entries || []).forEach((entry) => {
              const allocs = (entry.allocations || []).filter((a) => a.component_blago_id === compFilter);
              if (allocs.length === 0) return;
              let eAlloc = 0;
              let eSynced = 0;
              let eUnsynced = 0;
              allocs.forEach((a) => {
                eAlloc += a.minutes || 0;
                if (a.synced_to_blago) eSynced += a.minutes || 0;
                else if (!a.pending && (a.minutes || 0) > 0) eUnsynced++;
              });
              matchedEntries.push(Object.assign({}, entry, {
                allocations: allocs,
                allocated_minutes: eAlloc,
                synced_minutes: eSynced,
                unsynced_count: eUnsynced,
              }));
              dayTotal += entry.total_minutes || 0;
              dayAlloc += eAlloc;
              daySynced += eSynced;
              dayUnsynced += eUnsynced;
              if (entry.kind === "shift") dayShifts++;
              else dayManual++;
              if (entry.active) dayHasActive = true;
            });

            if (matchedEntries.length === 0) return;

            const dayComps = (day.components || []).filter((c) => c.component_blago_id === compFilter);
            dayComps.forEach((c) => {
              if (!compAgg[c.component_blago_id]) {
                compAgg[c.component_blago_id] = Object.assign({}, c, { minutes: 0, synced_minutes: 0, unsynced_count: 0, events_count: 0 });
              }
              compAgg[c.component_blago_id].minutes += c.minutes || 0;
              compAgg[c.component_blago_id].synced_minutes += c.synced_minutes || 0;
              compAgg[c.component_blago_id].unsynced_count += c.unsynced_count || 0;
              compAgg[c.component_blago_id].events_count += c.events_count || 0;
            });

            const dayIssuesRaw = (day.issues || []).filter((iss) => iss.component_blago_id === compFilter);
            const dayIssues = dayIssuesRaw.map((iss) => Object.assign({}, iss, {
              percent: dayAlloc > 0 ? Math.round(((iss.minutes || 0) * 100) / dayAlloc) : 0,
            }));
            dayIssues.forEach((iss) => {
              const key = iss.blago_issue_id || `__unassigned__:${iss.component_blago_id}`;
              if (!issueAgg[key]) {
                issueAgg[key] = Object.assign({}, iss, { minutes: 0, synced_minutes: 0, unsynced_count: 0, events_count: 0, has_pending: false });
              }
              issueAgg[key].minutes += iss.minutes || 0;
              issueAgg[key].synced_minutes += iss.synced_minutes || 0;
              issueAgg[key].unsynced_count += iss.unsynced_count || 0;
              issueAgg[key].events_count += iss.events_count || 0;
              if (iss.has_pending) issueAgg[key].has_pending = true;
            });

            outDays.push(Object.assign({}, day, {
              total_shift_minutes: dayTotal,
              allocated_minutes: dayAlloc,
              synced_minutes: daySynced,
              unsynced_count: dayUnsynced,
              shifts_count: dayShifts,
              manual_count: dayManual,
              has_active_shift: dayHasActive,
              components: dayComps,
              issues: dayIssues,
              entries: matchedEntries,
            }));

            summary.total_days++;
            summary.total_shifts += dayShifts;
            summary.total_manual += dayManual;
            summary.total_minutes += dayTotal;
            summary.allocated_minutes += dayAlloc;
            summary.synced_minutes += daySynced;
            summary.unsynced_count += dayUnsynced;
          });

          summary.by_component = Object.values(compAgg).map((c) => Object.assign({}, c, {
            hours: minutesToFactHours(c.minutes),
            percent: 100,
          }));
          summary.by_issue = Object.values(issueAgg)
            .map((iss) => Object.assign({}, iss, {
              hours: minutesToFactHours(iss.minutes),
              percent: summary.allocated_minutes > 0 ? Math.round((iss.minutes * 100) / summary.allocated_minutes) : 0,
            }))
            .sort((a, b) => (b.minutes || 0) - (a.minutes || 0));
          return { summary, days: outDays };
        }, [history, compFilter]);

        const summary = (filteredView && filteredView.summary) || {};
        const days = (filteredView && filteredView.days) || [];
        const periodOptions = [
          { value: 7, label: "7 дней" },
          { value: 14, label: "14 дней" },
          { value: 30, label: "30 дней" },
          { value: 0, label: "Всё время" },
        ];

        const toggleDayDetails = (dateKey, defaultOpen) => {
          setExpandedDays((prev) => {
            const cur = Object.prototype.hasOwnProperty.call(prev, dateKey) ? prev[dateKey] : defaultOpen;
            return Object.assign({}, prev, { [dateKey]: !cur });
          });
        };

        const renderIssueStatusBadge = (status) => {
          const st = String(status || "").toUpperCase();
          if (!st) return null;
          let cls = "kpb-badge";
          if (st === "DONE") cls = "kpb-badge kpb-badge-ok";
          else if (st === "ON_REVIEW") cls = "kpb-badge kpb-badge-warn";
          else if (st === "IN_PROGRESS") cls = "kpb-badge kpb-badge-info";
          return h("span", { className: cls, title: st === "DONE" ? "Задача завершена — часы доступны к коммиту в Благоросте" : "Часы станут доступны к коммиту после перевода задачи в DONE" }, st);
        };

        const renderSyncBadge = (alloc) => {
          if (alloc.pending) {
            return h("span", { className: "kpb-badge kpb-badge-info", title: "Смена ещё идёт — время начислится после остановки или автостопа" }, "● Прогноз");
          }
          if (alloc.synced_to_blago) {
            return h("span", { className: "kpb-badge kpb-badge-ok", title: "Фактические часы отправлены в Благорост (blago push)" }, "✓ В Благоросте");
          }
          const compOptions = issueOptions.filter((o) => !alloc.component_blago_id || o.component_id === alloc.component_blago_id);
          const pickedIssue = assignIssueByLog[alloc.log_id] || alloc.blago_issue_id || (compOptions[0] && compOptions[0].id) || "";
          const needsIssuePick = !alloc.blago_issue_id && compOptions.length > 0;
          return h(
            "div",
            { className: "kpb-row", style: { gap: "0.3rem", flexWrap: "nowrap" } },
            h("span", { className: "kpb-badge kpb-badge-err", title: alloc.blago_issue_id ? "Запись сохранена локально, но не отправлена в Благорост" : "Для записи не определена задача Благороста — выберите задачу и отправьте" }, alloc.blago_issue_id ? "⏳ Не отправлено" : "⏳ Выберите задачу"),
            needsIssuePick && alloc.log_id
              ? h(
                  "select",
                  {
                    className: "kpb-select",
                    style: { width: "170px", padding: "0.18rem 0.35rem", fontSize: "0.72rem" },
                    value: pickedIssue,
                    onChange: (e) => setAssignIssueByLog((prev) => Object.assign({}, prev, { [alloc.log_id]: e.target.value })),
                  },
                  compOptions.map((o) => h("option", { key: o.id, value: o.id }, `${o.id} · ${o.title}`))
                )
              : null,
            alloc.log_id
              ? h(
                  "button",
                  {
                    type: "button",
                    className: "kpb-btn kpb-btn-sm",
                    disabled: retryingId === alloc.log_id || (!alloc.blago_issue_id && !pickedIssue),
                    onClick: () => handleRetrySync(alloc.log_id, needsIssuePick ? pickedIssue : alloc.blago_issue_id),
                  },
                  retryingId === alloc.log_id ? "Отправка..." : (needsIssuePick ? "Отправить" : "Повторить")
                )
              : null
          );
        };

        const renderIssueCell = (issueId, issueTitle, compId, compTitle, projTitle, showCompFilterBtn) => {
          const compLabel = `#${compId}${compTitle ? ` ${compTitle}` : ""}`;
          return h(
            "div",
            { style: { minWidth: 0, display: "flex", flexDirection: "column", gap: "0.12rem" } },
            h(
              "div",
              { className: "kpb-row", style: { gap: "0.35rem", minWidth: 0 } },
              issueId
                ? h("span", { className: "kpb-badge", style: { fontFamily: "monospace", flexShrink: 0 } }, issueId)
                : h("span", { className: "kpb-badge kpb-badge-warn", style: { flexShrink: 0 } }, "Без задачи"),
              h(
                "span",
                { style: { fontWeight: 500, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }, title: issueTitle || compLabel },
                issueTitle || (issueId ? issueId : `События без привязанной задачи (${compLabel})`)
              )
            ),
            h(
              "div",
              { style: { fontSize: "0.7rem", color: "var(--muted-foreground)", display: "flex", gap: "0.35rem", alignItems: "center" } },
              showCompFilterBtn
                ? h(
                    "button",
                    {
                      type: "button",
                      className: "kpb-hist-link",
                      style: { fontSize: "0.7rem", color: "var(--muted-foreground)", fontWeight: 400 },
                      onClick: () => setCompFilter(compId),
                      title: "Отфильтровать дни по этому компоненту",
                    },
                    compLabel
                  )
                : onSelectComponent
                  ? h(
                      "button",
                      {
                        type: "button",
                        className: "kpb-hist-link",
                        style: { fontSize: "0.7rem", color: "var(--muted-foreground)", fontWeight: 400 },
                        onClick: () => onSelectComponent(compId),
                      },
                      compLabel
                    )
                  : h("span", null, compLabel),
              projTitle ? h("span", null, `· ${projTitle}`) : null
            )
          );
        };

        const renderCompTitle = (compId, compTitle, projTitle) => {
          const label = `#${compId}${compTitle ? ` ${compTitle}` : ""}`;
          return h(
            "div",
            { style: { minWidth: 0 } },
            onSelectComponent
              ? h("button", { type: "button", className: "kpb-hist-link", onClick: () => onSelectComponent(compId) }, label)
              : h("span", { style: { fontWeight: 500 } }, label),
            projTitle ? h("div", { style: { fontSize: "0.7rem", color: "var(--muted-foreground)" } }, projTitle) : null
          );
        };

        const entryKindLabel = (entry) => {
          if (entry.kind === "manual") return "Ручная запись";
          if (entry.kind === "component_timer") return "Таймер компонента";
          return entry.source === "auto" ? "Автосмена" : "Смена вручную";
        };

        return h(
          "div",
          { style: { display: "flex", flexDirection: "column", gap: compact ? "0.75rem" : "1rem" } },
          // Filter bar
          h(
            "div",
            { className: "kpb-row", style: { justifyContent: "space-between", gap: "0.5rem" } },
            h(
              "div",
              { className: "kpb-row", style: { gap: "0.3rem" } },
              periodOptions.map((opt) =>
                h(
                  "button",
                  {
                    key: opt.value,
                    type: "button",
                    className: "kpb-btn kpb-btn-sm" + (daysLimit === opt.value ? " kpb-btn-primary" : ""),
                    onClick: () => setDaysLimit(opt.value),
                  },
                  opt.label
                )
              )
            ),
            h(
              "div",
              { className: "kpb-row", style: { gap: "0.4rem" } },
              allComponents.length > 0
                ? h(
                    "select",
                    {
                      className: "kpb-select",
                      style: { width: compact ? "190px" : "240px", padding: "0.25rem 0.5rem", fontSize: "0.78rem" },
                      value: compFilter,
                      onChange: (e) => setCompFilter(e.target.value),
                    },
                    h("option", { value: "" }, `Все компоненты (${allComponents.length})`),
                    allComponents.map((c) =>
                      h("option", { key: c.component_blago_id, value: c.component_blago_id }, `#${c.component_blago_id} ${c.component_title || ""}`)
                    )
                  )
                : null,
              h("button", { type: "button", className: "kpb-btn kpb-btn-sm", disabled: loading, onClick: () => loadHistory(daysLimit), title: "Обновить историю" }, loading ? "⟳" : "↻ Обновить"),
              onOpenSchedule
                ? h("button", { type: "button", className: "kpb-btn kpb-btn-sm", onClick: onOpenSchedule }, "📅 График")
                : null,
              onOpenFullPage
                ? h("button", { type: "button", className: "kpb-btn kpb-btn-sm", onClick: () => onOpenFullPage(compFilter) }, "На весь экран ↗")
                : null
            )
          ),
          errMsg ? h("div", { className: "kpb-card", style: { color: "#ef4444", fontSize: "0.8125rem" } }, errMsg) : null,
          loading && !history
            ? h("div", { className: "kpb-card", style: { color: "var(--muted-foreground)" } }, "Загрузка истории распределения времени...")
            : h(
                React.Fragment,
                null,
                // KPI cards
                h(
                  "div",
                  { className: "kpb-hist-kpi-grid" },
                  h(
                    "div",
                    { className: "kpb-hist-kpi" },
                    h("span", { className: "kpb-hist-kpi-label" }, compFilter ? "Учтено по компоненту" : "Отработано по сменам"),
                    h("span", { className: "kpb-hist-kpi-val" }, formatDurationRU(compFilter ? summary.allocated_minutes : summary.total_minutes)),
                    h(
                      "span",
                      { className: "kpb-hist-kpi-sub" },
                      [
                        pluralizeRU(summary.total_days || 0, "день", "дня", "дней"),
                        summary.total_shifts ? pluralizeRU(summary.total_shifts, "смена", "смены", "смен") : null,
                        summary.total_manual ? `ручных: ${summary.total_manual}` : null,
                      ].filter(Boolean).join(" · ")
                    )
                  ),
                  h(
                    "div",
                    { className: "kpb-hist-kpi" },
                    h("span", { className: "kpb-hist-kpi-label" }, "Распределено по задачам"),
                    h("span", { className: "kpb-hist-kpi-val" }, formatHours(summary.allocated_minutes || 0)),
                    h("span", { className: "kpb-hist-kpi-sub" }, `${summary.allocated_minutes || 0} мин · пояс ${tz}`)
                  ),
                  h(
                    "div",
                    { className: "kpb-hist-kpi" },
                    h("span", { className: "kpb-hist-kpi-label" }, "Отправка в Благорост"),
                    h(
                      "span",
                      {
                        className: "kpb-hist-kpi-val",
                        style: { color: (summary.unsynced_count || 0) > 0 ? "#ef4444" : "#10b981" },
                      },
                      (summary.unsynced_count || 0) > 0
                        ? `⚠ Не отправлено: ${summary.unsynced_count}`
                        : `✓ ${formatHours(summary.synced_minutes || 0)}`
                    ),
                    h(
                      "span",
                      { className: "kpb-hist-kpi-sub" },
                      (summary.unsynced_count || 0) > 0
                        ? `Подтверждено: ${formatHours(summary.synced_minutes || 0)} (${summary.synced_minutes || 0} мин)`
                        : "Все завершённые начисления синхронизированы"
                    )
                  )
                ),
                // Period totals by Blagorost issue
                (summary.by_issue || []).length > 0
                  ? h(
                      "div",
                      { className: "kpb-card", style: { padding: "0.75rem 0.9rem", display: "flex", flexDirection: "column", gap: "0.45rem" } },
                      h(
                        "div",
                        { className: "kpb-row", style: { justifyContent: "space-between" } },
                        h("strong", { style: { fontSize: "0.8125rem" } }, "Итог периода по задачам Благороста"),
                        h("span", { style: { fontSize: "0.72rem", color: "var(--muted-foreground)" } }, "Клик по компоненту фильтрует дни · зелёный статус DONE = часы готовы к коммиту")
                      ),
                      h(
                        "div",
                        { style: { display: "flex", flexDirection: "column", gap: "0.3rem" } },
                        (summary.by_issue || []).map((iss, iIdx) =>
                          h(
                            "div",
                            {
                              key: iss.blago_issue_id || `unassigned-${iss.component_blago_id}-${iIdx}`,
                              className: "kpb-row",
                              style: { justifyContent: "space-between", fontSize: "0.8rem", padding: "0.25rem 0", borderTop: "1px solid var(--border)" },
                            },
                            h(
                              "div",
                              { className: "kpb-row", style: { gap: "0.45rem", minWidth: 0, flex: 1, flexWrap: "nowrap" } },
                              renderIssueCell(iss.blago_issue_id, iss.blago_issue_title, iss.component_blago_id, iss.component_title, "", !compFilter),
                              renderIssueStatusBadge(iss.blago_issue_status)
                            ),
                            h(
                              "div",
                              { className: "kpb-row", style: { gap: "0.5rem", flexWrap: "nowrap", fontVariantNumeric: "tabular-nums" } },
                              h(
                                "span",
                                { className: "kpb-hist-bar" },
                                h("span", { className: "kpb-hist-bar-fill", style: { width: `${Math.min(100, Math.max(2, iss.percent || 0))}%` } })
                              ),
                              h("span", { style: { color: "var(--muted-foreground)", width: "36px", textAlign: "right", fontSize: "0.74rem" } }, `${iss.percent || 0}%`),
                              h("strong", { style: { minWidth: "74px", textAlign: "right" } }, formatDurationRU(iss.minutes)),
                              h("span", { style: { color: "var(--muted-foreground)", minWidth: "52px", textAlign: "right", fontSize: "0.74rem" } }, formatHours(iss.minutes)),
                              iss.unsynced_count > 0
                                ? h("span", { className: "kpb-badge kpb-badge-err" }, `⏳ ${iss.unsynced_count}`)
                                : iss.has_pending && iss.synced_minutes === 0
                                  ? h("span", { className: "kpb-badge kpb-badge-info" }, "●")
                                  : h("span", { className: "kpb-badge kpb-badge-ok" }, "✓")
                            )
                          )
                        )
                      )
                    )
                  : null,
                // Day-by-day breakdown
                days.length === 0
                  ? h(
                      "div",
                      { className: "kpb-card", style: { color: "var(--muted-foreground)", textAlign: "center", padding: "1.5rem" } },
                      compFilter
                        ? "За выбранный период начислений по этому компоненту не найдено."
                        : "За выбранный период смен и начислений Мастера пока нет."
                    )
                  : days.map((day, idx) => {
                      const defaultOpen = idx < 2 || day.unsynced_count > 0;
                      const isExpanded = Object.prototype.hasOwnProperty.call(expandedDays, day.date)
                        ? expandedDays[day.date]
                        : defaultOpen;
                      const dayStatusBadge = day.unsynced_count > 0
                        ? h("span", { className: "kpb-badge kpb-badge-err" }, `⚠ Не отправлено: ${day.unsynced_count}`)
                        : day.has_active_shift
                          ? h("span", { className: "kpb-badge kpb-badge-info" }, "● Смена идёт")
                          : day.allocated_minutes === 0 && day.total_shift_minutes > 0
                            ? h("span", { className: "kpb-badge" }, "Без активности")
                            : h("span", { className: "kpb-badge kpb-badge-ok" }, "✓ В Благоросте");

                      return h(
                        "div",
                        { key: day.date, className: "kpb-hist-day" },
                        h(
                          "div",
                          { className: "kpb-hist-day-head" },
                          h(
                            "div",
                            { className: "kpb-row", style: { gap: "0.5rem" } },
                            h("strong", { style: { fontSize: "0.875rem" } }, formatHistoryDayLabel(day.date, todayDate)),
                            dayStatusBadge
                          ),
                          h(
                            "div",
                            { className: "kpb-row", style: { gap: "0.55rem", fontSize: "0.78rem", fontVariantNumeric: "tabular-nums" } },
                            h(
                              "span",
                              { style: { fontWeight: 600 } },
                              `${formatDurationRU(compFilter ? day.allocated_minutes : day.total_shift_minutes)} (${formatHours(day.allocated_minutes)})`
                            ),
                            h(
                              "span",
                              { style: { color: "var(--muted-foreground)" } },
                              [
                                day.shifts_count > 0 ? pluralizeRU(day.shifts_count, "смена", "смены", "смен") : null,
                                day.manual_count > 0 ? `ручных: ${day.manual_count}` : null,
                              ].filter(Boolean).join(" · ")
                            ),
                            h(
                              "button",
                              {
                                type: "button",
                                className: "kpb-btn kpb-btn-sm",
                                onClick: () => toggleDayDetails(day.date, defaultOpen),
                              },
                              isExpanded ? "Скрыть смены ▴" : `Смены (${(day.entries || []).length}) ▾`
                            )
                          )
                        ),
                        // Summary by Blagorost issue for this day
                        (day.issues || []).length === 0
                          ? h(
                              "div",
                              { style: { padding: "0.65rem 0.9rem", fontSize: "0.8rem", color: "var(--muted-foreground)" } },
                              "Активности по задачам за этот день не было — время не распределялось."
                            )
                          : h(
                              "table",
                              { className: "kpb-table" },
                              h(
                                "thead",
                                null,
                                h(
                                  "tr",
                                  null,
                                  h("th", null, "Задача Благороста"),
                                  h("th", null, "Статус"),
                                  h("th", null, "Активность"),
                                  h("th", { style: { textAlign: "right" } }, "Начислено"),
                                  h("th", { style: { textAlign: "right" } }, "Отправка")
                                )
                              ),
                              h(
                                "tbody",
                                null,
                                (day.issues || []).map((iss, iIdx) =>
                                  h(
                                    "tr",
                                    { key: iss.blago_issue_id || `day-unassigned-${iss.component_blago_id}-${iIdx}` },
                                    h("td", null, renderIssueCell(iss.blago_issue_id, iss.blago_issue_title, iss.component_blago_id, iss.component_title, iss.project_title, false)),
                                    h(
                                      "td",
                                      { style: { whiteSpace: "nowrap" } },
                                      renderIssueStatusBadge(iss.blago_issue_status) || h("span", { style: { color: "var(--muted-foreground)" } }, "—")
                                    ),
                                    h(
                                      "td",
                                      { style: { whiteSpace: "nowrap", fontVariantNumeric: "tabular-nums" } },
                                      h(
                                        "div",
                                        { className: "kpb-row", style: { gap: "0.35rem", flexWrap: "nowrap" } },
                                        h(
                                          "span",
                                          { className: "kpb-hist-bar" },
                                          h("span", { className: "kpb-hist-bar-fill", style: { width: `${Math.min(100, Math.max(2, iss.percent || 0))}%` } })
                                        ),
                                        h("span", { style: { fontSize: "0.75rem" } }, `${iss.percent || 0}%`),
                                        iss.events_count > 0
                                          ? h("span", { style: { fontSize: "0.72rem", color: "var(--muted-foreground)" } }, `(${iss.events_count} соб.)`)
                                          : null
                                      )
                                    ),
                                    h(
                                      "td",
                                      { style: { textAlign: "right", whiteSpace: "nowrap", fontVariantNumeric: "tabular-nums" } },
                                      h("strong", null, `${iss.minutes} мин`),
                                      h("span", { style: { color: "var(--muted-foreground)", marginLeft: "0.3rem", fontSize: "0.75rem" } }, `(${formatHours(iss.minutes)})`)
                                    ),
                                    h(
                                      "td",
                                      { style: { textAlign: "right", whiteSpace: "nowrap" } },
                                      iss.unsynced_count > 0
                                        ? h("span", { className: "kpb-badge kpb-badge-err" }, `⏳ Не отправлено (${iss.unsynced_count})`)
                                        : iss.has_pending && iss.synced_minutes === 0
                                          ? h("span", { className: "kpb-badge kpb-badge-info" }, "● Прогноз")
                                          : iss.has_pending
                                            ? h("span", { className: "kpb-badge kpb-badge-ok" }, `✓ ${formatHours(iss.synced_minutes)} + ●`)
                                            : h("span", { className: "kpb-badge kpb-badge-ok" }, "✓ В Благоросте")
                                    )
                                  )
                                )
                              )
                            ),
                        // Detailed shifts / entries for this day
                        isExpanded
                          ? (day.entries || []).map((entry) =>
                              h(
                                "div",
                                { key: entry.id, className: "kpb-hist-shift" },
                                h(
                                  "div",
                                  { className: "kpb-row", style: { justifyContent: "space-between", fontSize: "0.78rem" } },
                                  h(
                                    "div",
                                    { className: "kpb-row", style: { gap: "0.4rem" } },
                                    h("span", { className: "kpb-badge " + (entry.active ? "kpb-badge-info" : "") }, entryKindLabel(entry)),
                                    h("strong", { style: { fontVariantNumeric: "tabular-nums" } }, formatShiftRange(entry.started_at, entry.stopped_at, entry.active, tz)),
                                    entry.note ? h("span", { style: { color: "var(--muted-foreground)" } }, `· ${entry.note}`) : null
                                  ),
                                  h(
                                    "span",
                                    { style: { fontVariantNumeric: "tabular-nums", color: "var(--muted-foreground)" } },
                                    entry.active && entry.auto_stop_at
                                      ? `${formatDurationRU(entry.total_minutes)} · автостоп в ${formatClockTime(entry.auto_stop_at, tz)}`
                                      : `${formatDurationRU(entry.total_minutes)} (${formatHours(entry.total_minutes)})`
                                  )
                                ),
                                (entry.allocations || []).length === 0
                                  ? h(
                                      "div",
                                      { style: { fontSize: "0.76rem", color: "var(--muted-foreground)" } },
                                      entry.active
                                        ? "Активности по задачам в этой смене пока нет."
                                        : "Активности по задачам не было — время не списывалось."
                                    )
                                  : h(
                                      "div",
                                      { style: { display: "flex", flexDirection: "column", gap: "0.3rem" } },
                                      (entry.allocations || []).map((a, aIdx) =>
                                        h(
                                          "div",
                                          { key: a.log_id || `${entry.id}-${a.blago_issue_id || a.component_blago_id}-${aIdx}`, className: "kpb-hist-shift-alloc" },
                                          h(
                                            "div",
                                            { className: "kpb-row", style: { gap: "0.45rem", minWidth: 0, flex: 1, flexWrap: "nowrap" } },
                                            renderIssueCell(a.blago_issue_id, a.blago_issue_title, a.component_blago_id, a.component_title, "", false),
                                            renderIssueStatusBadge(a.blago_issue_status),
                                            a.events_count > 0
                                              ? h("span", { style: { fontSize: "0.72rem", color: "var(--muted-foreground)", whiteSpace: "nowrap" } }, `${a.events_count} соб. · ${a.percent || 0}%`)
                                              : null
                                          ),
                                          h(
                                            "div",
                                            { className: "kpb-row", style: { gap: "0.5rem", flexWrap: "nowrap", fontVariantNumeric: "tabular-nums" } },
                                            h("strong", null, `${a.minutes} мин`),
                                            h("span", { style: { color: "var(--muted-foreground)", fontSize: "0.74rem" } }, `(${formatHours(a.minutes)})`),
                                            renderSyncBadge(a)
                                          )
                                        )
                                      )
                                    )
                              )
                            )
                          : null
                      );
                    })
              )
        );
      }

      function MasterScheduleModal() {
        const snap = useMasterTimerState();
        const isOpen = !!snap.scheduleModalOpen;
        const modalTab = snap.scheduleModalTab || "schedule";
        const activeTimer = snap.activeTimer;
        const [draft, setDraft] = useState(() => makeDefaultSchedule(detectBrowserTimezone()));
        const [maxHoursInput, setMaxHoursInput] = useState("8");
        const [dirty, setDirty] = useState(false);
        const [saving, setSaving] = useState(false);
        const [errMsg, setErrMsg] = useState("");
        const schedSyncKey = activeTimer && activeTimer.schedule
          ? `${activeTimer.schedule.updated_at || "loaded"}:${activeTimer.schedule.max_daily_minutes}:${activeTimer.schedule.enabled}`
          : "";

        useEffect(() => {
          if (!isOpen) {
            setDirty(false);
            return;
          }
          setErrMsg("");
          setDirty(false);
          const src = activeTimer && activeTimer.schedule;
          const next = cloneSchedule(src);
          setDraft(next);
          setMaxHoursInput(next.max_daily_minutes > 0 ? String(Math.round((next.max_daily_minutes / 60) * 100) / 100) : "0");
        }, [isOpen]);

        useEffect(() => {
          if (!isOpen || dirty || !schedSyncKey) return;
          const src = activeTimer && activeTimer.schedule;
          if (!src) return;
          const next = cloneSchedule(src);
          setDraft(next);
          setMaxHoursInput(next.max_daily_minutes > 0 ? String(Math.round((next.max_daily_minutes / 60) * 100) / 100) : "0");
        }, [isOpen, dirty, schedSyncKey]);

        if (!isOpen) return null;

        const tzOptions = COMMON_TIMEZONES.slice();
        const browserTz = detectBrowserTimezone();
        if (browserTz && !tzOptions.includes(browserTz)) tzOptions.unshift(browserTz);
        if (draft.timezone && !tzOptions.includes(draft.timezone)) tzOptions.unshift(draft.timezone);

        const updateDay = (key, patch) => {
          setDirty(true);
          setDraft((prev) => {
            const nextDays = Object.assign({}, prev.days);
            nextDays[key] = Object.assign({}, nextDays[key], patch);
            return Object.assign({}, prev, { days: nextDays });
          });
        };

        const applyPreset = (workDays, start, end, limitHours) => {
          setDirty(true);
          setDraft((prev) => {
            const nextDays = {};
            WEEKDAYS.forEach((w) => {
              nextDays[w.key] = {
                enabled: workDays.includes(w.key),
                start,
                end,
              };
            });
            return Object.assign({}, prev, { enabled: true, days: nextDays });
          });
          setMaxHoursInput(String(limitHours));
        };

        const handleSave = async (e) => {
          e.preventDefault();
          if (saving) return;
          const parsedHrs = parseFloat(String(maxHoursInput || "0").replace(",", "."));
          if (Number.isNaN(parsedHrs) || parsedHrs < 0 || parsedHrs > 24) {
            setErrMsg("Укажите дневной лимит от 0 до 24 часов");
            return;
          }
          const maxDailyMins = Math.round(parsedHrs * 60);
          setSaving(true);
          setErrMsg("");
          try {
            const res = await callTimeAction("blago.time.schedule.set", "schedule_set", {
              enabled: !!draft.enabled,
              timezone: draft.timezone,
              max_daily_minutes: maxDailyMins,
              days: draft.days,
            });
            if (res && res.timer) {
              timerStore.setActiveTimer(res.timer);
            } else {
              await timerStore.refresh();
            }
            host.toast.success("Рабочий график Мастера сохранён");
            timerStore.closeScheduleModal();
          } catch (err) {
            setErrMsg(err.message || "Не удалось сохранить график");
          } finally {
            setSaving(false);
          }
        };

        const handleQuickPause = async () => {
          if (saving) return;
          setSaving(true);
          setErrMsg("");
          try {
            const res = await callTimeAction("blago.time.pause", "pause", { mode: "today" });
            if (res && res.timer) timerStore.setActiveTimer(res.timer);
            else await timerStore.refresh();
            const wasPaused = !!(res && res.timer && res.timer.is_paused);
            host.toast.info(wasPaused ? "Смена поставлена на паузу до конца рабочего дня" : "Смена остановлена");
            timerStore.closeScheduleModal();
          } catch (err) {
            setErrMsg(err.message || "Не удалось поставить на паузу");
          } finally {
            setSaving(false);
          }
        };

        const handleQuickResume = async () => {
          if (saving) return;
          setSaving(true);
          setErrMsg("");
          try {
            const res = await callTimeAction("blago.time.resume", "resume", { start_now: true });
            timerStore.setActiveTimer(res);
            host.toast.success("Пауза снята");
            timerStore.closeScheduleModal();
          } catch (err) {
            setErrMsg(err.message || "Не удалось снять паузу");
          } finally {
            setSaving(false);
          }
        };

        const shift = activeTimer && activeTimer.active_shift;
        const isPaused = !!(activeTimer && activeTimer.is_paused);
        const workedToday = (activeTimer && activeTimer.worked_today_minutes) || 0;
        const activeElapsed = shift ? elapsedMinutes(shift.started_at, shift.auto_stop_at) : 0;
        const totalToday = workedToday + activeElapsed;
        const savedAutoEnabled = !!(activeTimer && activeTimer.schedule && activeTimer.schedule.enabled);
        const tz = (activeTimer && activeTimer.schedule && activeTimer.schedule.timezone) || draft.timezone;
        const stopClock = shift && shift.auto_stop_at ? formatClockTime(shift.auto_stop_at, tz) : "";
        const pauseClock = activeTimer && activeTimer.schedule && activeTimer.schedule.paused_until
          ? formatClockTime(activeTimer.schedule.paused_until, tz)
          : "";

        let statusText = "График ещё не настроен";
        if (shift) {
          statusText = stopClock ? `Смена идёт · автостоп в ${stopClock}` : "Смена идёт";
        } else if (isPaused) {
          statusText = pauseClock ? `На паузе до ${pauseClock}` : "Смена на паузе";
        } else if (activeTimer && activeTimer.schedule_configured) {
          const nextLabel = formatNextStartLabel(activeTimer.next_auto_start_at, tz);
          statusText = activeTimer.schedule && activeTimer.schedule.enabled
            ? (nextLabel ? `Авторежим активен · старт ${nextLabel}` : "Авторежим активен")
            : "График настроен (автозапуск выключен)";
        }

        const isHistoryTab = modalTab === "history";

        return h(
          "div",
          { className: "kpb-modal-backdrop", onClick: () => timerStore.closeScheduleModal() },
          h(
            "div",
            {
              className: "kpb-modal",
              style: { maxWidth: isHistoryTab ? "800px" : "560px" },
              onClick: (e) => e.stopPropagation(),
            },
            h(
              "div",
              { className: "kpb-row", style: { justifyContent: "space-between" } },
              h("h3", { style: { margin: 0, fontSize: "1rem" } }, "Учёт времени Мастера"),
              h("button", { type: "button", className: "kpb-btn kpb-btn-sm", onClick: () => timerStore.closeScheduleModal() }, "✕")
            ),
            h(
              "div",
              { className: "kpb-modal-tabs" },
              h(
                "button",
                {
                  type: "button",
                  className: "kpb-modal-tab" + (isHistoryTab ? " active" : ""),
                  onClick: () => timerStore.setScheduleModalTab("history"),
                },
                "📊 История распределения"
              ),
              h(
                "button",
                {
                  type: "button",
                  className: "kpb-modal-tab" + (!isHistoryTab ? " active" : ""),
                  onClick: () => timerStore.setScheduleModalTab("schedule"),
                },
                "📅 Рабочий график"
              )
            ),
            isHistoryTab
              ? h(MasterTimeHistoryView, {
                  compact: true,
                  initialComponentId: snap.historyComponentFilter || "",
                  onSelectComponent: (cid) => timerStore.openComponentPage(cid),
                  onOpenFullPage: (cid) => timerStore.openFullHistoryPage(cid),
                })
              : h(
                  "form",
                  {
                    style: { display: "flex", flexDirection: "column", gap: "0.85rem" },
                    onSubmit: handleSave,
                  },
                  h(
                    "div",
                    { className: "kpb-sched-banner" },
                    h("span", { style: { fontWeight: 500 } }, statusText),
                    h("span", { style: { color: "var(--muted-foreground)" } }, `Сегодня: ${totalToday} мин (${formatHours(totalToday)})`)
                  ),
                  h(
                    "label",
                    { className: "kpb-row", style: { cursor: "pointer" } },
                    h("input", {
                      type: "checkbox",
                      checked: !!draft.enabled,
                      onChange: (e) => {
                        setDirty(true);
                        setDraft((prev) => Object.assign({}, prev, { enabled: e.target.checked }));
                      },
                    }),
                    h("span", { style: { fontWeight: 500 } }, "Автоматически включать и выключать смену по расписанию")
                  ),
                  h(
                    "div",
                    { style: { display: "grid", gridTemplateColumns: "1fr 1fr", gap: "0.65rem" } },
                    h(
                      "label",
                      { style: { display: "flex", flexDirection: "column", gap: "0.25rem" } },
                      h("span", { style: { fontSize: "0.75rem", color: "var(--muted-foreground)" } }, "Лимит часов в день (0 = по окну)"),
                      h("input", {
                        className: "kpb-input",
                        type: "number",
                        min: 0,
                        max: 24,
                        step: 0.5,
                        value: maxHoursInput,
                        onChange: (e) => {
                          setDirty(true);
                          setMaxHoursInput(e.target.value);
                        },
                      })
                    ),
                    h(
                      "label",
                      { style: { display: "flex", flexDirection: "column", gap: "0.25rem" } },
                      h("span", { style: { fontSize: "0.75rem", color: "var(--muted-foreground)" } }, "Часовой пояс"),
                      h(
                        "select",
                        {
                          className: "kpb-select",
                          value: draft.timezone,
                          onChange: (e) => {
                            setDirty(true);
                            setDraft((prev) => Object.assign({}, prev, { timezone: e.target.value }));
                          },
                        },
                        tzOptions.map((item) => h("option", { key: item, value: item }, item))
                      )
                    )
                  ),
                  h(
                    "div",
                    { className: "kpb-row", style: { justifyContent: "space-between" } },
                    h("span", { style: { fontSize: "0.75rem", color: "var(--muted-foreground)" } }, "Календарь по дням недели"),
                    h(
                      "div",
                      { className: "kpb-row", style: { gap: "0.3rem" } },
                      h("button", { type: "button", className: "kpb-btn kpb-btn-sm", onClick: () => applyPreset(["mon", "tue", "wed", "thu", "fri"], "09:00", "18:00", 8) }, "Пн–Пт 9–18"),
                      h("button", { type: "button", className: "kpb-btn kpb-btn-sm", onClick: () => applyPreset(["mon", "tue", "wed", "thu", "fri"], "10:00", "19:00", 8) }, "Пн–Пт 10–19"),
                      h("button", { type: "button", className: "kpb-btn kpb-btn-sm", onClick: () => applyPreset(["mon", "tue", "wed", "thu", "fri", "sat", "sun"], "09:00", "18:00", 8) }, "Все дни")
                    )
                  ),
                  h(
                    "div",
                    { className: "kpb-sched-list" },
                    WEEKDAYS.map((w) => {
                      const day = (draft.days && draft.days[w.key]) || { enabled: false, start: "09:00", end: "18:00" };
                      return h(
                        "div",
                        { key: w.key, className: "kpb-sched-day" + (day.enabled ? "" : " off") },
                        h(
                          "label",
                          { className: "kpb-row", style: { cursor: "pointer", gap: "0.35rem", flexWrap: "nowrap" } },
                          h("input", {
                            type: "checkbox",
                            checked: !!day.enabled,
                            onChange: (e) => updateDay(w.key, { enabled: e.target.checked }),
                          }),
                          h("strong", null, w.label)
                        ),
                        h("input", {
                          className: "kpb-input",
                          type: "time",
                          disabled: !day.enabled,
                          value: day.start || "09:00",
                          onChange: (e) => updateDay(w.key, { start: e.target.value }),
                        }),
                        h("span", { style: { color: "var(--muted-foreground)", textAlign: "center" } }, "—"),
                        h("input", {
                          className: "kpb-input",
                          type: "time",
                          disabled: !day.enabled,
                          value: day.end || "18:00",
                          onChange: (e) => updateDay(w.key, { end: e.target.value }),
                        }),
                        h("span", { style: { textAlign: "right", fontSize: "0.72rem", color: "var(--muted-foreground)", fontVariantNumeric: "tabular-nums" } }, calcDayDurationLabel(day))
                      );
                    })
                  ),
                  h(
                    "div",
                    { style: { fontSize: "0.72rem", color: "var(--muted-foreground)", lineHeight: 1.4 } },
                    "Если день не рабочий или вы отошли от графика — нажмите «Пауза». Смена зафиксирует отработанные минуты и снова запустится сама в следующее рабочее окно."
                  ),
                  errMsg ? h("div", { style: { color: "#ef4444", fontSize: "0.8rem" } }, errMsg) : null,
                  h(
                    "div",
                    { className: "kpb-row", style: { justifyContent: "space-between", marginTop: "0.2rem" } },
                    h(
                      "div",
                      { className: "kpb-row" },
                      activeTimer && activeTimer.schedule_configured && (shift || (savedAutoEnabled && activeTimer.in_work_window && !isPaused))
                        ? h("button", { type: "button", className: "kpb-btn", disabled: saving, onClick: handleQuickPause }, shift && !savedAutoEnabled ? "■ Остановить смену" : "⏸ Пауза на сегодня")
                        : null,
                      activeTimer && activeTimer.schedule_configured && isPaused
                        ? h("button", { type: "button", className: "kpb-btn", disabled: saving, onClick: handleQuickResume }, "▶ Снять паузу")
                        : null
                    ),
                    h(
                      "div",
                      { className: "kpb-row" },
                      h("button", { type: "button", className: "kpb-btn", onClick: () => timerStore.closeScheduleModal() }, "Отмена"),
                      h("button", { type: "submit", className: "kpb-btn kpb-btn-primary", disabled: saving }, saving ? "Сохранение..." : "Сохранить график")
                    )
                  )
                )
          )
        );
      }

      function TopBarWidget() {
        const snap = useMasterTimerState();
        const me = snap.me;

        return h(
          "div",
          { className: "kpb-row", style: { gap: "0.35rem" } },
          h(MasterTimerControl),
          h(
            "button",
            {
              type: "button",
              className: "kpb-chip",
              onClick: () => host.navigate("/blago"),
              title: "Открыть Благорост",
            },
            me && me.linked
              ? me.sync_in_progress
                ? `⟳ @${me.account.blago_username}`
                : `Благорост · @${me.account.blago_username}`
              : "Войти в Благорост"
          )
        );
      }

      function BlagoPage(props) {
        const defaultViewMode = (props && props.defaultViewMode) || "component";
        const timerSnap = useMasterTimerState();
        const [me, setMe] = useState(null);
        const [loading, setLoading] = useState(true);
        const [projects, setProjects] = useState([]);
        const [catalog, setCatalog] = useState({ workflows: [], repositories: [] });
        const [search, setSearch] = useState("");
        const [sidebarOpen, setSidebarOpen] = useState(true);
        const [viewMode, setViewMode] = useState(defaultViewMode); // component | time_history
        const [historyInitCompId, setHistoryInitCompId] = useState("");
        const [selectedCompId, setSelectedCompId] = useState("");
        const [compData, setCompData] = useState(null);
        const [compLoading, setCompLoading] = useState(false);
        const [tab, setTab] = useState("issues"); // issues | artifacts | context

        useEffect(() => {
          const pending = timerSnap && timerSnap.pendingBlagoView;
          if (!pending) return;
          timerStore.consumePendingBlagoView();
          if (pending.mode === "time_history") {
            setHistoryInitCompId(pending.componentId || "");
            setViewMode("time_history");
          } else if (pending.mode === "component" && pending.componentId) {
            setViewMode("component");
            setSelectedCompId(pending.componentId);
          }
        }, [timerSnap && timerSnap.pendingBlagoView && timerSnap.pendingBlagoView.seq]);

        // Login form
        const [email, setEmail] = useState("");
        const [password, setPassword] = useState("");
        const [coopname, setCoopname] = useState("voskhod");
        const [env, setEnv] = useState("production");
        const [challengeId, setChallengeId] = useState("");
        const [twoFACode, setTwoFACode] = useState("");
        const [loginBusy, setLoginBusy] = useState(false);
        const [loginErr, setLoginErr] = useState("");

        // Open component task modal
        const [openModal, setOpenModal] = useState(false);
        const [launchComp, setLaunchComp] = useState(null);

        // Create next component version modal (FD9-1)
        const [verModal, setVerModal] = useState(false);
        const [verMode, setVerMode] = useState("minor"); // minor | major | custom
        const [verCustom, setVerCustom] = useState("1.0");
        const [verInvite, setVerInvite] = useState(true);
        const [verMoveIssues, setVerMoveIssues] = useState(true);
        const [verBusy, setVerBusy] = useState(false);
        const [launchTitle, setLaunchTitle] = useState("");
        const [wfId, setWfId] = useState("");
        const [selRepos, setSelRepos] = useState([]);
        const [syncSubs, setSyncSubs] = useState(false);
        const [startAgent, setStartAgent] = useState(false);
        const [openBusy, setOpenBusy] = useState(false);
        const nativePreparedRef = useRef(null);
        const nativeLaunchExternalIdRef = useRef("");

        // Pick parent task modal when launching an issue with 2+ active component tasks
        const [pickParentIssueId, setPickParentIssueId] = useState("");

        // Manual time modal
        const [timeModal, setTimeModal] = useState(false);
        const [manualMins, setManualMins] = useState("30");
        const [manualNote, setManualNote] = useState("");
        const [manualIssueId, setManualIssueId] = useState("");

        // Artifacts state (lazy-loaded full content)
        const [selArtifactId, setSelArtifactId] = useState("");
        const [loadedArtifact, setLoadedArtifact] = useState(null);
        const [artLoading, setArtLoading] = useState(false);
        const [newArtModal, setNewArtModal] = useState(false);
        const [artTitle, setArtTitle] = useState("");
        const [artKind, setArtKind] = useState("prd");
        const [artContent, setArtContent] = useState("");

        // Issue detail modal (lazy-loaded full Markdown)
        const [selIssue, setSelIssue] = useState(null);
        const [issueLoading, setIssueLoading] = useState(false);

        // Context state
        const [ctxMode, setCtxMode] = useState("chat"); // chat | meetings
        const [chatFiles, setChatFiles] = useState([]);
        const [meetings, setMeetings] = useState([]);
        const [selMeeting, setSelMeeting] = useState(null);
        const [ctxQuery, setCtxQuery] = useState("");

        const loadAll = useCallback(async () => {
          try {
            const [m, p, c] = await Promise.all([
              callAction("blago.me"),
              callAction("blago.projects"),
              callAction("blago.catalog"),
            ]);
            setMe(m);
            setProjects(p.projects || []);
            setCatalog(c || { workflows: [], repositories: [] });
          } catch (err) {
            host.toast.error(err.message || "Ошибка загрузки Благороста");
          } finally {
            setLoading(false);
          }
        }, []);

        useEffect(() => {
          loadAll();
        }, [loadAll]);

        // Poll while sync is in progress
        useEffect(() => {
          if (!me || !me.sync_in_progress) return;
          const id = setInterval(async () => {
            try {
              const m = await callAction("blago.me");
              setMe(m);
              if (!m.sync_in_progress) {
                const p = await callAction("blago.projects");
                setProjects(p.projects || []);
              }
            } catch (_) {}
          }, 3000);
          return () => clearInterval(id);
        }, [me && me.sync_in_progress]);

        const loadComponent = useCallback(async (compId) => {
          if (!compId) return;
          setCompLoading(true);
          try {
            const d = await callAction("blago.component", { component_id: compId });
            setCompData(d);
            setSelRepos((d.component && d.component.repo_ids) || []);
            const allArts = [...(d.artifacts || []), ...(d.project_artifacts || [])];
            if (allArts.length > 0 && !selArtifactId) {
              setSelArtifactId(allArts[0].id);
            }
          } catch (err) {
            host.toast.error(err.message || "Не удалось загрузить компонент");
          } finally {
            setCompLoading(false);
          }
        }, [selArtifactId]);

        useEffect(() => {
          if (selectedCompId) {
            setSelArtifactId("");
            setLoadedArtifact(null);
            setSelIssue(null);
            setSelMeeting(null);
            loadComponent(selectedCompId);
          }
        }, [selectedCompId]);

        useEffect(() => {
          if (tab !== "artifacts" || !selArtifactId) return;
          setArtLoading(true);
          callAction("blago.artifact.get", { artifact_id: selArtifactId })
            .then((art) => setLoadedArtifact(art))
            .catch(() => setLoadedArtifact(null))
            .finally(() => setArtLoading(false));
        }, [tab, selArtifactId]);

        const openIssueDetail = async (iss) => {
          setSelIssue(iss);
          setIssueLoading(true);
          try {
            const res = await callAction("blago.component", {
              component_id: selectedCompId,
              issue_id: iss.id,
            });
            if (res && res.issue) setSelIssue(res.issue);
          } catch (err) {
            host.toast.error(err.message || "Не удалось загрузить описание задачи");
          } finally {
            setIssueLoading(false);
          }
        };

        useEffect(() => {
          if (tab !== "context" || !compData || !compData.component) return;
          const pid = compData.component.project_blago_id;
          if (ctxMode === "chat") {
            callAction("blago.context.chat", { project_id: pid, days: 30, query: ctxQuery })
              .then((res) => setChatFiles(res.files || []))
              .catch(() => {});
          } else {
            callAction("blago.context.meetings", { project_id: pid })
              .then((res) => setMeetings(res.meetings || []))
              .catch(() => {});
          }
        }, [tab, ctxMode, ctxQuery, compData && compData.component && compData.component.project_blago_id]);

        const filteredProjects = useMemo(() => {
          const q = search.trim().toLowerCase();
          if (!q) return projects;
          return projects
            .map((p) => {
              const pMatch = (p.title || "").toLowerCase().includes(q) || String(p.blago_id).includes(q);
              const comps = (p.components || []).filter(
                (c) => pMatch || (c.title || "").toLowerCase().includes(q) || String(c.blago_id).includes(q)
              );
              if (comps.length === 0 && !pMatch) return null;
              return Object.assign({}, p, { components: comps });
            })
            .filter(Boolean);
        }, [projects, search]);

        const handleLogin = async (e) => {
          e.preventDefault();
          setLoginBusy(true);
          setLoginErr("");
          try {
            const res = challengeId
              ? await callAction("blago.login2fa", { challenge_id: challengeId, code: twoFACode })
              : await callAction("blago.login", { email, password, coopname, env });
            if (res.status === "2fa_required") {
              setChallengeId(res.challenge_id);
              host.toast.info(res.prompt || "Введите код 2FA");
            } else {
              setChallengeId("");
              setTwoFACode("");
              setPassword("");
              host.toast.success("Вход выполнен. Синхронизация запущена в фоне.");
              await loadAll();
              timerStore.refresh();
            }
          } catch (err) {
            setLoginErr(err.message || "Ошибка входа");
          } finally {
            setLoginBusy(false);
          }
        };

        const handleLogout = async () => {
          try {
            await callAction("blago.logout");
            setSelectedCompId("");
            setCompData(null);
            await loadAll();
            timerStore.refresh();
          } catch (err) {
            host.toast.error(err.message || "Ошибка выхода");
          }
        };

        const handleSync = async () => {
          try {
            await callAction("blago.sync");
            setMe((prev) => (prev ? Object.assign({}, prev, { sync_in_progress: true }) : prev));
            host.toast.info("Синхронизация с Благоростом запущена в фоне");
          } catch (err) {
            host.toast.error(err.message || "Ошибка синхронизации");
          }
        };

        const openWorkModal = () => {
          if (!compData || !compData.component) return;
          const compSnapshot = compData.component;
          const wfs = catalog.workflows || [];
          const fastWf = wfs.find((w) => (w.Name || w.name || "").toLowerCase().includes("быстрая")) || wfs[0];
          setWfId(fastWf ? (fastWf.ID || fastWf.id) : "");
          setLaunchTitle("");
          const validRepoIds = new Set((catalog.repositories || []).map((r) => r.ID || r.id));
          const savedRepos = (compSnapshot.repo_ids || []).filter((rid) => validRepoIds.size === 0 || validRepoIds.has(rid));
          setSelRepos(savedRepos);
          setLaunchComp(compSnapshot);
          nativePreparedRef.current = null;
          nativeLaunchExternalIdRef.current = "plugin-blago/" + makeUUID();
          setOpenModal(true);
        };

        const createTaskViaBlago = useCallback(async (payload) => {
          const comp = launchComp;
          if (!comp) throw new Error("Компонент не выбран");
          const repositories = Array.isArray(payload && payload.repositories) ? payload.repositories : [];
          const repoIds = [];
          for (const repo of repositories) {
            const rid = repo && (repo.repository_id || repo.repositoryId);
            if (rid && !repoIds.includes(rid)) repoIds.push(rid);
          }
          const prepareBody = {
            op: "prepare",
            component_id: comp.blago_id,
            title: (payload && payload.title ? String(payload.title) : "").trim(),
            auto_title: !!(payload && payload.auto_title),
            description: payload && payload.description ? String(payload.description) : "",
            workflow_id: (payload && payload.workflow_id) || "",
            repo_ids: repoIds,
          };
          const cacheKey = JSON.stringify([
            prepareBody.component_id,
            prepareBody.title,
            prepareBody.auto_title,
            prepareBody.description,
            prepareBody.workflow_id,
            repoIds,
          ]);
          let prepared = nativePreparedRef.current && nativePreparedRef.current.key === cacheKey
            ? nativePreparedRef.current.result
            : null;
          if (!prepared) {
            prepared = await callAction("blago.component.open_task", prepareBody);
            nativePreparedRef.current = { key: cacheKey, result: prepared };
            if (prepared && Array.isArray(prepared.warnings)) {
              prepared.warnings.forEach((warning) => host.toast.info(warning));
            }
          }
          const metadata = Object.assign({}, (payload && payload.metadata) || {}, (prepared && prepared.metadata) || {});
          const externalId = (payload && payload.external_id) || nativeLaunchExternalIdRef.current || ("plugin-blago/" + makeUUID());
          const enrichedPayload = Object.assign({}, payload, {
            title: prepared && prepared.task_title ? prepared.task_title : (payload && payload.title) || "",
            auto_title: false,
            description: prepared && prepared.task_description ? prepared.task_description : (payload && payload.description) || "",
            metadata: metadata,
            external_id: externalId,
          });
          const baseUrl = (host.api && host.api.baseUrl) || "";
          const taskUrl = (baseUrl ? baseUrl.replace(/\/$/, "") : "") + "/api/v1/tasks";
          const response = await fetch(taskUrl, {
            method: "POST",
            credentials: "include",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(enrichedPayload),
          });
          const rawText = await response.text();
          let data = null;
          if (rawText) {
            try {
              data = JSON.parse(rawText);
            } catch (_) {
              data = null;
            }
          }
          if (!response.ok) {
            let detail = "";
            if (data) {
              if (typeof data.error === "string") detail = data.error;
              else if (typeof data.message === "string") detail = data.message;
              else detail = JSON.stringify(data);
            }
            throw new Error(detail || `Не удалось создать задачу (HTTP ${response.status})`);
          }
          if (!data) throw new Error("Сервер не вернул данные созданной задачи");
          const taskId = data.id || data.task_id || (data.task && (data.task.id || data.task.ID));
          if (!taskId) throw new Error("Сервер не вернул ID созданной задачи");
          try {
            await callAction("blago.component.open_task", {
              op: "bind",
              component_id: comp.blago_id,
              task_id: taskId,
              issue_id: (prepared && prepared.issue_id) || "",
              workflow_id: enrichedPayload.workflow_id || "",
              description: (payload && payload.description ? String(payload.description) : ""),
              repo_ids: repoIds,
            });
            host.toast.success(
              prepared && prepared.issue_id
                ? `Задача создана · ${prepared.issue_id}`
                : "Задача компонента создана"
            );
          } catch (linkErr) {
            host.toast.error("Задача создана, но связь с Благоростом не сохранена: " + (linkErr.message || linkErr));
          }
          return data;
        }, [launchComp]);

        const handleNativeOpenChange = (nextOpen) => {
          setOpenModal(!!nextOpen);
          if (!nextOpen) nativePreparedRef.current = null;
        };

        const handleNativeCreated = (task) => {
          const taskId = task && (task.id || task.ID);
          if (taskId) {
            setTimeout(() => host.navigate(`/tasks/${taskId}`), 0);
          } else if (launchComp) {
            loadComponent(launchComp.blago_id);
          }
        };

        const submitOpenTask = async () => {
          if (!compData || !compData.component) return;
          if (selRepos.length === 0) {
            host.toast.error("Выберите хотя бы один репозиторий");
            return;
          }
          setOpenBusy(true);
          try {
            const res = await callAction("blago.component.open_task", {
              component_id: compData.component.blago_id,
              title: launchTitle.trim(),
              workflow_id: wfId,
              repo_ids: selRepos,
              sync_subtasks: syncSubs,
              start_agent: startAgent,
            });
            setOpenModal(false);
            const taskId = res.task && (res.task.ID || res.task.id);
            host.toast.success(
              `Запуск создан${res.subtasks_created ? ` (+${res.subtasks_created} подзадач)` : ""}`
            );
            if (taskId) {
              host.navigate(`/tasks/${taskId}`);
            } else {
              loadComponent(compData.component.blago_id);
            }
          } catch (err) {
            host.toast.error(err.message || "Не удалось создать запуск");
          } finally {
            setOpenBusy(false);
          }
        };

        const launchIssueWithParent = async (issueId, parentTaskId) => {
          try {
            const res = await callAction("blago.issue.launch", {
              issue_id: issueId,
              parent_task_id: parentTaskId || "",
              start_agent: false,
            });
            setPickParentIssueId("");
            const taskId = res.task && (res.task.ID || res.task.id);
            if (taskId) {
              host.navigate(`/tasks/${taskId}`);
            } else {
              loadComponent(selectedCompId);
            }
          } catch (err) {
            host.toast.error(err.message || "Не удалось открыть подзадачу");
          }
        };

        const handleLaunchIssue = async (issueId) => {
          const activeTasks = ((compData && compData.component_tasks) || []).filter((t) => !t.archived);
          if (activeTasks.length === 0) {
            host.toast.info("Сначала нажмите «+ Новый запуск», чтобы создать задачу компонента.");
            openWorkModal();
            return;
          }
          if (activeTasks.length === 1) {
            await launchIssueWithParent(issueId, activeTasks[0].task_id);
            return;
          }
          setPickParentIssueId(issueId);
        };

        const handleIssueStatus = async (issueId, status) => {
          try {
            const res = await callAction("blago.issue.status", { issue_id: issueId, status });
            const applied = (res && res.applied_status) || status;
            if (res && res.fallback) {
              host.toast.info(`Статус ${issueId} переведён в ${applied} (DONE доступен только Мастеру)`);
            } else {
              host.toast.success(`Статус ${issueId} обновлён на ${applied}`);
            }
            loadComponent(selectedCompId);
            return applied;
          } catch (err) {
            host.toast.error(err.message || "Ошибка обновления статуса");
            loadComponent(selectedCompId);
            return null;
          }
        };

        const handleManualTime = async (e) => {
          e.preventDefault();
          const mins = parseInt(manualMins, 10);
          if (!mins || mins <= 0) {
            host.toast.error("Укажите количество минут");
            return;
          }
          if (!manualIssueId) {
            host.toast.error("Выберите задачу Благороста");
            return;
          }
          try {
            const summary = await callAction("blago.time.manual", {
              component_id: selectedCompId,
              issue_id: manualIssueId,
              minutes: mins,
              note: manualNote,
            });
            setCompData((prev) => (prev ? Object.assign({}, prev, { master_time_summary: summary }) : prev));
            setTimeModal(false);
            setManualNote("");
            host.toast.success(`Добавлено ${mins} мин в задачу ${manualIssueId}`);
          } catch (err) {
            host.toast.error(err.message || "Ошибка записи времени");
          }
        };

        const handleSaveArtifact = async (e) => {
          e.preventDefault();
          if (!artTitle.trim() || !artContent.trim()) return;
          try {
            const art = await callAction("blago.artifact.save", {
              scope: "component",
              target_id: selectedCompId,
              title: artTitle.trim(),
              kind: artKind,
              content: artContent,
              publish_mode: "manual",
            });
            setNewArtModal(false);
            setArtTitle("");
            setArtContent("");
            setSelArtifactId(art.id);
            host.toast.success("Артефакт сохранён");
            loadComponent(selectedCompId);
          } catch (err) {
            host.toast.error(err.message || "Ошибка сохранения артефакта");
          }
        };

        const handlePublishArtifact = async (artifactId) => {
          try {
            await callAction("blago.artifact.publish", { artifact_id: artifactId });
            host.toast.success("Артефакт опубликован в Благорост");
            loadComponent(selectedCompId);
          } catch (err) {
            host.toast.error(err.message || "Ошибка публикации");
          }
        };

        const handleCreateComponentVersion = async (e) => {
          e.preventDefault();
          if (!selectedCompId || verBusy) return;
          setVerBusy(true);
          try {
            const payload = {
              component_id: selectedCompId,
              mode: verMode,
              copy_team_invitations: verInvite,
              move_unfinished_issues: verMoveIssues,
              copy_metrics: true,
              copy_development_repository_url: true,
            };
            if (verMode === "custom") {
              payload.set_version = verCustom.trim();
            }
            const res = await callAction("blago.component.create_version", payload);
            setVerModal(false);
            const title = (res && res.component && res.component.title) || "Новая версия";
            const newId = res && res.component && res.component.id ? String(res.component.id) : "";
            host.toast.success(
              `Создана версия «${title}»` +
                (res && res.invitations_created ? ` · приглашений: ${res.invitations_created}` : "") +
                (res && res.moved_issues_count ? ` · задач: ${res.moved_issues_count}` : "")
            );
            const projs = await callAction("blago.projects", {});
            setProjects((projs && projs.projects) || []);
            if (newId) setSelectedCompId(newId);
          } catch (err) {
            host.toast.error(err.message || "Не удалось создать новую версию компонента");
          } finally {
            setVerBusy(false);
          }
        };

        if (loading) {
          return h("div", { className: "kpb-root", style: { alignItems: "center", justifyContent: "center" } }, "Загрузка Благороста...");
        }

        if (!me || !me.linked) {
          return h(
            "div",
            { className: "kpb-root", style: { alignItems: "center", justifyContent: "center", padding: "2rem" } },
            h(
              "form",
              { className: "kpb-card", style: { width: "100%", maxWidth: "420px", display: "flex", flexDirection: "column", gap: "0.75rem" }, onSubmit: handleLogin },
              h("h2", { style: { margin: 0, fontSize: "1.1rem" } }, "Вход в Благорост"),
              h("p", { style: { margin: 0, color: "var(--muted-foreground)", fontSize: "0.8125rem" } }, "Изолированная сессия пользователя. Список проектов и права синхронизации определяются вашим аккаунтом."),
              !challengeId
                ? h(
                    React.Fragment,
                    null,
                    h("input", { className: "kpb-input", type: "email", placeholder: "Email", value: email, onChange: (e) => setEmail(e.target.value), required: true }),
                    h("input", { className: "kpb-input", type: "password", placeholder: "Пароль", value: password, onChange: (e) => setPassword(e.target.value), required: true }),
                    h(
                      "div",
                      { className: "kpb-row" },
                      h("input", { className: "kpb-input", style: { flex: 1 }, placeholder: "Кооператив", value: coopname, onChange: (e) => setCoopname(e.target.value) }),
                      h(
                        "select",
                        { className: "kpb-select", style: { width: "130px" }, value: env, onChange: (e) => setEnv(e.target.value) },
                        h("option", { value: "production" }, "production"),
                        h("option", { value: "development" }, "development")
                      )
                    )
                  )
                : h("input", { className: "kpb-input", placeholder: "Код 2FA", value: twoFACode, onChange: (e) => setTwoFACode(e.target.value), required: true, autoFocus: true }),
              loginErr ? h("div", { style: { color: "#ef4444", fontSize: "0.8rem" } }, loginErr) : null,
              h(
                "button",
                { type: "submit", className: "kpb-btn kpb-btn-primary", disabled: loginBusy },
                loginBusy ? "Вход..." : challengeId ? "Подтвердить 2FA" : "Войти"
              )
            )
          );
        }

        const comp = compData && compData.component;
        const proj = compData && compData.project;
        const rootTask = compData && compData.root_task;
        const compTasks = ((compData && compData.component_tasks) || []).filter((t) => !t.archived);
        const issues = (compData && compData.issues) || [];
        const allArtifacts = compData ? [...(compData.artifacts || []), ...(compData.project_artifacts || [])] : [];
        const activeArt = allArtifacts.find((a) => a.id === selArtifactId) || allArtifacts[0] || null;
        const timeSummary = compData && compData.master_time_summary;
        const timeLogs = (timeSummary && timeSummary.logs) || [];
        const totalMasterMins = (timeSummary && timeSummary.total_minutes) || 0;
        const issueTimeMap = {};
        ((timeSummary && timeSummary.by_issue) || []).forEach((it) => {
          if (it && it.blago_issue_id) issueTimeMap[it.blago_issue_id] = it;
        });
        const workIssuesForTime = issues.filter(
          (iss) => !String(iss.title || "").includes("Управление производством") && !String(iss.title || "").includes("[MASTER]")
        );
        const openManualTimeModal = () => {
          const preferred =
            workIssuesForTime.find((i) => i.status === "IN_PROGRESS" || i.status === "ON_REVIEW") ||
            workIssuesForTime.find((i) => i.status !== "DONE" && i.status !== "CANCELED") ||
            workIssuesForTime[0];
          setManualIssueId(preferred ? preferred.id : "");
          setTimeModal(true);
        };

        const masterBadgeEl = (() => {
          const badge = h(
            "button",
            {
              type: "button",
              className: "kpb-badge",
              style: { cursor: "pointer", border: "1px solid var(--border)" },
              title: UI.Tooltip
                ? undefined
                : `Учтено по задачам компонента: ${totalMasterMins} мин (${formatHours(totalMasterMins)}). Нажмите, чтобы открыть историю.`,
              onClick: () => {
                setHistoryInitCompId(comp ? comp.blago_id : "");
                setViewMode("time_history");
              },
            },
            `Мастер: ${totalMasterMins} мин`
          );
          const recentLogs = timeLogs.slice(0, 6);
          const tip = h(
            "div",
            { className: "kpb-timer-tip" },
            h(
              "div",
              { className: "kpb-timer-tip-head" },
              h("span", null, `Учёт Мастера · #${comp ? comp.blago_id : ""}`),
              h("span", { style: { fontVariantNumeric: "tabular-nums" } }, `${totalMasterMins} мин (${formatHours(totalMasterMins)})`)
            ),
            recentLogs.length === 0
              ? h("div", { style: { color: "var(--muted-foreground)" } }, "Записей времени по задачам этого компонента пока нет.")
              : h(
                  "div",
                  { className: "kpb-timer-tip-list" },
                  recentLogs.map((l) =>
                    h(
                      "div",
                      { key: l.id, className: "kpb-timer-tip-row" },
                      h(
                        "span",
                        { className: "kpb-timer-tip-name" },
                        [
                          l.blago_issue_id || "без задачи",
                          l.blago_issue_title || l.note || formatShortTime(l.stopped_at || l.started_at),
                        ].filter(Boolean).join(" · ")
                      ),
                      h(
                        "span",
                        { className: "kpb-timer-tip-val" },
                        `+${l.minutes}м`,
                        h("span", { className: "kpb-timer-tip-meta" }, l.synced_to_blago ? "✓" : "⏳")
                      )
                    )
                  )
                ),
            h(
              "div",
              { className: "kpb-timer-tip-foot" },
              "Распределяется по рабочим задачам · Нажмите, чтобы открыть историю"
            )
          );
          return renderTooltip(badge, tip);
        })();

        const creationCtx = openModal && host.context && typeof host.context.getTaskCreationContext === "function"
          ? host.context.getTaskCreationContext(getWsId())
          : null;
        const validRepoIdSet = new Set((catalog.repositories || []).map((r) => r.ID || r.id));
        const nativeInitialRepos = ((launchComp && launchComp.repo_ids) || [])
          .filter((rid) => validRepoIdSet.size === 0 || validRepoIdSet.has(rid))
          .map((rid) => ({ repository_id: rid }));

        return h(
          "div",
          { className: "kpb-root" },
          sidebarOpen
            ? h(
                "aside",
                { className: "kpb-sidebar" },
                h(
                  "div",
                  { className: "kpb-sidebar-head" },
                  h(
                    "div",
                    { className: "kpb-row", style: { justifyContent: "space-between" } },
                    h("strong", null, "Благорост"),
                    h(
                      "div",
                      { className: "kpb-row", style: { gap: "0.25rem" } },
                      h("button", { className: "kpb-btn kpb-btn-sm", onClick: handleSync, disabled: me.sync_in_progress, title: "Синхронизировать с Благоростом" }, me.sync_in_progress ? "⟳" : "↻"),
                      h("button", { className: "kpb-btn kpb-btn-sm", onClick: () => setSidebarOpen(false), title: "Свернуть дерево" }, "«")
                    )
                  ),
                  h("input", { className: "kpb-input", placeholder: "Поиск проекта или компонента...", value: search, onChange: (e) => setSearch(e.target.value) }),
                  h(
                    "div",
                    { className: "kpb-row", style: { justifyContent: "space-between", fontSize: "0.75rem", color: "var(--muted-foreground)" } },
                    h("span", null, `@${me.account.blago_username}`),
                    h("button", { type: "button", className: "kpb-btn kpb-btn-sm", onClick: handleLogout }, "Выйти")
                  ),
                  h(
                    "button",
                    {
                      type: "button",
                      className: "kpb-sidebar-nav-btn" + (viewMode === "time_history" ? " active" : ""),
                      onClick: () => {
                        setHistoryInitCompId("");
                        setViewMode("time_history");
                      },
                    },
                    h("span", null, "📊 История времени Мастера"),
                    h("span", { style: { fontSize: "0.72rem", opacity: 0.8 } }, "→")
                  )
                ),
                h(
                  "div",
                  { className: "kpb-tree" },
                  me.sync_in_progress && projects.length === 0
                    ? h("div", { style: { padding: "1rem", color: "var(--muted-foreground)" } }, "Идёт первичная синхронизация проектов...")
                    : filteredProjects.map((p) =>
                        h(
                          "div",
                          { key: p.blago_id, className: "kpb-proj-group" },
                          h("div", { className: "kpb-proj-title" }, h("span", null, `#${p.blago_id} ${p.title}`), h("span", null, String((p.components || []).length))),
                          (p.components || []).map((c) =>
                            h(
                              "div",
                              {
                                key: c.blago_id,
                                className: "kpb-comp-item" + (viewMode === "component" && selectedCompId === c.blago_id ? " active" : ""),
                                onClick: () => {
                                  setViewMode("component");
                                  setSelectedCompId(c.blago_id);
                                },
                              },
                              h("span", { style: { overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" } }, `#${c.blago_id} ${c.title}`),
                              c.root_task_id ? h("span", { className: "kpb-badge kpb-badge-ok", title: "Связана с задачей BLAGODEV" }, "●") : null
                            )
                          )
                        )
                      )
                )
              )
            : null,
          h(
            "main",
            { className: "kpb-main" },
            viewMode === "time_history"
              ? h(
                  React.Fragment,
                  null,
                  h(
                    "div",
                    { className: "kpb-topbar" },
                    h(
                      "div",
                      { className: "kpb-row" },
                      !sidebarOpen ? h("button", { className: "kpb-btn kpb-btn-sm", onClick: () => setSidebarOpen(true) }, "☰ Проекты") : null,
                      h(
                        "div",
                        null,
                        h("div", { style: { fontSize: "0.75rem", color: "var(--muted-foreground)" } }, "Учёт времени Мастера"),
                        h("div", { style: { fontWeight: 600, fontSize: "1rem" } }, "История распределения по дням и задачам")
                      )
                    ),
                    h(
                      "div",
                      { className: "kpb-row" },
                      h(MasterTimerControl)
                    )
                  ),
                  h(
                    "div",
                    { className: "kpb-body" },
                    h(MasterTimeHistoryView, {
                      compact: false,
                      initialComponentId: historyInitCompId,
                      onSelectComponent: (cid) => {
                        setViewMode("component");
                        setSelectedCompId(cid);
                      },
                      onOpenSchedule: () => timerStore.openScheduleModal(),
                    })
                  )
                )
              : !comp
              ? h(
                  React.Fragment,
                  null,
                  h(
                    "div",
                    { className: "kpb-topbar" },
                    h(
                      "div",
                      { className: "kpb-row" },
                      !sidebarOpen ? h("button", { className: "kpb-btn kpb-btn-sm", onClick: () => setSidebarOpen(true) }, "☰ Проекты") : null,
                      h("div", { style: { fontWeight: 600, fontSize: "0.95rem" } }, "Благорост")
                    ),
                    h(
                      "div",
                      { className: "kpb-row" },
                      h(MasterTimerControl)
                    )
                  ),
                  h(
                    "div",
                    { className: "kpb-body", style: { display: "flex", flexDirection: "column", alignItems: "center", justifyContent: "center", gap: "0.75rem", color: "var(--muted-foreground)" } },
                    !sidebarOpen ? h("button", { className: "kpb-btn", onClick: () => setSidebarOpen(true) }, "Показать дерево проектов") : null,
                    h("div", null, compLoading ? "Загрузка компонента..." : "Выберите компонент слева, чтобы открыть его задачу, подзадачи, артефакты и контекст."),
                    h(
                      "button",
                      {
                        type: "button",
                        className: "kpb-btn",
                        onClick: () => {
                          setHistoryInitCompId("");
                          setViewMode("time_history");
                        },
                      },
                      "📊 Открыть историю распределения времени Мастера"
                    )
                  )
                )
              : h(
                  React.Fragment,
                  null,
                  h(
                    "div",
                    { className: "kpb-topbar" },
                    h(
                      "div",
                      { className: "kpb-row" },
                      !sidebarOpen ? h("button", { className: "kpb-btn kpb-btn-sm", onClick: () => setSidebarOpen(true) }, "☰ Проекты") : null,
                      h(
                        "div",
                        null,
                        h("div", { style: { fontSize: "0.75rem", color: "var(--muted-foreground)" } }, proj ? `Проект #${proj.blago_id} · ${proj.title}` : ""),
                        h("div", { style: { fontWeight: 600, fontSize: "1rem" } }, `#${comp.blago_id} ${comp.title}`)
                      ),
                      h("span", { className: "kpb-badge" }, comp.status || "ACTIVE")
                    ),
                    h(
                      "div",
                      { className: "kpb-row" },
                      h(MasterTimerControl, { onStopped: () => loadComponent(comp.blago_id) }),
                      h("span", { className: "kpb-sep", "aria-hidden": "true" }),
                      // Master time summary + manual adjustment for this component
                      masterBadgeEl,
                      h("button", { className: "kpb-btn kpb-btn-sm", title: "Добавить время Мастера вручную", onClick: openManualTimeModal }, "+ Время"),
                      h(
                        "button",
                        {
                          className: "kpb-btn kpb-btn-sm",
                          title: "Создать следующую юридическую версию компонента",
                          onClick: () => {
                            setVerMode("minor");
                            setVerCustom("1.0");
                            setVerInvite(true);
                            setVerMoveIssues(true);
                            setVerModal(true);
                          },
                        },
                        "+ Версия"
                      ),
                      // Primary Component -> Native Task CTA (show quick open only when exactly 1 active launch)
                      compTasks.length === 1
                        ? h(
                            "button",
                            {
                              className: "kpb-btn",
                              onClick: () => host.navigate(`/tasks/${compTasks[0].task_id}`),
                            },
                            "Открыть активную →"
                          )
                        : null,
                      h("button", { className: "kpb-btn kpb-btn-primary", onClick: openWorkModal }, "+ Новый запуск")
                    )
                  ),
                  h(
                    "div",
                    { className: "kpb-tabs" },
                    h("button", { className: "kpb-tab" + (tab === "issues" ? " active" : ""), onClick: () => setTab("issues") }, `Задачи и подзадачи (${issues.length})`),
                    h("button", { className: "kpb-tab" + (tab === "artifacts" ? " active" : ""), onClick: () => setTab("artifacts") }, `Артефакты (${allArtifacts.length})`),
                    h("button", { className: "kpb-tab" + (tab === "context" ? " active" : ""), onClick: () => setTab("context") }, "Контекст (Чаты и Звонки)"),
                    h("button", { className: "kpb-tab" + (tab === "description" ? " active" : ""), onClick: () => setTab("description") }, "Описание")
                  ),
                  h(
                    "div",
                    { className: "kpb-body" },
                    tab === "issues"
                      ? h(
                          "div",
                          { style: { display: "flex", flexDirection: "column", gap: "1rem" } },
                          compTasks.length > 0
                            ? h(
                                "div",
                                { className: "kpb-card", style: { padding: "0.75rem 1rem", display: "flex", flexDirection: "column", gap: "0.5rem" } },
                                h("div", { style: { fontWeight: 600, fontSize: "0.8125rem" } }, `Активные запуски компонента (${compTasks.length})`),
                                compTasks.map((ct) =>
                                  h(
                                    "div",
                                    { key: ct.task_id, className: "kpb-row", style: { justifyContent: "space-between", padding: "0.35rem 0", borderTop: "1px solid var(--border)" } },
                                    h(
                                      "div",
                                      { className: "kpb-row" },
                                      ct.blago_issue_id
                                        ? h(
                                            "button",
                                            {
                                              type: "button",
                                              className: "kpb-badge",
                                              style: { fontFamily: "monospace", cursor: "pointer", border: "1px solid var(--border)" },
                                              title: "Открыть связанную задачу Благороста",
                                              onClick: () => {
                                                const match = issues.find((i) => i.id === ct.blago_issue_id);
                                                openIssueDetail(match || { id: ct.blago_issue_id, title: ct.title });
                                              },
                                            },
                                            ct.blago_issue_id
                                          )
                                        : null,
                                      h("strong", { style: { fontSize: "0.8125rem" } }, ct.title),
                                      ct.workflow_name ? h("span", { className: "kpb-badge" }, ct.workflow_name) : null,
                                      (ct.step_name || ct.state) ? h("span", { className: "kpb-badge kpb-badge-ok" }, ct.step_name || ct.state) : null
                                    ),
                                    h("button", { className: "kpb-btn kpb-btn-sm", onClick: () => host.navigate(`/tasks/${ct.task_id}`) }, "Открыть →")
                                  )
                                )
                              )
                            : null,
                          h(
                            "div",
                            { className: "kpb-card", style: { padding: 0, overflow: "hidden" } },
                            issues.length === 0
                              ? h("div", { style: { padding: "1.5rem", color: "var(--muted-foreground)" } }, "Задач Благороста в этом компоненте пока нет.")
                              : h(
                                  "table",
                                  { className: "kpb-table" },
                                  h(
                                    "thead",
                                    null,
                                    h("tr", null, h("th", null, "ID"), h("th", null, "Задача"), h("th", null, "Статус"), h("th", { style: { textAlign: "right" } }, "Время Мастера"), h("th", null, "Действие"))
                                  ),
                                  h(
                                    "tbody",
                                    null,
                                    issues.map((iss) => {
                                      const issTime = issueTimeMap[iss.id];
                                      return h(
                                        "tr",
                                        { key: iss.id },
                                        h("td", { style: { fontFamily: "monospace", whiteSpace: "nowrap", cursor: "pointer" }, onClick: () => openIssueDetail(iss) }, iss.id),
                                        h("td", { style: { cursor: "pointer" }, onClick: () => openIssueDetail(iss) }, iss.title),
                                        h(
                                          "td",
                                          null,
                                          h(
                                            "select",
                                            {
                                              className: "kpb-select",
                                              style: { width: "140px" },
                                              value: iss.status || "TODO",
                                              onChange: (e) => handleIssueStatus(iss.id, e.target.value),
                                            },
                                            ["BACKLOG", "TODO", "IN_PROGRESS", "ON_REVIEW", "DONE", "CANCELED"].map((st) => h("option", { key: st, value: st }, st))
                                          )
                                        ),
                                        h(
                                          "td",
                                          { style: { textAlign: "right", whiteSpace: "nowrap", fontVariantNumeric: "tabular-nums" } },
                                          issTime && issTime.minutes > 0
                                            ? h(
                                                "span",
                                                {
                                                  className: "kpb-badge " + (issTime.unsynced_count > 0 ? "kpb-badge-err" : "kpb-badge-ok"),
                                                  title: issTime.unsynced_count > 0 ? `Не отправлено записей: ${issTime.unsynced_count}` : "Время Мастера отправлено в Благорост",
                                                },
                                                `${formatDurationRU(issTime.minutes)} (${formatHours(issTime.minutes)})`
                                              )
                                            : h("span", { style: { color: "var(--muted-foreground)" } }, "—")
                                        ),
                                        h(
                                          "td",
                                          null,
                                          iss.subtask_id
                                            ? h("button", { className: "kpb-btn kpb-btn-sm", onClick: () => host.navigate(`/tasks/${iss.subtask_id}`) }, "Открыть →")
                                            : h("button", { className: "kpb-btn kpb-btn-sm", onClick: () => handleLaunchIssue(iss.id) }, "В работу →")
                                        )
                                      );
                                    })
                                  )
                                )
                          )
                        )
                      : null,
                    tab === "description"
                      ? h(
                          "div",
                          { className: "kpb-card kpb-md" },
                          comp.description
                            ? h("div", { dangerouslySetInnerHTML: { __html: renderSimpleMarkdown(comp.description) } })
                            : h("div", { style: { color: "var(--muted-foreground)" } }, "Описание компонента не заполнено.")
                        )
                      : null,
                    tab === "artifacts"
                      ? h(
                          "div",
                          { style: { display: "flex", flexDirection: "column", gap: "0.75rem" } },
                          h(
                            "div",
                            { className: "kpb-row", style: { justifyContent: "space-between" } },
                            h("span", { style: { color: "var(--muted-foreground)", fontSize: "0.8125rem" } }, "Артефакты компонента и родительского проекта"),
                            h("button", { className: "kpb-btn kpb-btn-sm kpb-btn-primary", onClick: () => setNewArtModal(true) }, "+ Новый артефакт")
                          ),
                          h(
                            "div",
                            { className: "kpb-split" },
                            h(
                              "div",
                              { className: "kpb-card", style: { padding: "0.5rem", display: "flex", flexDirection: "column", gap: "0.25rem", maxHeight: "65vh", overflowY: "auto" } },
                              allArtifacts.length === 0
                                ? h("div", { style: { padding: "1rem", color: "var(--muted-foreground)" } }, "Артефактов пока нет.")
                                : allArtifacts.map((a) =>
                                    h(
                                      "div",
                                      {
                                        key: a.id,
                                        className: "kpb-comp-item" + (activeArt && activeArt.id === a.id ? " active" : ""),
                                        style: { marginLeft: 0 },
                                        onClick: () => setSelArtifactId(a.id),
                                      },
                                      h("span", { style: { overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" } }, a.title)
                                    )
                                  )
                            ),
                            h(
                              "div",
                              { className: "kpb-card", style: { maxHeight: "65vh", overflowY: "auto" } },
                              !activeArt
                                ? h("div", { style: { color: "var(--muted-foreground)" } }, "Выберите артефакт слева.")
                                : artLoading
                                  ? h("div", { style: { color: "var(--muted-foreground)" } }, "Загрузка документа...")
                                  : (() => {
                                      const fullArt = (loadedArtifact && loadedArtifact.id === activeArt.id) ? loadedArtifact : activeArt;
                                      const parsed = stripFrontmatter(fullArt.content);
                                      return h(
                                        "div",
                                        null,
                                        h(
                                          "div",
                                          { className: "kpb-row", style: { justifyContent: "space-between", marginBottom: "0.75rem", paddingBottom: "0.5rem", borderBottom: "1px solid var(--border)" } },
                                          h("div", { style: { fontWeight: 600 } }, fullArt.title),
                                          h(
                                            "div",
                                            { className: "kpb-row" },
                                            h("span", { className: "kpb-badge " + (fullArt.publish_status === "published" ? "kpb-badge-ok" : "kpb-badge-warn") }, fullArt.publish_status === "published" ? "Опубликован" : "Черновик"),
                                            fullArt.publish_status !== "published"
                                              ? h("button", { className: "kpb-btn kpb-btn-sm kpb-btn-primary", onClick: () => handlePublishArtifact(fullArt.id) }, "Опубликовать в Благорост")
                                              : null
                                          )
                                        ),
                                        parsed.frontmatter
                                          ? h(
                                              "details",
                                              { style: { marginBottom: "0.75rem", fontSize: "0.75rem", color: "var(--muted-foreground)" } },
                                              h("summary", { style: { cursor: "pointer" } }, "Метаданные документа"),
                                              h("pre", { style: { background: "var(--muted)", padding: "0.5rem", borderRadius: "0.375rem", overflowX: "auto" } }, parsed.frontmatter)
                                            )
                                          : null,
                                        h("div", { className: "kpb-md", dangerouslySetInnerHTML: { __html: renderSimpleMarkdown(parsed.body) } })
                                      );
                                    })()
                            )
                          )
                        )
                      : null,
                    tab === "context"
                      ? h(
                          "div",
                          { style: { display: "flex", flexDirection: "column", gap: "0.75rem" } },
                          h(
                            "div",
                            { className: "kpb-row" },
                            h("button", { className: "kpb-btn kpb-btn-sm" + (ctxMode === "chat" ? " kpb-btn-primary" : ""), onClick: () => setCtxMode("chat") }, "Чат проекта"),
                            h("button", { className: "kpb-btn kpb-btn-sm" + (ctxMode === "meetings" ? " kpb-btn-primary" : ""), onClick: () => setCtxMode("meetings") }, "Звонки и заметки"),
                            ctxMode === "chat"
                              ? h("input", { className: "kpb-input", style: { maxWidth: "280px" }, placeholder: "Поиск по чату...", value: ctxQuery, onChange: (e) => setCtxQuery(e.target.value) })
                              : null
                          ),
                          ctxMode === "chat"
                            ? chatFiles.length === 0
                              ? h("div", { className: "kpb-card", style: { color: "var(--muted-foreground)" } }, "Сообщений чата за последние 30 дней не найдено.")
                              : chatFiles.map((f) =>
                                  h(
                                    "div",
                                    { key: f.file, className: "kpb-card" },
                                    h("div", { style: { fontWeight: 600, marginBottom: "0.5rem" } }, f.date),
                                    h("div", { className: "kpb-md", dangerouslySetInnerHTML: { __html: renderSimpleMarkdown(f.content) } })
                                  )
                                )
                            : h(
                                "div",
                                { className: "kpb-split" },
                                h(
                                  "div",
                                  { className: "kpb-card", style: { padding: "0.5rem", display: "flex", flexDirection: "column", gap: "0.25rem" } },
                                  meetings.length === 0
                                    ? h("div", { style: { padding: "1rem", color: "var(--muted-foreground)" } }, "Записей звонков пока нет.")
                                    : meetings.map((m) =>
                                        h(
                                          "div",
                                          {
                                            key: m.name,
                                            className: "kpb-comp-item" + (selMeeting && selMeeting.name === m.name ? " active" : ""),
                                            style: { marginLeft: 0 },
                                            onClick: () => {
                                              callAction("blago.context.meetings", {
                                                project_id: comp.project_blago_id,
                                                meeting_name: m.name,
                                              }).then((res) => {
                                                if (res.meetings && res.meetings[0]) setSelMeeting(res.meetings[0]);
                                              });
                                            },
                                          },
                                          h("span", { style: { overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" } }, m.name),
                                          m.is_memo ? h("span", { className: "kpb-badge kpb-badge-ok" }, "memo") : null
                                        )
                                      )
                                ),
                                h(
                                  "div",
                                  { className: "kpb-card", style: { maxHeight: "65vh", overflowY: "auto" } },
                                  !selMeeting
                                    ? h("div", { style: { color: "var(--muted-foreground)" } }, "Выберите звонок слева.")
                                    : h("div", { className: "kpb-md", dangerouslySetInnerHTML: { __html: renderSimpleMarkdown(selMeeting.content || "") } })
                                )
                              )
                        )
                      : null
                  )
                )
          ),
          // Open Component Task Modal (fallback for hosts without the native dialog)
          openModal && !UI.TaskCreateDialog
            ? h(
                "div",
                { className: "kpb-modal-backdrop", onClick: () => setOpenModal(false) },
                h(
                  "div",
                  { className: "kpb-modal", onClick: (e) => e.stopPropagation() },
                  h("h3", { style: { margin: 0 } }, `Новый запуск компонента #${comp && comp.blago_id}`),
                  h(
                    "label",
                    { style: { display: "flex", flexDirection: "column", gap: "0.25rem" } },
                    h("span", { style: { fontSize: "0.75rem", color: "var(--muted-foreground)" } }, "Название запуска (необязательно)"),
                    h("input", { className: "kpb-input", value: launchTitle, onChange: (e) => setLaunchTitle(e.target.value), placeholder: "Оставь пустым — назовётся по первому сообщению" })
                  ),
                  h(
                    "label",
                    { style: { display: "flex", flexDirection: "column", gap: "0.25rem" } },
                    h("span", { style: { fontSize: "0.75rem", color: "var(--muted-foreground)" } }, "Workflow (маршрут поставки)"),
                    h(
                      "select",
                      { className: "kpb-select", value: wfId, onChange: (e) => setWfId(e.target.value) },
                      (catalog.workflows || []).map((w) => h("option", { key: w.ID || w.id, value: w.ID || w.id }, w.Name || w.name))
                    ),
                    (() => {
                      const selWf = (catalog.workflows || []).find((w) => (w.ID || w.id) === wfId);
                      const wfName = ((selWf && (selWf.Name || selWf.name)) || "").toLowerCase();
                      const isFull = wfName.includes("полный") || wfName.includes("bmad") || wfName.includes("релиз");
                      return h(
                        "span",
                        { style: { fontSize: "0.72rem", color: "var(--muted-foreground)" } },
                        isFull
                          ? "Полный цикл компонента: задачи в Благоросте и подзадачи создаются на этапе Эпиков."
                          : "Быстрая задача: автоматически создаст и свяжет задачу в Благоросте (сразу по названию или после первого сообщения)."
                      );
                    })()
                  ),
                  h(
                    "div",
                    { style: { display: "flex", flexDirection: "column", gap: "0.35rem" } },
                    h("span", { style: { fontSize: "0.75rem", color: "var(--muted-foreground)" } }, "Репозитории (первый выбранный — основной для запуска)"),
                    (catalog.repositories || []).map((r) => {
                      const rid = r.ID || r.id;
                      const idx = selRepos.indexOf(rid);
                      const checked = idx >= 0;
                      const isPrimary = idx === 0;
                      return h(
                        "div",
                        { key: rid, className: "kpb-row", style: { justifyContent: "space-between", flexWrap: "nowrap" } },
                        h(
                          "label",
                          { className: "kpb-row", style: { cursor: "pointer", minWidth: 0, flex: 1 } },
                          h("input", {
                            type: "checkbox",
                            checked,
                            onChange: () => setSelRepos((prev) => (prev.includes(rid) ? prev.filter((x) => x !== rid) : [...prev, rid])),
                          }),
                          h("span", { style: { overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" } }, r.Name || r.name)
                        ),
                        checked
                          ? isPrimary
                            ? h("span", { className: "kpb-badge kpb-badge-ok" }, "Основной")
                            : h(
                                "div",
                                { className: "kpb-row", style: { gap: "0.25rem", flexWrap: "nowrap" } },
                                h("span", { className: "kpb-badge" }, "Доп."),
                                h(
                                  "button",
                                  {
                                    type: "button",
                                    className: "kpb-btn kpb-btn-sm",
                                    onClick: () => setSelRepos((prev) => [rid, ...prev.filter((x) => x !== rid)]),
                                  },
                                  "Сделать основным"
                                )
                              )
                          : null
                      );
                    }),
                    selRepos.length > 1
                      ? h(
                          "span",
                          { style: { fontSize: "0.72rem", color: "var(--muted-foreground)" } },
                          "Локальный исполнитель откроет основной репозиторий без worktree; дополнительные попадут в контекст задачи."
                        )
                      : null
                  ),
                  h(
                    "label",
                    { className: "kpb-row", style: { cursor: "pointer" } },
                    h("input", { type: "checkbox", checked: syncSubs, onChange: (e) => setSyncSubs(e.target.checked) }),
                    h("span", null, "Создать подзадачи из открытых задач Благороста")
                  ),
                  h(
                    "label",
                    { className: "kpb-row", style: { cursor: "pointer" } },
                    h("input", { type: "checkbox", checked: startAgent, onChange: (e) => setStartAgent(e.target.checked) }),
                    h("span", null, "Сразу запустить агента на задаче")
                  ),
                  h(
                    "div",
                    { className: "kpb-row", style: { justifyContent: "flex-end" } },
                    h("button", { className: "kpb-btn", onClick: () => setOpenModal(false) }, "Отмена"),
                    h("button", { className: "kpb-btn kpb-btn-primary", disabled: openBusy, onClick: submitOpenTask }, openBusy ? "Создание..." : "Создать задачу и открыть")
                  )
                )
              )
            : null,
          // Issue detail modal (lazy-loaded Markdown)
          selIssue
            ? h(
                "div",
                { className: "kpb-modal-backdrop", onClick: () => setSelIssue(null) },
                h(
                  "div",
                  { className: "kpb-modal", style: { maxWidth: "740px" }, onClick: (e) => e.stopPropagation() },
                  h(
                    "div",
                    { className: "kpb-row", style: { justifyContent: "space-between" } },
                    h("h3", { style: { margin: 0 } }, `${selIssue.id} · ${selIssue.title}`),
                    h("button", { className: "kpb-btn kpb-btn-sm", onClick: () => setSelIssue(null) }, "✕")
                  ),
                  h(
                    "div",
                    { className: "kpb-row", style: { justifyContent: "space-between" } },
                    h(
                      "select",
                      {
                        className: "kpb-select",
                        style: { width: "160px" },
                        value: selIssue.status || "TODO",
                        onChange: async (e) => {
                          const st = e.target.value;
                          const applied = await handleIssueStatus(selIssue.id, st);
                          if (applied) {
                            setSelIssue(Object.assign({}, selIssue, { status: applied }));
                          }
                        },
                      },
                      ["BACKLOG", "TODO", "IN_PROGRESS", "ON_REVIEW", "DONE", "CANCELED"].map((st) => h("option", { key: st, value: st }, st))
                    ),
                    selIssue.subtask_id
                      ? h("button", { className: "kpb-btn kpb-btn-primary kpb-btn-sm", onClick: () => { setSelIssue(null); host.navigate(`/tasks/${selIssue.subtask_id}`); } }, "Открыть →")
                      : h("button", { className: "kpb-btn kpb-btn-primary kpb-btn-sm", onClick: () => { const id = selIssue.id; setSelIssue(null); handleLaunchIssue(id); } }, "В работу →")
                  ),
                  issueLoading
                    ? h("div", { style: { color: "var(--muted-foreground)" } }, "Загрузка описания задачи...")
                    : selIssue.description
                      ? h("div", { className: "kpb-md", dangerouslySetInnerHTML: { __html: renderSimpleMarkdown(stripFrontmatter(selIssue.description).body) } })
                      : h("div", { style: { color: "var(--muted-foreground)" } }, "Описание задачи пустое.")
                )
              )
            : null,
          // Pick parent launch modal (when 2+ active component tasks)
          pickParentIssueId
            ? h(
                "div",
                { className: "kpb-modal-backdrop", onClick: () => setPickParentIssueId("") },
                h(
                  "div",
                  { className: "kpb-modal", onClick: (e) => e.stopPropagation() },
                  h("h3", { style: { margin: 0 } }, `Выберите запуск для задачи ${pickParentIssueId}`),
                  compTasks.map((ct) =>
                    h(
                      "button",
                      {
                        key: ct.task_id,
                        className: "kpb-btn",
                        style: { justifyContent: "space-between", width: "100%" },
                        onClick: () => launchIssueWithParent(pickParentIssueId, ct.task_id),
                      },
                      h("span", null, ct.title),
                      h("span", { className: "kpb-badge" }, ct.workflow_name || ct.state)
                    )
                  ),
                  h(
                    "div",
                    { className: "kpb-row", style: { justifyContent: "flex-end" } },
                    h("button", { className: "kpb-btn", onClick: () => setPickParentIssueId("") }, "Отмена")
                  )
                )
              )
            : null,
          // Manual time modal
          timeModal
            ? h(
                "div",
                { className: "kpb-modal-backdrop", onClick: () => setTimeModal(false) },
                h(
                  "form",
                  { className: "kpb-modal", onClick: (e) => e.stopPropagation(), onSubmit: handleManualTime },
                  h("h3", { style: { margin: 0 } }, "Добавить время Мастера"),
                  workIssuesForTime.length === 0
                    ? h("div", { style: { color: "#ef4444", fontSize: "0.8rem" } }, "В этом компоненте нет рабочих задач Благороста. Сначала создайте задачу.")
                    : h(
                        "select",
                        {
                          className: "kpb-select",
                          value: manualIssueId,
                          onChange: (e) => setManualIssueId(e.target.value),
                          required: true,
                        },
                        workIssuesForTime.map((iss) =>
                          h("option", { key: iss.id, value: iss.id }, `${iss.id} · ${iss.title} (${iss.status || "TODO"})`)
                        )
                      ),
                  h("input", { className: "kpb-input", type: "number", min: 1, max: 1440, value: manualMins, onChange: (e) => setManualMins(e.target.value), placeholder: "Минуты", required: true }),
                  h("input", { className: "kpb-input", value: manualNote, onChange: (e) => setManualNote(e.target.value), placeholder: "Заметка (что сделали)" }),
                  h(
                    "div",
                    { className: "kpb-row", style: { justifyContent: "flex-end" } },
                    h("button", { type: "button", className: "kpb-btn", onClick: () => setTimeModal(false) }, "Отмена"),
                    h("button", { type: "submit", className: "kpb-btn kpb-btn-primary", disabled: workIssuesForTime.length === 0 || !manualIssueId }, "Записать")
                  )
                )
              )
            : null,
          // New artifact modal
          newArtModal
            ? h(
                "div",
                { className: "kpb-modal-backdrop", onClick: () => setNewArtModal(false) },
                h(
                  "form",
                  { className: "kpb-modal", onClick: (e) => e.stopPropagation(), onSubmit: handleSaveArtifact },
                  h("h3", { style: { margin: 0 } }, "Новый артефакт"),
                  h("input", { className: "kpb-input", value: artTitle, onChange: (e) => setArtTitle(e.target.value), placeholder: "Название (например, PRD v1)", required: true }),
                  h(
                    "select",
                    { className: "kpb-select", value: artKind, onChange: (e) => setArtKind(e.target.value) },
                    h("option", { value: "prd" }, "PRD"),
                    h("option", { value: "arch" }, "Архитектура"),
                    h("option", { value: "ux" }, "UX / Дизайн"),
                    h("option", { value: "doc" }, "Документация")
                  ),
                  h("textarea", { className: "kpb-textarea", rows: 8, value: artContent, onChange: (e) => setArtContent(e.target.value), placeholder: "Markdown-содержимое...", required: true }),
                  h(
                    "div",
                    { className: "kpb-row", style: { justifyContent: "flex-end" } },
                    h("button", { type: "button", className: "kpb-btn", onClick: () => setNewArtModal(false) }, "Отмена"),
                    h("button", { type: "submit", className: "kpb-btn kpb-btn-primary" }, "Сохранить")
                  )
                )
              )
            : null,
          verModal && comp
            ? h(
                "div",
                { className: "kpb-modal-bg", onClick: () => !verBusy && setVerModal(false) },
                h(
                  "form",
                  { className: "kpb-modal", onClick: (e) => e.stopPropagation(), onSubmit: handleCreateComponentVersion },
                  h("h3", { style: { margin: 0, fontSize: "1rem" } }, `Новая версия — #${comp.blago_id} ${comp.title}`),
                  h(
                    "select",
                    { className: "kpb-select", value: verMode, onChange: (e) => setVerMode(e.target.value) },
                    h("option", { value: "minor" }, "Минорная версия X.(Y+1)"),
                    h("option", { value: "major" }, "Мажорная версия (X+1).0"),
                    h("option", { value: "custom" }, "Указать номер X.Y вручную (например 1.0)")
                  ),
                  verMode === "custom"
                    ? h("input", {
                        className: "kpb-input",
                        placeholder: "Например 1.0 или 2.0",
                        value: verCustom,
                        onChange: (e) => setVerCustom(e.target.value),
                        required: true,
                      })
                    : null,
                  h(
                    "label",
                    { style: { display: "flex", alignItems: "center", gap: "0.5rem", fontSize: "0.85rem" } },
                    h("input", { type: "checkbox", checked: verInvite, onChange: (e) => setVerInvite(e.target.checked) }),
                    "Пригласить участников предыдущей версии"
                  ),
                  h(
                    "label",
                    { style: { display: "flex", alignItems: "center", gap: "0.5rem", fontSize: "0.85rem" } },
                    h("input", { type: "checkbox", checked: verMoveIssues, onChange: (e) => setVerMoveIssues(e.target.checked) }),
                    "Перенести незавершённые задачи без коммитов"
                  ),
                  h(
                    "div",
                    { className: "kpb-row", style: { justifyContent: "flex-end" } },
                    h("button", { type: "button", className: "kpb-btn", disabled: verBusy, onClick: () => setVerModal(false) }, "Отмена"),
                    h("button", { type: "submit", className: "kpb-btn kpb-btn-primary", disabled: verBusy }, verBusy ? "Создание..." : "Создать версию")
                  )
                )
              )
            : null,
          // Native Kandev task-create dialog: provider/model, executor, workflow
          // and per-step agent overrides stay owned by the standard flow.
          openModal && UI.TaskCreateDialog && launchComp
            ? h(UI.TaskCreateDialog, {
                open: openModal,
                onOpenChange: handleNativeOpenChange,
                mode: "create",
                workspaceId: getWsId() || null,
                workflowId: wfId || (creationCtx ? creationCtx.workflowId : null),
                defaultStepId: creationCtx ? creationCtx.defaultStepId : null,
                steps: creationCtx && Array.isArray(creationCtx.steps) ? creationCtx.steps : [],
                initialValues: { repositories: nativeInitialRepos },
                createTask: createTaskViaBlago,
                onSuccess: handleNativeCreated,
                aboveDescriptionSlot: h(
                  "div",
                  { style: { fontSize: "0.75rem", color: "var(--muted-foreground)" } },
                  `Компонент #${launchComp.blago_id} — ${launchComp.title}`
                ),
                descriptionPlaceholder: "Опишите задачу для агента...",
              })
            : null
        );
      }

      function BlagoTimePage() {
        return h(BlagoPage, { defaultViewMode: "time_history" });
      }

      registry.registerNavItem({
        id: "blago-main",
        label: "Благорост",
        path: "/blago",
        section: "main",
      });
      registry.registerRoute("/blago", BlagoPage);
      registry.registerRoute("/blago/time", BlagoTimePage);
      registry.registerComponent("main-top-bar", TopBarWidget);
    },

    destroy() {
      if (activeTimerStoreCleanup) {
        activeTimerStoreCleanup();
        activeTimerStoreCleanup = null;
      }
      const el = document.getElementById(STYLE_ID);
      if (el) el.remove();
    },
  });
})();
