-- Initial schema.

CREATE TABLE boards (
    id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    name        VARCHAR(120)    NOT NULL,
    description TEXT            NULL,
    created_at  DATETIME(6)     NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE `columns` (
    id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    board_id   BIGINT UNSIGNED NOT NULL,
    name       VARCHAR(120)    NOT NULL,
    position   INT UNSIGNED    NOT NULL DEFAULT 0,
    wip_limit  INT UNSIGNED    NULL,
    PRIMARY KEY (id),
    KEY idx_columns_board_position (board_id, position),
    CONSTRAINT fk_columns_board FOREIGN KEY (board_id) REFERENCES boards (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE cards (
    id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    column_id   BIGINT UNSIGNED NOT NULL,
    title       VARCHAR(200)    NOT NULL,
    description TEXT            NULL,
    priority    ENUM ('low', 'medium', 'high', 'critical') NOT NULL DEFAULT 'medium',
    assignee    VARCHAR(120)    NULL,
    position    INT UNSIGNED    NOT NULL DEFAULT 0,
    created_at  DATETIME(6)     NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    KEY idx_cards_column_position (column_id, position),
    CONSTRAINT fk_cards_column FOREIGN KEY (column_id) REFERENCES `columns` (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE card_movements (
    id             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    card_id        BIGINT UNSIGNED NOT NULL,
    from_column_id BIGINT UNSIGNED NULL,
    to_column_id   BIGINT UNSIGNED NOT NULL,
    moved_at       DATETIME(6)     NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    KEY idx_card_movements_card_moved (card_id, moved_at),
    CONSTRAINT fk_card_movements_card FOREIGN KEY (card_id) REFERENCES cards (id) ON DELETE CASCADE,
    CONSTRAINT fk_card_movements_from_column FOREIGN KEY (from_column_id) REFERENCES `columns` (id) ON DELETE SET NULL,
    CONSTRAINT fk_card_movements_to_column FOREIGN KEY (to_column_id) REFERENCES `columns` (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE users (
    id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    name          VARCHAR(120)    NOT NULL,
    email         VARCHAR(190)    NOT NULL,
    password_hash VARCHAR(255)    NOT NULL,
    created_at    DATETIME(6)     NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_users_email (email)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;
