"""The MCP server of the example, and a read-only status page.

It does not authenticate: the gateway and the gate stand in front of it.
"""

import os
import time
from collections.abc import Callable
from importlib.resources import files
from typing import Any, Literal

import uvicorn
from mcp.server import MCPServer
from mcp.server.mcpserver.exceptions import ToolError
from mcp.server.transport_security import TransportSecuritySettings
from starlette.applications import Starlette
from starlette.requests import Request
from starlette.responses import HTMLResponse, RedirectResponse, Response

from remote_power import agent
from remote_power.console import Console
from remote_power.fleet import Fleet, FleetError
from remote_power.model import Settings
from remote_power.status import console_page, page

PORT = 8080
STATIC = {
    "geist.woff2": "font/woff2",
    "geist-mono.woff2": "font/woff2",
    "status.css": "text/css",
}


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

    # The approval inbox, linked from the status page when it is set.
    inbox_url = os.environ.get("REMOTE_POWER_INBOX_URL", "")

    # Demo controls run the agent from the page. Off unless the deployment turns them on.
    console = Console(fleet) if os.environ.get("REMOTE_POWER_DEMO_CONTROLS") == "1" else None

    @mcp.custom_route("/", methods=["GET"])
    async def status(_: Request) -> Response:
        return HTMLResponse(page(fleet, time.time(), inbox_url, console, model()))

    @mcp.custom_route("/agent", methods=["GET"])
    async def terminal(_: Request) -> Response:
        if console is None:
            return not_found()
        return HTMLResponse(console_page(console, inbox_url, model(), time.time()))

    @mcp.custom_route("/demo/{action}", methods=["POST"])
    async def demo(request: Request) -> Response:
        action = request.path_params["action"]
        if console is None or action not in ("run", "model", "denied", "reset"):
            return not_found()
        settings = model()
        if action == "model":
            if settings is not None and settings.minutes_left() > 0:
                console.start(model_job(settings), "remote-power-agent --foundry")
        elif action == "run":
            console.start(agent.scripted, "remote-power-agent")
        elif action == "denied":
            console.start(agent.denied, "remote-power-agent --try-denied")
        else:
            console.reset()
        back = request.query_params.get("back", "/")
        return RedirectResponse(back if back in ("/", "/agent") else "/", status_code=303)

    @mcp.custom_route("/static/{name}", methods=["GET"])
    async def asset(request: Request) -> Response:
        name = request.path_params["name"]
        if name not in STATIC:
            return not_found()
        return Response(
            (files("remote_power") / "static" / name).read_bytes(),
            media_type=STATIC[name],
            headers={
                "Cache-Control": "no-cache" if name.endswith(".css") else "public, max-age=86400"
            },
        )

    @mcp.custom_route("/healthz", methods=["GET"])
    async def healthz(_: Request) -> Response:
        return Response("ok\n", media_type="text/plain")

    # The host check protects servers on a workstation. This one is in a
    # cluster, where the gateway calls it by its service name.
    security = TransportSecuritySettings(enable_dns_rebinding_protection=False)
    return mcp.streamable_http_app(transport_security=security)


def model() -> Settings | None:
    """The model settings that `make demo-model` mounted, if any."""
    return Settings.from_dir()


def model_job(settings: Settings) -> agent.Job:
    async def job(client: Any, tools: Any, say: Callable[[str], None]) -> int:
        # The Azure packages load only here, when a model run starts.
        from remote_power.foundry import ask

        return await ask(client, tools, agent.TASK, say, settings)

    return job


def not_found() -> Response:
    return Response("not found\n", status_code=404, media_type="text/plain")


def main() -> None:
    uvicorn.run(build(Fleet.load()), host="0.0.0.0", port=PORT)


if __name__ == "__main__":
    main()
