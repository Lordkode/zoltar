-- Sources du noyau et leurs jetons (story 2.1, FR-2, AD-18, AD-22). Expand :
-- un binaire N-1 ignore ces tables et la ligne de flag ajoutée.
--
-- Une source est rattachée à un client (le contexte perso en est un) ; elle se
-- désactive et se réactive sans perdre son jeton, et n'est jamais effacée ici.
-- Les dates viennent de l'horloge injectée dans le code, jamais de now().
CREATE TABLE noyau.sources (
    id         uuid        PRIMARY KEY,
    client_id  uuid        NOT NULL REFERENCES noyau.clients (id),
    kind       text        NOT NULL CHECK (kind IN ('google_calendar')),
    label      text        NOT NULL,
    enabled    boolean     NOT NULL,
    created_at timestamptz NOT NULL
);

CREATE INDEX sources_client_id ON noyau.sources (client_id);

-- Jeton d'une source connectée : l'oauth2.Token en JSON, chiffré en
-- AES-256-GCM avec l'id de la source en données associées (ZOLTAR_TOKEN_KEY).
-- Le clair n'est jamais stocké. Une reconnexion remplace la ligne.
CREATE TABLE noyau.source_tokens (
    source_id    uuid        PRIMARY KEY REFERENCES noyau.sources (id),
    ciphertext   bytea       NOT NULL,
    connected_at timestamptz NOT NULL
);

-- Transaction de connexion d'une source : usage unique (consommée par
-- DELETE … RETURNING, réussie ou non), valable 10 minutes, liée à la session
-- qui l'a lancée. Seuls les SHA-256 du state et du cookie de session sont
-- stockés ; code_verifier (PKCE) doit être relu en clair pour l'échange.
CREATE TABLE noyau.source_oauth_transactions (
    state_hash    bytea       PRIMARY KEY CHECK (octet_length(state_hash) = 32),
    source_id     uuid        NOT NULL REFERENCES noyau.sources (id),
    session_hash  bytea       NOT NULL CHECK (octet_length(session_hash) = 32),
    code_verifier text        NOT NULL,
    created_at    timestamptz NOT NULL
);

-- source_google_calendar (noyau.SourceGoogleCalendar), premier flag du noyau,
-- créé désactivé. Comme en 0003 et 0004, cet instant est le seul pris par la
-- migration elle-même : migrate n'a pas d'horloge injectée.
INSERT INTO noyau.flags (name, enabled, updated_at) VALUES ('source_google_calendar', false, now());
