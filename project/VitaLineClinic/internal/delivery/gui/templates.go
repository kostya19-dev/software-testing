package gui

import (
	"fmt"
	"html/template"
	"strings"
	"unicode"
)

var pages = template.Must(template.New("gui").Funcs(template.FuncMap{
	"status":    statusLabel,
	"initials":  initials,
	"shortName": shortName,
}).Parse(commonTemplate + iconsTemplate + patientsTemplate + appointmentsTemplate + scheduleTemplate +
	visitsTemplate + emergenciesTemplate + paymentTemplate))

var statusLabels = map[string]map[string]string{
	"appointment": {"CREATED": "Запланирована", "COMPLETED": "Состоялась", "CANCELLED": "Отменена"},
	"visit":       {"IN_PROGRESS": "Идёт приём", "COMPLETED": "Завершён"},
	"emergency": {"WAITING_RESPONSE": "Ждёт ответа пациента", "SCHEDULED": "Записан",
		"NEEDS_REVIEW": "Нужно решение", "CANCELLED": "Отменена"},
	"offer": {"PENDING": "Ждёт решения", "ACCEPTED": "Принят", "DECLINED": "Отклонён"},
	"payment": {"PENDING": "Ожидает оплаты", "WAITING_FOR_CAPTURE": "Ожидает подтверждения",
		"SUCCEEDED": "Оплачен", "CANCELED": "Отменён"},
}

func statusLabel(kind string, code any) string {
	value := fmt.Sprint(code)
	if label, ok := statusLabels[kind][value]; ok {
		return label
	}
	return value
}

func initials(fullName string) string {
	var result []rune
	for _, word := range strings.Fields(fullName) {
		for _, r := range word {
			if unicode.IsLetter(r) {
				result = append(result, unicode.ToUpper(r))
			}
			break
		}
		if len(result) == 2 {
			break
		}
	}
	return string(result)
}

func shortName(fullName string) string {
	words := strings.Fields(fullName)
	if len(words) < 2 || len(words) > 3 {
		return fullName
	}
	result := words[0]
	for _, word := range words[1:] {
		first := []rune(word)[0]
		if !unicode.IsLetter(first) {
			return fullName
		}
		result += " " + string(unicode.ToUpper(first)) + "."
	}
	return result
}

