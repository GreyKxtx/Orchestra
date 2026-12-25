/*!40101 SET NAMES utf8 */;
# made by a dump
DROP TABLE IF EXISTS `users`;
CREATE TABLE `users` (
  `id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL DEFAULT 'it\'s',
  `kind` enum('a','b,c') DEFAULT NULL COMMENT 'one; of, two',
  `changed` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `bio` text,
  `key` varchar(20) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_name` (`name`),
  KEY `by_kind` (`kind`,`changed`) USING BTREE,
  KEY `by_bio` (`bio`(10)),
  FULLTEXT KEY `words` (`bio`)
) ENGINE=InnoDB AUTO_INCREMENT=5 DEFAULT CHARSET=utf8mb4 COMMENT='people';
LOCK TABLES `users` WRITE;
INSERT INTO `users` VALUES (1,'O\'Neil;','a',NOW(),NULL,NULL);
UNLOCK TABLES;
CREATE TABLE `posts` (
  `id` bigint NOT NULL,
  `user_id` int(10) unsigned NOT NULL,
  key varchar(20),
  PRIMARY KEY (`id`),
  KEY (`user_id`),
  CONSTRAINT `posts_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB;
DELIMITER $$
CREATE TRIGGER t BEFORE INSERT ON posts FOR EACH ROW BEGIN SET NEW.id = 1; END$$
DELIMITER ;
CREATE TABLE `last` (`id` int);
