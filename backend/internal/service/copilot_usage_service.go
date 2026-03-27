package service

import (
	"context"
	"fmt"
	"time"
)

type copilotUsageFetcher struct {
	gateway *CopilotGatewayService
}

func NewCopilotUsageFetcher(gateway *CopilotGatewayService) CopilotUsageFetcher {
	return &copilotUsageFetcher{gateway: gateway}
}

func (f *copilotUsageFetcher) FetchUsage(ctx context.Context, account *Account) (*UsageInfo, error) {
	if f == nil || f.gateway == nil {
		return nil, fmt.Errorf("copilot gateway service is not configured")
	}

	quota, err := f.gateway.FetchQuota(ctx, account)
	if err != nil {
		return nil, err
	}

	var resetAt *time.Time
	if quota != nil && quota.QuotaResetDate != "" {
		if t, parseErr := time.Parse(time.RFC3339, quota.QuotaResetDate); parseErr == nil {
			resetAt = &t
		}
	}

	remainingSeconds := 0
	if resetAt != nil {
		remainingSeconds = int(time.Until(*resetAt).Seconds())
		if remainingSeconds < 0 {
			remainingSeconds = 0
		}
	}

	now := time.Now()
	return &UsageInfo{
		UpdatedAt: &now,
		FiveHour: &UsageProgress{
			Utilization:      float64(quota.QuotaSnapshots.Chat.Used),
			ResetsAt:         resetAt,
			RemainingSeconds: remainingSeconds,
			UsedRequests:     int64(quota.QuotaSnapshots.Chat.Used),
			LimitRequests:    int64(quota.QuotaSnapshots.Chat.Total),
		},
	}, nil
}
