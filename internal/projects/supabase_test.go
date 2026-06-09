package projects

import (
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"gopkg.in/yaml.v3"
)

func TestBuildSupabaseComposeInlinesFilesAndSlimsStack(t *testing.T) {
	out, err := buildSupabaseCompose()
	if err != nil {
		t.Fatalf("buildSupabaseCompose: %v", err)
	}

	var doc map[string]any
	if err := yaml.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("generated compose does not re-parse: %v", err)
	}
	services, _ := doc["services"].(map[string]any)
	if services == nil {
		t.Fatal("no services in generated compose")
	}

	// Studio/API-only slim: pooler + functions dropped, core services kept.
	for _, gone := range []string{"supavisor", "functions"} {
		if _, ok := services[gone]; ok {
			t.Errorf("service %q should have been dropped", gone)
		}
	}
	for _, want := range []string{"kong", "db", "studio", "auth", "rest", "storage", "meta", "imgproxy", "realtime"} {
		if _, ok := services[want]; !ok {
			t.Errorf("expected service %q to be present", want)
		}
	}

	// No bare-string bind mount may still point at a config FILE — those must be
	// inlined (Coolify creates file bind-mounts as directories).
	for name, sv := range services {
		svc, _ := sv.(map[string]any)
		vols, _ := svc["volumes"].([]any)
		for _, v := range vols {
			if s, ok := v.(string); ok {
				if strings.Contains(s, ".sql:") || strings.Contains(s, ".yml:") ||
					strings.Contains(s, ".sh:") || strings.Contains(s, ".exs:") {
					t.Errorf("service %q has a non-inlined file bind mount: %q", name, s)
				}
			}
		}
	}

	// kong.yml must be inlined verbatim — its runtime $-placeholders survive raw.
	kong, _ := services["kong"].(map[string]any)
	var kongConfigContent string
	for _, v := range kong["volumes"].([]any) {
		if m, ok := v.(map[string]any); ok && m["target"] == "/home/kong/temp.yml" {
			kongConfigContent, _ = m["content"].(string)
		}
	}
	if kongConfigContent == "" {
		t.Fatal("kong.yml was not inlined as a content: mount")
	}
	if !strings.Contains(kongConfigContent, "$SUPABASE_ANON_KEY") {
		t.Error("kong.yml content lost its raw $SUPABASE_ANON_KEY placeholder (must not be escaped/interpolated)")
	}

	// kong runs via bash so it doesn't need an exec bit on the inlined entrypoint.
	ep, _ := kong["entrypoint"].([]any)
	if len(ep) != 2 || ep[0] != "bash" {
		t.Errorf("kong entrypoint = %v, want [bash /home/kong/kong-entrypoint.sh]", ep)
	}

	// Directory mount stays short-form (Coolify correctly creates it as a dir).
	db, _ := services["db"].(map[string]any)
	foundDataDir := false
	for _, v := range db["volumes"].([]any) {
		if s, ok := v.(string); ok && strings.HasPrefix(s, "./volumes/db/data:") {
			foundDataDir = true
		}
	}
	if !foundDataDir {
		t.Error("db PGDATA directory mount should remain a short-form bind")
	}
}

func TestGenerateSupabaseEnvKeysAreValidJWTs(t *testing.T) {
	env, err := generateSupabaseEnv("https://demo.apps.example.com")
	if err != nil {
		t.Fatalf("generateSupabaseEnv: %v", err)
	}
	secret := env["JWT_SECRET"]
	for key, wantRole := range map[string]string{"ANON_KEY": "anon", "SERVICE_ROLE_KEY": "service_role"} {
		tok, err := jwt.Parse(env[key], func(tok *jwt.Token) (any, error) {
			if _, ok := tok.Method.(*jwt.SigningMethodHMAC); !ok {
				t.Fatalf("%s: unexpected signing method %v", key, tok.Header["alg"])
			}
			return []byte(secret), nil
		})
		if err != nil || !tok.Valid {
			t.Fatalf("%s did not verify against JWT_SECRET: %v", key, err)
		}
		if claims := tok.Claims.(jwt.MapClaims); claims["role"] != wantRole {
			t.Errorf("%s role = %v, want %s", key, claims["role"], wantRole)
		}
	}
	if len(env["VAULT_ENC_KEY"]) != 32 {
		t.Errorf("VAULT_ENC_KEY len = %d, want 32", len(env["VAULT_ENC_KEY"]))
	}
}
