package config

import (
	"fmt"
	"maps"
	"strings"
)

// serviceDefaults are the settings a well-known service starts with: tuned for
// tests (no durability, data in memory) and with a health check, so the job
// starts only once the service takes connections. takt.yml's own keys win.
var serviceDefaults = map[string]map[string]any{
	"postgres": {
		"image":       "postgres:17",
		"environment": map[string]any{"POSTGRES_HOST_AUTH_METHOD": "trust"},
		"command": "postgres -c fsync=off -c synchronous_commit=off -c full_page_writes=off " +
			"-c max_connections=400",
		"tmpfs":     "/var/lib/postgresql",
		"mem_limit": "2g",
		// Over TCP: the image's first-start server only listens on its socket
		"healthcheck": healthcheck("pg_isready -q -h 127.0.0.1 -U postgres"),
	},
	"mysql": {
		"image":       "mysql:8.4",
		"environment": map[string]any{"MYSQL_ALLOW_EMPTY_PASSWORD": "yes"},
		"command":     "mysqld --innodb-flush-log-at-trx-commit=0 --skip-log-bin --max-connections=400",
		"tmpfs":       "/var/lib/mysql",
		"mem_limit":   "2g",
		"healthcheck": healthcheck("mysqladmin ping -h 127.0.0.1 --silent"),
	},
	"redis": {
		"image":       "redis:7",
		"command":     "redis-server --save '' --appendonly no",
		"mem_limit":   "512m",
		"healthcheck": healthcheck("redis-cli ping"),
	},
}

func healthcheck(cmd string) map[string]any {
	return map[string]any{"test": cmd, "interval": "1s", "timeout": "5s", "retries": 120}
}

// knownService names the defaults a service takes: its name's, else its image's.
func knownService(name string, svc map[string]any) string {
	if _, ok := serviceDefaults[name]; ok {
		return name
	}
	image, _ := svc["image"].(string)
	base := image[strings.LastIndex(image, "/")+1:]
	if i := strings.IndexAny(base, ":@"); i >= 0 {
		base = base[:i]
	}
	if _, ok := serviceDefaults[base]; ok {
		return base
	}
	return ""
}

// withDefaults lays svc over its defaults; environment merges key by key.
func withDefaults(name string, svc map[string]any) (map[string]any, error) {
	kind := knownService(name, svc)
	if kind == "" {
		if _, ok := svc["image"]; !ok {
			return nil, fmt.Errorf("needs an image; %s come with one", knownServiceNames())
		}
		return svc, nil
	}
	out := maps.Clone(serviceDefaults[kind])
	for k, v := range svc {
		if env, ok := v.(map[string]any); ok && k == "environment" {
			merged := maps.Clone(out["environment"].(map[string]any))
			maps.Copy(merged, env)
			v = merged
		}
		out[k] = v
	}
	return out, nil
}

func knownServiceNames() string {
	return "postgres, mysql and redis"
}
