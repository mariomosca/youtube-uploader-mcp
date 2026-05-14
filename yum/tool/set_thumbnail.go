package tool

import (
	"context"
	"encoding/json"
	"time"

	"github.com/anwerj/youtube-uploader-mcp/core"
	"github.com/mark3labs/mcp-go/mcp"
)

type SetThumbnailTool struct {
	Core *core.Core
}

func (t *SetThumbnailTool) Name() string {
	return "set_thumbnail"
}

func (t *SetThumbnailTool) Define(context.Context) mcp.Tool {
	return mcp.NewTool(t.Name(),
		mcp.WithDescription("Set a custom thumbnail for a YouTube video. Note: YouTube does NOT support custom thumbnails on Shorts (videos <=60s, 9:16) via API — for Shorts use YouTube Studio manually. Works on long-form videos."),
		mcp.WithString("video_id",
			mcp.Required(),
			mcp.Description("YouTube video ID (the 11-char id, e.g. from upload_video output)"),
		),
		mcp.WithString("channel_id",
			mcp.Required(),
			mcp.Description("Channel ID that owns the video (needed to find the right OAuth token)"),
		),
		mcp.WithString("thumbnail_path",
			mcp.Required(),
			mcp.Description("Local filesystem path to thumbnail image. JPG/PNG/GIF/BMP, max 2MB, recommended 1280x720"),
		),
	)
}

func (t *SetThumbnailTool) Handle(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	videoID := request.GetString("video_id", "")
	channelID := request.GetString("channel_id", "")
	thumbPath := request.GetString("thumbnail_path", "")

	if videoID == "" || channelID == "" || thumbPath == "" {
		return mcp.NewToolResultError("video_id, channel_id and thumbnail_path are all required"), nil
	}

	channel, err := t.Core.GetChannelByID(channelID)
	if err != nil {
		return mcp.NewToolResultError("Failed to load channel: " + err.Error()), nil
	}
	if channel == nil || channel.Token == nil {
		return mcp.NewToolResultError("Channel or token is nil, authenticate first"), nil
	}

	// Refresh token if expiring within 2 min.
	now := time.Now().In(channel.Token.Expiry.Location())
	if !channel.Token.Expiry.IsZero() && channel.Token.Expiry.Before(now.Add(2*time.Minute)) {
		newToken, err := t.Core.RefreshAccessToken(channel.Token)
		if err != nil {
			return mcp.NewToolResultError("token was expiring, refresh failed: " + err.Error()), nil
		}
		channel.Token = newToken
		_ = t.Core.SaveChannel(channel)
	}

	if err := t.Core.SetThumbnail(ctx, videoID, thumbPath, channel.Token); err != nil {
		return mcp.NewToolResultError("Failed to set thumbnail: " + err.Error()), nil
	}

	out, _ := json.Marshal(map[string]any{
		"video_id": videoID,
		"status":   "thumbnail_set",
		"note":     "If this is a Short (vertical 9:16, <=60s) YouTube will silently ignore the custom thumbnail. Use YouTube Studio for Shorts.",
	})
	return mcp.NewToolResultText(string(out)), nil
}
