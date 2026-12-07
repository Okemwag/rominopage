package jobs

import "testing"

func TestQueueConfig(t *testing.T) {
	cfg, err := QueueConfig(map[string]int{QueueAI: 7})
	if err != nil {
		t.Fatal(err)
	}
	if cfg[QueueAI].MaxWorkers != 7 || cfg[QueueBilling].MaxWorkers != DefaultConcurrency[QueueBilling] {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if _, err := QueueConfig(map[string]int{"payment": 1}); err == nil {
		t.Fatal("expected unknown queue to be rejected")
	}
}
