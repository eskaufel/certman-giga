.PHONY: build test test-coverage fmt vet lint docker-build docker-push deploy clean deps test-integration

# Variables
IMAGE_NAME ?= certman-giga-webhook
IMAGE_TAG ?= latest
REGISTRY ?= localhost:5000

# Build the webhook binary
build:
	go build -o bin/webhook ./cmd/webhook

# Run tests
test:
	go test -v -race -coverprofile=coverage.out ./...

# Run tests with coverage report
test-coverage: test
	go tool cover -html=coverage.out -o coverage.html

# Format code
fmt:
	go fmt ./...

# Run go vet
vet:
	go vet ./...

# Run linter (requires golangci-lint)
lint:
	golangci-lint run --timeout=5m ./...

# Build Docker image
docker-build:
	docker build -t $(IMAGE_NAME):$(IMAGE_TAG) .

# Tag and push Docker image
docker-push: docker-build
	docker tag $(IMAGE_NAME):$(IMAGE_TAG) $(REGISTRY)/$(IMAGE_NAME):$(IMAGE_TAG)
	docker push $(REGISTRY)/$(IMAGE_NAME):$(IMAGE_TAG)

# Deploy to Kubernetes
deploy:
	kubectl apply -f deploy/rbac.yaml
	kubectl apply -f deploy/pki.yaml
	kubectl apply -f deploy/service.yaml
	kubectl apply -f deploy/deployment.yaml
	kubectl apply -f deploy/apiservice.yaml

# Clean build artifacts
clean:
	rm -rf bin/
	rm -f coverage.out coverage.html

# Install dependencies
deps:
	go mod download
	go mod tidy

# Run integration tests (requires test environment)
test-integration:
	go test -v -tags=integration ./...
