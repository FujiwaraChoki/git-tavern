package web

const templates = `
{{define "chrome_top"}}
<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{.Title}} — gittavern</title>
  <link rel="icon" type="image/png" href="/favicon.png">
  <link rel="preconnect" href="https://fonts.googleapis.com">
  <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
  <link href="https://fonts.googleapis.com/css2?family=Geist:wght@400;500;600;700&family=Geist+Mono:wght@400;500;600;700&display=swap" rel="stylesheet">
  <style>
    :root {
      --bg:       #ffffff;
      --bg-soft:  #fafafa;
      --bg-sunk:  #f4f4f4;
      --fg:       #0a0a0a;
      --fg-soft:  #262626;
      --mute:     #8a8a8a;
      --rule:     #ececec;
      --rule-d:   #d4d4d4;
      --code-bg:  #fafafa;
      --accent-bg: #0a0a0a;
      --accent-fg: #ffffff;
      --radius-sm: 6px;
      --radius:    10px;
      --radius-lg: 14px;
      --sans: "Geist", ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif;
      --mono: "Geist Mono", ui-monospace, SFMono-Regular, Menlo, monospace;
      --shadow-sm: 0 1px 0 rgba(0,0,0,.02);
      --shadow:    0 1px 2px rgba(0,0,0,.04), 0 4px 16px rgba(0,0,0,.04);
    }
    * { box-sizing: border-box; }
    html, body {
      margin: 0; padding: 0;
      background: var(--bg);
      color: var(--fg);
      font-family: var(--mono);
      font-size: 13px;
      line-height: 1.65;
      font-weight: 400;
      font-feature-settings: "calt" 1, "ss02" 1;
      -webkit-font-smoothing: antialiased;
      text-rendering: optimizeLegibility;
    }
    a { color: inherit; text-decoration: none; border-bottom: 1px solid var(--rule-d); transition: border-color .15s, color .15s; }
    a:not(.bare):hover { border-bottom-color: var(--fg); }
    a.bare, .bare { border-bottom: 0; }
    a.bare:hover { color: var(--fg); }
    ::selection { background: var(--fg); color: var(--bg); }

    .shell { width: min(880px, calc(100vw - 32px)); margin: 0 auto; padding: 24px 0 80px; }

    /* topbar */
    .topbar {
      display: flex; justify-content: space-between; align-items: center;
      padding: 10px 14px;
      margin-bottom: 18px;
      background: var(--bg);
      border: 1px solid var(--rule);
      border-radius: var(--radius);
      box-shadow: var(--shadow-sm);
      position: sticky; top: 12px; z-index: 10;
      backdrop-filter: saturate(140%) blur(8px);
    }
    .topbar .left { display: flex; align-items: center; gap: 10px; }
    .topbar .left a.brand {
      display: inline-flex; align-items: center; gap: 10px;
      border-bottom: 0;
      font-family: var(--sans);
      font-weight: 600;
      letter-spacing: -0.01em;
    }
    .topbar .left a.brand:hover { color: var(--fg); }
    .topbar .left .logo {
      width: 24px; height: 24px;
      image-rendering: pixelated;
      image-rendering: crisp-edges;
      display: block;
      border-radius: 6px;
    }
    .topbar .left .v {
      color: var(--mute); margin-left: 4px;
      font-size: 11px;
      padding: 2px 8px;
      background: var(--bg-sunk);
      border-radius: 999px;
    }
    .topbar .right { display: flex; gap: 4px; align-items: center; color: var(--mute); flex-wrap: wrap; }
    .topbar .right a {
      border-bottom: 0;
      color: var(--fg-soft);
      padding: 6px 10px;
      border-radius: var(--radius-sm);
      font-size: 12px;
      transition: background .12s, color .12s;
    }
    .topbar .right a:hover { color: var(--fg); background: var(--bg-sunk); }
    .topbar .right .sep { display: none; }
    .topbar .right form { display: inline; margin: 0; padding: 0; }
    .topbar .right button.linkish {
      background: transparent; border: 0;
      padding: 6px 10px;
      border-radius: var(--radius-sm);
      color: var(--fg-soft); font: inherit; font-size: 12px;
      cursor: pointer;
      min-height: 0;
      transition: background .12s, color .12s;
    }
    .topbar .right button.linkish:hover { color: var(--fg); background: var(--bg-sunk); }

    hr {
      border: 0; border-top: 1px solid var(--rule);
      margin: 0;
    }

    /* page-wide vertical rhythm */
    section { padding: 24px 0; }
    section + section { border-top: 1px solid var(--rule); }
    .section-tight { padding: 14px 0; }

    h1, h2, h3 {
      margin: 0;
      font-family: var(--sans);
      font-weight: 600;
      letter-spacing: -0.01em;
    }
    h1 { font-size: 18px; }
    h2 { font-size: 13px; font-weight: 600; }
    h3 { font-size: 13px; font-weight: 600; }
    h1.lede {
      font-family: var(--sans);
      font-size: 22px;
      font-weight: 600;
      letter-spacing: -0.02em;
      line-height: 1.25;
    }
    p { margin: 0 0 8px; }
    p:last-child { margin-bottom: 0; }
    .lead {
      color: var(--fg-soft);
      max-width: 64ch;
      font-family: var(--sans);
      font-size: 14px;
      line-height: 1.6;
    }
    .muted { color: var(--mute); }
    .small { font-size: 11px; }

    .col-head {
      display: flex; justify-content: space-between; align-items: baseline;
      gap: 18px;
      margin: 0 0 12px;
    }
    .col-head h2 { font-weight: 600; }
    .col-head .right { color: var(--mute); font-size: 11px; }

    /* forms */
    form { margin: 0; }
    .form-row {
      display: grid; grid-template-columns: 110px 1fr; gap: 14px;
      align-items: center;
      padding: 10px 0;
      border-bottom: 1px solid var(--rule);
    }
    .form-row:first-child { border-top: 1px solid var(--rule); }
    .form-row > label {
      color: var(--mute);
      margin: 0;
      font-size: 12px;
    }
    .form-row > .field { padding: 0; }
    input, textarea, select {
      display: block; width: 100%;
      background: var(--bg);
      border: 1px solid var(--rule);
      color: var(--fg);
      font-family: inherit; font-size: 13px;
      padding: 8px 12px;
      outline: none;
      border-radius: var(--radius-sm);
      line-height: 1.5;
      transition: border-color .12s, box-shadow .12s;
    }
    textarea { min-height: 80px; resize: vertical; }
    select { appearance: none; padding-right: 28px;
      background-image: linear-gradient(45deg, transparent 50%, var(--mute) 50%), linear-gradient(135deg, var(--mute) 50%, transparent 50%);
      background-position: calc(100% - 14px) 50%, calc(100% - 9px) 50%;
      background-size: 5px 5px, 5px 5px;
      background-repeat: no-repeat;
    }
    input:focus, textarea:focus, select:focus {
      color: var(--fg);
      border-color: var(--fg);
      box-shadow: 0 0 0 3px rgba(0,0,0,.06);
    }
    input::placeholder, textarea::placeholder { color: var(--mute); }
    input:disabled { color: var(--mute); cursor: not-allowed; background: var(--bg-sunk); }
    input[type=password] { letter-spacing: .1em; }
    input[type=checkbox] { width: auto; display: inline-block; accent-color: var(--fg); }

    .form-actions { display: flex; gap: 8px; padding-top: 18px; flex-wrap: wrap; align-items: center; }

    /* buttons */
    button, .button {
      display: inline-flex;
      align-items: center; justify-content: center;
      border: 1px solid var(--fg);
      background: var(--accent-bg);
      color: var(--accent-fg);
      padding: 8px 16px;
      font-family: inherit; font-size: 12px;
      font-weight: 500;
      cursor: pointer;
      text-decoration: none;
      border-radius: var(--radius-sm);
      line-height: 1.4;
      min-height: 0;
      transition: transform .08s ease, background .12s, color .12s, border-color .12s, box-shadow .12s;
      box-shadow: var(--shadow-sm);
    }
    button:hover, .button:hover {
      background: #1f1f1f;
    }
    button:active, .button:active { transform: translateY(1px); box-shadow: none; }
    .button.ghost {
      background: var(--bg);
      border-color: var(--rule-d);
      color: var(--fg);
    }
    .button.ghost:hover {
      background: var(--bg-sunk);
    }
    .button.bare {
      border: 0; padding: 0; color: var(--fg-soft);
      background: transparent;
      border-radius: 0;
      box-shadow: none;
      border-bottom: 1px solid var(--rule-d);
    }
    .button.bare:hover { background: transparent; color: var(--fg); border-bottom-color: var(--fg); }

    /* tabs */
    .tabs {
      display: flex; gap: 4px;
      padding: 6px;
      margin-bottom: 6px;
      background: var(--bg-sunk);
      border-radius: var(--radius);
      border: 1px solid var(--rule);
    }
    .tabs a {
      border-bottom: 0;
      color: var(--mute);
      padding: 6px 12px;
      border-radius: var(--radius-sm);
      font-size: 12px;
      transition: background .12s, color .12s;
    }
    .tabs a:hover { color: var(--fg); }
    .tabs a.active {
      color: var(--fg);
      background: var(--bg);
      box-shadow: var(--shadow-sm);
    }
    .tabs a.active::before, .tabs a.active::after { content: ""; }
    .tabs .count {
      color: var(--mute); margin-left: 6px; font-size: 11px;
      padding: 1px 6px;
      background: var(--bg-sunk);
      border-radius: 999px;
    }
    .tabs a.active .count { background: var(--bg); border: 1px solid var(--rule); }

    /* profile header */
    .profile-head {
      display: grid; grid-template-columns: 64px 1fr;
      gap: 18px; align-items: center;
      padding: 24px 0 18px;
    }
    .avatar {
      width: 64px; height: 64px;
      display: flex; align-items: center; justify-content: center;
      background: var(--accent-bg);
      border: 1px solid var(--accent-bg);
      color: var(--accent-fg);
      font-family: var(--sans);
      font-size: 24px; font-weight: 600;
      border-radius: var(--radius);
      box-shadow: var(--shadow-sm);
      overflow: hidden;
    }
    .avatar img {
      width: 100%; height: 100%;
      display: block;
      object-fit: cover;
    }
    .avatar-upload {
      margin: 0;
      width: 64px; height: 64px;
    }
    .avatar-trigger {
      width: 64px; height: 64px;
      display: block;
      padding: 0;
      border: 0;
      background: transparent;
      cursor: pointer;
      border-radius: var(--radius);
      box-shadow: none;
    }
    .avatar-trigger:hover,
    .avatar-trigger:active {
      background: transparent;
      transform: none;
      box-shadow: none;
    }
    .avatar-trigger:hover .avatar,
    .avatar-trigger:focus-visible .avatar {
      box-shadow: 0 0 0 3px rgba(0,0,0,.08), var(--shadow-sm);
      transform: translateY(-1px);
    }
    .avatar-upload input {
      position: absolute;
      width: 1px; height: 1px;
      opacity: 0;
      pointer-events: none;
    }
    .profile-head .handle {
      font-family: var(--sans);
      font-weight: 600; font-size: 20px;
      letter-spacing: -0.01em;
      margin: 0 0 4px;
    }
    .profile-head .meta-line { display: flex; gap: 14px; flex-wrap: wrap; color: var(--mute); font-size: 12px; padding: 0; }
    .profile-head .meta-line .k { color: var(--mute); }
    .profile-head .meta-line .v { color: var(--fg-soft); }

    /* dashboard cards */
    .stat-row {
      display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px;
      padding: 4px 0;
    }
    .stat {
      border: 1px solid var(--rule);
      padding: 14px 16px;
      display: flex; flex-direction: column; gap: 6px;
      border-radius: var(--radius);
      background: var(--bg);
      box-shadow: var(--shadow-sm);
      transition: border-color .12s, box-shadow .12s;
    }
    .stat:hover { border-color: var(--rule-d); }
    .stat .k {
      color: var(--mute);
      font-size: 11px;
      text-transform: uppercase;
      letter-spacing: 0.06em;
    }
    .stat .v {
      font-family: var(--sans);
      font-size: 22px; font-weight: 600;
      letter-spacing: -0.01em;
    }
    .stat a { border-bottom: 0; color: inherit; }
    .stat a:hover { color: var(--fg); }
    @media (max-width: 640px) { .stat-row { grid-template-columns: 1fr; } }

    /* repo list (home) */
    .repo-list {
      margin: 0;
      border: 1px solid var(--rule);
      border-radius: var(--radius);
      overflow: hidden;
      background: var(--bg);
      box-shadow: var(--shadow-sm);
    }
    .repo-list a, .repo-list > div {
      display: grid; grid-template-columns: minmax(180px, 1fr) 2fr;
      gap: 16px;
      padding: 12px 16px;
      border-bottom: 1px solid var(--rule);
      border-radius: 0;
      align-items: baseline;
      transition: background .12s;
    }
    .repo-list a:last-child, .repo-list > div:last-child { border-bottom: 0; }
    .repo-list a:hover { background: var(--bg-sunk); }
    .repo-list .name { color: var(--fg); font-weight: 500; }
    .repo-list .desc { color: var(--mute); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .repo-list .foot {
      grid-column: 1 / -1;
      color: var(--mute);
      font-size: 11px;
      padding-top: 2px;
      overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
    }

    /* repo header */
    .repo-head { padding: 22px 0 16px; }
    .repo-head .crumbs { color: var(--mute); margin-bottom: 8px; font-size: 12px; }
    .repo-head .crumbs a {
      border-bottom: 0;
      padding: 2px 6px;
      border-radius: 4px;
      transition: background .12s;
    }
    .repo-head .crumbs a:hover { color: var(--fg); background: var(--bg-sunk); }
    .repo-head .crumbs .sep { color: var(--mute); padding: 0 4px; }
    .repo-head h1.repo-title {
      font-family: var(--sans);
      font-size: 22px; font-weight: 600;
      letter-spacing: -0.02em;
      margin: 0 0 6px;
    }
    .repo-head .repo-desc { color: var(--fg-soft); max-width: 70ch; margin: 0; font-family: var(--sans); font-size: 14px; }

    /* meta line */
    .meta {
      display: flex; flex-wrap: wrap; gap: 6px 8px;
      color: var(--mute); font-size: 12px;
      padding: 12px 0 6px;
    }
    .meta .k { color: var(--mute); }
    .meta .v { color: var(--fg-soft); }
    .meta .sep { display: none; }
    .meta > span:not(.sep) {
      padding: 3px 10px;
      background: var(--bg-sunk);
      border: 1px solid var(--rule);
      border-radius: 999px;
    }

    /* clone strip */
    .clone {
      display: flex; align-items: center;
      background: var(--code-bg);
      border: 1px solid var(--rule);
      border-radius: var(--radius);
      padding: 10px 14px;
      cursor: copy;
      position: relative;
      font-size: 12px;
      overflow-x: auto;
      white-space: nowrap;
      box-shadow: var(--shadow-sm);
    }
    .clone::before { content: "$"; color: var(--mute); flex-shrink: 0; padding-right: 12px; }
    .clone code { padding-right: 72px; color: var(--fg); font-family: var(--mono); }
    .clone::after {
      content: "copy"; position: absolute; right: 8px; top: 50%; transform: translateY(-50%);
      color: var(--fg-soft); font-size: 11px;
      padding: 4px 10px; background: var(--bg);
      border: 1px solid var(--rule-d);
      border-radius: var(--radius-sm);
      transition: background .12s, color .12s, border-color .12s;
    }
    .clone:hover::after { color: var(--accent-fg); background: var(--accent-bg); border-color: var(--accent-bg); }
    .clone.copied::after { content: "copied"; color: var(--accent-fg); background: var(--accent-bg); border-color: var(--accent-bg); }

    /* file rows */
    .files {
      margin-top: 4px;
      border: 1px solid var(--rule);
      border-radius: var(--radius);
      overflow: hidden;
      background: var(--bg);
      box-shadow: var(--shadow-sm);
    }
    .files a {
      display: grid; grid-template-columns: 1fr auto;
      gap: 16px;
      padding: 8px 16px;
      border-bottom: 1px solid var(--rule);
      border-radius: 0;
      transition: background .12s;
    }
    .files a:last-child { border-bottom: 0; }
    .files a:hover { background: var(--bg-sunk); }
    .files .name { color: var(--fg); }
    .files .name.tree::before { content: "▸ "; color: var(--mute); }
    .files .name.blob::before { content: "  "; color: var(--mute); }
    .files .name.parent { color: var(--mute); }
    .files .name.parent::before { content: ".."; }
    .files .meta-cell { color: var(--mute); font-size: 11px; }

    /* commit list */
    .commits {
      border: 1px solid var(--rule);
      border-radius: var(--radius);
      overflow: hidden;
      background: var(--bg);
      box-shadow: var(--shadow-sm);
    }
    .commits a, .commits > div {
      display: grid; grid-template-columns: 90px 1fr auto;
      gap: 14px;
      padding: 10px 16px;
      border-bottom: 1px solid var(--rule);
      align-items: baseline;
      transition: background .12s;
    }
    .commits a:last-child, .commits > div:last-child { border-bottom: 0; }
    .commits a:hover { background: var(--bg-sunk); }
    .commits .hash {
      color: var(--fg-soft); font-size: 11px;
      padding: 2px 8px;
      background: var(--bg-sunk);
      border-radius: 999px;
      display: inline-block;
      width: fit-content;
    }
    .commits .subject { color: var(--fg); }
    .commits .by { color: var(--mute); font-size: 11px; text-align: right; white-space: nowrap; }

    /* readme */
    .readme {
      background: var(--bg);
      border: 1px solid var(--rule);
      border-radius: var(--radius);
      padding: 18px 20px;
      margin-top: 14px;
      box-shadow: var(--shadow-sm);
    }
    .readme h3 {
      margin: 0 0 12px;
      padding-bottom: 10px;
      border-bottom: 1px solid var(--rule);
      color: var(--mute);
      font-family: var(--sans);
      font-weight: 500;
      font-size: 12px;
      text-transform: uppercase;
      letter-spacing: 0.06em;
    }
    .readme pre {
      font-family: var(--mono); font-size: 12.5px; line-height: 1.6;
      white-space: pre-wrap; overflow-wrap: anywhere;
      margin: 0; color: var(--fg);
    }

    /* code box */
    .codebox {
      background: var(--bg);
      border: 1px solid var(--rule);
      border-radius: var(--radius);
      font-family: var(--mono);
      font-size: 12px;
      overflow: hidden;
      box-shadow: var(--shadow-sm);
    }
    .codebox-head {
      display: flex; align-items: center; gap: 10px;
      padding: 8px 14px;
      background: var(--bg-sunk);
      border-bottom: 1px solid var(--rule);
      color: var(--mute);
      font-size: 11px;
    }
    .codebox-head .path { color: var(--fg); font-weight: 500; }
    .code-row { display: grid; grid-template-columns: 56px minmax(0, 1fr); }
    .line-no {
      color: var(--mute);
      text-align: right;
      padding: 0 14px;
      user-select: none;
      border-right: 1px solid var(--rule);
      background: var(--bg-sunk);
      font-size: 11px;
    }
    .line-code {
      padding: 0 14px;
      margin: 0;
      white-space: pre-wrap;
      overflow-wrap: anywhere;
      font-family: var(--mono);
      font-size: 12px;
      line-height: 1.65;
    }
    .patch {
      padding: 16px 18px;
      margin: 0;
      white-space: pre-wrap;
      overflow-x: auto;
      font-family: var(--mono);
      font-size: 12px;
      line-height: 1.6;
      color: var(--fg);
    }
    .pierre-diff {
      padding: 10px;
      overflow-x: auto;
    }
    .pierre-diff[data-rendered="true"] .diff-fallback { display: none; }
    .pierre-diff-rendered {
      display: grid;
      gap: 12px;
      min-width: 0;
    }
    .pierre-diff-rendered > div {
      border: 1px solid var(--rule);
      overflow: hidden;
      background: var(--bg);
      border-radius: var(--radius);
    }

    /* keys */
    .keys {
      border: 1px solid var(--rule);
      border-radius: var(--radius);
      overflow: hidden;
      background: var(--bg);
      box-shadow: var(--shadow-sm);
    }
    .keys a, .keys .key-row {
      display: grid; grid-template-columns: 1fr auto;
      gap: 16px;
      padding: 12px 16px;
      border-bottom: 1px solid var(--rule);
      align-items: baseline;
      transition: background .12s;
    }
    .keys a:last-child, .keys .key-row:last-child { border-bottom: 0; }
    .keys a:hover { background: var(--bg-sunk); }
    .keys .key-name { color: var(--fg); font-weight: 500; }
    .keys .key-fp { color: var(--mute); font-size: 11px; display: block; word-break: break-all; font-family: var(--mono); }
    .keys .badge { color: var(--mute); font-size: 11px; }
    .label {
      display: inline-block;
      border: 1px solid var(--rule-d);
      padding: 2px 8px;
      font-size: 11px;
      color: var(--fg-soft);
      margin-right: 4px;
      border-radius: 999px;
      background: var(--bg-sunk);
    }
    code, pre code {
      font-family: var(--mono);
      background: var(--bg-sunk);
      padding: 1px 6px;
      border-radius: 4px;
      font-size: 0.92em;
    }
    pre code { background: transparent; padding: 0; }

    /* footer */
    footer.foot {
      margin-top: 60px;
      padding: 16px 0;
      border-top: 1px solid var(--rule);
      color: var(--mute);
      font-size: 11px;
      display: flex; justify-content: space-between;
    }

    /* misc */
    .stack > * + * { margin-top: 8px; }
    .stack-tight > * + * { margin-top: 4px; }
    .h-spacer { height: 14px; }
    .empty { color: var(--mute); padding: 12px 0; }

    /* toasts */
    .toast-stack {
      position: fixed;
      top: 16px; right: 16px;
      z-index: 1000;
      display: flex; flex-direction: column; gap: 8px;
      width: min(360px, calc(100vw - 32px));
      pointer-events: none;
    }
    .toast {
      pointer-events: auto;
      display: grid;
      grid-template-columns: 14px 1fr auto;
      gap: 12px;
      align-items: start;
      padding: 12px 14px;
      background: var(--bg);
      color: var(--fg);
      border: 1px solid var(--rule);
      border-radius: var(--radius);
      box-shadow: 0 8px 28px rgba(0,0,0,.10), 0 1px 3px rgba(0,0,0,.04);
      font-size: 12.5px;
      line-height: 1.5;
      transform: translateY(-6px);
      opacity: 0;
      transition: transform .18s ease, opacity .18s ease;
    }
    .toast.is-visible { transform: translateY(0); opacity: 1; }
    .toast.is-leaving { transform: translateY(-6px); opacity: 0; }
    .toast::before {
      content: "";
      width: 8px; height: 8px;
      margin-top: 6px;
      border-radius: 50%;
      background: var(--fg);
    }
    .toast.toast-success::before { background: var(--fg); }
    .toast.toast-error {
      border-color: var(--fg);
      background: var(--accent-bg);
      color: var(--accent-fg);
    }
    .toast.toast-error::before { background: var(--accent-fg); }
    .toast .toast-body {
      min-width: 0;
      overflow-wrap: anywhere;
      font-family: var(--mono);
    }
    .toast .toast-close {
      background: transparent;
      border: 0;
      color: inherit;
      font: inherit;
      font-size: 14px;
      line-height: 1;
      cursor: pointer;
      padding: 0 2px;
      opacity: .55;
      box-shadow: none;
      border-radius: 4px;
      transition: opacity .12s, background .12s;
      align-self: start;
    }
    .toast .toast-close:hover { opacity: 1; background: rgba(127,127,127,.12); }

    @media (max-width: 640px) {
      .topbar { flex-direction: column; align-items: stretch; gap: 8px; position: static; }
      .topbar .right { justify-content: flex-start; }
      .repo-list a, .repo-list > div { grid-template-columns: 1fr; gap: 2px; }
      .commits a, .commits > div { grid-template-columns: 80px 1fr; }
      .commits .by { grid-column: 2; text-align: left; padding-top: 0; }
      .form-row { grid-template-columns: 1fr; gap: 6px; padding: 12px 0; }
      .form-row > label { padding-bottom: 0; }
      footer.foot { flex-direction: column; gap: 4px; }
    }
  </style>
</head>
<body>
  <div class="toast-stack" id="toast-stack" aria-live="polite" aria-atomic="true">
    {{if .Notice}}<div class="toast toast-success" data-auto="1"><div class="toast-body">{{.Notice}}</div><button type="button" class="toast-close" aria-label="dismiss">×</button></div>{{end}}
    {{if .Error}}<div class="toast toast-error" data-auto="1"><div class="toast-body">{{.Error}}</div><button type="button" class="toast-close" aria-label="dismiss">×</button></div>{{end}}
  </div>
  <main class="shell">
    <header class="topbar">
      <div class="left">
        <a class="brand" href="/"><img class="logo" src="/static/logo.png" alt="git-tavern"><span>git-tavern</span></a>
        <span class="v"> · v0.1</span>
      </div>
      <div class="right">
        {{if .SignedIn}}
          <a href="/u/{{.CurrentUser.Username}}">@{{.CurrentUser.Username}}</a>
          <span class="sep">·</span>
          <a href="/new">new</a>
          <span class="sep">·</span>
          <a href="/import">import</a>
          <span class="sep">·</span>
          <a href="/search">search</a>
          <span class="sep">·</span>
          <a href="/notifications">inbox</a>
          <span class="sep">·</span>
          <a href="/settings">settings</a>
          <span class="sep">·</span>
          <form method="post" action="/logout"><button class="linkish" type="submit">sign out</button></form>
        {{else}}
          <a href="/login">sign in</a>
          <span class="sep">·</span>
          <a href="/signup">sign up</a>
        {{end}}
      </div>
    </header>
    <hr>
{{end}}

{{define "chrome_bottom"}}
    <footer class="foot">
      <div>gittavern · v0.1</div>
      <div>git, plain.</div>
    </footer>
  </main>
  <script>
    (function(){
      var stack = document.getElementById('toast-stack');
      if (!stack) return;
      function dismiss(node){
        if (!node || node.dataset.dismissing === '1') return;
        node.dataset.dismissing = '1';
        node.classList.remove('is-visible');
        node.classList.add('is-leaving');
        setTimeout(function(){ if (node.parentNode) node.parentNode.removeChild(node); }, 220);
      }
      function activate(node){
        var btn = node.querySelector('.toast-close');
        if (btn) btn.addEventListener('click', function(){ dismiss(node); });
        requestAnimationFrame(function(){ node.classList.add('is-visible'); });
        if (node.dataset.auto === '1') {
          var ms = parseInt(node.dataset.duration || '5000', 10);
          setTimeout(function(){ dismiss(node); }, ms);
        }
      }
      Array.prototype.forEach.call(stack.querySelectorAll('.toast'), activate);
      window.toast = function(message, opts){
        opts = opts || {};
        var node = document.createElement('div');
        node.className = 'toast toast-' + (opts.type || 'success');
        node.dataset.auto = opts.auto === false ? '0' : '1';
        if (opts.duration) node.dataset.duration = String(opts.duration);
        var body = document.createElement('div');
        body.className = 'toast-body';
        body.textContent = message;
        var close = document.createElement('button');
        close.type = 'button';
        close.className = 'toast-close';
        close.setAttribute('aria-label', 'dismiss');
        close.textContent = '×';
        node.appendChild(body); node.appendChild(close);
        stack.appendChild(node);
        activate(node);
        return node;
      };
      // strip notice/error from URL once shown so reload doesn't re-toast
      try {
        var u = new URL(window.location.href);
        if (u.searchParams.has('notice') || u.searchParams.has('error')) {
          u.searchParams.delete('notice');
          u.searchParams.delete('error');
          window.history.replaceState({}, document.title, u.pathname + (u.search ? u.search : '') + u.hash);
        }
      } catch (e) { /* noop */ }
    })();
    document.querySelectorAll('[data-copy]').forEach(function(el){
      el.addEventListener('click', function(){
        var text = el.getAttribute('data-copy');
        if (navigator.clipboard) {
          navigator.clipboard.writeText(text).then(function(){
            el.classList.add('copied');
            setTimeout(function(){ el.classList.remove('copied'); }, 1100);
            if (window.toast) window.toast('copied to clipboard');
          });
        }
      });
    });
    (async function(){
      var blocks = document.querySelectorAll('.pierre-diff');
      if (!blocks.length) return;
      try {
        var diffs = await import('https://esm.sh/@pierre/diffs@1.1.19');
        blocks.forEach(function(block, blockIndex){
          var source = block.querySelector('script[type="application/json"]');
          if (!source) return;
          var patch = JSON.parse(source.textContent || '""');
          var parsed = diffs.parsePatchFiles(patch, 'gittavern-' + blockIndex, false);
          var files = [];
          parsed.forEach(function(item){ (item.files || []).forEach(function(file){ files.push(file); }); });
          if (!files.length) return;
          var mount = document.createElement('div');
          mount.className = 'pierre-diff-rendered';
          block.appendChild(mount);
          files.forEach(function(fileDiff){
            var container = document.createElement('div');
            mount.appendChild(container);
            var renderer = new diffs.FileDiff({
              diffStyle: block.getAttribute('data-layout') || 'split',
              diffIndicators: 'bars',
              lineDiffType: 'word-alt',
              overflow: 'wrap',
              theme: 'github-light'
            });
            renderer.render({ fileDiff: fileDiff, fileContainer: container });
          });
          block.setAttribute('data-rendered', 'true');
        });
      } catch (err) {
        console.warn('Pierre Diffs rendering failed; falling back to raw patches.', err);
      }
    })();
  </script>
</body>
</html>
{{end}}

{{define "home"}}
{{template "chrome_top" .}}
{{if .SignedIn}}
    <section>
      <h1 class="lede">welcome back, @{{.CurrentUser.Username}}.</h1>
      <p class="lead">a forge that starts with git. create a repo, push over ssh, browse the result.</p>
    </section>

    <section>
      <div class="col-head">
        <h2>at a glance</h2>
        <span class="right">@{{.CurrentUser.Username}}</span>
      </div>
      <div class="stat-row">
        <div class="stat">
          <span class="k">repositories</span>
          <span class="v"><a href="/u/{{.CurrentUser.Username}}?tab=repositories">{{.TotalRepos}}</a></span>
        </div>
        <div class="stat">
          <span class="k">inbox</span>
          <span class="v"><a href="/notifications">open</a></span>
        </div>
        <div class="stat">
          <span class="k">git remote</span>
          <span class="v small muted">git@{{.SSHAddr}}</span>
        </div>
      </div>
    </section>

    <section>
      <div class="col-head">
        <h2>recent repositories</h2>
        <a class="bare muted small" href="/u/{{.CurrentUser.Username}}?tab=repositories">all →</a>
      </div>
      {{if .Recent}}
      <div class="repo-list">
        {{range .Recent}}
        <a class="bare" href="/r/{{.Owner}}/{{.Name}}/">
          <span class="name">{{.FullName}}</span>
          <span class="desc">{{if .Description}}{{.Description}}{{else}}—{{end}}</span>
          <span class="foot">ssh://git@{{$.SSHAddr}}/{{.FullName}}.git</span>
        </a>
        {{end}}
      </div>
      {{else}}
      <p class="empty">no repositories yet. <a href="/new">create your first</a>.</p>
      {{end}}
    </section>
{{else}}
    <section>
      <h1 class="lede">a forge that starts with git.</h1>
      <p class="lead">create a repo, push with normal git over ssh, and browse the result. v0 prototype.</p>
      <div class="form-actions">
        <a class="button" href="/signup">create account</a>
        <a class="button ghost" href="/login">sign in</a>
      </div>
    </section>

    <section>
      <div class="col-head">
        <h2>how it works</h2>
        <span class="right">three steps</span>
      </div>
      <div class="repo-list">
        <div>
          <span class="name">1 · sign up</span>
          <span class="desc">handle, email, password. that's it.</span>
        </div>
        <div>
          <span class="name">2 · add an ssh key</span>
          <span class="desc">paste your public key. used for push and fetch.</span>
        </div>
        <div>
          <span class="name">3 · push</span>
          <span class="desc">normal git. ssh://git@{{.SSHAddr}}/{owner}/{repo}.git</span>
        </div>
      </div>
    </section>
{{end}}
{{template "chrome_bottom" .}}
{{end}}

{{define "settings"}}
{{template "chrome_top" .}}
    <section class="repo-head">
      <div class="crumbs"><a href="/">gittavern</a><span class="sep">/</span>settings</div>
      <h1 class="repo-title">settings</h1>
      <p class="repo-desc">account, authentication, and organization controls.</p>
    </section>
    <section>
      <div class="col-head">
        <h2>account</h2>
        <span class="right">@{{.CurrentUser.Username}}</span>
      </div>
      <form method="post" action="/settings/profile">
        <div class="form-row">
          <label for="profile_picture_url">picture</label>
          <div class="field"><input id="profile_picture_url" name="profile_picture_url" type="url" value="{{.CurrentUser.ProfilePictureURL}}" placeholder="https://example.com/avatar.png"></div>
        </div>
        <div class="form-actions">
          <button type="submit">save profile</button>
        </div>
      </form>
      <div class="h-spacer"></div>
      <div class="repo-list">
        <a class="bare" href="/u/{{.CurrentUser.Username}}">
          <span class="name">profile</span>
          <span class="desc">{{.CurrentUser.Email}}</span>
        </a>
        <a class="bare" href="/settings/keys">
          <span class="name">ssh keys</span>
          <span class="desc">{{len .CurrentUser.SSHKeys}} configured</span>
        </a>
        <a class="bare" href="/settings/tokens">
          <span class="name">personal access tokens</span>
          <span class="desc">{{len .Tokens}} active</span>
        </a>
      </div>
    </section>
    <section>
      <div class="col-head">
        <h2>security</h2>
        <span class="right">{{if .CurrentUser.EmailVerifiedAt}}email verified{{else}}email unverified{{end}}</span>
      </div>
      {{if not .CurrentUser.EmailVerifiedAt}}
      {{if .VerificationSent}}
      <p class="lead">verification email sent. Check your inbox, then return here after opening the link.</p>
      {{else}}
      <p class="lead">verify your email to secure account recovery and notifications.</p>
      {{end}}
      <form method="post" action="/settings/security/verify-email" class="form-actions">
        <button type="submit">{{if .VerificationSent}}send again{{else}}send verification email{{end}}</button>
      </form>
      {{end}}
      <div class="h-spacer"></div>
      {{if .CurrentUser.TOTPSecret}}
      <p class="lead">authenticator secret: <code>{{.CurrentUser.TOTPSecret}}</code></p>
      <form method="post" action="/settings/security/totp">
        <div class="form-row">
          <label for="totp_code">code</label>
          <div class="field"><input id="totp_code" name="code" placeholder="123456"></div>
        </div>
        <div class="form-row">
          <label for="totp_enabled">enabled</label>
          <div class="field"><input id="totp_enabled" type="checkbox" name="enabled" {{if .CurrentUser.TOTPEnabledAt}}checked{{end}}></div>
        </div>
        <div class="form-actions">
          <button type="submit">save authenticator</button>
        </div>
      </form>
      {{else}}
      <form method="post" action="/settings/security/totp/setup" class="form-actions">
        <button type="submit">set up authenticator</button>
      </form>
      {{end}}
    </section>
    <section>
      <div class="col-head">
        <h2>sessions</h2>
        <span class="right">{{len .Sessions}} active</span>
      </div>
      <div class="commits">
        {{range .Sessions}}
        <div class="bare">
          <span class="hash">{{if .Current}}current{{else}}session{{end}}</span>
          <span class="subject">{{if .UserAgent}}{{.UserAgent}}{{else}}unknown client{{end}}</span>
          <span class="by">{{.IPAddress}} · {{.CreatedAt.Format "2006-01-02"}}</span>
        </div>
        {{if not .Current}}
        <form method="post" action="/settings/sessions/revoke" class="form-actions">
          <input type="hidden" name="id" value="{{.ID}}">
          <button type="submit">revoke session</button>
        </form>
        {{end}}
        {{else}}
        <p class="empty">no active sessions.</p>
        {{end}}
      </div>
    </section>
    <section>
      <div class="col-head">
        <h2>notifications</h2>
        <span class="right">email preferences</span>
      </div>
      <form method="post" action="/settings/notifications">
        <div class="form-row">
          <label for="email_notifications">email</label>
          <div class="field"><input id="email_notifications" type="checkbox" name="email_notifications" {{if .CurrentUser.EmailNotificationsEnabled}}checked{{end}}></div>
        </div>
        <div class="form-actions">
          <button type="submit">save notifications</button>
        </div>
      </form>
    </section>

    <section>
      <div class="col-head">
        <h2>organizations</h2>
        <a class="bare muted small" href="/orgs/new">new →</a>
      </div>
      {{if .Orgs}}
      <div class="repo-list">
        {{range .Orgs}}
        <a class="bare" href="/o/{{.Name}}">
          <span class="name">{{.Name}}</span>
          <span class="desc">{{if .DisplayName}}{{.DisplayName}}{{else}}organization{{end}}</span>
          <span class="foot">role {{.Role}} · joined {{.JoinedAt.Format "2006-01-02"}}</span>
        </a>
        {{end}}
      </div>
      {{else}}
      <p class="empty">no organizations yet. <a href="/orgs/new">create one</a>.</p>
      {{end}}
    </section>
    <section>
      <div class="col-head">
        <h2>accept invitation</h2>
        <span class="right">email must match</span>
      </div>
      <form method="post" action="/org-invitations/accept">
        <div class="form-row">
          <label for="invitation_token">token</label>
          <div class="field"><input id="invitation_token" name="token" value="{{.InvitationToken}}" placeholder="gti_..." required></div>
        </div>
        <div class="form-actions">
          <button type="submit">accept invitation</button>
        </div>
      </form>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "search"}}
{{template "chrome_top" .}}
    <section class="repo-head">
      <div class="crumbs"><a href="/">gittavern</a><span class="sep">/</span>search</div>
      <h1 class="repo-title">search</h1>
      <p class="repo-desc">repositories, issues, and pull requests you can read.</p>
    </section>
    <section>
      <form method="get" action="/search">
        <div class="form-row">
          <label for="q">query</label>
          <div class="field"><input id="q" name="q" value="{{.Query}}" required></div>
        </div>
        <div class="form-row">
          <label for="type">type</label>
          <div class="field">
            <select id="type" name="type">
              <option value="all" {{if or (eq .Filters.Type "") (eq .Filters.Type "all")}}selected{{end}}>all</option>
              <option value="repo" {{if eq .Filters.Type "repo"}}selected{{end}}>repositories</option>
              <option value="issue" {{if eq .Filters.Type "issue"}}selected{{end}}>issues</option>
              <option value="pull" {{if eq .Filters.Type "pull"}}selected{{end}}>pull requests</option>
              <option value="code" {{if eq .Filters.Type "code"}}selected{{end}}>code</option>
            </select>
          </div>
        </div>
        <div class="form-row">
          <label for="repo">repo</label>
          <div class="field"><input id="repo" name="repo" value="{{.Filters.Repo}}" placeholder="owner/name"></div>
        </div>
        <div class="form-row">
          <label for="status">status</label>
          <div class="field"><input id="status" name="status" value="{{.Filters.Status}}" placeholder="open, closed, merged"></div>
        </div>
        <div class="form-row">
          <label for="author">author</label>
          <div class="field"><input id="author" name="author" value="{{.Filters.Author}}" placeholder="username"></div>
        </div>
        <div class="form-actions">
          <button type="submit">search</button>
        </div>
      </form>
    </section>
    {{if .Query}}
    <section>
      <div class="col-head">
        <h2>results</h2>
        <span class="right">{{len .Results}} match(es)</span>
      </div>
      <div class="commits">
        {{range .Results}}
        <a class="bare" href="{{.URL}}">
          <span class="hash">{{.Type}}</span>
          <span class="subject">{{.Title}}</span>
          <span class="by">{{.Repo}}{{if .Status}} · {{.Status}}{{end}}</span>
        </a>
        {{else}}
        <p class="empty">no readable results.</p>
        {{end}}
      </div>
    </section>
    {{end}}
{{template "chrome_bottom" .}}
{{end}}

{{define "import_repo"}}
{{template "chrome_top" .}}
    <section class="repo-head">
      <div class="crumbs">
        <a href="/">gittavern</a><span class="sep">/</span>import
      </div>
      <h1 class="repo-title">import repository</h1>
      <p class="repo-desc">mirror an existing Git remote into GitTavern.</p>
    </section>
    <section>
      <form method="post" action="/import">
        <div class="form-row">
          <label for="remote">remote</label>
          <div class="field"><input id="remote" name="remote" placeholder="https://github.com/owner/repo.git" required></div>
        </div>
        <div class="form-row">
          <label for="owner">owner</label>
          <div class="field">
            <select id="owner" name="owner">
              <option value="{{.CurrentUser.Username}}">{{.CurrentUser.Username}}</option>
              {{range .Orgs}}
              {{if or (eq .Role "owner") (eq .Role "admin")}}<option value="{{.Name}}">{{.Name}}</option>{{end}}
              {{end}}
            </select>
          </div>
        </div>
        <div class="form-row">
          <label for="name">name</label>
          <div class="field"><input id="name" name="name" placeholder="repo" autocomplete="off" required></div>
        </div>
        <div class="form-row">
          <label for="description">descr</label>
          <div class="field"><textarea id="description" name="description" placeholder="where did this come from?"></textarea></div>
        </div>
        <div class="form-actions">
          <button type="submit">import repository</button>
          <a class="button ghost" href="/">cancel</a>
        </div>
      </form>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "notifications"}}
{{template "chrome_top" .}}
    <section class="repo-head">
      <div class="crumbs"><a href="/">gittavern</a><span class="sep">/</span>notifications</div>
      <h1 class="repo-title">notifications</h1>
      <p class="repo-desc">activity from repositories you watch.</p>
    </section>
    <section>
      <div class="col-head">
        <h2>inbox</h2>
        <span class="right">{{len .Notifications}} item(s)</span>
      </div>
      <div class="commits">
        {{range .Notifications}}
        <a class="bare" href="{{.URL}}">
          <span class="hash">{{.EventType}}</span>
          <span class="subject">{{.Subject}}</span>
          <span class="by">{{.Repo}}{{if .Actor}} · @{{.Actor}}{{end}}</span>
        </a>
        {{else}}
        <p class="empty">nothing yet.</p>
        {{end}}
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "new_repo"}}
{{template "chrome_top" .}}
    <section class="repo-head">
      <div class="crumbs">
        <a href="/">gittavern</a><span class="sep">/</span><a href="/u/{{.CurrentUser.Username}}">@{{.CurrentUser.Username}}</a><span class="sep">/</span>new
      </div>
      <h1 class="repo-title">new repository</h1>
      <p class="repo-desc">private by default. owner can be your account or an organization you administer.</p>
    </section>
    <section>
      <form method="post" action="/repos">
        <div class="form-row">
          <label for="owner">owner</label>
          <div class="field">
            <select id="owner" name="owner">
              <option value="{{.CurrentUser.Username}}">{{.CurrentUser.Username}}</option>
              {{range .Orgs}}
              {{if or (eq .Role "owner") (eq .Role "admin")}}<option value="{{.Name}}">{{.Name}}</option>{{end}}
              {{end}}
            </select>
          </div>
        </div>
        <div class="form-row">
          <label for="name">name</label>
          <div class="field"><input id="name" name="name" value="demo" autocomplete="off" required></div>
        </div>
        <div class="form-row">
          <label for="description">descr</label>
          <div class="field"><textarea id="description" name="description" placeholder="what are we building?"></textarea></div>
        </div>
        <div class="form-actions">
          <button type="submit">create repository</button>
          <a class="button ghost" href="/u/{{.CurrentUser.Username}}">cancel</a>
        </div>
      </form>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "tokens"}}
{{template "chrome_top" .}}
    <section class="repo-head">
      <div class="crumbs"><a href="/">gittavern</a><span class="sep">/</span>settings<span class="sep">/</span>tokens</div>
      <h1 class="repo-title">personal access tokens</h1>
      <p class="repo-desc">hashed tokens for API and future HTTPS Git authentication.</p>
    </section>
    <section>
      <div class="col-head">
        <h2>new token</h2>
        <span class="right">shown once</span>
      </div>
      <form method="post" action="/settings/tokens">
        <div class="form-row">
          <label for="name">name</label>
          <div class="field"><input id="name" name="name" value="local automation" required></div>
        </div>
        <div class="form-row">
          <label for="days">days</label>
          <div class="field"><input id="days" name="days" value="30"></div>
        </div>
        <div class="form-actions">
          <button type="submit">create token</button>
          <a class="button ghost" href="/settings/keys">ssh keys</a>
        </div>
      </form>
    </section>
    <section>
      <div class="col-head">
        <h2>active tokens</h2>
        <span class="right">{{len .Tokens}} total</span>
      </div>
      <div class="commits">
        {{range .Tokens}}
        <div class="bare">
          <span class="hash">{{.Prefix}}</span>
          <span class="subject">{{.Name}}</span>
          <span class="by">created {{.CreatedAt.Format "2006-01-02"}}</span>
        </div>
        {{else}}
        <p class="empty">no tokens yet.</p>
        {{end}}
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "token_created"}}
{{template "chrome_top" .}}
    <section class="repo-head">
      <div class="crumbs"><a href="/settings/tokens">tokens</a><span class="sep">/</span>created</div>
      <h1 class="repo-title">token created</h1>
      <p class="repo-desc">copy it now; only the hash is stored.</p>
    </section>
    <section>
      <div class="clone" data-copy="{{.RawToken}}"><code>{{.RawToken}}</code></div>
      <div class="form-actions">
        <a class="button" href="/settings/tokens">done</a>
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "new_org"}}
{{template "chrome_top" .}}
    <section class="repo-head">
      <div class="crumbs">
        <a href="/">gittavern</a><span class="sep">/</span>new organization
      </div>
      <h1 class="repo-title">new organization</h1>
      <p class="repo-desc">create a shared namespace for repositories, members, and permissions.</p>
    </section>
    <section>
      <form method="post" action="/orgs">
        <div class="form-row">
          <label for="name">name</label>
          <div class="field"><input id="name" name="name" value="acme" autocomplete="off" required></div>
        </div>
        <div class="form-row">
          <label for="display_name">display</label>
          <div class="field"><input id="display_name" name="display_name" placeholder="Acme Engineering"></div>
        </div>
        <div class="form-actions">
          <button type="submit">create organization</button>
          <a class="button ghost" href="/">cancel</a>
        </div>
      </form>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "org"}}
{{template "chrome_top" .}}
    <section class="profile-head">
      <div class="avatar">{{slice .Org.Name 0 1}}</div>
      <div>
        <h1 class="handle">{{.Org.Name}}</h1>
        <div class="meta-line">
          <span><span class="k">display</span> <span class="v">{{if .Org.DisplayName}}{{.Org.DisplayName}}{{else}}—{{end}}</span></span>
          <span><span class="k">repos</span> <span class="v">{{len .Repos}}</span></span>
          <span><span class="k">members</span> <span class="v">{{len .Members}}</span></span>
        </div>
      </div>
    </section>

    <section>
      <div class="col-head">
        <h2>repositories</h2>
        {{if .CanAdmin}}<a class="bare muted small" href="/new">new →</a>{{end}}
      </div>
      {{if .Repos}}
      <div class="repo-list">
        {{range .Repos}}
        <a class="bare" href="/r/{{.Owner}}/{{.Name}}/">
          <span class="name">{{.FullName}}</span>
          <span class="desc">{{if .Description}}{{.Description}}{{else}}—{{end}}</span>
          <span class="foot">created {{.CreatedAt.Format "2006-01-02"}}</span>
        </a>
        {{end}}
      </div>
      {{else}}
      <p class="empty">no repositories yet.{{if .CanAdmin}} <a href="/new">create one</a>.{{end}}</p>
      {{end}}
    </section>

    <section>
      <div class="col-head">
        <h2>members</h2>
        <span class="right">{{len .Members}} total</span>
      </div>
      <div class="commits">
        {{range .Members}}
        <div class="bare">
          <span class="hash">{{.Role}}</span>
          <span class="subject">@{{.Username}}</span>
          <span class="by">joined {{.CreatedAt.Format "2006-01-02"}}</span>
        </div>
        {{else}}
        <p class="empty">no members yet.</p>
        {{end}}
      </div>
    </section>

    {{if .CanAdmin}}
    <section>
      <div class="col-head">
        <h2>add member</h2>
        <span class="right">owner, admin, member</span>
      </div>
      <form method="post" action="/o/{{.Org.Name}}/members">
        <div class="form-row">
          <label for="username">user</label>
          <div class="field"><input id="username" name="username" placeholder="username" required></div>
        </div>
        <div class="form-row">
          <label for="role">role</label>
          <div class="field">
            <select id="role" name="role">
              <option value="member">member</option>
              <option value="admin">admin</option>
              <option value="owner">owner</option>
            </select>
          </div>
        </div>
        <div class="form-actions">
          <button type="submit">add member</button>
        </div>
      </form>
    </section>
    <section>
      <div class="col-head">
        <h2>invite member</h2>
        <span class="right">sent with resend or outbox</span>
      </div>
      <form method="post" action="/o/{{.Org.Name}}/invitations">
        <div class="form-row">
          <label for="invite_email">email</label>
          <div class="field"><input id="invite_email" name="email" type="email" placeholder="dev@example.com" required></div>
        </div>
        <div class="form-row">
          <label for="invite_role">role</label>
          <div class="field">
            <select id="invite_role" name="role">
              <option value="member">member</option>
              <option value="admin">admin</option>
              <option value="owner">owner</option>
            </select>
          </div>
        </div>
        <div class="form-actions">
          <button type="submit">send invite</button>
        </div>
      </form>
    </section>
    <section>
      <div class="col-head">
        <h2>teams</h2>
        <span class="right">{{len .Teams}} total</span>
      </div>
      <form method="post" action="/o/{{.Org.Name}}/teams">
        <div class="form-row">
          <label for="team_name">team</label>
          <div class="field"><input id="team_name" name="name" placeholder="platform" required></div>
        </div>
        <div class="form-row">
          <label for="team_description">descr</label>
          <div class="field"><input id="team_description" name="description" placeholder="owns infra and CI"></div>
        </div>
        <div class="form-actions">
          <button type="submit">create team</button>
        </div>
      </form>
      <div class="h-spacer"></div>
      <div class="commits">
        {{range .Teams}}
        <div class="bare">
          <span class="hash">{{len .Members}} user(s)</span>
          <span class="subject">{{.Name}}</span>
          <span class="by">{{range $i, $r := .Repos}}{{if $i}}, {{end}}{{$r.Repo}}={{$r.Role}}{{end}}</span>
        </div>
        {{else}}
        <p class="empty">no teams yet.</p>
        {{end}}
      </div>
      {{if .Teams}}
      <div class="h-spacer"></div>
      <form method="post" action="/o/{{.Org.Name}}/teams/members">
        <div class="form-row">
          <label for="team_member_team">team</label>
          <div class="field"><input id="team_member_team" name="team" placeholder="platform" required></div>
        </div>
        <div class="form-row">
          <label for="team_member_user">user</label>
          <div class="field"><input id="team_member_user" name="username" placeholder="username" required></div>
        </div>
        <div class="form-actions">
          <button type="submit">add team member</button>
        </div>
      </form>
      <div class="h-spacer"></div>
      <form method="post" action="/o/{{.Org.Name}}/teams/repos">
        <div class="form-row">
          <label for="team_repo_team">team</label>
          <div class="field"><input id="team_repo_team" name="team" placeholder="platform" required></div>
        </div>
        <div class="form-row">
          <label for="team_repo_repo">repo</label>
          <div class="field"><input id="team_repo_repo" name="repo" placeholder="repo-name" required></div>
        </div>
        <div class="form-row">
          <label for="team_repo_role">role</label>
          <div class="field">
            <select id="team_repo_role" name="role">
              <option value="read">read</option>
              <option value="write">write</option>
              <option value="admin">admin</option>
            </select>
          </div>
        </div>
        <div class="form-actions">
          <button type="submit">grant repo role</button>
        </div>
      </form>
      {{end}}
    </section>
    <section>
      <div class="col-head">
        <h2>invitations</h2>
        <span class="right">{{len .Invitations}} total</span>
      </div>
      <div class="commits">
        {{range .Invitations}}
        <div class="bare">
          <span class="hash">{{.Role}}</span>
          <span class="subject">{{.Email}}</span>
          <span class="by">{{if .AcceptedAt}}accepted{{else}}pending{{end}} · {{.Prefix}}</span>
        </div>
        {{else}}
        <p class="empty">no invitations yet.</p>
        {{end}}
      </div>
    </section>
    <section>
      <div class="col-head">
        <h2>audit log</h2>
        <span class="right">{{len .AuditLog}} event(s)</span>
      </div>
      <div class="commits">
        {{range .AuditLog}}
        <div class="bare">
          <span class="hash">{{.Action}}</span>
          <span class="subject">{{.Subject}}</span>
          <span class="by">{{if .Actor}}@{{.Actor}}{{else}}system{{end}} · {{.CreatedAt.Format "2006-01-02"}}</span>
        </div>
        {{else}}
        <p class="empty">no audit events yet.</p>
        {{end}}
      </div>
    </section>
    {{end}}
{{template "chrome_bottom" .}}
{{end}}

{{define "profile_head"}}
    <section class="profile-head">
      {{if .IsSelf}}
      <form class="avatar-upload" method="post" action="/settings/profile" enctype="multipart/form-data">
        <input type="hidden" name="redirect" value="{{.ProfileURL}}">
        <button type="button" class="avatar-trigger" title="Upload profile picture" onclick="this.form.elements.profile_picture.click()">
          <span class="avatar">{{if .User.ProfilePictureURL}}<img src="{{.User.ProfilePictureURL}}" alt="@{{.User.Username}} profile picture">{{else}}{{slice .User.Username 0 1}}{{end}}</span>
        </button>
        <input type="file" name="profile_picture" accept="image/png,image/jpeg,image/gif,image/webp" onchange="this.form.submit()">
      </form>
      {{else}}
      <div class="avatar">{{if .User.ProfilePictureURL}}<img src="{{.User.ProfilePictureURL}}" alt="@{{.User.Username}} profile picture">{{else}}{{slice .User.Username 0 1}}{{end}}</div>
      {{end}}
      <div>
        <h1 class="handle">@{{.User.Username}}</h1>
        <div class="meta-line">
          <span><span class="k">repos</span> <span class="v">{{.RepoCount}}</span></span>
          <span><span class="k">keys</span> <span class="v">{{.KeyCount}}</span></span>
          <span><span class="k">joined</span> <span class="v">{{.User.CreatedAt.Format "2006-01-02"}}</span></span>
          {{if .IsSelf}}<span><span class="k">·</span> <span class="v">that's you</span></span>{{end}}
        </div>
      </div>
    </section>
    <nav class="tabs">
      <a href="{{.ProfileURL}}"{{if eq .Tab "overview"}} class="active"{{end}}>overview</a>
      <a href="{{.ProfileURL}}?tab=repositories"{{if eq .Tab "repositories"}} class="active"{{end}}>repositories<span class="count">· {{.RepoCount}}</span></a>
    </nav>
{{end}}

{{define "profile_overview"}}
{{template "chrome_top" .}}
{{template "profile_head" .}}
    <section>
      <div class="col-head">
        <h2>overview</h2>
        <span class="right">{{.User.Email}}</span>
      </div>
      <p class="lead">@{{.User.Username}} hosts {{.RepoCount}} repositor{{if eq .RepoCount 1}}y{{else}}ies{{end}} on this gittavern, with {{.KeyCount}} ssh key{{if ne .KeyCount 1}}s{{end}} registered.</p>
    </section>

    <section>
      <div class="col-head">
        <h2>recent repositories</h2>
        <a class="bare muted small" href="{{.ProfileURL}}?tab=repositories">all →</a>
      </div>
      {{if .Preview}}
      <div class="repo-list">
        {{range .Preview}}
        <a class="bare" href="/r/{{.Owner}}/{{.Name}}/">
          <span class="name">{{.FullName}}</span>
          <span class="desc">{{if .Description}}{{.Description}}{{else}}—{{end}}</span>
          <span class="foot">ssh://git@{{$.SSHAddr}}/{{.FullName}}.git · created {{.CreatedAt.Format "2006-01-02"}}</span>
        </a>
        {{end}}
      </div>
      {{else}}
      <p class="empty">no repositories yet.{{if .IsSelf}} <a href="/new">create the first</a>.{{end}}</p>
      {{end}}
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "profile_repos"}}
{{template "chrome_top" .}}
{{template "profile_head" .}}
    <section>
      <div class="col-head">
        <h2>repositories</h2>
        <span class="right">{{.RepoCount}} total{{if .IsSelf}} · <a class="bare" href="/new">new →</a>{{end}}</span>
      </div>
      {{if .Repos}}
      <div class="repo-list">
        {{range .Repos}}
        <a class="bare" href="/r/{{.Owner}}/{{.Name}}/">
          <span class="name">{{.FullName}}</span>
          <span class="desc">{{if .Description}}{{.Description}}{{else}}—{{end}}</span>
          <span class="foot">ssh://git@{{$.SSHAddr}}/{{.FullName}}.git · created {{.CreatedAt.Format "2006-01-02"}}</span>
        </a>
        {{end}}
      </div>
      {{else}}
      <p class="empty">no repositories yet.{{if .IsSelf}} <a href="/new">create the first</a>.{{end}}</p>
      {{end}}
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "signup"}}
{{template "chrome_top" .}}
    <section>
      <h1 class="lede">sign up</h1>
      <p class="lead">create an account to host repositories. add an ssh key after to push and fetch.</p>
    </section>
    <section>
      <form method="post" action="/signup">
        <div class="form-row">
          <label for="username">username</label>
          <div class="field"><input id="username" name="username" value="acme" autocomplete="username" required></div>
        </div>
        <div class="form-row">
          <label for="email">email</label>
          <div class="field"><input id="email" name="email" type="email" value="acme@example.com" autocomplete="email" required></div>
        </div>
        <div class="form-row">
          <label for="password">password</label>
          <div class="field"><input id="password" name="password" type="password" autocomplete="new-password" required></div>
        </div>
        <div class="form-actions">
          <button type="submit">create account</button>
          <a class="button ghost" href="/login">sign in instead</a>
        </div>
      </form>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "login"}}
{{template "chrome_top" .}}
    <section>
      <h1 class="lede">sign in</h1>
      <p class="lead">handle and password.</p>
    </section>
    <section>
      <form method="post" action="/login">
        <div class="form-row">
          <label for="username">username</label>
          <div class="field"><input id="username" name="username" autocomplete="username" required></div>
        </div>
        <div class="form-row">
          <label for="password">password</label>
          <div class="field"><input id="password" name="password" type="password" autocomplete="current-password" required></div>
        </div>
        <div class="form-row">
          <label for="totp_code">2fa</label>
          <div class="field"><input id="totp_code" name="totp_code" autocomplete="one-time-code" placeholder="if enabled"></div>
        </div>
        <div class="form-actions">
          <button type="submit">sign in</button>
          <a class="button ghost" href="/signup">create account</a>
          <a class="button ghost" href="/forgot-password">forgot password</a>
        </div>
      </form>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "forgot_password"}}
{{template "chrome_top" .}}
    <section>
      <h1 class="lede">reset password</h1>
      <p class="lead">enter your account email. if it exists, GitTavern sends a reset link.</p>
    </section>
    <section>
      <form method="post" action="/forgot-password">
        <div class="form-row">
          <label for="email">email</label>
          <div class="field"><input id="email" name="email" type="email" required></div>
        </div>
        <div class="form-actions">
          <button type="submit">send reset link</button>
        </div>
      </form>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "forgot_password_sent"}}
{{template "chrome_top" .}}
    <section>
      <h1 class="lede">check your email</h1>
      <p class="lead">if an account exists, a password reset link has been sent.</p>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "reset_password"}}
{{template "chrome_top" .}}
    <section>
      <h1 class="lede">new password</h1>
    </section>
    <section>
      <form method="post" action="/reset-password">
        <input type="hidden" name="token" value="{{.Token}}">
        <div class="form-row">
          <label for="password">password</label>
          <div class="field"><input id="password" name="password" type="password" autocomplete="new-password" required></div>
        </div>
        <div class="form-actions">
          <button type="submit">reset password</button>
        </div>
      </form>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "keys"}}
{{template "chrome_top" .}}
    <section class="repo-head">
      <div class="crumbs">
        <a href="/">gittavern</a><span class="sep">/</span>@{{.CurrentUser.Username}}<span class="sep">/</span>keys
      </div>
      <h1 class="repo-title">ssh keys</h1>
      <p class="repo-desc">registered keys authenticate git clone, fetch, and push over ssh.</p>
    </section>

    <section>
      <div class="col-head">
        <h2>registered</h2>
        <span class="right">{{if .CurrentUser.SSHKeys}}{{len .CurrentUser.SSHKeys}} key(s){{else}}none{{end}}</span>
      </div>
      {{if .CurrentUser.SSHKeys}}
      <div class="keys">
        {{range .CurrentUser.SSHKeys}}
        <div class="key-row">
          <div>
            <span class="key-name">{{.Name}}</span>
            <span class="key-fp">{{.Fingerprint}}</span>
          </div>
          <span class="badge">active</span>
        </div>
        {{end}}
      </div>
      {{else}}
      <p class="empty">no keys yet. add one below to enable git access.</p>
      {{end}}
    </section>

    <section>
      <div class="col-head">
        <h2>add key</h2>
        <span class="right">post /settings/keys</span>
      </div>
      <form method="post" action="/settings/keys">
        <div class="form-row">
          <label for="name">name</label>
          <div class="field"><input id="name" name="name" value="local dev machine"></div>
        </div>
        <div class="form-row">
          <label for="key">key</label>
          <div class="field"><textarea id="key" name="key" placeholder="ssh-ed25519 AAAA..." required></textarea></div>
        </div>
        <div class="form-actions">
          <button type="submit">add ssh key</button>
          <a class="button ghost" href="/">cancel</a>
        </div>
      </form>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "repo_nav"}}
    <nav class="tabs">
      <a href="{{.RepoURL}}/" {{if eq .Tab "code"}}class="active"{{end}}>code</a>
      <a href="{{repoRefURL .RepoURL "commits" .Ref}}" {{if eq .Tab "commits"}}class="active"{{end}}>commits</a>
      <a href="{{repoRefURL .RepoURL "tree" .Ref}}" {{if eq .Tab "tree"}}class="active"{{end}}>tree</a>
      <a href="{{.RepoURL}}/issues" {{if eq .Tab "issues"}}class="active"{{end}}>issues{{if .IssueCount}} {{.IssueCount}}{{end}}</a>
      <a href="{{.RepoURL}}/pulls" {{if eq .Tab "pulls"}}class="active"{{end}}>pulls{{if .PullCount}} {{.PullCount}}{{end}}</a>
      <a href="{{.RepoURL}}/actions" {{if eq .Tab "actions"}}class="active"{{end}}>actions</a>
      <a href="{{.RepoURL}}/releases" {{if eq .Tab "releases"}}class="active"{{end}}>releases</a>
      <a href="{{.RepoURL}}/settings/labels" {{if eq .Tab "labels"}}class="active"{{end}}>labels</a>
      <a href="{{.RepoURL}}/settings/milestones" {{if eq .Tab "milestones"}}class="active"{{end}}>milestones</a>
      <a href="{{.RepoURL}}/settings/rules" {{if eq .Tab "rules"}}class="active"{{end}}>rules</a>
      <a href="{{.RepoURL}}/settings/collaborators" {{if eq .Tab "collaborators"}}class="active"{{end}}>collabs</a>
      <a href="{{.RepoURL}}/settings/runners" {{if eq .Tab "runners"}}class="active"{{end}}>runners</a>
      <a href="{{.RepoURL}}/settings/secrets" {{if eq .Tab "secrets"}}class="active"{{end}}>secrets</a>
      <a href="{{.RepoURL}}/settings/hooks" {{if eq .Tab "hooks"}}class="active"{{end}}>hooks</a>
    </nav>
{{end}}

{{define "repo_header"}}
    <section class="repo-head">
      <div class="crumbs">
        <a href="/">gittavern</a><span class="sep">/</span>{{if eq .Repo.OwnerType "org"}}<a href="/o/{{.Repo.Owner}}">{{.Repo.Owner}}</a>{{else}}<a href="/u/{{.Repo.Owner}}">{{.Repo.Owner}}</a>{{end}}<span class="sep">/</span>{{.Repo.Name}}
      </div>
      <h1 class="repo-title">{{.Repo.FullName}}</h1>
      <p class="repo-desc">{{if .Repo.Description}}{{.Repo.Description}}{{else}}—{{end}}</p>
    </section>
{{end}}

{{define "repo"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{if .Empty}}
    <section>
      <h2>ready for first push</h2>
      <p class="lead">use any normal git client. gittavern is the ssh remote.</p>
      <div class="h-spacer"></div>
      <div class="stack">
        <div class="clone" data-copy="git clone {{.CloneURL}}"><code>git clone {{.CloneURL}}</code></div>
        <div class="clone" data-copy="git clone {{.HTTPGitURL}}"><code>git clone {{.HTTPGitURL}}</code></div>
        <div class="clone" data-copy="git remote add tavern {{.CloneURL}}"><code>git remote add tavern {{.CloneURL}}</code></div>
        <div class="clone" data-copy="git push tavern main"><code>git push tavern main</code></div>
      </div>
    </section>
{{else}}
{{template "repo_nav" .}}
    <section class="section-tight">
      <div class="clone" data-copy="{{.CloneURL}}"><code>{{.CloneURL}}</code></div>
      <div class="h-spacer"></div>
      <div class="clone" data-copy="{{.HTTPGitURL}}"><code>{{.HTTPGitURL}}</code></div>
      <form method="post" action="{{.RepoURL}}/watch" class="form-actions">
        <input type="hidden" name="watching" value="{{if .Watching}}off{{else}}on{{end}}">
        <button type="submit">{{if .Watching}}unwatch{{else}}watch{{end}}</button>
      </form>
      <div class="meta">
        <span><span class="k">default</span> <span class="v">{{.Ref}}</span></span>
        {{if .LastUpdated}}<span class="sep">·</span><span><span class="k">updated</span> <span class="v">{{.LastUpdated}}</span></span>{{end}}
        {{if .Branches}}<span class="sep">·</span><span><span class="k">branches</span> <span class="v">{{range $i, $b := .Branches}}{{if $i}}, {{end}}{{$b.Name}}{{end}}</span></span>{{end}}
      </div>
    </section>

    <section>
      <div class="col-head">
        <h2>files</h2>
        <span class="right">{{.Ref}}</span>
      </div>
      <div class="files">
        {{range .Entries}}
        <a class="bare" href="{{if eq .Type "tree"}}{{repoPathURL $.RepoURL "tree" $.Ref .Path}}{{else}}{{repoPathURL $.RepoURL "blob" $.Ref .Path}}{{end}}">
          <span class="name {{if eq .Type "tree"}}tree{{else}}blob{{end}}">{{.Name}}</span>
          <span class="meta-cell">{{.Type}}</span>
        </a>
        {{end}}
      </div>
      {{if .HasReadme}}
      <div class="readme">
        <h3>{{.Readme.Path}}</h3>
        <pre>{{.Readme.Text}}</pre>
      </div>
      {{end}}
    </section>

    <section>
      <div class="col-head">
        <h2>recent commits</h2>
        <a class="bare muted small" href="{{repoRefURL .RepoURL "commits" .Ref}}">all →</a>
      </div>
      <div class="commits">
        {{range .Commits}}
        <a class="bare" href="{{repoSHAURL $.RepoURL .Hash}}">
          <span class="hash">{{.Short}}</span>
          <span class="subject">{{.Subject}}</span>
          <span class="by">{{.Author}} · {{.Date}}</span>
        </a>
        {{end}}
      </div>
    </section>
{{end}}
{{template "chrome_bottom" .}}
{{end}}

{{define "tree"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{template "repo_nav" .}}
    <section>
      <div class="col-head">
        <h2>tree{{if .Dir}} · {{.Dir}}{{end}}</h2>
        <span class="right">{{.Ref}}</span>
      </div>
      <div class="files">
        {{if .Dir}}
        <a class="bare" href="{{repoPathURL .RepoURL "tree" .Ref .Parent}}">
          <span class="name parent"></span>
          <span class="meta-cell">up</span>
        </a>
        {{end}}
        {{range .Entries}}
        <a class="bare" href="{{if eq .Type "tree"}}{{repoPathURL $.RepoURL "tree" $.Ref .Path}}{{else}}{{repoPathURL $.RepoURL "blob" $.Ref .Path}}{{end}}">
          <span class="name {{if eq .Type "tree"}}tree{{else}}blob{{end}}">{{.Name}}</span>
          <span class="meta-cell">{{.Type}} · {{.Size}}</span>
        </a>
        {{end}}
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "blob"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{template "repo_nav" .}}
    <section>
      <div class="col-head">
        <h2>{{.File.Path}}</h2>
        <span class="right"><a class="bare" href="{{repoPathURL .RepoURL "tree" .Ref .Parent}}">↑ parent</a> · {{.Ref}}</span>
      </div>
      <div class="codebox">
        <div class="codebox-head">
          <span class="path">{{.File.Path}}</span>
          <span class="muted">·</span>
          <span>{{.Ref}}</span>
        </div>
        {{range $i, $line := .File.Lines}}
        <div class="code-row">
          <div class="line-no">{{inc $i}}</div>
          <pre class="line-code">{{$line}}</pre>
        </div>
        {{end}}
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "commits"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{template "repo_nav" .}}
    <section>
      <div class="col-head">
        <h2>commits</h2>
        <span class="right">on {{.Ref}}</span>
      </div>
      <div class="commits">
        {{range .Commits}}
        <a class="bare" href="{{repoSHAURL $.RepoURL .Hash}}">
          <span class="hash">{{.Short}}</span>
          <span class="subject">{{.Subject}}</span>
          <span class="by">{{.Author}} · {{.Date}}</span>
        </a>
        {{end}}
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "commit"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
    <section>
      <div class="col-head">
        <h2>commit</h2>
        <span class="right"><a class="bare" href="{{.RepoURL}}/">↑ code</a></span>
      </div>
      <div class="meta">
        <span><span class="k">sha</span> <span class="v">{{.Hash}}</span></span>
      </div>
      <div class="codebox">
        <div class="codebox-head">
          <span class="path">commit {{.Hash}}</span>
        </div>
        <div class="pierre-diff" data-layout="split">
          <script type="application/json">{{json .Patch}}</script>
          <pre class="patch diff-fallback">{{.Patch}}</pre>
        </div>
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "issues"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{template "repo_nav" .}}
    <section>
      <div class="col-head">
        <h2>new issue</h2>
        <span class="right">post /issues</span>
      </div>
      <form method="post" action="{{.RepoURL}}/issues">
        <div class="form-row">
          <label for="title">title</label>
          <div class="field"><input id="title" name="title" required></div>
        </div>
        <div class="form-row">
          <label for="body">body</label>
          <div class="field"><textarea id="body" name="body" placeholder="what happened?"></textarea></div>
        </div>
        <div class="form-actions">
          <button type="submit">open issue</button>
        </div>
      </form>
    </section>
    <section>
      <div class="col-head">
        <h2>issues</h2>
        <span class="right">{{len .Issues}} total</span>
      </div>
      <div class="commits">
        {{range .Issues}}
        <a class="bare" href="{{$.RepoURL}}/issues/{{.ID}}">
          <span class="hash">#{{.ID}}</span>
          <span class="subject">{{.Title}}</span>
          <span class="by">{{.Status}} · @{{.Author}}</span>
        </a>
        {{else}}
        <p class="empty">no issues yet.</p>
        {{end}}
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "issue"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{template "repo_nav" .}}
    <section>
      <div class="col-head">
        <h2>#{{.Issue.ID}} · {{.Issue.Title}}</h2>
        <span class="right">{{.Issue.Status}} · @{{.Issue.Author}}</span>
      </div>
      <p class="lead">{{.Issue.Body}}</p>
      <div class="meta">
        {{if .Issue.Labels}}<span><span class="k">labels</span> <span class="v">{{range .Issue.Labels}}<span class="label">{{.Name}}</span>{{end}}</span></span>{{end}}
        {{if .Issue.Assignees}}<span><span class="k">assignees</span> <span class="v">{{range $i, $a := .Issue.Assignees}}{{if $i}}, {{end}}@{{$a}}{{end}}</span></span>{{end}}
        {{if .Issue.Milestone}}<span><span class="k">milestone</span> <span class="v">{{.Issue.Milestone.Title}}</span></span>{{end}}
      </div>
      <form method="post" action="{{.RepoURL}}/issues/{{.Issue.ID}}/status" class="form-actions">
        {{if eq .Issue.Status "open"}}
        <input type="hidden" name="status" value="closed">
        <button type="submit">close issue</button>
        {{else}}
        <input type="hidden" name="status" value="open">
        <button type="submit">reopen issue</button>
        {{end}}
      </form>
    </section>
    <section>
      <div class="col-head">
        <h2>metadata</h2>
        <span class="right">labels, assignees, milestone</span>
      </div>
      <form method="post" action="{{.RepoURL}}/issues/{{.Issue.ID}}/metadata">
        <div class="form-row">
          <label for="labels">labels</label>
          <div class="field"><input id="labels" name="labels" placeholder="bug, frontend"></div>
        </div>
        <div class="form-row">
          <label for="assignees">assignees</label>
          <div class="field"><input id="assignees" name="assignees" placeholder="{{.CurrentUser.Username}}"></div>
        </div>
        <div class="form-row">
          <label for="milestone">milestone</label>
          <div class="field">
            <select id="milestone" name="milestone">
              <option value="">none</option>
              {{range .Milestones}}<option value="{{.ID}}">#{{.ID}} · {{.Title}}</option>{{end}}
            </select>
          </div>
        </div>
        <div class="form-actions">
          <button type="submit">update metadata</button>
        </div>
      </form>
    </section>
    <section>
      <div class="col-head">
        <h2>discussion</h2>
        <span class="right">{{len .Issue.Comments}} comment(s)</span>
      </div>
      <div class="stack">
        {{range .Issue.Comments}}
        <div class="readme">
          <h3>@{{.Author}}</h3>
          <pre>{{.Body}}</pre>
        </div>
        {{else}}
        <p class="empty">no comments yet.</p>
        {{end}}
      </div>
      <div class="h-spacer"></div>
      <form method="post" action="{{.RepoURL}}/issues/{{.Issue.ID}}/comments">
        <div class="form-row">
          <label for="comment">comment</label>
          <div class="field"><textarea id="comment" name="body" required></textarea></div>
        </div>
        <div class="form-actions">
          <button type="submit">comment</button>
        </div>
      </form>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "pulls"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{template "repo_nav" .}}
    <section>
      <div class="col-head">
        <h2>new pull request</h2>
        <span class="right">compare branches</span>
      </div>
      <form method="post" action="{{.RepoURL}}/pulls">
        <div class="form-row">
          <label for="title">title</label>
          <div class="field"><input id="title" name="title" required></div>
        </div>
        <div class="form-row">
          <label for="base">base</label>
          <div class="field"><input id="base" name="base" value="{{.Ref}}" required></div>
        </div>
        <div class="form-row">
          <label for="head">head</label>
          <div class="field"><input id="head" name="head" placeholder="feature-branch" required></div>
        </div>
        <div class="form-row">
          <label for="body">body</label>
          <div class="field"><textarea id="body" name="body" placeholder="what changed?"></textarea></div>
        </div>
        <div class="form-row">
          <label for="reviewers">reviewers</label>
          <div class="field"><input id="reviewers" name="reviewers" placeholder="sami, alex"></div>
        </div>
        <div class="form-actions">
          <button type="submit">open pull request</button>
          <span class="muted small">branches: {{range $i, $b := .Branches}}{{if $i}}, {{end}}{{$b.Name}}{{end}}</span>
        </div>
      </form>
    </section>
    <section>
      <div class="col-head">
        <h2>pull requests</h2>
        <span class="right">{{len .Pulls}} total</span>
      </div>
      <div class="commits">
        {{range .Pulls}}
        <a class="bare" href="{{$.RepoURL}}/pulls/{{.ID}}">
          <span class="hash">#{{.ID}}</span>
          <span class="subject">{{.Title}}</span>
          <span class="by">{{.Status}} · {{.Head}} → {{.Base}}</span>
        </a>
        {{else}}
        <p class="empty">no pull requests yet.</p>
        {{end}}
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "releases"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{template "repo_nav" .}}
    <section>
      <div class="col-head">
        <h2>new release</h2>
        <span class="right">tagged notes</span>
      </div>
      <form method="post" action="{{.RepoURL}}/releases">
        <div class="form-row">
          <label for="tag">tag</label>
          <div class="field"><input id="tag" name="tag" value="v0.1.0" required></div>
        </div>
        <div class="form-row">
          <label for="title">title</label>
          <div class="field"><input id="title" name="title" value="v0.1.0" required></div>
        </div>
        <div class="form-row">
          <label for="notes">notes</label>
          <div class="field"><textarea id="notes" name="notes" placeholder="what shipped?"></textarea></div>
        </div>
        <div class="form-row">
          <label for="prerelease">pre</label>
          <div class="field"><input id="prerelease" type="checkbox" name="prerelease"></div>
        </div>
        <div class="form-row">
          <label for="draft">draft</label>
          <div class="field"><input id="draft" type="checkbox" name="draft"></div>
        </div>
        <div class="form-actions">
          <button type="submit">create release</button>
        </div>
      </form>
    </section>
    <section>
      <div class="col-head">
        <h2>releases</h2>
        <span class="right">{{len .Releases}} total</span>
      </div>
      <div class="stack">
        {{range .Releases}}
        <div class="readme">
          <h3>{{.TagName}} · {{.Title}}{{if .Draft}} · draft{{end}}{{if .Prerelease}} · prerelease{{end}}</h3>
          <pre>{{.Notes}}</pre>
        </div>
        {{else}}
        <p class="empty">no releases yet.</p>
        {{end}}
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "actions"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{template "repo_nav" .}}
    <section>
      <div class="col-head">
        <h2>workflow runs</h2>
        <span class="right">{{len .Runs}} total</span>
      </div>
      <div class="commits">
        {{range .Runs}}
        <a class="bare" href="{{$.RepoURL}}/actions/{{.Number}}">
          <span class="hash">#{{.Number}}</span>
          <span class="subject">{{.WorkflowName}}</span>
          <span class="by">{{.Status}}{{if .Conclusion}} · {{.Conclusion}}{{end}} · {{.Ref}}</span>
        </a>
        {{else}}
        <p class="empty">no workflow runs yet.</p>
        {{end}}
      </div>
    </section>
    <section>
      <div class="col-head">
        <h2>workflow files</h2>
        <span class="right">{{len .WorkflowFiles}} found</span>
      </div>
      <p class="lead">add YAML workflows under <code>.gittavern/workflows</code> or <code>.github/workflows</code>. jobs run on push, or run one manually from the current ref.</p>
      {{range .WorkflowFiles}}
      <form method="post" action="{{$.RepoURL}}/actions">
        <input type="hidden" name="workflow_path" value="{{.}}">
        <div class="form-row">
          <label>workflow</label>
          <div class="field"><input value="{{.}}" disabled></div>
        </div>
        <div class="form-row">
          <label for="ref-{{.}}">ref</label>
          <div class="field"><input id="ref-{{.}}" name="ref" value="{{$.Ref}}" required></div>
        </div>
        <div class="form-actions">
          <button type="submit">run workflow</button>
        </div>
      </form>
      <div class="h-spacer"></div>
      {{else}}
      <p class="empty">no workflow files on {{.Ref}}.</p>
      {{end}}
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "action"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{template "repo_nav" .}}
    <section>
      <div class="col-head">
        <h2>run #{{.Run.Number}} · {{.Run.WorkflowName}}</h2>
        <span class="right">{{.Run.Status}}{{if .Run.Conclusion}} · {{.Run.Conclusion}}{{end}}</span>
      </div>
      {{if ne .Run.Status "completed"}}<script>setTimeout(function(){ location.reload(); }, 2500);</script>{{end}}
      <div class="meta">
        <span><span class="k">workflow</span> <span class="v">{{.Run.WorkflowPath}}</span></span>
        <span class="sep">·</span>
        <span><span class="k">ref</span> <span class="v">{{.Run.Ref}}</span></span>
        <span class="sep">·</span>
        <span><span class="k">sha</span> <span class="v">{{.Run.SHA}}</span></span>
      </div>
      <form method="post" action="{{.RepoURL}}/actions/{{.Run.Number}}/rerun" class="form-actions">
        <button type="submit">rerun</button>
        {{if ne .Run.Status "completed"}}
        <button type="submit" formaction="{{.RepoURL}}/actions/{{.Run.Number}}/cancel">cancel</button>
        {{end}}
      </form>
    </section>
    <section>
      <div class="col-head">
        <h2>jobs</h2>
        <span class="right">{{len .Run.Jobs}} total</span>
      </div>
      <div class="stack">
        {{range .Run.Jobs}}
        <div class="codebox">
          <div class="codebox-head">
            <span class="path">{{.Name}}</span>
            <span class="muted">·</span>
            <span>{{.Status}}{{if .Conclusion}} · {{.Conclusion}}{{end}}</span>
            {{if .Labels}}<span class="muted">·</span><span>{{range $i, $l := .Labels}}{{if $i}}, {{end}}{{$l}}{{end}}</span>{{end}}
          </div>
          <pre class="patch">{{.Log}}</pre>
        </div>
        {{else}}
        <p class="empty">no jobs recorded yet.</p>
        {{end}}
      </div>
    </section>
    <section>
      <div class="col-head">
        <h2>artifacts</h2>
        <span class="right">{{len .Artifacts}} file(s)</span>
      </div>
      <div class="commits">
        {{range .Artifacts}}
        <div class="bare">
          <span class="hash">#{{.ID}}</span>
          <span class="subject"><a href="{{$.RepoURL}}/actions/{{$.Run.Number}}/artifacts/{{.ID}}">{{.Name}}</a></span>
          <span class="by">{{.SizeBytes}} bytes</span>
        </div>
        {{else}}
        <p class="empty">no artifacts for this run.</p>
        {{end}}
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "pull"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{template "repo_nav" .}}
    <section>
      <div class="col-head">
        <h2>#{{.Pull.ID}} · {{.Pull.Title}}</h2>
        <span class="right">{{.Pull.Status}} · {{.Pull.Head}} → {{.Pull.Base}}</span>
      </div>
      <p class="lead">{{.Pull.Body}}</p>
      <div class="meta">
        <span><span class="k">base</span> <span class="v">{{.Compare.BaseHash}}</span></span>
        <span><span class="k">head</span> <span class="v">{{.Compare.HeadHash}}</span></span>
        {{if .Compare.ShortStat}}<span><span class="k">diff</span> <span class="v">{{.Compare.ShortStat}}</span></span>{{end}}
      </div>
      {{if .MergeCheck.Statuses}}
      <div class="meta">
        <span><span class="k">checks</span> <span class="v">{{range $i, $s := .MergeCheck.Statuses}}{{if $i}}, {{end}}{{$s.Context}}={{$s.State}}{{end}}</span></span>
      </div>
      {{end}}
      {{if and (eq .Pull.Status "open") .MergeCheck.Allowed}}
      {{if or .Compare.CanFastForward .CanMergeCleanly}}
      <form method="post" action="{{.RepoURL}}/pulls/{{.Pull.ID}}/merge">
        <div class="form-row">
          <label for="merge_method">method</label>
          <div class="field">
            <select id="merge_method" name="method">
              {{if .Compare.CanFastForward}}<option value="fast_forward">fast-forward</option>{{end}}
              {{if .CanMergeCleanly}}<option value="squash">squash merge</option>{{end}}
              {{if .CanMergeCleanly}}<option value="rebase">rebase merge</option>{{end}}
            </select>
          </div>
        </div>
        <div class="form-actions">
          <button type="submit">merge pull request</button>
          <span class="muted small">{{if .Compare.CanFastForward}}fast-forward available{{else}}merge commit would conflict; squash/rebase only{{end}}</span>
        </div>
      </form>
      {{else}}
      <p class="empty">merge conflict detected. resolve conflicts before merging.</p>
      {{end}}
      {{else if eq .Pull.Status "open"}}
      <p class="empty">merge blocked: {{range $i, $r := .MergeCheck.Reasons}}{{if $i}}, {{end}}{{$r}}{{end}}</p>
      {{end}}
      {{/*
      {{if .MergeCheck.Allowed}}
      <form method="post" action="{{.RepoURL}}/pulls/{{.Pull.ID}}/merge" class="form-actions">
        <button type="submit">merge pull request</button>
        <span class="muted small">fast-forward merge</span>
      </form>
      {{else}}
      <p class="empty">merge blocked: {{range $i, $r := .MergeCheck.Reasons}}{{if $i}}, {{end}}{{$r}}{{end}}</p>
      {{end}}
      {{else if eq .Pull.Status "open"}}
      <p class="empty">not fast-forwardable yet. rebase or merge main into the head branch.</p>
      {{end}}
      */}}
    </section>
    <section>
      <div class="col-head">
        <h2>reviews</h2>
        <span class="right">{{len .Pull.Reviews}} review(s)</span>
      </div>
      <div class="stack">
        {{range .Pull.Reviews}}
        <div class="readme">
          <h3>@{{.Reviewer}} · {{.State}}{{if and .CommitSHA (ne .CommitSHA $.Compare.HeadHash)}} · stale{{end}}</h3>
          <pre>{{.Body}}</pre>
        </div>
        {{else}}
        <p class="empty">no reviews yet.</p>
        {{end}}
      </div>
      <div class="h-spacer"></div>
      <form method="post" action="{{.RepoURL}}/pulls/{{.Pull.ID}}/reviews">
        <input type="hidden" name="commit_sha" value="{{.Compare.HeadHash}}">
        <div class="form-row">
          <label for="state">state</label>
          <div class="field">
            <select id="state" name="state">
              <option value="approved">approve</option>
              <option value="changes_requested">request changes</option>
              <option value="commented">comment</option>
            </select>
          </div>
        </div>
        <div class="form-row">
          <label for="review_body">body</label>
          <div class="field"><textarea id="review_body" name="body"></textarea></div>
        </div>
        <div class="form-actions">
          <button type="submit">submit review</button>
        </div>
      </form>
    </section>
    <section>
      <div class="col-head">
        <h2>inline comments</h2>
        <span class="right">{{len .Pull.InlineComments}} comment(s)</span>
      </div>
      <div class="stack">
        {{range .Pull.InlineComments}}
        <div class="readme">
          <h3>@{{.Author}} · {{.Path}}:{{.Line}}{{if and .CommitSHA (ne .CommitSHA $.Compare.HeadHash)}} · stale{{end}}</h3>
          <pre>{{.Body}}</pre>
        </div>
        {{else}}
        <p class="empty">no inline comments yet.</p>
        {{end}}
      </div>
      <div class="h-spacer"></div>
      <form method="post" action="{{.RepoURL}}/pulls/{{.Pull.ID}}/inline-comments">
        <input type="hidden" name="commit_sha" value="{{.Compare.HeadHash}}">
        <div class="form-row">
          <label for="inline_path">file</label>
          <div class="field"><input id="inline_path" name="path" placeholder="app/main.go" required></div>
        </div>
        <div class="form-row">
          <label for="inline_line">line</label>
          <div class="field"><input id="inline_line" name="line" value="1" required></div>
        </div>
        <div class="form-row">
          <label for="inline_side">side</label>
          <div class="field">
            <select id="inline_side" name="side">
              <option value="new">new</option>
              <option value="old">old</option>
            </select>
          </div>
        </div>
        <div class="form-row">
          <label for="inline_body">body</label>
          <div class="field"><textarea id="inline_body" name="body" required></textarea></div>
        </div>
        <div class="form-actions">
          <button type="submit">add inline comment</button>
        </div>
      </form>
    </section>
    <section>
      <div class="col-head">
        <h2>diff</h2>
        <span class="right">{{.Pull.Head}} against {{.Pull.Base}}</span>
      </div>
      <div class="codebox">
        <div class="pierre-diff" data-layout="split">
          <script type="application/json">{{json .Compare.Patch}}</script>
          <pre class="patch diff-fallback">{{.Compare.Patch}}</pre>
        </div>
      </div>
    </section>
    <section>
      <div class="col-head">
        <h2>discussion</h2>
        <span class="right">{{len .Pull.Comments}} comment(s)</span>
      </div>
      <div class="stack">
        {{range .Pull.Comments}}
        <div class="readme">
          <h3>@{{.Author}}</h3>
          <pre>{{.Body}}</pre>
        </div>
        {{else}}
        <p class="empty">no comments yet.</p>
        {{end}}
      </div>
      <div class="h-spacer"></div>
      <form method="post" action="{{.RepoURL}}/pulls/{{.Pull.ID}}/comments">
        <div class="form-row">
          <label for="comment">comment</label>
          <div class="field"><textarea id="comment" name="body" required></textarea></div>
        </div>
        <div class="form-actions">
          <button type="submit">comment</button>
        </div>
      </form>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "collaborators"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{template "repo_nav" .}}
    <section>
      <div class="col-head">
        <h2>collaborators</h2>
        <span class="right">your role: {{.CurrentRole}}</span>
      </div>
      <div class="commits">
        {{range .Collaborators}}
        <div class="bare">
          <span class="hash">{{.Role}}</span>
          <span class="subject">@{{.Username}}</span>
          <span class="by">added {{.CreatedAt.Format "2006-01-02"}}</span>
        </div>
        {{else}}
        <p class="empty">no direct collaborators yet.</p>
        {{end}}
      </div>
    </section>
    <section>
      <div class="col-head">
        <h2>add collaborator</h2>
        <span class="right">read, write, admin</span>
      </div>
      <form method="post" action="{{.RepoURL}}/settings/collaborators">
        <div class="form-row">
          <label for="username">user</label>
          <div class="field"><input id="username" name="username" placeholder="username" required></div>
        </div>
        <div class="form-row">
          <label for="role">role</label>
          <div class="field">
            <select id="role" name="role">
              <option value="read">read</option>
              <option value="write">write</option>
              <option value="admin">admin</option>
            </select>
          </div>
        </div>
        <div class="form-actions">
          <button type="submit">add collaborator</button>
        </div>
      </form>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "rules"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{template "repo_nav" .}}
    <section>
      <div class="col-head">
        <h2>new branch rule</h2>
        <span class="right">merge policy</span>
      </div>
      <form method="post" action="{{.RepoURL}}/settings/rules">
        <div class="form-row">
          <label for="branch">branch</label>
          <div class="field"><input id="branch" name="branch" value="{{.Ref}}" required></div>
        </div>
        <div class="form-row">
          <label for="required_approvals">approvals</label>
          <div class="field"><input id="required_approvals" name="required_approvals" value="1"></div>
        </div>
        <div class="form-row">
          <label for="required_status_checks">checks</label>
          <div class="field"><input id="required_status_checks" name="required_status_checks" placeholder="ci/test, lint"></div>
        </div>
        <div class="form-row">
          <label for="require_pull_request">pull req</label>
          <div class="field"><input id="require_pull_request" type="checkbox" name="require_pull_request" checked></div>
        </div>
        <div class="form-row">
          <label for="block_on_change_requests">changes</label>
          <div class="field"><input id="block_on_change_requests" type="checkbox" name="block_on_change_requests" checked></div>
        </div>
        <div class="form-row">
          <label for="allow_force_pushes">force</label>
          <div class="field"><input id="allow_force_pushes" type="checkbox" name="allow_force_pushes"></div>
        </div>
        <div class="form-actions">
          <button type="submit">save rule</button>
        </div>
      </form>
    </section>
    <section>
      <div class="col-head">
        <h2>branch rules</h2>
        <span class="right">{{len .Rules}} configured</span>
      </div>
      <div class="commits">
        {{range .Rules}}
        <div class="bare">
          <span class="hash">{{.Branch}}</span>
          <span class="subject">{{.RequiredApprovals}} approval(s)</span>
          <span class="by">{{if .RequiredStatusChecks}}checks {{range $i, $c := .RequiredStatusChecks}}{{if $i}}, {{end}}{{$c}}{{end}} · {{end}}{{if .BlockOnChangeRequests}}blocks changes{{else}}changes allowed{{end}}</span>
        </div>
        {{else}}
        <p class="empty">no branch protection rules yet.</p>
        {{end}}
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "labels"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{template "repo_nav" .}}
    <section>
      <div class="col-head">
        <h2>new label</h2>
        <span class="right">issue metadata</span>
      </div>
      <form method="post" action="{{.RepoURL}}/settings/labels">
        <div class="form-row">
          <label for="name">name</label>
          <div class="field"><input id="name" name="name" value="bug" required></div>
        </div>
        <div class="form-row">
          <label for="color">color</label>
          <div class="field"><input id="color" name="color" value="dc2626"></div>
        </div>
        <div class="form-row">
          <label for="description">descr</label>
          <div class="field"><input id="description" name="description"></div>
        </div>
        <div class="form-actions">
          <button type="submit">save label</button>
        </div>
      </form>
    </section>
    <section>
      <div class="col-head">
        <h2>labels</h2>
        <span class="right">{{len .Labels}} total</span>
      </div>
      <div class="commits">
        {{range .Labels}}
        <div class="bare">
          <span class="hash">#{{.Color}}</span>
          <span class="subject"><span class="label">{{.Name}}</span> {{.Description}}</span>
          <span class="by">{{.CreatedAt.Format "2006-01-02"}}</span>
        </div>
        {{else}}
        <p class="empty">no labels yet.</p>
        {{end}}
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "milestones"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{template "repo_nav" .}}
    <section>
      <div class="col-head">
        <h2>new milestone</h2>
        <span class="right">issue planning</span>
      </div>
      <form method="post" action="{{.RepoURL}}/settings/milestones">
        <div class="form-row">
          <label for="title">title</label>
          <div class="field"><input id="title" name="title" value="v0.2" required></div>
        </div>
        <div class="form-row">
          <label for="due_on">due</label>
          <div class="field"><input id="due_on" name="due_on" placeholder="2026-05-31"></div>
        </div>
        <div class="form-row">
          <label for="description">descr</label>
          <div class="field"><textarea id="description" name="description"></textarea></div>
        </div>
        <div class="form-actions">
          <button type="submit">create milestone</button>
        </div>
      </form>
    </section>
    <section>
      <div class="col-head">
        <h2>milestones</h2>
        <span class="right">{{len .Milestones}} total</span>
      </div>
      <div class="commits">
        {{range .Milestones}}
        <div class="bare">
          <span class="hash">#{{.ID}}</span>
          <span class="subject">{{.Title}}</span>
          <span class="by">{{.Status}}{{if .DueOn}} · due {{.DueOn}}{{end}}</span>
        </div>
        {{else}}
        <p class="empty">no milestones yet.</p>
        {{end}}
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "runners"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{template "repo_nav" .}}
    <section>
      <div class="col-head">
        <h2>new runner token</h2>
        <span class="right">expires in 24h</span>
      </div>
      <form method="post" action="{{.RepoURL}}/settings/runners">
        <div class="form-row">
          <label for="name">name</label>
          <div class="field"><input id="name" name="name" value="local runner" required></div>
        </div>
        <div class="form-row">
          <label for="labels">labels</label>
          <div class="field"><input id="labels" name="labels" value="self-hosted,linux,x64"></div>
        </div>
        <div class="form-actions">
          <button type="submit">create token</button>
        </div>
      </form>
    </section>
    <section>
      <div class="col-head">
        <h2>agents</h2>
        <span class="right">{{len .Agents}} registered</span>
      </div>
      <div class="commits">
        {{range .Agents}}
        <div class="bare">
          <span class="hash">{{.Status}}</span>
          <span class="subject">{{.Name}}</span>
          <span class="by">{{range $i, $l := .Labels}}{{if $i}}, {{end}}{{$l}}{{end}}</span>
        </div>
        {{else}}
        <p class="empty">no runners registered yet.</p>
        {{end}}
      </div>
    </section>
    <section>
      <div class="col-head">
        <h2>registration tokens</h2>
        <span class="right">{{len .RunnerTokens}} created</span>
      </div>
      <div class="commits">
        {{range .RunnerTokens}}
        <div class="bare">
          <span class="hash">{{.Prefix}}</span>
          <span class="subject">{{.Name}}</span>
          <span class="by">{{if .UsedAt}}used{{else}}unused{{end}}</span>
        </div>
        {{else}}
        <p class="empty">no registration tokens yet.</p>
        {{end}}
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "runner_token_created"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{template "repo_nav" .}}
    <section>
      <div class="col-head">
        <h2>runner token created</h2>
        <span class="right">shown once</span>
      </div>
      <div class="clone" data-copy="{{.RawToken}}"><code>{{.RawToken}}</code></div>
      <div class="readme">
        <h3>start a runner</h3>
        <pre>GITTAVERN_URL=http://127.0.0.1:8080 GITTAVERN_RUNNER_TOKEN={{.RawToken}} gittavern-runner start</pre>
      </div>
      <div class="form-actions">
        <a class="button" href="{{.RepoURL}}/settings/runners">done</a>
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "secrets"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{template "repo_nav" .}}
    <section>
      <div class="col-head">
        <h2>new secret</h2>
        <span class="right">available to workflow steps</span>
      </div>
      <form method="post" action="{{.RepoURL}}/settings/secrets">
        <div class="form-row">
          <label for="name">name</label>
          <div class="field"><input id="name" name="name" value="DEPLOY_TOKEN" required></div>
        </div>
        <div class="form-row">
          <label for="value">value</label>
          <div class="field"><input id="value" name="value" type="password" required></div>
        </div>
        <div class="form-actions">
          <button type="submit">save secret</button>
        </div>
      </form>
    </section>
    <section>
      <div class="col-head">
        <h2>secrets</h2>
        <span class="right">{{len .Secrets}} configured</span>
      </div>
      <div class="commits">
        {{range .Secrets}}
        <div class="bare">
          <span class="hash">secret</span>
          <span class="subject">{{.Name}}</span>
          <span class="by">updated {{.UpdatedAt.Format "2006-01-02"}}</span>
        </div>
        {{else}}
        <p class="empty">no secrets yet.</p>
        {{end}}
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "hooks"}}
{{template "chrome_top" .}}
{{template "repo_header" .}}
{{template "repo_nav" .}}
    <section>
      <div class="col-head">
        <h2>new webhook</h2>
        <span class="right">signed with hmac-sha256</span>
      </div>
      <form method="post" action="{{.RepoURL}}/settings/hooks">
        <div class="form-row">
          <label for="url">url</label>
          <div class="field"><input id="url" name="url" placeholder="https://example.com/webhook" required></div>
        </div>
        <div class="form-row">
          <label for="events">events</label>
          <div class="field"><input id="events" name="events" value="issue.opened,pull_request.opened,pull_request.merged"></div>
        </div>
        <div class="form-row">
          <label for="secret">secret</label>
          <div class="field"><input id="secret" name="secret" placeholder="optional"></div>
        </div>
        <div class="form-actions">
          <button type="submit">add webhook</button>
        </div>
      </form>
    </section>
    <section>
      <div class="col-head">
        <h2>webhooks</h2>
        <span class="right">{{len .Hooks}} configured</span>
      </div>
      <div class="commits">
        {{range .Hooks}}
        <div class="bare">
          <span class="hash">#{{.ID}}</span>
          <span class="subject">{{.URL}}</span>
          <span class="by">{{range $i, $e := .Events}}{{if $i}}, {{end}}{{$e}}{{end}}</span>
        </div>
        {{else}}
        <p class="empty">no webhooks yet.</p>
        {{end}}
      </div>
    </section>
    <section>
      <div class="col-head">
        <h2>local email outbox</h2>
        <span class="right">used when RESEND_API_KEY is absent</span>
      </div>
      <div class="commits">
        {{range .Outbox}}
        <div class="bare">
          <span class="hash">#{{.ID}}</span>
          <span class="subject">{{.Subject}}</span>
          <span class="by">{{.To}}</span>
        </div>
        {{else}}
        <p class="empty">no local emails recorded.</p>
        {{end}}
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}

{{define "error"}}
{{template "chrome_top" .}}
    <section>
      <h1 class="lede">{{.Title}}</h1>
      <p class="lead">{{.Message}}</p>
      <div class="form-actions">
        <a class="button" href="/">← home</a>
      </div>
    </section>
{{template "chrome_bottom" .}}
{{end}}
`
