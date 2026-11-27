TFPLUGINDOCS := go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs@v0.25.0

.PHONY: build generate docs test testacc lint check install

build:
	go build ./...

# Regenerate resources.json and examples from spec/v3.2, then the registry docs.
generate:
	go run ./tools/specgen
	$(MAKE) docs

docs:
	$(TFPLUGINDOCS) generate --provider-name barracudawaf

test:
	go test ./... -race -cover -count=1

# Needs a real lab WAF; see internal/provider/acc_test.go.
testacc:
	TF_ACC=1 go test ./internal/provider -run TestAcc -v -timeout 30m

lint:
	gofmt -l . | (! grep .)
	go vet ./...
	golangci-lint run ./...

# Fails when generated files are stale.
check: lint test
	$(MAKE) generate
	git diff --exit-code -- internal/engine/resources.json examples docs/resources docs/index.md

install:
	go install .
