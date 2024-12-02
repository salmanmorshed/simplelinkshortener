package cfg

import (
	"errors"
	"fmt"
)

func validateConfigValues(conf *Config) error {
	switch conf.Database.Type {
	case "postgresql":
		if conf.Database.Host == "" {
			return errors.New("database: host required")
		}

		if conf.Database.Port == 0 {
			return errors.New("database: port required")
		}

		if conf.Database.Username == "" {
			return errors.New("database: username required")
		}

		if conf.Database.Password == "" {
			return errors.New("database: password required")
		}

		if conf.Database.Name == "" {
			return errors.New("database: name required")
		}
	case "sqlite3":
		if conf.Database.Name == "" {
			return errors.New("database: name (sqlite3 file path) required")
		}
	default:
		return fmt.Errorf("database: invalid type '%s'", conf.Database.Type)
	}

	if conf.Server.UseTLS {
		if conf.Server.TLSCertificate == "" {
			return errors.New("server: tls_certificate required for use_tls")
		}

		if conf.Server.TLSPrivateKey == "" {
			return errors.New("server: tls_private_key required for use_tls")
		}
	}

	if conf.Server.UseCORS {
		if len(conf.Server.CORSOrigins) < 1 {
			return errors.New("server: at least 1 cors_origin entry required for use_cors")
		}
	}

	if conf.Server.UseCache {
		if conf.Server.CacheCapacity < 0 {
			return errors.New("server: cache_capacity should be positive number, default=0")
		}
		if conf.Server.CacheTTL < 0 {
			return errors.New("server: cache_ttl should be positive number, default=0")
		}
		if conf.Server.CacheFlushCycle < 0 {
			return errors.New("server: cache_flush_cycle should be positive number, default=0")
		}
	}

	return nil
}
