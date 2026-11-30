package storage

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type mockS3 struct {
	putInput    *s3.PutObjectInput
	putBody     string
	deleteInput *s3.DeleteObjectInput
}

func (m *mockS3) PutObject(_ context.Context, input *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	m.putInput = input
	body, err := io.ReadAll(input.Body)
	m.putBody = string(body)
	return &s3.PutObjectOutput{}, err
}

func (m *mockS3) DeleteObject(_ context.Context, input *s3.DeleteObjectInput, _ ...func(*s3.Options)) (*s3.DeleteObjectOutput, error) {
	m.deleteInput = input
	return &s3.DeleteObjectOutput{}, nil
}

type mockPresigner struct {
	input   *s3.GetObjectInput
	expires time.Duration
}

func (m *mockPresigner) PresignGetObject(_ context.Context, input *s3.GetObjectInput, options ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error) {
	m.input = input
	config := s3.PresignOptions{}
	for _, option := range options {
		option(&config)
	}
	m.expires = config.Expires
	return &v4.PresignedHTTPRequest{URL: "https://account.r2.cloudflarestorage.com/private/resumes/file.pdf?signature=temporary"}, nil
}

func TestR2UploadPresignAndDelete(t *testing.T) {
	client := &mockS3{}
	presigner := &mockPresigner{}
	store := &R2{client: client, presign: presigner, bucket: "private"}
	ctx := context.Background()

	if err := store.Put(ctx, "resumes/file.pdf", "application/pdf", []byte("pdf-bytes")); err != nil {
		t.Fatal(err)
	}
	if aws.ToString(client.putInput.Bucket) != "private" || aws.ToString(client.putInput.Key) != "resumes/file.pdf" {
		t.Fatalf("unexpected upload target: %#v", client.putInput)
	}
	if aws.ToString(client.putInput.ContentType) != "application/pdf" || client.putBody != "pdf-bytes" {
		t.Fatalf("unexpected uploaded object: %#v body=%q", client.putInput, client.putBody)
	}

	url, err := store.PresignGet(ctx, "resumes/file.pdf", 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(url, "signature=temporary") || aws.ToString(presigner.input.Key) != "resumes/file.pdf" || presigner.expires != 10*time.Minute {
		t.Fatalf("unexpected signed URL request: url=%q input=%#v expires=%v", url, presigner.input, presigner.expires)
	}

	if err := store.Delete(ctx, "resumes/file.pdf"); err != nil {
		t.Fatal(err)
	}
	if aws.ToString(client.deleteInput.Bucket) != "private" || aws.ToString(client.deleteInput.Key) != "resumes/file.pdf" {
		t.Fatalf("unexpected delete target: %#v", client.deleteInput)
	}
}

func TestNewR2RequiresAllConfiguration(t *testing.T) {
	if _, err := NewR2(Config{AccountID: "account"}); err == nil {
		t.Fatal("expected incomplete R2 config to fail")
	}
}
