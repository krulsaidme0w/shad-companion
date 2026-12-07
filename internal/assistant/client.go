package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/krulsaidme0w/rmshad/internal/catalog"
)

type Client struct {
	key, model string
	http       *http.Client
}

type Answer struct {
	Text   string `json:"text"`
	Source string `json:"source"`
}

func Transport(proxyURL string) (*http.Transport, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	if proxyURL == "" {
		return transport, nil
	}
	proxy, err := url.Parse(proxyURL)
	if err != nil || proxy.Hostname() == "" {
		return nil, errors.New("invalid OPENAI_PROXY_URL")
	}
	switch proxy.Scheme {
	case "socks5", "socks5h", "http", "https":
		transport.Proxy = http.ProxyURL(proxy)
	default:
		return nil, errors.New("OPENAI_PROXY_URL must use socks5, socks5h, http or https")
	}
	return transport, nil
}

func New(key, model string, transport *http.Transport) *Client {
	return &Client{key, model, &http.Client{
		Transport: transport,
		Timeout:   40 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

func (c *Client) Ask(ctx context.Context, material catalog.Material, question string) (Answer, error) {
	if c.key == "" {
		return Answer{Text: material.Hint, Source: "demo"}, nil
	}
	outputTokens := material.OutputTokens
	if outputTokens == 0 {
		outputTokens = 500
	}
	payload, err := json.Marshal(map[string]any{
		"model":             c.model,
		"instructions":      "Ты учебный помощник для подготовки к ШАД. Отвечай по-русски, кратко, простым текстом. На просьбу о подсказке дай следующий шаг без полного решения.",
		"input":             fmt.Sprintf("Материал: %s\nУсловие: %s\nВопрос: %s", material.Title, material.Context, question),
		"max_output_tokens": outputTokens,
		"store":             false,
	})
	if err != nil {
		return Answer{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.openai.com/v1/responses", bytes.NewReader(payload))
	if err != nil {
		return Answer{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return Answer{}, errors.New("could not connect to OpenAI using the configured route")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Answer{}, fmt.Errorf("OpenAI returned HTTP %d", resp.StatusCode)
	}

	var result struct {
		Output []struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return Answer{}, errors.New("could not read the OpenAI response")
	}
	var chunks []string
	for _, item := range result.Output {
		for _, part := range item.Content {
			if part.Type == "output_text" && strings.TrimSpace(part.Text) != "" {
				chunks = append(chunks, part.Text)
			}
		}
	}
	if len(chunks) == 0 {
		return Answer{}, errors.New("OpenAI did not return text")
	}
	return Answer{Text: strings.Join(chunks, "\n\n"), Source: "openai"}, nil
}
