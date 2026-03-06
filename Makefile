.PHONY: build run dev migrate clean

build:
	go build -o psim-core ./cmd/server/

run: build
	./psim-core

dev:
	go run ./cmd/server/

migrate:
	@for f in migrations/*.sql; do \
		echo "Running $$f..."; \
		docker exec -i pg_bevo psql -U authuser -d psimdb < "$$f"; \
	done

clean:
	rm -f psim-core
