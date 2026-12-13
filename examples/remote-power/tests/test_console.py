import pytest
from starlette.testclient import TestClient

from remote_power.console import Console, State, kind
from remote_power.fleet import Fleet
from remote_power.server import build


def test_console_follows_a_hold() -> None:
    console = Console(Fleet.load())
    console.state = State.RUNNING
    console.say("-> dispatch_generator(site_id=RS-03, run_hours=12)")
    console.say("   held for approval: apr_abc")
    assert console.state is State.HELD and console.ref == "apr_abc" and console.busy
    console.say("   ok: generator dispatched to RS-03 Long Valley with fuel for 12 hours")
    assert console.state is State.RUNNING and console.ref == ""


def test_reset_puts_the_storm_back() -> None:
    fleet = Fleet.load()
    fleet.dispatch("RS-03", 12)
    console = Console(fleet)
    console.reset()
    assert fleet.generators == 2 and len(fleet.at_risk()) == 4
    assert console.state is State.IDLE


@pytest.mark.parametrize(
    ("line", "css"),
    [
        ("$ remote-power-agent", "cmd"),
        ("-> list_sites_at_risk()", "call"),
        ("   held for approval: apr_x", "held"),
        ("   ok: done", "ok"),
        ("   refused: an agent may not disconnect a site", "bad"),
        ("Choice: RS-03 Long Valley", "out"),
    ],
)
def test_line_colours(line: str, css: str) -> None:
    assert kind(line) == css


def test_controls_are_off_by_default() -> None:
    with TestClient(build(Fleet.load())) as client:
        assert client.get("/agent").status_code == 404
        assert client.post("/demo/reset").status_code == 404
        assert "Run the agent" not in client.get("/").text


def test_controls_when_on(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("REMOTE_POWER_DEMO_CONTROLS", "1")
    fleet = Fleet.load()
    fleet.dispatch("RS-03", 12)
    with TestClient(build(fleet)) as client:
        assert "Run the agent" in client.get("/").text
        assert "Run the agent" in client.get("/agent").text
        r = client.post("/demo/reset?back=/agent", follow_redirects=False)
        assert r.status_code == 303 and r.headers["location"] == "/agent"
        assert fleet.generators == 2
        r = client.post("/demo/reset?back=https://example.org", follow_redirects=False)
        assert r.headers["location"] == "/"
        assert client.post("/demo/nope").status_code == 404
