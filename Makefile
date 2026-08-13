APP_NAME  := blog-comment-server
BUILD_DIR := build
LDFLAGS   := -s -w

.PHONY: build run clean install dev test

build:
	mkdir -p $(BUILD_DIR)
	CGO_ENABLED=1 go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(APP_NAME) .

run: build
	$(BUILD_DIR)/$(APP_NAME)

dev:
	go run .

clean:
	rm -rf $(BUILD_DIR)

install: build
	install -d /opt/$(APP_NAME)
	install -m 755 $(BUILD_DIR)/$(APP_NAME) /opt/$(APP_NAME)/
	install -m 644 config.json /opt/$(APP_NAME)/
	install -m 644 deploy/$(APP_NAME).service /etc/systemd/system/
	systemctl daemon-reload
	systemctl enable --now $(APP_NAME)

test:
	go test ./...
