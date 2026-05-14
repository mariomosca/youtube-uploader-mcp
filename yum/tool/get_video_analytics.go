package tool

import (
	"context"
	"encoding/json"
	"time"

	"github.com/anwerj/youtube-uploader-mcp/core"
	"github.com/mark3labs/mcp-go/mcp"
)

type GetVideoAnalyticsTool struct {
	Core *core.Core
}

func (t *GetVideoAnalyticsTool) Name() string {
	return "get_video_analytics"
}

func (t *GetVideoAnalyticsTool) Define(context.Context) mcp.Tool {
	return mcp.NewTool(t.Name(),
		mcp.WithDescription("Get analytics for a specific YouTube video: views, watch time, retention, likes, comments, CTR. Requires the channel to be re-authenticated with yt-analytics.readonly scope."),
		mcp.WithString("video_id",
			mcp.Required(),
			mcp.Description("YouTube video ID"),
		),
		mcp.WithString("channel_id",
			mcp.Required(),
			mcp.Description("Owner channel ID"),
		),
		mcp.WithString("start_date",
			mcp.Description("Start date YYYY-MM-DD (default: 28 days ago)"),
		),
		mcp.WithString("end_date",
			mcp.Description("End date YYYY-MM-DD (default: today)"),
		),
	)
}

func (t *GetVideoAnalyticsTool) Handle(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	videoID := request.GetString("video_id", "")
	channelID := request.GetString("channel_id", "")
	if videoID == "" || channelID == "" {
		return mcp.NewToolResultError("video_id and channel_id are required"), nil
	}

	startDate := request.GetString("start_date", "")
	endDate := request.GetString("end_date", "")
	if endDate == "" {
		endDate = time.Now().Format("2006-01-02")
	}
	if startDate == "" {
		startDate = time.Now().AddDate(0, 0, -28).Format("2006-01-02")
	}

	channel, err := t.Core.GetChannelByID(channelID)
	if err != nil {
		return mcp.NewToolResultError("Failed to load channel: " + err.Error()), nil
	}
	if channel == nil || channel.Token == nil {
		return mcp.NewToolResultError("Channel or token is nil, authenticate first"), nil
	}

	now := time.Now().In(channel.Token.Expiry.Location())
	if !channel.Token.Expiry.IsZero() && channel.Token.Expiry.Before(now.Add(2*time.Minute)) {
		newToken, err := t.Core.RefreshAccessToken(channel.Token)
		if err != nil {
			return mcp.NewToolResultError("token refresh failed: " + err.Error()), nil
		}
		channel.Token = newToken
		_ = t.Core.SaveChannel(channel)
	}

	report, err := t.Core.GetVideoAnalytics(ctx, channelID, videoID, startDate, endDate, channel.Token)
	if err != nil {
		return mcp.NewToolResultError("Failed to fetch analytics: " + err.Error()), nil
	}

	out, _ := json.Marshal(report)
	return mcp.NewToolResultText(string(out)), nil
}
