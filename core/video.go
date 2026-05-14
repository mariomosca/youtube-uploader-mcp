package core

import (
	"context"
	"fmt"
	"os"

	"golang.org/x/oauth2"
	"google.golang.org/api/youtube/v3"
)

type Video struct {
	ID            string   `json:"id"`
	Path          string   `json:"path"`
	Title         string   `json:"title"`
	Description   string   `json:"description"`
	Tags          []string `json:"tags"`
	CategoryID    string   `json:"category_id"`
	PrivacyStatus string   `json:"privacy_status"`
	MadeForKids   bool     `json:"made_for_kids"`
	PublishAt     string   `json:"publish_at,omitempty"`
}

func (v *Video) toUpload() (*youtube.Video, error) {
	privacy := "private"
	if v.PrivacyStatus != "" {
		privacy = v.PrivacyStatus
	}

	// If PublishAt is set, privacy status must be private
	if v.PublishAt != "" {
		privacy = "private"
	}

	upload := &youtube.Video{
		Snippet: &youtube.VideoSnippet{
			Title:       v.Title,
			Description: v.Description,
			Tags:        v.Tags,
			CategoryId:  v.CategoryID,
		},
		Status: &youtube.VideoStatus{
			PrivacyStatus: privacy,
			MadeForKids:   v.MadeForKids,
			PublishAt:     v.PublishAt,
		},
	}

	return upload, nil
}

// VideoSummary is the compact representation used by ListVideos.
type VideoSummary struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	PublishedAt   string `json:"published_at"`
	PrivacyStatus string `json:"privacy_status"`
	ViewCount     uint64 `json:"view_count"`
	LikeCount     uint64 `json:"like_count"`
	CommentCount  uint64 `json:"comment_count"`
	Duration      string `json:"duration"`
}

// VideoUpdate is a partial-update patch. Empty strings = no change.
// Tags is special: only applied if TagsSet=true (so caller can clear tags).
type VideoUpdate struct {
	Title         string
	Description   string
	Tags          []string
	TagsSet       bool
	CategoryID    string
	PrivacyStatus string
}

// ListVideos returns up to `max` most-recent videos for a given channel
// (channelID is YouTube channel id, not internal core channel id — they're
// usually the same since we save channels by YouTube id). Includes stats.
func (c *Core) ListVideos(ctx context.Context, channelID string, max int64, token *oauth2.Token) ([]VideoSummary, error) {
	service, err := c.Service(ctx, token)
	if err != nil {
		return nil, fmt.Errorf("failed to create YouTube service: %w", err)
	}

	// Step 1: get uploads playlist id from the channel
	chCall := service.Channels.List([]string{"contentDetails"}).Id(channelID)
	chResp, err := chCall.Do()
	if err != nil {
		return nil, fmt.Errorf("channels.list failed: %w", err)
	}
	if len(chResp.Items) == 0 {
		return nil, fmt.Errorf("channel %s not found or no access", channelID)
	}
	uploadsPlaylist := chResp.Items[0].ContentDetails.RelatedPlaylists.Uploads

	// Step 2: list playlist items (most recent first)
	plCall := service.PlaylistItems.List([]string{"contentDetails", "snippet"}).
		PlaylistId(uploadsPlaylist).MaxResults(max)
	plResp, err := plCall.Do()
	if err != nil {
		return nil, fmt.Errorf("playlistItems.list failed: %w", err)
	}

	if len(plResp.Items) == 0 {
		return []VideoSummary{}, nil
	}

	// Step 3: batch fetch video details + statistics
	videoIDs := make([]string, 0, len(plResp.Items))
	for _, it := range plResp.Items {
		videoIDs = append(videoIDs, it.ContentDetails.VideoId)
	}
	vCall := service.Videos.List([]string{"snippet", "status", "statistics", "contentDetails"}).
		Id(videoIDs...)
	vResp, err := vCall.Do()
	if err != nil {
		return nil, fmt.Errorf("videos.list failed: %w", err)
	}

	out := make([]VideoSummary, 0, len(vResp.Items))
	for _, v := range vResp.Items {
		s := VideoSummary{
			ID:            v.Id,
			Title:         v.Snippet.Title,
			Description:   v.Snippet.Description,
			PublishedAt:   v.Snippet.PublishedAt,
			PrivacyStatus: v.Status.PrivacyStatus,
			Duration:      v.ContentDetails.Duration,
		}
		if v.Statistics != nil {
			s.ViewCount = v.Statistics.ViewCount
			s.LikeCount = v.Statistics.LikeCount
			s.CommentCount = v.Statistics.CommentCount
		}
		out = append(out, s)
	}
	return out, nil
}

