-- 阶段 3 | 计划中（开工时移到 sql/ 顶层再执行）| goctl model 输入
-- 设计说明：docs/06-database.md §3；安全要求：docs/07-system-design.md §8。
-- 不建外键约束：由应用保证（阶段 4 拆服务后这些表归 userkey 服务所有）。

CREATE TABLE `users` (
  `id`                bigint unsigned NOT NULL AUTO_INCREMENT,
  `email`             varchar(254)    NOT NULL COMMENT '存小写去空格后的形式',
  `password_hash`     varchar(255)    NOT NULL COMMENT 'argon2id 或 bcrypt 编码串，永不存明文',
  `plan`              varchar(16)     NOT NULL DEFAULT 'free' COMMENT 'free | pro；额度在配置里，不在库里（D13）',
  `status`            varchar(16)     NOT NULL DEFAULT 'active' COMMENT 'active | disabled',
  `email_verified_at` datetime(3)     NULL,
  `created_at`        timestamp       NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`        timestamp       NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_email` (`email`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='开发者账号';

CREATE TABLE `api_keys` (
  `id`           bigint unsigned NOT NULL AUTO_INCREMENT,
  `user_id`      bigint unsigned NOT NULL,
  `name`         varchar(64)     NOT NULL DEFAULT '' COMMENT '用户自己起的备注名',
  `key_prefix`   char(12)        NOT NULL COMMENT '明文 key 中的公开查找段，可展示',
  `key_hash`     char(64)        NOT NULL COMMENT 'HMAC-SHA256(pepper, 完整 key) 的 hex',
  `status`       varchar(16)     NOT NULL DEFAULT 'active' COMMENT 'active | revoked',
  `last_used_at` datetime(3)     NULL     COMMENT '由用量落库任务异步更新，不在请求路径上写',
  `revoked_at`   datetime(3)     NULL,
  `created_at`   timestamp       NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`   timestamp       NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_key_prefix` (`key_prefix`),
  KEY `idx_user_status` (`user_id`, `status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='API key（只存哈希）';
