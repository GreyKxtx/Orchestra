CREATE TABLE team (id serial PRIMARY KEY, name text UNIQUE, old_note text, "teamKind" int);
CREATE TABLE member (
    team_id int REFERENCES team ON DELETE SET NULL,
    nick text NOT NULL,
    PRIMARY KEY (team_id, nick)
);
CREATE INDEX ON member (nick);
ALTER TABLE team
    ADD COLUMN IF NOT EXISTS city text NOT NULL DEFAULT 'x',
    ADD COLUMN IF NOT EXISTS name text,
    DROP COLUMN old_note CASCADE,
    ALTER COLUMN "teamKind" TYPE bigint USING "teamKind"::bigint,
    ALTER "teamKind" SET NOT NULL,
    ALTER city DROP DEFAULT,
    ENABLE ROW LEVEL SECURITY;
ALTER TABLE team RENAME COLUMN "teamKind" TO kind;
ALTER TABLE team DROP CONSTRAINT team_name_key;
ALTER TABLE IF EXISTS team RENAME TO teams;
ALTER TABLE member RENAME CONSTRAINT member_team_id_fkey TO to_team;
ALTER TABLE member DROP CONSTRAINT to_team, ADD CONSTRAINT to_teams FOREIGN KEY (team_id) REFERENCES teams (id);
ALTER INDEX member_nick_idx RENAME TO by_nick;
ALTER TABLE IF EXISTS nobody ADD COLUMN x int;
DO $$ BEGIN
    ALTER TABLE "member" ADD CONSTRAINT "nick_once" UNIQUE ("nick");
EXCEPTION
    WHEN duplicate_object THEN null;
END $$;
CREATE TABLE brief (id uuid PRIMARY KEY DEFAULT gen_random_uuid());
CREATE TABLE brief_part (brief_id uuid REFERENCES brief(id));
DROP TABLE brief CASCADE;
CREATE POLICY own ON teams USING (id = 1);
