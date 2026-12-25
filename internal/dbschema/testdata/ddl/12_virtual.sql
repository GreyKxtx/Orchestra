CREATE VIRTUAL TABLE docs USING fts5(title, body UNINDEXED, content='', tokenize = 'porter ascii');
CREATE VIRTUAL TABLE boxes USING rtree(id, min_x, max_x);
CREATE TABLE beside (id INTEGER PRIMARY KEY);
