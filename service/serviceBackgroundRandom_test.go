package service

import (
	"testing"

	"Metamorphoun/config"
)

func TestBackgroundGenerateClearsProgressAfterRetryLimit(t *testing.T) {
	originalConfig := config.ConfigInstance
	config.ConfigInstance = &config.Config{
		BackgroundChangeAttempt: 4,
		PicUpdateCalled:         true,
	}
	defer func() { config.ConfigInstance = originalConfig }()

	if err := BackgroundGenerate("test", config.PicHistory{}); err == nil {
		t.Fatal("expected retry-limit error")
	}
	if config.ConfigInstance.PicUpdateCalled {
		t.Fatal("progress flag remained set after retry limit")
	}
	if config.ConfigInstance.BackgroundChangeAttempt != 0 {
		t.Fatalf("retry count = %d; want 0", config.ConfigInstance.BackgroundChangeAttempt)
	}
}
