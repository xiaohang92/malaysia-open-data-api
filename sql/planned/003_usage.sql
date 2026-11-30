-- goctl:skip
-- 阶段 3 | 计划中 | 不交给 goctl：goctl model 不支持联合主键（v1.11.0 实测报 "unexpected join primary key"），
-- 这张表的 model 手写（只有批量 upsert 和按区间查询两种 SQL）。
-- 主键以 day 开头，是为了阶段 6 能按 day 分区（MySQL 要求分区列出现在每个唯一键里），见 005。

CREATE TABLE `usage_daily` (
  `day`        date            NOT NULL COMMENT '马来西亚日期（Asia/Kuala_Lumpur）',
  `api_key_id` bigint unsigned NOT NULL,
  `route`      varchar(32)     NOT NULL COMMENT '如 fuel.latest、fuel.history',
  `user_id`    bigint unsigned NOT NULL COMMENT '冗余，方便按用户汇总',
  `requests`   bigint unsigned NOT NULL DEFAULT 0 COMMENT '放行的请求数',
  `rejected`   bigint unsigned NOT NULL DEFAULT 0 COMMENT '被 429 拒绝的请求数',
  `updated_at` timestamp       NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`day`, `api_key_id`, `route`),
  KEY `idx_key_day` (`api_key_id`, `day`),
  KEY `idx_user_day` (`user_id`, `day`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci
  COMMENT='按日用量；Redis 计数后批量累加写入（D14），不是每个请求写一次';

-- 落库任务使用的写法（示意，MySQL 8.0.19+ 的行别名语法；VALUES() 写法已被标记为弃用）：
-- INSERT INTO usage_daily (day, api_key_id, route, user_id, requests, rejected)
-- VALUES (?, ?, ?, ?, ?, ?), (...)
-- AS new
-- ON DUPLICATE KEY UPDATE requests = usage_daily.requests + new.requests,
--                         rejected = usage_daily.rejected + new.rejected;
