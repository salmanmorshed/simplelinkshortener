package utils

import (
	"fmt"
	"math/rand"
	"runtime/debug"
	"strings"

	"github.com/salmanmorshed/simplelinkshortener/internal/cfg"
)

func GetBaseURL(conf *cfg.Config) string {
	if conf.Server.CustomOrigin != "" {
		return strings.TrimSuffix(conf.Server.CustomOrigin, "/")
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

func CreateRandomCodecAlphabet() string {
	runes := []rune("23456789abcdefghijkmnoprstuvwxyzACDEFHJKLMNPQRTUVWXY")
	for i := len(runes) - 1; i > 0; i-- {
		j := rand.Intn(i + 1)
		runes[i], runes[j] = runes[j], runes[i]
	}
	return string(runes)
}

func GetAppVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "development"
	}
	return info.Main.Version
}
