-- 阶段 1 | 已启用 | goctl model 输入
-- 表设计说明见 docs/06-database.md；规则见 docs/01-business-rules.md（R2、R3、R4）。
-- docker-compose 只在 MySQL 数据卷为空时自动执行本目录顶层的 *.sql（子目录 planned/ 不会执行）。

CREATE TABLE `fuel_price` (
  `id`             bigint unsigned NOT NULL AUTO_INCREMENT,
  `effective_date` date            NOT NULL COMMENT '价格生效日期（上游列 date），马来西亚日历日期，无时区',
  `series_type`    varchar(16)     NOT NULL COMMENT 'level | change_weekly（上游列 series_type）',
  `fuel_code`      varchar(32)     NOT NULL COMMENT '白名单见 docs/01 §2.1：ron95 ron97 diesel diesel_eastmsia ron95_budi95 ron95_skps diesel_skds diesel_budi',
  `value_rm`       decimal(8,2)    NOT NULL COMMENT 'level: RM/升；change_weekly: 相对上一期的 RM 变化（可为负）。入库前四舍五入到 2 位（R2）',
  `created_at`     timestamp       NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`     timestamp       NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_date_series_fuel` (`effective_date`, `series_type`, `fuel_code`),
  KEY `idx_fuel_series_date` (`fuel_code`, `series_type`, `effective_date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci
  COMMENT='燃油价长表：一个 (日期, 序列, 油品) 一行；上游空单元格不存行';

CREATE TABLE `ingest_run` (
  `id`                    bigint unsigned NOT NULL AUTO_INCREMENT,
  `dataset_id`            varchar(64)     NOT NULL COMMENT '如 fuelprice',
  `status`                varchar(16)     NOT NULL COMMENT 'success | unchanged | failed（R4、R5）',
  `started_at`            datetime(3)     NOT NULL COMMENT 'UTC',
  `finished_at`           datetime(3)     NOT NULL COMMENT 'UTC',
  `http_status`           smallint        NULL     COMMENT '最后一次上游响应码；304 = 未修改',
  `http_etag`             varchar(128)    NULL     COMMENT '上游 ETag，下次请求带 If-None-Match',
  `body_sha256`           char(64)        NULL     COMMENT '响应体哈希，ETag 之外的第二道变更检测',
  `rows_parsed`           int unsigned    NOT NULL DEFAULT 0 COMMENT '解析出的非空单元格数（长表行数）',
  `rows_inserted`         int unsigned    NOT NULL DEFAULT 0,
  `rows_updated`          int unsigned    NOT NULL DEFAULT 0 COMMENT '只统计值真的变了的行',
  `rows_unchanged`        int unsigned    NOT NULL DEFAULT 0,
  `rows_missing_upstream` int unsigned    NOT NULL DEFAULT 0 COMMENT '库里有、上游这次没有的行（不删除，只告警，R3）',
  `warnings`              varchar(1024)   NULL     COMMENT '如未知列名；不影响成功',
  `error_message`         varchar(1024)   NULL     COMMENT '失败原因（内部用，不对外）',
  PRIMARY KEY (`id`),
  KEY `idx_dataset_finished` (`dataset_id`, `finished_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci
  COMMENT='每次抓取一条运行记录';
