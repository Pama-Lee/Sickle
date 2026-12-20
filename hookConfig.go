package main

import (
	"Sickle/entity"
	"Sickle/log"
	"Sickle/store"
	"Sickle/tool"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func hookConfig() error {
	required := os.Getenv("SICKLE_REQUIRED_WEBHOOK")
	files, err := getConfigFiles("webhooks", required == "")
	if err != nil || (required != "" && !slices.Contains(files, required)) {
		return errors.New("webhook configuration unavailable")
	}

	// 检查request文件夹是否存在, 不存在则创建
	if _, err := os.Stat("request"); os.IsNotExist(err) {
		err := os.Mkdir("request", os.ModePerm)
		if err != nil {
			log.Error(err)
		}
	}

	for _, file := range files {
		config, err := loadWebhook(file, required != "")
		if err != nil {
			if required != "" {
				return errors.New("invalid managed webhook configuration")
			}
			log.Error("Skipping invalid webhook configuration")
			continue
		}

		store.GlobalConfig = append(store.GlobalConfig, *config)
		store.UUID2Config[config.UUID] = *config
	}

	return nil
}

func loadWebhook(file string, managed bool) (*entity.Webhook, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var config entity.Webhook
	if err := json.Unmarshal(raw, &config); err != nil {
		return nil, err
	}
	if strings.TrimSpace(config.URL) != "" && strings.TrimSpace(config.UUID) != "" {
		return &config, nil
	}

	// Only an explicitly blank pair in a local file requests first-time setup.
	// Never replace a surviving identifier or rewrite a rendered template.
	var identity struct {
		URL  *string `json:"url"`
		UUID *string `json:"uuid"`
	}
	if managed || json.Unmarshal(raw, &identity) != nil ||
		identity.URL == nil || identity.UUID == nil || *identity.URL != "" || *identity.UUID != "" {
		return nil, errors.New("missing webhook URL or UUID")
	}

	host := Config.Server.Host
	if port := Config.Server.Port; port != 80 && port != 0 {
		host += ":" + strconv.Itoa(port)
	}
	config.UUID = tool.GenerateUUID()
	config.URL = host + "/webhooks/" + config.UUID
	if err := tool.SaveConfigFile(file, &config); err != nil {
		return nil, err
	}
	log.Info("Generated initial webhook identity")
	return &config, nil
}

func getConfigFiles(folderPath string, createExample bool) ([]string, error) {
	var files []string

	// 检查文件夹是否存在, 不存在则创建
	if _, err := os.Stat(folderPath); createExample && os.IsNotExist(err) {
		err := os.Mkdir(folderPath, os.ModePerm)
		if err != nil {
			return nil, err
		}

		// 创建一个空的示例配置文件
		exampleConfig := entity.Webhook{
			Name: "Example",
			Source: entity.Source{
				Type: "github",
				Config: entity.SourceConfig{
					Events: []entity.Event{
						{
							Name:         "push",
							Key:          "sickle.headers.X-GitHub-Event",
							Destinations: []string{"DingTalk", "WeCom"},
						},
						{
							Name:         "pull_request",
							Key:          "sickle.headers.X-GitHub-Event",
							Destinations: []string{"DingTalk"},
						},
					},
				},
			},
			Destinations: []entity.Destination{
				{
					Name: "DingTalk",
					Type: "dingtalk",
					Config: entity.DestinationConfig{
						WebhookURL: "https://oapi.dingtalk.com/robot/send?access_token=xxx",
						Method:     "POST",
						Data: []entity.DataUnit{
							{
								Event: "star",
								Data: map[string]interface{}{
									"msgtype": "markdown",
									"markdown": map[string]interface{}{
										"title": "Sickle",
										"text": "### Sickle\n" +
											"**{{sickle.headers.X-GitHub-Event}}**\n" +
											"**{{action}}**\n",
									},
								},
							},
						},
					},
				},
				{
					Name: "WeCom",
					Type: "WeCom",
					Config: entity.DestinationConfig{
						WebhookURL: "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=xxx",
						Method:     "POST",
						Headers: map[string]string{
							"User-Agent":    "Sickle",
							"Authorization": "Bearer xxx",
						},
						Data: []entity.DataUnit{
							{
								Event: "star",
								Data: map[string]interface{}{
									"msgtype": "markdown",
									"markdown": map[string]interface{}{
										"title": "Sickle",
										"text": "### Sickle\n" +
											"**{{sickle.headers.X-GitHub-Event}}**\n" +
											"**{{action}}**\n",
									},
								},
							},
						},
					},
				},
			},
		}

		err = tool.SaveConfigFile(filepath.Join(folderPath, "example.json"), &exampleConfig)
		if err != nil {
			return nil, err
		}
		log.Info("Example config file created, please edit it and restart Sickle.")

	}

	err := filepath.Walk(folderPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() && filepath.Ext(path) == ".json" {
			files = append(files, path)
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return files, nil
}
