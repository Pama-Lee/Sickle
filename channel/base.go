package channel

// From 1.0.0-alpha

import (
	"Sickle/forward"
	"Sickle/log"
)

type DestinationQueueConfig struct {
	WebhookURL string                 `json:"webhook_url"`
	Method     string                 `json:"method"`
	Data       map[string]interface{} `json:"data"`
	// From 1.0.0-alpha
	Headers map[string]string `json:"headers"`
}

// DestinationQueue 维护一个全局队列
var DestinationQueue = make(chan DestinationQueueConfig, 100)

// AddDestinationQueue 添加到队列
func AddDestinationQueue(config DestinationQueueConfig) {
	DestinationQueue <- config
}

// Start 启动一个goroutine
func Start() {
	log.Info("The destination queue is running...")
	go func() {
		for config := range DestinationQueue {
			forwardOne(config)
		}
	}()
}

func forwardOne(config DestinationQueueConfig) {
	// Both transport errors and response bodies can contain the complete webhook URL.
	_, err := forward.SendForward(config.Method, config.WebhookURL, config.Data, config.Headers)
	if err != nil {
		log.Error("Webhook forwarding failed")
		return
	}
	log.Debug("Webhook response received")
}

// GetDestinationQueueLen 获取队列长度
func GetDestinationQueueLen() int {
	return len(DestinationQueue)
}