const commonTemplate = `
{{define "head"}}
<!doctype html>
<html lang="ru">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta name="theme-color" content="#ffffff">
  <meta name="color-scheme" content="light">
  <title>{{.Title}} — {{.AppName}}</title>
  <link rel="preload" href="/assets/fonts/golos-cyrillic.woff2" as="font" type="font/woff2" crossorigin>
  <style>
    @font-face {
      font-family: "Golos Text";
      src: url("/assets/fonts/golos-cyrillic.woff2") format("woff2");
      font-weight: 400 600;
      font-display: swap;
      unicode-range: U+0301, U+0400-045F, U+0490-0491, U+04B0-04B1, U+2116;
    }
    @font-face {
      font-family: "Golos Text";
      src: url("/assets/fonts/golos-latin.woff2") format("woff2");
      font-weight: 400 600;
      font-display: swap;
      unicode-range: U+0000-00FF, U+0131, U+0152-0153, U+02BB-02BC, U+02C6, U+02DA, U+02DC, U+2000-206F, U+20AC, U+2122, U+2212;
    }

    :root {
      --canvas: #f4f7f9;
      --surface: #ffffff;
      --mist: #e8f0f4;
      --ink: #24343e;
      --slate: #596873;
      --placeholder: #647480;
      --line: #dce4e8;
      --control-line: #8193a0;
      --accent: #365f76;
      --accent-deep: #294c60;
      --on-accent: #ffffff;
      --success: #2f6b4f;   --success-bg: #ebf4ef;   --success-line: #bcd8c8;
      --danger: #a3372d;    --danger-bg: #fbefed;    --danger-line: #e8c1bb;
      --warning: #7a5a12;   --warning-bg: #fbf4e4;   --warning-line: #e7d4a6;

      --font: "Golos Text", "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif;
      --mono: "Cascadia Mono", Consolas, "SFMono-Regular", Menlo, monospace;
      --text-xs: 0.8125rem;
      --text-sm: 0.875rem;
      --text-md: 0.9375rem;
      --text-base: 1rem;
      --text-lg: 1.125rem;
      --text-xl: 1.625rem;

      --space-1: 4px; --space-2: 8px; --space-3: 12px; --space-4: 16px;
      --space-5: 20px; --space-6: 24px; --space-8: 32px; --space-10: 40px;
      --radius-sm: 6px;
      --radius: 10px;
      --control: 40px;
      --ease: 160ms cubic-bezier(.2, .7, .2, 1);
    }

    *, *::before, *::after { box-sizing: border-box; }
    html { -webkit-text-size-adjust: 100%; scrollbar-color: #b9c6cd transparent; }
    body {
      margin: 0;
      background: var(--canvas);
      color: var(--ink);
      font: 400 var(--text-base)/1.5 var(--font);
      font-variant-numeric: tabular-nums;
      -webkit-font-smoothing: antialiased;
      -webkit-tap-highlight-color: rgba(54, 95, 118, .12);
      touch-action: manipulation;
    }
    ::selection { background: #cfe0ea; color: var(--ink); }
    a { color: var(--accent); text-underline-offset: 3px; text-decoration-thickness: 1px; }
    a:hover { color: var(--accent-deep); }
    :focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; border-radius: 4px; }
    h1, h2 { margin: 0; color: var(--ink); text-wrap: balance; }
    h1 { font-size: var(--text-xl); line-height: 1.2; font-weight: 600; letter-spacing: -0.012em; }
    h2 { font-size: var(--text-lg); line-height: 1.3; font-weight: 600; }
    p { margin: 0; text-wrap: pretty; }
    svg.icon { width: 20px; height: 20px; flex: 0 0 auto; stroke: currentColor; fill: none; stroke-width: 1.75;
      stroke-linecap: round; stroke-linejoin: round; }

    .visually-hidden {
      position: absolute; width: 1px; height: 1px; margin: -1px; padding: 0; overflow: hidden;
      clip: rect(0 0 0 0); white-space: nowrap; border: 0;
    }
    .skip-link {
      position: absolute; left: var(--space-4); top: -100px; z-index: 10;
      padding: var(--space-2) var(--space-4); border-radius: var(--radius-sm);
      background: var(--accent); color: var(--on-accent); font-weight: 500; text-decoration: none;
    }
    .skip-link:focus { top: var(--space-4); }

    .app { display: grid; grid-template-columns: 228px minmax(0, 1fr); min-height: 100vh; }
    .sidebar {
      position: sticky; top: 0; align-self: start; height: 100vh;
      display: flex; flex-direction: column; gap: var(--space-6);
      padding: var(--space-6) var(--space-4);
      background: var(--surface); border-right: 1px solid var(--line);
    }
    .brand { display: flex; align-items: center; gap: var(--space-3); padding: 0 var(--space-2); color: var(--ink); text-decoration: none; }
    .brand:hover { color: var(--ink); }
    .brand-mark { width: 36px; height: 36px; flex: 0 0 auto; }
    .brand-name { display: block; font-weight: 600; line-height: 1.25; }
    .brand-role { display: block; color: var(--slate); font-size: var(--text-sm); }
    .nav { display: grid; gap: 2px; }
    .nav a {
      display: flex; align-items: center; gap: var(--space-3);
      min-height: 42px; padding: 0 var(--space-3); border-radius: var(--radius-sm);
      color: var(--slate); font-weight: 500; text-decoration: none;
      transition: background-color var(--ease), color var(--ease);
    }
    .nav a:hover { background: var(--canvas); color: var(--ink); }
    .nav a[aria-current="page"] { background: var(--mist); color: var(--accent-deep); }
    .nav a[aria-current="page"] .icon { color: var(--accent); }

    .main { min-width: 0; padding: var(--space-8) var(--space-8) var(--space-10); outline: none; }
    .content { max-width: 1320px; margin: 0 auto; }
    .page-head { display: grid; gap: var(--space-2); margin-bottom: var(--space-6); }
    .lead { max-width: 68ch; color: var(--slate); font-size: var(--text-md); }

    .workspace { display: grid; grid-template-columns: minmax(0, 1fr) 320px; gap: var(--space-6); align-items: start; }
    .column { display: grid; gap: var(--space-6); min-width: 0; }

    .panel { min-width: 0; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); overflow: hidden; }
    .panel-head { display: flex; align-items: center; gap: var(--space-3); padding: var(--space-5) var(--space-6) var(--space-4); }
    .panel-body { padding: 0 var(--space-6) var(--space-6); }
    .panel-body + .table-wrap { margin-top: calc(-1 * var(--space-2)); }
    .count {
      min-width: 28px; padding: 1px var(--space-2); border-radius: var(--radius-sm);
      background: var(--mist); color: var(--accent-deep); font-size: var(--text-sm); font-weight: 500; text-align: center;
    }
    .note { color: var(--slate); font-size: var(--text-sm); }
    .amount { font-size: 2rem; line-height: 1.15; font-weight: 600; letter-spacing: -0.02em; margin-bottom: var(--space-1); }
    .stack-actions { display: grid; gap: var(--space-2); }

    .alert {
      display: flex; gap: var(--space-3); align-items: flex-start;
      margin-bottom: var(--space-6); padding: var(--space-3) var(--space-4);
      border: 1px solid; border-radius: var(--radius); font-size: var(--text-md);
      overflow-wrap: anywhere;
    }
    .alert .icon { margin-top: 1px; }
    .alert.success { color: var(--success); background: var(--success-bg); border-color: var(--success-line); }
    .alert.error { color: var(--danger); background: var(--danger-bg); border-color: var(--danger-line); }

    form { display: grid; gap: var(--space-4); margin: 0; }
    label { display: grid; gap: 6px; color: var(--ink); font-size: var(--text-sm); font-weight: 500; }
    input, select, textarea {
      width: 100%; min-height: var(--control); padding: 0 var(--space-3);
      border: 1px solid var(--control-line); border-radius: var(--radius-sm);
      background: var(--surface); color: var(--ink); caret-color: var(--accent);
      font: 400 var(--text-md)/1.4 var(--font); accent-color: var(--accent);
      transition: border-color var(--ease), box-shadow var(--ease);
    }
    select { padding-right: var(--space-8); text-overflow: ellipsis; }
    input::placeholder { color: var(--placeholder); opacity: 1; }
    input:hover, select:hover { border-color: var(--slate); }
    input:focus-visible, select:focus-visible {
      outline: none; border-color: var(--accent); box-shadow: 0 0 0 3px rgba(54, 95, 118, .22);
    }
    input:user-invalid { border-color: var(--danger); }
    .filters { display: flex; flex-wrap: wrap; gap: var(--space-3); align-items: end; }
    .filters label { flex: 1 1 140px; min-width: 0; }
    .filters .actions { display: flex; gap: var(--space-2); align-items: center; }

    button, .button {
      display: inline-flex; align-items: center; justify-content: center; gap: var(--space-2);
      min-height: var(--control); padding: 0 var(--space-4);
      border: 1px solid var(--accent); border-radius: var(--radius-sm);
      background: var(--accent); color: var(--on-accent);
      font: 500 var(--text-md)/1 var(--font); white-space: nowrap; cursor: pointer; text-decoration: none;
      transition: background-color var(--ease), border-color var(--ease), color var(--ease);
    }
    button:hover, .button:hover { background: var(--accent-deep); border-color: var(--accent-deep); color: var(--on-accent); }
    button:active { transform: translateY(1px); }
    button.secondary, .button.secondary { background: var(--surface); color: var(--accent); }
    button.secondary:hover, .button.secondary:hover { background: var(--mist); color: var(--accent-deep); border-color: var(--accent-deep); }
    button.danger { background: transparent; color: var(--danger); border-color: var(--danger-line); }
    button.danger:hover { background: var(--danger-bg); border-color: var(--danger); color: var(--danger); }
    button.ghost, .button.ghost { background: transparent; border-color: transparent; color: var(--slate); }
    button.ghost:hover, .button.ghost:hover { background: var(--canvas); border-color: transparent; color: var(--ink); }
    button.sm, .button.sm { min-height: 34px; padding: 0 var(--space-3); font-size: var(--text-sm); }
    button[aria-busy="true"] { cursor: progress; opacity: .7; }
    .stretch { width: 100%; }
    .paid-link {
      display: flex; align-items: center; gap: 5px; width: max-content; margin-top: 6px;
      padding: 2px var(--space-2); border: 1px solid var(--success-line); border-radius: var(--radius-sm);
      background: var(--success-bg); color: var(--success); font-size: var(--text-sm); font-weight: 500; line-height: 1.4;
      text-decoration: none; white-space: nowrap; transition: border-color var(--ease);
    }
    .paid-link:hover { color: var(--success); border-color: var(--success); }
    .paid-link .icon { width: 14px; height: 14px; stroke-width: 2; }

    .table-wrap { overflow-x: auto; border-top: 1px solid var(--line); overscroll-behavior-x: contain; }
    table { width: 100%; border-collapse: collapse; font-size: var(--text-md); }
    .table-wrap table { min-width: 660px; }
    th, td { padding: var(--space-3) var(--space-3); border-bottom: 1px solid var(--line); text-align: left; vertical-align: middle; }
    th:first-child, td:first-child { padding-left: var(--space-6); }
    th:last-child, td:last-child { padding-right: var(--space-6); }
    th { background: var(--canvas); color: var(--slate); font-size: var(--text-sm); font-weight: 500; white-space: nowrap; }
    tbody tr { transition: background-color var(--ease); }
    tbody tr:hover { background: #f9fbfc; }
    tbody tr:last-child td { border-bottom: 0; }
    td.nowrap, .nowrap { white-space: nowrap; }
    .row-actions { display: flex; flex-direction: column; gap: var(--space-2); align-items: stretch; width: max-content; margin-left: auto; }
    .row-actions form { display: contents; }
    .details th { width: 36%; background: transparent; color: var(--slate); font-size: var(--text-md); font-weight: 400; white-space: normal; }
    .details table { min-width: 0; }

    .primary-text { display: block; font-weight: 500; color: var(--ink); }
    .subline { display: block; color: var(--slate); font-size: var(--text-sm); overflow-wrap: anywhere; }
    .subtle { color: var(--slate); }
    .id {
      display: block; max-width: 19ch; margin-top: 2px;
      overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
      font-family: var(--mono); font-size: 0.75rem; color: var(--slate);
      user-select: all; cursor: text;
    }
    .details td.id { display: table-cell; max-width: none; margin: 0; white-space: normal; overflow-wrap: anywhere; font-size: var(--text-sm); }
    .person { display: flex; align-items: center; gap: var(--space-3); }
    .person-text { min-width: 0; }
    .avatar {
      display: grid; place-items: center; flex: 0 0 auto; width: 36px; height: 36px; border-radius: 50%;
      background: var(--mist); color: var(--accent-deep); font-size: var(--text-sm); font-weight: 600;
    }
    .cabinet { display: inline-block; margin-right: var(--space-2); font-weight: 500; }

    .badge {
      display: inline-flex; align-items: center; gap: 6px; padding: 2px var(--space-2);
      border: 1px solid var(--line); border-radius: var(--radius-sm);
      background: var(--canvas); color: var(--slate);
      font-size: var(--text-sm); font-weight: 500; line-height: 1.4; white-space: nowrap;
    }
    .badge::before { content: ""; width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
    .badge.accent { background: var(--mist); border-color: #c5d6e0; color: var(--accent-deep); }
    .badge.success { background: var(--success-bg); border-color: var(--success-line); color: var(--success); }
    .badge.danger { background: var(--danger-bg); border-color: var(--danger-line); color: var(--danger); }
    .badge.warning { background: var(--warning-bg); border-color: var(--warning-line); color: var(--warning); }
    .badge.muted { background: var(--canvas); border-color: var(--line); color: var(--slate); }

    .list { margin: 0; padding: 0; list-style: none; border-top: 1px solid var(--line); }
    .list li { border-bottom: 1px solid var(--line); }
    .list li:last-child { border-bottom: 0; }
    .list-item { display: grid; gap: 2px; padding: var(--space-3) var(--space-6); color: var(--ink); text-decoration: none; }
    a.list-item { transition: background-color var(--ease); }
    a.list-item:hover { background: var(--canvas); color: var(--ink); }
    a.list-item[aria-current="true"] { background: var(--mist); }
    .list-title { font-weight: 500; }
    .list-meta { color: var(--slate); font-size: var(--text-sm); }
    .steps { counter-reset: step; }
    .steps li { counter-increment: step; }
    .steps .list-item { position: relative; padding-left: calc(var(--space-6) + 34px); }
    .steps .list-item::before {
      content: counter(step); position: absolute; left: var(--space-6); top: var(--space-3);
      display: grid; place-items: center; width: 24px; height: 24px; border-radius: 50%;
      background: var(--mist); color: var(--accent-deep); font-size: var(--text-xs); font-weight: 600;
    }
    .back-link { width: max-content; color: var(--slate); font-size: var(--text-sm); text-decoration: none; }
    .back-link:hover { color: var(--accent); }

    .empty { display: grid; justify-items: center; gap: var(--space-1); padding: var(--space-8) var(--space-6); text-align: center; color: var(--slate); }
    .empty .icon { width: 28px; height: 28px; margin-bottom: var(--space-2); color: #8193a0; stroke-width: 1.5; }
    .empty-title { color: var(--ink); font-weight: 500; }
    .empty-hint { max-width: 44ch; font-size: var(--text-sm); }

    @media (max-width: 1400px) {
      .workspace { grid-template-columns: 1fr; }
      .workspace > aside { display: grid; grid-template-columns: repeat(auto-fit, minmax(320px, 1fr)); gap: var(--space-6); align-items: start; }
    }
    @media (max-width: 1240px) {
      .app { grid-template-columns: 200px minmax(0, 1fr); }
      .main { padding: var(--space-6) var(--space-6) var(--space-8); }
    }
    @media (max-width: 900px) {
      .app { grid-template-columns: minmax(0, 1fr); }
      .sidebar {
        position: static; height: auto; min-width: 0; gap: var(--space-3);
        padding: var(--space-3) var(--space-4) var(--space-2); border-right: 0; border-bottom: 1px solid var(--line);
      }
      .nav { display: flex; gap: var(--space-1); overflow-x: auto; margin: 0 calc(-1 * var(--space-4)); padding: 0 var(--space-4) var(--space-1); scrollbar-width: none; }
      .nav a { flex: 0 0 auto; }
      .main { padding: var(--space-6) var(--space-4) var(--space-8); }
      .panel-head { padding: var(--space-4) var(--space-4) var(--space-3); }
      .panel-body { padding: 0 var(--space-4) var(--space-4); }
      th:first-child, td:first-child { padding-left: var(--space-4); }
      th:last-child, td:last-child { padding-right: var(--space-4); }
      .list-item { padding: var(--space-3) var(--space-4); }
      .steps .list-item { padding-left: calc(var(--space-4) + 34px); }
      .steps .list-item::before { left: var(--space-4); }
      .workspace > aside { grid-template-columns: 1fr; }
    }
    @media (max-width: 800px) {
      .table-wrap:not(.details) { overflow: visible; }
      .table-wrap:not(.details) table { min-width: 0; }
      .table-wrap:not(.details) thead {
        position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap;
      }
      .table-wrap:not(.details) tbody,
      .table-wrap:not(.details) tr,
      .table-wrap:not(.details) td { display: block; }
      .table-wrap:not(.details) tr { padding: var(--space-3) var(--space-4); border-bottom: 1px solid var(--line); }
      .table-wrap:not(.details) tbody tr:last-child { border-bottom: 0; }
      .table-wrap:not(.details) tbody tr:hover { background: transparent; }
      .table-wrap:not(.details) td {
        position: relative; min-height: 28px; padding: var(--space-1) 0 var(--space-1) 7.5rem; border: 0;
      }
      .table-wrap:not(.details) td::before {
        content: attr(data-label); position: absolute; left: 0; top: var(--space-1); width: 7rem;
        color: var(--slate); font-size: var(--text-sm);
      }
      .table-wrap:not(.details) td[data-label=""] { padding: var(--space-2) 0 0; min-height: 0; }
      .table-wrap:not(.details) td[data-label=""]::before { content: none; }
      .row-actions { flex-direction: row; width: auto; margin-left: 0; }
      .row-actions button { flex: 1 1 0; }
      .person .avatar { display: none; }
      .table-wrap:not(.details) .nowrap,
      .table-wrap:not(.details) .badge { white-space: normal; }
      .table-wrap:not(.details) .subline { overflow-wrap: anywhere; }
    }
    @media (max-width: 380px) {
      .table-wrap:not(.details) td { padding-left: 6.25rem; }
      .table-wrap:not(.details) td::before { width: 5.75rem; }
    }
    @media (pointer: coarse) {
      :root { --control: 44px; }
      button.sm, .button.sm { min-height: 44px; }
      .paid-link { min-height: 36px; }
    }
    @media (prefers-reduced-motion: reduce) {
      *, *::before, *::after { transition: none !important; }
      button:active { transform: none; }
    }
  </style>
</head>
<body>
<a class="skip-link" href="#main">Перейти к содержимому</a>
<div class="app">
{{end}}

{{define "nav"}}
  <aside class="sidebar">
    <a class="brand" href="/patients">
      <svg class="brand-mark" viewBox="0 0 36 36" aria-hidden="true">
        <rect width="36" height="36" rx="9" fill="#365f76"/>
        <path d="M18 10.5v15M10.5 18h15" stroke="#fff" stroke-width="3.2" stroke-linecap="round"/>
      </svg>
      <span><span class="brand-name">{{.AppName}}</span><span class="brand-role">Регистратура</span></span>
    </a>
    <nav class="nav" aria-label="Разделы">
      <a href="/patients"{{if eq .Active "patients"}} aria-current="page"{{end}}>{{template "icon-users"}}<span>Пациенты</span></a>
      <a href="/appointments"{{if eq .Active "appointments"}} aria-current="page"{{end}}>{{template "icon-calendar-check"}}<span>Записи</span></a>
      <a href="/payments"{{if eq .Active "payments"}} aria-current="page"{{end}}>{{template "icon-card"}}<span>Оплаты</span></a>
      <a href="/schedule"{{if eq .Active "schedule"}} aria-current="page"{{end}}>{{template "icon-calendar-clock"}}<span>Расписание</span></a>
      <a href="/visits"{{if eq .Active "visits"}} aria-current="page"{{end}}>{{template "icon-stethoscope"}}<span>Приёмы</span></a>
      <a href="/emergencies"{{if eq .Active "emergencies"}} aria-current="page"{{end}}>{{template "icon-siren"}}<span>Срочные</span></a>
    </nav>
  </aside>
  <main id="main" class="main" tabindex="-1">
  <div class="content">
{{end}}

{{define "flash"}}
  {{if .Notice}}<div class="alert success" role="status">{{template "icon-check"}}<p>{{.Notice}}</p></div>{{end}}
  {{if .Error}}<div class="alert error" role="alert">{{template "icon-alert"}}<p>{{.Error}}</p></div>{{end}}
{{end}}

{{define "footer"}}
  </div>
  </main>
</div>
<script>
  document.addEventListener("submit", function (event) {
    var button = event.submitter;
    if (button && button.dataset.confirm && !window.confirm(button.dataset.confirm)) {
      event.preventDefault();
      return;
    }
    if (button && event.target.method.toLowerCase() === "post") {
      setTimeout(function () { button.setAttribute("aria-busy", "true"); button.disabled = true; }, 0);
    }
  });
  window.addEventListener("pageshow", function () {
    document.querySelectorAll("button[aria-busy]").forEach(function (b) { b.disabled = false; b.removeAttribute("aria-busy"); });
  });
</script>
</body>
</html>
{{end}}
`

