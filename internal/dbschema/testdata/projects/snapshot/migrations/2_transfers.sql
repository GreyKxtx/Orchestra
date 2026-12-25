CREATE TABLE transfers (
  id int NOT NULL AUTO_INCREMENT PRIMARY KEY,
  account_id int unsigned NOT NULL,
  amount decimal(10, 2) NOT NULL,
  FOREIGN KEY (account_id) REFERENCES accounts (id)
);
