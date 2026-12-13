from starlette.testclient import TestClient

from remote_power.fleet import Fleet
from remote_power.server import build


def test_status_page_shows_dispatch() -> None:
    fleet = Fleet.load(clock=lambda: 1000.0)
    fleet.dispatch("RS-03", 12)
    with TestClient(build(fleet)) as client:
        page = client.get("/").text
    assert "Synthetic data" in page
    assert "Generator sent, 12 h fuel" in page
    assert "To Long Valley (RS-03) with 12 h of fuel" in page
    assert '<i class="fuel"' in page


def test_status_page_leads_with_the_first_site_to_go_dark() -> None:
    with TestClient(build(Fleet.load())) as client:
        page = client.get("/").text
    assert "Saddle Pass (RS-07) goes dark in 2.1 h." in page
    assert "4 sites are at risk and 2 generators are free." in page
    assert "{{" not in page


def test_inbox_link_only_when_set(monkeypatch) -> None:
    with TestClient(build(Fleet.load())) as client:
        assert "Open approval inbox" not in client.get("/").text
    monkeypatch.setenv("REMOTE_POWER_INBOX_URL", "http://localhost:8081")
    with TestClient(build(Fleet.load())) as client:
        assert 'href="http://localhost:8081"' in client.get("/").text


def test_fonts() -> None:
    with TestClient(build(Fleet.load())) as client:
        r = client.get("/static/geist.woff2")
        assert r.status_code == 200 and r.headers["content-type"] == "font/woff2"
        assert client.get("/static/sites.json").status_code == 404


def test_healthz() -> None:
    with TestClient(build(Fleet.load())) as client:
        assert client.get("/healthz").text == "ok\n"
