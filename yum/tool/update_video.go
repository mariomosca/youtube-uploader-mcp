package tool

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/anwerj/youtube-uploader-mcp/core"
	"github.com/mark3labs/mcp-go/mcp"
)

type UpdateVideoTool struct {
	Core *core.Core
}

func (t *UpdateVideoTool) Name() string {
	return "update_video"
}

func (t *UpdateVideoTool) Define(context.Context) mcp.Tool {
	return mcp.NewTool(t.Name(),
		mcp.WithDescription("Update metadata of an existing YouTube video (title, description, tags, category, privacy). Only fields you provide will be changed."),
		mcp.WithString("video_id",
			mcp.Required(),
			mcp.Description("YouTube video ID"),
		),
		mcp.WithString("channel_id",
			mcp.Required(),
			mcp.Description("Owner channel ID"),
		),
		mcp.WithString("title", mcp.Description("New title (optional)")),
		mcp.WithString("description", mcp.Description("New description (optional)")),
		mcp.WithString("tags", mcp.Description("New tags, comma separated (optional). Replaces existing tags entirely.")),
		mcp.WithString("category_id", mcp.Description("New category id (optional)")),
		mcp.WithString("privacy_status", mcp.Description("New privacy: public/private/unlisted (optional)")),
	)
}

func (t *UpdateVideoTool) Handle(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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

	patch := core.VideoUpdate{
		Title:         request.GetString("title", ""),
		Description:   request.GetString("description", ""),
		CategoryID:    request.GetString("category_id", ""),
		PrivacyStatus: request.GetString("privacy_status", ""),
	}
	if tagsStr := request.GetString("tags", ""); tagsStr != "" {
		patch.Tags = strings.Split(tagsStr, ",")
		for i := range patch.Tags {
			patch.Tags[i] = strings.TrimSpace(patch.Tags[i])
		}
		patch.TagsSet = true
	}

	if err := t.Core.UpdateVideo(ctx, videoID, patch, channel.Token); err != nil {
		return mcp.NewToolResultError("Failed to update video: " + err.Error()), nil
	}

	out, _ := json.Marshal(map[string]any{
		"video_id": videoID,
		"status":   "updated",
	})
	return mcp.NewToolResultText(string(out)), nil
}
