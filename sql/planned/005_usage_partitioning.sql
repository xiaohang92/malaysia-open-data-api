-- goctl:skip
-- 阶段 6 | 计划中 | 学习用：把 usage_daily 改成按月 RANGE 分区，过期数据用 DROP PARTITION 秒删。
-- 前提：usage_daily 的每个唯一键都含 day（003 已满足）。分区名与边界按实际上线月份改。
-- 运维：每月初建下个月分区（可放进 ingest/维护任务），保留 13 个月。

ALTER TABLE `usage_daily`
  PARTITION BY RANGE COLUMNS (`day`) (
    PARTITION p2027_01 VALUES LESS THAN ('2027-02-01'),
    PARTITION p2027_02 VALUES LESS THAN ('2027-03-01'),
    PARTITION p2027_03 VALUES LESS THAN ('2027-04-01'),
    PARTITION pmax     VALUES LESS THAN (MAXVALUE)
  );

-- 新增下个月分区（从 pmax 拆出来）：
-- ALTER TABLE usage_daily REORGANIZE PARTITION pmax INTO (
--   PARTITION p2027_04 VALUES LESS THAN ('2027-05-01'),
--   PARTITION pmax     VALUES LESS THAN (MAXVALUE));
-- 删除最旧的月份：
-- ALTER TABLE usage_daily DROP PARTITION p2027_01;
