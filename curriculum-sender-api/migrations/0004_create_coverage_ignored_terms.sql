-- Job terms the Owner asked the coverage not to show (the company, a city,
-- social networks in a page footer). One list per installation; it only
-- filters the coverage, never the fabrication check.
CREATE TABLE coverage_ignored_terms (
    term text PRIMARY KEY CHECK (term <> '' AND char_length(term) <= 100)
);
