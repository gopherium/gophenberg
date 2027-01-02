.PHONY: peers dev seed test test-race cover cover-app cover-sqlite cover-html mutate lint fmt generate outdated db-up db-down pot catalogs \
	translations \
	translations-push translations-retire \
	e2e e2e-build e2e-theme e2e-serve e2e-serve-mail e2e-db-reset e2e-seed e2e-reset bump bump-kit sdk-compat \
	brick-link brick-sync brick-pack brick-unlink keygen build-release release-archives release-store

# The root module packages make cover and make cover-app test, outside generated code, test helpers and SQLite.
BACKEND_COVERPKGS = $(shell go list ./... | grep -v -e /internal/postgres/db -e /internal/sqlite -e /internal/testdb -e /internal/content/contenttest -e /internal/media/mediatest -e /internal/cron/crontest -e /internal/pluginbuild/pluginbuildtest)
# The packages make cover-app tests, the program and the feature suite.
APP_COVERPKGS = $(filter %/cmd/gophenberg %/internal/app %/test/features,$(BACKEND_COVERPKGS))
# The backend packages make cover tests, all but those of make cover-app.
COVERPKGS = $(filter-out $(APP_COVERPKGS),$(BACKEND_COVERPKGS))
SQLITE_COVERPKGS = $(shell go list ./internal/sqlite/... | grep -v -e /internal/sqlite/db)

# Where a linked package's restore point is kept while it is linked.
BRICK_HELD = .brick-held

# The migration folders of both engines, whose new files raise the minimum version at a bump.
MIGRATION_DIRS = internal/postgres/migrations internal/sqlite/migrations

brick-link:
	@test -n "$(BRICK)" || { echo "usage: make brick-link BRICK=../some-package"; exit 1; }
	@test -f "$(BRICK)/package.json" || { echo "$(BRICK) holds no package.json"; exit 1; }
	@test ! -d $(BRICK_HELD) || { echo "a package is already linked, run make brick-unlink first"; exit 1; }
	mkdir -p $(BRICK_HELD)
	cp frontend/package.json pnpm-lock.yaml $(BRICK_HELD)/
	printf '%s\n' "$(abspath $(BRICK))" > $(BRICK_HELD)/path
	cd "$(BRICK)" && pnpm run build
	cd frontend && pnpm add "link:$(abspath $(BRICK))"
	@echo "linked $(abspath $(BRICK)), run make brick-sync after editing it"

brick-sync:
	@test -d $(BRICK_HELD) || { echo "no package is linked"; exit 1; }
	cd "$$(cat $(BRICK_HELD)/path)" && pnpm run build
	@echo "rebuilt, the consumer reads it without reinstalling"

brick-pack:
	@test -n "$(BRICK)" || { echo "usage: make brick-pack BRICK=../some-package"; exit 1; }
	@test ! -d $(BRICK_HELD) || { echo "a package is already linked, run make brick-unlink first"; exit 1; }
	mkdir -p $(BRICK_HELD)
	cp frontend/package.json pnpm-lock.yaml $(BRICK_HELD)/
	printf '%s\n' "$(abspath $(BRICK))" > $(BRICK_HELD)/path
	cd "$(BRICK)" && pnpm run build && npm pack --pack-destination "$(CURDIR)/$(BRICK_HELD)"
	cd frontend && pnpm add "file:$$(ls $(CURDIR)/$(BRICK_HELD)/*.tgz | head -1)"
	@echo "installed the packed package, which is what a publish would ship"

brick-unlink:
	@test -d $(BRICK_HELD) || { echo "no package is linked"; exit 1; }
	cp $(BRICK_HELD)/package.json frontend/package.json
	cp $(BRICK_HELD)/pnpm-lock.yaml pnpm-lock.yaml
	rm -rf $(BRICK_HELD)
	pnpm install
	@echo "restored the published package"