const iconsTemplate = `
{{define "icon-users"}}<svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M22 21v-2a4 4 0 0 0-3-3.87"/><path d="M16 3.13a4 4 0 0 1 0 7.75"/></svg>{{end}}
{{define "icon-calendar-check"}}<svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M8 2v4"/><path d="M16 2v4"/><rect width="18" height="18" x="3" y="4" rx="2"/><path d="M3 10h18"/><path d="m9 16 2 2 4-4"/></svg>{{end}}
{{define "icon-calendar-clock"}}<svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M21 7.5V6a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h3.5"/><path d="M16 2v4"/><path d="M8 2v4"/><path d="M3 10h5"/><path d="M17.5 17.5 16 16.3V14"/><circle cx="16" cy="16" r="6"/></svg>{{end}}
{{define "icon-stethoscope"}}<svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M11 2v2"/><path d="M5 2v2"/><path d="M5 3H4a2 2 0 0 0-2 2v4a6 6 0 0 0 12 0V5a2 2 0 0 0-2-2h-1"/><path d="M8 15a6 6 0 0 0 12 0v-3"/><circle cx="20" cy="10" r="2"/></svg>{{end}}
{{define "icon-siren"}}<svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M7 18v-6a5 5 0 1 1 10 0v6"/><path d="M5 21a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-1a2 2 0 0 0-2-2H7a2 2 0 0 0-2 2z"/><path d="M21 12h1"/><path d="M18.5 4.5 18 5"/><path d="M2 12h1"/><path d="M12 2v1"/><path d="m4.929 4.929.707.707"/><path d="M12 12v6"/></svg>{{end}}
{{define "icon-check"}}<svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="10"/><path d="m9 12 2 2 4-4"/></svg>{{end}}
{{define "icon-alert"}}<svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="10"/><line x1="12" x2="12" y1="8" y2="12"/><line x1="12" x2="12.01" y1="16" y2="16"/></svg>{{end}}
{{define "icon-inbox"}}<svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><polyline points="22 12 16 12 14 15 10 15 8 12 2 12"/><path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/></svg>{{end}}
{{define "icon-card"}}<svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><rect width="20" height="14" x="2" y="5" rx="2"/><line x1="2" x2="22" y1="10" y2="10"/></svg>{{end}}
`

