package tool

import (
	"context"
	"encoding/json"
	"time"

	"github.com/anwerj/youtube-uploader-mcp/core"
	"github.com/mark3labs/mcp-go/mcp"
)

type ListVideosTool struct {
	Core *core.Core
}

func (t *ListVideosTool) Name() string {
	return "list_videos"
}

func (t *ListVideosTool) Define(context.Context) mcp.Tool {
	return mcp.NewTool(t.Name(),
		mcp.WithDescription("List videos uploaded to a YouTube channel (most recent first). Returns id, title, publishedAt, privacyStatus, viewCount, likeCount, commentCount for each video."),
		mcp.WithString("channel_id",
			mcp.Required(),
			mcp.Description("YouTube channel id (from getchannels)"),
		),
		mcp.WithNumber("max_results",
			mcp.Description("Max videos to return, 1-50, default 25"),
		),
	)
}

func (t *ListVideosTool) Handle(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	channelID := request.GetString("channel_id", "")
	if channelID == "" {
		return mcp.NewToolResultError("channel_id is required"), nil
	}
	max := int64(request.GetInt("max_results", 25))
	if max <= 0 || max > 50 {
		max = 25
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

	videos, err := t.Core.ListVideos(ctx, channelID, max, channel.Token)
	if err != nil {
		return mcp.NewToolResultError("Failed to list videos: " + err.Error()), nil
	}

	out, _ := json.Marshal(map[string]any{
		"channel_id": channelID,
		"count":      len(videos),
		"videos":     videos,
	})
	return mcp.NewToolResultText(string(out)), nil
}
