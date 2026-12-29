module github.com/gopherium/gophenberg

go 1.27.5

tool (
	github.com/go-gremlins/gremlins/cmd/gremlins
	github.com/sqlc-dev/sqlc/cmd/sqlc
	golang.org/x/exp/cmd/apidiff
)

require (
	github.com/cucumber/godog v0.16.0
	github.com/go-chi/chi/v5 v5.5.0
	github.com/google/uuid v1.6.0
	github.com/gopherium/framework/dbkit v0.3.1-0.20261226180029-64a902cea5e9
	github.com/gopherium/framework/dbkit/postgres v0.4.1-0.20261224233354-5f039c1b0425
	github.com/gopherium/framework/dbkit/sqlite v0.5.1-0.20261224233354-5f039c1b0425
	github.com/gopherium/framework/goncierge v0.1.0
	github.com/gopherium/framework/gonsole v0.9.1-0.20261229132545-ebbb17a9c1fe
	github.com/gopherium/framework/gonsole/auth v0.9.0
	github.com/gopherium/framework/gonsole/auth/postgres v0.2.0
	github.com/gopherium/framework/gonsole/auth/sqlite v0.2.0
	github.com/gopherium/framework/mailkit v0.1.0
	github.com/gopherium/framework/pluginkit v0.13.1-0.20261213181317-144f113062dd
	github.com/gopherium/framework/pluginkit/catalog v0.0.0-20261229132545-ebbb17a9c1fe
	github.com/gopherium/framework/pluginkit/link v0.0.0-20261229132545-ebbb17a9c1fe
	github.com/gopherium/gophenberg/sdk v0.6.1-0.20261229001908-d58e12c432f3
	github.com/gopherium/gophenberg/sdk/sdktest v0.0.0-00010101000000-000000000000
	github.com/gopherium/gouncer v0.5.0
	github.com/gopherium/gouncer/authkit v0.25.0
	github.com/gopherium/gouncer/authkit/postgres v0.15.1
	github.com/gopherium/gouncer/authkit/ratelimit v0.3.1
	github.com/gopherium/gouncer/authkit/sqlite v0.3.0
	github.com/jackc/pgx/v5 v5.14.0
	github.com/joho/godotenv v1.5.1
	github.com/microcosm-cc/bluemonday v1.0.27
	github.com/peterldowns/pgtestdb v0.1.1
	github.com/pressly/goose/v3 v3.29.0
	golang.org/x/image v0.49.0
	golang.org/x/net v0.65.0
	golang.org/x/text v0.45.0
)

require (
	cel.dev/cel-go v0.33.4 // indirect
	cel.dev/expr v0.26.0 // indirect
	filippo.io/edwards25519 v1.2.0 // indirect
	github.com/MakeNowJust/heredoc v1.0.0 // indirect
	github.com/antlr4-go/antlr/v4 v4.13.1 // indirect
	github.com/aymanbagabas/go-udiff v0.4.2 // indirect
	github.com/aymerick/douceur v0.2.0 // indirect
	github.com/bluekeyes/go-gitdiff v0.9.0 // indirect
	github.com/cubicdaiya/gonp v1.0.4 // indirect
	github.com/cucumber/gherkin/go/v42 v42.0.0 // indirect
	github.com/cucumber/messages/go/v34 v34.2.0 // indirect
	github.com/davecgh/go-spew v1.1.1 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/fatih/color v1.19.0 // indirect
	github.com/fatih/structtag v1.2.0 // indirect
	github.com/fsnotify/fsnotify v1.9.0 // indirect
	github.com/go-chi/httprate v0.16.0 // indirect
	github.com/go-gremlins/gremlins v0.10.2 // indirect
	github.com/go-sql-driver/mysql v1.11.0 // indirect
	github.com/go-viper/mapstructure/v2 v2.4.0 // indirect
	github.com/gorilla/css v1.0.1 // indirect
	github.com/hako/durafmt v0.0.0-20210608085754-5c1018a4e16b // indirect
	github.com/hashicorp/go-immutable-radix v1.3.1 // indirect
	github.com/hashicorp/go-memdb v1.3.5 // indirect
	github.com/hashicorp/golang-lru v0.5.4 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.4 // indirect
	github.com/jinzhu/inflection v1.0.0 // indirect
	github.com/klauspost/cpuid/v2 v2.2.10 // indirect
	github.com/mattn/go-colorable v0.1.14 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/mfridman/interpolate v0.0.2 // indirect
	github.com/mitchellh/go-homedir v1.1.0 // indirect
	github.com/ncruces/go-sqlite3 v0.39.0 // indirect
	github.com/ncruces/go-sqlite3-wasm/v6 v6.8.35500 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/ncruces/julianday v1.0.0 // indirect
	github.com/pelletier/go-toml/v2 v2.2.4 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/riza-io/grpc-go v0.2.0 // indirect
	github.com/sagikazarmark/locafero v0.12.0 // indirect
	github.com/sethvargo/go-retry v0.5.0 // indirect
	github.com/spf13/afero v1.15.0 // indirect
	github.com/spf13/cast v1.10.0 // indirect
	github.com/spf13/cobra v1.10.2 // indirect
	github.com/spf13/pflag v1.1.0 // indirect
	github.com/spf13/viper v1.21.0 // indirect
	github.com/sqlc-dev/darkwing v0.3.0 // indirect
	github.com/sqlc-dev/doubleclick v1.1.0 // indirect
	github.com/sqlc-dev/marino v0.4.0 // indirect
	github.com/sqlc-dev/meyer v0.1.3 // indirect
	github.com/sqlc-dev/oliphant v0.2.1 // indirect
	github.com/sqlc-dev/sqlc v1.32.0 // indirect
	github.com/sqlc-dev/teesql v1.2.0 // indirect
	github.com/sqlc-dev/zetajones v0.3.0 // indirect
	github.com/subosito/gotenv v1.6.0 // indirect
	github.com/tetratelabs/wazero v1.12.0 // indirect
	github.com/wneessen/go-mail v0.8.1 // indirect
	github.com/zeebo/xxh3 v1.0.2 // indirect
	go.uber.org/multierr v1.11.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/crypto v0.61.0 // indirect
	golang.org/x/exp v0.0.0-20261206190424-7640f1e0f9bf // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/tools v0.54.0 // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20261208174415-ec42e8b014cb // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261208174415-ec42e8b014cb // indirect
	google.golang.org/grpc v1.86.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
	modernc.org/sqlite v1.62.0 // indirect
)

replace github.com/gopherium/gophenberg/sdk => ./sdk

replace github.com/gopherium/gophenberg/sdk/sdktest => ./sdk/sdktest
