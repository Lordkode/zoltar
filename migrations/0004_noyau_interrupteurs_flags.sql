-- Interrupteurs de brique et flags de livraison (story 1.6, FR-25, FR-26,
-- AD-17). Expand : un binaire N-1 ignore ces tables.
--
-- Seuls les briques et les flags déclarés dans le code existent pour l'api :
-- une ligne sans déclaration est ignorée, une déclaration sans ligne compte
-- comme éteinte (brique) ou désactivée (flag). Les lignes ci-dessous rendent
-- la liste et l'état lisibles en SQL ; le code ne dépend pas de leur présence.
-- Un basculement pose updated_at depuis l'horloge injectée du code.
CREATE TABLE noyau.modules (
    name       text        PRIMARY KEY CHECK (name ~ '^[a-z][a-z0-9_]*$'),
    enabled    boolean     NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE TABLE noyau.flags (
    name       text        PRIMARY KEY CHECK (name ~ '^[a-z][a-z0-9_]*$'),
    enabled    boolean     NOT NULL,
    updated_at timestamptz NOT NULL
);

-- La brique cockpit naît allumée. Comme le contexte perso en 0003, ces
-- instants sont les seuls pris par la migration elle-même : migrate n'a pas
-- d'horloge injectée.
INSERT INTO noyau.modules (name, enabled, updated_at) VALUES ('cockpit', true, now());

-- Flags déclarés, créés désactivés. cockpit_preview (cockpit.Preview) est le
-- flag de démonstration de la story 1.6 : sa ligne sera retirée par une
-- migration contract quand le premier vrai flag arrivera.
INSERT INTO noyau.flags (name, enabled, updated_at) VALUES ('cockpit_preview', false, now());
