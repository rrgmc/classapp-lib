package classapp

import (
	"context"
	"errors"
	"fmt"
)

// Contact identifies a user for the authentication flow. Exactly one of Email
// or Phone must be set.
type Contact struct {
	Email string
	Phone string
}

func (ct Contact) validate() error {
	if (ct.Email == "") == (ct.Phone == "") {
		return fmt.Errorf("classapp: exactly one of Contact.Email or Contact.Phone is required")
	}
	return nil
}

// address returns the single non-empty contact value, used as the "address"
// bound to a one-time code.
func (ct Contact) address() string {
	if ct.Email != "" {
		return ct.Email
	}
	return ct.Phone
}

// apply writes the contact into a variables map as either an "email" or a
// "phone" key, matching the shape the login mutations expect.
func (ct Contact) apply(vars map[string]any) {
	if ct.Email != "" {
		vars["email"] = ct.Email
	} else {
		vars["phone"] = ct.Phone
	}
}

// AuthUser is the minimal account information returned by an authentication
// step.
type AuthUser struct {
	ID          int64
	Language    string
	IsMaster    bool
	HasPassword bool
}

// AuthResult carries the outcome of an authentication step.
type AuthResult struct {
	// Token is the bearer access token to pass to New. It is empty when
	// RequiresOTP is true; complete the flow with SendCode and LoginWithCode
	// to obtain one.
	Token string
	// RefreshToken is the long-lived token the web client uses to renew the
	// access token. It may be empty.
	RefreshToken string
	// RequiresOTP reports that the password was accepted but a one-time code
	// is still required before a usable Token is issued.
	RequiresOTP bool
	// User is the authenticated account. It is only fully populated once a
	// token is issued.
	User AuthUser
}

// AuthMethod describes how a contact is expected to authenticate.
type AuthMethod struct {
	// Method is the server-reported method, typically "password" or a
	// passwordless/code method.
	Method string
	// IsNewUser reports that the contact has no account yet.
	IsNewUser bool
}

// Authenticator runs the ClassApp login flow to obtain a bearer token, which
// is then passed to New. It holds no token of its own and is safe for
// concurrent use.
type Authenticator struct {
	client *Client
}

// NewAuthenticator creates an Authenticator. The same Options as New apply
// (endpoint, HTTP client, locale, timezone, ...); the token-related behavior
// is unused because the login mutations run before a token exists.
func NewAuthenticator(opts ...Option) (*Authenticator, error) {
	c, err := newClient("", opts...)
	if err != nil {
		return nil, err
	}
	return &Authenticator{client: c}, nil
}

// authUserResponse mirrors the user shape shared by the login mutations.
type authUserResponse struct {
	ID            int64  `json:"id"`
	Language      string `json:"language"`
	IsMaster      bool   `json:"isMaster"`
	HasPassword   bool   `json:"hasPassword"`
	OauthProvider struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
	} `json:"oauthProvider"`
}

// result converts a decoded user into an AuthResult. When requiresOTP is true
// the access token is withheld because it is not yet usable; otherwise it must
// be there.
func (u authUserResponse) result(requiresOTP bool) (*AuthResult, error) {
	res := &AuthResult{
		RefreshToken: u.OauthProvider.RefreshToken,
		RequiresOTP:  requiresOTP,
		User: AuthUser{
			ID:          u.ID,
			Language:    u.Language,
			IsMaster:    u.IsMaster,
			HasPassword: u.HasPassword,
		},
	}
	if !requiresOTP {
		if u.OauthProvider.AccessToken == "" {
			return nil, &DecodeError{Err: errors.New("login returned no access token")}
		}
		res.Token = u.OauthProvider.AccessToken
	}
	return res, nil
}

// AuthenticationMethod reports how the given contact should authenticate. It is
// optional: callers that already intend to use a password may call
// LoginWithPassword directly.
func (a *Authenticator) AuthenticationMethod(ctx context.Context, contact Contact) (*AuthMethod, error) {
	if err := contact.validate(); err != nil {
		return nil, err
	}
	vars := map[string]any{}
	contact.apply(vars)
	var data struct {
		GetAuthenticationMethod struct {
			AuthenticationMethod string `json:"authenticationMethod"`
			IsNewUser            bool   `json:"isNewUser"`
		} `json:"getAuthenticationMethod"`
	}
	if err := a.client.execute(ctx, opGetAuthenticationMethod, vars, &data); err != nil {
		return nil, err
	}
	return &AuthMethod{
		Method:    data.GetAuthenticationMethod.AuthenticationMethod,
		IsNewUser: data.GetAuthenticationMethod.IsNewUser,
	}, nil
}

// LoginWithPassword authenticates contact with a password. When the returned
// AuthResult has RequiresOTP set, the password was accepted but a one-time code
// is still required: call SendCode and then LoginWithCode.
func (a *Authenticator) LoginWithPassword(ctx context.Context, contact Contact, password string) (*AuthResult, error) {
	if err := contact.validate(); err != nil {
		return nil, err
	}
	if password == "" {
		return nil, fmt.Errorf("classapp: password is required")
	}
	input := map[string]any{"password": password}
	contact.apply(input)
	var data struct {
		PasswordAuthenticate struct {
			RequiresOtp bool             `json:"requiresOtp"`
			User        authUserResponse `json:"user"`
		} `json:"passwordAuthenticate"`
	}
	if err := a.client.execute(ctx, opPasswordAuthenticate, map[string]any{"input": input}, &data); err != nil {
		return nil, err
	}
	return data.PasswordAuthenticate.User.result(data.PasswordAuthenticate.RequiresOtp)
}

// SendCode requests a one-time login code to be sent to contact (by email or
// SMS). Use it before LoginWithCode for passwordless login or to satisfy an
// ErrOTPRequired result from Login.
func (a *Authenticator) SendCode(ctx context.Context, contact Contact) error {
	if err := contact.validate(); err != nil {
		return err
	}
	vars := map[string]any{}
	contact.apply(vars)
	return a.client.execute(ctx, opSendCode, vars, nil)
}

// LoginWithCode completes authentication with the one-time code the user
// received after SendCode. The returned AuthResult carries the bearer Token.
func (a *Authenticator) LoginWithCode(ctx context.Context, contact Contact, code string) (*AuthResult, error) {
	if err := contact.validate(); err != nil {
		return nil, err
	}
	if code == "" {
		return nil, fmt.Errorf("classapp: code is required")
	}
	input := map[string]any{"code": code, "address": contact.address()}
	var data struct {
		CodeAuthenticate struct {
			User authUserResponse `json:"user"`
		} `json:"codeAuthenticate"`
	}
	if err := a.client.execute(ctx, opCodeAuthenticate, map[string]any{"input": input}, &data); err != nil {
		return nil, err
	}
	return data.CodeAuthenticate.User.result(false)
}

// Login is a convenience wrapper over Authenticator for the common
// password-login case. On success it returns an AuthResult whose Token can be
// passed to New. If the account additionally requires a one-time code, it
// returns the (tokenless) AuthResult together with ErrOTPRequired; use an
// Authenticator to run SendCode and LoginWithCode.
func Login(ctx context.Context, contact Contact, password string, opts ...Option) (*AuthResult, error) {
	a, err := NewAuthenticator(opts...)
	if err != nil {
		return nil, err
	}
	res, err := a.LoginWithPassword(ctx, contact, password)
	if err != nil {
		return nil, err
	}
	if res.RequiresOTP {
		return res, ErrOTPRequired
	}
	return res, nil
}
