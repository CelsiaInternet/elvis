package claim

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/celsiainternet/elvis/cache"
	"github.com/celsiainternet/elvis/envar"
	"github.com/celsiainternet/elvis/et"
	"github.com/celsiainternet/elvis/mem"
	"github.com/celsiainternet/elvis/timezone"
	"github.com/celsiainternet/elvis/utility"
	"github.com/golang-jwt/jwt/v4"
)

type ContextKey string

func (c ContextKey) String(ctx context.Context, def string) string {
	val := ctx.Value(c)
	result, ok := val.(string)
	if !ok {
		return def
	}

	return result
}

const (
	ServiceIdKey ContextKey = "serviceId"
	OwnerIdKey   ContextKey = "ownerId"
	ClientIdKey  ContextKey = "clientId"
	AppKey       ContextKey = "app"
	DeviceKey    ContextKey = "device"
	NameKey      ContextKey = "name"
	SubjectKey   ContextKey = "subject"
	UsernameKey  ContextKey = "username"
	TokenKey     ContextKey = "token"
	ProjectIdKey ContextKey = "projectId"
	ProfileIdKey ContextKey = "profileId"
	ModelKey     ContextKey = "model"
	AppNAmeKey   ContextKey = "appName"
	TagKey       ContextKey = "tag"
)

type Claim struct {
	Salt      string        `json:"salt"`
	ID        string        `json:"id"`
	App       string        `json:"app"`
	Name      string        `json:"name"`
	Username  string        `json:"username"`
	Device    string        `json:"device"`
	Duration  time.Duration `json:"duration"`
	ProjectId string        `json:"projectId"`
	ProfileId string        `json:"profileId"`
	Tag       string        `json:"tag"`
	jwt.StandardClaims
}

/**
* ToJson
* @return et.Json
**/
func (c *Claim) ToJson() et.Json {
	return et.Json{
		"id":         c.ID,
		"app":        c.App,
		"name":       c.Name,
		"username":   c.Username,
		"device":     c.Device,
		"subject":    c.Subject,
		"duration":   c.Duration,
		"project_id": c.ProjectId,
		"profile_id": c.ProfileId,
		"tag":        c.Tag,
		"expiresAt":  time.Unix(c.ExpiresAt, 0).Format("2006-01-02 03:04:05 PM"),
	}
}

/**
* GetTokenKey
* @param app, device, id string
* @return string
**/
func GetTokenKey(app, device, id string) string {
	return cache.GenKey("token", app, device, id)
}

/**
* NewClaim
* @param id, app, name, username, device, tag string, duration time.Duration, projectId, profileId string
* @return Claim
**/
func NewClaim(id, app, name, username, device, projectId, profileId, tag string, duration time.Duration) Claim {
	c := Claim{}
	c.Salt = utility.GetOTP(6)
	c.ID = id
	c.App = app
	c.Name = name
	c.Username = username
	c.Device = device
	c.Duration = duration
	c.ProjectId = projectId
	c.ProfileId = profileId
	c.Tag = tag
	if c.Duration != 0 {
		c.ExpiresAt = timezone.Add(c.Duration).Unix()
	}

	return c
}

/**
* GenToken
* @param c Claim
* @return string, error
**/
func GenToken(c Claim, secret string) (string, error) {
	_jwt := jwt.NewWithClaims(jwt.SigningMethodHS256, c)
	result, err := _jwt.SignedString([]byte(secret))
	if err != nil {
		return "", err
	}

	return result, nil
}

/**
* newTokenKey
* @param c Claim
* @return string, error
**/
func newTokenKey(c Claim) (string, error) {
	secret := envar.GetStr("1977", "SECRET")
	result, err := GenToken(c, secret)
	if err != nil {
		return "", err
	}

	key := GetTokenKey(c.App, c.Device, c.ID)
	err = cache.Set(key, result, c.Duration)
	if err != nil {
		return "", err
	}

	return result, nil
}

/**
* NewToken
* @param id, app, name, username, device string, duration time.Duration
* @return string, string, error
**/
func NewToken(id, app, name, username, device string, duration time.Duration) (string, error) {
	c := NewClaim(id, app, name, username, device, "", "", "", duration)
	return newTokenKey(c)
}

/**
* NewAuthorization
* @param id, app, name, username, device string, projectId, profileId string, duration time.Duration
* @return string, error
**/
func NewAuthorization(id, app, name, username, device, projectId, profileId string, duration time.Duration) (string, error) {
	c := NewClaim(id, app, name, username, device, projectId, profileId, "", duration)
	return newTokenKey(c)
}

