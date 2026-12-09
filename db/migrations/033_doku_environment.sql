CREATE TABLE doku_environment (
    id INTEGER PRIMARY KEY CHECK(id = 1),
    mode TEXT NOT NULL CHECK(mode IN ('sandbox','production'))
);
-- All attempts made before production configuration existed used Sandbox.
INSERT INTO doku_environment SELECT 1, 'sandbox' WHERE EXISTS (SELECT 1 FROM doku_attempts);
