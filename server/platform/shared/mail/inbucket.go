// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package mail

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	InbucketAPI = "/api/v1/mailbox/"
)

// OutputJSONHeader holds the received Header to test sending emails (inbucket)
type JSONMessageHeaderInbucket []struct {
	Mailbox             string
	ID                  string `json:"Id"`
	From, Subject, Date string
	To                  []string
	Size                int
}

// OutputJSONMessage holds the received Message fto test sending emails (inbucket)
type JSONMessageInbucket struct {
	Mailbox             string
	ID                  string `json:"Id"`
	From, Subject, Date string
	Size                int
	Header              map[string][]string
	Body                struct {
		Text string
		HTML string `json:"Html"`
	}
	Attachments []struct {
		Filename     string
		ContentType  string `json:"content-type"`
		DownloadLink string `json:"download-link"`
		Bytes        []byte `json:"-"`
	}
}

// ParseEmail returns the name of the Inbucket mailbox for email. Inbucket cuts
// the mailbox name at the first "+", so such an address would read a mailbox
// shared with other tests and is rejected.
func ParseEmail(email string) (string, error) {
	localPart, _, found := strings.Cut(email, "@")
	if !found {
		return "", fmt.Errorf("invalid email address %q", email)
	}
	if strings.Contains(localPart, "+") {
		return "", fmt.Errorf("email address %q contains \"+\" and would use a shared Inbucket mailbox; use model.NewTestEmail()", email)
	}
	return localPart, nil
}

func GetMailBox(email string) (results JSONMessageHeaderInbucket, err error) {
	parsedEmail, err := ParseEmail(email)
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("%s%s%s", getInbucketHost(), InbucketAPI, parsedEmail)
	resp, err := http.Get(url)

	if err != nil {
		return nil, err
	}

	defer func() {
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}()

	if resp.Body == nil {
		return nil, fmt.Errorf("no mailbox")
	}

	var record JSONMessageHeaderInbucket
	err = json.NewDecoder(resp.Body).Decode(&record)
	if err != nil {
		return nil, fmt.Errorf("error: %w", err)
	}
	if len(record) == 0 {
		return nil, fmt.Errorf("no mailbox")
	}

	return record, nil
}

func GetMessageFromMailbox(email, id string) (JSONMessageInbucket, error) {
	var record JSONMessageInbucket

	parsedEmail, err := ParseEmail(email)
	if err != nil {
		return record, err
	}

	url := fmt.Sprintf("%s%s%s/%s", getInbucketHost(), InbucketAPI, parsedEmail, id)
	emailResponse, err := http.Get(url)
	if err != nil {
		return record, err
	}
	defer func() {
		io.Copy(io.Discard, emailResponse.Body)
		emailResponse.Body.Close()
	}()

	if err = json.NewDecoder(emailResponse.Body).Decode(&record); err != nil {
		return record, err
	}

	// download attachments
	if len(record.Attachments) > 0 {
		for i := range record.Attachments {
			var bytes []byte
			bytes, err = downloadAttachment(record.Attachments[i].DownloadLink)
			if err != nil {
				return record, err
			}
			record.Attachments[i].Bytes = make([]byte, len(bytes))
			copy(record.Attachments[i].Bytes, bytes)
		}
	}

	return record, err
}

func downloadAttachment(url string) ([]byte, error) {
	attachmentResponse, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer attachmentResponse.Body.Close()

	buf := new(bytes.Buffer)
	io.Copy(buf, attachmentResponse.Body)
	return buf.Bytes(), nil
}

func DeleteMailBox(email string) (err error) {
	parsedEmail, err := ParseEmail(email)
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s%s%s", getInbucketHost(), InbucketAPI, parsedEmail)
	req, err := http.NewRequest("DELETE", url, nil)
	if err != nil {
		return err
	}

	client := &http.Client{}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return nil
}

// WaitForMailbox polls the mailbox for email until it holds at least one
// message or timeout elapses.
func WaitForMailbox(email string, timeout time.Duration) (JSONMessageHeaderInbucket, error) {
	if _, err := ParseEmail(email); err != nil {
		return nil, err
	}

	deadline := time.Now().Add(timeout)
	for {
		mailbox, err := GetMailBox(email)
		if err == nil {
			return mailbox, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("no email received for %s within %s: %w", email, timeout, err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func RetryInbucket(attempts int, callback func() error) (err error) {
	for i := 0; ; i++ {
		err = callback()
		if err == nil {
			return nil
		}

		if i >= (attempts - 1) {
			break
		}

		time.Sleep(5 * time.Second)

		fmt.Println("retrying...")
	}
	return fmt.Errorf("after %d attempts, last error: %s", attempts, err)
}

func getInbucketHost() (host string) {
	inbucket_host := cmp.Or(os.Getenv("CI_INBUCKET_HOST"), "localhost")

	inbucket_port := cmp.Or(os.Getenv("CI_INBUCKET_PORT"), "9001")
	return "http://" + net.JoinHostPort(inbucket_host, inbucket_port)
}
