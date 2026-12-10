-- New user role restricted to the ASUS warranty panel ("Gestor de Garantías").
ALTER TYPE user_role ADD VALUE IF NOT EXISTS 'GARANTIAS';
