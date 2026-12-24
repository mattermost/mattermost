// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package filestore

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	s3 "github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckMandatoryS3Fields(t *testing.T) {
	cfg := FileBackendSettings{}

	err := cfg.CheckMandatoryS3Fields()
	require.Error(t, err)
	require.Equal(t, err.Error(), "missing s3 bucket settings", "should've failed with missing s3 bucket")

	cfg.AmazonS3Bucket = "test-mm"
	err = cfg.CheckMandatoryS3Fields()
	require.NoError(t, err)

	cfg.AmazonS3Endpoint = ""
	err = cfg.CheckMandatoryS3Fields()
	require.NoError(t, err)

	require.Equal(t, "s3.amazonaws.com", cfg.AmazonS3Endpoint, "should've set the endpoint to the default")
}

func TestMakeBucket(t *testing.T) {
	s3Host := os.Getenv("CI_MINIO_HOST")
	if s3Host == "" {
		s3Host = "localhost"
	}

	s3Port := os.Getenv("CI_MINIO_PORT")
	if s3Port == "" {
		s3Port = "9000"
	}

	s3Endpoint := fmt.Sprintf("%s:%s", s3Host, s3Port)

	// Generate a random bucket name
	b := make([]byte, 30)
	rand.Read(b)
	bucketName := base64.StdEncoding.EncodeToString(b)
	bucketName = strings.ToLower(bucketName)
	bucketName = strings.Replace(bucketName, "+", "", -1)
	bucketName = strings.Replace(bucketName, "/", "", -1)

	cfg := FileBackendSettings{
		DriverName:                         model.ImageDriverS3,
		AmazonS3AccessKeyId:                model.MinioAccessKey,
		AmazonS3SecretAccessKey:            model.MinioSecretKey,
		AmazonS3Bucket:                     bucketName,
		AmazonS3Endpoint:                   s3Endpoint,
		AmazonS3Region:                     "",
		AmazonS3PathPrefix:                 "",
		AmazonS3SSL:                        false,
		SkipVerify:                         false,
		AmazonS3RequestTimeoutMilliseconds: 5000,
	}

	fileBackend, err := NewS3FileBackend(cfg)
	require.NoError(t, err)

	err = fileBackend.MakeBucket()
	require.NoError(t, err)
}

func TestTimeout(t *testing.T) {
	s3Host := os.Getenv("CI_MINIO_HOST")
	if s3Host == "" {
		s3Host = "localhost"
	}

	s3Port := os.Getenv("CI_MINIO_PORT")
	if s3Port == "" {
		s3Port = "9000"
	}

	s3Endpoint := fmt.Sprintf("%s:%s", s3Host, s3Port)

	// Generate a random bucket name
	b := make([]byte, 30)
	rand.Read(b)
	bucketName := base64.StdEncoding.EncodeToString(b)
	bucketName = strings.ToLower(bucketName)
	bucketName = strings.Replace(bucketName, "+", "", -1)
	bucketName = strings.Replace(bucketName, "/", "", -1)

	cfg := FileBackendSettings{
		DriverName:                         model.ImageDriverS3,
		AmazonS3AccessKeyId:                model.MinioAccessKey,
		AmazonS3SecretAccessKey:            model.MinioSecretKey,
		AmazonS3Bucket:                     bucketName,
		AmazonS3Endpoint:                   s3Endpoint,
		AmazonS3Region:                     "",
		AmazonS3PathPrefix:                 "",
		AmazonS3SSL:                        false,
		SkipVerify:                         false,
		AmazonS3RequestTimeoutMilliseconds: 0,
	}

	t.Run("MakeBucket", func(t *testing.T) {
		fileBackend, err := NewS3FileBackend(cfg)
		require.NoError(t, err)

		err = fileBackend.MakeBucket()
		require.True(t, errors.Is(err, context.DeadlineExceeded))
	})

	t.Run("WriteFile", func(t *testing.T) {
		cfg.AmazonS3RequestTimeoutMilliseconds = 1000

		fileBackend, err := NewS3FileBackend(cfg)
		require.NoError(t, err)

		err = fileBackend.MakeBucket()
		require.NoError(t, err)

		r, w := io.Pipe()
		go func() {
			defer w.Close()
			for range 10 {
				_, writeErr := w.Write([]byte("data"))
				require.NoError(t, writeErr)
				time.Sleep(time.Millisecond * 200)
			}
		}()

		_, err = fileBackend.WriteFile(r, "tests/"+randomString()+".png")
		require.True(t, errors.Is(err, context.DeadlineExceeded))
	})
}

