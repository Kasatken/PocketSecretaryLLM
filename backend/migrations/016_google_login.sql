-- Вход через Google. google_sub здесь — чем человек входит; какой календарь подключён, по-прежнему
-- хранит user_google_calendar: это может быть другой аккаунт Google (например, рабочий).
ALTER TABLE users ADD COLUMN IF NOT EXISTS google_sub TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS users_google_sub_idx ON users (google_sub) WHERE google_sub IS NOT NULL;

-- Сессии, начатые раньше этого момента, не продлеваются.
ALTER TABLE users ADD COLUMN IF NOT EXISTS sessions_valid_after TIMESTAMPTZ NOT NULL DEFAULT 'epoch';

-- Удаление аккаунта: остальные таблицы уходят каскадом, а эта его запрещала бы.
ALTER TABLE smart_task_jobs DROP CONSTRAINT IF EXISTS smart_task_jobs_user_id_fkey;
ALTER TABLE smart_task_jobs ADD CONSTRAINT smart_task_jobs_user_id_fkey
  FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;