const patientsTemplate = `
{{define "patients"}}
{{template "head" .}}
{{template "nav" .}}
<header class="page-head">
  <h1>Пациенты</h1>
  <p class="lead">Регистрация новых пациентов и поиск карточек по ФИО, телефону, email или ID.</p>
</header>
{{template "flash" .}}
<div class="workspace">
  <section class="panel" aria-labelledby="patients-title">
    <div class="panel-head"><h2 id="patients-title">Карточки пациентов</h2><span class="count" aria-label="Найдено карточек">{{len .Patients}}</span></div>
    <div class="panel-body">
      <form class="filters" method="get" action="/patients" role="search">
        <label>Поиск
          <input name="q" value="{{.PatientSearch}}" placeholder="Например, Смирнова или +7900…" autocomplete="off" spellcheck="false">
        </label>
        <div class="actions">
          <button class="secondary" type="submit">Найти</button>
          {{if .PatientSearch}}<a class="button ghost" href="/patients">Сбросить</a>{{end}}
        </div>
      </form>
    </div>
    {{if .Patients}}
    <div class="table-wrap">
    <table>
      <thead>
        <tr><th scope="col">Пациент</th><th scope="col">Контакты</th><th scope="col">Дата рождения</th><th scope="col">Создана</th><th scope="col"><span class="visually-hidden">Действия</span></th></tr>
      </thead>
      <tbody>
        {{range .Patients}}
        <tr>
          <td data-label="Пациент">
            <span class="person"><span class="avatar" aria-hidden="true">{{initials .FullName}}</span>
              <span class="person-text"><span class="primary-text">{{.FullName}}</span><span class="id" title="ID пациента: {{.ID}}">{{.ID}}</span></span>
            </span>
          </td>
          <td data-label="Контакты"><span class="primary-text nowrap">{{.Phone}}</span><span class="subline">{{.Email}}</span></td>
          <td class="nowrap" data-label="Дата рождения">{{.BirthDate}}</td>
          <td class="subtle" data-label="Создана">{{.CreatedAt}}</td>
          <td data-label="">
            <div class="row-actions">
              <form method="post" action="/patients/delete">
                <input type="hidden" name="id" value="{{.ID}}">
                <button class="danger sm" type="submit" data-confirm="Удалить карточку пациента {{.FullName}}? Действие нельзя отменить.">Удалить</button>
              </form>
            </div>
          </td>
        </tr>
        {{end}}
      </tbody>
    </table>
    </div>
    {{else}}
    <div class="empty">{{template "icon-inbox"}}<p class="empty-title">Пациенты не найдены</p><p class="empty-hint">Измените запрос или зарегистрируйте пациента в форме «Новый пациент».</p></div>
    {{end}}
  </section>
  <aside>
    <section class="panel" aria-labelledby="register-title">
      <div class="panel-head"><h2 id="register-title">Новый пациент</h2></div>
      <div class="panel-body">
        <form method="post" action="/patients/register">
          <label>ФИО <input name="full-name" required autocomplete="off" placeholder="Фамилия Имя Отчество…"></label>
          <label>Телефон <input name="phone" type="tel" inputmode="tel" required autocomplete="off" placeholder="+79001234567"></label>
          <label>Email <input name="email" type="email" required autocomplete="off" spellcheck="false" placeholder="name@example.com"></label>
          <label>Дата рождения <input name="birth-date" type="date" required></label>
          <button class="stretch" type="submit">Зарегистрировать пациента</button>
        </form>
      </div>
    </section>
  </aside>
</div>
{{template "footer" .}}
{{end}}
`

