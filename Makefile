APP_NAME ?= nebula
IMAGE ?= nebula:latest
NAMESPACE ?= nebula
DEPLOY_DIR := deploy
PACKAGE_DIR := $(DEPLOY_DIR)/package
BINARY := $(APP_NAME)
GOOS ?= linux
GOARCH ?= amd64
SQLITE_DB := data/nebulaDesk.db

.PHONY: build package docker-build deploy clean test init-sqlite

build:
	CGO_ENABLED=1 GOOS=$(GOOS) GOARCH=$(GOARCH) go build -ldflags "-s -w" -o bin/$(GOOS)_$(GOARCH)/$(BINARY) .

init-sqlite:
	go test ./tests -run TestImportSQLiteSchema -count=1

package: clean init-sqlite build
	mkdir -p $(PACKAGE_DIR)
	cp bin/$(GOOS)_$(GOARCH)/$(BINARY) $(PACKAGE_DIR)/$(BINARY)
	cp -R config document i18n public template $(PACKAGE_DIR)/
	mkdir -p $(PACKAGE_DIR)/data
	cp $(SQLITE_DB) $(PACKAGE_DIR)/$(SQLITE_DB)
	if [ -d code-server ]; then mkdir -p $(DEPLOY_DIR)/code-server; cp -R code-server/. $(DEPLOY_DIR)/code-server/; fi
	if [ -d nextcloud ]; then mkdir -p $(DEPLOY_DIR)/nextcloud; cp -R nextcloud/. $(DEPLOY_DIR)/nextcloud/; fi
	chmod +x $(PACKAGE_DIR)/$(BINARY)

docker-build: package
	docker build -f $(DEPLOY_DIR)/Dockerfile -t $(IMAGE) $(DEPLOY_DIR)

deploy:
	kubectl apply -f $(DEPLOY_DIR)/nebula.yaml

test:
	go test ./...

clean:
	rm -rf $(PACKAGE_DIR)
