-- Rework: final textual schema before the API is built.
--
-- Applies on top of 000001 and covers:
--   * singular, non reserved table names (`columns` -> stage)
--   * board labels
--   * a priority catalogue (Spanish names, numeric level for ordering)
--   * a board scoped action log
--   * task/board consistency enforced with a composite foreign key
--   * movement history with stage and actor references
--
-- Data that cannot be carried over: `cards.assignee` is free text and there is
-- no mapping to a user id, so it is dropped. `cards.priority` is migrated into
-- `task.priority_id` by level.

-- 1. Rename the tables first so the rest of the file reads naturally.
RENAME TABLE boards         TO board,
             `columns`      TO stage,
             cards          TO task,
             card_movements TO task_movement,
             users          TO `user`;

-- 2. board
UPDATE board SET description = '' WHERE description IS NULL;

ALTER TABLE board
    CHANGE COLUMN name board_name VARCHAR(160) NOT NULL,
    MODIFY COLUMN description TEXT NOT NULL,
    ADD COLUMN updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6) AFTER created_at;

-- 3. stage: position becomes unique per board, and wip_limit uses 0 for
--    "unlimited" instead of NULL.
UPDATE stage SET wip_limit = 0 WHERE wip_limit IS NULL;

-- Existing boards may share positions, so they are renumbered before the
-- unique key is added.
UPDATE stage AS s
    JOIN (
        SELECT id, ROW_NUMBER() OVER (PARTITION BY board_id ORDER BY position, id) - 1 AS new_position
        FROM stage
    ) AS ranked ON ranked.id = s.id
SET s.position = ranked.new_position;

ALTER TABLE stage
    CHANGE COLUMN name stage_name VARCHAR(100) NOT NULL,
    MODIFY COLUMN wip_limit INT UNSIGNED NOT NULL DEFAULT 0,
    ADD COLUMN created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) AFTER wip_limit,
    ADD COLUMN updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6) AFTER created_at;

ALTER TABLE stage DROP FOREIGN KEY fk_columns_board;

ALTER TABLE stage
    DROP INDEX idx_columns_board_position,
    ADD UNIQUE KEY uq_stage_board_position (board_id, position),
    ADD UNIQUE KEY uq_stage_id_board (id, board_id);

ALTER TABLE stage
    ADD CONSTRAINT fk_stage_board FOREIGN KEY (board_id) REFERENCES board (id) ON DELETE CASCADE;

-- 4. user: names stay optional, email becomes the mandatory login identifier.
ALTER TABLE `user`
    CHANGE COLUMN name user_name VARCHAR(50) NULL,
    ADD COLUMN full_name VARCHAR(100) NULL AFTER user_name,
    MODIFY COLUMN email VARCHAR(254) NOT NULL,
    ADD COLUMN updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6) AFTER created_at;

ALTER TABLE `user`
    RENAME INDEX uq_users_email TO uq_user_email,
    ADD UNIQUE KEY uq_user_user_name (user_name);

-- 5. priority catalogue. The id 2 (Media) is the default used by task.
CREATE TABLE priority (
    id            TINYINT UNSIGNED NOT NULL AUTO_INCREMENT,
    priority_name VARCHAR(30) NOT NULL,
    level         TINYINT UNSIGNED NOT NULL,
    color         CHAR(7) NOT NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uq_priority_name (priority_name),
    UNIQUE KEY uq_priority_level (level)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

INSERT INTO priority (id, priority_name, level, color) VALUES
    (1, 'Baja', 1, '#4dabf7'),
    (2, 'Media', 2, '#fab005'),
    (3, 'Alta', 3, '#fd7e14'),
    (4, 'Crítica', 4, '#e03131');

-- 6. task: board_id is denormalized from the owning stage, so it is added
--    nullable, backfilled, and tightened afterwards. The composite foreign key
--    guarantees that the stage really belongs to that board.
ALTER TABLE task
    CHANGE COLUMN column_id stage_id BIGINT UNSIGNED NOT NULL,
    ADD COLUMN board_id BIGINT UNSIGNED NULL AFTER id,
    ADD COLUMN priority_id TINYINT UNSIGNED NULL AFTER description,
    ADD COLUMN assignee_id BIGINT UNSIGNED NULL AFTER priority_id,
    ADD COLUMN updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6) AFTER created_at;

UPDATE task AS t
    JOIN stage AS s ON s.id = t.stage_id
SET t.board_id = s.board_id;

UPDATE task AS t
    JOIN priority AS p
    ON p.level = CASE t.priority
        WHEN 'low' THEN 1
        WHEN 'medium' THEN 2
        WHEN 'high' THEN 3
        ELSE 4
    END
SET t.priority_id = p.id;

UPDATE task SET description = '' WHERE description IS NULL;

ALTER TABLE task
    MODIFY COLUMN board_id BIGINT UNSIGNED NOT NULL,
    MODIFY COLUMN priority_id TINYINT UNSIGNED NOT NULL DEFAULT 2,
    MODIFY COLUMN description TEXT NOT NULL,
    DROP COLUMN priority,
    DROP COLUMN assignee;

