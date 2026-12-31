BLOG_URL ?= http://localhost:8080

.PHONY: local-up local-down local-logs prod-up prod-down prod-logs pull-portfolio auth sync export backup test

local-up:
	docker compose -f docker-compose.local.yml up -d
	@echo "Local GoBlog running at http://localhost:8080/blog"

local-down:
	docker compose -f docker-compose.local.yml down

local-logs:
	docker compose -f docker-compose.local.yml logs -f

pull-portfolio:
	bash ./scripts/sync-portfolio.sh ./portfolio-dist

prod-up:
	docker compose up -d

prod-down:
	docker compose down

prod-logs:
	docker compose logs -f

auth:
	cd tools/blogsync && go run . auth --url "$(BLOG_URL)"

sync:
	cd tools/blogsync && go run . push --url "$(BLOG_URL)" ../../content/posts

export:
	docker compose exec goblog GoBlog --config ./config/config.yml export /app/data/exported

backup:
	bash ./scripts/backup-sqlite.sh ./backups

test:
	cd tools/blogsync && go test -v './...'
