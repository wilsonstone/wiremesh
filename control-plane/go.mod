module github.com/wiremesh/control-plane

go 1.22

require (
	github.com/wiremesh/shared v0.0.0
	github.com/gin-gonic/gin v1.9.1
	github.com/golang-jwt/jwt/v5 v5.2.1
	github.com/google/uuid v1.6.0
	github.com/jackc/pgx/v5 v5.5.5
	github.com/redis/go-redis/v9 v9.5.1
	golang.org/x/crypto v0.22.0
	gopkg.in/yaml.v3 v3.0.1
)

replace github.com/wiremesh/shared => ../shared