/**
* NewEphemeralToken
* @param id, app, name, username, device, tag string, duration time.Duration
* @return string, error
**/
func NewEphemeralToken(id, app, name, username, device, tag string, duration time.Duration) (string, error) {
	if tag == "" {
		return "", errors.New("Tag is required")
	}

	if duration <= 0 {
		return "", errors.New("Duration is required")
	}

	c := NewClaim(id, app, name, username, device, "", "", tag, duration)
	return newTokenKey(c)
}

/**
* GetToken
* @param key string
* @return string, error
**/
func GetToken(key string) (string, error) {
	return cache.Get(key, "")
}

/**
* DeleteToken
* @param app, device, id string
* @return error
**/
func DeleteToken(app, device, id string) error {
	key := GetTokenKey(app, device, id)
	_, err := cache.Delete(key)
	if err != nil {
		return err
	}

	return nil
}

/**
* DeleteTokeByToken
* @param token string
* @return error
**/
func DeleteTokeByToken(token string) error {
	claim, err := ParceToken(token)
	if err != nil {
		return err
	}

	return DeleteToken(claim.App, claim.Device, claim.ID)
}

/**
* ParceToken
* @param token string
* @return *Claim, error
**/
func UnserialToken(token string) (et.Json, error) {
	secret := envar.GetStr("1977", "SECRET")
	jToken, err := jwt.Parse(token, func(*jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}

	if !jToken.Valid {
		return nil, errors.New(MSG_TOKEN_INVALID)
	}

	claim, ok := jToken.Claims.(jwt.MapClaims)
	if !ok {
		return nil, errors.New(MSG_REQUIRED_INVALID)
	}

	result := et.Json{}
	app, ok := claim["app"].(string)
	if ok {
		result.Set("app", app)
	}

	id, ok := claim["id"].(string)
	if ok {
		result.Set("id", id)
	}

	name, ok := claim["name"].(string)
	if ok {
		result.Set("name", name)
	}

	username, ok := claim["username"].(string)
	if ok {
		result.Set("username", username)
	}

	device, ok := claim["device"].(string)
	if ok {
		result.Set("device", device)
	}

	second, ok := claim["duration"].(float64)
	duration := time.Duration(second)
	if ok {
		result.Set("duration", duration)
	}

	projectId, ok := claim["projectId"].(string)
	if ok {
		result.Set("projectId", projectId)
	}

	profileId, ok := claim["profileId"].(string)
	if ok {
		result.Set("profileId", profileId)
	}

	exp, ok := claim["exp"].(float64)
	if ok {
		result.Set("exp", exp)
	}

	tag, ok := claim["tag"].(string)
	if ok {
		result.Set("tag", tag)
	}

	return result, nil
}

/**
* ParceToken
* @param token string
* @return *Claim, error
**/
func ParceToken(token string) (*Claim, error) {
	secret := envar.GetStr("1977", "SECRET")
	jToken, err := jwt.Parse(token, func(*jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}

	if !jToken.Valid {
		return nil, errors.New(MSG_TOKEN_INVALID)
	}

	claim, ok := jToken.Claims.(jwt.MapClaims)
	if !ok {
		return nil, errors.New(MSG_REQUIRED_INVALID)
	}

	app, ok := claim["app"].(string)
	if !ok {
		return nil, fmt.Errorf(MSG_TOKEN_INVALID_ATRIB, "app")
	}

	id, ok := claim["id"].(string)
	if !ok {
		return nil, fmt.Errorf(MSG_TOKEN_INVALID_ATRIB, "id")
	}

	name, ok := claim["name"].(string)
	if !ok {
		return nil, fmt.Errorf(MSG_TOKEN_INVALID_ATRIB, "name")
	}

	username, ok := claim["username"].(string)
	if !ok {
		return nil, fmt.Errorf(MSG_TOKEN_INVALID_ATRIB, "username")
	}

	device, ok := claim["device"].(string)
	if !ok {
		return nil, fmt.Errorf(MSG_TOKEN_INVALID_ATRIB, "device")
	}

	second, ok := claim["duration"].(float64)
	if !ok {
		return nil, fmt.Errorf(MSG_TOKEN_INVALID_ATRIB, "duration")
	}

	projectId, ok := claim["projectId"].(string)
	if !ok {
		projectId = ""
	}

	profileId, ok := claim["profileId"].(string)
	if !ok {
		profileId = ""
	}

	tag, ok := claim["tag"].(string)
	if !ok {
		tag = ""
	}

	duration := time.Duration(second)

	result := &Claim{
		ID:        id,
		App:       app,
		Name:      name,
		Username:  username,
		Device:    device,
		Duration:  duration,
		ProjectId: projectId,
		ProfileId: profileId,
		Tag:       tag,
	}
	if result.Duration != 0 {
		exp, ok := claim["exp"].(float64)
		if ok {
			result.ExpiresAt = int64(exp)
		}
	}

	return result, nil
}

/**
* ValidToken
* @param token string
* @return *Claim, error
**/
func ValidToken(token string) (*Claim, error) {
	result, err := ParceToken(token)
	if err != nil {
		return nil, err
	}

	key := GetTokenKey(result.App, result.Device, result.ID)
	localKey := "claim:" + key
	if cached, err := mem.Get(localKey, ""); err == nil && cached == token {
		return result, nil
	}

	val, err := cache.Get(key, "")
	if err != nil {
		return nil, err
	}

	if val != token {
		cache.Delete(key)
		mem.Del(localKey)
		return nil, err
	}

	mem.Set(localKey, token, 10)
	return result, nil
}

/**
* SetToken
* @param app, device, id, token string, duration time.Duration
* @return error
**/
func SetToken(app, device, id, token string, duration time.Duration) error {
	key := GetTokenKey(app, device, id)
	if duration < 0 {
		cache.Delete(key)
		return fmt.Errorf(MSG_TOKEN_EXPIRED)
	}

	err := cache.Set(key, token, duration)
	if err != nil {
		return err
	}

	return nil
}

/**
* Token
* @param r *http.Request
* @return string
**/
func Token(r *http.Request) string {
	ctx := r.Context()
	return TokenKey.String(ctx, "")
}

/**
* ServiceId
* @param r *http.Request
* @return string
**/
func ServiceId(r *http.Request) string {
	ctx := r.Context()
	return ServiceIdKey.String(ctx, "-1")
}

/**
* ClientId
* @param r *http.Request
* @return string
**/
func ClientId(r *http.Request) string {
	ctx := r.Context()
	return ClientIdKey.String(ctx, "-1")
}

/**
* ClientName
* @param r *http.Request
* @return string
**/
func ClientName(r *http.Request) string {
	ctx := r.Context()
	return NameKey.String(ctx, "Anonimo")
}

/**
* Username
* @param r *http.Request
* @return string
**/
func Username(r *http.Request) string {
	ctx := r.Context()
	return UsernameKey.String(ctx, "Anonimo")
}

/**
* ProfileId
* @param r *http.Request
* @return string
**/
func ProfileId(r *http.Request) string {
	ctx := r.Context()
	return ProfileIdKey.String(ctx, "")
}

/**
* ProjectId
* @param r *http.Request
* @return string
**/
func ProjectId(r *http.Request) string {
	ctx := r.Context()
	return ProjectIdKey.String(ctx, "")
}

/**
* Tag
* @param r *http.Request
* @return string
**/
func Tag(r *http.Request) string {
	ctx := r.Context()
	return TagKey.String(ctx, "")
}

/**
* Device
* @param r *http.Request
* @return string
**/
func Device(r *http.Request) string {
	ctx := r.Context()
	return DeviceKey.String(ctx, "")
}

/**
* GetClient
* @param r *http.Request
* @return et.Json
**/
func GetClient(r *http.Request) et.Json {
	now := timezone.NowTime()
	ctx := r.Context()
	clientId := ClientIdKey.String(ctx, "-1")
	serviceId := ServiceIdKey.String(ctx, "-1")
	app := AppKey.String(ctx, "")
	username := UsernameKey.String(ctx, "Anonimo")
	device := DeviceKey.String(ctx, "")
	fullName := NameKey.String(ctx, "Anonimo")
	profileId := ProfileIdKey.String(ctx, "")
	projectId := ProjectIdKey.String(ctx, "")
	appName := AppNAmeKey.String(ctx, "")
	tag := TagKey.String(ctx, "")

	return et.Json{
		"date_at":    now,
		"client_id":  clientId,
		"service_id": serviceId,
		"app":        app,
		"username":   username,
		"device":     device,
		"full_name":  fullName,
		"project_id": projectId,
		"profile_id": profileId,
		"app_name":   appName,
		"tag":        tag,
	}
}
