package confluence

import (
	"errors"
	"fmt"
	"net/url"
)

type AttachmentResults struct {
	Results []Attachment `json:"results,omitempty"`
}

// Attachment is a primary resource in Confluence
type Attachment struct {
	Id           string           `json:"id,omitempty"`
	Metadata     *Metadata        `json:"metadata,omitempty"`
	MediaType    string           `json:"mediaType,omitempty"`
	Title        string           `json:"title,omitempty"` // filename
	Type         string           `json:"type,omitempty"`  // always "attachment"
	Status       string           `json:"status,omitempty"`
	Version      *Version         `json:"version,omitempty"`
	Links        *AttachmentLinks `json:"_links,omitempty"`
	DownloadLink string           `json:"downloadLink,omitempty"`
	PageID       string           `json:"pageId,omitempty"`
}

// Metadata is part of an Attachment
type Metadata struct {
	MediaType string `json:"mediaType,omitempty"`
}

// AttachmentLinks is part of Content
type AttachmentLinks struct {
	Context  string `json:"context,omitempty"`  // ""
	Download string `json:"download,omitempty"` // prefix with Context
}

func (c *Client) CreateAttachment(attachment *Attachment, data, pageId string) (*Attachment, error) {
	var response AttachmentResults
	path := fmt.Sprintf("/rest/api/content/%s/child/attachment", pageId)
	if err := c.PostForm(path, attachment.Title, data, &response); err != nil {
		return nil, err
	}
	if len(response.Results) != 1 {
		return nil, errors.New("Unexpected number of results returned when creating attachment")
	}
	return &response.Results[0], nil
}

// UpdateAttachment uploads new content as the next attachment version. The
// attachment-properties endpoint (PUT without /data) only accepts JSON.
func (c *Client) UpdateAttachment(attachment *Attachment, data, pageId string) (*Attachment, error) {
	var response Attachment
	path := fmt.Sprintf("/rest/api/content/%s/child/attachment/%s/data", pageId, attachment.Id)
	if err := c.PostForm(path, attachment.Title, data, &response); err != nil {
		return nil, err
	}
	return &response, nil
}

func (c *Client) GetAttachment(id string) (*Attachment, error) {
	var response Attachment
	path := fmt.Sprintf("/api/v2/attachments/%s", url.PathEscape(id))
	if err := c.Get(path, &response); err != nil {
		return nil, err
	}
	return &response, nil
}

func (c *Client) GetAttachmentBody(attachment *Attachment) (string, error) {
	path := attachment.DownloadLink
	if path == "" && attachment.Links != nil {
		path = attachment.Links.Download
	}
	result, err := c.GetString(path)
	if err != nil {
		return "", err
	}
	return result, nil
}

func (c *Client) DeleteAttachment(id string) error {
	path := fmt.Sprintf("/api/v2/attachments/%s", url.PathEscape(id))
	if err := c.Delete(path); err != nil {
		return err
	}
	return nil
}