bump:
	@test -n "$(V)" || (echo "usage: make bump V=0.2.0" && exit 1)
	@sdk="$$(GOWORK=off go list -m -f '{{.Version}}' github.com/gopherium/gophenberg/sdk)" && \
		{ git rev-parse -q --verify "refs/tags/sdk/$$sdk" >/dev/null || \
		{ echo "go.mod requires the sdk at $$sdk, but sdk/$$sdk carries no tag. Tag it, or fetch the tags, before bumping."; exit 1; }; } && \
		{ git diff --quiet "refs/tags/sdk/$$sdk" -- 'sdk/*.go' sdk/go.mod ':(exclude)sdk/sdktest' && \
		test -z "$$(git ls-files --others --exclude-standard -- 'sdk/*.go' ':(exclude)sdk/sdktest')" || \
		{ echo "the sdk changed since sdk/$$sdk, in a commit or in the working files. Tag a new sdk version and require it in go.mod before bumping."; exit 1; }; }
	@current="$$(cat internal/version/VERSION)" && \
		{ git rev-parse -q --verify "refs/tags/v$$current" >/dev/null || \
		{ echo "internal/version/VERSION is $$current, but v$$current carries no tag. Tag that release, or fetch the tags, before bumping."; exit 1; }; } && \
		{ test -z "$$(git diff --name-only --diff-filter=A "refs/tags/v$$current" -- $(MIGRATION_DIRS))$$(git ls-files --others --exclude-standard -- $(MIGRATION_DIRS))" || \
		{ printf '%s\n' "$(V)" > internal/version/MINIMUM_VERSION && echo "a migration joined since v$$current, so the minimum version is now $(V)"; }; }
	printf '%s\n' "$(V)" > internal/version/VERSION

bump-kit:
	@test -n "$(V)" || (echo "usage: make bump-kit V=0.2.0" && exit 1)
	@current="$$(node -p "require('./sdk/astro/package.json').version")" && \
		{ git rev-parse -q --verify "refs/tags/astro@$$current" >/dev/null || \
		{ echo "astro@$$current carries no tag. Release it, or fetch the tags, before bumping the kit."; exit 1; }; }
	cd sdk/astro && npm version "$(V)" --no-git-tag-version --allow-same-version

# The PBKDF2 rounds make keygen seals a root key file with.
RELEASE_KEY_ITERATIONS ?= 600000
# The root key file make keygen writes, with its public key beside it.
ROOT_KEY ?=
# The file whose first line seals the root key.
ROOT_KEY_PASSPHRASE_FILE ?= /dev/stdin

keygen:
	@test -n "$(ROOT_KEY)" || { printf '%s\n' 'usage: read -rs pass && printf "%s\n" "$$pass" | make keygen ROOT_KEY=root1.pem && unset pass'; exit 1; }
	go run ./cmd/releasetool keygen -curve p256 -out "$(ROOT_KEY)" -public "$(basename $(ROOT_KEY)).pub.pem" \
		-passphrase-file "$(ROOT_KEY_PASSPHRASE_FILE)" -iterations "$(RELEASE_KEY_ITERATIONS)"

# The folder make build-release writes each platform's binary into, as <os>_<arch>/gophenberg.
RELEASE_DIR ?= dist
# The platform of the machine running make, as os/arch.
RELEASE_HOST = $(shell go env GOOS)/$(shell go env GOARCH)
# The platforms make build-release builds, as os/arch, the machine's own unless named.
RELEASE_PLATFORMS ?= $(RELEASE_HOST)
# The platforms a release publishes, as os/arch, each packed by make release-archives.
RELEASE_TARGETS ?= linux/amd64 linux/arm64 darwin/arm64
# The build stamp written into release binaries, which only the release workflow sets, to official.
RELEASE_STAMP ?=
# The commit written into release binaries.
RELEASE_COMMIT ?=
# The time every archive entry carries, as Unix seconds, the last commit's unless named.
RELEASE_EPOCH ?= $(shell git log -1 --format=%ct)
# The address a release's notes are read at, before its tag.
RELEASE_NOTES_URL ?= https://github.com/gopherium/gophenberg/releases/tag
# The package whose variables carry the build stamp, the commit and the build name.
VERSION_PACKAGE = github.com/gopherium/gophenberg/internal/version
# The GNU tar that packs the files of a release, such as gtar on macOS.
TAR ?= tar
# Stops a target that packs when TAR is not GNU tar.
GNU_TAR_CHECK = $(TAR) --version 2>/dev/null | grep -q 'GNU tar' || \
	{ echo "make $@ needs GNU tar, so install it and run make $@ TAR=gtar"; exit 1; }
# The tar command that packs the same files into the same bytes every time.
RELEASE_TAR = $(TAR) --sort=name --owner=0 --group=0 --numeric-owner --mtime=@$(RELEASE_EPOCH) \
	--mode='a+rX,u+w,go-w' --use-compress-program='gzip -n'

