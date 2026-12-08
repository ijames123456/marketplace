-- Runs once when the development container is first created.
-- The integration tests TRUNCATE their tables, so they get a separate
-- database whose name ends in _test (the tests refuse to run anywhere else).
CREATE DATABASE marketplace_test;