const appointmentsTemplate = `
{{define "appointments"}}
{{template "head" .}}
{{template "nav" .}}
<header class="page-head">
  <h1>Записи на приём</h1>
  <p class="lead">Запись пациентов к врачам, оплата и отмена приёма.</p>
</header>
{{template "flash" .}}
<div class="workspace">
  <section class="panel" aria-labelledby="appointments-title">
    <div class="panel-head"><h2 id="appointments-title">Журнал записи</h2><span class="count" aria-label="Записей">{{len .Appointments}}</span></div>
    <div class="panel-body">
      <form class="filters" method="get" action="/appointments" role="search">
        <label>Пациент
          <input name="patient-q" value="{{.PatientSearch}}" placeholder="ФИО или email…" autocomplete="off" spellcheck="false">
        </label>
        <label>Врач
          <input name="doctor-q" value="{{.DoctorSearch}}" placeholder="ФИО или специальность…" autocomplete="off">
        </label>
        <div class="actions">
          <button class="secondary" type="submit">Показать</button>
          {{if or .PatientSearch .DoctorSearch}}<a class="button ghost" href="/appointments">Сбросить</a>{{end}}
        </div>
      </form>
    </div>
    {{if .Appointments}}
    <div class="table-wrap">
    <table>
      <thead>
        <tr><th scope="col">Дата и время</th><th scope="col">Статус</th><th scope="col">Пациент</th><th scope="col">Врач</th><th scope="col"><span class="visually-hidden">Действия</span></th></tr>
      </thead>
      <tbody>
        {{range .Appointments}}
        <tr>
          <td data-label="Дата и время"><span class="primary-text nowrap">{{.Date}}</span><span class="id" title="ID записи: {{.ID}}">{{.ID}}</span></td>
          <td data-label="Статус"><span class="badge {{.Badge}}" title="{{.Status}}">{{status "appointment" .Status}}</span>{{if .PaymentID}}<a class="paid-link" href="/payments?payment_id={{.PaymentID}}" title="Открыть платёж">{{template "icon-check"}}Оплачено</a>{{end}}</td>
          <td data-label="Пациент">
            <span class="primary-text">{{if .PatientName}}{{.PatientName}}{{else}}Пациент{{end}}</span>
            <span class="subline">{{.PatientEmail}}</span>
          </td>
          <td data-label="Врач">
            <span class="primary-text"{{if .DoctorName}} title="{{.DoctorName}}"{{end}}>{{if .DoctorName}}{{shortName .DoctorName}}{{else}}Врач{{end}}</span>
            <span class="subline">{{.DoctorSpecialty}}</span>
          </td>
          <td data-label="">
            <div class="row-actions">
              {{if .Payable}}
              <form method="post" action="/payments/create">
                <input type="hidden" name="id" value="{{.ID}}">
                <button class="sm" type="submit">Оплатить</button>
              </form>
              {{end}}
              {{if eq .Status "CREATED"}}
              <form method="post" action="/appointments/cancel">
                <input type="hidden" name="id" value="{{.ID}}">
                <button class="danger sm" type="submit" data-confirm="Отменить запись на {{.Date}}?">Отменить</button>
              </form>
              {{end}}
            </div>
          </td>
        </tr>
        {{end}}
      </tbody>
    </table>
    </div>
    {{else}}
    <div class="empty">{{template "icon-inbox"}}<p class="empty-title">Записей нет</p><p class="empty-hint">Измените фильтр или запишите пациента в форме «Новая запись».</p></div>
    {{end}}
  </section>
  <aside class="column">
    <section class="panel" aria-labelledby="new-appointment-title">
      <div class="panel-head"><h2 id="new-appointment-title">Новая запись</h2></div>
      <div class="panel-body">
        <form method="post" action="/appointments/create">
          <label>Пациент
            <select name="patient-id" required>
              {{range .Patients}}<option value="{{.ID}}">{{.FullName}}, {{.Email}}</option>{{end}}
            </select>
          </label>
          <label>Врач
            <select name="doctor-id" required>
              {{range .DoctorOptions}}<option value="{{.ID}}" {{if eq $.DoctorID .ID}}selected{{end}}>{{.FullName}}, {{.Specialty}}, каб. {{.Cabinet}}</option>{{end}}
            </select>
          </label>
          <label>Дата и время <input name="date-time" type="datetime-local" required value="{{.DateTime}}"></label>
          <button class="stretch" type="submit">Записать на приём</button>
        </form>
      </div>
    </section>
    <section class="panel" aria-labelledby="doctors-title">
      <div class="panel-head"><h2 id="doctors-title">Врачи</h2><span class="count" aria-label="Врачей">{{len .Doctors}}</span></div>
      <div class="panel-body">
        <form class="filters" method="get" action="/appointments" role="search">
          <label>Поиск врача <input name="doctor-q" value="{{.DoctorSearch}}" placeholder="Например, кардиолог…" autocomplete="off"></label>
          <div class="actions"><button class="secondary" type="submit">Найти</button></div>
        </form>
      </div>
      <ul class="list">
        {{range .Doctors}}
        <li class="list-item"><span class="list-title">{{.FullName}}</span><span class="list-meta">{{.Specialty}}, кабинет {{.Cabinet}}</span></li>
        {{end}}
      </ul>
    </section>
  </aside>
</div>
{{template "footer" .}}
{{end}}
`

