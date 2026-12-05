-- Table de version du schéma : une ligne par migration appliquée, écrite par
-- zoltar-api migrate dans la même transaction que la migration (ADR-0006).
-- Aucune table métier ici : chaque module crée la sienne dans sa story.
CREATE TABLE public.schema_migrations (
    version    integer     PRIMARY KEY CHECK (version > 0),
    name       text        NOT NULL,
    applied_at timestamptz NOT NULL DEFAULT now()
);
