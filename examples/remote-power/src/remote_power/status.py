"""The read-only status page: which sites go dark first, and where the generators are."""

from html import escape
from importlib.resources import files

from remote_power.console import Console, State, kind
from remote_power.fleet import AT_RISK_HOURS, GENERATORS, Fleet, Site
from remote_power.model import Settings

# The runway axis runs to the longest fuel load, so a dispatch fits on it.
AXIS_HOURS = 24
TICKS = range(0, AXIS_HOURS + 1, 4)


def state(s: Site) -> tuple[str, str]:
    """The CSS class and the label of a site."""
    if s.dispatched_run_hours is not None:
        return "sent", "Generator sent"
    if s.mains_on:
        return "mains", "Mains on"
    if s.generator_running:
        return "generator", "On generator"
    return ("risk", "At risk") if s.at_risk else ("battery", "On battery")


def ago(seconds: float) -> str:
    minutes = int(seconds // 60)
    return "just now" if minutes < 1 else f"{minutes} min ago"


def plural(n: int, one: str, many: str) -> str:
    return f"{n} {one if n == 1 else many}"


def pct(hours: float) -> str:
    return f"{min(hours, AXIS_HOURS) / AXIS_HOURS * 100:.2f}%"


def finding(fleet: Fleet) -> str:
    at_risk = fleet.at_risk()
    free = plural(fleet.generators, "generator is", "generators are")
    if not at_risk:
        return f"No site goes dark within {AT_RISK_HOURS:.0f} hours. {free} free."
    first = at_risk[0]
    return (
        f"<strong>{escape(first.name)} ({escape(first.id)}) goes dark in "
        f"{first.hours_left:.1f} h.</strong> "
        f"{plural(len(at_risk), 'site is', 'sites are')} at risk and {free} free."
    )


def kpis(fleet: Fleet) -> str:
    at_risk = fleet.at_risk()
    on_battery = [s for s in fleet.sites() if s.on_battery]
    people = sum(s.people_served for s in at_risk)
    if at_risk:
        nxt = f"{at_risk[0].hours_left:.1f}<small> h</small>"
        nxt_note = escape(at_risk[0].name)
    else:
        nxt, nxt_note = '<span class="dash">-</span>', "no site at risk"
    cells = [
        ("lead", "Sites at risk", str(len(at_risk)), f"of {len(on_battery)} on battery"),
        ("", "Generators free", str(fleet.generators), f"of {GENERATORS}"),
        ("", "Next site dark", nxt, nxt_note),
        ("", "People on sites at risk", f"{people:,}", "served by those sites"),
    ]
    return "\n".join(
        f'<div class="kpi {css}"><dt>{label}</dt><dd class="num">{value}</dd>'
        f'<dd class="note">{note}</dd></div>'
        for css, label, value, note in cells
    )


def runway_row(s: Site) -> str:
    css, _ = state(s)
    meta = [escape(s.id), f"{s.people_served:,} people"]
    tag = "<em>Emergency services</em>" if s.emergency_services else ""
    fuel = ""
    value = f"{s.hours_left:.1f} h"
    if s.dispatched_run_hours is not None:
        width = min(s.dispatched_run_hours, AXIS_HOURS - s.hours_left)
        fuel = f'<i class="fuel" style="left:{pct(s.hours_left)};width:{pct(width)}"></i>'
        value = f"{s.hours_left:.1f} h<small>+{s.dispatched_run_hours} h fuel</small>"
    return (
        f'<li class="{css}"><div class="site"><b>{escape(s.name)}{tag}</b>'
        f"<span>{' · '.join(meta)}</span></div>"
        f'<div class="track"><i class="charge" style="width:{pct(s.hours_left)}"></i>{fuel}</div>'
        f'<div class="hours num">{value}</div></li>'
    )


def runway(fleet: Fleet) -> str:
    sites = sorted((s for s in fleet.sites() if s.on_battery), key=lambda s: s.hours_left)
    if not sites:
        return '<p class="empty">No site is on battery.</p>'
    ticks = "".join(f'<span style="left:{pct(h)}">{h} h</span>' for h in TICKS)
    rows = "\n".join(runway_row(s) for s in sites)
    return (
        f'<div class="axis num" aria-hidden="true"><span></span><div class="ticks">{ticks}</div>'
        "<span></span></div>"
        f'<ol class="runway" style="--line:{pct(AT_RISK_HOURS)}">{rows}</ol>'
    )


def generators(fleet: Fleet, now: float) -> str:
    sent = sorted(
        (s for s in fleet.sites() if s.dispatched_at is not None),
        key=lambda s: s.dispatched_at or 0,
    )
    rows = []
    for n in range(GENERATORS):
        if n < len(sent):
            s = sent[n]
            rows.append(
                f'<li><b>Generator {n + 1}</b><span class="pill sent">Sent</span>'
                f"<p>To {escape(s.name)} ({escape(s.id)}) with {s.dispatched_run_hours} h of fuel, "
                f"{ago(now - (s.dispatched_at or now))}.</p></li>"
            )
        else:
            rows.append(
                f'<li><b>Generator {n + 1}</b><span class="pill free">Free</span>'
                "<p>At the depot with a crew on standby.</p></li>"
            )
    return "\n".join(rows)


def table_row(s: Site) -> str:
    css, label = state(s)
    hours = f"{s.hours_left:.1f} h" if s.on_battery else '<span class="dash">-</span>'
    if s.dispatched_run_hours is not None:
        label = f"{label}, {s.dispatched_run_hours} h fuel"
    critical = "Yes" if s.emergency_services else '<span class="dash">-</span>'
    return (
        f'<tr class="{css}"><td><b>{escape(s.name)}</b><span class="mono">{escape(s.id)}</span></td>'
        f'<td><span class="pill {css}">{escape(label)}</span></td>'
        f'<td class="num">{hours}</td><td class="num">{s.battery_percent:.0f}%</td>'
        f'<td class="num">{s.load_kw:.1f} kW</td><td class="num">{s.people_served:,}</td>'
        f"<td>{critical}</td></tr>"
    )


def model_note(model: Settings | None, now: float) -> tuple[bool, str]:
    """Whether a model run may start, and the line under the controls."""
    if model is None:
        return False, "To run with the model, sign in with <code>make demo-model</code>."
    left = model.minutes_left(now)
    if left == 0:
        return False, "The model sign-in has expired. Run <code>make demo-model</code> again."
    return True, (
        f"{escape(model.model)} in Microsoft Foundry, signed in for {left} min. "
        "Each model run spends tokens."
    )


def console_panel(
    console: Console, inbox_url: str, back: str, model: Settings | None = None, now: float = 0
) -> str:
    """The agent's controls and a terminal with what it prints."""
    busy = " disabled" if console.busy else ""
    ready, note = model_note(model, now)
    model_off = "" if ready and not console.busy else " disabled"
    lines = "\n".join(
        f'<li class="{kind(line.text)}">{escape(line.text) or "&nbsp;"}</li>'
        for line in console.lines
    )
    if not lines:
        lines = '<li class="cmd">$ <span class="cursor"></span></li>'
    if console.state is State.HELD and inbox_url:
        foot = (
            f'Waiting for the duty manager. <a href="{escape(inbox_url)}/requests/'
            f'{escape(console.ref)}">Review it in the inbox &rarr;</a>'
        )
    else:
        foot = {
            State.IDLE: "Press Run the agent to start.",
            State.RUNNING: "The agent is working.",
            State.HELD: "Waiting for the duty manager.",
            State.DONE: "The run has finished.",
            State.FAILED: "The run stopped with an error.",
        }[console.state]
    status_link = (
        '<a class="out" href="/">Status page</a>'
        if back == "/agent"
        else ('<a class="out" href="/agent" target="_blank">Open on its own &rarr;</a>')
    )
    return f"""<aside class="console" aria-label="Agent">
<header><h2>Agent</h2><span class="state {console.state.name.lower()}">{console.state.value}</span>{status_link}</header>
<div class="controls">
<form method="post" action="/demo/run?back={back}"><button class="btn invert"{busy}>Run the agent</button></form>
<form method="post" action="/demo/model?back={back}"><button class="btn model"{model_off}>Run with the model</button></form>
<form method="post" action="/demo/denied?back={back}"><button class="btn dark"{busy}>Try a denied call</button></form>
<form method="post" action="/demo/reset?back={back}"><button class="btn dark">Reset the storm</button></form>
<p class="model-note">{note}</p>
</div>
<div class="term"><div class="scroll"><ol>
{lines}
</ol></div><p class="term-foot">{foot}</p></div>
</aside>"""


def console_page(
    console: Console, inbox_url: str = "", model: Settings | None = None, now: float = 0
) -> str:
    """The terminal alone, for a narrow window beside the inbox."""
    return f"""<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="refresh" content="1">
<title>Agent - Remote site power</title>
<link rel="stylesheet" href="/static/status.css">
</head>
<body class="console-only">
{console_panel(console, inbox_url, "/agent", model, now)}
</body>
</html>
"""


def page(
    fleet: Fleet,
    now: float,
    inbox_url: str = "",
    console: Console | None = None,
    model: Settings | None = None,
) -> str:
    """The status page. Sites at risk come first."""
    order = {"risk": 0, "sent": 1, "battery": 2, "generator": 3, "mains": 4}
    sites = sorted(fleet.sites(), key=lambda s: (order[state(s)[0]], s.hours_left))
    action = (
        f'<a class="btn primary" href="{escape(inbox_url)}">Open approval inbox</a>'
        if inbox_url
        else ""
    )
    off_battery = sum(1 for s in fleet.sites() if not s.on_battery)
    template = (files("remote_power") / "status.html").read_text()
    for key, value in {
        "action": action,
        "finding": finding(fleet),
        "kpis": kpis(fleet),
        "runway": runway(fleet),
        "off_battery": plural(off_battery, "site", "sites"),
        "generators": generators(fleet, now),
        "rows": "\n".join(table_row(s) for s in sites),
        "count": str(len(sites)),
        "console": console_panel(console, inbox_url, "/", model, now) if console else "",
        "body_class": "with-console" if console else "",
        "refresh": "1" if console and console.busy else "2",
    }.items():
        template = template.replace("{{" + key + "}}", value)
    return template
