-- PostgreSQL does not support removing a value from an ENUM type; only the
-- users holding the role are removed.
DELETE FROM users WHERE role = 'GARANTIAS';
