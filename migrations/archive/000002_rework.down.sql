-- Revert 000002 back to the schema of 000001. Free text assignments are
-- recreated empty and priorities are translated back from the catalogue level.

DROP TABLE IF EXISTS action_log;
DROP TABLE IF EXISTS task_label;
DROP TABLE IF EXISTS label;

RENAME TABLE board         TO boards,
             `user`        TO users,
             stage         TO `columns`,
             task          TO cards,
             task_movement TO card_movements;

-- 1. task_movement -> card_movements
ALTER TABLE card_movements
    DROP FOREIGN KEY fk_task_movement_task,
    DROP FOREIGN KEY fk_task_movement_user,
    DROP FOREIGN KEY fk_task_movement_from_stage,
    DROP FOREIGN KEY fk_task_movement_to_stage;

ALTER TABLE card_movements
    DROP INDEX idx_task_movement_task_time,
    DROP INDEX idx_task_movement_user,
    DROP INDEX idx_task_movement_from_stage,
    DROP INDEX idx_task_movement_to_stage;

ALTER TABLE card_movements
    CHANGE COLUMN task_id card_id BIGINT UNSIGNED NOT NULL,
    CHANGE COLUMN from_stage_id from_column_id BIGINT UNSIGNED NULL,
    CHANGE COLUMN to_stage_id to_column_id BIGINT UNSIGNED NOT NULL,
    DROP COLUMN user_id;

ALTER TABLE card_movements
    ADD KEY idx_card_movements_card_moved (card_id, moved_at),
    ADD KEY fk_card_movements_from_column (from_column_id),
    ADD KEY fk_card_movements_to_column (to_column_id);

ALTER TABLE card_movements
    ADD CONSTRAINT fk_card_movements_card FOREIGN KEY (card_id) REFERENCES cards (id) ON DELETE CASCADE,
    ADD CONSTRAINT fk_card_movements_from_column FOREIGN KEY (from_column_id) REFERENCES `columns` (id) ON DELETE SET NULL,
    ADD CONSTRAINT fk_card_movements_to_column FOREIGN KEY (to_column_id) REFERENCES `columns` (id) ON DELETE CASCADE;

-- 2. task -> cards
ALTER TABLE cards
    DROP FOREIGN KEY fk_task_stage_board,
    DROP FOREIGN KEY fk_task_priority,
    DROP FOREIGN KEY fk_task_assignee;

ALTER TABLE cards
    DROP INDEX idx_task_board,
    DROP INDEX idx_task_stage_position,
    DROP INDEX idx_task_stage_board,
    DROP INDEX idx_task_priority,
    DROP INDEX idx_task_assignee;

ALTER TABLE cards
    CHANGE COLUMN stage_id column_id BIGINT UNSIGNED NOT NULL,
    ADD COLUMN priority ENUM ('low', 'medium', 'high', 'critical') NOT NULL DEFAULT 'medium' AFTER description,
    ADD COLUMN assignee VARCHAR(120) NULL AFTER priority,
    MODIFY COLUMN description TEXT NULL;

UPDATE cards AS c
    JOIN priority AS p ON p.id = c.priority_id
SET c.priority = CASE p.level
    WHEN 1 THEN 'low'
    WHEN 2 THEN 'medium'
    WHEN 3 THEN 'high'
    ELSE 'critical'
END;

ALTER TABLE cards
    DROP COLUMN priority_id,
    DROP COLUMN assignee_id,
    DROP COLUMN board_id,
    DROP COLUMN updated_at;

ALTER TABLE cards
    ADD KEY idx_cards_column_position (column_id, position),
    ADD CONSTRAINT fk_cards_column FOREIGN KEY (column_id) REFERENCES `columns` (id) ON DELETE CASCADE;

DROP TABLE priority;

-- 3. user -> users
ALTER TABLE users DROP INDEX uq_user_user_name;

UPDATE users SET user_name = '' WHERE user_name IS NULL;

ALTER TABLE users
    CHANGE COLUMN user_name name VARCHAR(120) NOT NULL,
    DROP COLUMN full_name,
    DROP COLUMN updated_at,
    MODIFY COLUMN email VARCHAR(190) NOT NULL;

ALTER TABLE users RENAME INDEX uq_user_email TO uq_users_email;

-- 4. stage -> columns: 0 goes back to NULL (unlimited).
ALTER TABLE `columns` DROP FOREIGN KEY fk_stage_board;

ALTER TABLE `columns`
    DROP INDEX uq_stage_board_position,
    DROP INDEX uq_stage_id_board;

ALTER TABLE `columns`
    MODIFY COLUMN wip_limit INT UNSIGNED NULL,
    CHANGE COLUMN stage_name name VARCHAR(120) NOT NULL,
    DROP COLUMN created_at,
    DROP COLUMN updated_at;

UPDATE `columns` SET wip_limit = NULL WHERE wip_limit = 0;

ALTER TABLE `columns`
    ADD KEY idx_columns_board_position (board_id, position),
    ADD CONSTRAINT fk_columns_board FOREIGN KEY (board_id) REFERENCES boards (id) ON DELETE CASCADE;

-- 5. board -> boards
ALTER TABLE boards
    CHANGE COLUMN board_name name VARCHAR(120) NOT NULL,
    MODIFY COLUMN description TEXT NULL,
    DROP COLUMN updated_at;
