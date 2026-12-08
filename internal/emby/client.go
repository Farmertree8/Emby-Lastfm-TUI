package emby

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type Client struct {
	BaseURL string
	ApiKey  string
	UserID  string
	Client  *http.Client
}

func New(url string, key string, uid string) *Client {
	return &Client{
		BaseURL: url,
		ApiKey:  key,
		UserID:  uid,
		Client:  &http.Client{},
	}
}

func (c *Client) GetLibraries() ([]Item, error) {

	url := fmt.Sprintf(
		"%s/Users/%s/Views?api_key=%s",
		c.BaseURL,
		c.UserID,
		c.ApiKey,
	)

	resp, err := c.Client.Get(url)
	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()

	var result ItemResponse

	err = json.NewDecoder(resp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return result.Items, nil
}

func (c *Client) GetItems(parent string) ([]Item, error) {

	url := fmt.Sprintf(
		"%s/Users/%s/Items?ParentId=%s&api_key=%s&SortBy=DateCreated&SortOrder=Descending",
		c.BaseURL,
		c.UserID,
		parent,
		c.ApiKey,
	)

	resp, err := c.Client.Get(url)
	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()

	var result ItemResponse

	err = json.NewDecoder(resp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return result.Items, nil
}

func (c *Client) StreamURL(id string) string {

	return fmt.Sprintf(
		"%s/Audio/%s/stream?static=true&api_key=%s",
		c.BaseURL,
		id,
		c.ApiKey,
	)
}

func (c *Client) GetSessions() ([]Session, error) {

	url := fmt.Sprintf(
		"%s/Sessions?api_key=%s",
		c.BaseURL,
		c.ApiKey,
	)

	resp, err := c.Client.Get(url)
	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()

	var sessions []Session

	err = json.NewDecoder(resp.Body).Decode(&sessions)
	if err != nil {
		return nil, err
	}

	return sessions, nil
}

// post sends an authenticated POST request. A nil body sends no payload.
func (c *Client) post(path string, body interface{}) error {

	var reader io.Reader

	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}

	req, err := http.NewRequest(http.MethodPost, c.BaseURL+path, reader)
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Emby-Token", c.ApiKey)
	req.Header.Set("X-Emby-Client", "emby-tui")
	req.Header.Set("X-Emby-Device-Name", "emby-tui")
	req.Header.Set("X-Emby-Device-Id", "emby-tui-scrobbler")
	req.Header.Set("X-Emby-Client-Version", "1.0")

	resp, err := c.Client.Do(req)
	if err != nil {
		return err
	}

	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	if resp.StatusCode >= 300 {
		return fmt.Errorf("emby: POST %s returned %s", path, resp.Status)
	}

	return nil
}

func (c *Client) ReportStart(id string) error {
	return c.post("/Sessions/Playing", playbackInfo{
		ItemId:     id,
		PlayMethod: "DirectPlay",
		CanSeek:    true,
	})
}

func (c *Client) ReportProgress(id string, positionTicks int64) error {
	return c.post("/Sessions/Playing/Progress", playbackInfo{
		ItemId:        id,
		PositionTicks: positionTicks,
		PlayMethod:    "DirectPlay",
		CanSeek:       true,
	})
}

func (c *Client) ReportStopped(id string, positionTicks int64) error {
	return c.post("/Sessions/Playing/Stopped", playbackInfo{
		ItemId:        id,
		PositionTicks: positionTicks,
		PlayMethod:    "DirectPlay",
		CanSeek:       true,
	})
}

// MarkPlayed sets the item as played for the configured user and
// increases its play count.
func (c *Client) MarkPlayed(id string) error {
	return c.post(fmt.Sprintf("/Users/%s/PlayedItems/%s", c.UserID, id), nil)
}
