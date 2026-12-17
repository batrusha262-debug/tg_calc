-- Run as the database owner after migrating. Create the login and set
-- a strong unique password separately in the Supabase dashboard.
GRANT USAGE ON SCHEMA family TO tg_calc_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON family.devices TO tg_calc_app;
GRANT SELECT, INSERT, UPDATE ON family.limits TO tg_calc_app;
REVOKE INSERT ON family.expenses FROM tg_calc_app;
GRANT SELECT, INSERT (code, title, icon) ON family.categories TO tg_calc_app;
GRANT SELECT, INSERT (owner_id, request_id, amount, category, occurred_at, comment), UPDATE (canceled_at)
ON family.expenses TO tg_calc_app;
GRANT USAGE ON ALL SEQUENCES IN SCHEMA family TO tg_calc_app;
