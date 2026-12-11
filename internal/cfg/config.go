package cfg

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type Config struct {
	HomeRedirect string `yaml:"home_redirect,omitempty"`

	Codec struct {
		Alphabet  string `yaml:"alphabet"`
		BlockSize int    `yaml:"block_size"`
	} `yaml:"codec"`

	Database struct {
		Type      string            `yaml:"type"`
		Host      string            `yaml:"host,omitempty"`
		Port      uint16            `yaml:"port,omitempty"`
		Username  string            `yaml:"username,omitempty"`
		Password  string            `yaml:"password,omitempty"`
		Name      string            `yaml:"name,omitempty"`
		ExtraArgs map[string]string `yaml:"extra_args,omitempty"`
	} `yaml:"database"`

	Server struct {
		Host string `yaml:"host"`
		Port uint16 `yaml:"port"`

		UseReverseProxy bool     `yaml:"use_reverse_proxy,omitempty"`
		TrustedPrefixes []string `yaml:"trusted_prefixes,omitempty"`
		CustomOrigin    string   `yaml:"custom_origin,omitempty"`

		UseTLS         bool   `yaml:"use_tls"`
		TLSCertificate string `yaml:"tls_certificate,omitempty"`
		TLSPrivateKey  string `yaml:"tls_private_key,omitempty"`

		UseCache        bool `yaml:"use_cache"`
		CacheCapacity   int  `yaml:"cache_capacity,omitempty"`
		CacheTTL        int  `yaml:"cache_ttl,omitempty"`
		CacheFlushCycle int  `yaml:"cache_flush_cycle,omitempty"`

		UseCORS     bool     `yaml:"use_cors,omitempty"`
		CORSOrigins []string `yaml:"cors_origins,omitempty"`
	} `yaml:"server"`
}

func LoadConfigFromFile(configPath string) (*Config, error) {
	cleanedConfigPath, err := filepath.Abs(filepath.Clean(configPath))
	if err != nil {
		return nil, fmt.Errorf("failed to resolve config path: %w", err)
	}

	file, err := os.Open(configPath)
	if err != nil {
		return nil, fmt.Errorf("can not open file %s: %w", cleanedConfigPath, err)
	}
	defer file.Close()

	var conf *Config
	decoder := yaml.NewDecoder(file)
	if err = decoder.Decode(&conf); err != nil {
		return nil, fmt.Errorf("failed to decode config file: %w", err)
	}

	if err = validateConfigValues(conf); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return conf, nil
}

func WriteConfigToFile(configPath string, conf *Config) error {
	cleanedConfigPath, err := filepath.Abs(filepath.Clean(configPath))
	if err != nil {
		return fmt.Errorf("failed to resolve config path: %w", err)
	}

	if fileInfo, err := os.Stat(cleanedConfigPath); err == nil {
		if fileMode := fileInfo.Mode(); fileMode != 0600 {
			os.Chmod(cleanedConfigPath, 0600) // config may contain secrets
		}
	}

	file, err := os.OpenFile(cleanedConfigPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("failed to open config file %s: %w", cleanedConfigPath, err)
	}
	defer file.Close()

	encoder := yaml.NewEncoder(file)
	if err := encoder.Encode(conf); err != nil {
		return fmt.Errorf("failed to encode config file: %w", err)
	}
	if err := encoder.Close(); err != nil {
		return fmt.Errorf("failed to close config encoder: %w", err)
	}

	return nil
}
