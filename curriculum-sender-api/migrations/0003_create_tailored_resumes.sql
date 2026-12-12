-- A TailoredResume: the active ResumeVersion rewritten for one JobPosting.
-- Immutable once inserted. It keeps the JobDescription it was generated from,
-- since the job's page may change or disappear later.
CREATE TABLE tailored_resumes (
    id              uuid        PRIMARY KEY,
    job_posting_id  uuid        NOT NULL REFERENCES job_postings (id),
    resume_version  integer     NOT NULL REFERENCES resume_versions (number),
    job_description text        NOT NULL,
    content         jsonb       NOT NULL, -- TailoredResume JSON (resumejson.MarshalTailored)
    created_at      timestamptz NOT NULL
);

-- GET /api/jobs/{id} lists a posting's TailoredResumes, most recent first.
CREATE INDEX tailored_resumes_by_posting ON tailored_resumes (job_posting_id, created_at DESC);
