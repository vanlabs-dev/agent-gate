from starlette.testclient import TestClient

from remote_power.fleet import Fleet
from remote_power.server import build


def test_status_page_shows_dispatch() -> None:
    fleet = Fleet.load()
    fleet.dispatch("RS-03", 12)
    with TestClient(build(fleet)) as client:
        page = client.get("/").text
    assert "Synthetic data" in page
    assert "Generator sent, 12 h fuel" in page
    assert "<dd>1</dd>" in page


def test_healthz() -> None:
    with TestClient(build(Fleet.load())) as client:
        assert client.get("/healthz").text == "ok\n"
