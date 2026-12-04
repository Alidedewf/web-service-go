-- Назначает роль ADMIN уже зарегистрированному пользователю.
-- Сначала зарегистрируйте пользователя через POST /api/auth/register,
-- затем выполните (подставив его email):
--
--   docker exec -i library-postgres psql -U library -d library -v email=admin@example.com < scripts/make_admin.sql

UPDATE users SET role = 'ADMIN' WHERE email = lower(:'email');

SELECT id, username, email, role FROM users WHERE email = lower(:'email');
