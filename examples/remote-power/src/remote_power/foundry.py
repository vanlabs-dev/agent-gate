"""The agent with a model in Microsoft Foundry.

The model chooses each tool call. Every call goes through the gateway, and a
call the gate holds waits in code for the approver: see gated.py.

Settings, from the environment:

    FOUNDRY_PROJECT_ENDPOINT  the Foundry project endpoint
    FOUNDRY_MODEL             the model deployment name
    FOUNDRY_PRICE_IN          US$ per million input tokens, for the cost line
    FOUNDRY_PRICE_OUT         US$ per million output tokens

Sign in with `az login`. No key is stored.
"""

import os
from typing import Any

from agent_framework import Agent, FunctionTool
from agent_framework.foundry import FoundryChatClient
from azure.identity.aio import AzureCliCredential
from mcp import Client

from remote_power.gated import GatedTools, Status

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


def cost(usage: dict[str, Any]) -> str:
    tokens_in = usage.get("input_token_count") or 0
    tokens_out = usage.get("output_token_count") or 0
    line = f"tokens: {tokens_in:,} in, {tokens_out:,} out"
    price_in, price_out = os.environ.get("FOUNDRY_PRICE_IN"), os.environ.get("FOUNDRY_PRICE_OUT")
    if price_in and price_out:
        usd = (tokens_in * float(price_in) + tokens_out * float(price_out)) / 1_000_000
        line += f", about US${usd:.4f} at list price"
    return line


async def ask(client: Client, tools: GatedTools, task: str) -> int:
    listed = await client.list_tools()
    functions = [
        gate_tool(tools, t.name, t.description or "", t.input_schema) for t in listed.tools
    ]
    async with AzureCliCredential() as credential:
        chat = FoundryChatClient(
            project_endpoint=os.environ["FOUNDRY_PROJECT_ENDPOINT"],
            model=os.environ["FOUNDRY_MODEL"],
            credential=credential,
            function_invocation_configuration={"max_function_calls": MAX_FUNCTION_CALLS},
        )
        agent = Agent(chat, INSTRUCTIONS, name="remote-power", tools=functions)
        print(f"Task: {task}")
        response = await agent.run(task)
    print()
    print(response.text)
    print()
    print(cost(dict(response.usage_details or {})))
    return 0
