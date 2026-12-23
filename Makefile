.PHONY: migrate-create test seed

.PHONY: generate
generate:
	bash scripts/generate-easyjson.sh

.PHONY: lint
lint:
	golangci-lint run ./...

migrate-create:
	docker run --rm -v $(CURDIR)/db/migrations:/migrations migrate/migrate create -ext sql -dir /migrations -seq $(name)

test:
	go test ./... -coverpkg=./... -covermode=atomic \
  	-coverprofile=coverage.out
	python3 scripts/filter-coverage.py coverage.out coverage.filtered.out
	mv coverage.filtered.out coverage.out

	go-test-coverage --config=.testcoverage.yml

API ?= http://localhost:8080

seed:
	python3 scripts/seed/seed_demo.py --api $(API) $(ARGS)

.PHONY: test-integration
test-integration:
	bash scripts/integration/run.sh


.PHONY: proto proto-auth proto-profile proto-chat proto-matching proto-onlineconf
proto: proto-auth proto-profile proto-chat proto-matching proto-onlineconf

proto-onlineconf:
	$(MAKE) -C services/onlineconf proto

proto-auth:
	$(MAKE) -C services/auth proto

proto-profile:
	$(MAKE) -C services/profile proto

proto-chat:
	$(MAKE) -C services/chat proto

proto-matching:
	$(MAKE) -C services/matching proto

.PHONY: run-auth run-profile run-gateway
run-auth:
	set -a && . ./services/auth/.env && set +a && go run ./services/auth/cmd

run-profile:
	set -a && . ./services/profile/.env && set +a && go run ./services/profile/cmd

run-gateway:
	set -a && . ./services/gateway/.env && set +a && go run ./services/gateway/cmd
