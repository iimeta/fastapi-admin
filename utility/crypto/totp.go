package crypto

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// TOTP 算法参数, 与 Google Authenticator 保持一致(RFC 6238, HMAC-SHA1, 6位, 30秒)
const (
	totpDigits = 6
	totpPeriod = 30
	totpSkew   = 1 // 允许前后各偏移1个时间窗口, 兼容客户端与服务器的时间误差
)

var totpEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// 生成 TOTP 密钥, 160位随机数并进行 Base32 编码
func GenTotpSecret() (string, error) {

	bytes := make([]byte, 20)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}

	return totpEncoding.EncodeToString(bytes), nil
}

// 生成 otpauth 链接, 用于生成绑定二维码
func TotpUrl(issuer, account, secret string) string {

	values := url.Values{}
	values.Set("secret", secret)
	values.Set("issuer", issuer)
	values.Set("algorithm", "SHA1")
	values.Set("digits", fmt.Sprint(totpDigits))
	values.Set("period", fmt.Sprint(totpPeriod))

	// 部分验证器不支持将 + 解析为空格, 统一使用 %20
	return "otpauth://totp/" + url.PathEscape(issuer+":"+account) + "?" + strings.ReplaceAll(values.Encode(), "+", "%20")
}

// 校验 TOTP 动态码, 返回匹配到的时间窗口, 用于防止同一动态码重复使用
func VerifyTotp(secret, code string) (int64, bool) {

	code = strings.TrimSpace(code)
	if len(code) != totpDigits {
		return 0, false
	}

	key, err := totpEncoding.DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil {
		return 0, false
	}

	counter := time.Now().Unix() / totpPeriod

	for i := -totpSkew; i <= totpSkew; i++ {
		if hmac.Equal([]byte(totpCode(key, counter+int64(i))), []byte(code)) {
			return counter + int64(i), true
		}
	}

	return 0, false
}

// 计算指定时间窗口的动态码
func totpCode(key []byte, counter int64) string {

	msg := make([]byte, 8)
	binary.BigEndian.PutUint64(msg, uint64(counter))

	h := hmac.New(sha1.New, key)
	h.Write(msg)
	sum := h.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff

	return fmt.Sprintf("%0*d", totpDigits, value%1000000)
}