const scheduleTemplate = `
{{define "schedule"}}
{{template "head" .}}
{{template "nav" .}}
<header class="page-head">
  <h1>Расписание</h1>
  <p class="lead">Рабочие слоты врачей по кабинетам и свободное время на выбранную дату.</p>
</header>
{{template "flash" .}}
<div class="workspace">
  <div class="column">
    <section class="panel" aria-labelledby="slots-title">
      <div class="panel-head"><h2 id="slots-title">Слоты врача</h2><span class="count" aria-label="Слотов">{{len .Slots}}</span></div>
      <div class="panel-body">
        <form class="filters" method="get" action="/schedule">
          <label>Врач
            <select name="doctor-id" required>
              {{range .DoctorOptions}}<option value="{{.ID}}" {{if eq $.DoctorID .ID}}selected{{end}}>{{.FullName}}, {{.Specialty}}</option>{{end}}
            </select>
          </label>
          <label>Дата <input name="date" type="date" value="{{.Date}}"></label>
          <div class="actions">
            <button class="secondary" type="submit">Показать</button>
            <a class="button ghost" href="/schedule">Сбросить</a>
          </div>
        </form>
      </div>
      {{if .Slots}}
      <div class="table-wrap">
      <table>
        <thead>
          <tr><th scope="col">Время</th><th scope="col">Дата</th><th scope="col">Кабинет</th><th scope="col">Статус</th><th scope="col"><span class="visually-hidden">Действия</span></th></tr>
        </thead>
        <tbody>
          {{range .Slots}}
          <tr>
            <td data-label="Время"><span class="primary-text nowrap">{{.StartTime}}–{{.EndTime}}</span><span class="id" title="ID слота: {{.ID}}">{{.ID}}</span></td>
            <td class="nowrap" data-label="Дата">{{.Date}}</td>
            <td data-label="Кабинет"><span class="primary-text">Кабинет {{.Cabinet}}</span><span class="subline">{{.DoctorName}}</span></td>
            <td data-label="Статус"><span class="badge {{.Badge}}">{{if .IsBooked}}Занят{{else}}Свободен{{end}}</span></td>
            <td data-label="">
              <div class="row-actions">
                <form method="post" action="/schedule/delete">
                  <input type="hidden" name="id" value="{{.ID}}">
                  <button class="danger sm" type="submit" data-confirm="Удалить слот {{.Date}} {{.StartTime}}–{{.EndTime}}?">Удалить</button>
                </form>
              </div>
            </td>
          </tr>
          {{end}}
        </tbody>
      </table>
      </div>
      {{else}}
      <div class="empty">{{template "icon-inbox"}}<p class="empty-title">На эту дату слотов нет</p><p class="empty-hint">Выберите другую дату или добавьте слот в форме «Новый слот».</p></div>
      {{end}}
    </section>
    <section class="panel" aria-labelledby="free-title">
      <div class="panel-head"><h2 id="free-title">Свободное время</h2><span class="count" aria-label="Свободных слотов">{{len .FreeSlots}}</span></div>
      {{if .FreeSlots}}
      <div class="table-wrap">
      <table>
        <thead><tr><th scope="col">Время</th><th scope="col">Кабинет</th><th scope="col">Врач</th></tr></thead>
        <tbody>
          {{range .FreeSlots}}<tr><td data-label="Время"><span class="primary-text nowrap">{{.StartTime}}–{{.EndTime}}</span><span class="id" title="ID слота: {{.ID}}">{{.ID}}</span></td><td class="nowrap" data-label="Кабинет">Кабинет {{.Cabinet}}</td><td data-label="Врач">{{.DoctorName}}</td></tr>{{end}}
        </tbody>
      </table>
      </div>
      {{else}}
      <div class="empty">{{template "icon-inbox"}}<p class="empty-title">Свободного времени нет</p><p class="empty-hint">Все слоты на эту дату заняты.</p></div>
      {{end}}
    </section>
  </div>
  <aside class="column">
    <section class="panel" aria-labelledby="new-slot-title">
      <div class="panel-head"><h2 id="new-slot-title">Новый слот</h2></div>
      <div class="panel-body">
        <form method="post" action="/schedule/create">
          <label>Врач
            <select name="doctor-id" required>
              {{range .DoctorOptions}}<option value="{{.ID}}" {{if eq $.DoctorID .ID}}selected{{end}}>{{.FullName}}, {{.Specialty}}, каб. {{.Cabinet}}</option>{{end}}
            </select>
          </label>
          <label>Дата <input name="date" type="date" required value="{{.Date}}"></label>
          <label>Начало <input name="start" type="time" required value="09:00"></label>
          <label>Окончание <input name="end" type="time" required value="09:30"></label>
          <label>Кабинет <input name="cabinet" required value="101" inputmode="numeric" autocomplete="off"></label>
          <button class="stretch" type="submit">Добавить слот</button>
        </form>
      </div>
    </section>
    <section class="panel" aria-labelledby="schedule-doctors-title">
      <div class="panel-head"><h2 id="schedule-doctors-title">Врачи</h2><span class="count" aria-label="Врачей">{{len .Doctors}}</span></div>
      <ul class="list">
        {{range .Doctors}}
        <li><a class="list-item" href="/schedule?doctor-id={{.ID}}&date={{$.Date}}"{{if eq $.DoctorID .ID}} aria-current="true"{{end}}>
          <span class="list-title">{{.FullName}}</span><span class="list-meta">{{.Specialty}}, кабинет {{.Cabinet}}</span>
        </a></li>
        {{end}}
      </ul>
    </section>
  </aside>
</div>
{{template "footer" .}}
{{end}}
`

