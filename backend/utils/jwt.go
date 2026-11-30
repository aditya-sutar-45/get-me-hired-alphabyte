package utils

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func SignUserToken(userID uuid.UUID, secret []byte, lifetime time.Duration) (string, error) {
	if userID == uuid.Nil || len(secret) < 32 || lifetime <= 0 {
		return "", errors.New("invalid token configuration")
	}
	claims := jwt.RegisteredClaims{
		Issuer:    userID.String(),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(lifetime)),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
}

func ParseUserToken(tokenString string, secret []byte) (uuid.UUID, error) {
	if tokenString == "" || len(secret) < 32 {
		return uuid.Nil, errors.New("invalid token configuration")
	}

	claims := &jwt.RegisteredClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("unexpected token signing method")
		}
		return secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil || token == nil || !token.Valid || claims.Issuer == "" || claims.ExpiresAt == nil {
		return uuid.Nil, errors.New("invalid or expired token")
	}
	userID, err := uuid.Parse(claims.Issuer)
	if err != nil || userID == uuid.Nil {
		return uuid.Nil, errors.New("invalid token subject")
	}
	return userID, nil
}
