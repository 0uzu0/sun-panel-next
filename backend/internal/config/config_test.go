package config

import "testing"

func TestLoadSetsAndValidatesAppBaseURL(t *testing.T) {
	t.Setenv("APP_ENV","test")
	t.Setenv("BOOTSTRAP_TOKEN","test-bootstrap-token")
	t.Setenv("APP_BASE_URL","https://panel.example.com")
	t.Setenv("APP_PORT","3002")
	t.Setenv("COOKIE_SECURE","true")
	t.Setenv("COOKIE_SAME_SITE","strict")
	cfg,err:=Load()
	if err!=nil{t.Fatal(err)}
	if cfg.AppBaseURL!="https://panel.example.com"||!cfg.CookieSecure{t.Fatalf("unexpected config: %+v",cfg)}
	t.Setenv("APP_BASE_URL","https://user:secret@example.com/path")
	if _,err:=Load();err==nil{t.Fatal("invalid base URL must be rejected")}
}
func TestLoadRejectsInvalidPortAndCookiePolicy(t *testing.T) {
	t.Setenv("APP_ENV","test");t.Setenv("BOOTSTRAP_TOKEN","token")
	t.Setenv("APP_PORT","70000")
	if _,err:=Load();err==nil{t.Fatal("out-of-range port must fail")}
	t.Setenv("APP_PORT","3002");t.Setenv("COOKIE_SECURE","false");t.Setenv("COOKIE_SAME_SITE","none")
	if _,err:=Load();err==nil{t.Fatal("SameSite=None requires Secure cookie")}
}
