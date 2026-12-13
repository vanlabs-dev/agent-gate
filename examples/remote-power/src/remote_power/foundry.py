"""The agent with a model in Microsoft Foundry.

The model chooses each tool call. Every call goes through the gateway, and a
call the gate holds waits in code for the approver: see gated.py.

Settings, from the environment:

    FOUNDRY_PROJECT_ENDPOINT  the Foundry project endpoint
    FOUNDRY_MODEL             the model deployment name
    FOUNDRY_PRICE_IN          US$ per million input tokens, for the cost line
    FOUNDRY_PRICE_OUT         US$ per million output tokens

Sign in with `az login`. No key is stored.

The status page runs this agent in the cluster, where there is no Azure CLI.
There it reads the same settings from files in a mounted Secret, with an access
token that `make demo-model` gets from the Azure CLI. The token expires within
about an hour.
"""

import time
from collections.abc import Callable
from typing import Any, Self

from agent_framework import Agent, FunctionTool
from agent_framework.foundry import FoundryChatClient
from azure.core.credentials import AccessToken, AccessTokenInfo
from azure.identity.aio import AzureCliCredential
from mcp import Client

from remote_power.gated import GatedTools, Status
from remote_power.model import SCOPE, Settings

INSTRUCTIONS = """\
You help the duty manager of a fleet of remote sites during a power outage.
Use only the tools. Never invent a site id, a number or a result.
Send at most one generator per task. A site that serves emergency services
comes before a larger site that does not, unless it has far more battery left.
Act. Do not ask the user to confirm: the duty manager approves each dispatch
in the gate, and dispatch_generator waits for that decision.
Choose run_hours from the battery left and the length of the outage. Use 12
when you do not know.
If a tool call is refused, do not try another way to do the same thing.
Say so, and stop.
End with two or three sentences: what you did, why, and what is still at risk.
"""

MAX_FUNCTION_CALLS = 6


def gate_tool(tools: GatedTools, name: str, description: str, schema: dict[str, Any]):
    async def invoke(**arguments: Any) -> str:
        answer = await tools.call(name, arguments)
        if answer.status is Status.OK:
            return answer.text
        return f"refused: {answer.text}"

    return FunctionTool(name=name, description=description, input_model=schema, func=invoke)


class GivenToken:
    """An async credential that holds one access token for the Foundry scope."""

    def __init__(self, token: str, expires_on: int) -> None:
        self._token = AccessToken(token, expires_on)

    def _check(self, scopes: tuple[str, ...]) -> None:
        if scopes != (SCOPE,):
            raise ValueError(f"the token is for {SCOPE}, not {' '.join(scopes)}")
        if self._token.expires_on <= time.time():
            raise ValueError("the model sign-in has expired: run make demo-model")

    async def get_token(self, *scopes: str, **_: Any) -> AccessToken:
        self._check(scopes)
        return self._token

    async def get_token_info(self, *scopes: str, options: Any = None) -> AccessTokenInfo:
        self._check(scopes)
        return AccessTokenInfo(self._token.token, self._token.expires_on)

    async def close(self) -> None:
        pass

    async def __aenter__(self) -> Self:
        return self

    async def __aexit__(self, *_: object) -> None:
        pass


def cost(usage: dict[str, Any], settings: Settings | None = None) -> str:
    tokens_in = usage.get("input_token_count") or 0
    tokens_out = usage.get("output_token_count") or 0
    line = f"tokens: {tokens_in:,} in, {tokens_out:,} out"
    settings = settings or Settings.from_env()
    if settings.price_in and settings.price_out:
        usd = (
            tokens_in * float(settings.price_in) + tokens_out * float(settings.price_out)
        ) / 1_000_000
        line += f", about US${usd:.4f} at list price"
    return line


async def ask(
    client: Client,
    tools: GatedTools,
    task: str,
    say: Callable[[str], None] = print,
    settings: Settings | None = None,
) -> int:
    """Run the task with the model. Without settings, use the environment and `az login`."""
    listed = await client.list_tools()
    functions = [
        gate_tool(tools, t.name, t.description or "", t.input_schema) for t in listed.tools
    ]
    if settings is None:
        settings = Settings.from_env()
        credential: Any = AzureCliCredential()
    else:
        credential = GivenToken(settings.token, settings.expires_on)
    async with credential:
        chat = FoundryChatClient(
            project_endpoint=settings.endpoint,
            model=settings.model,
            credential=credential,
            function_invocation_configuration={"max_function_calls": MAX_FUNCTION_CALLS},
        )
        agent = Agent(chat, INSTRUCTIONS, name="remote-power", tools=functions)
        say(f"Task: {task}")
        say(f"Model: {settings.model} in Microsoft Foundry")
        response = await agent.run(task)
    say("")
    say(response.text)
    say("")
    say(cost(dict(response.usage_details or {}), settings))
    return 0
