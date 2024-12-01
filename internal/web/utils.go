package web

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"

	"github.com/salmanmorshed/simplelinkshortener/internal/cfg"
)

const alphanumericCharset = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

func generateRandomString(n int) (string, error) {
	if n < 0 {
		return "", errors.New("length must not be negative")
	}
	chars := []rune(alphanumericCharset)
	max := big.NewInt(int64(len(chars)))
	out := make([]rune, n)
	for i := range out {
		idx, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", fmt.Errorf("failed to read random: %w", err)
		}
		out[i] = chars[idx.Int64()]
	}
	return string(out), nil
}

func getBaseURL(conf *cfg.Config) string {
	if conf.URLPrefix != "" {
		return conf.URLPrefix
	}
	scheme := "http"
	portSuffix := ""
	if conf.Server.UseTLS {
		scheme = "https"
		if conf.Server.Port != 443 {
			portSuffix = fmt.Sprintf(":%d", conf.Server.Port)
		}
	} else {
		if conf.Server.Port != 80 {
			portSuffix = fmt.Sprintf(":%d", conf.Server.Port)
		}
	}
	return fmt.Sprintf("%s://%s%s", scheme, conf.Server.Host, portSuffix)
}
