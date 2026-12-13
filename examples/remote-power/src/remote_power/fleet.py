"""The synthetic fleet: which sites lose power first, and generator dispatch.

Code calculates the battery hours, never the model.
"""

import json
import time
from collections.abc import Callable
from dataclasses import dataclass, replace
from importlib.resources import files
from typing import Any

AT_RISK_HOURS = 8.0
RUN_HOURS = (8, 12, 24)
GENERATORS = 2


class FleetError(Exception):
    """A request that the fleet refuses."""


@dataclass(frozen=True)
class Site:
    id: str
    name: str
    mains_on: bool
    generator_running: bool
    battery_kwh: float
    battery_percent: float
    load_kw: float
    people_served: int
    emergency_services: bool
    dispatched_run_hours: int | None = None
    # Seconds since the epoch, when a generator was sent.
    dispatched_at: float | None = None

    @property
    def hours_left(self) -> float:
        """Battery hours at the present load, with no mains and no generator."""
        return round(self.battery_kwh * self.battery_percent / 100 / self.load_kw, 1)

    @property
    def on_battery(self) -> bool:
        return not self.mains_on and not self.generator_running

    @property
    def at_risk(self) -> bool:
        return (
            self.on_battery
            and self.dispatched_run_hours is None
            and self.hours_left < AT_RISK_HOURS
        )

    def summary(self) -> dict[str, Any]:
        return {
            "site_id": self.id,
            "name": self.name,
            "mains_on": self.mains_on,
            "generator_running": self.generator_running,
            "battery_percent": self.battery_percent,
            "load_kw": self.load_kw,
            "battery_hours_left": self.hours_left,
            "people_served": self.people_served,
            "emergency_services": self.emergency_services,
            "generator_dispatched": self.dispatched_run_hours is not None,
        }


class Fleet:
    def __init__(
        self,
        sites: list[Site],
        generators: int = GENERATORS,
        clock: Callable[[], float] = time.time,
    ) -> None:
        self._sites = {s.id: s for s in sites}
        self.generators = generators
        self.clock = clock

    @classmethod
    def load(cls, clock: Callable[[], float] = time.time) -> Fleet:
        raw = json.loads((files("remote_power") / "sites.json").read_text())
        return cls([Site(**s) for s in raw], clock=clock)

    def reset(self) -> None:
        """Back to the start of the storm."""
        fresh = Fleet.load(self.clock)
        self._sites, self.generators = fresh._sites, fresh.generators

    def sites(self) -> list[Site]:
        return list(self._sites.values())

    def site(self, site_id: str) -> Site:
        try:
            return self._sites[site_id]
        except KeyError:
            raise FleetError(f"unknown site {site_id}") from None

    def at_risk(self) -> list[Site]:
        """Sites on battery that go dark first, shortest battery first."""
        return sorted((s for s in self.sites() if s.at_risk), key=lambda s: s.hours_left)

    def dispatch(self, site_id: str, run_hours: int) -> Site:
        site = self.site(site_id)
        if run_hours not in RUN_HOURS:
            raise FleetError(f"run_hours must be one of {RUN_HOURS}")
        if site.mains_on:
            raise FleetError(f"{site_id} has mains power")
        if site.generator_running or site.dispatched_run_hours is not None:
            raise FleetError(f"{site_id} already has a generator")
        if self.generators < 1:
            raise FleetError("no generator is available")
        self.generators -= 1
        self._sites[site_id] = replace(
            site, dispatched_run_hours=run_hours, dispatched_at=self.clock()
        )
        return self._sites[site_id]