const visitsTemplate = `
{{define "visits"}}
{{template "head" .}}
{{template "nav" .}}
<header class="page-head">
  <h1>Приёмы</h1>
  <p class="lead">Начало и завершение приёма: жалобы, диагноз и рекомендации пациенту.</p>
</header>
{{template "flash" .}}
<div class="workspace">
  <section class="panel" aria-labelledby="visits-title">
    <div class="panel-head"><h2 id="visits-title">Приёмы пациента</h2><span class="count" aria-label="Приёмов">{{len .Visits}}</span></div>
    <div class="panel-body">
      <form class="filters" method="get" action="/visits">
        <label>ID пациента <input name="patient-id" required value="{{.PatientID}}" autocomplete="off" spellcheck="false"></label>
        <div class="actions"><button class="secondary" type="submit">Показать</button></div>
      </form>
    </div>
    {{if .Visits}}
    <div class="table-wrap">
    <table>
      <thead>
        <tr><th scope="col">Статус</th><th scope="col">Жалобы</th><th scope="col">Диагноз</th><th scope="col">Рекомендации</th></tr>
      </thead>
      <tbody>
        {{range .Visits}}
        <tr>
          <td data-label="Статус"><span class="badge {{.Badge}}" title="{{.Status}}">{{status "visit" .Status}}</span><span class="id" title="ID приёма: {{.ID}}">{{.ID}}</span></td>
          <td data-label="Жалобы">{{.Complaints}}</td>
          <td data-label="Диагноз">{{if .Diagnosis}}{{.Diagnosis}}{{else}}<span class="subtle">Не указан</span>{{end}}</td>
          <td data-label="Рекомендации">{{if .Recommendations}}{{.Recommendations}}{{else}}<span class="subtle">Нет</span>{{end}}</td>
        </tr>
        {{end}}
      </tbody>
    </table>
    </div>
    {{else}}
    <div class="empty">{{template "icon-inbox"}}<p class="empty-title">Приёмов не найдено</p><p class="empty-hint">Проверьте ID пациента или начните приём по записи в форме «Начать приём».</p></div>
    {{end}}
  </section>
  <aside class="column">
    <section class="panel" aria-labelledby="start-visit-title">
      <div class="panel-head"><h2 id="start-visit-title">Начать приём</h2></div>
      <div class="panel-body">
        <form method="post" action="/visits/start">
          <label>Запись
            <select name="appointment-id" required>
              {{range .Appointments}}<option value="{{.ID}}">{{.Date}}, {{status "appointment" .Status}}</option>{{end}}
            </select>
          </label>
          <label>Жалобы <input name="complaints" required autocomplete="off" placeholder="Со слов пациента…"></label>
          <button class="stretch" type="submit">Начать приём</button>
        </form>
      </div>
    </section>
    <section class="panel" aria-labelledby="complete-visit-title">
      <div class="panel-head"><h2 id="complete-visit-title">Завершить приём</h2></div>
      <div class="panel-body">
        <form method="post" action="/visits/complete">
          <label>ID приёма <input name="visit-id" required autocomplete="off" spellcheck="false"></label>
          <label>Диагноз <input name="diagnosis" required autocomplete="off"></label>
          <label>Рекомендации <input name="recommendations" required autocomplete="off"></label>
          <button class="stretch" type="submit">Завершить приём</button>
        </form>
      </div>
    </section>
  </aside>
</div>
{{template "footer" .}}
{{end}}
`