func TestInsecureMakeBucket(t *testing.T) {
	s3Host := os.Getenv("CI_MINIO_HOST")
	if s3Host == "" {
		s3Host = "localhost"
	}

	s3Port := os.Getenv("CI_MINIO_PORT")
	if s3Port == "" {
		s3Port = "9000"
	}

	s3Endpoint := fmt.Sprintf("%s:%s", s3Host, s3Port)

	proxySelfSignedHTTPS := newTLSProxyServer(&url.URL{Scheme: "http", Host: s3Endpoint})
	defer proxySelfSignedHTTPS.Close()

	enableInsecure, secure := true, false

	testCases := []struct {
		description     string
		skipVerify      bool
		expectedAllowed bool
	}{
		{"allow self-signed HTTPS when insecure enabled", enableInsecure, true},
		{"reject self-signed HTTPS when secured", secure, false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.description, func(t *testing.T) {
			// Generate a random bucket name
			b := make([]byte, 30)
			rand.Read(b)
			bucketName := base64.StdEncoding.EncodeToString(b)
			bucketName = strings.ToLower(bucketName)
			bucketName = strings.Replace(bucketName, "+", "", -1)
			bucketName = strings.Replace(bucketName, "/", "", -1)

			cfg := FileBackendSettings{
				DriverName:                         model.ImageDriverS3,
				AmazonS3AccessKeyId:                model.MinioAccessKey,
				AmazonS3SecretAccessKey:            model.MinioSecretKey,
				AmazonS3Bucket:                     bucketName,
				AmazonS3Endpoint:                   proxySelfSignedHTTPS.URL[8:],
				AmazonS3Region:                     "",
				AmazonS3PathPrefix:                 "",
				AmazonS3SSL:                        true,
				SkipVerify:                         testCase.skipVerify,
				AmazonS3RequestTimeoutMilliseconds: 5000,
			}

			fileBackend, err := NewS3FileBackend(cfg)
			require.NoError(t, err)

			err = fileBackend.MakeBucket()
			if testCase.expectedAllowed {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
		})
	}
}
func newTLSProxyServer(backend *url.URL) *httptest.Server {
	return httptest.NewTLSServer(httputil.NewSingleHostReverseProxy(backend))
}

func TestS3WithCancel(t *testing.T) {
	// Some of these tests use time.Sleep to wait for the timeout to expire.
	// They are run in parallel to reduce wait times.

	t.Run("zero timeout", func(t *testing.T) {
		t.Parallel()
		r, ctx := newMockS3WithCancel(0, nil)

		time.Sleep(10 * time.Millisecond) // give the context time to cancel

		require.False(t, r.CancelTimeout())
		require.Error(t, ctx.Err())
	})

	t.Run("timeout", func(t *testing.T) {
		t.Parallel()
		r, ctx := newMockS3WithCancel(50*time.Millisecond, nil)

		time.Sleep(100 * time.Millisecond) // give the context time to cancel

		require.False(t, r.CancelTimeout())
		require.Error(t, ctx.Err())
	})

	t.Run("timeout cancel", func(t *testing.T) {
		t.Parallel()
		r, ctx := newMockS3WithCancel(50*time.Millisecond, nil)

		time.Sleep(10 * time.Millisecond) // give the context time to cancel

		require.True(t, r.CancelTimeout())
		require.NoError(t, ctx.Err())

		time.Sleep(100 * time.Millisecond) // wait for the original (canceled) timeout to expire

		require.False(t, r.CancelTimeout())
		require.NoError(t, ctx.Err())
		require.NoError(t, r.Close())
	})

	t.Run("timeout closed", func(t *testing.T) {
		t.Parallel()
		r, ctx := newMockS3WithCancel(50*time.Millisecond, nil)

		time.Sleep(10 * time.Millisecond) // give the context time to cancel

		require.True(t, r.CancelTimeout())
		require.NoError(t, ctx.Err())
		require.NoError(t, r.Close())

		time.Sleep(100 * time.Millisecond) // wait for the original (canceled) timeout to expire

		require.False(t, r.CancelTimeout())
		require.Error(t, ctx.Err())
		require.NoError(t, r.Close())
	})

	t.Run("close cancel close", func(t *testing.T) {
		t.Parallel()
		r, ctx := newMockS3WithCancel(50*time.Millisecond, nil)

		time.Sleep(10 * time.Millisecond) // give the context time to cancel

		require.True(t, r.CancelTimeout())
		require.NoError(t, r.Close())
		require.Error(t, ctx.Err())
		require.False(t, r.CancelTimeout())
		require.Error(t, ctx.Err())
		require.NoError(t, r.Close())
	})

	t.Run("close error", func(t *testing.T) {
		t.Parallel()
		r, ctx := newMockS3WithCancel(50*time.Millisecond, errors.New("test error"))

		time.Sleep(10 * time.Millisecond) // give the context time to cancel

		require.NoError(t, ctx.Err())
		require.Error(t, r.Close())
		require.False(t, r.CancelTimeout())
		require.Error(t, ctx.Err())
	})
}

func newMockS3WithCancel(timeout time.Duration, closeErr error) (*fauxCloser, context.Context) {
	ctx, cancel := context.WithCancel(context.Background())
	return &fauxCloser{
		s3WithCancel: &s3WithCancel{
			Object: &s3.Object{},
			timer:  time.AfterFunc(timeout, cancel),
			cancel: cancel,
		},
		closeErr: closeErr,
	}, ctx
}

type fauxCloser struct {
	*s3WithCancel
	closeErr error
}

func (fc fauxCloser) Close() error {
	fc.s3WithCancel.timer.Stop()
	fc.s3WithCancel.cancel()
	return fc.closeErr
}

func TestListDirectory(t *testing.T) {
	s3Host := os.Getenv("CI_MINIO_HOST")
	if s3Host == "" {
		s3Host = "localhost"
	}

	s3Port := os.Getenv("CI_MINIO_PORT")
	if s3Port == "" {
		s3Port = "9000"
	}

	s3Endpoint := fmt.Sprintf("%s:%s", s3Host, s3Port)

	cfg := FileBackendSettings{
		DriverName:                         driverS3,
		AmazonS3AccessKeyId:                "minioaccesskey",
		AmazonS3SecretAccessKey:            "miniosecretkey",
		AmazonS3Bucket:                     "mattermost-test-1",
		AmazonS3Region:                     "",
		AmazonS3Endpoint:                   s3Endpoint,
		AmazonS3PathPrefix:                 "",
		AmazonS3SSL:                        false,
		AmazonS3SSE:                        false,
		AmazonS3RequestTimeoutMilliseconds: 5000,
	}

	fileBackend, err := NewS3FileBackend(cfg)
	require.NoError(t, err)

	found, err := fileBackend.client.BucketExists(context.Background(), cfg.AmazonS3Bucket)
	require.NoError(t, err)

	if !found {
		err = fileBackend.MakeBucket()
		require.NoError(t, err)
	}

	fileBackend.pathPrefix = "19700101/"
	require.NoError(t, err)
	b := []byte("test")

	path1 := "19700101/" + randomString() + ".txt"
	_, err = fileBackend.WriteFile(bytes.NewReader(b), path1)
	require.NoError(t, err, "Failed to write file1 to S3")

	_, err = fileBackend.ListDirectory("")
	var pErr *fs.PathError
	assert.True(t, errors.As(err, &pErr), "error is not of type fs.PathError")

	err = fileBackend.RemoveFile(path1)
	require.NoError(t, err, "Failed to remove file1 from S3")

	err = fileBackend.RemoveDirectory("19700101")
	require.NoError(t, err)
}

func TestWriteFileVideoMimeTypes(t *testing.T) {
	s3Host := os.Getenv("CI_MINIO_HOST")
	if s3Host == "" {
		s3Host = "localhost"
	}

	s3Port := os.Getenv("CI_MINIO_PORT")
	if s3Port == "" {
		s3Port = "9000"
	}

	s3Endpoint := fmt.Sprintf("%s:%s", s3Host, s3Port)

	// Generate a random bucket name
	b := make([]byte, 30)
	rand.Read(b)
	bucketName := base64.StdEncoding.EncodeToString(b)
	bucketName = strings.ToLower(bucketName)
	bucketName = strings.Replace(bucketName, "+", "", -1)
	bucketName = strings.Replace(bucketName, "/", "", -1)

	cfg := FileBackendSettings{
		DriverName:                         model.ImageDriverS3,
		AmazonS3AccessKeyId:                model.MinioAccessKey,
		AmazonS3SecretAccessKey:            model.MinioSecretKey,
		AmazonS3Bucket:                     bucketName,
		AmazonS3Endpoint:                   s3Endpoint,
		AmazonS3SSL:                        false,
		AmazonS3RequestTimeoutMilliseconds: 5000,
	}

	fileBackend, err := NewS3FileBackend(cfg)
	require.NoError(t, err)

	err = fileBackend.MakeBucket()
	require.NoError(t, err)

	// Test video types
	// Test video types with multiple valid MIME types
	testContent := []byte("test-video-content")
	videoTypes := map[string][]string{
		".avi":  {"video/vnd.avi", "video/x-msvideo"},
		".mpeg": {"video/mpeg"},
		".mp4":  {"video/mp4"},
	}

	for ext, validMimeTypes := range videoTypes {
		t.Run(strings.TrimPrefix(ext, "."), func(t *testing.T) {
			path := "test" + ext
			reader := bytes.NewReader(testContent)

			written, err := fileBackend.WriteFile(reader, path)
			require.NoError(t, err)
			require.Equal(t, int64(len(testContent)), written)

			// Verify the file exists with correct mime type
			props, err := fileBackend.client.StatObject(
				context.Background(),
				bucketName,
				path,
				s3.StatObjectOptions{},
			)
			require.NoError(t, err)

			// Ensure the MIME type is one of the expected values
			assert.Contains(t, validMimeTypes, props.ContentType, "Unexpected MIME type: %s", props.ContentType)

			defer func() {
				err = fileBackend.RemoveFile(path)
				require.NoError(t, err)
			}()
		})
	}
}

func TestWriteAndAppendUnknownSize(t *testing.T) {
	s3Host := cmp.Or(os.Getenv("CI_MINIO_HOST"), "localhost")

	s3Port := cmp.Or(os.Getenv("CI_MINIO_PORT"), "9000")

	s3Endpoint := fmt.Sprintf("%s:%s", s3Host, s3Port)

	cfg := FileBackendSettings{
		DriverName:                         model.ImageDriverS3,
		AmazonS3AccessKeyId:                model.MinioAccessKey,
		AmazonS3SecretAccessKey:            model.MinioSecretKey,
		AmazonS3Bucket:                     "unknown-size-" + strings.ToLower(model.NewId()),
		AmazonS3Endpoint:                   s3Endpoint,
		AmazonS3SSL:                        false,
		AmazonS3RequestTimeoutMilliseconds: 30000,
	}

	fileBackend, err := NewS3FileBackend(cfg)
	require.NoError(t, err)
	require.NoError(t, fileBackend.MakeBucket())

	// The first part of an append must be at least 5MiB for the server-side compose.
	first := bytes.Repeat([]byte("a"), 5*1024*1024)
	appended := []byte("appended data")

	testWriteAndAppend := func(t *testing.T, fileBackend *S3FileBackend) {
		path := "tests/" + randomString() + ".txt"
		t.Cleanup(func() {
			require.NoError(t, fileBackend.RemoveFile(path))
		})

		written, err := fileBackend.WriteFile(io.MultiReader(bytes.NewReader(first)), path)
		require.NoError(t, err)
		assert.Equal(t, int64(len(first)), written)

		written, err = fileBackend.AppendFile(io.MultiReader(bytes.NewReader(appended)), path)
		require.NoError(t, err)
		assert.Equal(t, int64(len(appended)), written)

		data, err := fileBackend.ReadFile(path)
		require.NoError(t, err)
		require.Equal(t, append(first, appended...), data)
	}

	t.Run("S3 endpoint", func(t *testing.T) {
		testWriteAndAppend(t, fileBackend)
	})

	// minio-go uploads objects of unknown size to Google Cloud Storage in a
	// single PUT and reports the size it was given (-1) instead of the bytes sent.
	t.Run("Google Cloud Storage endpoint", func(t *testing.T) {
		googleBackend, err := NewS3FileBackend(cfg)
		require.NoError(t, err)

		var unknownLengthPuts atomic.Int32
		googleBackend.client = newGoogleEndpointS3Client(t, s3Endpoint, &unknownLengthPuts)

		testWriteAndAppend(t, googleBackend)
		assert.Equal(t, int32(2), unknownLengthPuts.Load(), "expected the write and the append to each be sent as a single PUT without a Content-Length")

		// Readers that know their length are sent with it, unwrapped, so
		// minio-go can seek back and retry them.
		path := "tests/" + randomString() + ".txt"
		t.Cleanup(func() {
			require.NoError(t, googleBackend.RemoveFile(path))
		})
		written, err := googleBackend.WriteFile(bytes.NewReader(first), path)
		require.NoError(t, err)
		assert.Equal(t, int64(len(first)), written)
		written, err = googleBackend.AppendFile(strings.NewReader(string(appended)), path)
		require.NoError(t, err)
		assert.Equal(t, int64(len(appended)), written)
		assert.Equal(t, int32(2), unknownLengthPuts.Load(), "expected readers with a Len method to be sent with a Content-Length")

		// A partly read reader uploads only what is left, even when the
		// remainder is large enough for minio-go's multipart upload.
		prefix := []byte("already read")
		partlyReadPath := "tests/" + randomString() + ".txt"
		t.Cleanup(func() {
			require.NoError(t, googleBackend.RemoveFile(partlyReadPath))
		})
		partlyRead := bytes.NewReader(append(append([]byte{}, prefix...), first...))
		_, err = partlyRead.Read(make([]byte, len(prefix)))
		require.NoError(t, err)
		written, err = googleBackend.WriteFile(partlyRead, partlyReadPath)
		require.NoError(t, err)
		assert.Equal(t, int64(len(first)), written)
		data, err := googleBackend.ReadFile(partlyReadPath)
		require.NoError(t, err)
		require.Equal(t, first, data)
	})
}

func TestReaderWithKnownSize(t *testing.T) {
	content := []byte("0123456789")

	t.Run("reader without a length is unknown", func(t *testing.T) {
		r := io.MultiReader(bytes.NewReader(content))
		got, size := readerWithKnownSize(r)
		assert.Equal(t, int64(-1), size)
		assert.Same(t, r, got)
	})

	t.Run("buffer is kept as is", func(t *testing.T) {
		buf := bytes.NewBuffer(content)
		got, size := readerWithKnownSize(buf)
		assert.Equal(t, int64(len(content)), size)
		assert.Same(t, buf, got)
	})

	t.Run("seekable readers start at their current position", func(t *testing.T) {
		readers := map[string]func() io.Reader{
			"bytes.Reader":   func() io.Reader { return bytes.NewReader(content) },
			"strings.Reader": func() io.Reader { return strings.NewReader(string(content)) },
		}
		for name, newReader := range readers {
			t.Run(name, func(t *testing.T) {
				r := newReader()
				_, err := io.ReadFull(r, make([]byte, 4))
				require.NoError(t, err)

				got, size := readerWithKnownSize(r)
				assert.Equal(t, int64(6), size)
				_, isReaderAt := got.(io.ReaderAt)
				_, isSeeker := got.(io.Seeker)
				assert.True(t, isReaderAt && isSeeker, "expected the reader to stay seekable")

				read, err := io.ReadAll(got)
				require.NoError(t, err)
				assert.Equal(t, "456789", string(read))

				ra := got.(io.ReaderAt)
				buf := make([]byte, 6)
				_, err = ra.ReadAt(buf, 0)
				require.NoError(t, err)
				assert.Equal(t, "456789", string(buf))
			})
		}
	})
}

// newGoogleEndpointS3Client returns a client addressed to storage.googleapis.com
// whose requests are sent to the given MinIO endpoint through a TLS proxy. Like
// GCS, the proxy accepts uploads without a Content-Length, which MinIO rejects.
// The proxy keeps the Host header, so request signatures stay valid.
func newGoogleEndpointS3Client(t *testing.T, minioEndpoint string, unknownLengthPuts *atomic.Int32) *s3.Client {
	proxy := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: minioEndpoint})

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength < 0 {
			unknownLengthPuts.Add(1)
			body, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			r.ContentLength = int64(len(body))
			r.TransferEncoding = nil
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
		},
	}

	// Use TLS, as GCS does: over plain HTTP, minio-go's unknown-size PUT to a
	// Google endpoint fails ("ContentLength=-1 with Body length N") instead of
	// reaching the single-PUT path under test.
	client, err := s3.New("storage.googleapis.com", &s3.Options{
		Creds:        credentials.NewStaticV4(model.MinioAccessKey, model.MinioSecretKey, ""),
		Secure:       true,
		Region:       "us-east-1",
		BucketLookup: s3.BucketLookupPath,
		Transport:    transport,
	})
	require.NoError(t, err)

	return client
}
