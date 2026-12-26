.PHONY: help demo backend frontend check check-backend check-frontend metrics

help: ## Список команд
	@grep -hE '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F ':.*## ' '{printf "  make %-16s %s\n", $$1, $$2}'

frontend/node_modules: frontend/package-lock.json
	cd frontend && npm ci
	@touch $@

demo: frontend/node_modules ## Демо без сервера, на вымышленных данных
	cd frontend && npm run dev:demo

backend: ## Сервер, нужны DATABASE_URL и секреты JWT
	cd backend && go run .

frontend: frontend/node_modules ## Сайт с настоящим сервером
	cd frontend && npm run dev

check: check-backend check-frontend ## Всё, что проверяет CI

check-backend:
	cd backend && test -z "$$(gofmt -l .)" && go vet ./... && go test -race ./...

check-frontend: frontend/node_modules
	cd frontend && npm test && npm run build

metrics: ## Пересчитать качество разбора и графики README
	cd backend && QUALITY_REPORT=$(CURDIR)/docs/metrics.json go test ./quickadd -run TestQualityReport -count=1
	python3 scripts/charts.py