const emergenciesTemplate = `
{{define "emergencies"}}
{{template "head" .}}
{{template "nav" .}}
<header class="page-head">
  <h1>Срочные записи</h1>
  <p class="lead">Срочная заявка занимает слот сразу, если он свободен. Если слот занят, пациенту с этой записью предлагается перенос.</p>
</header>
{{template "flash" .}}
<div class="workspace">
  <div class="column">
    <section class="panel" aria-labelledby="requests-title">
      <div class="panel-head"><h2 id="requests-title">Срочные заявки</h2><span class="count" aria-label="Заявок">{{len .EmergencyRequests}}</span></div>
      {{if .EmergencyRequests}}
      <div class="table-wrap">
      <table>
        <thead>
          <tr><th scope="col">Желаемое время</th><th scope="col">Пациент и причина</th><th scope="col">Врач</th><th scope="col">Статус</th></tr>
        </thead>
        <tbody>
          {{range .EmergencyRequests}}
          <tr>
            <td data-label="Желаемое время"><span class="primary-text nowrap">{{.RequestedDate}}</span><span class="subline nowrap">создана {{.CreatedAt}}</span><span class="id" title="ID заявки: {{.ID}}">{{.ID}}</span></td>
            <td data-label="Пациент и причина">
              <span class="primary-text">{{if .PatientName}}{{.PatientName}}{{else}}Пациент{{end}}</span>
              <span class="subline">{{.Reason}}</span>
            </td>
            <td data-label="Врач">
              <span class="primary-text"{{if .DoctorName}} title="{{.DoctorName}}"{{end}}>{{if .DoctorName}}{{shortName .DoctorName}}{{else}}Врач{{end}}</span>
              <span class="subline">{{.DoctorSpecialty}}</span>
            </td>
            <td data-label="Статус"><span class="badge {{.Badge}}" title="{{.Status}}">{{status "emergency" .Status}}</span></td>
          </tr>
          {{end}}
        </tbody>
      </table>
      </div>
      {{else}}
      <div class="empty">{{template "icon-inbox"}}<p class="empty-title">Срочных заявок нет</p><p class="empty-hint">Новая заявка создаётся в форме «Срочная запись».</p></div>
      {{end}}
    </section>

    <section class="panel" aria-labelledby="offers-title">
      <div class="panel-head"><h2 id="offers-title">Предложения переноса</h2><span class="count" aria-label="Предложений">{{len .RescheduleOffers}}</span></div>
      {{if .RescheduleOffers}}
      <div class="table-wrap">
      <table>
        <thead>
          <tr><th scope="col">Перенос</th><th scope="col">Пациент</th><th scope="col">Врач</th><th scope="col">Статус</th><th scope="col"><span class="visually-hidden">Решение</span></th></tr>
        </thead>
        <tbody>
          {{range .RescheduleOffers}}
          <tr>
            <td data-label="Перенос"><span class="primary-text nowrap">на {{.ProposedDate}}</span><span class="subline">вместо <span class="nowrap">{{.OldDate}}</span></span><span class="id" title="ID предложения: {{.ID}}">{{.ID}}</span></td>
            <td data-label="Пациент">
              <span class="primary-text">{{if .PatientName}}{{.PatientName}}{{else}}Пациент{{end}}</span>
              <span class="subline">{{.PatientEmail}}</span>
            </td>
            <td data-label="Врач">
              <span class="primary-text"{{if .DoctorName}} title="{{.DoctorName}}"{{end}}>{{if .DoctorName}}{{shortName .DoctorName}}{{else}}Врач{{end}}</span>
              <span class="subline">{{.DoctorSpecialty}}</span>
            </td>
            <td data-label="Статус"><span class="badge {{.Badge}}" title="{{.Status}}">{{status "offer" .Status}}</span></td>
            <td data-label="">
              {{if eq .Status "PENDING"}}
              <div class="row-actions">
                <form method="post" action="/emergencies/offers/accept">
                  <input type="hidden" name="id" value="{{.ID}}">
                  <button class="sm" type="submit">Принять</button>
                </form>
                <form method="post" action="/emergencies/offers/decline">
                  <input type="hidden" name="id" value="{{.ID}}">
                  <button class="danger sm" type="submit" data-confirm="Отклонить перенос? Заявке понадобится решение администратора.">Отклонить</button>
                </form>
              </div>
              {{end}}
            </td>
          </tr>
          {{end}}
        </tbody>
      </table>
      </div>
      {{else}}
      <div class="empty">{{template "icon-inbox"}}<p class="empty-title">Предложений переноса нет</p><p class="empty-hint">Они появляются, когда срочная заявка приходится на занятый слот.</p></div>
      {{end}}
    </section>
  </div>

  <aside class="column">
    <section class="panel" aria-labelledby="new-emergency-title">
      <div class="panel-head"><h2 id="new-emergency-title">Срочная запись</h2></div>
      <div class="panel-body">
        <form method="post" action="/emergencies/create">
          <label>Пациент
            <select name="patient-id" required>
              {{range .Patients}}<option value="{{.ID}}">{{.FullName}}, {{.Email}}</option>{{end}}
            </select>
          </label>
          <label>Врач
            <select name="doctor-id" required>
              {{range .DoctorOptions}}<option value="{{.ID}}" {{if eq $.DoctorID .ID}}selected{{end}}>{{.FullName}}, {{.Specialty}}, каб. {{.Cabinet}}</option>{{end}}
            </select>
          </label>
          <label>Желаемое время <input name="requested-date" type="datetime-local" required value="{{.DateTime}}"></label>
          <label>Причина <input name="reason" required autocomplete="off" placeholder="Острая боль, травма, экстренный осмотр…"></label>
          <button class="stretch" type="submit">Создать срочную заявку</button>
        </form>
      </div>
    </section>
    <section class="panel" aria-labelledby="slot-rules-title">
      <div class="panel-head"><h2 id="slot-rules-title">Как обрабатывается заявка</h2></div>
      <ul class="list">
        <li class="list-item"><span class="list-title">Слот занят</span><span class="list-meta">Например, Павлова Е. С., завтра в 09:00. Пациенту с этой записью уходит предложение переноса.</span></li>
        <li class="list-item"><span class="list-title">Слот свободен</span><span class="list-meta">Срочный пациент сразу получает запись.</span></li>
      </ul>
    </section>
  </aside>
</div>
{{template "footer" .}}
{{end}}
`
