package rdproject

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/rdproject"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/feishu"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

const (
	loginPath     = "/timesheet"
	loginAudience = "rd-timesheet"
	loginLife     = 12 * time.Hour

	outOfContactRange = 41050 // of the Feishu contact API
)

// ErrSignedOut asks the person to sign in again.
var ErrSignedOut = Invalid("登录已失效，请重新打开页面")

// Feishu is what a login needs of the Feishu connector.
type Feishu interface {
	LoginURL(redirectURI, state string) string
	LoginOpenID(ctx context.Context, code, redirectURI string) (string, error)
	EmployeeNumber(ctx context.Context, openID string) (string, error)
}

// Login signs people in to the timesheet page. Its tokens open nothing else:
// they are signed with a key that the admin site does not accept.
type Login struct {
	service *Service
	feishu  Feishu
	key     []byte
}

func NewLogin(service *Service, client Feishu, signingKey string) (*Login, error) {
	if signingKey == "" {
		return nil, errors.New("signing key is required")
	}
	mac := hmac.New(sha256.New, []byte(signingKey))
	mac.Write([]byte(loginAudience))
	return &Login{service: service, feishu: client, key: mac.Sum(nil)}, nil
}

func checkRedirect(redirectURI string) error {
	address, err := url.Parse(redirectURI)
	if err != nil || address.Scheme != "https" && address.Scheme != "http" || address.Host == "" || address.User != nil ||
		address.Path != loginPath || address.RawQuery != "" || address.Fragment != "" {
		return invalid("登录地址不正确")
	}
	return nil
}

func (l *Login) URL(redirectURI, state string) (string, error) {
	if err := checkRedirect(redirectURI); err != nil {
		return "", err
	}
	if len(state) < 16 || len(state) > 128 {
		return "", invalid("登录参数不正确")
	}
	return l.feishu.LoginURL(redirectURI, state), nil
}

// SignIn returns a token for the person that Feishu names.
func (l *Login) SignIn(ctx context.Context, code, redirectURI string) (string, error) {
	if err := checkRedirect(redirectURI); err != nil {
		return "", err
	}
	if code == "" || len(code) > 512 {
		return "", invalid("登录参数不正确")
	}
	openID, err := l.feishu.LoginOpenID(ctx, code, redirectURI)
	switch {
	case feishu.IsWrongLoginCode(err):
		return "", invalid("登录已过期，请重新打开页面")
	case feishu.IsRefusedUser(err):
		return "", invalid("你没有这个飞书应用的使用权限，请联系管理员")
	case err != nil:
		return "", err
	}
	employeeNo, err := l.feishu.EmployeeNumber(ctx, openID)
	if err != nil {
		return "", err
	}
	if employeeNo = strings.TrimSpace(employeeNo); employeeNo == "" {
		return "", invalid("没有读到你的工号。请人事确认飞书里已填写，IT 确认应用有“查看成员工号”权限")
	}
	if _, err := l.person(employeeNo); err != nil {
		if errors.Is(err, ErrSignedOut) {
			return "", invalid("工号 %s 不在研发人员名单里，请联系研发管理员", employeeNo)
		}
		return "", err
	}
	now := l.service.now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject: employeeNo, Audience: jwt.ClaimStrings{loginAudience},
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(loginLife)),
	}).SignedString(l.key)
}

// LoginProblem is what the login page shows for an error that is not Invalid.
// People have no access to the log, so it names the code of Feishu.
func LoginProblem(err error) string {
	switch code := transport.CodeOf(err); code {
	case 0:
		return "暂时连不上飞书，请稍后重试。一直这样时请联系 IT"
	case outOfContactRange:
		return fmt.Sprintf("飞书应用的通讯录权限范围不包含你，请联系 IT（错误码 %d）", code)
	default:
		return fmt.Sprintf("飞书登录没有完成，请把错误码 %d 告诉 IT", code)
	}
}

// Person checks a token and that the person may still fill in timesheets.
func (l *Login) Person(token string) (model.Person, error) {
	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(token, &claims, func(*jwt.Token) (any, error) { return l.key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithAudience(loginAudience),
		jwt.WithExpirationRequired(), jwt.WithTimeFunc(l.service.now))
	if err != nil {
		return model.Person{}, ErrSignedOut
	}
	return l.person(claims.Subject)
}

func (l *Login) person(employeeNo string) (model.Person, error) {
	var person model.Person
	err := l.service.db.Where("employee_no = ? AND enabled = ?", employeeNo, true).First(&person).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrSignedOut
	}
	return person, err
}
