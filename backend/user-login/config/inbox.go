package config

import "time"

// Inbox задаёт каталог, период сканирования и лимиты файлового входа модуля.
type Inbox struct {
	Dir             string        `env:"USER_LOGIN_INBOX_DIR"                validate:"trimmed_not_empty"`
	ScanInterval    time.Duration `env:"USER_LOGIN_INBOX_SCAN_INTERVAL"      validate:"gt=0"`
	MaxFilesPerScan int           `env:"USER_LOGIN_INBOX_MAX_FILES_PER_SCAN" validate:"gt=0"`
	MaxFileBytes    int64         `env:"USER_LOGIN_INBOX_MAX_FILE_BYTES"     validate:"gt=0"`
	MaxAttempts     int           `env:"USER_LOGIN_INBOX_MAX_ATTEMPTS"       validate:"gt=0"`
}

func defaultInbox() Inbox {
	return Inbox{
		Dir:             "/mnt/metrics/user-login",
		ScanInterval:    time.Second,
		MaxFilesPerScan: 256,
		MaxFileBytes:    16 * 1024,
		MaxAttempts:     3,
	}
}