build-release:
	pnpm --filter @gophenberg/frontend build
	rm -rf internal/webui/dist
	cp -R frontend/dist internal/webui/dist
	go test -tags embedweb ./internal/webui
	for platform in $(RELEASE_PLATFORMS); do \
		os=$${platform%/*}; arch=$${platform#*/}; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -tags embedweb -trimpath -buildvcs=false -gcflags=all=-dwarf=false \
			-ldflags="-s -w -buildid= -X $(VERSION_PACKAGE).stamp=$(RELEASE_STAMP) \
			-X $(VERSION_PACKAGE).commit=$(RELEASE_COMMIT) -X $(VERSION_PACKAGE).buildName=" \
			-o "$(RELEASE_DIR)/$${os}_$${arch}/gophenberg" ./cmd/gophenberg || exit 1; \
	done

release-archives:
	@$(GNU_TAR_CHECK)
	$(MAKE) build-release RELEASE_PLATFORMS="$(sort $(RELEASE_TARGETS) $(RELEASE_HOST))"
	about="$$("$(RELEASE_DIR)/$$(go env GOOS)_$$(go env GOARCH)/gophenberg" about -json)" && \
	version="$$(printf '%s' "$$about" | jq -r .version)" && \
	rm -f $(foreach target,$(RELEASE_TARGETS),"$(RELEASE_DIR)/gophenberg_$${version}_$(subst /,_,$(target)).tar.gz") && \
	for platform in $(RELEASE_TARGETS); do \
		folder="$(RELEASE_DIR)/$${platform%/*}_$${platform#*/}"; \
		printf '%s' "$$about" | jq --arg platform "$$platform" --arg notes "$(RELEASE_NOTES_URL)/v$$version" \
			'. + {platform: $$platform, notes: $$notes}' > "$$folder/release.json" && \
		cp LICENSE NOTICE "$$folder/" && rm -rf "$$folder/LICENSES" && \
		go run ./cmd/licensetool -program "$$folder/gophenberg" -out "$$folder/LICENSES" && \
		$(RELEASE_TAR) -C "$$folder" \
			-cf "$(RELEASE_DIR)/gophenberg_$${version}_$${platform%/*}_$${platform#*/}.tar.gz" \
			LICENSE LICENSES NOTICE gophenberg release.json || exit 1; \
	done

release-store: $(filter build-release release-archives,$(MAKECMDGOALS))
	@test "$$(go env GOOS)" = linux || { echo "make release-store runs on Linux only"; exit 1; }
	@$(GNU_TAR_CHECK)
	platform="linux_$$(go env GOARCH)" && program="$(RELEASE_DIR)/$$platform/gophenberg" && \
	{ test -f "$$program" || { echo "$$program is missing, so run make build-release first"; exit 1; }; } && \
	about="$$("$$program" about -json)" && version="$$(printf '%s' "$$about" | jq -r .version)" && \
	store="$(RELEASE_DIR)/gophenberg-store_$${version}_$$platform" && archive="$$store.tar.gz" && \
	rm -rf "$$store" "$$archive" "$$archive.partial" && \
	go run ./cmd/storetool -program "$$program" -out "$$store" && \
	go run ./cmd/licensetool -program "$$program" -out "$$store/LICENSES" && \
	cp LICENSE NOTICE "$$store/" && \
	{ $(RELEASE_TAR) -C "$$store" -cf "$$archive.partial" $$(ls "$$store") && mv "$$archive.partial" "$$archive" || \
		{ rm -f "$$archive.partial"; exit 1; }; }

SDK_BASE ?=
SDK_BREAK_LABELED ?= false
APIDIFF ?= $(shell GOWORK=off go tool -n apidiff)

