-- Each save of the Owner's resume is an immutable row (a ResumeVersion).
-- The sequential number is the identity; the highest number is the active one.
CREATE TABLE resume_versions (
    number     integer     PRIMARY KEY CHECK (number >= 1),
    content    jsonb       NOT NULL, -- the resume in the schema defined by resumejson
    created_at timestamptz NOT NULL
);
