package auth

import (
	"context"
	"fmt"
	"os"
	"strings"

	firebase "firebase.google.com/go/v4"
	fbauth "firebase.google.com/go/v4/auth"
	"google.golang.org/api/option"
)

// VerifiedToken holds the minimal identity claims trusted from Firebase.
type VerifiedToken struct {
	UID           string
	Email         string
	EmailVerified bool
	MFASatisfied  bool
}

// TokenVerifier verifies Firebase ID tokens.
type TokenVerifier interface {
	VerifyIDToken(ctx context.Context, idToken string) (VerifiedToken, error)
	VerifyIDTokenAndCheckRevoked(ctx context.Context, idToken string) (VerifiedToken, error)
}

// FirebaseVerifier wraps Firebase Admin SDK auth client.
type FirebaseVerifier struct {
	client *fbauth.Client
}

// NewFirebaseVerifier initializes a Firebase Admin Auth client.
// When FIREBASE_AUTH_EMULATOR_HOST is set, the SDK connects to the local emulator automatically.
// When GOOGLE_APPLICATION_CREDENTIALS is unset outside the emulator, it initializes without ADC
// so VerifyIDToken can still verify JWT signatures using Firebase's public certificates.
func NewFirebaseVerifier(ctx context.Context, projectID string) (*FirebaseVerifier, error) {
	var opts []option.ClientOption
	if os.Getenv("GOOGLE_APPLICATION_CREDENTIALS") == "" && os.Getenv("FIREBASE_AUTH_EMULATOR_HOST") == "" {
		opts = append(opts, option.WithoutAuthentication())
	}
	app, err := firebase.NewApp(ctx, &firebase.Config{ProjectID: projectID}, opts...)
	if err != nil {
		return nil, fmt.Errorf("init firebase app: %w", err)
	}
	client, err := app.Auth(ctx)
	if err != nil {
		return nil, fmt.Errorf("init firebase auth client: %w", err)
	}
	return &FirebaseVerifier{client: client}, nil
}

// VerifyIDToken verifies signature, expiry, and audience of a Firebase ID token.
func (f *FirebaseVerifier) VerifyIDToken(ctx context.Context, idToken string) (VerifiedToken, error) {
	tok, err := f.client.VerifyIDToken(ctx, idToken)
	if err != nil {
		return VerifiedToken{}, fmt.Errorf("verify id token: %w", err)
	}
	return extractVerifiedToken(tok), nil
}

// VerifyIDTokenAndCheckRevoked verifies the token and ensures refresh tokens were not revoked.
func (f *FirebaseVerifier) VerifyIDTokenAndCheckRevoked(ctx context.Context, idToken string) (VerifiedToken, error) {
	tok, err := f.client.VerifyIDTokenAndCheckRevoked(ctx, idToken)
	if err != nil {
		return VerifiedToken{}, fmt.Errorf("verify id token and check revoked: %w", err)
	}
	return extractVerifiedToken(tok), nil
}

func extractVerifiedToken(tok *fbauth.Token) VerifiedToken {
	email, _ := tok.Claims["email"].(string)
	emailVerified, _ := tok.Claims["email_verified"].(bool)
	mfa := false
	if fbMap, ok := tok.Claims["firebase"].(map[string]any); ok {
		if sf, ok := fbMap["sign_in_second_factor"].(string); ok && strings.TrimSpace(sf) != "" {
			mfa = true
		}
	}
	return VerifiedToken{
		UID:           tok.UID,
		Email:         email,
		EmailVerified: emailVerified,
		MFASatisfied:  mfa,
	}
}
