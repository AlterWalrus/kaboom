-- KABOOM default data.
--
-- Applied after scripts/schema.sql by db-reset.sh and by the MySQL container
-- when it initializes a fresh volume. It assumes empty tables: it uses explicit
-- ids so every reset produces the same starting point.
--
-- Development credentials: root / kaboom123.
--
-- This is fixture data, not API activity: no action_log or task_movement rows
-- are written, so a fresh database starts with an empty history.

SET NAMES utf8mb4;

START TRANSACTION;

INSERT INTO `user` (id, user_name, email, password_hash) VALUES
    (1, 'root', 'root@kaboom.local',
     '$2b$10$2GtGYLG1mEB6zvFELt.oue1DIw8jV3XozonVGJ52emTBhVlOFHPNu');

INSERT INTO board (id, board_name, description) VALUES
    (1, 'Tablero de ejemplo', 'Tablero inicial con tres etapas y tres tareas.');

INSERT INTO stage (id, board_id, stage_name, position, wip_limit) VALUES
    (1, 1, 'Backlog', 0, 0),
    (2, 1, 'En Progreso', 1, 3),
    (3, 1, 'Hecho', 2, 0);

INSERT INTO task (id, board_id, stage_id, title, description, priority_id, assignee_id, position) VALUES
    (1, 1, 1, 'Diseñar el tablero', 'Pendiente de empezar.', 1, 1, 0),
    (2, 1, 2, 'Implementar la API', 'En curso.', 3, 1, 0),
    (3, 1, 3, 'Preparar la demo', 'Terminada.', 2, 1, 0);

COMMIT;
