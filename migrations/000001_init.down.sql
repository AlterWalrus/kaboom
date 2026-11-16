-- KABOOM baseline schema (golang-migrate 000001_init.down).
--
-- Reverts the baseline: drops every application table. MySQL DDL is not
-- transactional, so the foreign key checks are disabled while tables go.

SET NAMES utf8mb4;

SET FOREIGN_KEY_CHECKS = 0;

DROP TABLE IF EXISTS action_log;
DROP TABLE IF EXISTS task_movement;
DROP TABLE IF EXISTS task_label;
DROP TABLE IF EXISTS task;
DROP TABLE IF EXISTS label;
DROP TABLE IF EXISTS stage;
DROP TABLE IF EXISTS priority;
DROP TABLE IF EXISTS `user`;
DROP TABLE IF EXISTS board;

SET FOREIGN_KEY_CHECKS = 1;
