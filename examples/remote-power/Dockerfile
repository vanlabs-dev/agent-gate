# The MCP server of the example.
FROM ghcr.io/astral-sh/uv:0.12.5-python3.14-trixie-slim
WORKDIR /app
COPY pyproject.toml uv.lock .python-version ./
COPY src ./src
RUN uv sync --locked --no-dev --no-editable --python-preference only-system
USER 65532:65532
CMD [".venv/bin/remote-power-server"]
