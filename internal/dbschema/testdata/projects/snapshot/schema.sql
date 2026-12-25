-- What the migrations have made.
CREATE TABLE accounts (id int unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY, owner varchar(100) NOT NULL);
CREATE TABLE transfers (id int NOT NULL AUTO_INCREMENT PRIMARY KEY, account_id int unsigned NOT NULL, amount decimal(10, 2) NOT NULL);
CREATE TABLE schema_migrations (version bigint NOT NULL PRIMARY KEY);