ALTER TABLE task DROP FOREIGN KEY fk_cards_column;

ALTER TABLE task
    ADD KEY idx_task_board (board_id),
    ADD KEY idx_task_stage_position (stage_id, position),
    ADD KEY idx_task_stage_board (stage_id, board_id),
    ADD KEY idx_task_priority (priority_id),
    ADD KEY idx_task_assignee (assignee_id),
    DROP INDEX idx_cards_column_position;

ALTER TABLE task
    ADD CONSTRAINT fk_task_stage_board FOREIGN KEY (stage_id, board_id) REFERENCES stage (id, board_id) ON DELETE CASCADE,
    ADD CONSTRAINT fk_task_priority FOREIGN KEY (priority_id) REFERENCES priority (id) ON DELETE RESTRICT,
    ADD CONSTRAINT fk_task_assignee FOREIGN KEY (assignee_id) REFERENCES `user` (id) ON DELETE SET NULL;

-- 7. task_movement: movements now reference stages and record who moved the
--    task. The index supports the cycle time query (per task, ordered by time).
ALTER TABLE task_movement
    CHANGE COLUMN card_id task_id BIGINT UNSIGNED NOT NULL,
    CHANGE COLUMN from_column_id from_stage_id BIGINT UNSIGNED NULL,
    CHANGE COLUMN to_column_id to_stage_id BIGINT UNSIGNED NOT NULL,
    ADD COLUMN user_id BIGINT UNSIGNED NULL AFTER task_id;

ALTER TABLE task_movement
    DROP FOREIGN KEY fk_card_movements_card,
    DROP FOREIGN KEY fk_card_movements_from_column,
    DROP FOREIGN KEY fk_card_movements_to_column;

-- MySQL keeps the indexes it created for the old constraints; drop them
-- explicitly so they do not survive the rename.
ALTER TABLE task_movement
    DROP INDEX idx_card_movements_card_moved,
    DROP INDEX fk_card_movements_from_column,
    DROP INDEX fk_card_movements_to_column,
    ADD KEY idx_task_movement_task_time (task_id, moved_at),
    ADD KEY idx_task_movement_user (user_id),
    ADD KEY idx_task_movement_from_stage (from_stage_id),
    ADD KEY idx_task_movement_to_stage (to_stage_id);

ALTER TABLE task_movement
    ADD CONSTRAINT fk_task_movement_task FOREIGN KEY (task_id) REFERENCES task (id) ON DELETE CASCADE,
    ADD CONSTRAINT fk_task_movement_user FOREIGN KEY (user_id) REFERENCES `user` (id) ON DELETE SET NULL,
    ADD CONSTRAINT fk_task_movement_from_stage FOREIGN KEY (from_stage_id) REFERENCES stage (id) ON DELETE SET NULL,
    ADD CONSTRAINT fk_task_movement_to_stage FOREIGN KEY (to_stage_id) REFERENCES stage (id) ON DELETE CASCADE;

-- 8. New tables.
CREATE TABLE label (
    id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    board_id   BIGINT UNSIGNED NOT NULL,
    name       VARCHAR(50) NOT NULL,
    color      CHAR(7) NOT NULL DEFAULT '#888888',
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_label_board_name (board_id, name),
    CONSTRAINT fk_label_board FOREIGN KEY (board_id) REFERENCES board (id) ON DELETE CASCADE,
    CONSTRAINT chk_label_color CHECK (color REGEXP '^#[0-9A-Fa-f]{6}$')
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE task_label (
    task_id  BIGINT UNSIGNED NOT NULL,
    label_id BIGINT UNSIGNED NOT NULL,
    PRIMARY KEY (task_id, label_id),
    KEY idx_task_label_label (label_id),
    CONSTRAINT fk_task_label_task FOREIGN KEY (task_id) REFERENCES task (id) ON DELETE CASCADE,
    CONSTRAINT fk_task_label_label FOREIGN KEY (label_id) REFERENCES label (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

-- The action log outlives its task and its actor: both references become NULL
-- on delete, so the entry stays as history. Deleting a board removes its feed.
CREATE TABLE action_log (
    id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    board_id    BIGINT UNSIGNED NOT NULL,
    task_id     BIGINT UNSIGNED NULL,
    user_id     BIGINT UNSIGNED NULL,
    action_type ENUM (
        'board_created',
        'board_updated',
        'stage_created',
        'stage_updated',
        'stage_deleted',
        'task_created',
        'task_updated',
        'task_moved',
        'task_deleted',
        'task_assigned',
        'label_added',
        'label_removed'
    ) NOT NULL,
    payload     JSON NULL,
    created_at  DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    KEY idx_action_log_board_created (board_id, created_at),
    KEY idx_action_log_task (task_id),
    KEY idx_action_log_user (user_id),
    CONSTRAINT fk_action_log_board FOREIGN KEY (board_id) REFERENCES board (id) ON DELETE CASCADE,
    CONSTRAINT fk_action_log_task FOREIGN KEY (task_id) REFERENCES task (id) ON DELETE SET NULL,
    CONSTRAINT fk_action_log_user FOREIGN KEY (user_id) REFERENCES `user` (id) ON DELETE SET NULL
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;
