package tool

import (
	"context"
	"encoding/json"
	"time"

	"github.com/anwerj/youtube-uploader-mcp/core"
	"github.com/mark3labs/mcp-go/mcp"
)

type DeleteVideoTool struct {
	Core *core.Core
}

func (t *DeleteVideoTool) Name() string {
	return "delete_video"
}

func (t *DeleteVideoTool) Define(context.Context) mcp.Tool {
	return mcp.NewTool(t.Name(),
		mcp.WithDescription("Permanently delete a YouTube video. THIS IS IRREVERSIBLE."),
		mcp.WithString("video_id",
			mcp.Required(),
			mcp.Description("YouTube video ID"),
		),
		mcp.WithString("channel_id",
			mcp.Required(),
			mcp.Description("Owner channel ID"),
		),
	)
}

func (t *DeleteVideoTool) Handle(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	videoID := request.GetString("video_id", "")
	channelID := request.GetString("channel_id", "")
	if videoID == "" || channelID == "" {
		return mcp.NewToolResultError("video_id and channel_id are required"), nil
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

	if err := t.Core.DeleteVideo(ctx, videoID, channel.Token); err != nil {
		return mcp.NewToolResultError("Failed to delete video: " + err.Error()), nil
	}

	out, _ := json.Marshal(map[string]any{
		"video_id": videoID,
		"status":   "deleted",
	})
	return mcp.NewToolResultText(string(out)), nil
}
