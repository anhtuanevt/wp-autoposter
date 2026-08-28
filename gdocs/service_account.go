package gdocs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/oauth2/jwt"
	"google.golang.org/api/drive/v3"
	"google.golang.org/api/option"
)

type ServiceAccountConfig struct {
	CredentialsFile string `yaml:"credentials_file"`
}

type serviceAccountJSON struct {
	Type                    string `json:"type"`
	ProjectID               string `json:"project_id"`
	PrivateKeyID            string `json:"private_key_id"`
	PrivateKey              string `json:"private_key"`
	ClientEmail             string `json:"client_email"`
	ClientID                string `json:"client_id"`
	AuthURI                 string `json:"auth_uri"`
	TokenURI                string `json:"token_uri"`
	AuthProviderX509CertURL string `json:"auth_provider_x509_cert_url"`
	ClientX509CertURL       string `json:"client_x509_cert_url"`
}

func FetchWithServiceAccount(docID, credentialsFile string) (*Result, error) {
	jsonData, err := os.ReadFile(credentialsFile)
	if err != nil {
		return nil, fmt.Errorf("read credentials file: %w", err)
	}

	var sa serviceAccountJSON
	if err := json.Unmarshal(jsonData, &sa); err != nil {
		return nil, fmt.Errorf("parse credentials JSON: %w", err)
	}

	conf := &jwt.Config{
		Email:      sa.ClientEmail,
		PrivateKey: []byte(sa.PrivateKey),
		Scopes:     []string{drive.DriveReadonlyScope},
		TokenURL:   sa.TokenURI,
	}

	ctx := context.Background()
	client := conf.Client(ctx)

	srv, err := drive.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return nil, fmt.Errorf("create drive service: %w", err)
	}

	return fetchDocViaDriveAPI(srv, docID)
}

func fetchDocViaDriveAPI(srv *drive.Service, docID string) (*Result, error) {
	resp, err := srv.Files.Export(docID, "text/html").Download()
	if err != nil {
		return nil, fmt.Errorf("export document via Drive API: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read export response: %w", err)
	}

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("Drive API returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	return parseHTML(body)
}
