"""The example agent: find the site that needs a generator, and ask to send one.

remote-power-agent            scripted, no model and no internet
remote-power-agent --foundry  a model in Microsoft Foundry picks the calls
"""

import argparse
import asyncio
import json
import os
import sys

import httpx2
from mcp import Client
from mcp.client.streamable_http import streamable_http_client

from remote_power.gated import GatedTools, Status, token

GATEWAY = "http://127.0.0.1:8080/mcp"
RUN_HOURS = 12


async def scripted(tools: GatedTools) -> int:
    """Send one generator: sites with emergency services first, then shortest battery."""
    answer = await tools.call("list_sites_at_risk", {})
    if answer.status is not Status.OK:
        return 1
    sites = json.loads(answer.text)["sites"]
    if not sites:
        print("No site is at risk.")
        return 0
    for s in sites:
        mark = "  emergency services" if s["emergency_services"] else ""
        print(
            f"   {s['site_id']} {s['name']:<14}{s['battery_hours_left']:>5} h"
            f"{s['people_served']:>7,} people{mark}"
        )
    pick = min(sites, key=lambda s: (not s["emergency_services"], s["battery_hours_left"]))
    print(f"Choice: {pick['site_id']} {pick['name']}")
    sent = await tools.call(
        "dispatch_generator", {"site_id": pick["site_id"], "run_hours": RUN_HOURS}
    )
    return 0 if sent.status is Status.OK else 1


CONNECT_TRIES = 5


async def run(args: argparse.Namespace) -> int:
    # A few seconds after `make demo-reset` the gateway can still route to the
    # old server pod, so the first connection may fail.
    for attempt in range(1, CONNECT_TRIES + 1):
        try:
            return await session(args)
        except* Exception as group:
            if not connect_failed(group) or attempt == CONNECT_TRIES:
                raise
            print("   the gateway is not ready, trying again in 2 s")
            await asyncio.sleep(2)
    return 1


def connect_failed(group: BaseExceptionGroup) -> bool:
    """True when the session never opened, so no tool call was made."""
    return all(isinstance(e, ConnectionNotOpen) for e in group.exceptions)


class ConnectionNotOpen(Exception):
    """The MCP session did not open."""


async def session(args: argparse.Namespace) -> int:
    async with httpx2.AsyncClient(timeout=httpx2.Timeout(30, read=60)) as http:
        http.headers["Authorization"] = f"Bearer {await token(http)}"
        url = os.environ.get("REMOTE_POWER_GATEWAY", GATEWAY)
        opened = False
        try:
            async with Client(streamable_http_client(url, http_client=http)) as client:
                opened = True
                tools = GatedTools(client)
                if args.try_denied:
                    await tools.call("disconnect_site_load", {"site_id": "RS-07"})
                    return 0
                if args.foundry:
                    from remote_power.foundry import ask

                    return await ask(client, tools, args.task)
                return await scripted(tools)
        except Exception as e:
            if opened:
                raise
            raise ConnectionNotOpen(str(e)) from e


def main() -> None:
    sys.stdout.reconfigure(line_buffering=True)
    parser = argparse.ArgumentParser(prog="remote-power-agent", description=__doc__)
    parser.add_argument("--foundry", action="store_true", help="use a model in Microsoft Foundry")
    parser.add_argument(
        "--try-denied", action="store_true", help="make one call that policy denies"
    )
    parser.add_argument(
        "--task",
        default="A storm cut the mains at several sites. Send a generator where it matters most.",
        help="the task for the model",
    )
    sys.exit(asyncio.run(run(parser.parse_args())))


if __name__ == "__main__":
    main()
