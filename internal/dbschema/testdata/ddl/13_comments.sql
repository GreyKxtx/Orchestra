/* a header; with a semicolon
   CREATE TABLE never (a);
*/
CREATE TABLE IF NOT EXISTS c ( -- the table
    id INTEGER /* the key */ PRIMARY KEY, -- , not a comma
    "desc" TEXT, /* , */
    text TEXT -- no comma after the last
) -- done
;
CREATE TABLE IF NOT EXISTS c (other TEXT);
-- the end
