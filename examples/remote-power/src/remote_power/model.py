"""The settings of the Foundry model, with no Azure package needed.

The server imports this to decide whether the page may offer a model run. The
Azure packages load only when a run starts: see foundry.py.
"""

import os
import time
from dataclasses import dataclass
from pathlib import Path

SCOPE = "https://ai.azure.com/.default"
# The Secret that `make demo-model` writes, mounted in the status server.
SECRET_DIR = Path("/var/run/foundry")
# Leave a margin: a run must not start with a token about to expire.
MARGIN_SECONDS = 120


@dataclass(frozen=True)
class Settings:
    endpoint: str
    model: str
    price_in: str = ""
    price_out: str = ""
    token: str = ""
    expires_on: int = 0

    @classmethod
    def from_env(cls) -> Settings:
        return cls(
            endpoint=os.environ["FOUNDRY_PROJECT_ENDPOINT"],
            model=os.environ["FOUNDRY_MODEL"],
            price_in=os.environ.get("FOUNDRY_PRICE_IN", ""),
            price_out=os.environ.get("FOUNDRY_PRICE_OUT", ""),
        )

    @classmethod
    def from_dir(cls, path: Path = SECRET_DIR) -> Settings | None:
        """The settings in the mounted Secret, or None when it is missing or incomplete."""

        def read(name: str) -> str:
            f = path / name
            return f.read_text().strip() if f.is_file() else ""

        endpoint, model, token = read("endpoint"), read("model"), read("token")
        expires = read("expires_on")
        if not (endpoint and model and token and expires.isdigit()):
            return None
        return cls(endpoint, model, read("price_in"), read("price_out"), token, int(expires))

    def minutes_left(self, now: float | None = None) -> int:
        """Whole minutes before the token is too close to expiry to start a run."""
        now = time.time() if now is None else now
        return max(0, int((self.expires_on - MARGIN_SECONDS - now) // 60))
