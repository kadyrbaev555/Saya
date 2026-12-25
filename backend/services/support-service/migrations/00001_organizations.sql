-- +goose Up
CREATE TABLE organizations (
    id text PRIMARY KEY CHECK (id ~ '^[a-z0-9-]+$'),
    name text NOT NULL,
    kinds text[] NOT NULL CHECK (cardinality(kinds)>0 AND kinds <@ ARRAY['housing','jobs','psychologist','social']),
    city text NOT NULL CHECK (city IN ('','almaty','astana')),
    address text NOT NULL DEFAULT '',
    phones jsonb NOT NULL DEFAULT '[]',
    url text NOT NULL DEFAULT '' CHECK (url='' OR url LIKE 'https://%'),
    hours text NOT NULL DEFAULT '',
    conditions text NOT NULL,
    source text NOT NULL CHECK (source LIKE 'https://%'),
    source_date date,
    checked_on date NOT NULL,
    phone_confirmed_on date,
    hidden boolean NOT NULL DEFAULT false
);

-- +goose Down
DROP TABLE organizations;
