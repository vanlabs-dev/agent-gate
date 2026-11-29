CREATE TABLE inbox_sessions (
    id_hash    text PRIMARY KEY,
    approver   text,
    claims     jsonb,
    csrf       text NOT NULL,
    state      text,
    nonce      text,
    verifier   text,
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL
);

CREATE INDEX inbox_sessions_expires ON inbox_sessions (expires_at);
