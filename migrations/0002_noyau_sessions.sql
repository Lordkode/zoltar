-- Schéma du module noyau et tables de la connexion Google (story 1.4).
-- Expand : un binaire N-1 ignore ce schéma.
--
-- Aucun identifiant n'est stocké en clair : id_hash est le SHA-256 de la
-- valeur portée par le cookie. Une copie de la base (sauvegarde, dump) ne
-- donne donc aucun cookie valide. Les dates viennent de l'horloge injectée
-- dans le code, jamais de now().
CREATE SCHEMA noyau;

-- Transaction de connexion OIDC : usage unique (consommée par DELETE …
-- RETURNING, réussie ou non), valable 10 minutes. state, nonce et
-- code_verifier (PKCE) doivent être relus en clair pour le retour de Google.
CREATE TABLE noyau.oauth_transactions (
    id_hash       bytea       PRIMARY KEY CHECK (octet_length(id_hash) = 32),
    state         text        NOT NULL,
    nonce         text        NOT NULL,
    code_verifier text        NOT NULL,
    created_at    timestamptz NOT NULL
);

-- Session de l'utilisateur : 12 h glissantes (last_seen_at), 7 jours au plus
-- (created_at). La déconnexion supprime la ligne.
CREATE TABLE noyau.sessions (
    id_hash      bytea       PRIMARY KEY CHECK (octet_length(id_hash) = 32),
    email        text        NOT NULL,
    created_at   timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL
);
