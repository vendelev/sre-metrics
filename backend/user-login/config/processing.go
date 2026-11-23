package config

import "time"

// Processing задаёт лимиты очереди и сценариев, а также интервал их обслуживания.
type Processing struct {
	EventQueueSize       int           `env:"USER_LOGIN_EVENT_QUEUE_SIZE"        validate:"gt=0"`
	MaxScenarios         int           `env:"USER_LOGIN_MAX_SCENARIOS"           validate:"gt=0"`
	MaxEventsPerScenario int           `env:"USER_LOGIN_MAX_EVENTS_PER_SCENARIO" validate:"gt=0"`
	MaintenanceInterval  time.Duration `env:"USER_LOGIN_MAINTENANCE_INTERVAL"    validate:"gt=0,lte=1m"`
}

func defaultProcessing() Processing {
	return Processing{
		EventQueueSize:       1024,
		MaxScenarios:         10_000,
		MaxEventsPerScenario: 32,
		MaintenanceInterval:  time.Second,
	}
}