sdk-compat:
	@test -n "$(SDK_BASE)" || { echo "usage: make sdk-compat SDK_BASE=../base/sdk"; exit 1; }
	@apidiff="$(APIDIFF)" && module="$$(cd sdk && GOWORK=off go list -m)" && \
		base="$$(mktemp)" && trap 'rm -f "$$base"' EXIT && \
		(cd "$(SDK_BASE)" && GOWORK=off "$$apidiff" -m -w "$$base" "$$module") && \
		broken="$$(cd sdk && GOWORK=off "$$apidiff" -m -incompatible "$$base" "$$module")" && \
		if [ -z "$$broken" ]; then echo "the sdk keeps compatibility with $(SDK_BASE)"; exit 0; fi && \
		printf '%s\n' "$$broken" && \
		version="$$(GOWORK=off go list -m -f '{{.Version}}' "$$module")" && \
		case "$(SDK_BREAK_LABELED):$$version" in \
		true:v0.*) echo "the sdk breaks compatibility, allowed by the sdk-break label below 1.0" ;; \
		*) echo "the sdk at $$version breaks compatibility. Below 1.0 a maintainer can allow it with the sdk-break label."; exit 1 ;; \
		esac

dev: db-up
	go run ./cmd/gophenberg serve

seed: db-up
	go run ./cmd/gophenberg seed -yes

test:
	go test ./...
	GOWORK=off go -C sdk test ./...
	GOWORK=off go -C sdk/sdktest test ./...

test-race:
	go test -race ./...
	GOWORK=off go -C sdk test -race ./...
	GOWORK=off go -C sdk/sdktest test -race ./...

peers:
	pnpm peers check

lint:
	golangci-lint run
	cd sdk && GOWORK=off golangci-lint run
	cd sdk/sdktest && GOWORK=off golangci-lint run
	go run ./cmd/doclint

pot:
	node frontend/scripts/write-pot.ts

translations:
	node --env-file-if-exists=.env frontend/scripts/sync-translations.ts

translations-push:
	node --env-file-if-exists=.env frontend/scripts/push-translations.ts

translations-retire:
	node --env-file-if-exists=.env frontend/scripts/retire-translations.ts

catalogs:
	node frontend/scripts/write-catalogs.ts

fmt:
	golangci-lint fmt

generate:
	go run ./cmd/pluginwire
	go tool sqlc generate

COVERDATA = .covdata

GOTESTFLAGS ?=

cover:
	rm -rf $(COVERDATA)
	mkdir -p $(COVERDATA)/bin $(COVERDATA)/counters
	go build -cover -covermode=atomic -coverpkg=./cmd/... -o $(COVERDATA)/bin \
		./cmd/doclint ./cmd/licensetool ./cmd/pluginwire ./cmd/releasetool ./cmd/storetool
	GOPHENBERG_COVER_BINDIR=$(CURDIR)/$(COVERDATA)/bin \
	GOPHENBERG_COVER_GOCOVERDIR=$(CURDIR)/$(COVERDATA)/counters \
	go test -cover -covermode=atomic $(GOTESTFLAGS) $(COVERPKGS) -args -test.gocoverdir=$(CURDIR)/$(COVERDATA)/counters
	GOWORK=off go -C sdk test -cover -covermode=atomic $(GOTESTFLAGS) ./... -args -test.gocoverdir=$(CURDIR)/$(COVERDATA)/counters
	GOWORK=off go -C sdk/sdktest test -cover -covermode=atomic $(GOTESTFLAGS) ./... \
		-args -test.gocoverdir=$(CURDIR)/$(COVERDATA)/counters
	@echo "=== merged unit + binary coverage ==="
	go tool covdata percent -i=$(COVERDATA)/counters
	@echo
	@go tool covdata textfmt -i=$(COVERDATA)/counters -o $(COVERDATA)/cover.out
	@go tool cover -func=$(COVERDATA)/cover.out | tail -1

APP_COVERDATA = $(COVERDATA)/app

cover-app:
	rm -rf $(APP_COVERDATA)
	mkdir -p $(APP_COVERDATA)/bin $(APP_COVERDATA)/counters
	go build -cover -covermode=atomic -coverpkg=./cmd/gophenberg,./internal/app/... -o $(APP_COVERDATA)/bin/ \
		./cmd/gophenberg
	GOPHENBERG_COVER_BINDIR=$(CURDIR)/$(APP_COVERDATA)/bin \
	GOPHENBERG_COVER_GOCOVERDIR=$(CURDIR)/$(APP_COVERDATA)/counters \
	go test -cover -covermode=atomic $(GOTESTFLAGS) $(APP_COVERPKGS) \
		-args -test.gocoverdir=$(CURDIR)/$(APP_COVERDATA)/counters
	@echo "=== app coverage, unit + binary ==="
	go tool covdata percent -i=$(APP_COVERDATA)/counters
	@echo
	@go tool covdata textfmt -i=$(APP_COVERDATA)/counters -o $(APP_COVERDATA)/cover.out
	@go tool cover -func=$(APP_COVERDATA)/cover.out | tail -1

