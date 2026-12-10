// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package email

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestProcessMessageAttachments(t *testing.T) {
	mainHelper.Parallel(t)

	post := &model.Post{
		Message: "This is the message",
	}

	messageAttachments := []*model.MessageAttachment{
		{
			Color:      "#FF0000",
			Pretext:    "message attachment 1 pretext",
			AuthorName: "author name",
			AuthorLink: "https://example.com/slack_attachment_1/author_link",
			AuthorIcon: "https://example.com/slack_attachment_1/author_icon",
			Title:      "message attachment 1 title",
			TitleLink:  "https://example.com/slack_attachment_1/title_link",
			Text:       "message attachment 1 text",
			ImageURL:   "https://example.com/slack_attachment_1/image",
			ThumbURL:   "https://example.com/slack_attachment_1/thumb",
			Fields: []*model.MessageAttachmentField{
				{
					Short: true,
					Title: "message attachment 1 field 1 title",
					Value: "message attachment 1 field 1 value",
				},
				{
					Short: false,
					Title: "message attachment 1 field 2 title",
					Value: "message attachment 1 field 2 value",
				},
				{
					Short: true,
					Title: "message attachment 1 field 3 title",
					Value: "message attachment 1 field 3 value",
				},
				{
					Short: true,
					Title: "message attachment 1 field 4 title",
					Value: "message attachment 1 field 4 value",
				},
			},
		},
		{
			Color:      "#FF0000",
			Pretext:    "message attachment 2 pretext",
			AuthorName: "author name 2",
			Text:       "message attachment 2 text",
		},
	}

	model.ParseMessageAttachment(post, messageAttachments)

	processedAttachmentsPost := ProcessMessageAttachments(post, "https://example.com", false)
	require.NotNil(t, processedAttachmentsPost)
	require.Len(t, processedAttachmentsPost, 2)
	require.Equal(t, processedAttachmentsPost[0].Color, "#FF0000")
	require.Equal(t, processedAttachmentsPost[0].FieldRows[0].Cells[0].Title, "message attachment 1 field 1 title")
	require.Equal(t, processedAttachmentsPost[1].Color, "#FF0000")

	blockedAttachments := ProcessMessageAttachments(post, "https://chat.example.com", true)
	require.Len(t, blockedAttachments, 2)
	require.Empty(t, blockedAttachments[0].AuthorIcon)
	require.Empty(t, blockedAttachments[0].ImageURL)
	require.Empty(t, blockedAttachments[0].ThumbURL)
	require.Contains(t, string(blockedAttachments[0].Text), `<a href="https://example.com/slack_attachment_1/image">https://example.com/slack_attachment_1/image</a>`)
	require.Contains(t, string(blockedAttachments[0].Text), `<a href="https://example.com/slack_attachment_1/thumb">https://example.com/slack_attachment_1/thumb</a>`)

	t.Run("proxied attachment URLs", func(t *testing.T) {
		const siteURL = "https://chat.example.com"
		proxiedPost := &model.Post{
			Message: "Post with proxied attachment images",
		}
		model.ParseMessageAttachment(proxiedPost, []*model.MessageAttachment{
			{
				AuthorIcon: siteURL + "/api/v4/image?url=https%3A%2F%2Fexternal.example%2Fauthor.png",
				FooterIcon: siteURL + "/api/v4/image?url=https%3A%2F%2Fexternal.example%2Ffooter.png",
				ImageURL:   siteURL + "/api/v4/image?url=https%3A%2F%2Fexternal.example%2Fimage.png",
				ThumbURL:   "/api/v4/image?url=https%3A%2F%2Fexternal.example%2Fthumb.png",
				Text:       "attachment text",
			},
		})

		unblocked := ProcessMessageAttachments(proxiedPost, siteURL, false)
		require.Len(t, unblocked, 1)
		require.Equal(t, "https://external.example/author.png", unblocked[0].AuthorIcon)
		require.Equal(t, "https://external.example/footer.png", unblocked[0].FooterIcon)
		require.Equal(t, "https://external.example/image.png", unblocked[0].ImageURL)
		require.Equal(t, "https://external.example/thumb.png", unblocked[0].ThumbURL)

		blocked := ProcessMessageAttachments(proxiedPost, siteURL, true)
		require.Len(t, blocked, 1)
		require.Empty(t, blocked[0].AuthorIcon)
		require.Empty(t, blocked[0].FooterIcon)
		require.Empty(t, blocked[0].ImageURL)
		require.Empty(t, blocked[0].ThumbURL)
		require.Contains(t, string(blocked[0].Text), `<a href="https://external.example/image.png">https://external.example/image.png</a>`)
		require.Contains(t, string(blocked[0].Text), `<a href="https://external.example/thumb.png">https://external.example/thumb.png</a>`)
	})

	t.Run("blocked markdown image alt text is not double-escaped", func(t *testing.T) {
		altPost := &model.Post{
			Message: "Post with attachment markdown image",
		}
		model.ParseMessageAttachment(altPost, []*model.MessageAttachment{
			{
				Text: "![Bob's & Sue's <pic>](https://external.example/pic.png)",
			},
		})

		blocked := ProcessMessageAttachments(altPost, "https://chat.example.com", true)
		require.Len(t, blocked, 1)
		require.Contains(t, string(blocked[0].Text), `<a href="https://external.example/pic.png">Bob&#39;s &amp; Sue&#39;s &lt;pic&gt;</a>`)
		require.NotContains(t, string(blocked[0].Text), `&amp;#39;`)
		require.NotContains(t, string(blocked[0].Text), `&amp;amp;`)
	})
}
