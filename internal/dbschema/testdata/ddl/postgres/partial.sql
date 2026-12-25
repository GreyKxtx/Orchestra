CREATE TABLE base (id int PRIMARY KEY, at date);
CREATE TABLE copy AS SELECT * FROM base;
CREATE TABLE twin (LIKE base INCLUDING ALL, more text);
CREATE TABLE kid (extra int) INHERITS (base);
CREATE TABLE events (id int, at date) PARTITION BY RANGE (at);
CREATE TABLE events_2024 PARTITION OF events FOR VALUES FROM ('2024-01-01') TO ('2025-01-01');
