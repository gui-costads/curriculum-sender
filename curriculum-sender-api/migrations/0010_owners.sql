-- requires-backup
-- Every row belongs to an Owner (ADR 0002), and PostgreSQL itself hides the
-- rows of the others (ADR 0004). The line above makes Migrate refuse to run
-- this file over existing data until the backup is confirmed.
CREATE TABLE owners (
    id         uuid        PRIMARY KEY,
    created_at timestamptz NOT NULL
);

-- Data saved before Owners existed goes to a first Owner; an empty
-- installation gets none here.
INSERT INTO owners (id, created_at)
SELECT gen_random_uuid(), now()
 WHERE EXISTS (SELECT 1 FROM resume_versions)
    OR EXISTS (SELECT 1 FROM job_postings)
    OR EXISTS (SELECT 1 FROM coverage_ignored_terms)
    OR EXISTS (SELECT 1 FROM import_usages)
    OR EXISTS (SELECT 1 FROM chat_usages)
    OR EXISTS (SELECT 1 FROM question_usages);

-- The old keys: a link and a version number were unique in the whole
-- installation, and references did not say whose row they pointed to.
ALTER TABLE cover_letters DROP CONSTRAINT cover_letters_tailored_resume_id_fkey;
ALTER TABLE tailored_resumes
    DROP CONSTRAINT tailored_resumes_job_posting_id_fkey,
    DROP CONSTRAINT tailored_resumes_resume_version_fkey;
ALTER TABLE resume_versions DROP CONSTRAINT resume_versions_pkey;
ALTER TABLE job_postings DROP CONSTRAINT job_postings_url_key;
ALTER TABLE coverage_ignored_terms DROP CONSTRAINT coverage_ignored_terms_pkey;

ALTER TABLE resume_versions        ADD COLUMN owner_id uuid;
ALTER TABLE job_postings           ADD COLUMN owner_id uuid;
ALTER TABLE tailored_resumes       ADD COLUMN owner_id uuid;
ALTER TABLE cover_letters          ADD COLUMN owner_id uuid;
ALTER TABLE coverage_ignored_terms ADD COLUMN owner_id uuid;
ALTER TABLE import_usages          ADD COLUMN owner_id uuid;
ALTER TABLE chat_usages            ADD COLUMN owner_id uuid;
ALTER TABLE question_usages        ADD COLUMN owner_id uuid;

UPDATE resume_versions        SET owner_id = (SELECT id FROM owners);
UPDATE job_postings           SET owner_id = (SELECT id FROM owners);
UPDATE tailored_resumes       SET owner_id = (SELECT id FROM owners);
UPDATE cover_letters          SET owner_id = (SELECT id FROM owners);
UPDATE coverage_ignored_terms SET owner_id = (SELECT id FROM owners);
UPDATE import_usages          SET owner_id = (SELECT id FROM owners);
UPDATE chat_usages            SET owner_id = (SELECT id FROM owners);
UPDATE question_usages        SET owner_id = (SELECT id FROM owners);

ALTER TABLE resume_versions
    ALTER COLUMN owner_id SET NOT NULL,
    ADD FOREIGN KEY (owner_id) REFERENCES owners (id),
    ADD PRIMARY KEY (owner_id, number);
ALTER TABLE job_postings
    ALTER COLUMN owner_id SET NOT NULL,
    ADD FOREIGN KEY (owner_id) REFERENCES owners (id),
    ADD CONSTRAINT job_postings_owner_url_key UNIQUE (owner_id, url),
    ADD UNIQUE (owner_id, id); -- target of the reference below
-- References carry the Owner: PostgreSQL checks foreign keys ignoring
-- row-level security, so the ID alone would accept someone else's row.
ALTER TABLE tailored_resumes
    ALTER COLUMN owner_id SET NOT NULL,
    ADD FOREIGN KEY (owner_id, job_posting_id) REFERENCES job_postings (owner_id, id),
    ADD FOREIGN KEY (owner_id, resume_version) REFERENCES resume_versions (owner_id, number),
    ADD UNIQUE (owner_id, id);
ALTER TABLE cover_letters
    ALTER COLUMN owner_id SET NOT NULL,
    ADD FOREIGN KEY (owner_id, tailored_resume_id) REFERENCES tailored_resumes (owner_id, id);
ALTER TABLE coverage_ignored_terms
    ALTER COLUMN owner_id SET NOT NULL,
    ADD FOREIGN KEY (owner_id) REFERENCES owners (id),
    ADD PRIMARY KEY (owner_id, term);
ALTER TABLE import_usages
    ALTER COLUMN owner_id SET NOT NULL,
    ADD FOREIGN KEY (owner_id) REFERENCES owners (id);
ALTER TABLE chat_usages
    ALTER COLUMN owner_id SET NOT NULL,
    ADD FOREIGN KEY (owner_id) REFERENCES owners (id);
ALTER TABLE question_usages
    ALTER COLUMN owner_id SET NOT NULL,
    ADD FOREIGN KEY (owner_id) REFERENCES owners (id);

-- Row-level security. The API sets app.owner_id in each transaction; when it
-- is missing or empty the comparison is NULL and no row matches. FORCE makes
-- it hold for the tables' own owner too, which is the role the API uses.
-- With no WITH CHECK, USING also decides which rows may be written.
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY[
        'resume_versions', 'job_postings', 'tailored_resumes', 'cover_letters',
        'coverage_ignored_terms', 'import_usages', 'chat_usages', 'question_usages'
    ] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY owner_isolation ON %I USING (owner_id = nullif(current_setting(''app.owner_id'', true), '''')::uuid)', t);
    END LOOP;
END
$$;
