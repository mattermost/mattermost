// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package transport

import (
	"context"
	"errors"
	"io"
	"slices"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
)

const uploadChunkSize = 64 * 1024

// UploadHandler runs the FileWillBeUploaded hook of a v1 plugin. It reads the file from file while it
// writes the replacement, if there is one, to replacement. The arguments and the result are encoded
// by the plugin package.
type UploadHandler func(ctx context.Context, arguments []byte, file io.Reader, replacement io.Writer) (result []byte, err error)

type uploadStream interface {
	Send(*pb.FileUploadFrame) error
	Recv() (*pb.FileUploadFrame, error)
}

// uploadReader receives the file only as fast as it is read.
type uploadReader struct {
	stream uploadStream
	rest   []byte
	err    error
}

func (r *uploadReader) Read(p []byte) (int, error) {
	for len(r.rest) == 0 {
		if r.err != nil {
			return 0, r.err
		}
		frame, err := r.stream.Recv()
		r.rest, r.err = frame.GetData(), err
	}
	n := copy(p, r.rest)
	r.rest = r.rest[n:]
	return n, nil
}

type uploadWriter struct{ stream uploadStream }

func (w uploadWriter) Write(p []byte) (int, error) {
	written := 0
	for chunk := range slices.Chunk(p, uploadChunkSize) {
		if err := w.stream.Send(&pb.FileUploadFrame{Frame: &pb.FileUploadFrame_Data{Data: slices.Clone(chunk)}}); err != nil {
			return written, err
		}
		written += len(chunk)
	}
	return written, nil
}

func (s *bridgeGRPCServer) FileWillBeUploaded(stream pb.BridgeService_FileWillBeUploadedServer) error {
	if err := s.enter(""); err != nil {
		return err
	}
	defer s.leave()

	if s.cfg.UploadHandler == nil {
		return status.Error(codes.Unimplemented, "bridge upload handler not configured")
	}
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	if err = stream.Send(&pb.FileUploadFrame{}); err != nil {
		return err
	}
	result, err := s.cfg.UploadHandler(stream.Context(), first.GetArguments(), &uploadReader{stream: stream}, uploadWriter{stream})
	if err != nil {
		return err
	}
	return stream.Send(&pb.FileUploadFrame{Frame: &pb.FileUploadFrame_Result{Result: result}})
}

// FileWillBeUploaded sends file to one replica and writes the replacement to replacement while it
// arrives. The replacement is complete only if the error is nil. progress is called for every part.
func (c *BridgeClient) FileWillBeUploaded(ctx context.Context, arguments []byte, file io.Reader, replacement io.Writer, progress func()) ([]byte, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// The file can be read only once, so another replica is tried only before that.
	var stream pb.BridgeService_FileWillBeUploadedClient
	err := c.failover(ctx, 4, func(endpoint string, _ error) (bool, error) {
		conn, err := c.getConn(endpoint)
		if err != nil {
			return true, err
		}
		stream, err = pb.NewBridgeServiceClient(conn).FileWillBeUploaded(ctx)
		if err == nil {
			// If this fails, Recv says why.
			_ = stream.Send(&pb.FileUploadFrame{Frame: &pb.FileUploadFrame_Arguments{Arguments: arguments}})
			_, err = stream.Recv()
		}
		if err != nil && isRetryableStreamErr(ctx, err) {
			c.evictConn(endpoint, conn)
			return true, err
		}
		return false, err
	})
	if err != nil {
		return nil, err
	}

	sent := make(chan error, 1)
	go func() {
		sendErr := sendFile(stream, file, progress)
		if sendErr != nil {
			// Closing the stream instead would look like the end of the file.
			cancel()
		}
		sent <- sendErr
	}()
	result, err := receiveReplacement(stream, replacement, progress)
	cancel()
	// The caller may close the file as soon as this returns.
	if readErr := <-sent; err != nil && readErr != nil {
		return nil, readErr
	}
	return result, err
}

// sendFile returns an error only if the file could not be read.
func sendFile(stream pb.BridgeService_FileWillBeUploadedClient, file io.Reader, progress func()) error {
	buf := make([]byte, uploadChunkSize)
	for {
		n, readErr := file.Read(buf)
		if n > 0 {
			if _, err := (uploadWriter{stream}).Write(buf[:n]); err != nil {
				return nil
			}
			progress()
		}
		if readErr == io.EOF {
			_ = stream.CloseSend()
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

func receiveReplacement(stream uploadStream, replacement io.Writer, progress func()) ([]byte, error) {
	for {
		frame, err := stream.Recv()
		if err == io.EOF {
			return nil, errors.New("the plugin did not answer")
		}
		if err != nil {
			return nil, err
		}
		progress()
		if result, ok := frame.GetFrame().(*pb.FileUploadFrame_Result); ok {
			return result.Result, nil
		}
		if _, err = replacement.Write(frame.GetData()); err != nil {
			return nil, err
		}
	}
}
