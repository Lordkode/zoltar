-- Clients du noyau (story 1.5, FR-1, AD-26). Expand : un binaire N-1 ignore
-- cette table.
--
-- Un client est déclaré par son nom, puis retiré (retired_at posé) ou
-- réactivé, jamais effacé ici (epic 10). Le contexte perso est une ligne
-- kind = 'personal' : les epics suivants rattachent tout à un client_id
-- jamais nul, perso compris. Les dates viennent de l'horloge injectée dans le
-- code, jamais de now().
CREATE TABLE noyau.clients (
    id         uuid        PRIMARY KEY,
    kind       text        NOT NULL CHECK (kind IN ('personal', 'client')),
    name       text        NOT NULL,
    created_at timestamptz NOT NULL,
    retired_at timestamptz,
    -- Le contexte perso n'est jamais retiré.
    CONSTRAINT clients_personal_never_retired CHECK (kind = 'client' OR retired_at IS NULL)
);

-- Un seul contexte perso.
CREATE UNIQUE INDEX clients_single_personal ON noyau.clients (kind) WHERE kind = 'personal';

-- Un nom est unique sans tenir compte de la casse, retirés compris : un nom
-- retiré se réactive, il ne se redéclare pas. L'index ferme aussi la course
-- entre deux déclarations simultanées (23505, traduit en client_name_taken).
CREATE UNIQUE INDEX clients_name_key ON noyau.clients (lower(name));

-- Contexte perso, identifiant fixe dans tous les environnements
-- (noyau.PersonalClientID, format UUIDv7). Son created_at est le seul instant
-- pris par la migration elle-même : migrate n'a pas d'horloge injectée.
INSERT INTO noyau.clients (id, kind, name, created_at)
VALUES ('00000000-0000-7000-8000-000000000001', 'personal', 'Perso', now());
