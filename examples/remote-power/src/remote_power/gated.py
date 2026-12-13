"""Tool calls through agent-gate.

The gate answers a call that needs approval with an error that holds a
reference. The approval binds to the exact call, so this module stores the call
and repeats it. It never asks the model for the call again.
"""

import asyncio
import os
from collections.abc import Awaitable, Callable
from dataclasses import dataclass
from enum import Enum
from typing import Any, Protocol

import httpx2
from mcp.types import TextContent

APPROVAL_REQUIRED = "approval required: ref="
POLL_SECONDS = 5.0


class Tools(Protocol):
    """The part of mcp.Client that this module uses."""

    async def call_tool(self, name: str, arguments: dict[str, Any] | None = None) -> Any: ...


class Status(Enum):
    OK = "ok"
    HELD = "held"
    REFUSED = "refused"


@dataclass(frozen=True)
class Answer:
    status: Status
    text: str
    ref: str = ""


def short(text: str, limit: int = 100) -> str:
    """The first line of text, cut to limit characters."""
    line = text.strip().splitlines()[0] if text.strip() else ""
    if len(line) > limit:
        return line[: limit - 3] + "..."
    return line if len(text.strip().splitlines()) <= 1 else line + " ..."


class GatedTools:
    def __init__(
        self,
        tools: Tools,
        say: Callable[[str], None] = print,
        poll_seconds: float = POLL_SECONDS,
        sleep: Callable[[float], Awaitable[None]] = asyncio.sleep,
    ) -> None:
        self._tools = tools
        self._say = say
        self._poll_seconds = poll_seconds
        self._sleep = sleep

    async def once(self, name: str, arguments: dict[str, Any]) -> Answer:
        result = await self._tools.call_tool(name, arguments)
        text = "".join(c.text for c in result.content if isinstance(c, TextContent))
        if not result.is_error:
            return Answer(Status.OK, text)
        _, found, ref = text.partition(APPROVAL_REQUIRED)
        if found:
            return Answer(Status.HELD, text, ref.strip())
        return Answer(Status.REFUSED, text)

    async def call(self, name: str, arguments: dict[str, Any]) -> Answer:
        """Call a tool. When the gate holds the call, wait for the decision."""
        shown = ", ".join(f"{k}={v}" for k, v in arguments.items())
        self._say(f"-> {name}({shown})")
        first = await self.once(name, arguments)
        if first.status is not Status.HELD:
            self._say(f"   {first.status.value}: {short(first.text)}")
            return first
        self._say(f"   held for approval: {first.ref}")
        while True:
            await self._sleep(self._poll_seconds)
            answer = await self.once(name, arguments)
            if answer.status is Status.HELD and answer.ref == first.ref:
                continue
            if answer.status is Status.HELD:
                # The gate opened a new request, so the first one is closed.
                answer = Answer(Status.REFUSED, "the approver rejected the call, or it expired")
            self._say(f"   {answer.status.value}: {short(answer.text)}")
            return answer


async def token(http: httpx2.AsyncClient) -> str:
    """A client-credentials token. The defaults are the test values of deploy/dex.yaml."""
    response = await http.post(
        os.environ.get("REMOTE_POWER_TOKEN_URL", "http://127.0.0.1:5556/dex/token"),
        data={
            "grant_type": "client_credentials",
            "scope": "openid audience:server:client_id:agent-gate",
        },
        auth=(
            os.environ.get("REMOTE_POWER_CLIENT_ID", "power-agent"),
            os.environ.get("REMOTE_POWER_CLIENT_SECRET", "demo-power-agent"),
        ),
    )
    response.raise_for_status()
    return response.json()["access_token"]
