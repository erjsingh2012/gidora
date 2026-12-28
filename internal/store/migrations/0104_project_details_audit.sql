-- Categories and pictures are administrative and appear in the administration log.
-- The log names a project's category, not only its ID.
CREATE OR REPLACE FUNCTION audit_name(kind text, field text, v text) RETURNS text LANGUAGE plpgsql STABLE AS $$
DECLARE
    source text := CASE
        WHEN field IN ('account_id','lead_account_id','owner','actor') THEN 'users'
        WHEN field = 'scheme_id' AND kind LIKE 'issue_type%' THEN 'issue_type_schemes'
        -- permission_grants belong to permission_schemes, and so on.
        WHEN field = 'scheme_id' THEN split_part(kind, '_', 1) || '_schemes'
        WHEN field LIKE '%\_scheme_id' THEN regexp_replace(field, '_id$', 's')
        ELSE CASE field WHEN 'group_id' THEN 'groups' WHEN 'role_id' THEN 'roles' WHEN 'project_id' THEN 'projects'
            WHEN 'workflow_id' THEN 'workflows' WHEN 'status_id' THEN 'statuses' WHEN 'type_id' THEN 'issue_types'
            WHEN 'default_type_id' THEN 'issue_types' WHEN 'field_id' THEN 'custom_fields' WHEN 'context_id' THEN 'field_contexts'
            WHEN 'screen_id' THEN 'screens' WHEN 'level_id' THEN 'security_levels'
            WHEN 'category_id' THEN 'project_categories' END END;
    found text;
BEGIN
    IF source IS NULL OR v IS NULL THEN RETURN NULL; END IF;
    IF source = 'users' THEN
        SELECT display_name INTO found FROM users WHERE account_id = v;
    ELSE
        EXECUTE format('SELECT name FROM %I WHERE id::text = %L', source, v) INTO found;
    END IF;
    RETURN nullif(audit_label(found), '');
END;
$$;

SELECT audit_table('projects','projects','id','name','key lead_account_id workflow_id workflow_scheme_id permission_scheme_id security_scheme_id issue_type_scheme_id notification_scheme_id type_screen_scheme_id priority_scheme_id category_id avatar_id archived_at file_limit','description url');
SELECT audit_table('projects','project_categories','id','name','','description');
-- Uploaded pictures: who owns them, never their bytes.
SELECT audit_table('projects','avatars','id',NULL,'project_id issue_type_id priority_id account_id','');
