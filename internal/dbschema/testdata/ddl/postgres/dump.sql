\restrict abc'def
SET statement_timeout = 0;
CREATE EXTENSION IF NOT EXISTS "uuid-ossp" WITH SCHEMA public;
CREATE TYPE public.state AS ENUM ('new', 'done; or not');
CREATE FUNCTION public.touch() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN ALTER TABLE nothing ADD x int; RETURN NEW; END; $$;
CREATE TABLE public.users (
    id bigint NOT NULL,
    email character varying(255) DEFAULT 'a'::character varying NOT NULL,
    "createdAt" timestamp with time zone DEFAULT now() NOT NULL,
    tags text[] DEFAULT '{}'::text[],
    settings jsonb DEFAULT '{"a": 1}'::jsonb,
    state public.state DEFAULT 'new'::public.state
);
ALTER TABLE public.users OWNER TO app;
CREATE SEQUENCE public.users_id_seq START WITH 1;
ALTER TABLE ONLY public.users ALTER COLUMN id SET DEFAULT nextval('public.users_id_seq'::regclass);
CREATE TABLE audit.entries (
    id integer GENERATED ALWAYS AS IDENTITY,
    user_id bigint,
    total numeric(10, 2) GENERATED ALWAYS AS (1 + 2) STORED,
    CONSTRAINT entries_total_check CHECK ((total > (0)::numeric))
);
COPY public.users (id, email) FROM stdin;
1	it's; CREATE TABLE no (a int);
\.
ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_email_key UNIQUE (email);
CREATE INDEX "users_createdAt_idx" ON public.users USING btree ("createdAt" DESC NULLS LAST);
CREATE UNIQUE INDEX CONCURRENTLY users_low ON public.users USING btree (lower((email)::text)) WHERE (state = 'new'::public.state);
CREATE INDEX users_tags ON public.users USING gin (tags, settings jsonb_path_ops) WITH (fastupdate = off);
ALTER TABLE ONLY audit.entries
    ADD CONSTRAINT entries_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE NOT VALID;
COMMENT ON TABLE public.users IS 'people; CREATE TABLE no (a int)';
GRANT ALL ON TABLE public.users TO app;
