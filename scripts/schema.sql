-- KABOOM database schema (development).
--
-- Destructive on purpose: it drops every table and rebuilds the database from
-- scratch, including the priority catalogue. Docker applies it when the data
-- volume is created; afterwards scripts/db-reset.sh re-applies it together with
-- scripts/seed.sql.
--
-- This is the fast development mirror. The canonical migration is
-- migrations/000001_init.up.sql (reverted by 000001_init.down.sql); keep both
-- files in sync when the schema changes.
--
-- Usage: mysql -u root -p kanban < scripts/schema.sql

-- The file is UTF-8. Without this, a client whose default charset is latin1
-- (the mysql CLI inside a bare container, for example) stores "Crítica" as
-- "CrÃ­tica". SET NAMES applies to the bytes that follow it.
SET NAMES utf8mb4;

SET FOREIGN_KEY_CHECKS = 0;

DROP TABLE IF EXISTS action_log;
DROP TABLE IF EXISTS task_label;
DROP TABLE IF EXISTS task_movement;
DROP TABLE IF EXISTS task;
DROP TABLE IF EXISTS label;
DROP TABLE IF EXISTS stage;
DROP TABLE IF EXISTS priority;
DROP TABLE IF EXISTS `user`;
DROP TABLE IF EXISTS board;

SET FOREIGN_KEY_CHECKS = 1;

-- ---------------------------------------------------------------------------
-- board: soft deleted. A deleted board keeps its stages, tasks and history.
-- ---------------------------------------------------------------------------
CREATE TABLE board (
    id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    board_name  VARCHAR(160) NOT NULL,
    description TEXT NOT NULL,
    created_at  DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at  DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    deleted_at  DATETIME(6) NULL,
    PRIMARY KEY (id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

-- ---------------------------------------------------------------------------
-- user: email is the mandatory login identifier, user_name is the handle.
-- ---------------------------------------------------------------------------
CREATE TABLE `user` (
    id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    user_name     VARCHAR(50) NOT NULL,
    email         VARCHAR(254) NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    created_at    DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at    DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_user_user_name (user_name),
    UNIQUE KEY uq_user_email (email)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

-- ---------------------------------------------------------------------------
-- stage: workflow stage of a board. `position` is unique per board and
-- defines the 0-based rank used for completion percentage. `wip_limit` of 0
-- means unlimited. A stage may only be deleted when no task or movement
-- references it, so history is never destroyed.
-- ---------------------------------------------------------------------------
CREATE TABLE stage (
    id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    board_id   BIGINT UNSIGNED NOT NULL,
    stage_name VARCHAR(100) NOT NULL,
    position   INT UNSIGNED NOT NULL DEFAULT 0,
    wip_limit  INT UNSIGNED NOT NULL DEFAULT 0,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_stage_board_position (board_id, position),
    UNIQUE KEY uq_stage_id_board (id, board_id),
    CONSTRAINT fk_stage_board FOREIGN KEY (board_id) REFERENCES board (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

-- ---------------------------------------------------------------------------
-- priority: catalogue. `priority_name` is user facing (Spanish), `level`
-- orders them from lowest to highest and is what the backend compares.
-- ---------------------------------------------------------------------------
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

-- ---------------------------------------------------------------------------
-- task: soft deleted. The composite foreign key guarantees that `stage_id`
-- and `board_id` agree, so a task can never point at another board's stage.
-- `priority_id` 2 (Media) is the default.
-- ---------------------------------------------------------------------------
CREATE TABLE task (
    id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    board_id    BIGINT UNSIGNED NOT NULL,
    stage_id    BIGINT UNSIGNED NOT NULL,
    title       VARCHAR(200) NOT NULL,
    description TEXT NOT NULL,
    priority_id TINYINT UNSIGNED NOT NULL DEFAULT 2,
    assignee_id BIGINT UNSIGNED NULL,
    position    INT UNSIGNED NOT NULL DEFAULT 0,
    created_at  DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at  DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    deleted_at  DATETIME(6) NULL,
    PRIMARY KEY (id),
    KEY idx_task_board_deleted (board_id, deleted_at),
    KEY idx_task_stage_position (stage_id, position),
    KEY idx_task_stage_board (stage_id, board_id),
    KEY idx_task_priority (priority_id),
    KEY idx_task_assignee (assignee_id),
    CONSTRAINT fk_task_stage_board FOREIGN KEY (stage_id, board_id) REFERENCES stage (id, board_id) ON DELETE CASCADE,
    CONSTRAINT fk_task_priority FOREIGN KEY (priority_id) REFERENCES priority (id) ON DELETE RESTRICT,
    CONSTRAINT fk_task_assignee FOREIGN KEY (assignee_id) REFERENCES `user` (id) ON DELETE SET NULL
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

-- ---------------------------------------------------------------------------
-- label: board scoped, unique name per board. `color` must be #RRGGBB.
-- ---------------------------------------------------------------------------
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

-- ---------------------------------------------------------------------------
-- task_movement: append only. Drives cycle time and stage history. Rows
-- survive task and user deletion.
-- ---------------------------------------------------------------------------
CREATE TABLE task_movement (
    id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    task_id       BIGINT UNSIGNED NOT NULL,
    user_id       BIGINT UNSIGNED NULL,
    from_stage_id BIGINT UNSIGNED NULL,
    to_stage_id   BIGINT UNSIGNED NOT NULL,
    moved_at      DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    KEY idx_task_movement_task_time (task_id, moved_at),
    KEY idx_task_movement_user (user_id),
    KEY idx_task_movement_from_stage (from_stage_id),
    KEY idx_task_movement_to_stage (to_stage_id),
    CONSTRAINT fk_task_movement_task FOREIGN KEY (task_id) REFERENCES task (id) ON DELETE CASCADE,
    CONSTRAINT fk_task_movement_user FOREIGN KEY (user_id) REFERENCES `user` (id) ON DELETE SET NULL,
    CONSTRAINT fk_task_movement_from_stage FOREIGN KEY (from_stage_id) REFERENCES stage (id) ON DELETE SET NULL,
    CONSTRAINT fk_task_movement_to_stage FOREIGN KEY (to_stage_id) REFERENCES stage (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

-- ---------------------------------------------------------------------------
-- action_log: board scoped activity feed. Entries outlive their task and
-- actor; deleting a board (hard) removes its feed.
-- ---------------------------------------------------------------------------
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
