-- A JobPosting is the identity of a job the Owner sent. Its text is not here:
-- each TailoredResume keeps the JobDescription it was generated from.
CREATE TABLE job_postings (
    id         uuid        PRIMARY KEY,
    url        text        NOT NULL UNIQUE, -- normalized link: the same job is found again
    title      text        NOT NULL DEFAULT '',
    company    text        NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL
);
