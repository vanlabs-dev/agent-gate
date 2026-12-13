"""The MCP server of the example, and a read-only status page.

It does not authenticate: the gateway and the gate stand in front of it.
"""

from html import escape
from importlib.resources import files
from typing import Any, Literal

import uvicorn
from mcp.server import MCPServer
from mcp.server.mcpserver.exceptions import ToolError
from mcp.server.transport_security import TransportSecuritySettings
from starlette.applications import Starlette
from starlette.requests import Request
from starlette.responses import HTMLResponse, Response

from remote_power.fleet import Fleet, FleetError, Site

PORT = 8080


def build(fleet: Fleet) -> Starlette:
    mcp = MCPServer("remote-power")

    @mcp.tool()
    def list_sites_at_risk() -> dict[str, Any]:
        """List the sites on battery that go dark within 8 hours, shortest battery first,
        and the number of generators available."""
        return {
            "generators_available": fleet.generators,
            "sites": [s.summary() for s in fleet.at_risk()],
        }

    @mcp.tool()
    def get_site_power(site_id: str) -> dict[str, Any]:
        """Read the power state of one site."""
        try:
            return fleet.site(site_id).summary()
        except FleetError as e:
            raise ToolError(str(e)) from e

    # No free-text argument: an approval binds to the exact arguments.
    @mcp.tool()
    def dispatch_generator(site_id: str, run_hours: Literal[8, 12, 24]) -> str:
        """Send a generator and a crew to one site, with fuel for run_hours."""
        try:
            s = fleet.dispatch(site_id, run_hours)
        except FleetError as e:
            raise ToolError(str(e)) from e
        return f"generator dispatched to {s.id} {s.name} with fuel for {run_hours} hours"

    @mcp.tool()
    def disconnect_site_load(site_id: str) -> str:
        """Disconnect the equipment at one site to save its battery. The site goes off air."""
        # Policy denies this tool. The upstream refuses as well, so a policy
        # mistake has no effect.
        raise ToolError("not implemented")

    @mcp.custom_route("/", methods=["GET"])
    async def status(_: Request) -> Response:
        return HTMLResponse(page(fleet))

    @mcp.custom_route("/healthz", methods=["GET"])
    async def healthz(_: Request) -> Response:
        return Response("ok\n", media_type="text/plain")

    # The host check protects servers on a workstation. This one is in a
    # cluster, where the gateway calls it by its service name.
    security = TransportSecuritySettings(enable_dns_rebinding_protection=False)
    return mcp.streamable_http_app(transport_security=security)


def state(s: Site) -> tuple[str, str]:
    """The CSS class and the label of a site."""
    if s.dispatched_run_hours is not None:
        return "sent", f"Generator sent, {s.dispatched_run_hours} h fuel"
    if s.mains_on:
        return "ok", "Mains on"
    if s.generator_running:
        return "ok", "On generator"
    return ("risk", "On battery, at risk") if s.at_risk else ("battery", "On battery")


def row(s: Site) -> str:
    css, label = state(s)
    hours = f"{s.hours_left:.1f} h" if s.on_battery else ""
    critical = "Yes" if s.emergency_services else ""
    return (
        f'<tr class="{css}"><td>{escape(s.id)}</td><td>{escape(s.name)}</td>'
        f'<td><span class="state">{escape(label)}</span></td>'
        f'<td class="n">{hours}</td><td class="n">{s.battery_percent:.0f}%</td>'
        f'<td class="n">{s.people_served:,}</td><td>{critical}</td></tr>'
    )


def page(fleet: Fleet) -> str:
    """The status page. Sites at risk come first."""
    order = {"risk": 0, "sent": 1, "battery": 2, "ok": 3}
    sites = sorted(fleet.sites(), key=lambda s: (order[state(s)[0]], s.hours_left))
    template = (files("remote_power") / "status.html").read_text()
    return (
        template.replace("{{rows}}", "\n".join(row(s) for s in sites))
        .replace("{{at_risk}}", str(len(fleet.at_risk())))
        .replace("{{generators}}", str(fleet.generators))
    )


def main() -> None:
    uvicorn.run(build(Fleet.load()), host="0.0.0.0", port=PORT)


if __name__ == "__main__":
    main()
