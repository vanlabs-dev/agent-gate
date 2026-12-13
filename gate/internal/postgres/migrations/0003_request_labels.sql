-- Labels for the inbox. Neither takes part in the call digest.
ALTER TABLE approval_requests
    ADD COLUMN agent_name text NOT NULL DEFAULT '',
    ADD COLUMN reason     text NOT NULL DEFAULT '';
