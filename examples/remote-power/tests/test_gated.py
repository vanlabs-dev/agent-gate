import asyncio
from typing import Any

from mcp.types import CallToolResult, TextContent

from remote_power.gated import Answer, GatedTools, Status


def result(text: str, error: bool = False) -> CallToolResult:
    return CallToolResult(content=[TextContent(type="text", text=text)], is_error=error)


class FakeTools:
    """Answers each call with the next result, and records the calls."""

    def __init__(self, *results: CallToolResult) -> None:
        self.results = list(results)
        self.calls: list[tuple[str, dict[str, Any] | None]] = []

    async def call_tool(self, name: str, arguments: dict[str, Any] | None = None) -> Any:
        self.calls.append((name, arguments))
        return self.results.pop(0)


async def no_sleep(_: float) -> None:
    return None


def call(tools: FakeTools) -> Answer:
    gated = GatedTools(tools, say=lambda _: None, sleep=no_sleep)
    return asyncio.run(gated.call("dispatch_generator", {"site_id": "RS-03", "run_hours": 12}))


def held(ref: str) -> CallToolResult:
    return result(f"approval required: ref={ref}", error=True)


def test_ok_passes_through() -> None:
    assert call(FakeTools(result("done"))) == Answer(Status.OK, "done")


def test_deny_is_refused() -> None:
    answer = call(FakeTools(result("an agent may not disconnect a site", error=True)))
    assert answer.status is Status.REFUSED


def test_held_call_is_replayed_unchanged_until_it_passes() -> None:
    tools = FakeTools(held("apr_a"), held("apr_a"), held("apr_a"), result("dispatched"))
    assert call(tools) == Answer(Status.OK, "dispatched")
    assert len(tools.calls) == 4
    assert all(c == tools.calls[0] for c in tools.calls)


def test_new_reference_means_the_first_was_closed() -> None:
    answer = call(FakeTools(held("apr_a"), held("apr_b")))
    assert answer.status is Status.REFUSED
    assert "rejected" in answer.text


def test_connect_failed_only_for_unopened_sessions() -> None:
    from remote_power.agent import ConnectionNotOpen, connect_failed

    assert connect_failed(ExceptionGroup("x", [ConnectionNotOpen("no")]))
    assert not connect_failed(ExceptionGroup("x", [ConnectionNotOpen("no"), ValueError("v")]))
