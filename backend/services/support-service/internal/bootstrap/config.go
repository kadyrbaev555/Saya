package bootstrap

import "saya/config"

type Config struct{ DatabaseURL string }

func LoadConfig() (Config, error) {
	r, e := config.Open()
	if e != nil {
		return Config{}, e
	}
	c := Config{DatabaseURL: r.URL("DATABASE_URL", "postgres", "postgresql")}
	return c, r.Err()
}
