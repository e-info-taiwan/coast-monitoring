-- Retain newly issued codes for authenticated staff; never include them in audits/public APIs.
-- Existing hash-only codes remain valid and need one explicit rotation to become retrievable.
ALTER TABLE reef_check_activity ADD COLUMN code_value text;

-- The former recruitment setting is superseded by the activity category.
-- Keep legacy fields in existing JSON for historical traceability; current editors omit them.
UPDATE public_content SET data=jsonb_set(data,'{recruitment_type}','"reef_check"'::jsonb)
WHERE kind='activity' AND COALESCE(data->>'recruitment_type','') IN ('','public','internal');
-- Infer a parent only from an unambiguous existing site association.
WITH parents AS (
 SELECT c.id,min(s.reef_location_id) location_id
 FROM public_content c CROSS JOIN LATERAL jsonb_array_elements_text(CASE WHEN jsonb_typeof(c.data->'site_ids')='array' THEN c.data->'site_ids' ELSE '[]'::jsonb END) x(site_id)
 LEFT JOIN site s ON s.id::text=x.site_id WHERE c.kind='activity'
 GROUP BY c.id HAVING count(*)=count(s.reef_location_id) AND count(DISTINCT s.reef_location_id)=1
)
UPDATE public_content c SET data=c.data||jsonb_build_object('reef_location_id',p.location_id,'location',l.name)
FROM parents p JOIN reef_location l ON l.id=p.location_id WHERE c.id=p.id;
