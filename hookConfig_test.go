package main

import (
	"Sickle/entity"
	"Sickle/log"
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template"
)

func TestWebhookIdentity(t *testing.T) {
	old, cfg := Config, log.ServerConfig
	t.Cleanup(func() { Config, log.ServerConfig = old, cfg })
	Config = &entity.Config{}
	Config.Server.Host, Config.Server.Port = "test.invalid", 8080
	log.ServerConfig = Config
	file := filepath.Join(t.TempDir(), "hook.json")
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	blank := `{"url":"","uuid":""}`
	valid := `{"uuid":"keep","url":"https://test.invalid/webhooks/keep","extra":true}`
	for _, managed := range []bool{false, true} {
		for _, body := range []string{
			`{}`, `{"uuid":"keep","url":""}`, `{"uuid":"","url":"keep"}`,
			`{"uuid":null,"url":""}`, `{"url":" ","uuid":""}`, blank,
			valid,
		} {
			if body == blank && !managed {
				continue
			}
			write(body)
			hook, err := loadWebhook(file, managed)
			if hook != nil && (hook.UUID != "keep" || hook.URL != "https://test.invalid/webhooks/keep") {
				t.Fatal("unexpected identity")
			}
			if (err == nil) != (body == valid) || (hook != nil) != (body == valid) {
				t.Fatal("unexpected configuration result")
			}
			if data, err := os.ReadFile(file); err != nil || string(data) != body {
				t.Fatal("existing or invalid configuration changed")
			}
		}
	}
	write(blank)
	first, err := loadWebhook(file, false)
	if err != nil || first.UUID == "" || first.URL != "test.invalid:8080/webhooks/"+first.UUID {
		t.Fatal("first installation failed")
	}
	next, err := loadWebhook(file, false)
	if err != nil || next.URL != first.URL || next.UUID != first.UUID {
		t.Fatal("identity not persisted")
	}
}

func TestManagedWebhookRequired(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("SICKLE_REQUIRED_WEBHOOK", "webhooks/github-wechat.json")
	if hookConfig() == nil {
		t.Fatal("missing managed directory accepted")
	}
	if err := os.Mkdir("webhooks", 0700); err != nil {
		t.Fatal(err)
	}
	if hookConfig() == nil {
		t.Fatal("missing managed file accepted")
	}
	if err := os.WriteFile("webhooks/github-wechat.json", []byte(" "), 0600); err != nil {
		t.Fatal(err)
	}
	if hookConfig() == nil {
		t.Fatal("empty template accepted")
	}
}

func TestNomadWebhookTemplate(t *testing.T) {
	raw, err := os.ReadFile("deploy/sickle.nomad.hcl")
	if err != nil {
		t.Fatal(err)
	}
	job := string(raw)
	fields := strings.Join(strings.Fields(job), " ")
	if strings.Count(fields, `perms = "0600"`) != 2 ||
		!strings.Contains(fields, "error_on_missing_key = true") {
		t.Fatal("templates must be private and require all webhook variables")
	}
	// Use only fake variables. No Nomad server or HTTP calls.
	start := strings.Index(job, "{{ with nomadVar")
	if start < 0 {
		t.Fatal("missing variable lookup")
	}
	body, _, ok := strings.Cut(job[start:], "\nEOF")
	if !ok {
		t.Fatal("missing template terminator")
	}
	vars := map[string]string{
		"webhook_url":       "https://test.invalid/webhooks/fixed",
		"webhook_uuid":      "fixed",
		"wecom_webhook_key": "fake&key=one",
	}
	tmpl, err := template.New("hook").Option("missingkey=error").Funcs(template.FuncMap{
		"nomadVar": func(string) map[string]string { return vars },
		"toJSON":   func(v string) string { b, _ := json.Marshal(v); return string(b) },
	}).Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	render := func() *entity.Webhook {
		var out bytes.Buffer
		var hook entity.Webhook
		if tmpl.Execute(&out, nil) != nil || json.Unmarshal(out.Bytes(), &hook) != nil {
			return nil
		}
		return &hook
	}
	for _, key := range []string{"fake&key=one", "fake+two"} {
		vars["wecom_webhook_key"] = key
		hook := render()
		if hook == nil || hook.URL != vars["webhook_url"] || hook.UUID != "fixed" || len(hook.Destinations) != 1 {
			t.Fatal("render did not preserve identity")
		}
		dest, err := url.Parse(hook.Destinations[0].Config.WebhookURL)
		if err != nil || dest.Query().Get("key") != key {
			t.Fatal("incorrect key encoding")
		}
	}
	for _, field := range []string{"wecom_webhook_key", "webhook_url", "webhook_uuid"} {
		saved := vars[field]
		delete(vars, field)
		if render() != nil {
			t.Fatal("missing variable accepted")
		}
		vars[field] = ""
		if render() != nil {
			t.Fatal("empty variable accepted")
		}
		vars[field] = saved
	}
}
