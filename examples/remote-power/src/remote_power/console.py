"""Demo controls: run the agent from the status page and show what it prints.

The agent runs inside the server, but it makes every call through the gateway
with its own token, the same as from a terminal. Turn the controls on with
REMOTE_POWER_DEMO_CONTROLS=1. They have no sign-in, so they are for a local demo.
"""

import asyncio
import time
from collections import deque
from collections.abc import Callable
from dataclasses import dataclass
from enum import Enum

from remote_power import agent
from remote_power.fleet import Fleet
from remote_power.gated import APPROVAL_REQUIRED

HELD = "   held for approval: "
LINES = 40


class State(Enum):
    IDLE = "Idle"
    RUNNING = "Running"
    HELD = "Waiting for approval"
    DONE = "Finished"
    FAILED = "Stopped with an error"


@dataclass(frozen=True)
class Line:
    at: float
    text: str


class Console:
    def __init__(self, fleet: Fleet, clock: Callable[[], float] = time.time) -> None:
        self.fleet = fleet
        self.clock = clock
        self.lines: deque[Line] = deque(maxlen=LINES)
        self.state = State.IDLE
        self.ref = ""
        self._task: asyncio.Task[None] | None = None

    @property
    def busy(self) -> bool:
        return self.state in (State.RUNNING, State.HELD)

    def say(self, text: str) -> None:
        """Take one line of agent output, and follow the hold and its end."""
        for part in text.splitlines() or [""]:
            self.lines.append(Line(self.clock(), part))
            if part.startswith(HELD):
                self.state, self.ref = State.HELD, part.removeprefix(HELD).strip()
            elif self.state is State.HELD and part.startswith("   "):
                self.state, self.ref = State.RUNNING, ""

    def start(self, job: agent.Job, title: str) -> bool:
        """Start a run. Returns False while another run is busy."""
        if self.busy:
            return False
        self.lines.clear()
        self.state, self.ref = State.RUNNING, ""
        self.say(f"$ {title}")
        self._task = asyncio.get_running_loop().create_task(self._run(job))
        return True

    async def _run(self, job: agent.Job) -> None:
        try:
            code = await agent.run(job, say=self.say)
        except Exception as e:  # noqa: BLE001 - the top of a background task
            # Nothing awaits this task, so the failure goes to the terminal on the page.
            for leaf in leaves(e):
                self.say(f"   error: {leaf}")
            self.state = State.FAILED
            return
        self.say(f"$ exit {code}")
        self.state = State.DONE

    def reset(self) -> None:
        """Stop a run and put the sites back to the start of the storm."""
        if self._task is not None and not self._task.done():
            self._task.cancel()
        self._task = None
        self.fleet.reset()
        self.lines.clear()
        self.state, self.ref = State.IDLE, ""
        self.say("$ storm reset: all sites back on their batteries, both generators free")


def leaves(e: BaseException) -> list[BaseException]:
    """The exceptions inside nested exception groups."""
    if isinstance(e, BaseExceptionGroup):
        return [leaf for inner in e.exceptions for leaf in leaves(inner)]
    return [e]


def kind(text: str) -> str:
    """The CSS class of a line, for its colour."""
    if text.startswith(("$", "Task: ", "Model: ", "tokens: ")):
        return "cmd"
    if text.startswith("->"):
        return "call"
    if text.startswith(HELD) or APPROVAL_REQUIRED in text:
        return "held"
    if text.startswith("   ok:"):
        return "ok"
    if text.startswith(("   refused:", "   error:")):
        return "bad"
    return "out"
