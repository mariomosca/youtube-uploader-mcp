package core

import (
	"context"
	"fmt"

	"golang.org/x/oauth2"
	"google.golang.org/api/option"
	youtubeanalytics "google.golang.org/api/youtubeanalytics/v2"
)

// AnalyticsReport is the normalized response shape returned to the MCP client.
type AnalyticsReport struct {
	StartDate    string             `json:"start_date"`
	EndDate      string             `json:"end_date"`
	Dimensions   []string           `json:"dimensions"`
	Metrics      []string           `json:"metrics"`
	Rows         [][]interface{}    `json:"rows"`
	Summary      map[string]float64 `json:"summary"`
}

func (c *Core) analyticsService(ctx context.Context, token *oauth2.Token) (*youtubeanalytics.Service, error) {
	if token == nil {
		return nil, fmt.Errorf("token must be provided")
	}
	if c.config == nil {
		return nil, fmt.Errorf("OAuth2 config is not initialized in Core")
	}
	client := c.config.Client(ctx, token)
	return youtubeanalytics.NewService(ctx, option.WithHTTPClient(client))
}

// GetVideoAnalytics calls YouTube Analytics API for a specific video.
// Metrics: views, estimatedMinutesWatched, averageViewDuration, likes, comments, shares.
func (c *Core) GetVideoAnalytics(ctx context.Context, channelID, videoID, startDate, endDate string, token *oauth2.Token) (*AnalyticsReport, error) {
	svc, err := c.analyticsService(ctx, token)
	if err != nil {
		return nil, fmt.Errorf("failed to create analytics service: %w", err)
	}

	metrics := "views,estimatedMinutesWatched,averageViewDuration,likes,comments,shares,subscribersGained,subscribersLost"
	call := svc.Reports.Query().
		Ids("channel==" + channelID).
		StartDate(startDate).
		EndDate(endDate).
		Metrics(metrics).
		Filters("video==" + videoID)

	resp, err := call.Do()
	if err != nil {
		return nil, fmt.Errorf("analytics.query failed: %w", err)
	}

	report := &AnalyticsReport{
		StartDate: startDate,
		EndDate:   endDate,
		Metrics:   splitCSV(metrics),
		Summary:   make(map[string]float64),
	}
	for _, h := range resp.ColumnHeaders {
		report.Dimensions = appendIfMissing(report.Dimensions, h.Name)
	}
	for _, row := range resp.Rows {
		report.Rows = append(report.Rows, row)
	}
	// First (and only) row contains aggregate values when no dimensions are set.
	if len(resp.Rows) > 0 {
		for i, h := range resp.ColumnHeaders {
			if i < len(resp.Rows[0]) {
				if f, ok := resp.Rows[0][i].(float64); ok {
					report.Summary[h.Name] = f
				}
			}
		}
	}
	return report, nil
}

// GetChannelAnalytics returns aggregate channel-level metrics for a date range.
func (c *Core) GetChannelAnalytics(ctx context.Context, channelID, startDate, endDate string, token *oauth2.Token) (*AnalyticsReport, error) {
	svc, err := c.analyticsService(ctx, token)
	if err != nil {
		return nil, fmt.Errorf("failed to create analytics service: %w", err)
	}

	metrics := "views,estimatedMinutesWatched,averageViewDuration,averageViewPercentage,subscribersGained,subscribersLost,likes,comments,shares"
	call := svc.Reports.Query().
		Ids("channel==" + channelID).
		StartDate(startDate).
		EndDate(endDate).
		Metrics(metrics)

	resp, err := call.Do()
	if err != nil {
		return nil, fmt.Errorf("analytics.query failed: %w", err)
	}

	report := &AnalyticsReport{
		StartDate: startDate,
		EndDate:   endDate,
		Metrics:   splitCSV(metrics),
		Summary:   make(map[string]float64),
	}
	for _, h := range resp.ColumnHeaders {
		report.Dimensions = appendIfMissing(report.Dimensions, h.Name)
	}
	for _, row := range resp.Rows {
		report.Rows = append(report.Rows, row)
	}
	if len(resp.Rows) > 0 {
		for i, h := range resp.ColumnHeaders {
			if i < len(resp.Rows[0]) {
				if f, ok := resp.Rows[0][i].(float64); ok {
					report.Summary[h.Name] = f
				}
			}
		}
	}
	return report, nil
}

func splitCSV(s string) []string {
	out := []string{}
	cur := ""
	for _, r := range s {
		if r == ',' {
			if cur != "" {
				out = append(out, cur)
				cur = ""
			}
		} else {
			cur += string(r)
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

func appendIfMissing(slice []string, s string) []string {
	for _, v := range slice {
		if v == s {
			return slice
		}
	}
	return append(slice, s)
}
