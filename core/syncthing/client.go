// Copyright (C) 2026 The Syncshell Authors.
// SPDX-License-Identifier: MIT

// Package syncthing talks to the Syncthing on this computer.
package syncthing

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const requestTimeout = 20 * time.Second

// Error is a failed request in words for the user. Status is 0 if Syncthing
// did not answer.
type Error struct {
	Message string
	Status  int
	Err     error
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Unwrap() error { return e.Err }

// ErrNeverRan means that no Syncthing has left a configuration here.
var ErrNeverRan = &Error{Message: "No Syncthing configuration found"}

// Client sends requests to one Syncthing.
type Client struct {
	// URL is also the address of Syncthing's Web UI.
	URL  string
	key  string
	http http.Client
}

// NewClient reads address and API key from a config.xml, by default the one
// of the Syncthing on this computer.
func NewClient(configPath string) (*Client, error) {
	if configPath == "" {
		if configPath = defaultConfig(); configPath == "" {
			return nil, ErrNeverRan
		}
	}
	contents, err := os.ReadFile(configPath)
	if err != nil {
		return nil, &Error{Message: "The Syncthing configuration was not found", Err: err}
	}
	var config struct {
		GUI struct {
			TLS     bool   `xml:"tls,attr"`
			Address string `xml:"address"`
			Key     string `xml:"apikey"`
		} `xml:"gui"`
	}
	if err := xml.Unmarshal(contents, &config); err != nil {
		return nil, &Error{Message: "The Syncthing configuration is not readable", Err: err}
	}
	host, port, err := net.SplitHostPort(config.GUI.Address)
	if err != nil {
		return nil, &Error{Message: "Syncthing has no web address: " + config.GUI.Address, Err: err}
	}
	if ip := net.ParseIP(host); host == "" || ip.IsUnspecified() {
		host = "127.0.0.1" // it listens on every address
	}
	client := &Client{URL: "http://" + net.JoinHostPort(host, port), key: config.GUI.Key}
	if config.GUI.TLS {
		client.URL = strings.Replace(client.URL, "http", "https", 1)
		certificate, err := os.ReadFile(filepath.Join(filepath.Dir(configPath), "https-cert.pem"))
		if err != nil {
			return nil, &Error{Message: "Syncthing's certificate was not found", Err: err}
		}
		client.http.Transport = trustOnly(certificate)
	}
	return client, nil
}

// trustOnly accepts exactly one certificate, because Syncthing signs its own.
func trustOnly(certificate []byte) *http.Transport {
	block, _ := pem.Decode(certificate)
	return &http.Transport{TLSClientConfig: &tls.Config{
		InsecureSkipVerify: true, // replaced by the check below
		VerifyConnection: func(state tls.ConnectionState) error {
			if block == nil || !bytes.Equal(state.PeerCertificates[0].Raw, block.Bytes) {
				return errors.New("unexpected certificate")
			}
			return nil
		},
	}}
}

// defaultConfig looks where Syncthing itself does, in the same order.
func defaultConfig() string {
	home, _ := os.UserHomeDir()
	directories := []string{os.Getenv("STHOMEDIR"), os.Getenv("STCONFDIR")}
	switch runtime.GOOS {
	case "windows":
		directories = append(directories, filepath.Join(os.Getenv("LOCALAPPDATA"), "Syncthing"))
	case "darwin":
		directories = append(directories, filepath.Join(home, "Library/Application Support/Syncthing"))
	default:
		directories = append(directories,
			filepath.Join(cmp.Or(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config")), "syncthing"),
			filepath.Join(cmp.Or(os.Getenv("XDG_STATE_HOME"), filepath.Join(home, ".local/state")), "syncthing"))
	}
	for _, directory := range directories {
		path := filepath.Join(directory, "config.xml")
		if _, err := os.Stat(path); err == nil && directory != "" {
			return path
		}
	}
	return ""
}

// Get reads something below /rest/.
func (c *Client) Get(ctx context.Context, path string, query url.Values, result any) error {
	return c.request(ctx, http.MethodGet, path, query, nil, result)
}

// request sends body as JSON and decodes the answer into result, unless nil.
func (c *Client) request(ctx context.Context, method, path string, query url.Values, body, result any) error {
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(encoded)
	}
	contents, err := c.send(ctx, method, "rest/"+path, query, payload)
	if err != nil || result == nil {
		return err
	}
	return decode(path, contents, result)
}

// GetPage reads JSON that is not below /rest/.
func (c *Client) GetPage(ctx context.Context, path string, result any) error {
	contents, err := c.send(ctx, http.MethodGet, path, nil, nil)
	if err != nil {
		return err
	}
	return decode(path, contents, result)
}

// QR returns a picture of a text.
func (c *Client) QR(ctx context.Context, text string) ([]byte, error) {
	return c.send(ctx, http.MethodGet, "qr/", url.Values{"text": {text}}, nil)
}

func decode(path string, contents []byte, result any) error {
	if err := json.Unmarshal(contents, result); err != nil {
		return &Error{Message: "Unexpected answer to " + path, Status: http.StatusOK, Err: err}
	}
	return nil
}

func (c *Client) send(ctx context.Context, method, path string, query url.Values, payload io.Reader) ([]byte, error) {
	if _, limited := ctx.Deadline(); !limited {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, requestTimeout)
		defer cancel()
	}
	request, err := http.NewRequestWithContext(ctx, method, c.URL+"/"+path+"?"+query.Encode(), payload)
	if err != nil {
		return nil, err
	}
	request.Header.Set("X-API-Key", c.key)
	response, err := c.http.Do(request)
	if err != nil {
		return nil, &Error{Message: "Syncthing does not answer", Err: err}
	}
	defer response.Body.Close()
	contents, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, &Error{Message: "Syncthing stopped answering", Err: err}
	}
	if response.StatusCode != http.StatusOK {
		detail := cmp.Or(strings.TrimSpace(string(contents)), response.Status)
		return nil, &Error{Message: "Syncthing refused: " + detail, Status: response.StatusCode}
	}
	return contents, nil
}