cover-html: cover
	go tool cover -html=$(COVERDATA)/cover.out

SQLITE_COVERDATA = $(COVERDATA)/sqlite

cover-sqlite:
	rm -rf $(SQLITE_COVERDATA)
	mkdir -p $(SQLITE_COVERDATA)/counters
	go test -cover -covermode=atomic $(GOTESTFLAGS) $(SQLITE_COVERPKGS) \
		-args -test.gocoverdir=$(CURDIR)/$(SQLITE_COVERDATA)/counters
	@echo "=== SQLite coverage ==="
	go tool covdata percent -i=$(SQLITE_COVERDATA)/counters
	@echo
	@go tool covdata textfmt -i=$(SQLITE_COVERDATA)/counters -o $(SQLITE_COVERDATA)/cover.out
	@go tool cover -func=$(SQLITE_COVERDATA)/cover.out | tail -1

MUTATE_PKG ?= .
MUTATE_FLAGS ?=
MUTATE_SDK_FLAGS ?=
MUTATE_VMEM ?= 12582912
MUTATE_SDK_TIMEOUT_COEFFICIENT ?= 10
MUTATE_SDKTEST_FLAGS ?=
MUTATE_SDKTEST_TIMEOUT_COEFFICIENT ?= 10
MUTATE_REPORT = $(CURDIR)/reports/mutation/gremlins.json
MUTATE_SDK_REPORT = $(CURDIR)/reports/mutation/gremlins-sdk.json
MUTATE_SDKTEST_REPORT = $(CURDIR)/reports/mutation/gremlins-sdktest.json

mutate: db-up
	mkdir -p $(dir $(MUTATE_REPORT))
	work="$$(mktemp -d)" && trap 'pkill -KILL -f "$$work/"; chmod -R u+w "$$work"; rm -rf "$$work"' EXIT && \
		mkdir "$$work/src" "$$work/tmp" && \
		git ls-files -z --cached --others --exclude-standard | tar --null -T - -cf - | tar -xf - -C "$$work/src" && \
		if [ -f .env ]; then cp .env "$$work/src/.env"; fi && \
		cp -R .git "$$work/src/.git" && cd "$$work/src" && ulimit -v $(MUTATE_VMEM) && \
		TMPDIR="$$work/tmp" GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=diff.noprefix GIT_CONFIG_VALUE_0=false \
		go tool gremlins unleash -o $(MUTATE_REPORT) $(MUTATE_FLAGS) $(MUTATE_PKG) && \
		gremlins="$$(go tool -n gremlins)" && cd sdk && TMPDIR="$$work/tmp" "$$gremlins" unleash \
		--config ../.gremlins.yaml --timeout-coefficient $(MUTATE_SDK_TIMEOUT_COEFFICIENT) -o $(MUTATE_SDK_REPORT) \
		$(MUTATE_SDK_FLAGS) . && cd sdktest && TMPDIR="$$work/tmp" "$$gremlins" unleash \
		--config ../../.gremlins.yaml --timeout-coefficient $(MUTATE_SDKTEST_TIMEOUT_COEFFICIENT) \
		-o $(MUTATE_SDKTEST_REPORT) $(MUTATE_SDKTEST_FLAGS) .

