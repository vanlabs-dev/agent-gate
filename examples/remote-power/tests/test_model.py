import asyncio
from pathlib import Path

import pytest
from starlette.testclient import TestClient

from remote_power import server
from remote_power.fleet import Fleet
from remote_power.foundry import GivenToken
from remote_power.model import SCOPE, Settings

NOW = 1_800_000_000


def write(path: Path, **values: str) -> None:
    for name, value in values.items():
        (path / name).write_text(value + "\n")


def test_settings_from_dir(tmp_path: Path) -> None:
    assert Settings.from_dir(tmp_path) is None
    write(tmp_path, endpoint="https://x.test/p", model="m", token="t", expires_on=str(NOW + 3600))
    s = Settings.from_dir(tmp_path)
    assert s is not None and s.model == "m" and s.token == "t" and s.price_in == ""
    assert s.minutes_left(NOW) == 58
    assert s.minutes_left(NOW + 3600) == 0


def test_settings_need_every_value(tmp_path: Path) -> None:
    write(tmp_path, endpoint="https://x.test/p", model="m", token="t", expires_on="soon")
    assert Settings.from_dir(tmp_path) is None


def test_given_token_is_for_the_foundry_scope_only() -> None:
    cred = GivenToken("t", 2**40)
    assert asyncio.run(cred.get_token(SCOPE)).token == "t"
    with pytest.raises(ValueError, match="the token is for"):
        asyncio.run(cred.get_token("https://management.azure.com/.default"))
    with pytest.raises(ValueError, match="expired"):
        asyncio.run(GivenToken("t", 1).get_token(SCOPE))


def test_model_button(monkeypatch: pytest.MonkeyPatch, tmp_path: Path) -> None:
    monkeypatch.setenv("REMOTE_POWER_DEMO_CONTROLS", "1")
    found: list[Settings | None] = [None]
    monkeypatch.setattr(server, "model", lambda: found[0])
    with TestClient(server.build(Fleet.load())) as client:
        html = client.get("/").text
        assert 'class="btn model" disabled' in html and "make demo-model" in html
        r = client.post("/demo/model", follow_redirects=False)
        assert r.status_code == 303
        write(
            tmp_path, endpoint="https://x.test/p", model="gpt-x", token="t", expires_on="9999999999"
        )
        found[0] = Settings.from_dir(tmp_path)
        html = client.get("/").text
        assert 'class="btn model">' in html and "gpt-x in Microsoft Foundry" in html
