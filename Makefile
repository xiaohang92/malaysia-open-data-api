.PHONY: help up down reset-db gen-api gen-model fmt-api run test test-integration smoke

# goctl model 的输入：sql/ 顶层里不含 "goctl:skip" 标记的文件（联合主键等 goctl 不支持的表手写 model）
MODEL_SQL := $(shell grep -L 'goctl:skip' sql/*.sql 2>/dev/null)
STYLE := go_zero

help:
	@echo "up | down | reset-db | gen-api | gen-model | fmt-api | run | test | test-integration | smoke"

up:
	docker compose up -d

down:
	docker compose down

reset-db:            ## 删除数据卷并重建（会丢本地数据），用于重新执行 sql/ 顶层迁移
	docker compose down -v && docker compose up -d

gen-api:
	goctl api go --api api/mydata.api --dir . --style $(STYLE)

# 阶段 2 起加 CACHE=1 生成带缓存的 model；之后要手动改 *_model.go 里的构造函数（docs/10 P5）
gen-model:
	@for f in $(MODEL_SQL); do echo "goctl model: $$f"; goctl model mysql ddl --src $$f --dir internal/model --style $(STYLE) $(if $(CACHE),-c,) || exit 1; done

fmt-api:
	goctl api format --dir api

run:
	go run . -f etc/mydata-api.yaml

test:
	go vet ./... && go test ./...

test-integration:
	go test -tags=integration ./internal/model -count=1

smoke:               ## 服务已启动时的冒烟测试
	curl -fsS localhost:8888/v1/health && echo
	curl -fsS 'localhost:8888/v1/fuel/latest?fuel=ron95,diesel' && echo
	curl -fsS 'localhost:8888/v1/fuel/history?fuel=ron95&page_size=3' && echo
