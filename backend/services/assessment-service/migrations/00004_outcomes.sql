-- +goose Up
CREATE TABLE need_outcomes (
    assessment_id uuid NOT NULL REFERENCES assessments(id) ON DELETE CASCADE,
    topic text NOT NULL CHECK (topic IN ('housing','expenses','work','connection','daily')),
    outcome text NOT NULL CHECK (outcome IN ('helped','partly','no_help','not_tried')),
    recorded_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (assessment_id, topic)
);

-- +goose Down
DROP TABLE need_outcomes;
