-- 阶段 5 | 计划中 | goctl model 输入
-- 每个数据集一张强类型表 + 一张数据集登记表（D15）。字段来自 2026-11-28 对真实接口的抽查，接入前按 docs/02 §4 清单复核。

CREATE TABLE `dataset` (
  `id`            varchar(64)   NOT NULL COMMENT '与 ingest_run.dataset_id 一致，如 fuelprice、cpi_headline、fx_rate、weather_forecast',
  `title`         varchar(128)  NOT NULL,
  `source_name`   varchar(128)  NOT NULL COMMENT '署名用，如 Ministry of Finance, Malaysia via data.gov.my',
  `source_url`    varchar(512)  NOT NULL,
  `license`       varchar(64)   NOT NULL COMMENT '如 CC BY 4.0',
  `frequency`     varchar(16)   NOT NULL COMMENT 'daily | weekly | monthly',
  `enabled`       tinyint(1)    NOT NULL DEFAULT 1,
  `created_at`    timestamp     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`    timestamp     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='数据集登记表（R9 署名信息的唯一来源）';

CREATE TABLE `cpi_index` (
  `id`          bigint unsigned NOT NULL AUTO_INCREMENT,
  `period`      date            NOT NULL COMMENT '月份，日固定为 01（上游 date）',
  `division`    varchar(8)      NOT NULL COMMENT 'overall 或 01–13（MCOICOP 大类）',
  `index_value` decimal(8,1)    NOT NULL COMMENT '指数，2010 = 100（上游 index）',
  `created_at`  timestamp       NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`  timestamp       NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_period_division` (`period`, `division`),
  KEY `idx_division_period` (`division`, `period`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='DOSM CPI（按大类，月度）';

CREATE TABLE `fx_rate` (
  `id`            bigint unsigned NOT NULL AUTO_INCREMENT,
  `rate_date`     date            NOT NULL,
  `session`       char(4)         NOT NULL COMMENT '0900 | 1130 | 1200 | 1700',
  `currency_code` char(3)         NOT NULL COMMENT 'ISO 4217',
  `unit`          int unsigned    NOT NULL COMMENT '报价单位（如 100 JPY）',
  `buying_rate`   decimal(12,4)   NULL,
  `selling_rate`  decimal(12,4)   NULL,
  `middle_rate`   decimal(12,4)   NULL COMMENT '上游可能为 null',
  `created_at`    timestamp       NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`    timestamp       NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_date_session_ccy` (`rate_date`, `session`, `currency_code`),
  KEY `idx_ccy_date` (`currency_code`, `rate_date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='BNM 汇率（以 RM 报价）';

CREATE TABLE `weather_forecast` (
  `id`                 bigint unsigned NOT NULL AUTO_INCREMENT,
  `location_id`        varchar(8)      NOT NULL COMMENT '如 St001；前缀 St/Rc/Ds/Tn/Dv 表示类型',
  `location_name`      varchar(128)    NOT NULL,
  `forecast_date`      date            NOT NULL,
  `morning_forecast`   varchar(128)    NOT NULL DEFAULT '',
  `afternoon_forecast` varchar(128)    NOT NULL DEFAULT '',
  `night_forecast`     varchar(128)    NOT NULL DEFAULT '',
  `summary_forecast`   varchar(128)    NOT NULL DEFAULT '',
  `summary_when`       varchar(32)     NOT NULL DEFAULT '',
  `min_temp`           tinyint         NULL COMMENT '摄氏度',
  `max_temp`           tinyint         NULL,
  `fetched_at`         datetime(3)     NOT NULL COMMENT 'UTC；同一天的预报每天会被重新发布并覆盖',
  `created_at`         timestamp       NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`         timestamp       NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_location_date` (`location_id`, `forecast_date`),
  KEY `idx_date` (`forecast_date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='MET Malaysia 7 天预报（只保留每个地点每天的最新一版）';
