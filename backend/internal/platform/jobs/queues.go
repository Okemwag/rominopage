package jobs

import (
	"fmt"
	"sort"

	"github.com/riverqueue/river"
)

// Queue names (docs/product/SPEC.md §8). Each queue has its own concurrency so
// a slow provider or a large campaign cannot starve inbound messages.
const (
	QueueWebhooks         = "webhooks"
	QueueMessagesInbound  = "messages_inbound"
	QueueMessagesOutbound = "messages_outbound"
	QueueLeadIngestion    = "lead_ingestion"
	QueueEvents           = "events" // outbox delivery to consumers
	QueueAutomation       = "automation"
	QueueScheduled        = "scheduled"
	QueueNotifications    = "notifications"
	QueueMedia            = "media"
	QueueBilling          = "billing"
	QueueReconciliation   = "reconciliation"
	QueueCampaigns        = "campaigns"
	QueueAnalytics        = "analytics"
	QueueAI               = "ai"
	QueueExports          = "exports"
	QueueImports          = "imports"
)

// DefaultConcurrency is the per-process worker count for each queue, sized
// by priority: inbound traffic first, bulk work last.
var DefaultConcurrency = map[string]int{
	river.QueueDefault:    2,
	QueueMessagesInbound:  20,
	QueueWebhooks:         10,
	QueueMessagesOutbound: 10,
	QueueLeadIngestion:    10,
	QueueEvents:           10,
	QueueAutomation:       10,
	QueueScheduled:        5,
	QueueNotifications:    5,
	QueueMedia:            3,
	QueueBilling:          3,
	QueueReconciliation:   3,
	QueueCampaigns:        2,
	QueueAnalytics:        2,
	QueueAI:               2,
	QueueExports:          2,
	QueueImports:          2,
}

// QueueConfig merges overrides into the defaults. Unknown queue names are
// rejected so a typo in configuration cannot silently do nothing.
func QueueConfig(overrides map[string]int) (map[string]river.QueueConfig, error) {
	out := make(map[string]river.QueueConfig, len(DefaultConcurrency))
	for name, n := range DefaultConcurrency {
		out[name] = river.QueueConfig{MaxWorkers: n}
	}
	var unknown []string
	for name, n := range overrides {
		if _, ok := out[name]; !ok {
			unknown = append(unknown, name)
			continue
		}
		out[name] = river.QueueConfig{MaxWorkers: n}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, fmt.Errorf("unknown worker queues: %v", unknown)
	}
	return out, nil
}
