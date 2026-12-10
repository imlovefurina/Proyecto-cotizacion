# Variable for the environment mode 'production' or 'development'
APP_ENV ?= production

TMP_DIR := ./tmp
BUILD_DIR := ./build
CMD_DIR := ./cmd
VIEW_DIR := ./view
JS_DIR := $(VIEW_DIR)/js

GO_FILES := $(shell find . -path ./node_modules -prune -o -path $(VIEW_DIR) -prune -o -name '*.go' -print)
TEMPL_FILES := $(shell find $(VIEW_DIR) -name '*.templ')
TEMPL_GO_FILES = $(TEMPL_FILES:.templ=_templ.go)
JS_FILES := $(shell find $(JS_DIR) -name '*.js')

MAINJS_OUT := ./assets/static/js/main.js
TAILWINDCSS_OUT := ./assets/static/css/tailwind.css

TAILWINDCSS_LOG := tailwind.log

# Database migrations (go-migrate). init.sql is the untouched baseline schema;
# db/migrations/ holds only NEW schema changes applied on top of it.
MIGRATIONS_DIR := ./db/migrations
DB_HOST ?= db
DB_PORT ?= 5432
DB_USER ?= postgres
DATABASE_URL ?= postgres://$(DB_USER):$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)/$(DB_NAME)?sslmode=disable

$(TMP_DIR)/%: $(BUILD_DIR)/% $(MAINJS_OUT) $(TAILWINDCSS_OUT)
	touch "$@"

# The final build step
ifeq ($(APP_ENV),development)
$(BUILD_DIR)/%: $(GO_FILES) $(TEMPL_GO_FILES)
	go build -tags=dev -o "$@" "$(CMD_DIR)/$*"
else
$(BUILD_DIR)/%: $(GO_FILES) $(TEMPL_GO_FILES) $(MAINJS_OUT) $(TAILWINDCSS_OUT)
	go build -o "$@" "$(CMD_DIR)/$*"
endif

# Build step for templ source
%_templ.go: %.templ
	templ generate -f "$<"

# Build step for main.js
$(MAINJS_OUT): $(JS_FILES)
ifeq ($(APP_ENV),development)
	esbuild "$(JS_DIR)/main.js" --outfile="$@" --bundle
else
	esbuild "$(JS_DIR)/main.js" --outfile="$@" --bundle --minify
endif

# Build step for tailwind.css
$(TAILWINDCSS_OUT): $(TEMPL_FILES) tailwind.config.cjs tailwind.css
ifeq ($(APP_ENV),development)
	./scripts/tailwind.sh "$(TMP_DIR)" "$(TAILWINDCSS_LOG)"
else
	tailwindcss build -i tailwind.css -o "$@" --minify
endif
	touch "$@"

# Live reload
.PHONY: live
live:
ifeq ($(APP_ENV),development)
	mkdir -p "$(TMP_DIR)"
	tailwindcss build -i tailwind.css -o "$(TAILWINDCSS_OUT)" --watch=always &> "$(TMP_DIR)/$(TAILWINDCSS_LOG)" &
	node ./scripts/live-reload.cjs &
	air
else
	@echo "Must run with APP_ENV=development"
endif

.PHONY: clean
clean:
	@if [ -z "$(VIEW_DIR)" ] || [ -z "$(BUILD_DIR)" ]; then \
		echo "Error: VIEW_DIR or BUILD_DIR is not set."; \
		exit 1; \
	fi
	find "$(VIEW_DIR)" -type f -name '*_templ.go' -exec rm -f {} +
	rm -f "$(TAILWINDCSS_OUT)" "$(MAINJS_OUT)"
	rm -rf "$(BUILD_DIR)"
	rm -rf "$(TMP_DIR)"

# --- Database migrations (go-migrate) ---------------------------------------
# Create a new timestamped migration pair: make migrate-create name=add_foo
.PHONY: migrate-create
migrate-create:
	@if [ -z "$(name)" ]; then echo "Usage: make migrate-create name=<migration_name>"; exit 1; fi
	migrate create -ext sql -dir "$(MIGRATIONS_DIR)" -seq "$(name)"

# Apply all pending up migrations (or N: make migrate-up n=1)
.PHONY: migrate-up
migrate-up:
	migrate -path "$(MIGRATIONS_DIR)" -database "$(DATABASE_URL)" up $(n)

# Roll back migrations (default one step; make migrate-down n=2, or all=1)
.PHONY: migrate-down
migrate-down:
ifeq ($(all),1)
	migrate -path "$(MIGRATIONS_DIR)" -database "$(DATABASE_URL)" down -all
else
	migrate -path "$(MIGRATIONS_DIR)" -database "$(DATABASE_URL)" down $(or $(n),1)
endif

# Show the current migration version / dirty state
.PHONY: migrate-version
migrate-version:
	migrate -path "$(MIGRATIONS_DIR)" -database "$(DATABASE_URL)" version

# Force set the version (recover from a dirty state): make migrate-force v=1
.PHONY: migrate-force
migrate-force:
	@if [ -z "$(v)" ]; then echo "Usage: make migrate-force v=<version>"; exit 1; fi
	migrate -path "$(MIGRATIONS_DIR)" -database "$(DATABASE_URL)" force "$(v)"

.SECONDARY:

