-- ATMO stage 1. Add categories without recategorizing historical/custom rows,
-- rewriting jobs, changing roles, or replacing status IDs/default selections.
ALTER TABLE statuses DROP CONSTRAINT statuses_category_key_valid;
ALTER TABLE statuses ADD CONSTRAINT statuses_category_key_valid CHECK(category_key IN (
 'job:new','job:assigned','job:accepted','job:travel_time','job:on_site','job:in_progress','job:pending','job:completed','job:canceled','job:rejected',
 'project:new','project:in_progress','project:pending','project:completed','project:canceled',
 'estimate:draft','estimate:estimate','estimate:sent','estimate:accepted','estimate:rejected','estimate:completed',
 'invoice:draft','invoice:invoiced','invoice:sent','invoice:partially_paid','invoice:paid','invoice:void'));

-- Safe for existing and future bootstrap code that inserts the legacy six slots:
-- deferred category checks fill only missing slots after that code has finished.
-- Public SQL helper may also initialize a new empty job workflow explicitly.
CREATE OR REPLACE FUNCTION seed_atmo_job_categories(wid bigint) RETURNS void LANGUAGE plpgsql AS $$
DECLARE w status_workflows%ROWTYPE; item record; label text; suffix int;
BEGIN
 SELECT * INTO w FROM status_workflows WHERE id=wid AND object_type='job' FOR UPDATE;
 IF NOT FOUND THEN RETURN; END IF;
 FOR item IN SELECT * FROM (VALUES
  ('job:new','Новый','#3B82F6',1),
  ('job:assigned','Назначен','#6366F1',2),
  ('job:accepted','Принят','#8B5CF6',3),
  ('job:travel_time','В пути','#8B5CF6',4),
  ('job:on_site','На месте','#06B6D4',5),
  ('job:in_progress','В работе','#F59E0B',6),
  ('job:completed','Завершён','#10B981',7),
  ('job:canceled','Отменён','#EF4444',8),
  ('job:rejected','Отклонён','#EF4444',9),
  ('job:pending','Pending','#6B7280',10)
 ) AS defaults(key,name,color,ordinal) LOOP
  IF NOT EXISTS(SELECT 1 FROM statuses WHERE workflow_id=wid AND category_key=item.key) THEN
   -- A custom label may already occupy the standard Russian name in another
   -- category. Keep it untouched, and give the new default a distinct label.
   label := item.name; suffix := 1;
   WHILE EXISTS(SELECT 1 FROM statuses WHERE workflow_id=wid AND lower(btrim(name))=lower(btrim(label))) LOOP
    suffix := suffix+1; label := item.name || ' (' || suffix || ')';
   END LOOP;
   INSERT INTO statuses(company_id,workflow_id,name,color,sort_order,category_key,category_order,is_category_default)
   VALUES(w.company_id,w.id,label,item.color,item.ordinal,item.key,1,true);
  END IF;
 END LOOP;
END $$;

-- Include companies without a job workflow, without modifying their other data.
INSERT INTO status_workflows(company_id,name,object_type)
SELECT c.id,'Заявки','job' FROM companies c
WHERE NOT EXISTS(SELECT 1 FROM status_workflows w WHERE w.company_id=c.id AND w.object_type='job');
SELECT seed_atmo_job_categories(id) FROM status_workflows WHERE object_type='job';

-- Translate only recognized standard English DEFAULT labels. Never rename custom
-- labels, change categories, replace IDs, or collide with an existing custom name.
UPDATE statuses s SET name=m.ru
FROM status_workflows w, (VALUES
 ('job:new','new','Новый'),
 ('job:travel_time','travel time','В пути'),
 ('job:in_progress','in progress','В работе'),
 ('job:completed','completed','Завершён'),
 ('job:canceled','canceled','Отменён'),
 ('job:canceled','cancelled','Отменён')
) AS m(key,en,ru)
WHERE w.id=s.workflow_id AND w.object_type='job' AND s.is_category_default
 AND s.category_key=m.key AND lower(btrim(s.name))=m.en
 AND NOT EXISTS(SELECT 1 FROM statuses other WHERE other.workflow_id=s.workflow_id AND other.id<>s.id AND lower(btrim(other.name))=lower(m.ru));

CREATE OR REPLACE FUNCTION check_status_category_invariant(wid bigint,key text) RETURNS void LANGUAGE plpgsql AS $$
DECLARE typ text;
BEGIN
 SELECT object_type INTO typ FROM status_workflows WHERE id=wid;
 IF NOT EXISTS(SELECT 1 FROM statuses WHERE workflow_id=wid AND category_key=key) THEN
  RAISE EXCEPTION USING ERRCODE='23514',MESSAGE='category must retain at least one status';
 END IF;
 IF (SELECT count(*) FROM statuses WHERE workflow_id=wid AND category_key=key AND is_category_default)<>1 THEN
  RAISE EXCEPTION USING ERRCODE='23514',MESSAGE='category must have exactly one default status';
 END IF;
 IF (SELECT count(DISTINCT category_key) FROM statuses WHERE workflow_id=wid) <>
    (CASE typ WHEN 'job' THEN 10 WHEN 'project' THEN 5 ELSE 6 END) THEN
  RAISE EXCEPTION USING ERRCODE='23514',MESSAGE='workflow must contain every fixed category';
 END IF;
 IF typ='invoice' AND (SELECT count(*) FROM statuses WHERE workflow_id=wid)<>6 THEN
  RAISE EXCEPTION USING ERRCODE='23514',MESSAGE='invoice workflow must retain exactly six category slots';
 END IF;
END $$;

CREATE OR REPLACE FUNCTION enforce_status_category_invariants() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 -- Only insertion/bootstrap fills missing slots. A delete or category move
 -- must not silently recreate data or bypass the existing invariant.
 IF TG_OP='INSERT' THEN PERFORM seed_atmo_job_categories(NEW.workflow_id); END IF;
 IF TG_OP<>'INSERT' THEN PERFORM check_status_category_invariant(OLD.workflow_id,OLD.category_key); END IF;
 IF TG_OP<>'DELETE' AND (TG_OP='INSERT' OR NEW.workflow_id IS DISTINCT FROM OLD.workflow_id OR NEW.category_key IS DISTINCT FROM OLD.category_key) THEN
  PERFORM check_status_category_invariant(NEW.workflow_id,NEW.category_key);
 END IF;
 RETURN NULL;
END $$;

COMMENT ON FUNCTION seed_atmo_job_categories(bigint) IS 'ATMO additive job bootstrap. Retains existing categories/defaults/custom names and fills missing Russian lifecycle slots. Call after creating an empty workflow, or let deferred status invariants finish legacy bootstrap.';
