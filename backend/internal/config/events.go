package config

import "time"

type Events struct {
	Timeout        time.Duration `yaml:"broker_timeout"`
	Batch          int           `yaml:"batch_size"`
	Poll           time.Duration `yaml:"poll_interval"`
	MaxBackoff     time.Duration `yaml:"max_backoff"`
	InvalidRetries int           `yaml:"invalid_retries"`
	OrdersTopic    string        `yaml:"orders_topic"`
	PaymentsTopic  string        `yaml:"payments_topic"`
	Group          string        `yaml:"consumer_group"`
	Scenario       string        `yaml:"payment_scenario"`
}

func (e Events) valid() bool {
	return e.Timeout > 0 && e.Batch > 0 && e.Poll > 0 && e.MaxBackoff >= e.Poll && e.InvalidRetries >= 0 &&
		e.OrdersTopic != "" && e.PaymentsTopic != "" && e.OrdersTopic != e.PaymentsTopic && e.Group != "" &&
		(e.Scenario == "success" || e.Scenario == "fail" || e.Scenario == "fail_first")
}
