ALTER TABLE runs
    ADD COLUMN state text NOT NULL DEFAULT 'READY' CHECK (state IN ('READY','RUNNING','PAUSED')),
    ADD COLUMN driver_count integer NOT NULL DEFAULT 0,
    ADD COLUMN orders_per_minute integer NOT NULL DEFAULT 0,
    ADD COLUMN seed bigint NOT NULL DEFAULT 0,
    ADD COLUMN tick bigint NOT NULL DEFAULT 0,
    ADD COLUMN checkpoint jsonb;

-- Keep historical trips and events from Stage 1, but start a clean simulation.
UPDATE runs SET archived_at=clock_timestamp() WHERE archived_at IS NULL;
INSERT INTO runs DEFAULT VALUES;

-- Reset and pause take an exclusive row lock. In-flight writes must finish
-- first, and a delayed worker can never assign a driver from an archived run.
CREATE FUNCTION guard_run() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE current_state text;
BEGIN
    SELECT state INTO current_state FROM runs
      WHERE id=NEW.run_id AND archived_at IS NULL FOR SHARE;
    IF current_state IS NULL THEN
        RAISE EXCEPTION 'RUN_CHANGED' USING ERRCODE='P0001';
    END IF;
    IF current_state <> 'RUNNING' AND to_jsonb(NEW)->>'status' IS DISTINCT FROM 'CANCELLED' THEN
        RAISE EXCEPTION 'NOT_RUNNING' USING ERRCODE='P0001';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER orders_run BEFORE INSERT OR UPDATE ON orders FOR EACH ROW EXECUTE FUNCTION guard_run();
CREATE TRIGGER drivers_run BEFORE INSERT OR UPDATE ON drivers FOR EACH ROW EXECUTE FUNCTION guard_run();
