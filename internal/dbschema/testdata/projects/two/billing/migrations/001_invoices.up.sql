CREATE TABLE invoices (id uuid PRIMARY KEY, total numeric NOT NULL);
CREATE TABLE settings (name text PRIMARY KEY, value jsonb);
