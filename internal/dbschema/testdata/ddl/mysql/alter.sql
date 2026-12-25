CREATE TABLE a (id int PRIMARY KEY, x int, y int, z int, email varchar(9) UNIQUE);
CREATE TABLE b (id int PRIMARY KEY, a_id int, FOREIGN KEY (a_id) REFERENCES a (id));
ALTER TABLE a
  ADD COLUMN first_one int FIRST,
  ADD after_x int NOT NULL AFTER x,
  MODIFY y bigint NOT NULL DEFAULT 5,
  CHANGE COLUMN z zed varchar(10) AFTER id,
  ADD INDEX xy (x, y),
  ADD UNIQUE KEY (y),
  ADD (p int, q int),
  ENGINE = InnoDB, COMMENT = 'a, b';
ALTER TABLE a DROP INDEX email, RENAME INDEX xy TO yx;
ALTER TABLE a DROP COLUMN x, DROP q;
ALTER TABLE b DROP FOREIGN KEY b_ibfk_1, ALTER INDEX nothing INVISIBLE;
ALTER TABLE b DROP PRIMARY KEY, ADD PRIMARY KEY (a_id, id);
CREATE INDEX by_a USING BTREE ON b (a_id DESC);
CREATE INDEX gone ON b (id);
DROP INDEX gone ON b;
RENAME TABLE a TO aa, b TO bb;
