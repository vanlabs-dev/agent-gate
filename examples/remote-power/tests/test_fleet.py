import pytest

from remote_power.fleet import Fleet, FleetError


def test_hours_left_is_calculated() -> None:
    site = Fleet.load().site("RS-03")
    assert site.hours_left == pytest.approx(24 * 0.28 / 2.8, abs=0.05)


def test_at_risk_is_on_battery_and_shortest_first() -> None:
    sites = Fleet.load().at_risk()
    assert [s.id for s in sites] == ["RS-07", "RS-03", "RS-10", "RS-08"]
    assert all(not s.mains_on and not s.generator_running for s in sites)


def test_dispatch_takes_a_generator_and_clears_the_risk() -> None:
    fleet = Fleet.load()
    fleet.dispatch("RS-03", 12)
    assert fleet.generators == 1
    assert "RS-03" not in [s.id for s in fleet.at_risk()]


@pytest.mark.parametrize(
    ("site_id", "run_hours", "reason"),
    [
        ("RS-99", 12, "unknown site"),
        ("RS-03", 5, "run_hours"),
        ("RS-01", 12, "mains power"),
        ("RS-02", 12, "already has a generator"),
    ],
)
def test_dispatch_refuses(site_id: str, run_hours: int, reason: str) -> None:
    with pytest.raises(FleetError, match=reason):
        Fleet.load().dispatch(site_id, run_hours)


def test_dispatch_refuses_with_no_generator_left() -> None:
    fleet = Fleet.load()
    fleet.dispatch("RS-03", 12)
    fleet.dispatch("RS-07", 8)
    with pytest.raises(FleetError, match="no generator"):
        fleet.dispatch("RS-10", 8)
    with pytest.raises(FleetError, match="already has a generator"):
        fleet.dispatch("RS-03", 12)