// UpdateVideo patches metadata of an existing video. Only non-empty fields
// in the patch are applied (Tags is special — see VideoUpdate.TagsSet).
func (c *Core) UpdateVideo(ctx context.Context, videoID string, patch VideoUpdate, token *oauth2.Token) error {
	service, err := c.Service(ctx, token)
	if err != nil {
		return fmt.Errorf("failed to create YouTube service: %w", err)
	}

	// Fetch current state so we keep fields we don't want to change.
	listCall := service.Videos.List([]string{"snippet", "status"}).Id(videoID)
	listResp, err := listCall.Do()
	if err != nil {
		return fmt.Errorf("videos.list (pre-update) failed: %w", err)
	}
	if len(listResp.Items) == 0 {
		return fmt.Errorf("video %s not found", videoID)
	}
	current := listResp.Items[0]

	parts := []string{}
	if patch.Title != "" || patch.Description != "" || patch.TagsSet || patch.CategoryID != "" {
		parts = append(parts, "snippet")
		if patch.Title != "" {
			current.Snippet.Title = patch.Title
		}
		if patch.Description != "" {
			current.Snippet.Description = patch.Description
		}
		if patch.TagsSet {
			current.Snippet.Tags = patch.Tags
		}
		if patch.CategoryID != "" {
			current.Snippet.CategoryId = patch.CategoryID
		}
	}
	if patch.PrivacyStatus != "" {
		parts = append(parts, "status")
		current.Status.PrivacyStatus = patch.PrivacyStatus
	}

	if len(parts) == 0 {
		return fmt.Errorf("no fields to update — provide at least title/description/tags/category_id/privacy_status")
	}

	updateCall := service.Videos.Update(parts, current)
	if _, err := updateCall.Do(); err != nil {
		return fmt.Errorf("videos.update failed: %w", err)
	}
	return nil
}

// DeleteVideo permanently removes a video.
func (c *Core) DeleteVideo(ctx context.Context, videoID string, token *oauth2.Token) error {
	service, err := c.Service(ctx, token)
	if err != nil {
		return fmt.Errorf("failed to create YouTube service: %w", err)
	}
	if err := service.Videos.Delete(videoID).Do(); err != nil {
		return fmt.Errorf("videos.delete failed: %w", err)
	}
	return nil
}

// SetThumbnail uploads a custom thumbnail image for an existing YouTube video.
// Returns nil on success. NOTE: YouTube silently ignores custom thumbnails on Shorts.
func (c *Core) SetThumbnail(ctx context.Context, videoID, thumbPath string, token *oauth2.Token) error {
	file, err := os.Open(thumbPath)
	if err != nil {
		return fmt.Errorf("failed to open thumbnail file %s: %w", thumbPath, err)
	}
	defer file.Close()

	service, err := c.Service(ctx, token)
	if err != nil {
		return fmt.Errorf("failed to create YouTube service: %w", err)
	}

	call := service.Thumbnails.Set(videoID)
	if _, err := call.Media(file).Do(); err != nil {
		return fmt.Errorf("thumbnails.set call failed: %w", err)
	}
	return nil
}

func (c *Core) UploadVideo(ctx context.Context, video *Video, token *oauth2.Token) (string, error) {

	// First open the video file and verify it exists
	file, err := os.Open(video.Path)
	if err != nil {
		return "", fmt.Errorf("failed to open video file %s: %w", video.Path, err)
	}
	defer file.Close()

	service, err := c.Service(ctx, token)
	if err != nil {
		return "", fmt.Errorf("failed to create YouTube service: %w", err)
	}

	upload, err := video.toUpload()
	if err != nil {
		return "", fmt.Errorf("failed to convert video to upload format: %w", err)
	}

	call := service.Videos.Insert([]string{"snippet", "status"}, upload)
	resp, err := call.Media(file).Do()
	if err != nil {
		return "", fmt.Errorf("failed to upload video: %w", err)
	}

	return resp.Id, nil
}