export E2E_ENGINE ?= postgres
export E2E_SQLITE_DIR ?= $(CURDIR)/.e2e-sqlite
# Stops make when E2E_SQLITE_DIR names no folder, and is empty otherwise.
E2E_SQLITE_DIR_CHECK = $(if $(strip $(E2E_SQLITE_DIR)),,$(error E2E_SQLITE_DIR must name a folder when E2E_ENGINE is sqlite))
E2E_SQLITE_ABSOLUTE_DIR = $(E2E_SQLITE_DIR_CHECK)$(if $(filter /%,$(firstword $(E2E_SQLITE_DIR))),$(E2E_SQLITE_DIR),$(CURDIR)/$(E2E_SQLITE_DIR))
# The SQLite e2e database and the files and folders the site keeps beside it.
E2E_SQLITE_FILES = site.db site.db-wal site.db-shm site.db-journal site.db.migrate.lock site.db.backups
E2E_DB ?= gophenberg_e2e
ifeq ($(E2E_ENGINE),sqlite)
E2E_DATABASE_URL = sqlite:$(E2E_SQLITE_ABSOLUTE_DIR)/site.db
E2E_DB_UP =
else ifeq ($(E2E_ENGINE),postgres)
E2E_DATABASE_URL ?= postgres://postgres:gophenberg@localhost:5435/$(E2E_DB)?sslmode=disable
E2E_DB_UP = db-up
else
$(error E2E_ENGINE must be postgres or sqlite, got $(E2E_ENGINE))
endif
E2E_EMAIL ?= e2e@example.com
E2E_NAME ?= Grace Hopper
E2E_PROOF_EMAIL ?= proof@example.com
E2E_PROOF_NAME ?= Ada Lovelace
E2E_PASSWORD ?= correct horse battery
E2E_THEMES_DIR ?= $(CURDIR)/.e2e-themes
E2E_THEME ?= starter
E2E_ARCHIVE_DIR ?= $(CURDIR)/.e2e-archive
E2E_UPLOAD_THEME ?= driftwood
E2E_UPLOAD_VERSION ?= 9.9.9
E2E_STALE_THEME ?= millpond
E2E_STALE_KIT ?= 0.1.0
E2E_MEDIA_DIR ?= $(CURDIR)/.e2e-media
E2E_DEFAULT_ROLE ?= editor
E2E_MAIL_ADDR ?= localhost:8082
E2E_MAIL_URL ?= http://$(E2E_MAIL_ADDR)
E2E_SMTP_PORT ?= 4793
E2E_SMTP_FROM ?= gophenberg@example.com

e2e-build: build-release
	pnpm --filter @gophenberg/theme-starter build
	cp "$(RELEASE_DIR)/$$(go env GOOS)_$$(go env GOARCH)/gophenberg" gophenberg

e2e-theme: e2e-build
	rm -rf $(E2E_THEMES_DIR)
	mkdir -p $(E2E_THEMES_DIR)/$(E2E_THEME)
	cp -R test/theme/dist/server test/theme/dist/client test/theme/dist/theme.json \
		$(E2E_THEMES_DIR)/$(E2E_THEME)/

e2e-archive: e2e-build
	rm -rf $(E2E_ARCHIVE_DIR)
	mkdir -p $(E2E_ARCHIVE_DIR)/$(E2E_UPLOAD_THEME)
	cp -R test/theme/dist/server test/theme/dist/client \
		$(E2E_ARCHIVE_DIR)/$(E2E_UPLOAD_THEME)/
	printf '{"name":"%s","version":"%s","kit":"%s"}\n' \
		"$(E2E_UPLOAD_THEME)" "$(E2E_UPLOAD_VERSION)" \
		"$$(node -p "require('./test/theme/dist/theme.json').kit")" \
		> $(E2E_ARCHIVE_DIR)/$(E2E_UPLOAD_THEME)/theme.json
	cd $(E2E_ARCHIVE_DIR)/$(E2E_UPLOAD_THEME) && \
		zip -qr ../$(E2E_UPLOAD_THEME).zip theme.json server client
	mkdir -p $(E2E_ARCHIVE_DIR)/$(E2E_STALE_THEME)
	cp -R test/theme/dist/server test/theme/dist/client \
		$(E2E_ARCHIVE_DIR)/$(E2E_STALE_THEME)/
	printf '{"name":"%s","version":"%s","kit":"%s"}\n' \
		"$(E2E_STALE_THEME)" "$(E2E_UPLOAD_VERSION)" "$(E2E_STALE_KIT)" \
		> $(E2E_ARCHIVE_DIR)/$(E2E_STALE_THEME)/theme.json
	cd $(E2E_ARCHIVE_DIR)/$(E2E_STALE_THEME) && \
		zip -qr ../$(E2E_STALE_THEME).zip theme.json server client

e2e-media:
	rm -rf $(E2E_MEDIA_DIR)
	mkdir -p $(E2E_MEDIA_DIR)

e2e-serve: $(E2E_DB_UP) e2e-theme e2e-media
	GOPHENBERG_DATABASE_URL="$(E2E_DATABASE_URL)" \
		GOPHENBERG_SUPERUSER_POLICY=warn \
		GOPHENBERG_THEMES_DIR="$(E2E_THEMES_DIR)" \
		GOPHENBERG_MEDIA_DIR="$(E2E_MEDIA_DIR)" \
		GOPHENBERG_DEFAULT_ROLE="$(E2E_DEFAULT_ROLE)" \
		GOPHENBERG_UPDATE_CHECKS=false \
		GOPHENBERG_PUBLIC_URL= \
		GOPHENBERG_SMTP_HOST= \
		GOPHENBERG_SMTP_PORT= \
		GOPHENBERG_SMTP_USERNAME= \
		GOPHENBERG_SMTP_PASSWORD= \
		GOPHENBERG_SMTP_FROM= \
		GOPHENBERG_SMTP_TLS= \
		GOPHENBERG_MAIL_TEMPLATE_DIR= \
		./gophenberg serve

e2e-serve-mail: $(E2E_DB_UP)
	test -x ./gophenberg || { echo "./gophenberg is missing, run make e2e-build first" >&2; exit 1; }
	GOPHENBERG_DATABASE_URL="$(E2E_DATABASE_URL)" \
		GOPHENBERG_ADDR="$(E2E_MAIL_ADDR)" \
		GOPHENBERG_PUBLIC_URL="$(E2E_MAIL_URL)" \
		GOPHENBERG_SMTP_HOST=127.0.0.1 \
		GOPHENBERG_SMTP_PORT="$(E2E_SMTP_PORT)" \
		GOPHENBERG_SMTP_USERNAME= \
		GOPHENBERG_SMTP_PASSWORD= \
		GOPHENBERG_SMTP_FROM="$(E2E_SMTP_FROM)" \
		GOPHENBERG_SMTP_TLS=none \
		GOPHENBERG_MAIL_TEMPLATE_DIR= \
		GOPHENBERG_SUPERUSER_POLICY=warn \
		GOPHENBERG_DEFAULT_ROLE="$(E2E_DEFAULT_ROLE)" \
		GOPHENBERG_UPDATE_CHECKS=false \
		./gophenberg serve

e2e-db-reset: $(E2E_DB_UP)
ifeq ($(E2E_ENGINE),sqlite)
	rm -rf $(foreach entry,$(E2E_SQLITE_FILES),"$(E2E_SQLITE_ABSOLUTE_DIR)/$(entry)")
	mkdir -p "$(E2E_SQLITE_ABSOLUTE_DIR)"
	touch "$(E2E_SQLITE_ABSOLUTE_DIR)/site.db"
else
	docker compose exec -T postgres psql -U postgres -v ON_ERROR_STOP=1 \
		-c "DROP DATABASE IF EXISTS $(E2E_DB) WITH (FORCE)" \
		-c "CREATE DATABASE $(E2E_DB)"
endif

e2e-seed: $(E2E_DB_UP) e2e-build
	printf '%s\n' "$(E2E_PASSWORD)" | \
		GOPHENBERG_DATABASE_URL="$(E2E_DATABASE_URL)" ./gophenberg account:create-admin \
		-email "$(E2E_EMAIL)" -name "$(E2E_NAME)" -role admin
	printf '%s\n' "$(E2E_PASSWORD)" | \
		GOPHENBERG_DATABASE_URL="$(E2E_DATABASE_URL)" ./gophenberg account:create-admin \
		-email "$(E2E_PROOF_EMAIL)" -name "$(E2E_PROOF_NAME)" -role admin
	GOPHENBERG_DATABASE_URL="$(E2E_DATABASE_URL)" ./gophenberg seed -yes

e2e-reset: e2e-db-reset e2e-seed

e2e: e2e-reset e2e-archive
	pnpm --filter @gophenberg/e2e exec playwright test

outdated:
	@echo "=== direct Go modules with updates ==="
	@go list -m -u -f '{{if and (not .Indirect) .Update}}  {{.Path}}: {{.Version}} -> {{.Update.Version}}{{end}}' all 2>/dev/null | grep . || echo "  (all current)"
	@echo "=== pinned tools to review by hand ==="
	@echo "  go directive / installed:  $$(sed -n 's/^go //p' go.mod) / $$(go env GOVERSION)"
	@echo "  also: golangci-lint-action + setup-go, the postgres docker image,"
	@echo "        and @wordpress/* (bleeding-edge train, whole-train batch bumps)"

db-up:
	docker compose up -d --wait

db-down:
	docker compose down
